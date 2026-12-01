-- +goose Up
CREATE TABLE cloud_application_memberships (
    namespace text COLLATE "C" NOT NULL REFERENCES cloud_applications (namespace) ON DELETE CASCADE,
    email text COLLATE "C" NOT NULL CHECK (email <> ''),
    role text NOT NULL CHECK (role IN ('Manager', 'Caller')),
    PRIMARY KEY (namespace, email)
);
CREATE INDEX cloud_application_memberships_email_idx ON cloud_application_memberships (email, namespace);
