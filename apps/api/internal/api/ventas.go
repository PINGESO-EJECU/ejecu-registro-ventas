package api

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"registro-ventas/internal/service"
)

const (
	rutaVenta           = "/api/ventas/{id}"
	permisoVentasOperar = "ventas:operar"
)

type Entrada struct {
	Clave string `header:"Idempotency-Key" required:"true" minLength:"1" maxLength:"128"`
	Body  service.Solicitud
}
type Salida struct{ Body service.Venta }
type Consulta struct {
	ID string `path:"id" format:"uuid"`
}
type Paginacion struct {
	Desde  string `query:"desde" doc:"Inicio del intervalo, inclusivo (RFC 3339)"`
	Hasta  string `query:"hasta" doc:"Fin del intervalo, exclusivo (RFC 3339)"`
	Pagina int32  `query:"pagina" default:"1" minimum:"1"`
	Tamano int32  `query:"tamano" default:"50" minimum:"1" maximum:"200"`
}
type Lista struct{ Body service.PaginaVentas }
type claveUsuario struct{}

func ConUsuario(ctx context.Context, u string) context.Context {
	return context.WithValue(ctx, claveUsuario{}, u)
}
func problema(e error) error {
	switch {
	case errors.Is(e, service.ErrInvalido):
		return huma.Error422UnprocessableEntity(e.Error())
	case errors.Is(e, service.ErrNoExiste):
		return huma.Error404NotFound(e.Error())
	case errors.Is(e, service.ErrPendiente), errors.Is(e, service.ErrCambio), errors.Is(e, service.ErrBorrada), errors.Is(e, service.ErrConflicto), errors.Is(e, service.ErrStock):
		return huma.Error409Conflict(e.Error())
	case errors.Is(e, service.ErrExterno):
		return huma.Error503ServiceUnavailable(e.Error())
	default:
		return huma.Error500InternalServerError("error interno")
	}
}
func Registrar(a huma.API, s service.Servicio, auth Autenticacion) {
	registrarCambios(a, s, auth)
	crear := auth.proteger(a, permisoVentasOperar, huma.Operation{
		OperationID: "crear-venta", Method: http.MethodPost, Path: "/api/ventas",
		DefaultStatus: http.StatusCreated, Errors: []int{401, 403, 404, 409, 422, 503},
	})
	huma.Register(a, crear, func(ctx context.Context, in *Entrada) (*Salida, error) {
		u, _ := ctx.Value(claveUsuario{}).(string)
		v, e := s.Crear(ctx, u, in.Clave, in.Body)
		if e != nil {
			return nil, problema(e)
		}
		return &Salida{v}, nil
	})
	consultar := auth.proteger(a, "ventas:consultar", huma.Operation{
		OperationID: "consultar-venta", Method: http.MethodGet, Path: rutaVenta,
		Errors: []int{401, 403, 404},
	})
	huma.Register(a, consultar, func(ctx context.Context, in *Consulta) (*Salida, error) {
		v, e := s.PorID(ctx, in.ID)
		if e != nil {
			return nil, problema(e)
		}
		return &Salida{v}, nil
	})
	listar := auth.proteger(a, "ventas:consultar", huma.Operation{
		OperationID: "listar-ventas", Method: http.MethodGet, Path: "/api/ventas",
		Errors: []int{401, 403, 422},
	})
	huma.Register(a, listar, func(ctx context.Context, in *Paginacion) (*Lista, error) {
		filtro := service.FiltroVentas{Pagina: in.Pagina, Tamano: in.Tamano}
		if in.Desde != "" {
			t, err := time.Parse(time.RFC3339Nano, in.Desde)
			if err != nil {
				return nil, huma.Error422UnprocessableEntity("parámetro 'desde' inválido: debe ser RFC 3339")
			}
			filtro.Desde = &t
		}
		if in.Hasta != "" {
			t, err := time.Parse(time.RFC3339Nano, in.Hasta)
			if err != nil {
				return nil, huma.Error422UnprocessableEntity("parámetro 'hasta' inválido: debe ser RFC 3339")
			}
			filtro.Hasta = &t
		}
		if filtro.Desde != nil && filtro.Hasta != nil && !filtro.Hasta.After(*filtro.Desde) {
			return nil, huma.Error422UnprocessableEntity("'hasta' debe ser posterior a 'desde'")
		}
		v, e := s.Listar(ctx, filtro)
		if e != nil {
			return nil, problema(e)
		}
		return &Lista{v}, nil
	})
}

