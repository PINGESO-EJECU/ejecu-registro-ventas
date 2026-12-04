package clientes

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"registro-ventas/internal/service"
)

const (
	ventaPruebaStock      = "11111111-1111-4111-8111-111111111111"
	productoPruebaStock   = "33333333-3333-4333-8333-333333333333"
	movimientoPruebaStock = "44444444-4444-4444-8444-444444444444"
)

func respuestaMovimiento(s solicitudMovimiento) map[string]any {
	antes, despues := 10, 10-int(s.Cantidad)
	if s.Tipo == "entrada" {
		antes, despues = despues, antes
	}
	return map[string]any{"id": movimientoPruebaStock, "producto_id": s.ProductoID, "tipo": s.Tipo,
		"cantidad": s.Cantidad, "referencia": s.Referencia, "saldo_anterior": antes, "saldo_posterior": despues}
}

func TestStockOficialSalidaYReversa(t *testing.T) {
	clave := "venta-" + ventaPruebaStock + ":salida:" + productoPruebaStock
	claveReversa := "venta-" + ventaPruebaStock + ":reversa:" + productoPruebaStock
	llamadas := make(chan solicitudMovimiento, 3)
	servidor := transporte(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.URL.Path != "/api/v1/movimientos" || r.Header.Get("Authorization") != "Bearer prueba" || r.Header.Get("X-Request-Id") != "req-prueba" || r.Header.Get("Content-Type") != "application/json" {
			t.Error("solicitud incorrecta")
			w.WriteHeader(400)
			return
		}
		var s solicitudMovimiento
		if err := json.NewDecoder(r.Body).Decode(&s); err != nil {
			t.Error(err)
			w.WriteHeader(400)
			return
		}
		verificarMovimiento(t, s, r.Header.Get("Idempotency-Key"), clave, claveReversa)
		llamadas <- s
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(201)
		_ = json.NewEncoder(w).Encode(respuestaMovimiento(s))
	}))

	ctx := ConCredencial(context.Background(), Credencial{JWT: "prueba", RequestID: "req-prueba"})
	c := NuevoStockMovimientos(urlPrueba)
	c.cliente.Client = servidor
	for i := 0; i < 2; i++ {
		id, err := c.Salida(ctx, clave, "venta-"+ventaPruebaStock, productoPruebaStock, 2)
		if err != nil || id != movimientoPruebaStock {
			t.Fatalf("salida: %s %v", id, err)
		}
	}
	if err := c.Reversa(ctx, claveReversa, movimientoPruebaStock, productoPruebaStock, 2); err != nil {
		t.Fatal(err)
	}
	if len(llamadas) != 3 {
		t.Fatalf("llamadas: %d", len(llamadas))
	}
	a, b, d := <-llamadas, <-llamadas, <-llamadas
	if a != b || a.Tipo != "salida" || d.Tipo != "entrada" {
		t.Fatal("reintento o reversa incorrectos")
	}
}

func TestStockOficialRespuestasInciertas(t *testing.T) {
	for _, caso := range []struct {
		nombre string
		estado int
		cuerpo string
	}{
		{"conflicto_stock", 409, `{"detail":"stock insuficiente"}`},
		{"conflicto_clave", 409, `{"detail":"clave reutilizada"}`},
		{"sin_permiso", 403, `{}`}, {"caido", 503, `{}`}, {"error_interno", 500, `{}`},
		{"sin_contenido", 204, ``}, {"respuesta_invalida", 201, `{}`},
	} {
		t.Run(caso.nombre, func(t *testing.T) {
			servidor := transporte(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(caso.estado)
				_, _ = w.Write([]byte(caso.cuerpo))
			}))

			c := NuevoStockMovimientos(urlPrueba)
			c.cliente.Client = servidor
			id, err := c.Salida(context.Background(), "clave-prueba", "venta-"+ventaPruebaStock, productoPruebaStock, 2)
			if id != "" || !errors.Is(err, service.ErrExterno) {
				t.Fatalf("id=%q error=%v", id, err)
			}
		})
	}
}

