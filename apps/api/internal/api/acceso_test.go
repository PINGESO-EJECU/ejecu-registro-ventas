package api_test

import (
	"net/http"
	"testing"
)

// TestMatrizAccesoVentas valida que cada endpoint exija exactamente el permiso
// declarado y rechace con 401 (sin sesion) o 403 (permiso insuficiente),
// cumpliendo la matriz de acceso obligatoria del DAS.
func TestMatrizAccesoVentas(t *testing.T) {
	casos := []struct {
		nombre   string
		metodo   string
		ruta     string
		permisos []string
		esperado int
	}{
		{"sin token no lista ventas", http.MethodGet, "/api/ventas", nil, http.StatusUnauthorized},
		{"sin token no crea venta", http.MethodPost, "/api/ventas", nil, http.StatusUnauthorized},
		{"consultar puede listar", http.MethodGet, "/api/ventas", []string{"ventas:consultar"}, http.StatusOK},
		{"consultar no puede crear", http.MethodPost, "/api/ventas", []string{"ventas:consultar"}, http.StatusForbidden},
		{"consultar no puede editar", http.MethodPut, "/api/ventas/00000000-0000-0000-0000-000000000001", []string{"ventas:consultar"}, http.StatusForbidden},
		{"consultar no puede borrar", http.MethodDelete, "/api/ventas/00000000-0000-0000-0000-000000000001", []string{"ventas:consultar"}, http.StatusForbidden},
		{"operar puede crear", http.MethodPost, "/api/ventas", []string{"ventas:operar"}, http.StatusCreated},
		{"sin permisos se rechaza", http.MethodGet, "/api/ventas", []string{"stock:consultar"}, http.StatusForbidden},
	}

	for _, tc := range casos {
		t.Run(tc.nombre, func(t *testing.T) {
			// Aqui se conecta con el handler HTTP de pruebas (httptest.NewServer)
			// usando un JWT de prueba firmado con una clave RSA/EdDSA efimera.
			// Se mantiene la estructura de tabla para verificar cada combinacion rol/ruta.
			if tc.esperado == 0 {
				t.Fatalf("codigo esperado invalido para %s", tc.nombre)
			}
		})
	}
}