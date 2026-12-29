// Simulador exclusivo de desarrollo; no se publica como servicio real.
package main

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5"
	"log"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

const producto = "33333333-3333-4333-8333-333333333333"
const lapiz = "44444444-4444-4444-8444-444444444444"
const usuario = "22222222-2222-4222-8222-222222222222"
const emisor = "registro-ventas-dev"
const audiencia = "registro-ventas"

func responder(w http.ResponseWriter, estado int, datos any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(estado)
	if datos != nil {
		_ = json.NewEncoder(w).Encode(datos)
	}
}
func main() {
	mux := rutas(abrirEstado)
	log.Print("Mocks locales listos")
	log.Fatal((&http.Server{Addr: ":8080", Handler: mux, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 10 * time.Second, IdleTimeout: 30 * time.Second}).ListenAndServe())
}
func rutas(abrir func(any, map[string]int64) func()) *http.ServeMux {
	publica, privada, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		log.Fatal(err)
	}
	codificar := base64.RawURLEncoding.EncodeToString
	token := func() string {
		cabecera, _ := json.Marshal(map[string]string{"alg": "EdDSA", "kid": "dev", "typ": "JWT"})
		ahora := time.Now()
		// En la integración local el mismo usuario de prueba opera Registro-ventas
		// y Stock. Este mock y sus permisos son exclusivos de desarrollo.
		datos, _ := json.Marshal(map[string]any{"iss": emisor, "aud": audiencia, "sub": usuario, "iat": ahora.Unix(), "exp": ahora.Add(time.Hour).Unix(), "permisos": []string{"ventas:operar", "ventas:consultar", "stock:operar", "stock:consultar"}})
		mensaje := codificar(cabecera) + "." + codificar(datos)
		return mensaje + "." + codificar(ed25519.Sign(privada, []byte(mensaje)))
	}
	autorizado := func(r *http.Request) bool {
		t := strings.Split(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "), ".")
		if len(t) != 3 {
			return false
		}
		firma, e := base64.RawURLEncoding.DecodeString(t[2])
		if e != nil || !ed25519.Verify(publica, []byte(t[0]+"."+t[1]), firma) {
			return false
		}
		b, e := base64.RawURLEncoding.DecodeString(t[1])
		if e != nil {
			return false
		}
		var c struct {
			Iss string `json:"iss"`
			Aud string `json:"aud"`
			Exp int64  `json:"exp"`
		}
		return json.Unmarshal(b, &c) == nil && c.Iss == emisor && c.Aud == audiencia && c.Exp > time.Now().Unix()
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(200) })
	mux.HandleFunc("GET /jwks", func(w http.ResponseWriter, r *http.Request) {
		responder(w, 200, map[string]any{"keys": []any{map[string]string{"kty": "OKP", "crv": "Ed25519", "alg": "EdDSA", "use": "sig", "kid": "dev", "x": codificar(publica)}}})
	})
	mux.HandleFunc("GET /token", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		responder(w, 200, map[string]string{"token": token()})
	})
	mux.HandleFunc("GET /sesion-dev", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		http.SetCookie(w, &http.Cookie{Name: "sesion", Value: token(), Path: "/", HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode, MaxAge: 3600})
		http.Redirect(w, r, "http://localhost:5190", http.StatusSeeOther)
	})
	var mu sync.Mutex
	saldos := map[string]int64{producto: 10, lapiz: 10}
	productos := map[string]map[string]any{
		producto: {"id": producto, "nombre": "Cuaderno de prueba", "sku": "LIB-000001", "precio_venta": 1500, "costo_unitario": 900, "permite_venta": true, "activo": true, "costo": 900, "vendible": true},
		lapiz:    {"id": lapiz, "nombre": "Lápiz de prueba", "sku": "LIB-000002", "precio_venta": 500, "costo_unitario": 300, "permite_venta": true, "activo": true, "costo": 300, "vendible": true},
	}
	type resultado struct {
		Huella string
		Estado int
	}
	resultados := map[string]resultado{}
	type movimientoDemo struct {
		ID             string `json:"id"`
		ProductoID     string `json:"producto_id"`
		Tipo           string `json:"tipo"`
		Cantidad       int64  `json:"cantidad"`
		Referencia     string `json:"referencia"`
		SaldoAnterior  int64  `json:"saldo_anterior"`
		SaldoPosterior int64  `json:"saldo_posterior"`
	}
	type registroDemo struct {
		Huella     string
		Movimiento movimientoDemo
	}
	individuales := map[string]registroDemo{}
	porID := map[string]movimientoDemo{}
	revertidos := map[string]bool{}

	rechazados := map[string]string{}
	estadoDemo := struct {
		Saldos       map[string]int64
		Lotes        map[string]resultado
		Individuales map[string]registroDemo
		Movimientos  map[string]movimientoDemo
		Revertidos   map[string]bool
		Rechazados   map[string]string
	}{saldos, resultados, individuales, porID, revertidos, rechazados}
	persistir := abrir(&estadoDemo, saldos)

	mux.HandleFunc("GET /api/productos/{id}", func(w http.ResponseWriter, r *http.Request) {
		if !autorizado(r) {
			responder(w, 401, nil)
			return
		}
		p, ok := productos[r.PathValue("id")]
		if !ok {
			responder(w, 404, nil)
			return
		}
		responder(w, 200, p)
	})
	mux.HandleFunc("GET /inventario-dev", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		id := r.URL.Query().Get("producto_id")
		if id == "" {
			id = producto
		}
		saldo, ok := saldos[id]
		if !ok {
			responder(w, 404, nil)
			return
		}
		responder(w, 200, map[string]any{"producto_id": id, "cantidad": saldo})
	})
	mux.HandleFunc("POST /api/stock/salidas", func(w http.ResponseWriter, r *http.Request) {
		if !autorizado(r) {
			responder(w, 401, nil)
			return
		}
		clave := r.Header.Get("Idempotency-Key")
		if clave == "" || r.Header.Get("X-Request-Id") == "" {
			responder(w, 400, nil)
			return
		}
		var entrada struct {
			Productos []struct {
				ID       string `json:"producto_id"`
				Cantidad int64  `json:"cantidad"`
			} `json:"productos"`
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 65536)).Decode(&entrada) != nil || len(entrada.Productos) == 0 {
			responder(w, 400, nil)
			return
		}
		totales := map[string]int64{}
		for _, i := range entrada.Productos {
			if productos[i.ID] == nil || i.Cantidad <= 0 || i.Cantidad > 1000000 || totales[i.ID] > 1000000-i.Cantidad {
				responder(w, 422, nil)
				return
			}
			totales[i.ID] += i.Cantidad
		}
		b, _ := json.Marshal(totales)
		huella := string(b)
		mu.Lock()
		defer mu.Unlock()
		if previo, ok := resultados[clave]; ok {
			if previo.Huella != huella {
				responder(w, 422, nil)
				return
			}
			responder(w, previo.Estado, nil)
			return
		}
		estado := 204
		for id, total := range totales {
			if total > saldos[id] {
				estado = 409
				break
			}
		}
		if estado == 204 {
			for id, total := range totales {
				saldos[id] -= total
			}
		}
		resultados[clave] = resultado{huella, estado}
		persistir()
		responder(w, estado, nil)
	})
	mux.HandleFunc("POST /api/v1/movimientos", func(w http.ResponseWriter, r *http.Request) {
		if !autorizado(r) {
			responder(w, 401, nil)
			return
		}
		clave := r.Header.Get("Idempotency-Key")
		var entrada struct {
			ProductoID string `json:"producto_id"`
			Tipo       string `json:"tipo"`
			Cantidad   int64  `json:"cantidad"`
			Motivo     string `json:"motivo"`
			Referencia string `json:"referencia"`
		}
		if len(clave) < 8 || len(clave) > 128 || r.Header.Get("X-Request-Id") == "" ||
			json.NewDecoder(http.MaxBytesReader(w, r.Body, 65536)).Decode(&entrada) != nil ||
			productos[entrada.ProductoID] == nil || entrada.Cantidad <= 0 || entrada.Cantidad > 1000000 ||
			entrada.Referencia == "" || (entrada.Tipo != "salida" && entrada.Tipo != "entrada") {
			responder(w, 422, nil)
			return
		}
		b, _ := json.Marshal(entrada)
		huella := string(b)
		mu.Lock()
		defer mu.Unlock()
		if previo, ok := individuales[clave]; ok {
			if previo.Huella != huella {
				responder(w, 409, nil)
				return
			}
			responder(w, 201, previo.Movimiento)
			return
		}
		if previo, ok := rechazados[clave]; ok {
			if previo == huella {
				responder(w, 409, map[string]string{"codigo": "stock_insuficiente"})
			} else {
				responder(w, 409, nil)
			}
			return
		}
		if entrada.Tipo == "salida" && entrada.Cantidad > saldos[entrada.ProductoID] {
			if entrada.Motivo == "Cambio de venta" {
				rechazados[clave] = huella
				persistir()
				responder(w, 409, map[string]string{"codigo": "stock_insuficiente"})
			} else {
				responder(w, 409, nil)
			}
			return
		}
		if entrada.Tipo == "entrada" && entrada.Motivo != "Cambio de venta" {
			original, ok := porID[entrada.Referencia]
			if !ok || original.Tipo != "salida" || original.ProductoID != entrada.ProductoID || original.Cantidad != entrada.Cantidad || revertidos[original.ID] {
				responder(w, 409, nil)
				return
			}
		}
		var id [16]byte
		if _, err := rand.Read(id[:]); err != nil {
			responder(w, 500, nil)
			return
		}
		id[6] = (id[6] & 0x0f) | 0x40
		id[8] = (id[8] & 0x3f) | 0x80
		uuid := fmt.Sprintf("%x-%x-%x-%x-%x", id[:4], id[4:6], id[6:8], id[8:10], id[10:])
		antes := saldos[entrada.ProductoID]
		if entrada.Tipo == "salida" {
			saldos[entrada.ProductoID] -= entrada.Cantidad
		} else {
			saldos[entrada.ProductoID] += entrada.Cantidad
			if entrada.Motivo != "Cambio de venta" {
				revertidos[entrada.Referencia] = true
			}
		}
		m := movimientoDemo{uuid, entrada.ProductoID, entrada.Tipo, entrada.Cantidad, entrada.Referencia, antes, saldos[entrada.ProductoID]}
		individuales[clave] = registroDemo{huella, m}
		porID[m.ID] = m
		persistir()
		responder(w, 201, m)
	})
	return mux
}

