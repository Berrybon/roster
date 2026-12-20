-- +goose Up
-- Ausnahmeliste für den Rootkit-Scan (Glob-Muster gegen den Fund-Namen, z. B.
-- Interface-Namen bei "Netzwerkschnittstelle im Promiscuous-Modus"), analog zum
-- bestehenden Exclude-Feld der Datei-Integritätsüberwachung. Ohne sie musste ein
-- normaler Proxmox-Bridge-Betriebszustand (fwln*/fwpr*/tap* im Promiscuous-Modus)
-- bei jedem Scan manuell bestätigt werden.
ALTER TABLE policy_security ADD COLUMN rootcheck_ignore TEXT NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE policy_security DROP COLUMN rootcheck_ignore;
