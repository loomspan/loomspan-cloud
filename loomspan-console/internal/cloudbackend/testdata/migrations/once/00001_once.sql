-- +goose Up
CREATE TABLE migration_effect (value integer NOT NULL);
INSERT INTO migration_effect (value) VALUES (1);
