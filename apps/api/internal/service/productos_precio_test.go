package service

import (
	"context"
	"errors"
	"testing"
)

type fichasPrueba struct {
	ficha FichaProducto
	err   error
}

func (f fichasPrueba) ObtenerFicha(context.Context, string) (FichaProducto, error) {
	return f.ficha, f.err
}

type casoPrecio struct {
	nombre     string
	ficha      FichaProducto
	errorFicha error
	esperado   error
}

func TestProductosConPrecio(t *testing.T) {
	precio := int64(1500)
	f := FichaProducto{Nombre: "Cuaderno", SKU: "LIB-001", Costo: 900, PrecioVenta: &precio, Activo: true, PermiteVenta: true}
	for _, caso := range []casoPrecio{
		{"precio_del_contrato", f, nil, nil},
		{"precio_cero", FichaProducto{Nombre: "Muestra", Costo: 0, PrecioVenta: new(int64), Activo: true, PermiteVenta: true}, nil, ErrExterno},
		{"sin_precio", FichaProducto{Nombre: "Cuaderno", Costo: 900, Activo: true, PermiteVenta: true}, nil, ErrExterno},
		{"no_vendible", FichaProducto{Activo: true}, nil, ErrInvalido},
		{"inactivo", FichaProducto{PermiteVenta: true}, nil, ErrInvalido},
		{"producto_inexistente", f, ErrNoExiste, ErrNoExiste},
	} {
		t.Run(caso.nombre, caso.verificar)
	}
}

func (caso casoPrecio) verificar(t *testing.T) {
	p := ProductosConPrecio{Fichas: fichasPrueba{caso.ficha, caso.errorFicha}}
	v, err := p.Obtener(context.Background(), "producto")
	if !errors.Is(err, caso.esperado) {
		t.Fatalf("error=%v, esperado=%v", err, caso.esperado)
	}
	if err == nil && (v.Precio != 1500 || v.Costo != 900 || !v.Vendible) {
		t.Fatalf("producto incorrecto: %+v", v)
	}
	if err != nil && v != (Producto{}) {
		t.Fatal("no entregar producto si no hay precio o autorización de venta")
	}
}
