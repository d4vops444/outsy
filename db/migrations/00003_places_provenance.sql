-- +goose Up
-- Every new column is nullable with no default: existing rows (the [dev] seed) stay valid.
ALTER TABLE places
    ADD COLUMN source_key text
        CONSTRAINT places_source_key_check CHECK (source_key <> ''),
    ADD COLUMN source_record_id text
        CONSTRAINT places_source_record_id_check CHECK (source_record_id <> ''),
    -- Only attribution: 1 to 8 elements, each {dataset, id, license}: all three present, no other
    -- key, every value 1 to 128 characters of [A-Za-z0-9._:/+-] (no space, brace, quote or comma, so
    -- a serialised record cannot fit). The raw record never goes here. CASE (not AND) so that
    -- jsonb_array_length never sees a non-array; NULL passes here and places_source_complete handles it.
    ADD COLUMN sources jsonb
        CONSTRAINT places_sources_check CHECK (
            CASE WHEN jsonb_typeof(sources) = 'array' THEN
                jsonb_array_length(sources) BETWEEN 1 AND 8
                -- strict: lax mode would unwrap a nested array and test the objects inside it
                AND NOT jsonb_path_exists(sources, 'strict $[*] ? (@.type() != "object")')
                AND NOT jsonb_path_exists(sources,
                    '$[*] ? (!exists(@.dataset) || !exists(@.id) || !exists(@.license))')
                AND NOT jsonb_path_exists(sources,
                    '$[*] ? (@.type() == "object").keyvalue() ? (!(@.key == "dataset" || @.key == "id" || @.key == "license") || @.value.type() != "string" || !(@.value like_regex "^[A-Za-z0-9._:/+-]{1,128}$"))')
            ELSE sources IS NULL
            END
        ),
    ADD COLUMN category_slug text
        CONSTRAINT places_category_slug_check
        CHECK (category_slug IN ('eat', 'cafe', 'nature', 'culture', 'stay', 'do')),
    ADD COLUMN external_updated_at timestamptz,
    ADD COLUMN ingested_at timestamptz,
    ADD COLUMN source_label text
        CONSTRAINT places_source_label_check CHECK (source_label ~ '^[a-z0-9_]+$'),
    -- Homes of private people: personal data. Opt-in only through a new migration (ADR 0008).
    ADD CONSTRAINT places_no_private_lodging
        CHECK (source_label NOT IN ('guest_house', 'holiday_rental_home', 'private_lodging')),
    -- A row from a source carries its record id, at least one source entry and its label.
    ADD CONSTRAINT places_source_complete CHECK (
        source_key IS NULL
        OR (source_record_id IS NOT NULL AND sources IS NOT NULL AND sources <> '[]' AND source_label IS NOT NULL)
    ),
    -- A plain UNIQUE (not a partial index) so ON CONFLICT (source_key, source_record_id) finds it.
    -- NULLs are distinct: rows without a source never collide.
    ADD CONSTRAINT places_source_unique UNIQUE (source_key, source_record_id);

-- +goose Down
ALTER TABLE places
    DROP CONSTRAINT places_source_unique,
    DROP CONSTRAINT places_source_complete,
    DROP CONSTRAINT places_no_private_lodging,
    DROP COLUMN source_label,
    DROP COLUMN ingested_at,
    DROP COLUMN external_updated_at,
    DROP COLUMN category_slug,
    DROP COLUMN sources,
    DROP COLUMN source_record_id,
    DROP COLUMN source_key;
