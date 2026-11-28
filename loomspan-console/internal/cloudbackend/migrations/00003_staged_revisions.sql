-- +goose Up
CREATE TABLE cloud_staged_revisions (
    namespace text COLLATE "C" NOT NULL REFERENCES cloud_applications (namespace) ON DELETE CASCADE,
    revision_id text COLLATE "C" NOT NULL,
    digest text COLLATE "C" NOT NULL CHECK (digest ~ '^[0-9a-f]{64}$'),
    format_version integer NOT NULL CHECK (format_version = 1),
    staged_by text NOT NULL CHECK (staged_by <> ''),
    staged_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    completed_report json,
    checked_at timestamptz,
    PRIMARY KEY (namespace, revision_id),
    CHECK ((completed_report IS NULL) = (checked_at IS NULL))
);

ALTER TABLE cloud_applications ADD COLUMN current_staged_revision text COLLATE "C";
ALTER TABLE cloud_applications ADD FOREIGN KEY (namespace, current_staged_revision)
    REFERENCES cloud_staged_revisions (namespace, revision_id);
