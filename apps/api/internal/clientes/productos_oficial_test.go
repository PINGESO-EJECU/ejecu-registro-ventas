package clientes

import (
	"errors"
	"fmt"
	"net/http"
	"reflect"

	"testing"

	"registro-ventas/internal/service"
)

func TestProductosOficial(t *testing.T) {
	const id = "33333333-3333-4333-8333-333333333333"
	const valido = `{"id":"` + id + `","nombre":"Cuaderno","sku":"LIB-001","costo_unitario":900,"precio_venta":1500,"activo":true,"permite_venta":true}`
	precioBase := int64(1500)
	for _, c := range []struct {
		nombre   string
		status   int
		body     string
		esperado error
		ficha    service.FichaProducto
	}{
		{"valido", 200, valido, nil, service.FichaProducto{Nombre: "Cuaderno", SKU: "LIB-001", Costo: 900, PrecioVenta: &precioBase, Activo: true, PermiteVenta: true}},
		{"precio_null", 200, `{"id":"` + id + `","nombre":"Cuaderno","sku":"LIB-001","costo_unitario":0,"precio_venta":null,"activo":true,"permite_venta":false}`, nil, service.FichaProducto{Nombre: "Cuaderno", SKU: "LIB-001", Activo: true}},
		{"precio_ausente", 200, `{"id":"` + id + `","nombre":"Cuaderno","sku":"LIB-001","costo_unitario":900,"activo":true,"permite_venta":true}`, service.ErrExterno, service.FichaProducto{}},
		{"costo_ausente", 200, `{"id":"` + id + `","nombre":"Cuaderno","sku":"LIB-001","precio_venta":1500,"activo":true,"permite_venta":true}`, service.ErrExterno, service.FichaProducto{}},
		{"activo_ausente", 200, `{"id":"` + id + `","nombre":"Cuaderno","sku":"LIB-001","costo_unitario":900,"precio_venta":1500,"permite_venta":true}`, service.ErrExterno, service.FichaProducto{}},
		{"identidad_distinta", 200, `{"id":"44444444-4444-4444-8444-444444444444","nombre":"Cuaderno","sku":"LIB-001","costo_unitario":900,"precio_venta":1500,"activo":true,"permite_venta":true}`, service.ErrExterno, service.FichaProducto{}},
		{"json_invalido", 200, valido + `{}`, service.ErrExterno, service.FichaProducto{}},
		{"no_existe", 404, `{}`, service.ErrNoExiste, service.FichaProducto{}},
		{"caido", 503, `{}`, service.ErrExterno, service.FichaProducto{}},
	} {
		t.Run(c.nombre, func(t *testing.T) {
			s := transporte(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != "GET" || r.URL.Path != "/api/productos/"+id || r.Header.Get("Authorization") != "Bearer prueba" || r.Header.Get("X-Request-Id") != "req-prueba" {
					t.Error("solicitud incompatible")
				}
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(c.status)
				fmt.Fprint(w, c.body)
			}))

			ctx := ConCredencial(t.Context(), Credencial{JWT: "prueba", RequestID: "req-prueba"})
			cliente := NuevoProductosOficial(urlPrueba)
			cliente.cliente.Client = s
			f, err := cliente.ObtenerFicha(ctx, id)
			if !errors.Is(err, c.esperado) || !reflect.DeepEqual(f, c.ficha) {
				t.Fatalf("ficha=%+v err=%v", f, err)
			}
		})
	}
}
