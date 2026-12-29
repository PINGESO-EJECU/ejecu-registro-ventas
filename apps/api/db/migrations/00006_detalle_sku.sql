-- +goose Up
ALTER TABLE detalles_venta
  ADD COLUMN sku text NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE detalles_venta
  DROP COLUMN sku;
