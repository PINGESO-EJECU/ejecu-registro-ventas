//go:build e2e

package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
	"registro-ventas/internal/clientes"
	"registro-ventas/internal/service"
	"registro-ventas/internal/store"
)

func TestVentaE2E(t *testing.T) {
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
	db, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	sqlDB := stdlib.OpenDBFromPool(db)
	defer sqlDB.Close()
	if err := goose.UpContext(ctx, sqlDB, "../../db/migrations"); err != nil {
		t.Fatal(err)
	}

	auth, firmar := identidadPrueba(t)
	token := firmar("ventas:consultar", "ventas:operar")
	var descuentos atomic.Int32
	proveedores := http.NewServeMux()
	proveedores.HandleFunc("GET /api/productos/33333333-3333-4333-8333-333333333333", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"nombre":"Cuaderno","precio_venta":1500,"costo":900,"vendible":true}`)
	})
	proveedores.HandleFunc("POST /api/stock/salidas", func(w http.ResponseWriter, r *http.Request) {
		var salida struct{ Productos []service.Item }
		if !strings.HasPrefix(r.Header.Get("Idempotency-Key"), "venta-") || json.NewDecoder(r.Body).Decode(&salida) != nil ||
			len(salida.Productos) != 1 || salida.Productos[0].Cantidad != 2 {
			http.Error(w, "salida inválida", 400)
			return
		}
		descuentos.Add(1)
		w.WriteHeader(http.StatusNoContent)
	})

	var saldo atomic.Int32
	saldo.Store(8)
	var intentos atomic.Int32
	proveedores.HandleFunc("POST /api/v1/movimientos", func(w http.ResponseWriter, r *http.Request) {
		if intentos.Add(1) == 1 {
			w.WriteHeader(503)
			return
		}
		var m map[string]any
		if json.NewDecoder(r.Body).Decode(&m) != nil {
			w.WriteHeader(422)
			return
		}
		delta := int32(m["cantidad"].(float64))
		if m["tipo"] == "salida" {
			delta = -delta
		}
		m["id"] = vendedor
		m["saldo_anterior"] = saldo.Load()
		m["saldo_posterior"] = saldo.Add(delta)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(201)
		_ = json.NewEncoder(w).Encode(m)
	})
	mock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+token || r.Header.Get("X-Request-Id") == "" {
			http.Error(w, "faltan credenciales o trazabilidad", 401)
			return
		}
		proveedores.ServeHTTP(w, r)
	}))
	defer mock.Close()
	c := clientes.Nuevo(mock.URL, mock.URL)
	mux := http.NewServeMux()
	configurar(mux, false, service.Servicio{Datos: store.Store{Pool: db, Ajustes: clientes.NuevoStockMovimientos(mock.URL)}, Productos: c, Stock: c}, auth)
	server := httptest.NewServer(registrarSolicitudes(mux))
	defer server.Close()
	version := ""
	pedir := func(metodo, path, body string, esperado int, destino any) {
		t.Helper()
		r, err := http.NewRequestWithContext(ctx, metodo, server.URL+path, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		r.Header.Set("Authorization", "Bearer "+token)
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Idempotency-Key", "venta-e2e")
		r.Header.Set("X-Venta-Version", version)
		resp, err := server.Client().Do(r)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != esperado {
			b, _ := io.ReadAll(resp.Body)
			t.Fatalf("%s %s: HTTP %d: %s", metodo, path, resp.StatusCode, b)
		}
		if destino != nil {
			if err := json.NewDecoder(resp.Body).Decode(destino); err != nil {
				t.Fatal(err)
			}
		}
	}
	var venta, repetida, consultada service.Venta
	pedir("POST", "/api/ventas", cuerpoVenta, 201, &venta)
	pedir("POST", "/api/ventas", cuerpoVenta, 201, &repetida)
	pedir("POST", "/api/ventas", strings.Replace(cuerpoVenta, "debito", "credito", 1), 409, nil)
	pedir("GET", "/api/ventas/"+venta.ID, "", 200, &consultada)
	var lista []service.Venta
	pedir("GET", "/api/ventas", "", 200, &lista)
	if venta.ID == "" || venta.Estado != "confirmada" || venta.Total != 3000 || len(venta.Detalles) != 1 ||
		repetida.ID != venta.ID || consultada.ID != venta.ID || len(lista) != 1 || lista[0].ID != venta.ID || descuentos.Load() != 1 {
		t.Fatalf("Venta inconsistente: %+v, repetida=%s, consultada=%s, lista=%v, descuentos=%d", venta, repetida.ID, consultada.ID, lista, descuentos.Load())
	}

	path := "/api/ventas/" + venta.ID
	version = venta.Version
	// Simula el diario de una salida individual para verificar las tres cascadas.
	if _, err := db.Exec(ctx, "INSERT INTO movimientos_stock (venta_id,producto_id,cantidad,estado,movimiento_id) VALUES ($1,$2,2,'aplicada','original')", venta.ID, venta.Detalles[0].ProductoID); err != nil {
		t.Fatal(err)
	}
	var editada service.Venta
	cambio := `{"productos":[{"producto_id":"33333333-3333-4333-8333-333333333333","cantidad":3}]}`
	pedir("PUT", path, cambio, 503, nil)
	var pendiente service.Venta
	pedir("GET", path, "", 200, &pendiente)
	if pendiente.Pendiente == nil || pendiente.Total != 3000 {
		t.Fatal(pendiente)
	}
	pedir("DELETE", path, "", 409, nil)
	pedir("PUT", path, cambio, 200, &editada)
	if saldo.Load() != 7 {
		t.Fatal(saldo.Load())
	}
	if editada.Total != 4500 || editada.Version == version {
		t.Fatal(editada)
	}
	pedir("DELETE", path, "", 409, nil)
	version = editada.Version
	pedir("DELETE", path, "", 204, nil)
	pedir("GET", path, "", 404, nil)
	pedir("POST", "/api/ventas", cuerpoVenta, 409, nil)
	if saldo.Load() != 10 {
		t.Fatal(saldo.Load())
	}
	var restos int
	err = db.QueryRow(ctx, `SELECT (SELECT count(*) FROM detalles_venta WHERE venta_id=$1)
 + (SELECT count(*) FROM cambios_stock WHERE venta_id=$1)
 + (SELECT count(*) FROM auditoria WHERE venta_id=$1)
 + (SELECT count(*) FROM movimientos_stock WHERE venta_id=$1)`, venta.ID).Scan(&restos)
	if err != nil || restos != 0 || descuentos.Load() != 1 {
		t.Fatalf("restos=%d descuentos=%d error=%v", restos, descuentos.Load(), err)
	}
}
