-- +goose Up
-- Offline/Online-Meldungen abschaltbar auf drei Ebenen:
-- global (alert_config.alert_offline), je Kanal (alert_channels.offline_alerts) und
-- je Gerät/Standort/Client über Richtlinien (policies.offline_alerts: '' = Standard | on | off)
-- mit Geräte-Override (devices.offline_alerts, gleiche Werte).
ALTER TABLE alert_config ADD COLUMN alert_offline BOOLEAN NOT NULL DEFAULT TRUE;
ALTER TABLE alert_channels ADD COLUMN offline_alerts BOOLEAN NOT NULL DEFAULT TRUE;
ALTER TABLE policies ADD COLUMN offline_alerts TEXT NOT NULL DEFAULT '';
ALTER TABLE devices ADD COLUMN offline_alerts TEXT NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE devices DROP COLUMN offline_alerts;
ALTER TABLE policies DROP COLUMN offline_alerts;
ALTER TABLE alert_channels DROP COLUMN offline_alerts;
ALTER TABLE alert_config DROP COLUMN alert_offline;
