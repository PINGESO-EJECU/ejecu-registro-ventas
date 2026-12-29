//go:build e2e

package main

import (
	"encoding/json"
	"fmt"

	"net/http"
	"net/http/httptest"
	"registro-ventas/internal/clientes"
	"registro-ventas/internal/service"
	"registro-ventas/internal/store"
	"strings"
	"sync/atomic"
	"testing"
)

func TestVentaE2E(t *testing.T) {
	ctx := t.Context()
	db := postgresPrueba(t)
	auth, firmar := identidadPrueba(t)
	token := firmar("ventas:consultar", "ventas:operar")
	var descuentos atomic.Int32
	var saldo atomic.Int32
	proveedores := proveedoresVentas(&descuentos, &saldo)
	mock := proveedorPrueba(t, token, proveedores)

	c := clientes.Nuevo(mock.URL, mock.URL)
	mux := http.NewServeMux()
	configurar(mux, false, service.Servicio{Datos: store.Store{Pool: db, Ajustes: clientes.NuevoStockMovimientos(mock.URL)}, Productos: c, Stock: c}, auth)
	server := httptest.NewServer(registrarSolicitudes(mux))
	defer server.Close()
	cliente := clienteE2E{t: t, server: server, token: token, clave: "venta-e2e"}
	pedir := cliente.pedir
	var venta, repetida, consultada service.Venta
	pedir("POST", "/api/ventas", cuerpoVenta, 201, &venta)
	pedir("POST", "/api/ventas", cuerpoVenta, 201, &repetida)
	pedir("POST", "/api/ventas", strings.Replace(cuerpoVenta, "debito", "credito", 1), 409, nil)
	pedir("GET", "/api/ventas/"+venta.ID, "", 200, &consultada)
	var lista service.PaginaVentas
	pedir("GET", "/api/ventas", "", 200, &lista)
	if venta.ID == "" || venta.Estado != "confirmada" || venta.Total != 3000 || len(venta.Detalles) != 1 ||
		repetida.ID != venta.ID || consultada.ID != venta.ID || lista.Total != 1 || len(lista.Items) != 1 || lista.Items[0].ID != venta.ID || descuentos.Load() != 1 {
		t.Fatalf("Venta inconsistente: %+v, repetida=%s, consultada=%s, lista=%+v, descuentos=%d", venta, repetida.ID, consultada.ID, lista, descuentos.Load())
	}

	path := "/api/ventas/" + venta.ID
	cliente.version = venta.Version
	// Simula el diario de una salida individual para verificar las cascadas.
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
	if editada.Total != 4500 || editada.Version == cliente.version {
		t.Fatal(editada)
	}
	pedir("DELETE", path, "", 409, nil)
	cliente.version = editada.Version
	pedir("DELETE", path, "", 204, nil)
	pedir("GET", path, "", 404, nil)
	pedir("POST", "/api/ventas", cuerpoVenta, 409, nil)
	if saldo.Load() != 10 {
		t.Fatal(saldo.Load())
	}
	var detalles, cambios, auditorias, movimientos, clavesEliminadas int
	err := db.QueryRow(ctx, `SELECT
 (SELECT count(*) FROM detalles_venta WHERE venta_id=$1),
 (SELECT count(*) FROM cambios_stock WHERE venta_id=$1),
 (SELECT count(*) FROM auditoria WHERE venta_id=$1),
 (SELECT count(*) FROM movimientos_stock WHERE venta_id=$1),
 (SELECT count(*) FROM claves_eliminadas WHERE clave=$2)`, venta.ID, cliente.clave).Scan(
		&detalles, &cambios, &auditorias, &movimientos, &clavesEliminadas,
	)
	if err != nil || detalles != 0 || cambios != 0 || auditorias != 3 || movimientos != 0 || clavesEliminadas != 1 || descuentos.Load() != 1 {
		t.Fatalf("detalles=%d cambios=%d auditorias=%d movimientos=%d claves_eliminadas=%d descuentos=%d error=%v",
			detalles, cambios, auditorias, movimientos, clavesEliminadas, descuentos.Load(), err)
	}
}

func proveedoresVentas(descuentos, saldo *atomic.Int32) *http.ServeMux {
	proveedores := http.NewServeMux()
	proveedores.HandleFunc("GET /api/productos/33333333-3333-4333-8333-333333333333", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"id":"33333333-3333-4333-8333-333333333333","nombre":"Cuaderno","sku":"LIB-000001","costo_unitario":900,"precio_venta":1500,"activo":true,"permite_venta":true,"costo":900,"vendible":true}`)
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
	return proveedores
}
