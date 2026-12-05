-- +goose Up
-- Audit-Log beantwortet „wer hat was auf welchem Gerät ausgeführt“: Gerät als eigene
-- Spalte (filterbar), Details (Skript, Zielpfad …) und der Ersteller jedes Befehls.
ALTER TABLE audit_log ADD COLUMN device_id TEXT NOT NULL DEFAULT '';
ALTER TABLE audit_log ADD COLUMN detail TEXT NOT NULL DEFAULT '';
CREATE INDEX idx_audit_device_ts ON audit_log(device_id, ts);
ALTER TABLE commands ADD COLUMN created_by TEXT NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE commands DROP COLUMN created_by;
DROP INDEX idx_audit_device_ts;
ALTER TABLE audit_log DROP COLUMN detail;
ALTER TABLE audit_log DROP COLUMN device_id;
