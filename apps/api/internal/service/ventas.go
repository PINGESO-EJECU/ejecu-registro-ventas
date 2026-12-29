package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math"
	"sort"
	"strings"
	"time"
)

var (
	ErrNoExiste  = errors.New("venta o producto inexistente")
	ErrConflicto = errors.New("clave reutilizada con otros datos")
	ErrInvalido  = errors.New("datos de venta invalidos")
	ErrStock     = errors.New("stock insuficiente")
	ErrExterno   = errors.New("dependencia no disponible; reintente con la misma clave")
	ErrCambio    = errors.New("la venta cambió o no está confirmada. Actualiza el listado")
	ErrBorrada   = errors.New("la venta de esta clave fue eliminada")
)

type Item struct {
	ProductoID string `json:"producto_id" format:"uuid"`
	Cantidad   int32  `json:"cantidad" minimum:"1" maximum:"1000000"`
}

type Solicitud struct {
	MedioPago string `json:"medio_pago" enum:"efectivo,debito,credito,transferencia"`
	Productos []Item `json:"productos" minItems:"1" maxItems:"100"`
}

type Detalle struct {
	ProductoID     string `json:"producto_id" format:"uuid"`
	SKU            string `json:"sku,omitempty"`
	Nombre         string `json:"nombre"`
	Cantidad       int32  `json:"cantidad"`
	PrecioUnitario int64  `json:"precio_unitario"`
	CostoUnitario  int64  `json:"costo_unitario"`
	Subtotal       int64  `json:"subtotal"`
}

type Venta struct {
	Pendiente  *CambioPendiente `json:"cambio_pendiente,omitempty"`
	Version    string           `json:"version"`
	ID         string           `json:"id" format:"uuid"`
	VendedorID string           `json:"vendedor_id" format:"uuid"`
	Fecha      time.Time        `json:"fecha"`
	MedioPago  string           `json:"medio_pago"`
	Estado     string           `json:"estado"`
	Total      int64            `json:"total"`
	Detalles   []Detalle        `json:"detalles"`
	Anulada    bool             `json:"-"`
	Huella     string           `json:"-"`
}

type FiltroVentas struct {
	Desde  *time.Time
	Hasta  *time.Time
	Pagina int32
	Tamano int32
}

type LineaVentaResumen struct {
	ProductoID     string `json:"producto_id" format:"uuid"`
	SKU            string `json:"sku"`
	Nombre         string `json:"nombre"`
	Cantidad       int64  `json:"cantidad"`
	PrecioUnitario int64  `json:"precio_unitario"`
	Subtotal       int64  `json:"subtotal"`
}

type VentaListado struct {
	ID         string              `json:"id" format:"uuid"`
	VendedorID string              `json:"vendedor_id" format:"uuid"`
	Fecha      time.Time           `json:"fecha"`
	MedioPago  string              `json:"medio_pago"`
	Estado     string              `json:"estado"`
	Total      int64               `json:"total"`
	Detalle    []LineaVentaResumen `json:"detalle"`
}

type PaginaVentas struct {
	Items  []VentaListado `json:"items"`
	Pagina int32          `json:"pagina"`
	Tamano int32          `json:"tamano"`
	Total  int32          `json:"total"`
}

type Producto struct {
	Nombre   string `json:"nombre"`
	SKU      string `json:"sku,omitempty"`
	Precio   int64  `json:"precio_venta"`
	Costo    int64  `json:"costo"`
	Vendible bool   `json:"vendible"`
}

type Datos interface {
	Cambiar(context.Context, string, string, CambioPendiente, func(Venta) (Venta, error)) (Venta, error)
	PorClave(context.Context, string, string) (Venta, error)
	Crear(context.Context, Venta, string) (Venta, error)
	Estado(context.Context, Venta, string) (Venta, error)
	PorID(context.Context, string) (Venta, error)
	Listar(context.Context, FiltroVentas) ([]Venta, int32, error)
}

type Productos interface {
	Obtener(context.Context, string) (Producto, error)
}