type Cambio struct {
	ID      string `path:"id" format:"uuid"`
	Version string `header:"X-Venta-Version" required:"true" minLength:"1"`
}
type Edicion struct {
	Productos []service.Item `json:"productos" minItems:"1" maxItems:"100"`
}
type EditarEntrada struct {
	Cambio
	Body Edicion
}
type Precio struct {
	Nombre string `json:"nombre"`
	Precio int64  `json:"precio_venta"`
}
type PrecioSalida struct{ Body Precio }

type ProductoCatalogo struct {
	ID          string `json:"id"`
	Nombre      string `json:"nombre"`
	SKU         string `json:"sku"`
	PrecioVenta int64  `json:"precio_venta"`
}
type CatalogoSalida struct{ Body []ProductoCatalogo }

func registrarCambios(a huma.API, s service.Servicio, auth Autenticacion) {
	catalogo := auth.proteger(a, permisoVentasOperar, huma.Operation{
		OperationID: "listar-productos-venta", Method: http.MethodGet, Path: "/api/catalogo/productos",
		Summary: "Lista productos vendibles del catálogo de Productos",
		Errors:  []int{401, 403, 503},
	})
	huma.Register(a, catalogo, func(ctx context.Context, _ *struct{}) (*CatalogoSalida, error) {
		if s.Catalogo == nil {
			return nil, huma.Error503ServiceUnavailable("Catálogo de productos no disponible")
		}
		opciones, err := s.Catalogo.ListarVendibles(ctx)
		if err != nil {
			return nil, huma.Error503ServiceUnavailable("No se pudo consultar Productos")
		}
		productos := make([]ProductoCatalogo, 0, len(opciones))
		for _, producto := range opciones {
			productos = append(productos, ProductoCatalogo{
				ID: producto.ID, Nombre: producto.Nombre, SKU: producto.SKU, PrecioVenta: producto.PrecioVenta,
			})
		}
		return &CatalogoSalida{Body: productos}, nil
	})

	op := func(id, method, path string) huma.Operation {
		return auth.proteger(a, permisoVentasOperar, huma.Operation{OperationID: id, Method: method, Path: path, Errors: []int{401, 403, 404, 409, 422, 503}})
	}
	huma.Register(a, op("precio-producto", http.MethodGet, "/api/ventas/productos/{id}"), func(ctx context.Context, in *Consulta) (*PrecioSalida, error) {
		p, e := s.Productos.Obtener(ctx, in.ID)
		if e != nil {
			return nil, problema(e)
		}
		if !p.Vendible || p.Precio <= 0 {
			return nil, problema(service.ErrInvalido)
		}
		return &PrecioSalida{Precio{p.Nombre, p.Precio}}, nil
	})
	huma.Register(a, op("editar-venta", http.MethodPut, rutaVenta), func(ctx context.Context, in *EditarEntrada) (*Salida, error) {
		u, _ := ctx.Value(claveUsuario{}).(string)
		v, e := s.Editar(ctx, in.ID, u, in.Version, in.Body.Productos)
		if e != nil {
			return nil, problema(e)
		}
		return &Salida{v}, nil
	})
	huma.Register(a, op("borrar-venta", http.MethodDelete, rutaVenta), func(ctx context.Context, in *Cambio) (*struct{}, error) {
		u, _ := ctx.Value(claveUsuario{}).(string)
		if e := s.Borrar(ctx, in.ID, u, in.Version); e != nil {
			return nil, problema(e)
		}
		return nil, nil
	})
}
