-- +goose Up
-- Offene Befehle (pending/sent) findet die Ablaufprüfung jede Minute; der Teilindex
-- bleibt klein, egal wie lang der Verlauf erledigter Befehle ist.
CREATE INDEX idx_commands_open ON commands(created_at) WHERE status IN ('pending', 'sent');

-- +goose Down
DROP INDEX idx_commands_open;
