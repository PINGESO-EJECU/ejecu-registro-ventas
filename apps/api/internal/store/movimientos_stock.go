package store

import (
	"context"
	"github.com/jackc/pgx/v5/pgxpool"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"registro-ventas/internal/repository"
	"registro-ventas/internal/service"
)

// ConVenta mantiene un bloqueo de sesión en una conexión exclusiva. Cada
// escritura usa autocommit en esa misma conexión: un fallo posterior no
// deshace las salidas ya registradas. No se bloquea esperando otra instancia.
func (s Store) ConVenta(ctx context.Context, clave string, f func(service.DiarioVenta) error) error {
	id, err := idVenta(clave)
	if err != nil {
		return err
	}

	return s.conBloqueo(ctx, id, func(conn *pgxpool.Conn) error { return f(diarioVenta{q: repository.New(conn), id: id}) })
}
func (s Store) conBloqueo(ctx context.Context, id string, f func(*pgxpool.Conn) error) error {
	bloqueo := "registro-ventas:movimientos:" + id
	conn, err := s.Pool.Acquire(ctx)
	if err != nil {
		return err
	}
	q := repository.New(conn)
	// Si se pierde la respuesta del bloqueo/desbloqueo, la conexión no debe
	// volver al pool: podría conservar un bloqueo de sesión.
	devolver := true
	defer func() {
		if devolver {
			conn.Release()
			return
		}
		cierre, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = conn.Hijack().Close(cierre)
	}()
	adquirido, err := q.BloquearMovimientosStock(ctx, bloqueo)
	if err != nil {
		devolver = false
		return err
	}
	if !adquirido {
		return service.ErrExterno
	}
	defer func() {
		limpieza, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		liberado, err := q.DesbloquearMovimientosStock(limpieza, bloqueo)
		if err != nil || !liberado {
			devolver = false
		}
	}()
	return f(conn)
}

type diarioVenta struct {
	q  *repository.Queries
	id string
}

func (d diarioVenta) Movimientos(ctx context.Context) ([]service.MovimientoVenta, error) {
	filas, err := d.q.LeerMovimientosStock(ctx, d.id)
	if err != nil {
		return nil, err
	}
	if len(filas) == 0 {
		// Una venta anterior al coordinador no se migra automáticamente al
		// protocolo individual. Debe reconciliarse con el proveedor anterior.
		return nil, service.ErrExterno
	}
	movimientos := make([]service.MovimientoVenta, 0, len(filas))
	for _, fila := range filas {
		movimientos = append(movimientos, service.MovimientoVenta{
			ProductoID: fila.ProductoID, Cantidad: fila.Cantidad,
			Estado: fila.Estado, MovimientoID: fila.MovimientoID,
		})
	}
	return movimientos, nil
}

func (d diarioVenta) Guardar(ctx context.Context, m service.MovimientoVenta) error {
	n, err := d.q.GuardarMovimientoStock(ctx, repository.GuardarMovimientoStockParams{
		VentaID: d.id, ProductoID: m.ProductoID, Cantidad: m.Cantidad,
		EstadoNuevo: m.Estado, MovimientoIDNuevo: m.MovimientoID,
	})
	if err != nil {
		return err
	}
	if n != 1 {
		return service.ErrExterno
	}
	return nil
}

var _ service.DiarioStock = Store{}

// VerificarStockPorLote impide enviar una venta individual al protocolo anterior.
// Las filas del diario se crean junto con la venta y nunca se borran durante su vida.
func (s Store) VerificarStockPorLote(ctx context.Context, clave string) error {
	id, err := idVenta(clave)
	if err != nil {
		return err
	}
	filas, err := repository.New(s.Pool).LeerMovimientosStock(ctx, id)
	if err != nil || len(filas) != 0 {
		return service.ErrExterno
	}
	return nil
}

func idVenta(clave string) (string, error) {
	id, ok := strings.CutPrefix(clave, "venta-")
	var uuid pgtype.UUID
	if !ok || len(id) != 36 || uuid.Scan(id) != nil || !uuid.Valid {
		return "", service.ErrExterno
	}
	return strings.ToLower(id), nil
}
