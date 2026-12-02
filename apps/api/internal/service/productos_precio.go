package service

import "context"

// FichaProducto contiene únicamente datos que pertenecen al proveedor de Productos.
// El costo no es el precio comercial.
type FichaProducto struct {
	Nombre       string
	SKU          string
	Costo        int64
	Activo       bool
	PermiteVenta bool
}

type FichasProductos interface {
	ObtenerFicha(context.Context, string) (FichaProducto, error)
}

// PreciosVenta se implementará contra la fuente comercial acordada entre grupos.
// Si no existe un precio confirmado, el proveedor debe devolver un error.
type PreciosVenta interface {
	ObtenerPrecio(context.Context, string) (int64, error)
}

// ProductosConPrecio compone dos fuentes independientes sin cambiar el contrato de ventas.
// No se conecta al arranque hasta que se confirme el contrato de precios.
type ProductosConPrecio struct {
	Fichas  FichasProductos
	Precios PreciosVenta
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
	if f.Nombre == "" || f.Costo < 0 || p.Precios == nil {
		return Producto{}, ErrExterno
	}
	precio, err := p.Precios.ObtenerPrecio(ctx, id)
	if err != nil || precio < 0 {
		return Producto{}, ErrExterno
	}
	return Producto{Nombre: f.Nombre, Costo: f.Costo, Precio: precio, Vendible: true}, nil
}

var _ Productos = ProductosConPrecio{}
