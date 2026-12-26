-- +goose Up
-- domain_controller: DC-Rolle (Active Directory, Windows oder Samba) als JSON; leer = kein DC.
ALTER TABLE devices ADD COLUMN domain_controller TEXT NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE devices DROP COLUMN domain_controller;
