-- +goose Up
-- Anmeldung über Verzeichnisdienst (LDAP/AD) und OIDC. Die alte, nie benutzte
-- ldap_config-Tabelle aus 0001 weicht einer einzigen, verschlüsselt gespeicherten
-- Konfiguration (JSON in auth_config.config, enthält Bind-Passwort und Client-Secret).
DROP TABLE IF EXISTS ldap_config;

CREATE TABLE auth_config (
    id         INTEGER PRIMARY KEY,
    config     TEXT NOT NULL DEFAULT '{}',
    updated_at TIMESTAMP NOT NULL
);

-- Externe Konten werden über ihre unveränderliche Kennung (AD objectGUID,
-- entryUUID bzw. OIDC issuer|sub) wiedererkannt, nicht über den Namen.
ALTER TABLE users ADD COLUMN external_id TEXT NOT NULL DEFAULT '';
CREATE UNIQUE INDEX idx_users_external ON users(auth_source, external_id) WHERE external_id <> '';

-- +goose Down
DROP INDEX IF EXISTS idx_users_external;
ALTER TABLE users DROP COLUMN external_id;
DROP TABLE IF EXISTS auth_config;
