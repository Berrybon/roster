-- +goose Up
-- Lokal in der agent.yaml gesperrte Funktionen (permissions), kommagetrennt, vom Agent je Check-in.
ALTER TABLE devices ADD COLUMN agent_disabled TEXT NOT NULL DEFAULT '';
-- Änderungsmenge des letzten erfolgreichen Backups je Proxmox-Gast (PBS-inkrementell).
ALTER TABLE proxmox_guests ADD COLUMN backup_changed_bytes BIGINT NOT NULL DEFAULT 0;
ALTER TABLE proxmox_guests ADD COLUMN backup_changed_pct REAL;
-- Überwachung eines Proxmox-Hosts ganz ohne Agent über die API-Integration (Nur-Lese-Token):
-- Regeln (JSON wie der Check proxmox_backup), letzter Stand und die abgefragten Gäste (JSON).
ALTER TABLE proxmox_hosts ADD COLUMN monitor BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE proxmox_hosts ADD COLUMN monitor_rules TEXT NOT NULL DEFAULT '';
ALTER TABLE proxmox_hosts ADD COLUMN monitor_status TEXT NOT NULL DEFAULT '';
ALTER TABLE proxmox_hosts ADD COLUMN monitor_output TEXT NOT NULL DEFAULT '';
ALTER TABLE proxmox_hosts ADD COLUMN monitor_error TEXT NOT NULL DEFAULT '';
ALTER TABLE proxmox_hosts ADD COLUMN monitor_at TIMESTAMP;
ALTER TABLE proxmox_hosts ADD COLUMN pve_version TEXT NOT NULL DEFAULT '';
ALTER TABLE proxmox_hosts ADD COLUMN guests TEXT NOT NULL DEFAULT '';
-- Proxmox Backup Server, die der Server selbst überwacht (Nur-Lese-Token): Datastores,
-- Garbage Collection, Verify-/Sync-/Prune-Jobs. rules/data sind JSON.
CREATE TABLE pbs_servers (
    id           TEXT PRIMARY KEY,
    name         TEXT NOT NULL DEFAULT '',
    base_url     TEXT NOT NULL,
    token_id     TEXT NOT NULL,
    token_secret TEXT NOT NULL DEFAULT '',
    verify_tls   BOOLEAN NOT NULL DEFAULT FALSE,
    rules        TEXT NOT NULL DEFAULT '',
    status       TEXT NOT NULL DEFAULT '',
    output       TEXT NOT NULL DEFAULT '',
    error        TEXT NOT NULL DEFAULT '',
    checked_at   TIMESTAMP,
    version      TEXT NOT NULL DEFAULT '',
    data         TEXT NOT NULL DEFAULT '',
    created_at   TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- Starts je Gerät, abgeleitet aus der gemeldeten Laufzeit (boot_at = Meldung − Uptime).
-- last_seen_before ist die letzte Meldung vor dem Start (≈ Herunterfahren bzw. Ausfall).
CREATE TABLE device_boots (
    device_id        TEXT NOT NULL REFERENCES devices(id) ON DELETE CASCADE,
    boot_at          TIMESTAMP NOT NULL,
    last_seen_before TIMESTAMP,
    PRIMARY KEY (device_id, boot_at)
);

-- Erweitertes Hardware-Inventar (Agent ab 0.49, stündlich): Mainboard/Firmware/TPM/
-- Speicherbänke, DNS-Server und Virenschutz als JSON; Link-Geschwindigkeit je Schnittstelle.
ALTER TABLE devices ADD COLUMN hardware TEXT NOT NULL DEFAULT '';
ALTER TABLE devices ADD COLUMN dns_servers TEXT NOT NULL DEFAULT '';
ALTER TABLE devices ADD COLUMN antivirus TEXT NOT NULL DEFAULT '';
ALTER TABLE interfaces ADD COLUMN speed_mbps INTEGER NOT NULL DEFAULT 0;

-- +goose Down
ALTER TABLE interfaces DROP COLUMN speed_mbps;
ALTER TABLE devices DROP COLUMN antivirus;
ALTER TABLE devices DROP COLUMN dns_servers;
ALTER TABLE devices DROP COLUMN hardware;
DROP TABLE device_boots;
DROP TABLE pbs_servers;
ALTER TABLE proxmox_hosts DROP COLUMN guests;
ALTER TABLE proxmox_hosts DROP COLUMN pve_version;
ALTER TABLE proxmox_hosts DROP COLUMN monitor_at;
ALTER TABLE proxmox_hosts DROP COLUMN monitor_error;
ALTER TABLE proxmox_hosts DROP COLUMN monitor_output;
ALTER TABLE proxmox_hosts DROP COLUMN monitor_status;
ALTER TABLE proxmox_hosts DROP COLUMN monitor_rules;
ALTER TABLE proxmox_hosts DROP COLUMN monitor;
ALTER TABLE proxmox_guests DROP COLUMN backup_changed_pct;
ALTER TABLE proxmox_guests DROP COLUMN backup_changed_bytes;
ALTER TABLE devices DROP COLUMN agent_disabled;
