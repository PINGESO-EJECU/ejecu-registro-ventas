package service

import "context"

// FichaProducto contiene los datos de producto que devuelve el proveedor oficial.
type FichaProducto struct {
	Nombre       string
	SKU          string
	Costo        int64
	PrecioVenta  *int64
	Activo       bool
	PermiteVenta bool
}

type FichasProductos interface {
	ObtenerFicha(context.Context, string) (FichaProducto, error)
}

type OpcionProducto struct {
	ID          string
	Nombre      string
	SKU         string
	PrecioVenta int64
}

type CatalogoProductos interface {
	ListarVendibles(context.Context) ([]OpcionProducto, error)
}

// ProductosConPrecio adapta la ficha oficial al modelo usado por ventas.
type ProductosConPrecio struct {
	Fichas FichasProductos
}

func (p ProductosConPrecio) Obtener(ctx context.Context, id string) (Producto, error) {
	if p.Fichas == nil {
		return Producto{}, ErrExterno
	}
	f, err := p.Fichas.ObtenerFicha(ctx, id)
	if err != nil {
		return Producto{}, err
	}
	if !f.Activo || !f.PermiteVenta {
		return Producto{}, ErrInvalido
	}
	if f.Nombre == "" || f.Costo < 0 || f.PrecioVenta == nil || *f.PrecioVenta <= 0 {
		return Producto{}, ErrExterno
	}
	return Producto{Nombre: f.Nombre, SKU: f.SKU, Costo: f.Costo, Precio: *f.PrecioVenta, Vendible: true}, nil
}

var _ Productos = ProductosConPrecio{}
