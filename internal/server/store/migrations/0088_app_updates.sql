-- +goose Up
-- Veraltete Programme anderer Hersteller je Gerät (Windows: winget/Chocolatey).
CREATE TABLE app_updates (
    device_id TEXT NOT NULL REFERENCES devices(id) ON DELETE CASCADE,
    manager   TEXT NOT NULL,
    app_id    TEXT NOT NULL,
    name      TEXT NOT NULL DEFAULT '',
    version   TEXT NOT NULL DEFAULT '',
    available TEXT NOT NULL DEFAULT ''
);
CREATE INDEX idx_app_updates_device ON app_updates(device_id);
CREATE INDEX idx_app_updates_app ON app_updates(manager, app_id);
-- NULL = noch nicht geprüft (älterer Agent, kein winget/choco).
ALTER TABLE devices ADD COLUMN apps_checked_at TIMESTAMP;

-- +goose Down
ALTER TABLE devices DROP COLUMN apps_checked_at;
DROP TABLE app_updates;
