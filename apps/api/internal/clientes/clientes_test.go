package clientes

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"registro-ventas/internal/service"
)

func TestObtenerProducto(t *testing.T) {
	for _, caso := range []struct {
		nombre   string
		status   int
		body     string
		esperado error
		producto service.Producto
	}{
		{"valido", 200, `{"nombre":"Cuaderno","precio_venta":1500,"costo":900,"vendible":true}`, nil, service.Producto{Nombre: "Cuaderno", Precio: 1500, Costo: 900, Vendible: true}},
		{"cero_explicito", 200, `{"nombre":"Muestra","precio_venta":0,"costo":0,"vendible":false}`, nil, service.Producto{Nombre: "Muestra"}},
		{"precio_ausente", 200, `{"nombre":"Cuaderno","costo":900,"vendible":true}`, service.ErrExterno, service.Producto{}},
		{"precio_null", 200, `{"nombre":"Cuaderno","precio_venta":null,"costo":900,"vendible":true}`, service.ErrExterno, service.Producto{}},
		{"contrato_distinto", 200, `{"nombre":"Cuaderno","costo_unitario":900,"permite_venta":true,"activo":true}`, service.ErrExterno, service.Producto{}},
		{"costo_ausente", 200, `{"nombre":"Cuaderno","precio_venta":1500,"vendible":true}`, service.ErrExterno, service.Producto{}},
		{"vendible_ausente", 200, `{"nombre":"Cuaderno","precio_venta":1500,"costo":900}`, service.ErrExterno, service.Producto{}},
		{"precio_negativo", 200, `{"nombre":"Cuaderno","precio_venta":-1,"costo":900,"vendible":true}`, service.ErrExterno, service.Producto{}},
		{"no_existe", 404, `{}`, service.ErrNoExiste, service.Producto{}},
		{"caido", 503, `{}`, service.ErrExterno, service.Producto{}},
	} {
		t.Run(caso.nombre, func(t *testing.T) {
			servidor := transporte(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/api/productos/33333333-3333-4333-8333-333333333333" || r.Header.Get("Authorization") != "Bearer prueba" || r.Header.Get("X-Request-Id") != "req-prueba" {
					t.Error("ruta o credenciales incorrectas")
					w.WriteHeader(400)
					return
				}
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(caso.status)
				fmt.Fprint(w, caso.body)
			}))

			ctx := ConCredencial(t.Context(), Credencial{JWT: "prueba", RequestID: "req-prueba"})
			cliente := Nuevo(urlPrueba, urlPrueba)
			cliente.productos.Client = servidor
			p, err := cliente.Obtener(ctx, "33333333-3333-4333-8333-333333333333")
			if !errors.Is(err, caso.esperado) || p != caso.producto {
				t.Fatalf("producto=%+v error=%v; esperado=%+v error=%v", p, err, caso.producto, caso.esperado)
			}
		})
	}
}

const urlPrueba = "http://proveedor.test"

// Ejecuta la petición generada sin abrir puertos. Las pruebas E2E usan HTTP real.
func transporte(h http.Handler) respuestaLocal {
	return func(r *http.Request) (*http.Response, error) {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Result(), nil
	}
}

func TestDescontarPorLote(t *testing.T) {
	for estado, esperado := range map[int]error{200: nil, 201: nil, 204: nil, 409: service.ErrStock, 503: service.ErrExterno} {
		c := Nuevo(urlPrueba, urlPrueba)
		c.stock.Client = transporte(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method != "POST" || r.URL.Path != "/api/stock/salidas" || r.Header.Get("Idempotency-Key") != "venta-prueba" {
				t.Fatal(r.URL)
			}
			w.WriteHeader(estado)
		}))
		err := c.Descontar(t.Context(), "venta-prueba", []service.Item{{ProductoID: productoPruebaStock, Cantidad: 2}})
		if !errors.Is(err, esperado) {
			t.Fatalf("HTTP %d: %v", estado, err)
		}
	}
}

func TestProveedorInaccesibleNoConfirmaOperacion(t *testing.T) {
	caido := respuestaLocal(func(*http.Request) (*http.Response, error) { return nil, errors.New("sin conexión") })
	ctx := t.Context()
	c := Nuevo(urlPrueba, urlPrueba)
	c.productos.Client = caido
	c.stock.Client = caido
	_, producto := c.Obtener(ctx, productoPruebaStock)
	lote := c.Descontar(ctx, "venta-prueba", []service.Item{{ProductoID: productoPruebaStock, Cantidad: 1}})
	oficial := NuevoProductosOficial(urlPrueba)
	oficial.cliente.Client = caido
	_, ficha := oficial.ObtenerFicha(ctx, productoPruebaStock)
	m := NuevoStockMovimientos(urlPrueba)
	m.cliente.Client = caido
	_, movimiento := m.Mover(ctx, "cambio-prueba", ventaPruebaStock, productoPruebaStock, -1)
	for _, err := range []error{producto, lote, ficha, movimiento} {
		if !errors.Is(err, service.ErrExterno) {
			t.Fatal(err)
		}
	}
}
