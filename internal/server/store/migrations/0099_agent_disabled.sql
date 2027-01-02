-- +goose Up
-- Lokal in der agent.yaml gesperrte Funktionen (permissions), kommagetrennt, vom Agent je Check-in.
ALTER TABLE devices ADD COLUMN agent_disabled TEXT NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE devices DROP COLUMN agent_disabled;
