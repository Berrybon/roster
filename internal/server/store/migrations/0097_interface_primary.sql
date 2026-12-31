-- +goose Up
-- Schnittstelle mit der Standardroute (Agent ab 0.45.0): Basis für die
-- „IP-Adresse“ in der Geräteliste statt der alphabetisch ersten Schnittstelle.
ALTER TABLE interfaces ADD COLUMN is_primary BOOLEAN NOT NULL DEFAULT FALSE;

-- +goose Down
ALTER TABLE interfaces DROP COLUMN is_primary;