type Stock interface {
	Descontar(context.Context, string, []Item) error
}

type Servicio struct {
	Datos     Datos
	Productos Productos
	Catalogo  CatalogoProductos
	Stock     Stock
}

// Crear registra una venta de forma idempotente:
//   - Normaliza productos (UUID en minusculas, agrupados y ordenados).
//   - Calcula la huella canonica incluyendo el vendedor para detectar
//     reutilizacion de Idempotency-Key con datos distintos (409 Conflict).
//   - Obtiene precios desde Productos (nunca confia en el cliente).
//   - Descuenta stock con una clave estable "venta-<id>" para soportar reintentos.
func (s Servicio) Crear(ctx context.Context, usuario, clave string, req Solicitud) (Venta, error) {
	req, err := normalizar(req)
	if err != nil {
		return Venta{}, err
	}

	lineas := make([]LineaValidada, 0, len(req.Productos))
	for _, it := range req.Productos {
		lineas = append(lineas, LineaValidada{
			ProductoID: it.ProductoID,
			Cantidad:   int64(it.Cantidad),
		})
	}
	huella := GenerarHuellaCanonica("default", usuario, req.MedioPago, lineas)

	v, err := s.Datos.PorClave(ctx, usuario, clave)
	if errors.Is(err, ErrNoExiste) {
		v = Venta{
			VendedorID: usuario,
			MedioPago:  req.MedioPago,
			Huella:     huella,
			Detalles:   make([]Detalle, 0, len(req.Productos)),
		}
		v, err = s.calcular(ctx, v, req)
		if err != nil {
			return Venta{}, err
		}
		v, err = s.Datos.Crear(ctx, v, clave)
	}
	if err != nil {
		return Venta{}, err
	}

	// Si la clave ya existe con una huella distinta, rechazamos con 409 Conflict.
	if v.Huella != huella {
		return Venta{}, ErrConflicto
	}

	switch v.Estado {
	case "confirmada":
		return v, nil
	case "rechazada":
		return Venta{}, ErrStock
	}

	// La clave de Stock es estable incluso si se pierde la respuesta HTTP.
	err = s.Stock.Descontar(ctx, "venta-"+v.ID, req.Productos)
	if errors.Is(err, ErrStock) {
		_, e := s.Datos.Estado(ctx, v, "rechazada")
		if e != nil {
			return Venta{}, e
		}
		return Venta{}, ErrStock
	}
	if err != nil {
		return Venta{}, err
	}
	return s.Datos.Estado(ctx, v, "confirmada")
}

func (s Servicio) PorID(ctx context.Context, id string) (Venta, error) {
	return s.Datos.PorID(ctx, id)
}

func (s Servicio) Listar(ctx context.Context, filtro FiltroVentas) (PaginaVentas, error) {
	ventas, total, err := s.Datos.Listar(ctx, filtro)
	if err != nil {
		return PaginaVentas{}, err
	}
	items := make([]VentaListado, 0, len(ventas))
	for _, v := range ventas {
		estado := v.Estado
		if v.Anulada {
			estado = "anulada"
		} else if estado == "confirmada" {
			estado = "emitida"
		}
		detalle := make([]LineaVentaResumen, 0, len(v.Detalles))
		for _, d := range v.Detalles {
			detalle = append(detalle, LineaVentaResumen{
				ProductoID:     d.ProductoID,
				SKU:            d.SKU,
				Nombre:         d.Nombre,
				Cantidad:       int64(d.Cantidad),
				PrecioUnitario: d.PrecioUnitario,
				Subtotal:       d.Subtotal,
			})
		}
		items = append(items, VentaListado{
			ID:         v.ID,
			VendedorID: v.VendedorID,
			Fecha:      v.Fecha,
			MedioPago:  v.MedioPago,
			Estado:     estado,
			Total:      v.Total,
			Detalle:    detalle,
		})
	}
	return PaginaVentas{
		Items:  items,
		Pagina: filtro.Pagina,
		Tamano: filtro.Tamano,
		Total:  total,
	}, nil
}

