-- +goose Up
ALTER TABLE cloud_staged_revisions ADD UNIQUE (namespace, revision_id, digest);

CREATE TABLE cloud_publication_requests (
    namespace text COLLATE "C" NOT NULL REFERENCES cloud_applications (namespace) ON DELETE CASCADE,
    request_id text COLLATE "C" NOT NULL CHECK (request_id <> ''),
    target_version text COLLATE "C" NOT NULL CHECK (target_version <> ''),
    operation text NOT NULL CHECK (operation = 'publish'),
    acceptance_order bigint GENERATED ALWAYS AS IDENTITY UNIQUE,
    actor text NOT NULL CHECK (actor <> ''),
    revision_id text COLLATE "C" NOT NULL,
    digest text COLLATE "C" NOT NULL,
    accepted_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    pod_uid text,
    instance_id text,
    status text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'unconfirmed', 'succeeded', 'failed')),
    failure_status integer,
    diagnostic bytea,
    confirmed_at timestamptz,
    PRIMARY KEY (namespace, request_id),
    UNIQUE (namespace, target_version),
    FOREIGN KEY (namespace, revision_id, digest) REFERENCES cloud_staged_revisions (namespace, revision_id, digest),
    CHECK ((pod_uid IS NULL) = (instance_id IS NULL)),
    CHECK (status NOT IN ('unconfirmed', 'succeeded') OR pod_uid IS NOT NULL),
    CHECK ((status = 'succeeded') = (confirmed_at IS NOT NULL)),
    CHECK ((status = 'failed') = (failure_status IS NOT NULL)),
    CHECK ((status = 'failed') = (diagnostic IS NOT NULL)),
    CHECK (failure_status BETWEEN 400 AND 599)
);

CREATE INDEX cloud_publication_requests_latest ON cloud_publication_requests (namespace, acceptance_order DESC);

ALTER TABLE cloud_applications ADD FOREIGN KEY (namespace, current_publication)
    REFERENCES cloud_publication_requests (namespace, target_version);
