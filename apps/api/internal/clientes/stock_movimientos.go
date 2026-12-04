package clientes

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"

	"registro-ventas/internal/clientes/stockoficial"
	"registro-ventas/internal/service"
)

// StockMovimientos consume el contrato individual del Grupo 8, separado del
// cliente por lote que utiliza la demostración local.
type StockMovimientos struct {
	cliente stockoficial.Client
}

func NuevoStockMovimientos(url string) StockMovimientos {
	return StockMovimientos{cliente: stockoficial.Client{
		Server: strings.TrimRight(url, "/") + "/",
		Client: &http.Client{Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		}},
	}}
}

var formatoUUIDStock = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)
var formatoClaveStock = regexp.MustCompile(`^[A-Za-z0-9._:-]{8,128}$`)

type solicitudMovimiento struct {
	ProductoID string `json:"producto_id"`
	Tipo       string `json:"tipo"`
	Cantidad   int32  `json:"cantidad"`
	Motivo     string `json:"motivo"`
	Referencia string `json:"referencia"`
}

func (c StockMovimientos) Salida(ctx context.Context, clave, venta, producto string, cantidad int32) (string, error) {
	id, ok := strings.CutPrefix(venta, "venta-")
	if !ok || !formatoUUIDStock.MatchString(id) {
		return "", service.ErrExterno
	}
	return c.enviar(ctx, clave, solicitudMovimiento{producto, "salida", cantidad, "Registro de venta", id})
}

// Una devolución parcial es una entrada vinculada a la venta.
// La reversa de una salida fallida referencia el movimiento completo.
func (c StockMovimientos) Mover(ctx context.Context, clave, venta, producto string, delta int32) (string, error) {
	if !formatoUUIDStock.MatchString(venta) {
		return "", service.ErrExterno
	}
	tipo := "salida"
	if delta < 0 {
		tipo = "entrada"
		delta = -delta
	}
	return c.enviar(ctx, clave, solicitudMovimiento{producto, tipo, delta, "Cambio de venta", venta})
}

func (c StockMovimientos) Reversa(ctx context.Context, clave, movimiento, producto string, cantidad int32) error {
	if !formatoUUIDStock.MatchString(movimiento) {
		return service.ErrExterno
	}
	_, err := c.enviar(ctx, clave, solicitudMovimiento{producto, "entrada", cantidad, "Compensacion de venta", movimiento})
	return err
}

func (c StockMovimientos) enviar(ctx context.Context, clave string, s solicitudMovimiento) (string, error) {
	if !formatoClaveStock.MatchString(clave) || !formatoUUIDStock.MatchString(s.ProductoID) || s.Cantidad <= 0 || s.Cantidad > 1000000 {
		return "", service.ErrExterno
	}
	body, err := json.Marshal(s)
	if err != nil {
		return "", service.ErrExterno
	}
	// Se usa la ruta y el encabezado de idempotencia del cliente generado.
	// El cuerpo explícito preserva la semántica de la referencia de reversa.
	r, err := c.cliente.CrearMovimientoWithBody(ctx, &stockoficial.CrearMovimientoParams{IdempotencyKey: clave}, "application/json", bytes.NewReader(body), autenticar)
	if err != nil {
		return "", service.ErrExterno
	}
	defer r.Body.Close()
	// El OpenAPI documenta 409 tanto por falta de stock como por conflicto de
	// idempotencia, sin un discriminador estable. No asumir que no hubo salida.
	// Hasta acordar esa distinción, incluso un 409 queda pendiente de reconciliación.
	if r.StatusCode == http.StatusConflict && s.Tipo == "salida" && s.Motivo == "Cambio de venta" {
		// El mock identifica explícitamente los rechazos definitivos.
		var problema struct{ Codigo string }
		if json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&problema) == nil && problema.Codigo == "stock_insuficiente" {
			return "", service.ErrStock
		}
	}
	if r.StatusCode != http.StatusCreated {
		return "", service.ErrExterno
	}
	return validarMovimiento(r.Body, s)
}

func validarMovimiento(body io.Reader, s solicitudMovimiento) (string, error) {
	// Punteros para no aceptar campos obligatorios ausentes o null como cero.
	var m struct {
		ID             string `json:"id"`
		ProductoID     string `json:"producto_id"`
		Tipo           string `json:"tipo"`
		Cantidad       *int64 `json:"cantidad"`
		Referencia     string `json:"referencia"`
		SaldoAnterior  *int64 `json:"saldo_anterior"`
		SaldoPosterior *int64 `json:"saldo_posterior"`
	}
	const max = 1 << 20
	b, err := io.ReadAll(io.LimitReader(body, max+1))
	if err != nil || len(b) > max || json.Unmarshal(b, &m) != nil ||
		!formatoUUIDStock.MatchString(m.ID) || !strings.EqualFold(m.ProductoID, s.ProductoID) || m.Tipo != s.Tipo ||
		m.Cantidad == nil || *m.Cantidad != int64(s.Cantidad) || m.Referencia != s.Referencia ||
		m.SaldoAnterior == nil || m.SaldoPosterior == nil || *m.SaldoAnterior < 0 || *m.SaldoPosterior < 0 {
		return "", service.ErrExterno
	}
	delta := *m.SaldoPosterior - *m.SaldoAnterior
	if s.Tipo == "salida" && delta != -int64(s.Cantidad) || s.Tipo == "entrada" && delta != int64(s.Cantidad) {
		return "", service.ErrExterno
	}
	return m.ID, nil
}

var _ service.ProveedorMovimientos = StockMovimientos{}
