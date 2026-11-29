-- +goose Up
ALTER TABLE cloud_applications
    ADD COLUMN mission_timeout_override_ns bigint CHECK (mission_timeout_override_ns > 0);

-- +goose Down
ALTER TABLE cloud_applications DROP COLUMN mission_timeout_override_ns;
