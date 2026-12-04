package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math"
	"sort"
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
	ID         string    `json:"id" format:"uuid"`
	VendedorID string    `json:"vendedor_id" format:"uuid"`
	Fecha      time.Time `json:"fecha"`
	MedioPago  string    `json:"medio_pago"`
	Estado     string    `json:"estado"`
	Total      int64     `json:"total"`
	Detalles   []Detalle `json:"detalles"`
	Huella     string    `json:"-"`
	EditadoPor string    `json:"-"`
}
type Producto struct {
	Nombre   string `json:"nombre"`
	Precio   int64  `json:"precio_venta"`
	Costo    int64  `json:"costo"`
	Vendible bool   `json:"vendible"`
}
type Datos interface {
	PorClave(context.Context, string, string) (Venta, error)
	Crear(context.Context, Venta, string) (Venta, error)
	Estado(context.Context, Venta, string) (Venta, error)
	PorID(context.Context, string) (Venta, error)
	Listar(context.Context, int32, int32) ([]Venta, error)
	Eliminar(context.Context, string) (Venta, error)
	Actualizar(context.Context, string, func(Venta) (Venta, error)) (Venta, error)
}
type Productos interface {
	Obtener(context.Context, string) (Producto, error)
}
type Stock interface {
	Mover(context.Context, string, string, Item, string) error
}
type Servicio struct {
	Datos     Datos
	Productos Productos
	Stock     Stock
}

