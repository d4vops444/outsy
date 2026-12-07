package db

import (
	"context"
	"errors"
	"math"
	"strings"
	"testing"
)

func TestValidateNear(t *testing.T) {
	t.Parallel()
	nan, inf := math.NaN(), math.Inf(1)

	tests := []struct {
		name                string
		lon, lat, radiusM   float64
		limit               int32
		wantErr             error
		wantLimit           int32 // checked only without an error
		forbiddenInErrorMsg string
	}{
		{"typical", -8.427, 41.5503, 5000, 10, nil, 10, ""},
		{"radius at the maximum", -8.427, 41.5503, 100_000, 10, nil, 10, ""},
		{"radius just above the maximum", -8.427, 41.5503, 100_001, 10, ErrInvalidRadius, 0, "100001"},
		{"radius zero", -8.427, 41.5503, 0, 10, ErrInvalidRadius, 0, ""},
		{"radius negative", -8.427, 41.5503, -1, 10, ErrInvalidRadius, 0, ""},
		{"radius NaN", -8.427, 41.5503, nan, 10, ErrInvalidRadius, 0, ""},
		{"radius +Inf", -8.427, 41.5503, inf, 10, ErrInvalidRadius, 0, ""},
		{"lat above 90", -8.427, 90.0001, 5000, 10, ErrInvalidCoordinates, 0, "90.0001"},
		{"lat below -90", -8.427, -91, 5000, 10, ErrInvalidCoordinates, 0, "91"},
		{"lon above 180", 180.0001, 41.5503, 5000, 10, ErrInvalidCoordinates, 0, "180.0001"},
		{"lon below -180", -180.0001, 41.5503, 5000, 10, ErrInvalidCoordinates, 0, "180.0001"},
		{"lat NaN", -8.427, nan, 5000, 10, ErrInvalidCoordinates, 0, ""},
		{"lon NaN", nan, 41.5503, 5000, 10, ErrInvalidCoordinates, 0, ""},
		{"lon +Inf", inf, 41.5503, 5000, 10, ErrInvalidCoordinates, 0, ""},
		{"lon -180 and lat -90 count", -180, -90, 5000, 10, nil, 10, ""},
		{"lon 180 and lat 90 count", 180, 90, 5000, 10, nil, 10, ""},
		{"limit 0 uses the default", -8.427, 41.5503, 5000, 0, nil, DefaultResults, ""},
		{"limit 1", -8.427, 41.5503, 5000, 1, nil, 1, ""},
		{"limit at the maximum", -8.427, 41.5503, 5000, MaxResults, nil, MaxResults, ""},
		{"limit negative", -8.427, 41.5503, 5000, -1, ErrInvalidLimit, 0, ""},
		{"limit above the maximum", -8.427, 41.5503, 5000, MaxResults + 1, ErrInvalidLimit, 0, "51"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := validateNear(tt.lon, tt.lat, tt.radiusM, tt.limit)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("validateNear() error = %v, want %v", err, tt.wantErr)
			}
			if err == nil && got != tt.wantLimit {
				t.Errorf("validateNear() limit = %d, want %d", got, tt.wantLimit)
			}
			if err != nil && tt.forbiddenInErrorMsg != "" && strings.Contains(err.Error(), tt.forbiddenInErrorMsg) {
				t.Errorf("error %q contains the received value %q", err, tt.forbiddenInErrorMsg)
			}
		})
	}
}

// PlacesNear must reject before touching the database: a Queries without a
// connection would panic if the query ran.
func TestPlacesNearRejectsBeforeQuerying(t *testing.T) {
	t.Parallel()
	q := New(nil)

	_, err := q.PlacesNear(context.Background(), -8.427, 41.5503, MaxRadiusM+1, 10)
	if !errors.Is(err, ErrInvalidRadius) {
		t.Errorf("PlacesNear() error = %v, want %v", err, ErrInvalidRadius)
	}
	_, err = q.PlacesNear(context.Background(), 181, 41.5503, 5000, 10)
	if !errors.Is(err, ErrInvalidCoordinates) {
		t.Errorf("PlacesNear() error = %v, want %v", err, ErrInvalidCoordinates)
	}
	_, err = q.PlacesNear(context.Background(), -8.427, 41.5503, 5000, MaxResults+1)
	if !errors.Is(err, ErrInvalidLimit) {
		t.Errorf("PlacesNear() error = %v, want %v", err, ErrInvalidLimit)
	}
}
