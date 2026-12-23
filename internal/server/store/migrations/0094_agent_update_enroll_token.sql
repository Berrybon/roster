-- +goose Up
-- agent_update_error: letzter Fehler beim Selbst-Update des Agents (vom Agent je Check-in
-- gemeldet, leer = kein Fehler/älterer Agent). enroll_token_id: mit welchem Enrollment-Token
-- sich das Gerät registriert hat (für die Anzeige „Agent verbunden“ im Token-Fenster).
ALTER TABLE devices ADD COLUMN agent_update_error TEXT NOT NULL DEFAULT '';
ALTER TABLE devices ADD COLUMN enroll_token_id TEXT NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE devices DROP COLUMN enroll_token_id;
ALTER TABLE devices DROP COLUMN agent_update_error;
