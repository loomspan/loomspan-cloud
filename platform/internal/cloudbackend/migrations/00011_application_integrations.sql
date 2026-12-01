-- +goose Up
CREATE TABLE cloud_application_integrations (
    namespace text COLLATE "C" NOT NULL REFERENCES cloud_applications (namespace) ON DELETE CASCADE,
    integration_id text COLLATE "C" NOT NULL CHECK (integration_id <> ''),
    name text COLLATE "C" NOT NULL CHECK (name <> ''),
    PRIMARY KEY (namespace, integration_id)
);

CREATE TABLE cloud_application_integration_keys (
    namespace text COLLATE "C" NOT NULL,
    integration_id text COLLATE "C" NOT NULL,
    key_id text COLLATE "C" NOT NULL CHECK (key_id <> ''),
    slot smallint NOT NULL CHECK (slot IN (1, 2)),
    digest bytea NOT NULL UNIQUE CHECK (octet_length(digest) = 32),
    created_at timestamptz NOT NULL,
    last_used_at timestamptz,
    PRIMARY KEY (namespace, integration_id, key_id),
    UNIQUE (namespace, integration_id, slot),
    FOREIGN KEY (namespace, integration_id) REFERENCES cloud_application_integrations (namespace, integration_id) ON DELETE CASCADE
);