func TestStockOficialValidaRespuesta(t *testing.T) {
	s := solicitudMovimiento{productoPruebaStock, "salida", 2, "Registro de venta", ventaPruebaStock}
	for _, campo := range []string{"id", "producto_id", "tipo", "cantidad", "referencia", "saldo_anterior", "saldo_posterior"} {
		t.Run("ausente_"+campo, func(t *testing.T) {
			m := respuestaMovimiento(s)
			delete(m, campo)
			b, _ := json.Marshal(m)
			if _, err := validarMovimiento(strings.NewReader(string(b)), s); !errors.Is(err, service.ErrExterno) {
				t.Fatal(err)
			}
		})
	}
	for campo, valor := range map[string]any{"id": "no-uuid", "tipo": "entrada", "cantidad": 3, "referencia": "otra", "saldo_posterior": 10, "saldo_anterior": -1, "producto_id": ventaPruebaStock} {
		t.Run("incompatible_"+campo, func(t *testing.T) {
			m := respuestaMovimiento(s)
			m[campo] = valor
			b, _ := json.Marshal(m)
			if _, err := validarMovimiento(strings.NewReader(string(b)), s); !errors.Is(err, service.ErrExterno) {
				t.Fatal(err)
			}
		})
	}
	m := respuestaMovimiento(s)
	b, _ := json.Marshal(m)
	if id, err := validarMovimiento(strings.NewReader(string(b)), s); id != movimientoPruebaStock || err != nil {
		t.Fatalf("%s %v", id, err)
	}
}

func TestStockOficialNoEnviaDatosInvalidos(t *testing.T) {
	servidor := transporte(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { t.Error("no debio enviar peticion"); w.WriteHeader(500) }))

	c := NuevoStockMovimientos(urlPrueba)
	c.cliente.Client = servidor
	for _, caso := range []struct {
		clave, venta, producto string
		cantidad               int32
	}{
		{"corta", "venta-" + ventaPruebaStock, productoPruebaStock, 2},
		{"clave-prueba", "otra", productoPruebaStock, 2},
		{"clave-prueba", "venta-" + ventaPruebaStock, "mal", 2},
		{"clave-prueba", "venta-" + ventaPruebaStock, productoPruebaStock, 0},
	} {
		if _, err := c.Salida(context.Background(), caso.clave, caso.venta, caso.producto, caso.cantidad); !errors.Is(err, service.ErrExterno) {
			t.Fatal(err)
		}
	}
	if err := c.Reversa(context.Background(), "clave-prueba", "mal", productoPruebaStock, 2); !errors.Is(err, service.ErrExterno) {
		t.Fatal(err)
	}
}

type respuestaLocal func(*http.Request) (*http.Response, error)

func (f respuestaLocal) Do(r *http.Request) (*http.Response, error) { return f(r) }

func TestMovimientosDeEdicion(t *testing.T) {
	for _, tc := range []struct {
		delta        int32
		tipo, codigo string
		err          error
	}{
		{2, "salida", "", nil}, {-2, "entrada", "", nil},
		{2, "salida", "stock_insuficiente", service.ErrStock},
		{2, "salida", "conflicto", service.ErrExterno},
	} {
		c := NuevoStockMovimientos("http://stock.test")
		c.cliente.Client = respuestaLocal(func(r *http.Request) (*http.Response, error) {
			var m solicitudMovimiento
			if err := json.NewDecoder(r.Body).Decode(&m); err != nil {
				t.Fatal(err)
			}
			if r.URL.Path != "/api/v1/movimientos" || r.Header.Get("Idempotency-Key") != "cambio-prueba" || m.Tipo != tc.tipo || m.Cantidad != 2 || m.Referencia != ventaPruebaStock || m.ProductoID != productoPruebaStock {
				t.Fatal(m)
			}
			w := httptest.NewRecorder()
			if tc.codigo != "" {
				w.WriteHeader(409)
				_ = json.NewEncoder(w).Encode(map[string]string{"codigo": tc.codigo})
			} else {
				w.WriteHeader(201)
				_ = json.NewEncoder(w).Encode(respuestaMovimiento(m))
			}
			return w.Result(), nil
		})
		id, err := c.Mover(t.Context(), "cambio-prueba", ventaPruebaStock, productoPruebaStock, tc.delta)
		if !errors.Is(err, tc.err) || (err == nil && id != movimientoPruebaStock) {
			t.Fatal(id, err)
		}
	}
}

func verificarMovimiento(t *testing.T, s solicitudMovimiento, recibida, clave, claveReversa string) {
	t.Helper()
	if s.ProductoID != productoPruebaStock || s.Cantidad != 2 {
		t.Error("producto o cantidad incorrectos")
	}
	if s.Tipo == "salida" && (recibida != clave || s.Referencia != ventaPruebaStock || s.Motivo != "Registro de venta") {
		t.Error("salida incorrecta")
	}
	if s.Tipo == "entrada" && (recibida != claveReversa || s.Referencia != movimientoPruebaStock || s.Motivo != "Compensacion de venta") {
		t.Error("reversa incorrecta")
	}
}
