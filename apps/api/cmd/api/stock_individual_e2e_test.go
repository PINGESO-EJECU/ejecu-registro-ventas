//go:build e2e

package main

import (
	"encoding/json"
	"fmt"

	"net/http"
	"net/http/httptest"
	"registro-ventas/internal/service"

	"sync"
	"testing"
)

func TestVentaStockIndividualE2E(t *testing.T) {
	ctx := t.Context()
	db := postgresPrueba(t)
	auth, firmar := identidadPrueba(t)
	token := firmar("ventas:consultar", "ventas:operar", "stock:operar")
	registro := &registroIndividual{}
	proveedores := registro.rutas()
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
		c := clienteE2E{t: t, server: server, token: token, clave: clave}
		var v service.Venta
		var destino any
		if esperado == http.StatusCreated {
			destino = &v
		}
		c.pedir("POST", "/api/ventas", cuerpoVenta, esperado, destino)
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
	registro.mu.Lock()
	defer registro.mu.Unlock()
	if v.ID != registro.referenciaOriginal || v.ID != repetida.ID || v.Total != 3000 || v.Estado != "confirmada" || estadoMovimiento != "aplicada" || idMovimiento != movimientoE2E || registro.llamadas != 2 || registro.descuentos != 1 || registro.lote != 1 {
		t.Fatalf("venta=%+v, diario=%s/%s, llamadas=%d, descuentos=%d, lote=%d", v, estadoMovimiento, idMovimiento, registro.llamadas, registro.descuentos, registro.lote)
	}
}

const movimientoE2E = "44444444-4444-4444-8444-444444444444"

type registroIndividual struct {
	mu                                sync.Mutex
	llamadas, lote, descuentos        int
	claveOriginal, referenciaOriginal string
}

func (registro *registroIndividual) rutas() *http.ServeMux {
	const producto = "33333333-3333-4333-8333-333333333333"
	proveedores := http.NewServeMux()
	proveedores.HandleFunc("GET /api/productos/"+producto, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"id":"33333333-3333-4333-8333-333333333333","nombre":"Cuaderno","sku":"LIB-000001","costo_unitario":900,"precio_venta":1500,"activo":true,"permite_venta":true}`)
	})
	proveedores.HandleFunc("POST /api/stock/salidas", func(w http.ResponseWriter, r *http.Request) {
		registro.mu.Lock()
		registro.lote++
		registro.mu.Unlock()
		// Dejar una venta histórica pendiente, no confirmar el descuento.
		w.WriteHeader(503)
	})
	proveedores.HandleFunc("POST /api/v1/movimientos", func(w http.ResponseWriter, r *http.Request) {
		registro.mu.Lock()
		defer registro.mu.Unlock()
		registro.llamadas++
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
		if registro.llamadas == 1 {
			registro.claveOriginal, registro.referenciaOriginal = clave, body.Referencia
			registro.descuentos++
			// El proveedor aplicó la salida pero no entregó una respuesta utilizable.
			w.WriteHeader(503)
			return
		}
		if clave != registro.claveOriginal || body.Referencia != registro.referenciaOriginal {
			http.Error(w, "clave incorrecta", 409)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(201)
		_ = json.NewEncoder(w).Encode(map[string]any{"id": movimientoE2E, "producto_id": producto, "tipo": "salida", "cantidad": 2, "referencia": body.Referencia, "saldo_anterior": 10, "saldo_posterior": 8})
	})
	return proveedores
}
