package clientes

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"regexp"
	"strings"

	"github.com/oapi-codegen/runtime/types"
	"registro-ventas/internal/clientes/productosoficial"
	"registro-ventas/internal/service"
)

// ProductosOficial consulta la ficha y el precio base definidos por el contrato del Grupo 3.
type ProductosOficial struct {
	cliente productosoficial.Client
}

func NuevoProductosOficial(url string) ProductosOficial {
	return ProductosOficial{cliente: productosoficial.Client{
		Server: strings.TrimRight(url, "/") + "/",
		Client: nuevoHTTP(),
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

// ListarVendibles entrega al frontend el catálogo vigente del proveedor.
func (c ProductosOficial) ListarVendibles(ctx context.Context) ([]service.OpcionProducto, error) {
	url := strings.TrimRight(c.cliente.Server, "/") + "/api/productos?permite_venta=true"
	r, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, service.ErrExterno
	}
	if err := autenticar(ctx, r); err != nil {
		return nil, service.ErrExterno
	}
	respuesta, err := c.cliente.Client.Do(r)
	if err != nil {
		return nil, service.ErrExterno
	}
	defer respuesta.Body.Close()
	if respuesta.StatusCode != http.StatusOK {
		return nil, service.ErrExterno
	}
	var cuerpo struct {
		Productos []struct {
			ID           string `json:"id"`
			Nombre       string `json:"nombre"`
			SKU          string `json:"sku"`
			PrecioVenta  *int64 `json:"precio_venta"`
			Activo       bool   `json:"activo"`
			PermiteVenta bool   `json:"permite_venta"`
		} `json:"productos"`
	}
	const max = 4 << 20
	b, err := io.ReadAll(io.LimitReader(respuesta.Body, max+1))
	if err != nil || len(b) > max || json.Unmarshal(b, &cuerpo) != nil {
		return nil, service.ErrExterno
	}
	opciones := make([]service.OpcionProducto, 0, len(cuerpo.Productos))
	for _, p := range cuerpo.Productos {
		if !p.Activo || !p.PermiteVenta || p.PrecioVenta == nil || *p.PrecioVenta <= 0 {
			continue
		}
		var uuid types.UUID
		if !formatoUUIDStock.MatchString(p.ID) || uuid.UnmarshalText([]byte(p.ID)) != nil ||
			strings.TrimSpace(p.Nombre) == "" || !formatoSKU.MatchString(p.SKU) {
			return nil, service.ErrExterno
		}
		opciones = append(opciones, service.OpcionProducto{ID: p.ID, Nombre: p.Nombre, SKU: p.SKU, PrecioVenta: *p.PrecioVenta})
	}
	return opciones, nil
}

func validarFichaProducto(body io.Reader, id string) (service.FichaProducto, error) {
	var f struct {
		ID           string          `json:"id"`
		Nombre       string          `json:"nombre"`
		SKU          string          `json:"sku"`
		Costo        *int64          `json:"costo_unitario"`
		PrecioVenta  json.RawMessage `json:"precio_venta"`
		Activo       *bool           `json:"activo"`
		PermiteVenta *bool           `json:"permite_venta"`
	}
	const max = 1 << 20
	b, err := io.ReadAll(io.LimitReader(body, max+1))
	if err != nil || len(b) > max || json.Unmarshal(b, &f) != nil ||
		!strings.EqualFold(id, f.ID) || strings.TrimSpace(f.Nombre) == "" || !formatoSKU.MatchString(f.SKU) ||
		f.Costo == nil || *f.Costo < 0 || len(f.PrecioVenta) == 0 || f.Activo == nil || f.PermiteVenta == nil {
		return service.FichaProducto{}, service.ErrExterno
	}
	var precio *int64
	if string(f.PrecioVenta) != "null" {
		precio = new(int64)
		if err := json.Unmarshal(f.PrecioVenta, precio); err != nil || *precio < 0 {
			return service.FichaProducto{}, service.ErrExterno
		}
	}
	return service.FichaProducto{Nombre: f.Nombre, SKU: f.SKU, Costo: *f.Costo, PrecioVenta: precio, Activo: *f.Activo, PermiteVenta: *f.PermiteVenta}, nil
}

var _ service.FichasProductos = ProductosOficial{}
