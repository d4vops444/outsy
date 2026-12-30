package main

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"mime"
	"net/http"
	"time"

	"github.com/d4vops444/outsy/backend/internal/places"
)

const (
	modeCar  = "car"
	modeWalk = "walk"

	// maxReachableRequests is how many /reachable requests run at once (ADR 0009: with 4 at once
	// and 4 CPUs the 60-minute area by car takes about 1.1 s; Valhalla does not stop a computation
	// when its client leaves, so the limit has to be here). The next ones are answered 503.
	maxReachableRequests = 4

	// reachableTimeout bounds /locate and /isochrone together (ADR 0009). It is also how long a slot stays taken
	// after a timeout. Measured: 0.8 s alone, 2.6 s with 4 at once on a slow day, so 10 s has a margin of 4. The
	// WriteTimeout of the server is 15 s, which leaves 5 s to write the answer.
	reachableTimeout = 10 * time.Second

	// Distance from the point to the nearest road (car) or path (walk) above which there is no road
	// "nearby". Calibrated with 26 real points in Braga and the Norte (ADR 0009): legitimate starts are
	// within 0–283 m of a road, the sea is 869 m or more away, and the first doubtful point in the serra
	// is 136 m by foot. On foot 500 m would distort the 15-minute area by about 40%.
	maxRoadDistanceCarM  = 500
	maxRoadDistanceWalkM = 200

	// startDecimals: the point is rounded once, here, to 4 decimals (about 11 m) and the rounded
	// value is the only one used from then on (ADR 0009).
	startDecimals = 1e4
)

// reachableMinutes are the areas of the answer. The client does not choose them.
var reachableMinutes = []int{15, 30, 60}

// startBox is where a start point is accepted: the Norte of Portugal, the area of the road data.
// shortcut: a default box to be confirmed with #75, it does not follow the real border.
var startBox = places.BBox{MinLon: -8.95, MinLat: 40.75, MaxLon: -6.10, MaxLat: 42.20}

type multiPolygon struct {
	Type        string           `json:"type"`
	Coordinates [][][][2]float64 `json:"coordinates"`
}

type reachableArea struct {
	Minutes  int          `json:"minutes"`
	Geometry multiPolygon `json:"geometry"`
}

// The response repeats neither the point nor where it snapped to the road.
type reachableResponse struct {
	Areas []reachableArea `json:"areas"`
}

// router is what /reachable needs from the routing engine; *valhallaClient satisfies it.
type router interface {
	NearestRoad(ctx context.Context, mode string, lat, lon float64) (distM float64, found bool, err error)
	Areas(ctx context.Context, mode string, lat, lon float64) ([]reachableArea, error)
}

// reachableRequest uses pointers so that a missing field is not mistaken for 0 or "".
type reachableRequest struct {
	Lat  *float64 `json:"lat"`
	Lon  *float64 `json:"lon"`
	Mode *string  `json:"mode"`
}

// handleReachable is POST /reachable. As in /places/search, nothing from the request reaches a
// log line or an error body. rt is nil when VALHALLA_URL is not set: the answer is 503, like when
// Valhalla is down, and the rest of the API is not affected.
func handleReachable(logger *slog.Logger, rt router, timeout time.Duration) http.HandlerFunc {
	slots := make(chan struct{}, maxReachableRequests)
	return func(w http.ResponseWriter, r *http.Request) {
		if mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mt != "application/json" {
			writeError(w, codeUnsupportedMediaType)
			return
		}
		var req reachableRequest
		if code := decodeStrict(w, r, &req); code != "" {
			writeError(w, code)
			return
		}
		if req.Lat == nil || req.Lon == nil || req.Mode == nil {
			writeError(w, codeInvalidBody)
			return
		}

		// Round once, then check the rounded value: this is the point that is used from here on.
		// The negated comparisons also reject NaN.
		lat, lon := roundTo(*req.Lat, startDecimals), roundTo(*req.Lon, startDecimals)
		if !(lat >= startBox.MinLat && lat <= startBox.MaxLat && lon >= startBox.MinLon && lon <= startBox.MaxLon) {
			writeError(w, codeInvalidCoordinates)
			return
		}
		mode := *req.Mode
		var maxRoadM float64
		switch mode {
		case modeCar:
			maxRoadM = maxRoadDistanceCarM
		case modeWalk:
			maxRoadM = maxRoadDistanceWalkM
		default:
			writeError(w, codeInvalidMode)
			return
		}

		if rt == nil {
			failRouting(r, w, logger, &routingError{"not_configured"})
			return
		}
		select {
		case slots <- struct{}{}:
		default:
			failRouting(r, w, logger, &routingError{"busy"})
			return
		}
		// The slot is given back when the computation ends, before the answer is written: a client that
		// reads slowly must not hold one of the 4 slots for up to the WriteTimeout.
		areas, noRoad, err := func() ([]reachableArea, bool, error) {
			// Valhalla does not stop a computation when its client leaves, so a slot must not be freed because
			// the browser went away: the call is not tied to the request, only to the timeout. After a timeout
			// the slot is held for as long again, which is about the time the computation still needs.
			ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), timeout)
			defer cancel()
			release := func() { <-slots }
			defer func() {
				if errors.Is(ctx.Err(), context.DeadlineExceeded) {
					time.AfterFunc(timeout, release)
				} else {
					release()
				}
			}()
			dist, found, err := rt.NearestRoad(ctx, mode, lat, lon)
			if err != nil || !found || dist > maxRoadM {
				return nil, err == nil, err
			}
			areas, err := rt.Areas(ctx, mode, lat, lon)
			return areas, false, err
		}()
		if err != nil {
			failRouting(r, w, logger, err)
			return
		}
		if noRoad {
			writeError(w, codeNoRoadNearby)
			return
		}
		body, err := json.Marshal(reachableResponse{Areas: areas})
		if err != nil {
			failRouting(r, w, logger, &routingError{"marshal"})
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(body)
	}
}

// failRouting answers 503 and logs the route and the kind, nothing else: the error of an HTTP
// client carries the address of Valhalla, and the point must not be logged anywhere.
func failRouting(r *http.Request, w http.ResponseWriter, logger *slog.Logger, err error) {
	w.Header().Set("Retry-After", "5")
	writeError(w, codeRoutingUnavailable)
	if errors.Is(r.Context().Err(), context.Canceled) {
		return // the client went away: not a failure of the server
	}
	level := slog.LevelWarn
	if k := routingKind(err); k == "not_configured" || k == "busy" {
		// Not worth a WARN per request: the first is the normal state without the routing profile, and the
		// second can be provoked by anyone (the access line already records the 503).
		level = slog.LevelDebug
	}
	logger.LogAttrs(r.Context(), level, "routing unavailable",
		slog.String("route", r.Pattern),
		slog.String("kind", routingKind(err)),
	)
}
