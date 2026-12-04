package store

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"registro-ventas/internal/repository"
	"registro-ventas/internal/service"
)

type cambioStock struct {
	clave string
	plan  service.PlanStock
}

// El bloqueo sobrevive a los commits del diario. Nunca publicar un detalle
// nuevo ni eliminar la venta hasta tener confirmación de todos los movimientos.
func (s Store) Cambiar(ctx context.Context, id, version string, req service.CambioPendiente, calcular func(service.Venta) (service.Venta, error)) (service.Venta, error) {

	var cambio cambioStock
	id = strings.ToLower(id)
	err := s.conBloqueo(ctx, id, func(conn *pgxpool.Conn) error {
		err := pgx.BeginFunc(ctx, conn, func(tx pgx.Tx) error {
			return cambio.preparar(ctx, tx, id, version, req, calcular)
		})
		if err != nil {
			return err
		}
		if err := cambio.ejecutar(ctx, conn, s.Ajustes); err != nil {
			return err
		}
		return pgx.BeginFunc(ctx, conn, func(tx pgx.Tx) error { return cambio.confirmar(ctx, tx) })
	})
	if err != nil {
		return service.Venta{}, err
	}
	return cambio.plan.Destino, nil
}

func (c *cambioStock) preparar(ctx context.Context, tx pgx.Tx, id, version string, req service.CambioPendiente, calcular func(service.Venta) (service.Venta, error)) error {
	r, err := repository.New(tx).PorID(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return service.ErrNoExiste
	}
	if err != nil {
		return err
	}
	v, err := cargar(ctx, tx, r)
	if err != nil {
		return err
	}
	if v.Estado != "confirmada" || v.Version != version {
		return service.ErrCambio
	}
	if v.Pendiente != nil {
		p := v.Pendiente
		if p.Usuario != req.Usuario || p.Borrar != req.Borrar || !slices.Equal(p.Productos, req.Productos) {
			return service.ErrPendiente
		}
		return tx.QueryRow(ctx, "SELECT id,plan FROM cambios_stock WHERE venta_id=$1 AND pendiente", id).Scan(&c.clave, &c.plan)
	}
	destino := service.Venta{ID: id}
	if !req.Borrar {
		destino, err = calcular(v)
		if err != nil {
			return err
		}
		destino.Version = destino.Revision()
	}
	c.plan = service.PlanStock{Solicitud: req, Destino: destino, Pasos: service.Diferencias(v.Detalles, destino.Detalles)}
	return tx.QueryRow(ctx, "INSERT INTO cambios_stock(venta_id,plan) VALUES ($1,$2) RETURNING id", id, c.plan).Scan(&c.clave)
}
func (c *cambioStock) ejecutar(ctx context.Context, conn *pgxpool.Conn, stock service.StockCambios) error {
	err := c.plan.Ejecutar(ctx, stock, c.clave, func() error {
		_, e := conn.Exec(ctx, "UPDATE cambios_stock SET plan=$2 WHERE id=$1", c.clave, c.plan)
		return e
	})
	if errors.Is(err, service.ErrStock) {
		if _, e := conn.Exec(ctx, "UPDATE cambios_stock SET pendiente=false WHERE id=$1", c.clave); e != nil {
			return e
		}
	}
	return err
}

func (c *cambioStock) confirmar(ctx context.Context, tx pgx.Tx) error {
	resultado, req := c.plan.Destino, c.plan.Solicitud
	id := resultado.ID
	if req.Borrar {
		_, e := tx.Exec(ctx, `WITH eliminada AS (
 DELETE FROM ventas WHERE id=$1 RETURNING vendedor_id,clave
 ) INSERT INTO claves_eliminadas (vendedor_id,clave) SELECT vendedor_id,clave FROM eliminada`, id)
		return e
	}
	if _, e := tx.Exec(ctx, "UPDATE ventas SET total=$2 WHERE id=$1", id, resultado.Total); e != nil {
		return e
	}
	if _, e := tx.Exec(ctx, "DELETE FROM detalles_venta WHERE venta_id=$1", id); e != nil {
		return e
	}
	q := repository.New(tx)
	if e := guardarDetalles(ctx, q, id, resultado); e != nil {
		return e
	}
	if _, e := tx.Exec(ctx, "UPDATE cambios_stock SET pendiente=false WHERE id=$1", c.clave); e != nil {
		return e
	}
	return q.Auditar(ctx, repository.AuditarParams{VentaID: id, UsuarioID: req.Usuario, Accion: "editada"})
}
