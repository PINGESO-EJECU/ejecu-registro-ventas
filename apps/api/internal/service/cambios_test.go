package service

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
)

type inventarioPrueba struct {
	saldo  map[string]int32
	claves map[string]bool
	perder string
}

func (i *inventarioPrueba) Mover(_ context.Context, clave, _, producto string, delta int32) (string, error) {
	if i.claves[clave] {
		return clave, nil
	}
	if delta > i.saldo[producto] {
		return "", ErrStock
	}
	i.saldo[producto] -= delta
	i.claves[clave] = true
	if producto == i.perder {
		i.perder = ""
		return "", ErrExterno
	}
	return clave, nil
}
func (i *inventarioPrueba) Reversa(ctx context.Context, clave, mov, producto string, n int32) error {
	if !i.claves[mov] {
		return ErrExterno
	}
	_, err := i.Mover(ctx, clave, "", producto, -n)
	return err
}

func TestCambioConRespuestaPerdida(t *testing.T) {
	i := &inventarioPrueba{map[string]int32{"a": 8, "b": 10}, map[string]bool{}, "a"}
	antes := []Detalle{{ProductoID: "a", Cantidad: 2}}
	despues := []Detalle{{ProductoID: "a", Cantidad: 1}, {ProductoID: "b", Cantidad: 3}}
	p := PlanStock{Pasos: Diferencias(antes, despues)}
	var diario []byte
	guardar := func() error { var err error; diario, err = json.Marshal(p); return err }
	if err := p.Ejecutar(t.Context(), i, "editar", guardar); !errors.Is(err, ErrExterno) {
		t.Fatal(err)
	}
	p = PlanStock{}
	if err := json.Unmarshal(diario, &p); err != nil {
		t.Fatal(err)
	}
	if err := p.Ejecutar(t.Context(), i, "editar", guardar); err != nil {
		t.Fatal(err)
	}
	if i.saldo["a"] != 9 || i.saldo["b"] != 7 {
		t.Fatal(i.saldo)
	}
	p = PlanStock{Pasos: Diferencias(despues, nil)}
	if err := p.Ejecutar(t.Context(), i, "borrar", guardar); err != nil {
		t.Fatal(err)
	}
	if i.saldo["a"] != 10 || i.saldo["b"] != 10 {
		t.Fatal(i.saldo)
	}
}

func TestFaltaDeStockRevierteSoloSalidasAdicionales(t *testing.T) {
	i := &inventarioPrueba{map[string]int32{"a": 8, "b": 0, "c": 7}, map[string]bool{}, ""}
	antes := []Detalle{{ProductoID: "a", Cantidad: 2}, {ProductoID: "c", Cantidad: 3}}
	despues := []Detalle{{ProductoID: "a", Cantidad: 5}, {ProductoID: "b", Cantidad: 1}}
	p := PlanStock{Pasos: Diferencias(antes, despues)}
	for range 2 {
		err := p.Ejecutar(t.Context(), i, "editar", func() error { return nil })
		if !errors.Is(err, ErrStock) || i.saldo["a"] != 8 || i.saldo["b"] != 0 || i.saldo["c"] != 7 {
			t.Fatal(err, i.saldo)
		}
	}
}
