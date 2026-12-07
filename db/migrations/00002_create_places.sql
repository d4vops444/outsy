-- +goose Up
CREATE TABLE places (
    id   bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name text NOT NULL CHECK (btrim(name) <> ''),
    geom geometry(Point, 4326) NOT NULL
);

-- Radius queries cast to geography (metres); the index must use the same expression.
CREATE INDEX places_geog_gist ON places USING gist ((geom::geography));

-- +goose Down
DROP TABLE places;
