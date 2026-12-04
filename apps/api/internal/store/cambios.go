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

// El bloqueo sobrevive a los commits del diario. Nunca publicar un detalle
// nuevo ni eliminar la venta hasta tener confirmación de todos los movimientos.
func (s Store) Cambiar(ctx context.Context, id, version string, req service.CambioPendiente, calcular func(service.Venta) (service.Venta, error)) (service.Venta, error) {
	var resultado service.Venta
	id = strings.ToLower(id)
	err := s.conBloqueo(ctx, id, func(conn *pgxpool.Conn) error {
		var plan service.PlanStock
		var clave string
		err := pgx.BeginFunc(ctx, conn, func(tx pgx.Tx) error {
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
				return tx.QueryRow(ctx, "SELECT id,plan FROM cambios_stock WHERE venta_id=$1 AND pendiente", id).Scan(&clave, &plan)
			}
			destino := service.Venta{ID: id}
			if !req.Borrar {
				destino, err = calcular(v)
				if err != nil {
					return err
				}
				destino.Version = destino.Revision()
			}
			plan = service.PlanStock{Solicitud: req, Destino: destino, Pasos: service.Diferencias(v.Detalles, destino.Detalles)}
			return tx.QueryRow(ctx, "INSERT INTO cambios_stock(venta_id,plan) VALUES ($1,$2) RETURNING id", id, plan).Scan(&clave)
		})
		if err != nil {
			return err
		}
		err = plan.Ejecutar(ctx, s.Ajustes, clave, func() error {
			_, e := conn.Exec(ctx, "UPDATE cambios_stock SET plan=$2 WHERE id=$1", clave, plan)
			return e
		})
		if errors.Is(err, service.ErrStock) {
			if _, e := conn.Exec(ctx, "UPDATE cambios_stock SET pendiente=false WHERE id=$1", clave); e != nil {
				return e
			}
		}
		if err != nil {
			return err
		}
		resultado = plan.Destino
		return pgx.BeginFunc(ctx, conn, func(tx pgx.Tx) error {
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
			if _, e := tx.Exec(ctx, "UPDATE cambios_stock SET pendiente=false WHERE id=$1", clave); e != nil {
				return e
			}
			return q.Auditar(ctx, repository.AuditarParams{VentaID: id, UsuarioID: req.Usuario, Accion: "editada"})
		})
	})
	return resultado, err
}
