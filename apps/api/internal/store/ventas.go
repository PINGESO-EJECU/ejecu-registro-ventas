package store

import (
	"context"
	"errors"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"registro-ventas/internal/repository"
	"registro-ventas/internal/service"
)

type Store struct {
	Pool *pgxpool.Pool
	// Solo habilitar junto al coordinador de movimientos individuales.
	MovimientosIndividuales bool
}

func cargar(ctx context.Context, q *repository.Queries, r repository.Venta) (service.Venta, error) {
	ds, e := q.Detalles(ctx, r.ID)
	if e != nil {
		return service.Venta{}, e
	}
	v := service.Venta{ID: r.ID, VendedorID: r.VendedorID, Fecha: r.Fecha.Time, MedioPago: r.MedioPago, Estado: r.Estado, Total: r.Total, Huella: r.Huella, Detalles: []service.Detalle{}}
	for _, d := range ds {
		v.Detalles = append(v.Detalles, service.Detalle{ProductoID: d.ProductoID, Nombre: d.Nombre, Cantidad: d.Cantidad, PrecioUnitario: d.PrecioUnitario, CostoUnitario: d.CostoUnitario, Subtotal: d.Subtotal})
	}
	v.Version = v.Revision()
	return v, nil
}
func (s Store) PorClave(ctx context.Context, u, k string) (service.Venta, error) {
	tx, err := s.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return service.Venta{}, err
	}
	defer tx.Rollback(ctx)
	q := repository.New(tx)
	r, e := q.PorClave(ctx, repository.PorClaveParams{VendedorID: u, Clave: k})
	if errors.Is(e, pgx.ErrNoRows) {
		return service.Venta{}, service.ErrNoExiste
	}
	if e != nil {
		return service.Venta{}, e
	}
	return cargar(ctx, q, r)
}
func (s Store) PorID(ctx context.Context, id string) (service.Venta, error) {
	tx, err := s.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return service.Venta{}, err
	}
	defer tx.Rollback(ctx)
	q := repository.New(tx)
	r, e := q.PorID(ctx, id)
	if errors.Is(e, pgx.ErrNoRows) {
		return service.Venta{}, service.ErrNoExiste
	}
	if e != nil {
		return service.Venta{}, e
	}
	return cargar(ctx, q, r)
}
func (s Store) Listar(ctx context.Context, lim, off int32) ([]service.Venta, error) {
	tx, err := s.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	q := repository.New(tx)
	rs, e := q.Listar(ctx, repository.ListarParams{Limit: lim, Offset: off})
	if e != nil {
		return nil, e
	}
	out := []service.Venta{}
	for _, r := range rs {
		v, e := cargar(ctx, q, r)
		if e != nil {
			return nil, e
		}
		out = append(out, v)
	}
	return out, nil
}
func (s Store) Crear(ctx context.Context, v service.Venta, k string) (service.Venta, error) {
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return service.Venta{}, e
	}
	defer tx.Rollback(ctx)
	q := repository.New(tx)
	r, e := q.CrearVenta(ctx, repository.CrearVentaParams{VendedorID: v.VendedorID, Clave: k, Huella: v.Huella, MedioPago: v.MedioPago, Total: v.Total})
	if errors.Is(e, pgx.ErrNoRows) {
		_ = tx.Rollback(ctx)
		return s.PorClave(ctx, v.VendedorID, k)
	}
	if e != nil {
		return service.Venta{}, e
	}
	var borrada bool
	if e = tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM claves_eliminadas WHERE vendedor_id=$1 AND clave=$2)", v.VendedorID, k).Scan(&borrada); e != nil {
		return service.Venta{}, e
	}
	if borrada {
		return service.Venta{}, service.ErrBorrada
	}
	if e = guardarDetalles(ctx, q, r.ID, v); e != nil {
		return service.Venta{}, e
	}
	if s.MovimientosIndividuales {
		n, err := q.InicializarMovimientosStock(ctx, r.ID)
		if err != nil {
			return service.Venta{}, err
		}
		if n == 0 || n != int64(len(v.Detalles)) {
			return service.Venta{}, service.ErrExterno
		}
	}
	if e = q.Auditar(ctx, repository.AuditarParams{VentaID: r.ID, UsuarioID: v.VendedorID, Accion: "pendiente"}); e != nil {
		return service.Venta{}, e
	}
	v, e = cargar(ctx, q, r)
	if e != nil {
		return service.Venta{}, e
	}
	return v, tx.Commit(ctx)
}
func (s Store) Estado(ctx context.Context, v service.Venta, estado string) (service.Venta, error) {
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return service.Venta{}, e
	}
	defer tx.Rollback(ctx)
	q := repository.New(tx)
	r, e := q.CambiarEstado(ctx, repository.CambiarEstadoParams{ID: v.ID, Estado: estado})
	if errors.Is(e, pgx.ErrNoRows) {
		_ = tx.Rollback(ctx)
		actual, e := s.PorID(ctx, v.ID)
		if e != nil {
			return service.Venta{}, e
		}
		if actual.Estado != estado {
			return service.Venta{}, service.ErrConflicto
		}
		return actual, nil
	}
	if e != nil {
		return service.Venta{}, e
	}
	if e = q.Auditar(ctx, repository.AuditarParams{VentaID: v.ID, UsuarioID: v.VendedorID, Accion: estado}); e != nil {
		return service.Venta{}, e
	}
	v, e = cargar(ctx, q, r)
	if e != nil {
		return service.Venta{}, e
	}
	return v, tx.Commit(ctx)
}

