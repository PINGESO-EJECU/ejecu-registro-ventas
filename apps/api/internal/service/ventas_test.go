package service

import (
	"context"
	"errors"
	"testing"
)

func TestEntradaInvalida(t *testing.T) {
	s := Servicio{}
	_, e := s.Crear(context.Background(), "usuario", "clave", Solicitud{})
	if !errors.Is(e, ErrInvalido) {
		t.Fatal(e)
	}
}

type catalogoEdicion map[string]Producto

func (c catalogoEdicion) Obtener(_ context.Context, id string) (Producto, error) {
	p, ok := c[id]
	if !ok {
		return Producto{}, ErrNoExiste
	}
	return p, nil
}

func TestRecalcularEdicion(t *testing.T) {
	s := Servicio{Productos: catalogoEdicion{"nuevo": {Nombre: "Lápiz", Precio: 500, Costo: 300, Vendible: true}}}
	original := Venta{MedioPago: "debito", Total: 2000, Detalles: []Detalle{
		{ProductoID: "anterior", PrecioUnitario: 1500, Cantidad: 1, Subtotal: 1500},
		{ProductoID: "retirado", PrecioUnitario: 500, Cantidad: 1, Subtotal: 500},
	}}
	req, err := normalizar(Solicitud{original.MedioPago, []Item{{"nuevo", 2}, {"anterior", 3}, {"nuevo", 1}}})
	if err != nil {
		t.Fatal(err)
	}
	v, err := s.calcular(t.Context(), original, req)
	if err != nil || v.Total != 6000 || len(v.Detalles) != 2 || v.Detalles[0].Subtotal != 4500 || v.Detalles[1].Nombre != "Lápiz" || v.Detalles[1].Cantidad != 3 {
		t.Fatalf("venta=%+v error=%v", v, err)
	}
}
