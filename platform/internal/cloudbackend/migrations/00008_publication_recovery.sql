-- +goose Up
ALTER TABLE cloud_publication_requests
    ADD COLUMN engine_container_id text CHECK (engine_container_id IS NULL OR (engine_container_id <> '' AND pod_uid IS NOT NULL)),
    ADD COLUMN engine_container_observed_at timestamptz,
    ADD COLUMN original_jvm_exited_at timestamptz,
    ADD CHECK ((engine_container_id IS NULL) = (engine_container_observed_at IS NULL)),
    ADD CHECK (original_jvm_exited_at IS NULL OR (status = 'unconfirmed' AND pod_uid IS NOT NULL));