func guardarDetalles(ctx context.Context, q *repository.Queries, id string, v service.Venta) error {
	for _, d := range v.Detalles {
		e := q.CrearDetalle(ctx, repository.CrearDetalleParams{VentaID: id, ProductoID: d.ProductoID, Nombre: d.Nombre, Cantidad: d.Cantidad, PrecioUnitario: d.PrecioUnitario, CostoUnitario: d.CostoUnitario, Subtotal: d.Subtotal})
		if e != nil {
			return e
		}
	}
	return nil
}

func bloquear(ctx context.Context, tx pgx.Tx, id, version string) error {
	var estado string
	err := tx.QueryRow(ctx, "SELECT estado FROM ventas WHERE id=$1 FOR UPDATE", id).Scan(&estado)
	if errors.Is(err, pgx.ErrNoRows) {
		return service.ErrNoExiste
	}
	if err != nil {
		return err
	}
	if estado != "confirmada" {
		return service.ErrCambio
	}
	actual, err := cargar(ctx, repository.New(tx), repository.Venta{ID: id})
	if err != nil {
		return err
	}
	if actual.Version != version {
		return service.ErrCambio
	}
	return nil
}

func (s Store) Editar(ctx context.Context, v service.Venta, usuario string) (service.Venta, error) {
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		if err := bloquear(ctx, tx, v.ID, v.Version); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "UPDATE ventas SET total=$2 WHERE id=$1", v.ID, v.Total); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "DELETE FROM detalles_venta WHERE venta_id=$1", v.ID); err != nil {
			return err
		}
		q := repository.New(tx)
		if err := guardarDetalles(ctx, q, v.ID, v); err != nil {
			return err
		}
		return q.Auditar(ctx, repository.AuditarParams{VentaID: v.ID, UsuarioID: usuario, Accion: "editada"})
	})
	v.Version = v.Revision()
	return v, err
}

func (s Store) Borrar(ctx context.Context, id, version string) error {
	return pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		if err := bloquear(ctx, tx, id, version); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `WITH eliminada AS (
 DELETE FROM ventas WHERE id=$1 RETURNING vendedor_id,clave
 ) INSERT INTO claves_eliminadas (vendedor_id,clave) SELECT vendedor_id,clave FROM eliminada`, id)
		return err
	})
}
