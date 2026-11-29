-- +goose Up
CREATE TABLE cloud_owners (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY CHECK (id > 0),
    email text COLLATE "C" NOT NULL UNIQUE CHECK (email <> '')
);

CREATE TABLE cloud_applications (
    namespace text COLLATE "C" PRIMARY KEY,
    owner_id bigint NOT NULL REFERENCES cloud_owners (id),
    slug text COLLATE "C" NOT NULL,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    lifecycle_state text NOT NULL DEFAULT 'Active' CHECK (lifecycle_state IN ('Active', 'Deleting')),
    requests_enabled boolean NOT NULL DEFAULT true,
    current_publication text,
    execution_views_enabled boolean NOT NULL DEFAULT false,
    trace_persistence text NOT NULL DEFAULT 'ONERROR',
    UNIQUE (owner_id, slug),
    CHECK (namespace = 'u' || owner_id || '-' || slug AND octet_length(namespace) <= 61)
);
