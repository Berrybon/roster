-- +goose Up
-- software_notes: Freitext-Notiz je Programmname für die ganze Flotte (z. B. „nicht updaten“).
CREATE TABLE software_notes (
    name       TEXT PRIMARY KEY,
    note       TEXT NOT NULL,
    updated_by TEXT NOT NULL DEFAULT '',
    updated_at TIMESTAMP NOT NULL
);
-- device_software_notes: Notiz je Programm auf einem einzelnen Gerät (überstimmt nichts,
-- wird zusätzlich zur Flotten-Notiz angezeigt). Fällt mit dem Gerät weg.
CREATE TABLE device_software_notes (
    device_id  TEXT NOT NULL REFERENCES devices(id) ON DELETE CASCADE,
    name       TEXT NOT NULL,
    note       TEXT NOT NULL,
    updated_by TEXT NOT NULL DEFAULT '',
    updated_at TIMESTAMP NOT NULL,
    PRIMARY KEY (device_id, name)
);

-- +goose Down
DROP TABLE device_software_notes;
DROP TABLE software_notes;
