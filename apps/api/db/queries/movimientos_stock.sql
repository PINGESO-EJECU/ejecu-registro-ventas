-- name: InicializarMovimientosStock :execrows
INSERT INTO movimientos_stock (venta_id, producto_id, cantidad)
SELECT venta_id, producto_id, cantidad FROM detalles_venta
WHERE venta_id = sqlc.arg(venta_id)::uuid;

-- name: BloquearMovimientosStock :one
SELECT pg_try_advisory_lock(hashtextextended(sqlc.arg(clave)::text, 0::bigint))::boolean AS adquirido;

-- name: DesbloquearMovimientosStock :one
SELECT pg_advisory_unlock(hashtextextended(sqlc.arg(clave)::text, 0::bigint))::boolean AS liberado;

-- name: LeerMovimientosStock :many
SELECT producto_id, cantidad, estado, movimiento_id
FROM movimientos_stock WHERE venta_id = sqlc.arg(venta_id)::uuid
ORDER BY producto_id;

-- name: GuardarMovimientoStock :execrows
UPDATE movimientos_stock
SET estado = sqlc.arg(estado_nuevo)::text, movimiento_id = sqlc.arg(movimiento_id_nuevo)::text
WHERE venta_id = sqlc.arg(venta_id)::uuid
  AND producto_id = sqlc.arg(producto_id)::uuid
  AND cantidad = sqlc.arg(cantidad)::integer
  AND (movimiento_id = '' OR movimiento_id = sqlc.arg(movimiento_id_nuevo)::text)
  AND (
    (estado = 'pendiente' AND sqlc.arg(estado_nuevo)::text = 'enviando') OR
    (estado = 'enviando' AND sqlc.arg(estado_nuevo)::text IN ('enviando', 'aplicada', 'rechazada')) OR
    (estado = 'aplicada' AND sqlc.arg(estado_nuevo)::text = 'revirtiendo') OR
    (estado = 'revirtiendo' AND sqlc.arg(estado_nuevo)::text IN ('revirtiendo', 'revertida'))
  );
