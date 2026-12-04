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
	Huella     string           `json:"-"`
}
type Producto struct {
	Nombre   string `json:"nombre"`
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
	Listar(context.Context, int32, int32) ([]Venta, error)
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
	Stock     Stock
}

func (s Servicio) Crear(ctx context.Context, usuario, clave string, req Solicitud) (Venta, error) {
	req, err := normalizar(req)
	if err != nil {
		return Venta{}, err
	}
	b, err := json.Marshal(req)
	if err != nil {
		return Venta{}, err
	}
	h := sha256.Sum256(b)
	huella := hex.EncodeToString(h[:])
	v, err := s.Datos.PorClave(ctx, usuario, clave)
	if errors.Is(err, ErrNoExiste) {
		v = Venta{VendedorID: usuario, MedioPago: req.MedioPago, Huella: huella, Detalles: make([]Detalle, 0, len(req.Productos))}
		v, err = s.calcular(ctx, v, req)
		if err != nil {
			return Venta{}, err
		}
		v, err = s.Datos.Crear(ctx, v, clave)
	}
	if err != nil {
		return Venta{}, err
	}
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
func (s Servicio) PorID(ctx context.Context, id string) (Venta, error) { return s.Datos.PorID(ctx, id) }
func (s Servicio) Listar(ctx context.Context, lim, off int32) ([]Venta, error) {
	return s.Datos.Listar(ctx, lim, off)
}

func normalizar(req Solicitud) (Solicitud, error) {
	switch req.MedioPago {
	case "efectivo", "debito", "credito", "transferencia":
	default:
		return Solicitud{}, ErrInvalido
	}
	return agrupar(req)
}
func agrupar(req Solicitud) (Solicitud, error) {
	if len(req.Productos) == 0 || len(req.Productos) > 100 {
		return Solicitud{}, ErrInvalido
	}
	agrupados := map[string]int64{}
	for _, i := range req.Productos {
		if i.Cantidad <= 0 || i.Cantidad > 1000000 {
			return Solicitud{}, ErrInvalido
		}
		agrupados[i.ProductoID] += int64(i.Cantidad)
		if agrupados[i.ProductoID] > 1000000 {
			return Solicitud{}, ErrInvalido
		}
	}
	req.Productos = make([]Item, 0, len(agrupados))
	for id, n := range agrupados {
		req.Productos = append(req.Productos, Item{id, int32(n)})
	}
	sort.Slice(req.Productos, func(i, j int) bool { return req.Productos[i].ProductoID < req.Productos[j].ProductoID })
	return req, nil
}

func (s Servicio) calcular(ctx context.Context, v Venta, req Solicitud) (Venta, error) {
	originales := map[string]Producto{}
	for _, d := range v.Detalles {
		originales[d.ProductoID] = Producto{d.Nombre, d.PrecioUnitario, d.CostoUnitario, true}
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
		if !p.Vendible || p.Precio < 0 || p.Costo < 0 || p.Precio > math.MaxInt64/int64(i.Cantidad) {
			return Venta{}, ErrInvalido
		}
		sub := p.Precio * int64(i.Cantidad)
		if v.Total > math.MaxInt64-sub {
			return Venta{}, ErrInvalido
		}
		v.Total += sub
		v.Detalles = append(v.Detalles, Detalle{i.ProductoID, p.Nombre, i.Cantidad, p.Precio, p.Costo, sub})
	}
	return v, nil
}

var ErrCambio = errors.New("la venta cambió o no está confirmada. Actualiza el listado")
var ErrBorrada = errors.New("la venta de esta clave fue eliminada")

// Revision identifica el detalle que vio el operador antes de modificarlo.
func (v Venta) Revision() string {
	b, _ := json.Marshal(v.Detalles)
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

func (s Servicio) Editar(ctx context.Context, id, usuario, version string, items []Item) (Venta, error) {
	for i := range items {
		items[i].ProductoID = strings.ToLower(items[i].ProductoID)
	}
	req, err := agrupar(Solicitud{Productos: items})
	if err != nil {
		return Venta{}, err
	}
	return s.Datos.Cambiar(ctx, id, version, CambioPendiente{Usuario: usuario, Productos: req.Productos}, func(v Venta) (Venta, error) { return s.calcular(ctx, v, req) })
}

func (s Servicio) Borrar(ctx context.Context, id, usuario, version string) error {
	_, err := s.Datos.Cambiar(ctx, id, version, CambioPendiente{Usuario: usuario, Borrar: true}, nil)
	return err
}
