-- +goose Up
-- Registry-Abgleich je Image (vom Agent): current | available | unknown, leer = nie geprüft.
ALTER TABLE docker_images ADD COLUMN update_status TEXT NOT NULL DEFAULT '';
ALTER TABLE docker_images ADD COLUMN update_error TEXT NOT NULL DEFAULT '';
ALTER TABLE docker_images ADD COLUMN update_checked TEXT NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE docker_images DROP COLUMN update_checked;
ALTER TABLE docker_images DROP COLUMN update_error;
ALTER TABLE docker_images DROP COLUMN update_status;
