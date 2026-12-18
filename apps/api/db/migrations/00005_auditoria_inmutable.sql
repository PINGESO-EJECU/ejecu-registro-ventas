-- +goose Up
-- La auditoria de una venta NUNCA debe borrarse en cascada.
-- Si se elimina una venta fisica o logicamente, el registro de quien la creo,
-- edito o anulo debe permanecer intacto para trazabilidad (DAS).
ALTER TABLE auditoria DROP CONSTRAINT IF EXISTS auditoria_venta_id_fkey;

-- Permitimos que venta_id siga existiendo como referencia historica aunque
-- la fila en ventas sea eliminada o anulada.
ALTER TABLE auditoria
  ADD COLUMN IF NOT EXISTS detalle jsonb NOT NULL DEFAULT '{}'::jsonb;

-- Agregamos soporte para anulacion logica (soft-delete) y control de version optimista
-- si aun no existe en la tabla ventas.
ALTER TABLE ventas
  ADD COLUMN IF NOT EXISTS app_id text NOT NULL DEFAULT 'default',
  ADD COLUMN IF NOT EXISTS version integer NOT NULL DEFAULT 1 CHECK (version > 0),
  ADD COLUMN IF NOT EXISTS anulada_en timestamptz NULL;

-- +goose Down
ALTER TABLE ventas
  DROP COLUMN IF EXISTS anulada_en,
  DROP COLUMN IF EXISTS version,
  DROP COLUMN IF EXISTS app_id;

ALTER TABLE auditoria
  DROP COLUMN IF EXISTS detalle;