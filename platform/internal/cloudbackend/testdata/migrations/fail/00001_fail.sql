-- +goose Up
CREATE TABLE migration_effect (value integer NOT NULL);
SELECT * FROM always_missing_fixture_table;
