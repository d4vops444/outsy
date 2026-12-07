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
       ST_Y(geom)::float8 AS lat,
       ST_X(geom)::float8 AS lon,
       ST_Distance(geom::geography, ST_Point(@lon::float8, @lat::float8, 4326)::geography)::float8 AS distance_m
FROM places
WHERE ST_DWithin(geom::geography, ST_Point(@lon::float8, @lat::float8, 4326)::geography, @radius_m::float8)
ORDER BY distance_m, id
LIMIT @max_results::int;
