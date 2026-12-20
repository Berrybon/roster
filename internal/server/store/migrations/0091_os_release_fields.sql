-- +goose Up
-- Rohe /etc/os-release-Felder für eine saubere Derivat-Erkennung (CVE-Ökosystem-
-- Zuordnung für Ubuntu-/Debian-Derivate wie Pop!_OS, Zorin, elementary, Raspbian,
-- LMDE), statt einer festen Tabelle einzelner Distributionsnamen.
ALTER TABLE devices ADD COLUMN os_id TEXT NOT NULL DEFAULT '';
ALTER TABLE devices ADD COLUMN os_id_like TEXT NOT NULL DEFAULT '';
ALTER TABLE devices ADD COLUMN os_version_id TEXT NOT NULL DEFAULT '';
ALTER TABLE devices ADD COLUMN os_base_codename TEXT NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE devices DROP COLUMN os_base_codename;
ALTER TABLE devices DROP COLUMN os_version_id;
ALTER TABLE devices DROP COLUMN os_id_like;
ALTER TABLE devices DROP COLUMN os_id;
