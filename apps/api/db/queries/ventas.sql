-- name: CrearVenta :one
-- Inserta una venta nueva. ON CONFLICT evita duplicados concurrentes para la
-- misma dupla (vendedor_id, clave) de idempotencia.
INSERT INTO ventas (vendedor_id, clave, huella, medio_pago, total)
VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (vendedor_id, clave) DO NOTHING
RETURNING *;

-- name: PorClave :one
-- Recupera una venta existente por vendedor y clave de idempotencia.
SELECT * FROM ventas
WHERE vendedor_id = $1 AND clave = $2;

-- name: PorID :one
-- Obtiene una venta por su UUID.
SELECT * FROM ventas
WHERE id = $1;

-- name: Detalles :many
-- Lista el detalle de productos de una venta en orden determinista.
SELECT * FROM detalles_venta
WHERE venta_id = $1
ORDER BY producto_id;

-- name: CrearDetalle :exec
-- Inserta una linea del detalle con el precio, costo y SKU historicos congelados.
INSERT INTO detalles_venta (
  venta_id,
  producto_id,
  sku,
  nombre,
  cantidad,
  precio_unitario,
  costo_unitario,
  subtotal
)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8);

-- name: Listar :many
-- Lista ventas confirmadas (incluyendo anuladas logicamente para historial)
-- dentro del rango opcional [desde, hasta).
SELECT * FROM ventas
WHERE estado = 'confirmada'
  AND (sqlc.narg('desde')::timestamptz IS NULL OR fecha >= sqlc.narg('desde')::timestamptz)
  AND (sqlc.narg('hasta')::timestamptz IS NULL OR fecha < sqlc.narg('hasta')::timestamptz)
ORDER BY fecha DESC, id DESC
LIMIT $1 OFFSET $2;

-- name: ContarVentas :one
-- Cuenta el total de ventas confirmadas (incluyendo anuladas logicamente)
-- dentro del rango opcional [desde, hasta).
SELECT COUNT(*)::int FROM ventas
WHERE estado = 'confirmada'
  AND (sqlc.narg('desde')::timestamptz IS NULL OR fecha >= sqlc.narg('desde')::timestamptz)
  AND (sqlc.narg('hasta')::timestamptz IS NULL OR fecha < sqlc.narg('hasta')::timestamptz);

-- name: CambiarEstado :one
-- Solo permite transicionar desde 'pendiente' (evita sobreescribir ventas ya
-- confirmadas o rechazadas por condiciones de carrera).
UPDATE ventas
SET estado = $2,
    version = version + 1
WHERE id = $1
  AND estado = 'pendiente'
RETURNING *;

-- name: AnularVenta :one
-- Anulacion logica (soft-delete) con control de concurrencia optimista.
-- Conserva la fila en 'ventas' y permite que la auditoria siga intacta.
UPDATE ventas
SET anulada_en = now(),
    version = version + 1
WHERE id = $1
  AND version = $2
  AND anulada_en IS NULL
RETURNING *;

-- name: Auditar :exec
-- Registra la accion de auditoria basica (compatible con llamadas actuales).
INSERT INTO auditoria (venta_id, usuario_id, accion)
VALUES ($1, $2, $3);

-- name: AuditarConDetalle :exec
-- Registra la accion de auditoria junto con contexto adicional en JSONB
-- (ej. motivo de anulacion, cambios de detalle, app_id o request_id).
INSERT INTO auditoria (venta_id, usuario_id, accion, detalle)
VALUES ($1, $2, $3, $4);
