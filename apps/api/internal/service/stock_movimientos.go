package service

import (
	"context"
	"errors"
)

// MovimientoVenta es el progreso durable de una salida y su posible reversa.
// El repositorio debe crear estas filas desde los detalles persistidos de la venta.
type MovimientoVenta struct {
	ProductoID   string
	Cantidad     int32
	Estado       string
	MovimientoID string
}

const (
	salidaPendiente = "pendiente"
	salidaIncierta  = "enviando"
	salidaAplicada  = "aplicada"
	salidaRechazada = "rechazada"
	reversaIncierta = "revirtiendo"
	reversaAplicada = "revertida"
)

// DiarioVenta conserva el progreso incluso si se pierde la respuesta o el proceso.
// Guardar debe confirmar cada cambio de forma durable antes de devolver nil.
type DiarioVenta interface {
	Movimientos(context.Context) ([]MovimientoVenta, error)
	Guardar(context.Context, MovimientoVenta) error
}

// DiarioStock debe excluir ejecuciones concurrentes de la misma venta, incluso
// entre instancias del backend. El bloqueo no debe revertir los Guardar previos.
type DiarioStock interface {
	ConVenta(context.Context, string, func(DiarioVenta) error) error
}

// ProveedorMovimientos representa el contrato individual de Stock.
// ErrStock solo se devuelve cuando el proveedor confirma que no aplicó la salida.
// Un conflicto de clave, timeout o respuesta inválida debe ser ErrExterno.
type ProveedorMovimientos interface {
	Salida(context.Context, string, string, string, int32) (string, error)
	Reversa(context.Context, string, string, string, int32) error
}

// CoordinadorStock implementa Stock. No usa SQL ni HTTP directamente.
// Se conecta con un diario PostgreSQL durable y el adaptador individual.
type CoordinadorStock struct {
	Diario    DiarioStock
	Proveedor ProveedorMovimientos
}

func (c CoordinadorStock) Descontar(ctx context.Context, clave string, items []Item) error {
	return c.Diario.ConVenta(ctx, clave, func(d DiarioVenta) error {
		movimientos, err := d.Movimientos(ctx)
		if err != nil {
			return err
		}
		if len(items) == 0 || len(movimientos) != len(items) {
			return ErrExterno
		}
		esperados := make(map[string]int32, len(items))
		for _, item := range items {
			if item.Cantidad <= 0 || esperados[item.ProductoID] != 0 {
				return ErrExterno
			}
			esperados[item.ProductoID] = item.Cantidad
		}
		compensar := false
		for _, m := range movimientos {
			if esperados[m.ProductoID] != m.Cantidad || m.Cantidad <= 0 {
				return ErrExterno
			}
			delete(esperados, m.ProductoID)
			switch m.Estado {
			case salidaPendiente, salidaIncierta:
			case salidaAplicada:
				if m.MovimientoID == "" {
					return ErrExterno
				}
			case salidaRechazada:
				compensar = true
			case reversaIncierta, reversaAplicada:
				if m.MovimientoID == "" {
					return ErrExterno
				}
				compensar = true
			default:
				return ErrExterno
			}
		}
		// No iniciar más salidas si ya se tomó la decisión durable de compensar.
		if !compensar {
			for i := range movimientos {
				m := &movimientos[i]
				if m.Estado == salidaAplicada {
					continue
				}
				previoIncierto := m.Estado == salidaIncierta
				m.Estado = salidaIncierta
				if err := d.Guardar(ctx, *m); err != nil {
					return err
				}
				id, err := c.Proveedor.Salida(ctx, clave+":salida:"+m.ProductoID, clave, m.ProductoID, m.Cantidad)
				if errors.Is(err, ErrStock) && !previoIncierto {
					m.Estado = salidaRechazada
					if err := d.Guardar(ctx, *m); err != nil {
						return err
					}
					compensar = true
					break
				}
				// Un rechazo después de una respuesta perdida no prueba por sí solo
				// que no haya existido un descuento. Se requiere reconciliación.
				if err != nil || id == "" {
					return ErrExterno
				}
				m.Estado, m.MovimientoID = salidaAplicada, id
				if err := d.Guardar(ctx, *m); err != nil {
					return err
				}
			}
		}
		if !compensar {
			return nil
		}
		// No declarar rechazo si existe una salida sin resultado conocido.
		for _, m := range movimientos {
			if m.Estado == salidaIncierta {
				return ErrExterno
			}
		}
		for i := len(movimientos) - 1; i >= 0; i-- {
			m := &movimientos[i]
			if m.Estado != salidaAplicada && m.Estado != reversaIncierta {
				continue
			}
			m.Estado = reversaIncierta
			if err := d.Guardar(ctx, *m); err != nil {
				return err
			}
			if err := c.Proveedor.Reversa(ctx, clave+":reversa:"+m.ProductoID, m.MovimientoID, m.ProductoID, m.Cantidad); err != nil {
				return ErrExterno
			}
			m.Estado = reversaAplicada
			if err := d.Guardar(ctx, *m); err != nil {
				return err
			}
		}
		return ErrStock
	})
}

var _ Stock = CoordinadorStock{}

// VerificadorLote evita reenviar al proveedor antiguo ventas que nacieron con
// movimientos individuales. El protocolo de una venta no cambia al reintentar.
type VerificadorLote interface {
	VerificarStockPorLote(context.Context, string) error
}

type StockPorLoteProtegido struct {
	Verificador VerificadorLote
	Proveedor   Stock
}

func (s StockPorLoteProtegido) Descontar(ctx context.Context, clave string, items []Item) error {
	if err := s.Verificador.VerificarStockPorLote(ctx, clave); err != nil {
		return ErrExterno
	}
	return s.Proveedor.Descontar(ctx, clave, items)
}

var _ Stock = StockPorLoteProtegido{}
