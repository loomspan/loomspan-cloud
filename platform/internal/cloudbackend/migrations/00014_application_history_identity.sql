-- +goose Up
ALTER TABLE cloud_applications ADD COLUMN history_id uuid NOT NULL UNIQUE DEFAULT gen_random_uuid();

-- +goose Down
ALTER TABLE cloud_applications DROP COLUMN history_id;
