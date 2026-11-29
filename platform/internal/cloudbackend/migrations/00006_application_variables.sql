-- +goose Up
CREATE TABLE cloud_application_variables (
    namespace text NOT NULL REFERENCES cloud_applications(namespace) ON DELETE CASCADE,
    name bytea NOT NULL CHECK (octet_length(name) BETWEEN 1 AND 256),
    ciphertext bytea NOT NULL,
    PRIMARY KEY (namespace, name)
);

CREATE TABLE cloud_variable_key_check (
    singleton boolean PRIMARY KEY CHECK (singleton),
    ciphertext bytea NOT NULL
);
