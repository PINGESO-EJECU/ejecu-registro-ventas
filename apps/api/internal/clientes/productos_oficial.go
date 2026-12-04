package clientes

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/oapi-codegen/runtime/types"
	"registro-ventas/internal/clientes/productosoficial"
	"registro-ventas/internal/service"
)

// ProductosOficial consulta el contrato del Grupo 3 sin asumir un precio comercial.
type ProductosOficial struct {
	cliente productosoficial.Client
}

func NuevoProductosOficial(url string) ProductosOficial {
	return ProductosOficial{cliente: productosoficial.Client{
		Server: strings.TrimRight(url, "/") + "/",
		Client: &http.Client{Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		}},
	}}
}

var formatoSKU = regexp.MustCompile(`^[A-Z0-9][A-Z0-9_-]{2,63}$`)

func (c ProductosOficial) ObtenerFicha(ctx context.Context, id string) (service.FichaProducto, error) {
	var uuid types.UUID
	if !formatoUUIDStock.MatchString(id) || uuid.UnmarshalText([]byte(id)) != nil {
		return service.FichaProducto{}, service.ErrInvalido
	}
	r, err := c.cliente.ObtenerProducto(ctx, uuid, autenticar)
	if err != nil {
		return service.FichaProducto{}, service.ErrExterno
	}
	defer r.Body.Close()
	if r.StatusCode == http.StatusNotFound {
		return service.FichaProducto{}, service.ErrNoExiste
	}
	if r.StatusCode != http.StatusOK {
		return service.FichaProducto{}, service.ErrExterno
	}
	return validarFichaProducto(r.Body, id)
}

func validarFichaProducto(body io.Reader, id string) (service.FichaProducto, error) {
	var f struct {
		ID           string `json:"id"`
		Nombre       string `json:"nombre"`
		SKU          string `json:"sku"`
		Costo        *int64 `json:"costo_unitario"`
		Activo       *bool  `json:"activo"`
		PermiteVenta *bool  `json:"permite_venta"`
	}
	const max = 1 << 20
	b, err := io.ReadAll(io.LimitReader(body, max+1))
	if err != nil || len(b) > max || json.Unmarshal(b, &f) != nil ||
		!strings.EqualFold(id, f.ID) || strings.TrimSpace(f.Nombre) == "" || !formatoSKU.MatchString(f.SKU) ||
		f.Costo == nil || *f.Costo < 0 || f.Activo == nil || f.PermiteVenta == nil {
		return service.FichaProducto{}, service.ErrExterno
	}
	return service.FichaProducto{Nombre: f.Nombre, SKU: f.SKU, Costo: *f.Costo, Activo: *f.Activo, PermiteVenta: *f.PermiteVenta}, nil
}

var _ service.FichasProductos = ProductosOficial{}
