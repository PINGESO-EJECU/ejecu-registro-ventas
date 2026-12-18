#!/usr/bin/env bash
set -Eeuo pipefail

script_dir="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
ventas_dir="$(cd -- "$script_dir/.." && pwd)"
workspace_dir="$(cd -- "$ventas_dir/.." && pwd)"
identidad_dir="$workspace_dir/ejecu-microservicio-BT-grupo6-main"
productos_dir="$workspace_dir/ejecu-productos"
stock_dir="$workspace_dir/stock_pingeso"

for command in docker curl; do
  if ! command -v "$command" >/dev/null 2>&1; then
    printf 'Falta el comando requerido: %s\n' "$command" >&2
    exit 1
  fi
done

compose() {
  local project_dir="$1"
  shift
  docker compose --project-directory "$project_dir" "$@"
}

wait_http() {
  local url="$1" label="$2"
  printf 'Esperando %s...' "$label"
  for _ in {1..60}; do
    if curl -fsS "$url" >/dev/null 2>&1; then
      printf ' listo\n'
      return 0
    fi
    sleep 2
  done
  printf ' tiempo agotado (%s)\n' "$url" >&2
  return 1
}

wait_identity_network_alias() {
  local aliases
  printf 'Esperando el alias Docker identidad en pingeso-integracion...'
  for _ in {1..30}; do
    aliases="$(docker inspect --format '{{range $name, $network := .NetworkSettings.Networks}}{{if eq $name "pingeso-integracion"}}{{$network.Aliases}}{{end}}{{end}}' base-tecnica-backend-1 2>/dev/null || true)"
    if grep -qw 'identidad' <<<"$aliases"; then
      printf ' listo\n'
      return 0
    fi
    sleep 2
  done
  printf ' no está conectado\n' >&2
  printf 'El backend de Grupo 6 no quedó conectado a pingeso-integracion con el alias identidad.\n' >&2
  return 1
}

if [[ ! -d "$identidad_dir" || ! -d "$productos_dir" || ! -d "$stock_dir" ]]; then
  printf 'Falta un repositorio esperado dentro de %s.\n' "$workspace_dir" >&2
  exit 1
fi

if [[ ! -f "$identidad_dir/.env" ]]; then
  cp "$identidad_dir/.env.example" "$identidad_dir/.env"
  printf 'Se creó el .env local de Grupo 6 desde .env.example.\n'
fi
if grep -q '^JWT_AUDIENCES=' "$identidad_dir/.env"; then
  sed -i 's/^JWT_AUDIENCES=.*/JWT_AUDIENCES=catalogo,stock,registro-ventas/' "$identidad_dir/.env"
else
  printf '\nJWT_AUDIENCES=catalogo,stock,registro-ventas\n' >> "$identidad_dir/.env"
fi

if ! docker network inspect pingeso-integracion >/dev/null 2>&1; then
  docker network create pingeso-integracion >/dev/null
fi

printf '\n[1/5] Levantando Identidad (Grupo 6) y su JWKS...\n'
compose "$identidad_dir" \
  -f "$identidad_dir/docker-compose.yaml" \
  -f "$identidad_dir/docker-compose.integracion.yaml" \
  --profile dev up -d --build postgres migrate seed
compose "$identidad_dir" \
  -f "$identidad_dir/docker-compose.yaml" \
  -f "$identidad_dir/docker-compose.integracion.yaml" \
  --profile dev up -d --build --force-recreate backend frontend

wait_http 'http://localhost:5161/healthz' 'API de Identidad'
wait_http 'http://localhost:5161/.well-known/jwks.json' 'JWKS de Grupo 6'
wait_identity_network_alias

printf '\n[2/5] Levantando Productos...\n'
compose "$productos_dir" \
  -f "$productos_dir/docker-compose.yaml" \
  up -d --build

printf '\n[3/5] Preparando PostgreSQL, migraciones y datos de Stock...\n'
compose "$stock_dir" \
  -f "$stock_dir/docker-compose.yaml" \
  -f "$stock_dir/docker-compose.productos-real.yaml" \
  --profile dev up -d --build postgres migrate seed

printf '\n[4/5] Levantando Stock con el JWKS de Grupo 6...\n'
compose "$stock_dir" \
  -f "$stock_dir/docker-compose.yaml" \
  -f "$stock_dir/docker-compose.productos-real.yaml" \
  -f "$ventas_dir/docker-compose.stock-auth-local.yaml" \
  --profile dev up -d --build backend frontend

wait_http 'http://localhost:5121/readyz' 'API de Stock'
wait_http 'http://localhost:5131/api/productos?permite_venta=true' 'API de Productos'

printf '\n[5/5] Levantando Registro-ventas después de sus dependencias...\n'
compose "$ventas_dir" \
  -f "$ventas_dir/docker-compose.yaml" \
  -f "$ventas_dir/docker-compose.integracion-local.yaml" \
  -f "$ventas_dir/docker-compose.identidad-grupo6.yaml" \
  up -d --build --force-recreate backend

wait_http 'http://localhost:5141/readyz' 'Registro-ventas'

printf '\nIntegración local levantada.\n'
printf 'Identidad:       http://localhost:5160\n'
printf 'Registro-ventas: http://localhost:5140\n'
printf 'Productos API:   http://localhost:5131\n'
printf 'Stock API:       http://localhost:5121\n'
printf 'Inicia sesión en Identidad y luego abre Registro-ventas con el mismo host (localhost).\n'
printf 'Mailpit no se inicia; no es necesario para JWT y su puerto 8025 puede estar ocupado.\n'
