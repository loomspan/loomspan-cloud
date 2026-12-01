-- +goose Up
ALTER TABLE cloud_publication_requests
    ADD COLUMN dispatch_possible boolean NOT NULL DEFAULT false;

UPDATE cloud_publication_requests SET dispatch_possible = true WHERE pod_uid IS NOT NULL;

ALTER TABLE cloud_publication_requests
    DROP CONSTRAINT cloud_publication_requests_dispatch_check,
    ADD CONSTRAINT cloud_publication_requests_dispatch_check CHECK (status NOT IN ('outcome_unknown', 'succeeded') OR dispatch_possible),
    DROP COLUMN pod_uid,
    DROP COLUMN instance_id,
    DROP COLUMN engine_container_id,
    DROP COLUMN engine_container_observed_at,
    DROP COLUMN pre_restart_generation_id,
    DROP COLUMN pre_restart_namespace_absent;
