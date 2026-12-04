-- +goose Up
ALTER TABLE cloud_applications ADD COLUMN writer_attribution_complete boolean NOT NULL DEFAULT true;

UPDATE cloud_applications a SET writer_attribution_complete = false
WHERE EXISTS (SELECT 1 FROM cloud_publication_requests p WHERE p.namespace = a.namespace AND p.dispatch_possible);

CREATE TABLE cloud_application_writers (
    history_id uuid NOT NULL REFERENCES cloud_applications (history_id) ON DELETE CASCADE,
    pod_uid text NOT NULL CHECK (pod_uid <> ''),
    instance_id uuid NOT NULL,
    PRIMARY KEY (history_id, pod_uid, instance_id)
);

CREATE TABLE cloud_engine_exits (
    pod_uid text NOT NULL CHECK (pod_uid <> ''),
    instance_id uuid NOT NULL,
    container_id text NOT NULL CHECK (container_id <> ''),
    finished_at timestamptz NOT NULL,
    PRIMARY KEY (pod_uid, instance_id)
);

-- +goose Down
DROP TABLE cloud_engine_exits;
DROP TABLE cloud_application_writers;
ALTER TABLE cloud_applications DROP COLUMN writer_attribution_complete;
