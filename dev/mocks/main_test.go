package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

// Reutiliza el snapshot JSON entre dos instancias sin abrir puertos.
func TestStockCompartido(t *testing.T) {
	var datos []byte
	abrir := func(estado any, _ map[string]int64) func() {
		if datos != nil {
			if err := json.Unmarshal(datos, estado); err != nil {
				t.Fatal(err)
			}
		}
		return func() {
			var err error
			datos, err = json.Marshal(estado)
			if err != nil {
				t.Fatal(err)
			}
		}
	}
	var h http.Handler
	var token string
	pedir := func(path, clave string, body any, esperado int) map[string]any {
		t.Helper()
		b, _ := json.Marshal(body)
		method := "GET"
		if body != nil {
			method = "POST"
		}
		r := httptest.NewRequest(method, path, bytes.NewReader(b))
		r.Header.Set("Authorization", "Bearer "+token)
		r.Header.Set("X-Request-Id", "prueba")
		r.Header.Set("Idempotency-Key", clave)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != esperado {
			t.Fatalf("%s HTTP %d: %s", path, w.Code, w.Body)
		}
		var out map[string]any
		if w.Body.Len() > 0 {
			if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
				t.Fatal(err)
			}
		}
		return out
	}
	iniciar := func() { h = rutas(abrir); token = pedir("/token", "", nil, 200)["token"].(string) }
	saldo := func(n int) {
		t.Helper()
		if actual := pedir("/inventario-dev", "", nil, 200)["cantidad"]; actual != float64(n) {
			t.Fatalf("saldo %v, esperado %d", actual, n)
		}
	}
	mover := func(clave, tipo string, n, estado int) map[string]any {
		return pedir("/api/v1/movimientos", clave, map[string]any{"producto_id": producto, "tipo": tipo, "cantidad": n, "referencia": usuario, "motivo": "Cambio de venta"}, estado)
	}
	iniciar()
	pedir("/api/stock/salidas", "venta-"+usuario, map[string]any{"productos": []any{map[string]any{"producto_id": producto, "cantidad": 2}}}, 204)
	saldo(8)
	mover("aumento-1", "salida", 1, 201)
	saldo(7)
	if mover("aumento-2", "salida", 8, 409)["codigo"] != "stock_insuficiente" {
		t.Fatal("rechazo ambiguo")
	}
	mover("devolver-1", "entrada", 3, 201)
	iniciar()
	mover("devolver-1", "entrada", 3, 201)
	mover("aumento-2", "salida", 8, 409)
	saldo(10)
}
