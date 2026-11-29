-- +goose Up
ALTER TABLE cloud_applications ADD COLUMN current_publication_request_id text COLLATE "C";

UPDATE cloud_applications AS a SET current_publication_request_id = p.request_id
FROM cloud_publication_requests AS p
WHERE a.namespace = p.namespace AND a.current_publication = p.target_version
    AND p.operation = 'publish' AND p.status = 'succeeded';

ALTER TABLE cloud_applications
    ADD CHECK (current_publication IS NULL OR current_publication_request_id IS NOT NULL),
    ADD FOREIGN KEY (namespace, current_publication_request_id)
        REFERENCES cloud_publication_requests (namespace, request_id);

ALTER TABLE cloud_applications DROP COLUMN current_publication;

-- Phase 1 could have sent Publish before recording the original engine.
-- Pending rows without evidence cannot participate in Phase 2 recovery.
DELETE FROM cloud_publication_requests WHERE status = 'pending' AND pod_uid IS NULL;

ALTER TABLE cloud_publication_requests
    DROP CONSTRAINT cloud_publication_requests_namespace_target_version_key,
    DROP CONSTRAINT cloud_publication_requests_operation_check,
    ADD CHECK (operation IN ('publish', 'restart')),
    ADD COLUMN pre_restart_generation_id text CHECK (pre_restart_generation_id <> ''),
    ADD COLUMN pre_restart_namespace_absent boolean NOT NULL DEFAULT false,
    ADD CHECK (pod_uid <> '' AND instance_id <> ''),
    ADD CHECK (
        CASE WHEN operation = 'restart' AND pod_uid IS NOT NULL
            THEN (pre_restart_generation_id IS NOT NULL) <> pre_restart_namespace_absent
            ELSE pre_restart_generation_id IS NULL AND NOT pre_restart_namespace_absent
        END
    );

CREATE UNIQUE INDEX cloud_publication_requests_publish_version
    ON cloud_publication_requests (namespace, target_version) WHERE operation = 'publish';
