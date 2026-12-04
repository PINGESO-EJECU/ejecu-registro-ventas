package service

import (
	"context"
	"errors"
	"fmt"
	"sort"
)

type StockCambios interface {
	Mover(ctx context.Context, clave, venta, producto string, delta int32) (string, error)
	Reversa(context.Context, string, string, string, int32) error
}

type CambioPendiente struct {
	Usuario   string `json:"usuario"`
	Borrar    bool   `json:"borrar"`
	Productos []Item `json:"productos"`
}

type PasoStock struct {
	Producto   string
	Delta      int32 // Positivo aumenta la cantidad vendida, negativo la devuelve.
	Movimiento string
	Revertido  bool
}

type PlanStock struct {
	Solicitud CambioPendiente
	Destino   Venta
	Pasos     []PasoStock
	Rechazado bool
}

func Diferencias(antes, despues []Detalle) []PasoStock {
	cantidades := map[string]int32{}
	for _, d := range antes {
		cantidades[d.ProductoID] -= d.Cantidad
	}
	for _, d := range despues {
		cantidades[d.ProductoID] += d.Cantidad
	}
	var pasos []PasoStock
	for id, n := range cantidades {
		if n != 0 {
			pasos = append(pasos, PasoStock{Producto: id, Delta: n})
		}
	}
	// Primero reservar los aumentos. Si faltan unidades, no se ha devuelto nada.
	sort.Slice(pasos, func(i, j int) bool {
		a, b := pasos[i], pasos[j]
		if (a.Delta > 0) != (b.Delta > 0) {
			return a.Delta > 0
		}
		return a.Producto < b.Producto
	})
	return pasos
}

// Cada paso tiene una clave estable incluso si Stock responde y falla el guardado local.
func (p *PlanStock) Ejecutar(ctx context.Context, stock StockCambios, id string, guardar func() error) error {
	if stock == nil {
		return ErrExterno
	}
	for i := range p.Pasos {
		paso := &p.Pasos[i]
		if p.Rechazado {
			break
		}
		if paso.Movimiento != "" {
			continue
		}
		mov, err := stock.Mover(ctx, fmt.Sprintf("cambio-%s:%d", id, i), p.Destino.ID, paso.Producto, paso.Delta)
		if errors.Is(err, ErrStock) && paso.Delta > 0 {
			p.Rechazado = true
		} else if err != nil || mov == "" {
			return ErrExterno
		} else {
			paso.Movimiento = mov
		}
		if err := guardar(); err != nil {
			return err
		}
	}
	if !p.Rechazado {
		return nil
	}
	return p.compensar(ctx, stock, id, guardar)
}
func (p *PlanStock) compensar(ctx context.Context, stock StockCambios, id string, guardar func() error) error {
	for i := len(p.Pasos) - 1; i >= 0; i-- {
		paso := &p.Pasos[i]
		if paso.Movimiento == "" || paso.Revertido {
			continue
		}
		if err := stock.Reversa(ctx, fmt.Sprintf("cambio-%s:reversa:%d", id, i), paso.Movimiento, paso.Producto, paso.Delta); err != nil {
			return ErrExterno
		}
		paso.Revertido = true
		if err := guardar(); err != nil {
			return err
		}
	}
	return ErrStock
}

var ErrPendiente = errors.New("hay un cambio pendiente. Actualiza el listado y reintenta con el usuario que inició el cambio")
