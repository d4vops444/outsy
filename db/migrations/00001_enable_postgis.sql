-- +goose Up
CREATE EXTENSION IF NOT EXISTS postgis;

-- +goose Down
-- Nothing to undo: the extension may predate this migration (the dev image
-- creates it) and other extensions (tiger, topology) depend on it.
