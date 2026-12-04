#!/bin/bash

# Requiere curl y jq

set -e

API="http://localhost:5141"
MOCK="http://localhost:5142"

# Get token
TOKEN=$(curl -sS "$MOCK/token" | jq -r '.token')

# Get inventory before
ANTES=$(curl -sS "$MOCK/inventario-dev" | jq -r '.cantidad')

if [ "$ANTES" -lt 2 ]; then
    echo "El inventario de prueba tiene menos de dos unidades."
    exit 1
fi

# Prepare headers
AUTHORIZATION="Bearer $TOKEN"
IDEMPOTENCY_KEY=$(cat /proc/sys/kernel/random/uuid)

# Prepare JSON body
BODY=$(cat <<EOF
{
  "medio_pago": "debito",
  "productos": [
    {
      "producto_id": "33333333-3333-4333-8333-333333333333",
      "cantidad": 2
    }
  ]
}
EOF
)

# First POST request
VENTA=$(curl -sS -X POST "$API/api/ventas" \
  -H "Authorization: $AUTHORIZATION" \
  -H "Idempotency-Key: $IDEMPOTENCY_KEY" \
  -H "Content-Type: application/json" \
  -d "$BODY" | jq -c '.')

# Second POST request (same data)
REPETIDA=$(curl -sS -X POST "$API/api/ventas" \
  -H "Authorization: $AUTHORIZATION" \
  -H "Idempotency-Key: $IDEMPOTENCY_KEY" \
  -H "Content-Type: application/json" \
  -d "$BODY" | jq -c '.')

# Get inventory after
DESPUES=$(curl -sS "$MOCK/inventario-dev" | jq -r '.cantidad')

# Query the first sale by ID
venta_id=$(echo $VENTA | jq -r '.id')
CONSULTA=$(curl -sS "$API/api/ventas/$venta_id" \
  -H "Authorization: $AUTHORIZATION")

# Validation checks
venta_estado=$(echo $VENTA | jq -r '.estado')
venta_total=$(echo $VENTA | jq -r '.total')
repetida_id=$(echo $REPETIDA | jq -r '.id')
consulta_id=$(echo $CONSULTA | jq -r '.id')
if [ "$venta_estado" != "confirmada" ] || \
   [ "$venta_total" != 3000 ] || \
   [ "$venta_id" != "$repetida_id" ] || \
   [ "$consulta_id" != "$venta_id" ] || \
   [ $((ANTES-DESPUES)) -ne 2 ]; then
    echo "Fallo la comprobación de venta o idempotencia."
    exit 1
fi

# Output results as JSON
RESULT=$(jq -n \
  --arg estado $venta_estado \
  --argjson total $venta_total \
  --argjson stockantes $ANTES \
  --argjson stockdespues $DESPUES \
  --argjson reintentomismaventa "true" \
  --argjson consultacorrecta "true" \
  '{
    "Estado": $estado,
    "Total": $total,
    "StockAntes": $stockantes,
    "StockDespues": $stockdespues,
    "ReintentoMismaVenta": $reintentomismaventa,
    "ConsultaCorrecta": $consultacorrecta
  }')

echo "$RESULT"
