-- name: PlacesWithinRadius :many
-- Places within radius_m metres of (lon, lat), nearest first. Call it through
-- PlacesNear (places.go), which enforces the radius and result limits, so this
-- query does not repeat them.
--
-- geom is geometry(Point, 4326): distances on it are in degrees. Casting to
-- geography gives metres, and the cast must match the index expression
-- (geom::geography, migration 00002) for the planner to use places_geog_gist.
-- ST_Point takes (x, y) = (longitude, latitude).
SELECT id,
       name,
       category_slug AS category,
       ST_Y(geom)::float8 AS lat,
       ST_X(geom)::float8 AS lon,
       ST_Distance(geom::geography, ST_Point(@lon::float8, @lat::float8, 4326)::geography)::float8 AS distance_m
FROM places
WHERE ST_DWithin(geom::geography, ST_Point(@lon::float8, @lat::float8, 4326)::geography, @radius_m::float8)
ORDER BY distance_m, id
LIMIT @max_results::int;

-- name: UpsertPlace :one
-- One place from a source, keyed by (source_key, source_record_id). ST_Point takes
-- (x, y) = (longitude, latitude). The importer validates the values (coordinates
-- included) before calling this; the table CHECKs are the last line.
-- An existing row is overwritten only when the new external_updated_at is NULL, the stored
-- one is NULL, or new >= stored: an older extraction never replaces newer data. When the
-- guard blocks the update RETURNING gives no row, so :one returns pgx.ErrNoRows, which means
-- "ignored, the stored row is newer" and the row is untouched. A new NULL date still updates
-- the other fields but keeps the stored date (COALESCE), so a date is never erased.
-- "inserted" is true for a new row and false for an update (xmax is 0 only on a fresh insert);
-- it is for the importer's report counts only, never for a decision (xmax is an
-- implementation detail of Postgres row versions, not a documented contract).
INSERT INTO places (name, geom, category_slug, source_key, source_record_id,
                    source_label, sources, external_updated_at, ingested_at)
VALUES (@name::text, ST_Point(@lon::float8, @lat::float8, 4326), @category_slug::text,
        @source_key::text, @source_record_id::text, @source_label::text,
        @sources::jsonb, sqlc.narg(external_updated_at)::timestamptz, now())
ON CONFLICT (source_key, source_record_id) DO UPDATE
SET name                = EXCLUDED.name,
    geom                = EXCLUDED.geom,
    category_slug       = EXCLUDED.category_slug,
    source_label        = EXCLUDED.source_label,
    sources             = EXCLUDED.sources,
    external_updated_at = COALESCE(EXCLUDED.external_updated_at, places.external_updated_at),
    ingested_at         = EXCLUDED.ingested_at
WHERE places.external_updated_at IS NULL
   OR EXCLUDED.external_updated_at IS NULL
   OR EXCLUDED.external_updated_at >= places.external_updated_at
RETURNING id, (xmax = 0) AS inserted;
