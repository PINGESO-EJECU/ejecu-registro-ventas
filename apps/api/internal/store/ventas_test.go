package store

import (
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"registro-ventas/internal/service"
)

const idPrueba = "aaaaaaaa-1111-4111-8111-111111111111"

func TestClavesStock(t *testing.T) {
	id, err := idVenta("venta-" + strings.ToUpper(idPrueba))
	if err != nil || id != idPrueba {
		t.Fatal(id, err)
	}
	s := Store{}
	for _, clave := range []string{"", idPrueba, "venta-123", "venta-" + strings.Repeat("z", 36)} {
		if !errors.Is(s.ConVenta(t.Context(), clave, nil), service.ErrExterno) || !errors.Is(s.VerificarStockPorLote(t.Context(), clave), service.ErrExterno) {
			t.Fatal(clave)
		}
	}
}

func TestBaseNoDisponibleNoIniciaMovimientos(t *testing.T) {
	ctx := t.Context()
	db, err := pgxpool.New(ctx, "postgres://localhost/ventas?pool_min_conns=0")
	if err != nil {
		t.Fatal(err)
	}
	db.Close()
	s := Store{Pool: db}
	v := service.Venta{ID: idPrueba}
	_, lectura := s.PorID(ctx, idPrueba)
	_, clave := s.PorClave(ctx, idPrueba, "alta")
	_, _, lista := s.Listar(ctx, service.FiltroVentas{Pagina: 1, Tamano: 10})
	_, alta := s.Crear(ctx, v, "alta")
	_, estado := s.Estado(ctx, v, "confirmada")
	_, cambio := s.Cambiar(ctx, idPrueba, "v1", service.CambioPendiente{Borrar: true}, nil)
	individual := s.ConVenta(ctx, "venta-"+idPrueba, func(service.DiarioVenta) error { t.Fatal("inició movimientos"); return nil })
	lote := s.VerificarStockPorLote(ctx, "venta-"+idPrueba)
	for _, err := range []error{lectura, clave, lista, alta, estado, cambio, individual, lote} {
		if err == nil || errors.Is(err, service.ErrNoExiste) {
			t.Fatalf("no se propagó el fallo: %v", err)
		}
	}
}
