package service

import (
	"context"
	"errors"
	"reflect"
	"testing"
)

type diarioPrueba struct {
	filas       []MovimientoVenta
	fallaEstado string
}

func (d *diarioPrueba) ConVenta(ctx context.Context, _ string, f func(DiarioVenta) error) error {
	return f(d)
}
func (d *diarioPrueba) Movimientos(context.Context) ([]MovimientoVenta, error) {
	return append([]MovimientoVenta(nil), d.filas...), nil
}
func (d *diarioPrueba) Guardar(_ context.Context, m MovimientoVenta) error {
	if d.fallaEstado == m.Estado {
		d.fallaEstado = ""
		return ErrExterno
	}
	for i := range d.filas {
		if d.filas[i].ProductoID == m.ProductoID {
			d.filas[i] = m
			return nil
		}
	}
	return ErrExterno
}

type proveedorPrueba struct {
	llamadas      []string
	salidas       map[string]string
	reversas      map[string]bool
	rechazar      string
	perderSalida  string
	perderReversa bool
}

func (p *proveedorPrueba) Salida(_ context.Context, clave, _, producto string, _ int32) (string, error) {
	p.llamadas = append(p.llamadas, clave)
	if id := p.salidas[clave]; id != "" {
		return id, nil
	}
	if producto == p.rechazar {
		return "", ErrStock
	}
	id := "mov-" + producto
	p.salidas[clave] = id
	if producto == p.perderSalida {
		p.perderSalida = ""
		return "", ErrExterno
	}
	return id, nil
}
func (p *proveedorPrueba) Reversa(_ context.Context, clave, original, producto string, _ int32) error {
	p.llamadas = append(p.llamadas, clave)
	if original != "mov-"+producto {
		return ErrExterno
	}
	if p.reversas[clave] {
		return nil
	}
	p.reversas[clave] = true
	if p.perderReversa {
		p.perderReversa = false
		return ErrExterno
	}
	return nil
}
func prepararMovimientos() (CoordinadorStock, *diarioPrueba, *proveedorPrueba, []Item) {
	items := []Item{{"a", 2}, {"b", 3}, {"c", 1}}
	d := &diarioPrueba{filas: []MovimientoVenta{{"a", 2, salidaPendiente, ""}, {"b", 3, salidaPendiente, ""}, {"c", 1, salidaPendiente, ""}}}
	p := &proveedorPrueba{salidas: map[string]string{}, reversas: map[string]bool{}}
	return CoordinadorStock{d, p}, d, p, items
}
func TestMovimientosConfirmaSinDuplicar(t *testing.T) {
	c, _, p, items := prepararMovimientos()
	for i := 0; i < 2; i++ {
		if err := c.Descontar(context.Background(), "venta-1", items); err != nil {
			t.Fatal(err)
		}
	}
	if len(p.llamadas) != 3 || len(p.salidas) != 3 || len(p.reversas) != 0 {
		t.Fatal(p.llamadas)
	}
}
func TestMovimientosCompensaFalloParcial(t *testing.T) {
	c, d, p, items := prepararMovimientos()
	p.rechazar = "c"
	for i := 0; i < 2; i++ {
		if err := c.Descontar(context.Background(), "venta-1", items); !errors.Is(err, ErrStock) {
			t.Fatal(err)
		}
	}
	esperado := []string{"venta-1:salida:a", "venta-1:salida:b", "venta-1:salida:c", "venta-1:reversa:b", "venta-1:reversa:a"}
	if !reflect.DeepEqual(p.llamadas, esperado) || d.filas[0].Estado != reversaAplicada || d.filas[1].Estado != reversaAplicada || d.filas[2].Estado != salidaRechazada {
		t.Fatal(p.llamadas, d.filas)
	}
}
func TestMovimientosRecuperaSalidaPerdida(t *testing.T) {
	c, d, p, items := prepararMovimientos()
	p.perderSalida = "b"
	if err := c.Descontar(context.Background(), "venta-1", items); !errors.Is(err, ErrExterno) {
		t.Fatal(err)
	}
	if d.filas[1].Estado != salidaIncierta || len(p.salidas) != 2 {
		t.Fatal(d.filas, p.salidas)
	}
	if err := c.Descontar(context.Background(), "venta-1", items); err != nil {
		t.Fatal(err)
	}
	if len(p.salidas) != 3 || len(p.llamadas) != 4 || p.llamadas[1] != p.llamadas[2] {
		t.Fatal(p.llamadas)
	}
}
func TestMovimientosRecuperaReversaPerdida(t *testing.T) {
	c, d, p, items := prepararMovimientos()
	p.rechazar = "c"
	p.perderReversa = true
	if err := c.Descontar(context.Background(), "venta-1", items); !errors.Is(err, ErrExterno) {
		t.Fatal(err)
	}
	if d.filas[1].Estado != reversaIncierta {
		t.Fatal(d.filas)
	}
	if err := c.Descontar(context.Background(), "venta-1", items); !errors.Is(err, ErrStock) {
		t.Fatal(err)
	}
	if len(p.reversas) != 2 || len(p.salidas) != 2 || p.llamadas[3] != p.llamadas[4] {
		t.Fatal(p.llamadas)
	}
}
func TestMovimientosFallaGuardandoSalida(t *testing.T) {
	c, d, p, items := prepararMovimientos()
	d.fallaEstado = salidaAplicada
	if err := c.Descontar(context.Background(), "venta-1", items); !errors.Is(err, ErrExterno) {
		t.Fatal(err)
	}
	if d.filas[0].Estado != salidaIncierta {
		t.Fatal(d.filas)
	}
	if err := c.Descontar(context.Background(), "venta-1", items); err != nil {
		t.Fatal(err)
	}
	if len(p.salidas) != 3 || p.llamadas[0] != p.llamadas[1] {
		t.Fatal(p.llamadas)
	}
}
func TestMovimientosRechazoTrasIncertidumbre(t *testing.T) {
	c, d, p, items := prepararMovimientos()
	d.filas[1].Estado = salidaIncierta
	d.filas[0].Estado = salidaAplicada
	d.filas[0].MovimientoID = "mov-a"
	p.rechazar = "b"
	if err := c.Descontar(context.Background(), "venta-1", items); !errors.Is(err, ErrExterno) {
		t.Fatal(err)
	}
	if len(p.reversas) != 0 || d.filas[1].Estado != salidaIncierta || len(p.llamadas) != 1 {
		t.Fatal(d.filas, p.llamadas)
	}
}
func TestMovimientosDiarioInconsistente(t *testing.T) {
	c, d, p, items := prepararMovimientos()
	d.filas[1].Cantidad = 999
	if err := c.Descontar(context.Background(), "venta-1", items); !errors.Is(err, ErrExterno) {
		t.Fatal(err)
	}
	if len(p.llamadas) != 0 {
		t.Fatal(p.llamadas)
	}
}

func TestDiarioInconsistenteNoTocaStock(t *testing.T) {
	for _, estado := range []string{"desconocido", salidaAplicada, reversaIncierta, salidaIncierta} {
		c, d, p, items := prepararMovimientos()
		d.filas[0].Estado = estado
		d.filas[1].Estado = salidaRechazada
		if err := c.Descontar(t.Context(), "venta-1", items); !errors.Is(err, ErrExterno) || len(p.llamadas) != 0 {
			t.Fatal(estado, err)
		}
	}
}

func TestFalloDiarioDetieneCompensacion(t *testing.T) {
	for _, estado := range []string{salidaIncierta, salidaRechazada, reversaIncierta, reversaAplicada} {
		c, d, p, items := prepararMovimientos()
		p.rechazar = "b"
		d.fallaEstado = estado
		if err := c.Descontar(t.Context(), "venta-1", items); !errors.Is(err, ErrExterno) {
			t.Fatal(estado, err)
		}
		if len(p.salidas) > 1 || len(p.reversas) > 1 {
			t.Fatal(p)
		}
	}
}
