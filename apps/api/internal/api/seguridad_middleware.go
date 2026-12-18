package api

import (
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"strings"
)

const cabeceraRequestID = "X-Request-Id"

// ConfiguracionSeguridad define los origenes permitidos para proteger
// endpoints que usan cookies HttpOnly contra ataques CSRF.
type ConfiguracionSeguridad struct {
	OrigenesPermitidos map[string]struct{}
}

// NuevaConfiguracionSeguridad construye la lista blanca de origenes
// a partir de FRONTEND_URL (pueden ser varias URLs separadas por coma).
func NuevaConfiguracionSeguridad(frontendURL string) ConfiguracionSeguridad {
	origenes := make(map[string]struct{})
	for _, parte := range strings.Split(frontendURL, ",") {
		limpio := strings.TrimRight(strings.TrimSpace(parte), "/")
		if limpio != "" {
			origenes[limpio] = struct{}{}
		}
	}
	return ConfiguracionSeguridad{OrigenesPermitidos: origenes}
}

// MiddlewareSeguridad aplica protecciones transversales en cada request HTTP:
//  1. Asegura X-Request-Id para correlacionar logs entre microservicios (DAS).
//  2. Elimina cabeceras de identidad falsificables enviadas por clientes externos
//     (anti-spoofing: la identidad SOLO puede venir del JWT validado por JWKS).
//  3. Verifica Origin en metodos que mutan estado (anti-CSRF con cookies HttpOnly).
//  4. Agrega cabeceras defensivas basicas.
func (c ConfiguracionSeguridad) MiddlewareSeguridad(siguiente http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Cabeceras defensivas minimas para evitar MIME sniffing y clickjacking.
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")

		// Si el gateway no envio X-Request-Id, generamos uno criptograficamente aleatorio.
		if strings.TrimSpace(r.Header.Get(cabeceraRequestID)) == "" {
			r.Header.Set(cabeceraRequestID, generarIDRequest())
		}
		w.Header().Set(cabeceraRequestID, r.Header.Get(cabeceraRequestID))

		// ANTI-SPOOFING: eliminamos cualquier cabecera comun de suplantacion de identidad
		// antes de llegar a los handlers. Asi ningun cliente puede hacerse pasar por otro
		// usuario o aplicacion inyectando X-User-Id, X-Vendedor-Id o X-App-Id.
		r.Header.Del("X-User-Id")
		r.Header.Del("X-Vendedor-Id")
		r.Header.Del("X-App-Id")
		r.Header.Del("X-Role")
		r.Header.Del("X-Roles")

		// ANTI-CSRF: en operaciones que modifican datos (POST, PUT, PATCH, DELETE),
		// si viene la cabecera Origin (navegador) validamos que pertenezca a la lista blanca.
		if esMetodoMutacion(r.Method) {
			origen := strings.TrimRight(strings.TrimSpace(r.Header.Get("Origin")), "/")
			if origen != "" {
				if _, ok := c.OrigenesPermitidos[origen]; !ok {
					http.Error(w, `{"title":"Origen no permitido","status":403}`, http.StatusForbidden)
					return
				}
			}
		}

		siguiente.ServeHTTP(w, r)
	})
}

func esMetodoMutacion(metodo string) bool {
	switch metodo {
	case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		return true
	default:
		return false
	}
}

func generarIDRequest() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "req-indeterminado"
	}
	return hex.EncodeToString(b)
}
