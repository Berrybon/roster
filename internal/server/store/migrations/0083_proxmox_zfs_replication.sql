-- +goose Up
-- ZFS-Pull-Replikation (z. B. bashclub/miyagi-backup via "zsync"-Property) läuft am
-- PVE-Backup-Subsystem komplett vorbei – kein vzdump, keine Backup-Storage, kein Job.
-- Ohne diese Spalten gilt ein Gast, der nur so gesichert wird, fälschlich als "kein Backup".
ALTER TABLE proxmox_guests ADD COLUMN replicated_at TIMESTAMP;
ALTER TABLE proxmox_guests ADD COLUMN replication_label TEXT NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE proxmox_guests DROP COLUMN replicated_at;
ALTER TABLE proxmox_guests DROP COLUMN replication_label;
