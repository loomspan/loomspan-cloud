-- +goose Up
CREATE TABLE cloud_application_skill_roles (
    namespace text COLLATE "C" NOT NULL REFERENCES cloud_applications (namespace) ON DELETE CASCADE,
    name text COLLATE "C" NOT NULL CHECK (name ~ '[^[:space:]]' AND octet_length(name) <= 256),
    PRIMARY KEY (namespace, name)
);

CREATE TABLE cloud_application_skill_role_grants (
    namespace text COLLATE "C" NOT NULL,
    email text COLLATE "C" NOT NULL CHECK (email <> ''),
    name text COLLATE "C" NOT NULL,
    PRIMARY KEY (namespace, email, name),
    FOREIGN KEY (namespace, name) REFERENCES cloud_application_skill_roles (namespace, name) ON DELETE CASCADE
);
CREATE INDEX cloud_application_skill_role_grants_role_idx ON cloud_application_skill_role_grants (namespace, name, email);
