-- +goose Up
-- Lokal in der agent.yaml gesperrte Funktionen (permissions), kommagetrennt, vom Agent je Check-in.
ALTER TABLE devices ADD COLUMN agent_disabled TEXT NOT NULL DEFAULT '';
-- Änderungsmenge des letzten erfolgreichen Backups je Proxmox-Gast (PBS-inkrementell).
ALTER TABLE proxmox_guests ADD COLUMN backup_changed_bytes BIGINT NOT NULL DEFAULT 0;
ALTER TABLE proxmox_guests ADD COLUMN backup_changed_pct REAL;

-- +goose Down
ALTER TABLE proxmox_guests DROP COLUMN backup_changed_pct;
ALTER TABLE proxmox_guests DROP COLUMN backup_changed_bytes;
ALTER TABLE devices DROP COLUMN agent_disabled;
