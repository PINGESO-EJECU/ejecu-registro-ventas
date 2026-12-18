#!/usr/bin/env bash
set -Eeuo pipefail

script_dir="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
registro_dir="$(cd -- "$script_dir/.." && pwd)"
workspace_dir="$(cd -- "$registro_dir/.." && pwd)"
cd "$workspace_dir"

for command in docker curl jq; do
  if ! command -v "$command" >/dev/null 2>&1; then
    printf 'Falta el comando requerido: %s\n' "$command" >&2
    exit 1
  fi
done

new_uuid() {
  if [[ -r /proc/sys/kernel/random/uuid ]]; then
    cat /proc/sys/kernel/random/uuid
  elif command -v python3 >/dev/null 2>&1; then
    python3 -c 'import uuid; print(uuid.uuid4())'
  else
    printf 'Se necesita /proc/sys/kernel/random/uuid o python3 para generar claves.\n' >&2
    return 1
  fi
}

wait_http() {
  local url="$1" label="$2"
  printf 'Esperando %s...' "$label"
  for _ in {1..45}; do
    if curl -fsS "$url" >/dev/null 2>&1; then
      printf ' listo\n'
      return 0
    fi
    sleep 2
  done
  printf ' tiempo agotado (%s)\n' "$url" >&2
  return 1
}

printf '\n[1/5] Levantando Productos...\n'
docker compose --project-directory ejecu-productos \
  -f ejecu-productos/docker-compose.yaml up -d --build

printf '\n[2/5] Preparando PostgreSQL, migraciones y red de Stock...\n'
docker compose --project-directory stock_pingeso \
  -f stock_pingeso/docker-compose.yaml \
  -f stock_pingeso/docker-compose.mocks.yaml \
  -f stock_pingeso/docker-compose.productos-real.yaml \
  --profile dev up -d --build postgres migrate seed mocks mailpit

printf '\n[3/5] Levantando Registro-ventas con la conexión integrada...\n'
docker compose --project-directory ejecu-registro-ventas \
  -f ejecu-registro-ventas/docker-compose.yaml \
  -f ejecu-registro-ventas/docker-compose.dev.yaml \
  -f ejecu-registro-ventas/docker-compose.integracion-local.yaml \
  up -d --build

wait_http http://localhost:5142/healthz 'mock de sesión de Registro-ventas'
wait_http http://localhost:5141/readyz 'Registro-ventas y su base de datos'

printf '\n[4/5] Levantando la API y web de Stock con el JWKS compartido...\n'
docker compose --project-directory stock_pingeso \
  -f stock_pingeso/docker-compose.yaml \
  -f stock_pingeso/docker-compose.mocks.yaml \
  -f stock_pingeso/docker-compose.productos-real.yaml \
  -f ejecu-registro-ventas/docker-compose.stock-auth-local.yaml \
  --profile dev up -d --build backend frontend

wait_http http://localhost:5121/readyz 'Stock y su base de datos'
wait_http 'http://localhost:5131/api/productos?permite_venta=true' 'API de Productos'

printf '\n[5/5] Creando un producto y cargando 10 unidades en Stock...\n'
token="$(curl -fsS http://localhost:5142/token | jq -er '.token')"
nombre="Producto de prueba $(date +%Y%m%d-%H%M%S)"
producto_body="$(jq -n \
  --arg nombre "$nombre" \
  '{departamento_id:"1b4e28ba-2fa1-11d2-883f-0016d3cca427",nombre:$nombre,categoria_ids:["7c9e6679-7425-40de-944b-e07fc1f90ae7"],costo_unitario:2000,precio_venta:3500,tipo_impuesto:"IVA",permite_venta:true}')"
producto="$(curl -fsS -X POST http://localhost:5131/api/productos \
  -H 'Content-Type: application/json' \
  -d "$producto_body")"
producto_id="$(jq -er '.id' <<<"$producto")"

stock_body="$(jq -n --arg id "$producto_id" \
  '{producto_id:$id,tipo:"entrada",cantidad:10,motivo:"Carga para prueba de venta",referencia:"prueba-local"}')"
curl -fsS -X POST http://localhost:5121/api/v1/movimientos \
  -H "Authorization: Bearer $token" \
  -H "Idempotency-Key: $(new_uuid)" \
  -H "X-Request-Id: $(new_uuid)" \
  -H 'Content-Type: application/json' \
  -d "$stock_body" >/dev/null

catalogo="$(curl -fsS http://localhost:5141/api/catalogo/productos \
  -H "Authorization: Bearer $token")"
if ! jq -e --arg id "$producto_id" 'any(.[]; .id == $id)' <<<"$catalogo" >/dev/null; then
  printf 'El producto se creó, pero aún no aparece en el catálogo de Registro-ventas.\n' >&2
  exit 1
fi

printf '\nListo para probar en http://localhost:5140/sesion-dev\n'
printf 'Producto: %s (%s)\n' "$nombre" "$producto_id"
printf 'Stock cargado: 10 unidades\n'
