-- +goose Up
-- To-dos je Gerät: gemeinsame Merkliste („an diesem Server muss ich noch …“).
CREATE TABLE device_todos (
    id         TEXT PRIMARY KEY,
    device_id  TEXT NOT NULL REFERENCES devices(id) ON DELETE CASCADE,
    note       TEXT NOT NULL DEFAULT '',
    due_date   TEXT NOT NULL DEFAULT '',          -- YYYY-MM-DD oder leer
    created_by TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMP NOT NULL,
    done_at    TIMESTAMP,
    done_by    TEXT NOT NULL DEFAULT ''
);
CREATE INDEX idx_device_todos_device ON device_todos(device_id);
CREATE INDEX idx_device_todos_open ON device_todos(done_at);

-- +goose Down
DROP TABLE device_todos;
