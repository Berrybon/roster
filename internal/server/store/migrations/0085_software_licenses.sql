-- +goose Up
-- Software-Lizenzen: gekaufte Plätze je Produkt, abgeglichen mit der inventarisierten
-- Software (pattern auf software.name, ohne Groß-/Kleinschreibung, * als Platzhalter).
CREATE TABLE software_licenses (
    id             TEXT PRIMARY KEY,
    name           TEXT NOT NULL,
    pattern        TEXT NOT NULL,
    exclude        TEXT NOT NULL DEFAULT '',
    seats          INTEGER NOT NULL DEFAULT 0,
    supplier       TEXT NOT NULL DEFAULT '',
    order_ref      TEXT NOT NULL DEFAULT '',
    expires_at     TIMESTAMP,
    notes          TEXT NOT NULL DEFAULT '',
    alerted_status TEXT NOT NULL DEFAULT '',
    created_at     TIMESTAMP NOT NULL,
    updated_at     TIMESTAMP NOT NULL
);

-- +goose Down
DROP TABLE software_licenses;
