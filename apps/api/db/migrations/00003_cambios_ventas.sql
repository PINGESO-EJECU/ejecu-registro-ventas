-- +goose Up
-- El diario describe las salidas originales, incluso si cambia el detalle.
ALTER TABLE movimientos_stock DROP CONSTRAINT movimientos_stock_venta_id_producto_id_fkey,
 ADD FOREIGN KEY (venta_id) REFERENCES ventas(id) ON DELETE CASCADE;
ALTER TABLE detalles_venta DROP CONSTRAINT detalles_venta_venta_id_fkey,
 ADD FOREIGN KEY (venta_id) REFERENCES ventas(id) ON DELETE CASCADE;
ALTER TABLE auditoria DROP CONSTRAINT auditoria_venta_id_fkey,
 ADD FOREIGN KEY (venta_id) REFERENCES ventas(id) ON DELETE CASCADE;

-- Impide que un reintento del POST vuelva a crear y descontar una venta borrada.
CREATE TABLE claves_eliminadas (
 vendedor_id uuid NOT NULL,
 clave text NOT NULL,
 PRIMARY KEY (vendedor_id, clave)
);

-- +goose Down
ALTER TABLE movimientos_stock DROP CONSTRAINT movimientos_stock_venta_id_fkey,
 ADD FOREIGN KEY (venta_id, producto_id) REFERENCES detalles_venta(venta_id, producto_id) NOT VALID;
ALTER TABLE detalles_venta DROP CONSTRAINT detalles_venta_venta_id_fkey,
 ADD FOREIGN KEY (venta_id) REFERENCES ventas(id);
ALTER TABLE auditoria DROP CONSTRAINT auditoria_venta_id_fkey,
 ADD FOREIGN KEY (venta_id) REFERENCES ventas(id);
DROP TABLE claves_eliminadas;
