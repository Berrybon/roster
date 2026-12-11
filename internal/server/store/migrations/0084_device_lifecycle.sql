-- +goose Up
-- Lebenszyklus je Gerät: Inventarnummer, Kauf, Garantie, Lieferant. Gepflegt von Hand
-- oder per CSV-Import; alerted_status merkt sich den zuletzt gemeldeten Garantie-Status.
CREATE TABLE device_lifecycle (
    device_id      TEXT PRIMARY KEY REFERENCES devices(id) ON DELETE CASCADE,
    asset_tag      TEXT NOT NULL DEFAULT '',
    purchase_date  TIMESTAMP,
    warranty_end   TIMESTAMP,
    supplier       TEXT NOT NULL DEFAULT '',
    order_ref      TEXT NOT NULL DEFAULT '',
    notes          TEXT NOT NULL DEFAULT '',
    alerted_status TEXT NOT NULL DEFAULT '',
    updated_at     TIMESTAMP NOT NULL
);
CREATE INDEX idx_device_lifecycle_tag ON device_lifecycle(asset_tag);

-- +goose Down
DROP TABLE device_lifecycle;
