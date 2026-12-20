-- Development data for the places table. NEVER run this against production.
--
-- Synthetic only: every name starts with "[dev] ", and no name or coordinate is
-- copied from OpenStreetMap (that data arrives with issue #6, with its licence).
-- Not a migration: goose and sqlc never read this folder, and nothing runs it
-- automatically (not the API, not `migrate`). Only the integration tests (seedtest) run it,
-- against a throwaway PostGIS container, and CI runs those tests.
--
-- Run it by hand, from the repository root (see backend/README.md, "Development data"):
--   Get-Content -Raw db/seeds/dev_places.sql | docker compose -f infra/docker-compose.yml exec -T db psql -U outsy -d outsy -v ON_ERROR_STOP=1
--
-- Safe to run again: it deletes the "[dev] " rows and inserts them anew (ids change).
-- Everything is one transaction, so either all of it happens or none of it. The guard
-- refuses to run if places has any row that is not a "[dev] " row (a row with a source_key never is). Even without
-- ON_ERROR_STOP the guard holds: after its error the transaction is aborted and the
-- final COMMIT is a ROLLBACK.
--
-- Needs migration 00003 (category_slug): on an older schema it fails with
-- "column category_slug does not exist" and changes nothing. Run `migrate up` first.
--
-- Result: 2607 rows = 6 named places + 51 x 51 grid points. By category_slug:
-- eat 435, cafe 435, nature 435, culture 434, stay 434, do 434. Synthetic values only.

BEGIN;

-- Keeps ingestion (or anything else) from adding a real row between the guard and the insert.
LOCK TABLE places IN SHARE ROW EXCLUSIVE MODE;

DO $$
BEGIN
    -- A row with a source is never a [dev] row, even if its name starts with "[dev] ".
    IF EXISTS (SELECT 1 FROM places WHERE name NOT LIKE '[dev] %' OR source_key IS NOT NULL) THEN
        RAISE EXCEPTION 'refusing to seed: places has rows that are not [dev] rows';
    END IF;
END
$$;

DELETE FROM places WHERE name LIKE '[dev] %';

-- Named places, in the same points as the integration tests (ST_Point takes lon, lat).
-- Each has a hand-written category so the six show up on the map. The other provenance
-- columns stay NULL: the [dev] rows come from no source.
INSERT INTO places (name, geom, category_slug)
SELECT name, ST_Point(lon, lat, 4326), category_slug
FROM (VALUES
    ('[dev] Braga 1 km N',   -8.4270::float8, 41.5593::float8, 'eat'),
    ('[dev] Braga 4.5 km E', -8.3730::float8, 41.5503::float8, 'cafe'),
    ('[dev] Braga 6 km N',   -8.4270::float8, 41.6043::float8, 'nature'),
    ('[dev] Guimaraes',      -8.2960::float8, 41.4425::float8, 'culture'),
    ('[dev] Porto',          -8.6110::float8, 41.1496::float8, 'stay'),
    ('[dev] Lisboa',         -9.1393::float8, 38.7223::float8, 'do')
) AS v (name, lon, lat, category_slug);

-- Deterministic grid (no random()): lon -8.90 to -7.90 and lat 41.00 to 42.00, every
-- 0.02 degrees. numeric arithmetic avoids float drift; the cast comes last.
-- Part of it lies in the sea and in Spain: it is test data.
-- The category cycles with k % 6; 51 % 6 = 3, so neighbouring columns are out of phase.
INSERT INTO places (name, geom, category_slug)
SELECT
    '[dev] grid ' || lpad(g.k::text, 4, '0'),
    ST_Point((-8.90 + i * 0.02)::float8, (41.00 + j * 0.02)::float8, 4326),
    (ARRAY['eat', 'cafe', 'nature', 'culture', 'stay', 'do'])[g.k % 6 + 1]
FROM generate_series(0, 50) AS i
CROSS JOIN generate_series(0, 50) AS j
CROSS JOIN LATERAL (SELECT i * 51 + j AS k) AS g;

COMMIT;
