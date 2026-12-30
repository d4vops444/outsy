package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"math"
	"mime"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/d4vops444/outsy/backend/internal/db"
)

const (
	// searchTimeout bounds one search, query included: when it ends pgx cancels the query
	// in Postgres. It is shorter than the statement_timeout of the pool on purpose, so
	// this one fires first and the client gets a clean answer.
	searchTimeout = 2 * time.Second

	// maxBodyBytes: a valid request is about 70 bytes, the rest is room for spaces.
	maxBodyBytes = 1024
)

// placesSearcher is what /places/search needs; *db.Queries satisfies it.
type placesSearcher interface {
	PlacesNear(ctx context.Context, lon, lat, radiusM float64, limit int32) ([]db.PlacesWithinRadiusRow, error)
}

// searchRequest uses pointers so that a missing field (nil) is not mistaken for 0, which
// is a valid coordinate. The limits are not checked here: PlacesNear is the one place.
type searchRequest struct {
	Lat     *float64 `json:"lat"`
	Lon     *float64 `json:"lon"`
	RadiusM *int32   `json:"radius_m"`
	Limit   *int32   `json:"limit"`
}

// The response does not repeat the centre, the radius or the limit.
type searchResponse struct {
	Places []placeResponse `json:"places"`
}

type placeResponse struct {
	ID        int64   `json:"id"`
	Name      string  `json:"name"`
	Category  string  `json:"category"` // one of places.Categories(): the column is NOT NULL with a CHECK (00003, 00004)
	Lat       float64 `json:"lat"`
	Lon       float64 `json:"lon"`
	DistanceM int64   `json:"distance_m"`
}

// handleSearchPlaces is POST /places/search. The point may be the location of the user,
// so nothing from the request reaches a log line or an error body: the decoder error
// is only used to choose a code, and a failure logs its kind and nothing else.
func handleSearchPlaces(logger *slog.Logger, places placesSearcher) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// Before reading the body. It also keeps out HTML forms of other sites, which
		// cannot send application/json without a CORS preflight.
		if mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mt != "application/json" {
			writeError(w, codeUnsupportedMediaType)
			return
		}

		req, code := decodeSearchRequest(w, r)
		if code != "" {
			writeError(w, code)
			return
		}
		// PlacesNear reads 0 as "the default" and the contract does not: it is the only
		// check made here.
		var limit int32
		if req.Limit != nil {
			if *req.Limit < 1 {
				writeError(w, codeInvalidLimit)
				return
			}
			limit = *req.Limit
		}

		ctx, cancel := context.WithTimeout(r.Context(), searchTimeout)
		defer cancel()
		rows, err := places.PlacesNear(ctx, *req.Lon, *req.Lat, float64(*req.RadiusM), limit)
		switch {
		case errors.Is(err, db.ErrInvalidCoordinates):
			writeError(w, codeInvalidCoordinates)
			return
		case errors.Is(err, db.ErrInvalidRadius):
			writeError(w, codeInvalidRadius)
			return
		case errors.Is(err, db.ErrInvalidLimit):
			writeError(w, codeInvalidLimit)
			return
		case err != nil:
			failSearch(r, w, logger, err)
			return
		}

		// make, not append to nil: an empty result must be [] and not null.
		out := searchResponse{Places: make([]placeResponse, len(rows))}
		for i, p := range rows {
			out.Places[i] = placeResponse{ID: p.ID, Name: p.Name, Category: p.Category, Lat: p.Lat, Lon: p.Lon, DistanceM: int64(math.Round(p.DistanceM))}
		}
		body, err := json.Marshal(out)
		if err != nil {
			failSearch(r, w, logger, err)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(body)
	}
}

// decodeSearchRequest reads one JSON object of at most maxBodyBytes and returns the
// error code for a body that is not acceptable, or "".
func decodeSearchRequest(w http.ResponseWriter, r *http.Request) (searchRequest, string) {
	var req searchRequest
	if code := decodeStrict(w, r, &req); code != "" {
		return req, code
	}
	if req.Lat == nil || req.Lon == nil || req.RadiusM == nil {
		return req, codeInvalidBody
	}
	return req, ""
}

// decodeStrict reads one JSON object of at most maxBodyBytes into dst, refusing unknown
// fields and anything after the object. It returns the error code, or "".
func decodeStrict(w http.ResponseWriter, r *http.Request, dst any) string {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return bodyErrorCode(err)
	}
	// Anything but the end after the object is an error: a second value, or garbage.
	// Spaces and the new line that curl sends are not.
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return bodyErrorCode(err)
	}
	return ""
}

// bodyErrorCode only picks a code from the error: the text of a decoder error repeats
// the input (for example "cannot unmarshal number 1e400"), so it is never used.
func bodyErrorCode(err error) string {
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		return codeBodyTooLarge
	}
	return codeInvalidBody
}

// failSearch answers 500 and logs why in the one allowed form: the route and the kind
// of the error. Never err.Error(), and never the Message, Detail or Where of a
// *pgconn.PgError, which a driver may fill with the parameters of the query.
func failSearch(r *http.Request, w http.ResponseWriter, logger *slog.Logger, err error) {
	writeError(w, codeInternal)
	if errors.Is(err, context.Canceled) && r.Context().Err() != nil {
		return // the client went away: not a failure of the server
	}
	logger.LogAttrs(r.Context(), slog.LevelError, "places search failed",
		slog.String("route", r.Pattern),
		slog.String("kind", errorKind(err)),
	)
}

// errorKind is the SQLSTATE of a database error (57014 is a cancelled query), "timeout"
// for a deadline, and "other" for the rest.
func errorKind(err error) string {
	var pgErr *pgconn.PgError
	switch {
	case errors.As(err, &pgErr):
		return pgErr.Code
	case errors.Is(err, context.DeadlineExceeded):
		return "timeout"
	}
	return "other"
}
