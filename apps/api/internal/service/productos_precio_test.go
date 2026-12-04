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

type precioPrueba struct {
	valor    int64
	err      error
	llamadas int
	id       string
}

func (p *precioPrueba) ObtenerPrecio(_ context.Context, id string) (int64, error) {
	p.llamadas++
	p.id = id
	return p.valor, p.err
}

type casoPrecio struct {
	nombre     string
	ficha      FichaProducto
	errorFicha error
	precio     *precioPrueba
	esperado   error
	llamadas   int
}

func TestProductosConPrecio(t *testing.T) {
	f := FichaProducto{Nombre: "Cuaderno", SKU: "LIB-001", Costo: 900, Activo: true, PermiteVenta: true}
	for _, caso := range []casoPrecio{
		{"precio_distinto_del_costo", f, nil, &precioPrueba{valor: 1500}, nil, 1},
		{"precio_cero_explicito", f, nil, &precioPrueba{}, nil, 1},
		{"sin_proveedor_precio", f, nil, nil, ErrExterno, 0},
		{"precio_no_disponible", f, nil, &precioPrueba{err: ErrNoExiste}, ErrExterno, 1},
		{"precio_negativo", f, nil, &precioPrueba{valor: -1}, ErrExterno, 1},
		{"no_vendible", FichaProducto{Activo: true}, nil, &precioPrueba{}, ErrInvalido, 0},
		{"inactivo", FichaProducto{PermiteVenta: true}, nil, &precioPrueba{}, ErrInvalido, 0},
		{"producto_inexistente", f, ErrNoExiste, &precioPrueba{}, ErrNoExiste, 0},
	} {
		t.Run(caso.nombre, caso.verificar)
	}
}

func (caso casoPrecio) verificar(t *testing.T) {
	p := ProductosConPrecio{Fichas: fichasPrueba{caso.ficha, caso.errorFicha}}
	if caso.precio != nil {
		p.Precios = caso.precio
	}
	v, err := p.Obtener(context.Background(), "producto")
	if !errors.Is(err, caso.esperado) {
		t.Fatalf("error=%v, esperado=%v", err, caso.esperado)
	}
	if caso.precio != nil && caso.precio.llamadas != caso.llamadas {
		t.Fatal("llamadas de precio incorrectas")
	}
	if err == nil && (v.Precio != caso.precio.valor || v.Costo != 900 || !v.Vendible || caso.precio.id != "producto") {
		t.Fatalf("producto incorrecto: %+v", v)
	}
	if err != nil && v != (Producto{}) {
		t.Fatal("no entregar producto si no hay precio o autorización de venta")
	}
}
