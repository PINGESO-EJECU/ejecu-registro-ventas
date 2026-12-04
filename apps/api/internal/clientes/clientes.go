// Adaptadores PROVISIONALES: sustituir por clientes oapi-codegen de los contratos oficiales.
package clientes

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"encoding/hex"
	"io"
	"net/http"
	"registro-ventas/internal/service"
	"time"
)

type claveContexto int

const claveCredencial claveContexto = 0

type Credencial struct{ JWT, RequestID string }

func ConCredencial(ctx context.Context, c Credencial) context.Context {
	return context.WithValue(ctx, claveCredencial, c)
}

type Cliente struct {
	ProductosURL, StockURL string
	HTTP                   *http.Client
}

func Nuevo(p, s string) Cliente {
	return Cliente{p, s, &http.Client{Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}
func (c Cliente) llamar(ctx context.Context, metodo, url, clave string, body []byte) (*http.Response, error) {
	r, e := http.NewRequestWithContext(ctx, metodo, url, bytes.NewReader(body))
	if e != nil {
		return nil, service.ErrExterno
	}
	a, _ := ctx.Value(claveCredencial).(Credencial)
	r.Header.Set("Authorization", "Bearer "+a.JWT)
	r.Header.Set("X-Request-Id", a.RequestID)
	r.Header.Set("Content-Type", "application/json")
	if clave != "" {
		r.Header.Set("Idempotency-Key", clave)
	}
	resp, e := c.HTTP.Do(r)
	if e != nil {
		return nil, service.ErrExterno
	}
	return resp, nil
}
func (c Cliente) Obtener(ctx context.Context, id string) (service.Producto, error) {
	var p service.Producto
	r, e := c.llamar(ctx, "GET", c.ProductosURL+"/api/productos/"+id, "", nil)
	if e != nil {
		return p, e
	}
	defer r.Body.Close()
	if r.StatusCode == 404 {
		return p, service.ErrNoExiste
	}
	if r.StatusCode != 200 {
		return p, service.ErrExterno
	}
	var dto struct { Nombre string `json:"nombre"`; Precio int64 `json:"precio_venta"`; Costo int64 `json:"costo_unitario"`; Vendible bool `json:"permite_venta"` }
	if e = json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&dto); e != nil {
		return p, service.ErrExterno
	}
	p = service.Producto{Nombre: dto.Nombre, Precio: dto.Precio, Costo: dto.Costo, Vendible: dto.Vendible}
	return p, nil
}
func (c Cliente) Mover(ctx context.Context, clave, tipo string, item service.Item, ventaID string) error {
	b, e := json.Marshal(map[string]any{"producto_id": item.ProductoID, "tipo": tipo, "cantidad": item.Cantidad, "motivo": "Ajuste de venta " + ventaID, "referencia": ventaID})
	if e != nil {
		return e
	}
	h := sha256.Sum256([]byte(clave + ":" + ventaID + ":" + tipo + ":" + item.ProductoID))
	claveMovimiento := "venta-" + hex.EncodeToString(h[:20])
	r, e := c.llamar(ctx, "POST", c.StockURL+"/api/v1/movimientos", claveMovimiento, b)
	if e != nil {
		return e
	}
	defer r.Body.Close()
	if r.StatusCode == 409 {
		return service.ErrStock
	}
	if r.StatusCode != 201 {
		return service.ErrExterno
	}
	return nil
}