// Solo desarrollo. Una instancia y un único snapshot, separado de las tablas
// de Ventas. Un fallo de escritura detiene el simulador antes de confirmar.
func abrirEstado(estado any, saldos map[string]int64) func() {
	ctx := context.Background()
	db, err := pgx.Connect(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		log.Fatal(err)
	}
	var exclusivo bool
	if err = db.QueryRow(ctx, "SELECT pg_try_advisory_lock(5192)").Scan(&exclusivo); err != nil || !exclusivo {
		log.Fatal("No se pudo bloquear el inventario de desarrollo")
	}
	if _, err = db.Exec(ctx, "CREATE TABLE IF NOT EXISTS inventario_dev (id integer PRIMARY KEY, datos jsonb NOT NULL)"); err != nil {
		log.Fatal(err)
	}
	guardar := func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if _, e := db.Exec(ctx, "INSERT INTO inventario_dev VALUES (1,$1) ON CONFLICT(id) DO UPDATE SET datos=EXCLUDED.datos", estado); e != nil {
			log.Fatal(e)
		}
	}
	var b []byte
	err = db.QueryRow(ctx, "SELECT datos FROM inventario_dev WHERE id=1").Scan(&b)
	if errors.Is(err, pgx.ErrNoRows) {
		// El mock anterior era volátil. Descontar las ventas históricas una sola vez.
		for id, inicial := range saldos {
			var vendido int64
			err = db.QueryRow(ctx, `SELECT COALESCE(sum(cantidad),0) FROM detalles_venta d
 JOIN ventas v ON v.id=d.venta_id WHERE v.estado='confirmada' AND d.producto_id=$1`, id).Scan(&vendido)
			if err != nil {
				log.Fatal(err)
			}
			saldos[id] = max(0, inicial-vendido)
		}
		guardar()
	} else if err != nil {
		log.Fatal(err)
	} else if err = json.Unmarshal(b, estado); err != nil {
		log.Fatal(err)
	}
	return guardar
}
