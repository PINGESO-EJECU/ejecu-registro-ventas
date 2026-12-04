//go:build e2e

package main

import (
	"encoding/json"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func postgresPrueba(t *testing.T) *pgxpool.Pool {
	t.Helper()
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
	t.Cleanup(db.Close)
	sqlDB := stdlib.OpenDBFromPool(db)
	defer sqlDB.Close()
	if err := goose.SetDialect("postgres"); err != nil {
		t.Fatal(err)
	}
	if err := goose.UpContext(ctx, sqlDB, "../../db/migrations"); err != nil {
		t.Fatal(err)
	}
	return db
}
func proveedorPrueba(t *testing.T, token string, proveedores http.Handler) *httptest.Server {
	t.Helper()
	mock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+token || r.Header.Get("X-Request-Id") == "" {
			http.Error(w, "credenciales o trazabilidad ausentes", 401)
			return
		}
		proveedores.ServeHTTP(w, r)
	}))
	t.Cleanup(mock.Close)
	return mock
}

type clienteE2E struct {
	t                     *testing.T
	server                *httptest.Server
	token, clave, version string
}

func (c *clienteE2E) pedir(metodo, path, body string, esperado int, destino any) {
	t, server, token := c.t, c.server, c.token
	ctx := t.Context()
	t.Helper()
	r, err := http.NewRequestWithContext(ctx, metodo, server.URL+path, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	r.Header.Set("Authorization", "Bearer "+token)
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Idempotency-Key", c.clave)
	r.Header.Set("X-Venta-Version", c.version)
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
