-- +goose Up
-- Ausstehender Neustart je Gerät, vom Agent bei jedem Check-in gemeldet:
-- 'yes' | 'no' | '' (unbekannt/älterer Agent).
ALTER TABLE devices ADD COLUMN reboot_pending TEXT NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE devices DROP COLUMN reboot_pending;
