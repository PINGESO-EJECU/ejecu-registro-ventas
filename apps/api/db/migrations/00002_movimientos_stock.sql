-- +goose Up
CREATE TABLE movimientos_stock (
 venta_id uuid NOT NULL,
 producto_id uuid NOT NULL,
 cantidad integer NOT NULL CHECK (cantidad > 0),
 estado text NOT NULL DEFAULT 'pendiente' CHECK (estado IN (
  'pendiente', 'enviando', 'aplicada', 'rechazada', 'revirtiendo', 'revertida'
 )),
 movimiento_id text NOT NULL DEFAULT '',
 PRIMARY KEY (venta_id, producto_id),
 FOREIGN KEY (venta_id, producto_id) REFERENCES detalles_venta(venta_id, producto_id),
 CHECK (
  (estado IN ('pendiente', 'enviando', 'rechazada') AND movimiento_id = '') OR
  (estado IN ('aplicada', 'revirtiendo', 'revertida') AND movimiento_id <> '')
 )
);

-- No rellenar ventas antiguas: una venta pendiente del adaptador por lote
-- puede haber descontado stock antes de perder la respuesta.

-- +goose Down
DROP TABLE movimientos_stock;