func normalizar(req Solicitud) (Solicitud, error) {
	switch req.MedioPago {
	case "efectivo", "debito", "credito", "transferencia":
	default:
		return Solicitud{}, ErrInvalido
	}
	return agrupar(req)
}

// agrupar normaliza cada producto_id a minusculas, suma cantidades si un producto
// viene repetido en la misma solicitud y ordena el resultado de forma determinista.
func agrupar(req Solicitud) (Solicitud, error) {
	if len(req.Productos) == 0 || len(req.Productos) > 100 {
		return Solicitud{}, ErrInvalido
	}
	agrupados := map[string]int64{}
	for _, i := range req.Productos {
		id := strings.ToLower(strings.TrimSpace(i.ProductoID))
		if id == "" || i.Cantidad <= 0 || i.Cantidad > 1000000 {
			return Solicitud{}, ErrInvalido
		}
		agrupados[id] += int64(i.Cantidad)
		if agrupados[id] > 1000000 {
			return Solicitud{}, ErrInvalido
		}
	}
	req.Productos = make([]Item, 0, len(agrupados))
	for id, n := range agrupados {
		req.Productos = append(req.Productos, Item{ProductoID: id, Cantidad: int32(n)})
	}
	sort.Slice(req.Productos, func(i, j int) bool {
		return req.Productos[i].ProductoID < req.Productos[j].ProductoID
	})
	return req, nil
}

// calcular obtiene nombre, precio y costo desde la fuente oficial (conservando
// los valores historicos para productos que ya estaban en la venta al editar)
// y valida overflow aritmetico en int64 antes de multiplicar y sumar.
func (s Servicio) calcular(ctx context.Context, v Venta, req Solicitud) (Venta, error) {
	originales := map[string]Producto{}
	for _, d := range v.Detalles {
		originales[strings.ToLower(strings.TrimSpace(d.ProductoID))] = Producto{
			Nombre:   d.Nombre,
			SKU:      d.SKU,
			Precio:   d.PrecioUnitario,
			Costo:    d.CostoUnitario,
			Vendible: true,
		}
	}
	v.Detalles = nil
	v.Total = 0
	for _, i := range req.Productos {
		p, ok := originales[i.ProductoID]
		var e error
		if !ok {
			p, e = s.Productos.Obtener(ctx, i.ProductoID)
		}
		if e != nil {
			return Venta{}, e
		}
		if !p.Vendible || p.Precio < 0 || p.Costo < 0 || (p.Precio > 0 && int64(i.Cantidad) > math.MaxInt64/p.Precio) {
			return Venta{}, ErrInvalido
		}
		sub := p.Precio * int64(i.Cantidad)
		if v.Total > math.MaxInt64-sub {
			return Venta{}, ErrInvalido
		}
		v.Total += sub
		v.Detalles = append(v.Detalles, Detalle{
			ProductoID:     i.ProductoID,
			SKU:            p.SKU,
			Nombre:         p.Nombre,
			Cantidad:       i.Cantidad,
			PrecioUnitario: p.Precio,
			CostoUnitario:  p.Costo,
			Subtotal:       sub,
		})
	}
	return v, nil
}

// Revision identifica el detalle que vio el operador antes de modificarlo
// para control de concurrencia optimista (X-Venta-Version).
func (v Venta) Revision() string {
	b, _ := json.Marshal(v.Detalles)
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

func (s Servicio) Editar(ctx context.Context, id, usuario, version string, items []Item) (Venta, error) {
	req, err := agrupar(Solicitud{Productos: items})
	if err != nil {
		return Venta{}, err
	}
	return s.Datos.Cambiar(ctx, id, version, CambioPendiente{
		Usuario:   usuario,
		Productos: req.Productos,
	}, func(v Venta) (Venta, error) {
		return s.calcular(ctx, v, req)
	})
}

func (s Servicio) Borrar(ctx context.Context, id, usuario, version string) error {
	_, err := s.Datos.Cambiar(ctx, id, version, CambioPendiente{
		Usuario: usuario,
		Borrar:  true,
	}, nil)
	return err
}
