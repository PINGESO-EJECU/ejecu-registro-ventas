-- +goose Up
CREATE TABLE cambios_stock (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
 venta_id uuid NOT NULL REFERENCES ventas(id) ON DELETE CASCADE,
 pendiente boolean NOT NULL DEFAULT true,
 plan jsonb NOT NULL,
 fecha timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX cambio_pendiente ON cambios_stock(venta_id) WHERE pendiente;

-- +goose Down
DROP TABLE cambios_stock;
