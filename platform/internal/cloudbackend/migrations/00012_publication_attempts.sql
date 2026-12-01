-- +goose Up
ALTER TABLE cloud_publication_requests
    DROP CONSTRAINT cloud_publication_requests_status_check,
    DROP CONSTRAINT cloud_publication_requests_check1,
    DROP CONSTRAINT cloud_publication_requests_check4,
    DROP COLUMN original_jvm_exited_at;

UPDATE cloud_publication_requests SET
    status = 'outcome_unknown',
    diagnostic = convert_to('A definitive publication outcome was not recorded. The publication may have been applied.', 'UTF8')
WHERE status = 'unconfirmed';

ALTER TABLE cloud_publication_requests
    ADD CONSTRAINT cloud_publication_requests_status_check CHECK (status IN ('pending', 'outcome_unknown', 'succeeded', 'failed')),
    ADD CONSTRAINT cloud_publication_requests_dispatch_check CHECK (status NOT IN ('outcome_unknown', 'succeeded') OR pod_uid IS NOT NULL),
    ADD CONSTRAINT cloud_publication_requests_diagnostic_check CHECK ((status IN ('failed', 'outcome_unknown')) = (diagnostic IS NOT NULL));

CREATE INDEX cloud_publication_requests_pending ON cloud_publication_requests (namespace) WHERE status = 'pending';
