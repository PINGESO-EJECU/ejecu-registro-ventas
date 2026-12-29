package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"registro-ventas/internal/repository"
	"registro-ventas/internal/service"
)

type Store struct {
	Ajustes service.StockCambios
	Pool    *pgxpool.Pool
	// Solo habilitar junto al coordinador de movimientos individuales.
	MovimientosIndividuales bool
}

func cargar(ctx context.Context, tx pgx.Tx, r repository.Venta) (service.Venta, error) {
	ds, e := repository.New(tx).Detalles(ctx, r.ID)
	if e != nil {
		return service.Venta{}, e
	}
	v := service.Venta{ID: r.ID, VendedorID: r.VendedorID, Fecha: r.Fecha.Time, MedioPago: r.MedioPago, Estado: r.Estado, Total: r.Total, Anulada: r.AnuladaEn.Valid, Huella: r.Huella, Detalles: []service.Detalle{}}
	for _, d := range ds {
		v.Detalles = append(v.Detalles, service.Detalle{ProductoID: d.ProductoID, SKU: d.Sku, Nombre: d.Nombre, Cantidad: d.Cantidad, PrecioUnitario: d.PrecioUnitario, CostoUnitario: d.CostoUnitario, Subtotal: d.Subtotal})
	}
	v.Version = v.Revision()
	if v.Estado == "confirmada" {
		err := tx.QueryRow(ctx, "SELECT plan->'Solicitud' FROM cambios_stock WHERE venta_id=$1 AND pendiente", v.ID).Scan(&v.Pendiente)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return service.Venta{}, err
		}
	}
	return v, nil
}
func (s Store) PorClave(ctx context.Context, u, k string) (service.Venta, error) {
	return s.leerVenta(ctx, func(q *repository.Queries) (repository.Venta, error) {
		return q.PorClave(ctx, repository.PorClaveParams{VendedorID: u, Clave: k})
	})
}
func (s Store) PorID(ctx context.Context, id string) (service.Venta, error) {
	return s.leerVenta(ctx, func(q *repository.Queries) (repository.Venta, error) { return q.PorID(ctx, id) })
}
func (s Store) leerVenta(ctx context.Context, buscar func(*repository.Queries) (repository.Venta, error)) (service.Venta, error) {
	tx, err := s.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return service.Venta{}, err
	}
	defer tx.Rollback(ctx)
	q := repository.New(tx)
	r, e := buscar(q)
	if errors.Is(e, pgx.ErrNoRows) {
		return service.Venta{}, service.ErrNoExiste
	}
	if e != nil {
		return service.Venta{}, e
	}
	return cargar(ctx, tx, r)
}
func aTimestamptz(t *time.Time) pgtype.Timestamptz {
	if t == nil {
		return pgtype.Timestamptz{}
	}
	return pgtype.Timestamptz{Time: t.UTC(), Valid: true}
}
func (s Store) Listar(ctx context.Context, filtro service.FiltroVentas) ([]service.Venta, int32, error) {
	tx, err := s.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, 0, err
	}
	defer tx.Rollback(ctx)
	q := repository.New(tx)
	desde := aTimestamptz(filtro.Desde)
	hasta := aTimestamptz(filtro.Hasta)
	total, err := q.ContarVentas(ctx, repository.ContarVentasParams{Desde: desde, Hasta: hasta})
	if err != nil {
		return nil, 0, err
	}
	offset := (filtro.Pagina - 1) * filtro.Tamano
	rs, e := q.Listar(ctx, repository.ListarParams{Limit: filtro.Tamano, Offset: offset, Desde: desde, Hasta: hasta})
	if e != nil {
		return nil, 0, e
	}
	out := []service.Venta{}
	for _, r := range rs {
		v, e := cargar(ctx, tx, r)
		if e != nil {
			return nil, 0, e
		}
		out = append(out, v)
	}
	return out, total, nil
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
	v, e = cargar(ctx, tx, r)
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
	v, e = cargar(ctx, tx, r)
	if e != nil {
		return service.Venta{}, e
	}
	return v, tx.Commit(ctx)
}

func guardarDetalles(ctx context.Context, q *repository.Queries, id string, v service.Venta) error {
	for _, d := range v.Detalles {
		e := q.CrearDetalle(ctx, repository.CrearDetalleParams{VentaID: id, ProductoID: d.ProductoID, Sku: d.SKU, Nombre: d.Nombre, Cantidad: d.Cantidad, PrecioUnitario: d.PrecioUnitario, CostoUnitario: d.CostoUnitario, Subtotal: d.Subtotal})
		if e != nil {
			return e
		}
	}
	return nil
}
