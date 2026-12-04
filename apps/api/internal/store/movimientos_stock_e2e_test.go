//go:build e2e

package store

import (
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
	"registro-ventas/internal/service"
)

func TestDiarioStockPostgreSQL(t *testing.T) {
	ctx := t.Context()
	s, s2 := abrirInstancias(t)
	detalle := service.Detalle{ProductoID: "33333333-3333-4333-8333-333333333333", Nombre: "Cuaderno", Cantidad: 2, PrecioUnitario: 1500, CostoUnitario: 900, Subtotal: 3000}
	venta := service.Venta{VendedorID: "22222222-2222-4222-8222-222222222222", Huella: "prueba", MedioPago: "debito", Total: 3000, Detalles: []service.Detalle{detalle}}
	v, err := s.Crear(ctx, venta, "diario-e2e")
	if err != nil {
		t.Fatal(err)
	}
	repetida, err := s.Crear(ctx, venta, "diario-e2e")
	if err != nil || repetida.ID != v.ID {
		t.Fatalf("creacion repetida: %v, %v", repetida.ID, err)
	}
	clave := "venta-" + v.ID
	simularInterrupcion(t, s, s2, clave, detalle)
	recuperarMovimiento(t, s2, clave)
	verificarReversa(t, s, clave)
	legado := Store{Pool: s.Pool}
	anterior, err := legado.Crear(ctx, venta, "venta-lote-e2e")
	if err != nil {
		t.Fatal(err)
	}
	err = s.ConVenta(ctx, "venta-"+anterior.ID, func(d service.DiarioVenta) error {
		_, err := d.Movimientos(ctx)
		return err
	})
	if !errors.Is(err, service.ErrExterno) {
		t.Fatalf("venta anterior no debe recibir diario automaticamente: %v", err)
	}
}

func abrirInstancias(t *testing.T) (Store, Store) {
	t.Helper()
	ctx := t.Context()
	pg, err := postgres.Run(ctx, "postgres:17.11@sha256:ff87138949ad9a46f32ff23bd6852b52ce024a13dffe9b4087be98292cdd3b4f", postgres.BasicWaitStrategies())
	testcontainers.CleanupContainer(t, pg)
	if err != nil {
		t.Fatal(err)
	}
	url, err := pg.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		t.Fatal(err)
	}
	config, err := pgxpool.ParseConfig(url)
	if err != nil {
		t.Fatal(err)
	}
	// Con una sola conexión por instancia, ninguna escritura del diario puede
	// depender de obtener otra conexión de su propio pool.
	config.MaxConns = 1
	db, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	sqlDB := stdlib.OpenDBFromPool(db)
	if err := goose.SetDialect("postgres"); err != nil {
		t.Fatal(err)
	}
	if err := goose.UpContext(ctx, sqlDB, "../../db/migrations"); err != nil {
		t.Fatal(err)
	}
	if err := sqlDB.Close(); err != nil {
		t.Fatal(err)
	}
	db2, err := pgxpool.NewWithConfig(ctx, config.Copy())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db2.Close)
	s := Store{Pool: db, MovimientosIndividuales: true}
	s2 := Store{Pool: db2, MovimientosIndividuales: true}
	return s, s2
}

func simularInterrupcion(t *testing.T, s, s2 Store, clave string, detalle service.Detalle) {
	t.Helper()
	ctx := t.Context()
	err := s.ConVenta(ctx, clave, func(d service.DiarioVenta) error {
		ms, err := d.Movimientos(ctx)
		if err != nil {
			return err
		}
		if len(ms) != 1 || ms[0].Estado != "pendiente" || ms[0].Cantidad != 2 || ms[0].ProductoID != detalle.ProductoID {
			t.Fatalf("diario inicial: %+v", ms)
		}
		m := ms[0]
		m.Estado = "aplicada"
		m.MovimientoID = "mov-1"
		if err := d.Guardar(ctx, m); !errors.Is(err, service.ErrExterno) {
			t.Fatalf("transicion invalida: %v", err)
		}
		m.Estado, m.MovimientoID = "enviando", ""
		if err := d.Guardar(ctx, m); err != nil {
			return err
		}
		if err := s2.ConVenta(ctx, clave, func(service.DiarioVenta) error {
			t.Error("dos instancias adquirieron el mismo bloqueo")
			return nil
		}); !errors.Is(err, service.ErrExterno) {
			t.Fatalf("exclusion: %v", err)
		}
		// Simular un fallo después de confirmar durablemente el estado enviando.
		return service.ErrExterno
	})
	if !errors.Is(err, service.ErrExterno) {
		t.Fatalf("fallo simulado: %v", err)
	}
}

func recuperarMovimiento(t *testing.T, s2 Store, clave string) {
	t.Helper()
	ctx := t.Context()
	// Otra instancia debe leer lo que se guardó, incluso después del fallo.
	err := s2.ConVenta(ctx, clave, func(d service.DiarioVenta) error {
		ms, err := d.Movimientos(ctx)
		if err != nil {
			return err
		}
		if len(ms) != 1 || ms[0].Estado != "enviando" {
			t.Fatalf("estado recuperado: %+v", ms)
		}
		m := ms[0]
		m.Estado, m.MovimientoID = "aplicada", "mov-1"
		if err := d.Guardar(ctx, m); err != nil {
			return err
		}
		m.Estado, m.MovimientoID = "revirtiendo", "otro-id"
		if err := d.Guardar(ctx, m); !errors.Is(err, service.ErrExterno) {
			t.Fatalf("cambio de identificador: %v", err)
		}
		m.MovimientoID = "mov-1"
		if err := d.Guardar(ctx, m); err != nil {
			return err
		}
		m.Estado = "revertida"
		return d.Guardar(ctx, m)
	})
	if err != nil {
		t.Fatal(err)
	}
}

func verificarReversa(t *testing.T, s Store, clave string) {
	t.Helper()
	ctx := t.Context()
	err := s.ConVenta(ctx, clave, func(d service.DiarioVenta) error {
		ms, err := d.Movimientos(ctx)
		if err != nil {
			return err
		}
		if len(ms) != 1 || ms[0].Estado != "revertida" || ms[0].MovimientoID != "mov-1" {
			t.Fatalf("estado final: %+v", ms)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
