-- +goose Up
-- The API returns the category of every place and its contract says it is required (#60), so the
-- column must never be NULL. The CHECK of 00003 lets NULL through (a CHECK only fails on false).
-- Fails, and changes nothing, if a row still has NULL: fix or remove those rows first; never
-- invent a category for them.
ALTER TABLE places ALTER COLUMN category_slug SET NOT NULL;

-- +goose Down
ALTER TABLE places ALTER COLUMN category_slug DROP NOT NULL;
