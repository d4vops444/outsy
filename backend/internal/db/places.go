package db

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5/pgtype"
)

// Limits of the radius query. They live here and nowhere else: the planner and the
// future endpoint both go through PlacesNear.
const (
	MaxRadiusM     = 100_000 // metres
	MaxResults     = 50
	DefaultResults = 20
)

// The errors are fixed values and never carry what the caller sent: the
// coordinates may be the user's location.
var (
	ErrInvalidCoordinates = errors.New("coordinates out of range")
	ErrInvalidRadius      = fmt.Errorf("radius must be greater than 0 and at most %d metres", MaxRadiusM)
	ErrInvalidLimit       = fmt.Errorf("limit must be from 0 to %d", MaxResults)
)

// PlacesNear validates the radius query and runs it. Callers (the planner, the future
// endpoint) use this and never PlacesWithinRadius directly. The radius is in metres;
// a limit of 0 means DefaultResults.
func (q *Queries) PlacesNear(ctx context.Context, lon, lat, radiusM float64, limit int32) ([]PlacesWithinRadiusRow, error) {
	limit, err := validateNear(lon, lat, radiusM, limit)
	if err != nil {
		return nil, err
	}
	return q.PlacesWithinRadius(ctx, PlacesWithinRadiusParams{
		Lon:        lon,
		Lat:        lat,
		RadiusM:    radiusM,
		MaxResults: limit,
	})
}

// validateNear checks the arguments and returns the limit to use. Every comparison is
// written so that NaN fails it, and the infinities fall outside the ranges.
func validateNear(lon, lat, radiusM float64, limit int32) (int32, error) {
	if !(lon >= -180 && lon <= 180 && lat >= -90 && lat <= 90) {
		return 0, ErrInvalidCoordinates
	}
	if !(radiusM > 0 && radiusM <= MaxRadiusM) {
		return 0, ErrInvalidRadius
	}
	switch {
	case limit == 0:
		return DefaultResults, nil
	case limit < 0 || limit > MaxResults:
		return 0, ErrInvalidLimit
	}
	return limit, nil
}

// ErrInvalidArea is for an empty area. The API builds the GeoJSON from what Valhalla returned and
// validates it before this (cmd/api/valhalla.go); the database checks the rest (a malformed GeoJSON fails there).
var ErrInvalidArea = errors.New("area must not be empty")

// ValidateRadius is the radius check of PlacesNear, so a caller can refuse a bad radius before doing
// expensive work (the API does it before asking Valhalla for the area).
func ValidateRadius(radiusM float64) error {
	if !(radiusM > 0 && radiusM <= MaxRadiusM) {
		return ErrInvalidRadius
	}
	return nil
}

// PlacesInArea returns the places inside the polygon areaGeoJSON (a GeoJSON geometry in EPSG:4326, built by
// the API and never sent by a client), nearest first to (lon, lat) in a straight line. radiusM, when not
// nil, also limits the distance from that point. A limit of 0 means DefaultResults. The rows are the same as
// PlacesNear's, so the caller treats both alike.
func (q *Queries) PlacesInArea(ctx context.Context, areaGeoJSON string, lon, lat float64, radiusM *float64, limit int32) ([]PlacesWithinRadiusRow, error) {
	if areaGeoJSON == "" {
		return nil, ErrInvalidArea
	}
	var radius pgtype.Float8
	if radiusM != nil {
		if err := ValidateRadius(*radiusM); err != nil {
			return nil, err
		}
		radius = pgtype.Float8{Float64: *radiusM, Valid: true}
	}
	// The radius 1 is a placeholder that passes validateNear: only the coordinates and the limit matter here.
	limit, err := validateNear(lon, lat, 1, limit)
	if err != nil {
		return nil, err
	}
	rows, err := q.PlacesWithinArea(ctx, PlacesWithinAreaParams{
		Area: areaGeoJSON, Lon: lon, Lat: lat, RadiusM: radius, MaxResults: limit,
	})
	if err != nil {
		return nil, err
	}
	out := make([]PlacesWithinRadiusRow, len(rows))
	for i, r := range rows {
		out[i] = PlacesWithinRadiusRow(r) // the two rows have the same fields
	}
	return out, nil
}

// ValidateLimit is the limit check of PlacesNear (0 means the default), so a caller can refuse a bad limit
// before doing expensive work.
func ValidateLimit(limit int32) error {
	if limit < 0 || limit > MaxResults {
		return ErrInvalidLimit
	}
	return nil
}
