//go:build e2e

package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"registro-ventas/internal/service"
	"strings"
	"sync"
	"testing"
)

func TestVentaStockIndividualE2E(t *testing.T) {
	ctx := t.Context()
	db := postgresPrueba(t)
	auth, firmar := identidadPrueba(t)
	token := firmar("ventas:consultar", "ventas:operar", "stock:operar")
	const producto = "33333333-3333-4333-8333-333333333333"
	const movimiento = "44444444-4444-4444-8444-444444444444"
	var mu sync.Mutex
	llamadas, lote, descuentos := 0, 0, 0
	claveOriginal, referenciaOriginal := "", ""
	proveedores := http.NewServeMux()
	proveedores.HandleFunc("GET /api/productos/"+producto, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"nombre":"Cuaderno","precio_venta":1500,"costo":900,"vendible":true}`)
	})
	proveedores.HandleFunc("POST /api/stock/salidas", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		lote++
		mu.Unlock()
		// Dejar una venta histórica pendiente, no confirmar el descuento.
		w.WriteHeader(503)
	})
	proveedores.HandleFunc("POST /api/v1/movimientos", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		llamadas++
		var body struct {
			ProductoID string `json:"producto_id"`
			Tipo       string `json:"tipo"`
			Cantidad   int32  `json:"cantidad"`
			Referencia string `json:"referencia"`
		}
		clave := r.Header.Get("Idempotency-Key")
		if json.NewDecoder(r.Body).Decode(&body) != nil || body.ProductoID != producto || body.Tipo != "salida" || body.Cantidad != 2 || clave != "venta-"+body.Referencia+":salida:"+producto {
			http.Error(w, "solicitud invalida", 400)
			return
		}
		if llamadas == 1 {
			claveOriginal, referenciaOriginal = clave, body.Referencia
			descuentos++
			// El proveedor aplicó la salida pero no entregó una respuesta utilizable.
			w.WriteHeader(503)
			return
		}
		if clave != claveOriginal || body.Referencia != referenciaOriginal {
			http.Error(w, "clave incorrecta", 409)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(201)
		_ = json.NewEncoder(w).Encode(map[string]any{"id": movimiento, "producto_id": producto, "tipo": "salida", "cantidad": 2, "referencia": body.Referencia, "saldo_anterior": 10, "saldo_posterior": 8})
	})
	mock := proveedorPrueba(t, token, proveedores)

	crearAPI := func(modo string) *httptest.Server {
		s, err := nuevoServicio(db, mock.URL, mock.URL, "test", modo)
		if err != nil {
			t.Fatal(err)
		}
		mux := http.NewServeMux()
		configurar(mux, false, s, auth)
		server := httptest.NewServer(registrarSolicitudes(mux))
		t.Cleanup(server.Close)
		return server
	}
	pedir := func(server *httptest.Server, clave string, esperado int) service.Venta {
		t.Helper()
		r, err := http.NewRequestWithContext(ctx, "POST", server.URL+"/api/ventas", strings.NewReader(cuerpoVenta))
		if err != nil {
			t.Fatal(err)
		}
		r.Header.Set("Authorization", "Bearer "+token)
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Idempotency-Key", clave)
		resp, err := server.Client().Do(r)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != esperado {
			b, _ := io.ReadAll(resp.Body)
			t.Fatalf("HTTP %d, esperado %d: %s", resp.StatusCode, esperado, b)
		}
		var v service.Venta
		if esperado == 201 {
			if err := json.NewDecoder(resp.Body).Decode(&v); err != nil {
				t.Fatal(err)
			}
		}
		return v
	}
	anterior := crearAPI("lote-simulado")
	pedir(anterior, "venta-legada-e2e", 503)
	individual := crearAPI("individual")
	pedir(individual, "venta-legada-e2e", 503) // sin diario, no cambiar de protocolo
	pedir(individual, "venta-individual-e2e", 503)
	var estadoVenta, estadoMovimiento string
	if err := db.QueryRow(ctx, `SELECT v.estado, m.estado FROM ventas v JOIN movimientos_stock m ON v.id=m.venta_id WHERE v.clave=$1`, "venta-individual-e2e").Scan(&estadoVenta, &estadoMovimiento); err != nil {
		t.Fatal(err)
	}
	if estadoVenta != "pendiente" || estadoMovimiento != "enviando" {
		t.Fatalf("estados: %s/%s", estadoVenta, estadoMovimiento)
	}
	individual.Close()
	pedir(anterior, "venta-individual-e2e", 503) // tampoco volver al protocolo por lote
	recuperada := crearAPI("individual")
	v := pedir(recuperada, "venta-individual-e2e", 201)
	repetida := pedir(recuperada, "venta-individual-e2e", 201)
	var idMovimiento string
	if err := db.QueryRow(ctx, `SELECT estado, movimiento_id FROM movimientos_stock WHERE venta_id=$1`, v.ID).Scan(&estadoMovimiento, &idMovimiento); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	defer mu.Unlock()
	if v.ID != referenciaOriginal || v.ID != repetida.ID || v.Total != 3000 || v.Estado != "confirmada" || estadoMovimiento != "aplicada" || idMovimiento != movimiento || llamadas != 2 || descuentos != 1 || lote != 1 {
		t.Fatalf("venta=%+v, diario=%s/%s, llamadas=%d, descuentos=%d, lote=%d", v, estadoMovimiento, idMovimiento, llamadas, descuentos, lote)
	}
}