func (s Servicio) Crear(ctx context.Context, usuario, clave string, req Solicitud) (Venta, error) {
	if len(req.Productos) == 0 || len(req.Productos) > 100 {
		return Venta{}, ErrInvalido
	}
	switch req.MedioPago {
	case "efectivo", "debito", "credito", "transferencia":
	default:
		return Venta{}, ErrInvalido
	}
	agrupados := map[string]int64{}
	for _, i := range req.Productos {
		if i.Cantidad <= 0 || i.Cantidad > 1000000 {
			return Venta{}, ErrInvalido
		}
		agrupados[i.ProductoID] += int64(i.Cantidad)
		if agrupados[i.ProductoID] > 1000000 {
			return Venta{}, ErrInvalido
		}
	}
	req.Productos = make([]Item, 0, len(agrupados))
	for id, n := range agrupados {
		req.Productos = append(req.Productos, Item{id, int32(n)})
	}
	sort.Slice(req.Productos, func(i, j int) bool { return req.Productos[i].ProductoID < req.Productos[j].ProductoID })
	b, err := json.Marshal(req)
	if err != nil {
		return Venta{}, err
	}
	h := sha256.Sum256(b)
	huella := hex.EncodeToString(h[:])
	v, err := s.Datos.PorClave(ctx, usuario, clave)
	if errors.Is(err, ErrNoExiste) {
		v = Venta{VendedorID: usuario, MedioPago: req.MedioPago, Huella: huella, Detalles: make([]Detalle, 0, len(req.Productos))}
		for _, i := range req.Productos {
			p, e := s.Productos.Obtener(ctx, i.ProductoID)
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
	aplicados := make([]Item, 0, len(req.Productos))
	for _, item := range req.Productos {
		err = s.Stock.Mover(ctx, "venta-"+v.ID, "salida", item, v.ID)
		if err != nil {
			break
		}
		aplicados = append(aplicados, item)
	}
	if errors.Is(err, ErrStock) {
		compensacionError := false
		for i := len(aplicados)-1; i >= 0; i-- {
			if e := s.Stock.Mover(ctx, "venta-"+v.ID+"-rollback", "entrada", aplicados[i], v.ID); e != nil { compensacionError = true }
		}
		if compensacionError { return Venta{}, ErrExterno }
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
func (s Servicio) Editar(ctx context.Context, id, usuario, clave string, req Solicitud) (Venta, error) {
	productos, err := normalizarSolicitud(&req, clave)
	if err != nil {
		return Venta{}, err
	}
	b, err := json.Marshal(req)
	if err != nil {
		return Venta{}, err
	}
	h := sha256.Sum256(b)
	huella := hex.EncodeToString(h[:])
	return s.Datos.Actualizar(ctx, id, func(anterior Venta) (Venta, error) {
		if anterior.Estado != "confirmada" {
			return Venta{}, ErrConflicto
		}
		if anterior.Huella == huella {
			return anterior, nil
		}
		porID := make(map[string]Detalle, len(anterior.Detalles))
		for _, d := range anterior.Detalles {
			porID[d.ProductoID] = d
		}
		nueva := Venta{ID: anterior.ID, VendedorID: anterior.VendedorID, Fecha: anterior.Fecha, Estado: anterior.Estado, MedioPago: req.MedioPago, Huella: huella, EditadoPor: usuario, Detalles: make([]Detalle, 0, len(productos))}
		for _, i := range productos {
			d, existe := porID[i.ProductoID]
			if !existe {
				p, e := s.Productos.Obtener(ctx, i.ProductoID)
				if e != nil {
					return Venta{}, e
				}
				if !p.Vendible || p.Precio < 0 || p.Costo < 0 {
					return Venta{}, ErrInvalido
				}
				d = Detalle{ProductoID: i.ProductoID, Nombre: p.Nombre, PrecioUnitario: p.Precio, CostoUnitario: p.Costo}
			}
			if d.PrecioUnitario > math.MaxInt64/int64(i.Cantidad) {
				return Venta{}, ErrInvalido
			}
			d.Cantidad = i.Cantidad
			d.Subtotal = d.PrecioUnitario * int64(i.Cantidad)
			if nueva.Total > math.MaxInt64-d.Subtotal {
				return Venta{}, ErrInvalido
			}
			nueva.Total += d.Subtotal
			nueva.Detalles = append(nueva.Detalles, d)
		}
		anteriores := cantidades(anterior.Detalles)
		despues := cantidades(nueva.Detalles)
		orden := clavesCantidad(anteriores, despues)
		sort.Slice(orden, func(i, j int) bool {
			deltaI := despues[orden[i]] - anteriores[orden[i]]
			deltaJ := despues[orden[j]] - anteriores[orden[j]]
			if (deltaI > 0) != (deltaJ > 0) {
				return deltaI > 0
			}
			return orden[i] < orden[j]
		})
		type movimientoAplicado struct {
			tipo string
			item Item
		}
		aplicados := make([]movimientoAplicado, 0)
		for _, productoID := range orden {
			delta := despues[productoID] - anteriores[productoID]
			if delta == 0 {
				continue
			}
			tipo := "salida"
			if delta < 0 {
				tipo = "entrada"
				delta = -delta
			}
			if delta > 1000000 {
				return Venta{}, ErrInvalido
			}
			item := Item{ProductoID: productoID, Cantidad: int32(delta)}
			if e := s.Stock.Mover(ctx, "edicion-"+clave, tipo, item, anterior.ID); e != nil {
				if errors.Is(e, ErrStock) {
					compensacionError := false
					for i := len(aplicados) - 1; i >= 0; i-- {
						inverso := "entrada"
						if aplicados[i].tipo == "entrada" {
							inverso = "salida"
						}
						if ce := s.Stock.Mover(ctx, "edicion-"+clave+"-rollback", inverso, aplicados[i].item, anterior.ID); ce != nil {
							compensacionError = true
						}
					}
					if compensacionError {
						return Venta{}, ErrExterno
					}
				}
				return Venta{}, e
			}
			aplicados = append(aplicados, movimientoAplicado{tipo, item})
		}
		return nueva, nil
	})
}

func normalizarSolicitud(req *Solicitud, clave string) ([]Item, error) {
	if len(clave) < 8 || len(clave) > 128 {
		return nil, ErrInvalido
	}
	if len(req.Productos) == 0 || len(req.Productos) > 100 {
		return nil, ErrInvalido
	}
	switch req.MedioPago {
	case "efectivo", "debito", "credito", "transferencia":
	default:
		return nil, ErrInvalido
	}
	agrupados := map[string]int64{}
	for _, i := range req.Productos {
		if i.Cantidad <= 0 || i.Cantidad > 1000000 {
			return nil, ErrInvalido
		}
		agrupados[i.ProductoID] += int64(i.Cantidad)
		if agrupados[i.ProductoID] > 1000000 {
			return nil, ErrInvalido
		}
	}
	items := make([]Item, 0, len(agrupados))
	for id, n := range agrupados {
		items = append(items, Item{id, int32(n)})
	}
	sort.Slice(items, func(i, j int) bool { return items[i].ProductoID < items[j].ProductoID })
	req.Productos = items
	return items, nil
}
func cantidades(ds []Detalle) map[string]int64 {
	m := map[string]int64{}
	for _, d := range ds {
		m[d.ProductoID] = int64(d.Cantidad)
	}
	return m
}
func clavesCantidad(ms ...map[string]int64) []string {
	set := map[string]bool{}
	for _, m := range ms {
		for k := range m {
			set[k] = true
		}
	}
	r := make([]string, 0, len(set))
	for k := range set {
		r = append(r, k)
	}
	sort.Strings(r)
	return r
}
	func (s Servicio) PorID(ctx context.Context, id string) (Venta, error) { return s.Datos.PorID(ctx, id) }
func (s Servicio) Listar(ctx context.Context, lim, off int32) ([]Venta, error) {
	return s.Datos.Listar(ctx, lim, off)
}
func (s Servicio) Eliminar(ctx context.Context, id string) (Venta, error) {
	return s.Datos.Eliminar(ctx, id)
}
