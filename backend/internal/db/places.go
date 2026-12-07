package db

import (
	"context"
	"errors"
	"fmt"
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
