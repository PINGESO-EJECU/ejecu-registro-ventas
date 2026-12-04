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
			servidor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/api/productos/33333333-3333-4333-8333-333333333333" || r.Header.Get("Authorization") != "Bearer prueba" || r.Header.Get("X-Request-Id") != "req-prueba" {
					t.Error("ruta o credenciales incorrectas")
					w.WriteHeader(400)
					return
				}
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(caso.status)
				fmt.Fprint(w, caso.body)
			}))
			defer servidor.Close()
			ctx := ConCredencial(t.Context(), Credencial{JWT: "prueba", RequestID: "req-prueba"})
			p, err := Nuevo(servidor.URL, servidor.URL).Obtener(ctx, "33333333-3333-4333-8333-333333333333")
			if !errors.Is(err, caso.esperado) || p != caso.producto {
				t.Fatalf("producto=%+v error=%v; esperado=%+v error=%v", p, err, caso.producto, caso.esperado)
			}
		})
	}
}
