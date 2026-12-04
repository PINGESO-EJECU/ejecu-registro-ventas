package main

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

// Sustituye únicamente la persistencia y los proveedores. Las rutas, permisos,
// validaciones, cálculos e idempotencia se ejecutan a través del servicio real.
type ventaMemoria struct {
	lecturasPrueba
	venta                     service.Venta
	producto                  service.Producto
	falloProducto, falloStock error
	claves                    []string
}

func (m *ventaMemoria) PorClave(_ context.Context, _, _ string) (service.Venta, error) {
	if m.venta.ID == "" {
		return service.Venta{}, service.ErrNoExiste
	}
	return m.venta, nil
}
func (m *ventaMemoria) Crear(_ context.Context, v service.Venta, _ string) (service.Venta, error) {
	v.ID = vendedor
	v.Estado = "pendiente"
	v.Version = v.Revision()
	m.venta = v
	return v, nil
}
func (m *ventaMemoria) Estado(_ context.Context, v service.Venta, estado string) (service.Venta, error) {
	v.Estado = estado
	m.venta = v
	return v, nil
}
func (m *ventaMemoria) Cambiar(_ context.Context, id, version string, req service.CambioPendiente, calcular func(service.Venta) (service.Venta, error)) (service.Venta, error) {
	if m.venta.ID != id || version != m.venta.Version || req.Usuario != vendedor {
		return service.Venta{}, service.ErrCambio
	}
	if req.Borrar {
		m.venta = service.Venta{}
		return m.venta, nil
	}
	v, err := calcular(m.venta)
	if err == nil {
		v.Version = v.Revision()
		m.venta = v
	}
	return v, err
}
func (m *ventaMemoria) Obtener(context.Context, string) (service.Producto, error) {
	return m.producto, m.falloProducto
}
func (m *ventaMemoria) Descontar(_ context.Context, clave string, _ []service.Item) error {
	m.claves = append(m.claves, clave)
	return m.falloStock
}

func TestFlujoVentasSinRed(t *testing.T) {
	auth, firmar := identidadPrueba(t)
	token := firmar("ventas:operar")
	m := &ventaMemoria{producto: service.Producto{Nombre: "Cuaderno", Vendible: true, Precio: 1500}}
	mux := http.NewServeMux()
	configurar(mux, false, service.Servicio{Datos: m, Productos: m, Stock: m}, auth)
	handler := registrarSolicitudes(mux)
	pedir := func(metodo, ruta, body string, esperado int) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(metodo, "/api/ventas"+ruta, strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+token)
		r.Header.Set("Idempotency-Key", "compra")
		r.Header.Set("X-Venta-Version", m.venta.Version)
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != esperado || w.Header().Get("X-Request-Id") == "" {
			t.Fatalf("%s %s HTTP %d: %s", metodo, ruta, w.Code, w.Body)
		}
		return w
	}
	precio := "/productos/33333333-3333-4333-8333-333333333333"
	pedir("GET", precio, "", 200)
	m.producto.Vendible = false
	pedir("GET", precio, "", 422)
	pedir("POST", "", cuerpoVenta, 422)
	m.producto.Vendible = true
	m.falloProducto = service.ErrNoExiste
	pedir("GET", precio, "", 404)
	m.falloProducto = errors.New("fallo interno privado")
	if strings.Contains(pedir("POST", "", cuerpoVenta, 500).Body.String(), "privado") {
		t.Fatal("filtró el error interno")
	}
	m.falloProducto = nil
	m.falloStock = service.ErrExterno
	pedir("POST", "", cuerpoVenta, 503)
	if m.venta.Estado != "pendiente" {
		t.Fatal(m.venta)
	}
	m.falloStock = nil
	pedir("POST", "", cuerpoVenta, 201)
	pedir("POST", "", cuerpoVenta, 201)
	pedir("POST", "", strings.Replace(cuerpoVenta, "debito", "credito", 1), 409)
	if len(m.claves) != 2 || m.claves[0] != m.claves[1] || m.venta.Total != 3000 {
		t.Fatal(m)
	}
	cambio := `{"productos":[{"producto_id":"33333333-3333-4333-8333-333333333333","cantidad":3}]}`
	m.producto.Precio = 9999
	var editada service.Venta
	w := pedir("PUT", "/"+vendedor, cambio, 200)
	if err := json.Unmarshal(w.Body.Bytes(), &editada); err != nil || editada.Total != 4500 || editada.MedioPago != "debito" {
		t.Fatal(editada, err)
	}
	pedir("DELETE", "/"+vendedor, "", 204)
	if m.venta.ID != "" {
		t.Fatal(m.venta)
	}
	m.falloStock = service.ErrStock
	pedir("POST", "", cuerpoVenta, 409)
	pedir("POST", "", cuerpoVenta, 409)
	if len(m.claves) != 3 || m.venta.Estado != "rechazada" {
		t.Fatal(m)
	}
}

func TestSeleccionProveedor(t *testing.T) {
	for _, modo := range []string{"individual", "lote-simulado", "invalido"} {
		s, err := nuevoServicio(nil, "http://productos", "http://stock", "dev", modo)
		if modo == "invalido" {
			if err == nil {
				t.Fatal(modo)
			}
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		_, individual := s.Stock.(service.CoordinadorStock)
		if individual != (modo == "individual") {
			t.Fatalf("%s: %T", modo, s.Stock)
		}
	}
}
func TestOrigenAjenoNoModificaVentas(t *testing.T) {
	auth, firmar := identidadPrueba(t)
	mux := http.NewServeMux()
	configurar(mux, false, service.Servicio{}, auth)
	for _, method := range []string{"PUT", "DELETE"} {
		r := httptest.NewRequest(method, "/api/ventas/"+vendedor, nil)
		r.AddCookie(&http.Cookie{Name: "sesion", Value: firmar("ventas:operar")})
		r.Header.Set("Origin", "http://otro.test")
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		if w.Code != 403 {
			t.Fatal(method, w.Code)
		}
	}
}
