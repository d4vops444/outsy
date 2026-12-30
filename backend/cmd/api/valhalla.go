package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"math"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const (
	// maxValhallaBody bounds what is read from Valhalla (ADR 0009). The three areas around Braga are 84 KB.
	maxValhallaBody = 2 << 20
	// maxAreaPoints bounds the points of the three areas together (Braga, 60 minutes by car: about 2300 in
	// all three), so a corrupt answer cannot make the API build a huge response.
	maxAreaPoints = 100_000
	// areaDecimals: coordinates of the areas are rounded to 5 decimals (about 1 m), plenty for a drawing.
	areaDecimals = 1e5
	// generalizeM simplifies the outlines to this many metres: 84 KB instead of several hundred.
	generalizeM = 100

	valhallaDialTimeout = 2 * time.Second
)

// routingError is every failure of the routing engine. It carries one short kind and never the
// text of the underlying error (a net error can hold the address, a JSON error part of the input).
type routingError struct{ kind string }

func (e *routingError) Error() string { return "routing: " + e.kind }

// routingKind is the kind to log for an error from the router.
func routingKind(err error) string {
	var re *routingError
	switch {
	case errors.As(err, &re):
		return re.kind
	case errors.Is(err, context.DeadlineExceeded):
		return "timeout"
	case errors.Is(err, context.Canceled):
		return "canceled"
	}
	return "other"
}

// valhallaClient talks to Valhalla on the internal network. It only ever calls two fixed paths, with
// a body built here from numbers and fixed strings: nothing from the client's request is forwarded.
type valhallaClient struct {
	base string
	http *http.Client
}

func newValhallaClient(base string) *valhallaClient {
	transport := &http.Transport{
		Proxy:               nil, // never through a proxy taken from the environment
		DialContext:         (&net.Dialer{Timeout: valhallaDialTimeout}).DialContext,
		MaxIdleConnsPerHost: maxReachableRequests,
		IdleConnTimeout:     30 * time.Second,
	}
	return &valhallaClient{
		base: strings.TrimRight(base, "/"),
		http: &http.Client{
			Transport:     transport,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }, // a redirect is an error, not a new target
		},
	}
}

type valhallaLocation struct {
	Lat float64 `json:"lat"`
	Lon float64 `json:"lon"`
}

type valhallaContour struct {
	Time int `json:"time"`
}

type valhallaRequest struct {
	Locations  []valhallaLocation `json:"locations"`
	Costing    string             `json:"costing"`
	Contours   []valhallaContour  `json:"contours,omitempty"`
	Polygons   bool               `json:"polygons,omitempty"`
	Generalize int                `json:"generalize,omitempty"`
}

func costingOf(mode string) string {
	if mode == modeWalk {
		return "pedestrian"
	}
	return "auto"
}

// post sends in as JSON and decodes the answer into out. Only a 200 is accepted, redirects are not
// followed and the answer is read up to maxValhallaBody.
func (c *valhallaClient) post(ctx context.Context, path string, in, out any) error {
	body, err := json.Marshal(in)
	if err != nil {
		return &routingError{"request"}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+path, bytes.NewReader(body))
	if err != nil {
		return &routingError{"request"}
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := c.http.Do(req)
	if err != nil {
		return &routingError{transportKind(ctx, "unreachable")}
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return &routingError{"status_" + strconv.Itoa(res.StatusCode)}
	}
	raw, err := io.ReadAll(io.LimitReader(res.Body, maxValhallaBody+1))
	if err != nil {
		return &routingError{transportKind(ctx, "read")}
	}
	if len(raw) > maxValhallaBody {
		return &routingError{"too_large"}
	}
	if json.Unmarshal(raw, out) != nil {
		return &routingError{"bad_response"}
	}
	return nil
}

// transportKind says why a call failed when the context is the reason, and fallback otherwise.
func transportKind(ctx context.Context, fallback string) string {
	switch {
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		return "timeout"
	case errors.Is(ctx.Err(), context.Canceled):
		return "canceled"
	}
	return fallback
}

// NearestRoad asks /locate which road (car) or path (walk) the point snaps to, and returns the distance
// to it. The point where it snaps (correlated_lat, correlated_lon) is used here and goes no further:
// it is never logged nor returned.
func (c *valhallaClient) NearestRoad(ctx context.Context, mode string, lat, lon float64) (float64, bool, error) {
	var out []struct {
		Edges []struct {
			Lat *float64 `json:"correlated_lat"`
			Lon *float64 `json:"correlated_lon"`
		} `json:"edges"`
	}
	in := valhallaRequest{Locations: []valhallaLocation{{Lat: lat, Lon: lon}}, Costing: costingOf(mode)}
	if err := c.post(ctx, "/locate", in, &out); err != nil {
		return 0, false, err
	}
	if len(out) != 1 {
		return 0, false, &routingError{"bad_response"}
	}
	best, found := math.Inf(1), false
	for _, e := range out[0].Edges {
		if e.Lat == nil || e.Lon == nil || !validLatLon(*e.Lat, *e.Lon) {
			return 0, false, &routingError{"bad_response"}
		}
		best, found = math.Min(best, haversineM(lat, lon, *e.Lat, *e.Lon)), true
	}
	return best, found, nil
}

// Areas asks for the areas of reachableMinutes and returns them in that order, as MultiPolygons
// with rounded coordinates. Anything but exactly those three contours is a bad answer.
func (c *valhallaClient) Areas(ctx context.Context, mode string, lat, lon float64) ([]reachableArea, error) {
	in := valhallaRequest{
		Locations:  []valhallaLocation{{Lat: lat, Lon: lon}},
		Costing:    costingOf(mode),
		Polygons:   true,
		Generalize: generalizeM,
	}
	for _, m := range reachableMinutes {
		in.Contours = append(in.Contours, valhallaContour{Time: m})
	}
	var out struct {
		Features []struct {
			Properties struct {
				Contour *float64 `json:"contour"`
			} `json:"properties"`
			Geometry struct {
				Type        string          `json:"type"`
				Coordinates json.RawMessage `json:"coordinates"`
			} `json:"geometry"`
		} `json:"features"`
	}
	if err := c.post(ctx, "/isochrone", in, &out); err != nil {
		return nil, err
	}
	if len(out.Features) != len(reachableMinutes) {
		return nil, &routingError{"bad_response"}
	}
	byMinutes := make(map[int]multiPolygon, len(reachableMinutes))
	budget := maxAreaPoints
	for _, f := range out.Features {
		if f.Properties.Contour == nil || *f.Properties.Contour != math.Trunc(*f.Properties.Contour) {
			return nil, &routingError{"bad_response"}
		}
		minutes := int(*f.Properties.Contour)
		mp, ok := toMultiPolygon(f.Geometry.Type, f.Geometry.Coordinates, &budget)
		if _, dup := byMinutes[minutes]; dup || !ok {
			return nil, &routingError{"bad_response"}
		}
		byMinutes[minutes] = mp
	}
	areas := make([]reachableArea, 0, len(reachableMinutes))
	for _, m := range reachableMinutes {
		mp, ok := byMinutes[m]
		if !ok {
			return nil, &routingError{"bad_response"}
		}
		areas = append(areas, reachableArea{Minutes: m, Geometry: mp})
	}
	return areas, nil
}

// toMultiPolygon reads a GeoJSON Polygon or MultiPolygon and returns it as a MultiPolygon with
// every coordinate checked (a number, in range) and rounded. budget is the points still allowed.
func toMultiPolygon(typ string, raw json.RawMessage, budget *int) (multiPolygon, bool) {
	// *float64: a null inside a point must not be read as 0.
	var polys [][][][]*float64
	switch typ {
	case "Polygon":
		var p [][][]*float64
		if json.Unmarshal(raw, &p) != nil {
			return multiPolygon{}, false
		}
		polys = [][][][]*float64{p}
	case "MultiPolygon":
		if json.Unmarshal(raw, &polys) != nil {
			return multiPolygon{}, false
		}
	default:
		return multiPolygon{}, false
	}
	if len(polys) == 0 {
		return multiPolygon{}, false
	}
	out := make([][][][2]float64, len(polys))
	for i, poly := range polys {
		if len(poly) == 0 {
			return multiPolygon{}, false
		}
		out[i] = make([][][2]float64, len(poly))
		for j, ring := range poly {
			*budget -= len(ring)
			if len(ring) < 4 || *budget < 0 { // a closed ring has at least 4 points
				return multiPolygon{}, false
			}
			out[i][j] = make([][2]float64, len(ring))
			for k, pt := range ring {
				if len(pt) != 2 || pt[0] == nil || pt[1] == nil || !validLatLon(*pt[1], *pt[0]) { // GeoJSON order: lon, lat
					return multiPolygon{}, false
				}
				out[i][j][k] = [2]float64{roundTo(*pt[0], areaDecimals), roundTo(*pt[1], areaDecimals)}
			}
			if out[i][j][0] != out[i][j][len(ring)-1] { // an open ring is not a valid polygon for PostGIS
				return multiPolygon{}, false
			}
		}
	}
	return multiPolygon{Type: "MultiPolygon", Coordinates: out}, true
}

// validLatLon is false for NaN, the infinities and anything outside the range of a coordinate.
func validLatLon(lat, lon float64) bool {
	return lat >= -90 && lat <= 90 && lon >= -180 && lon <= 180
}

func roundTo(x, scale float64) float64 { return math.Round(x*scale) / scale }

// haversineM is the distance in metres between two points (great circle, mean Earth radius).
func haversineM(lat1, lon1, lat2, lon2 float64) float64 {
	const earthRadiusM = 6371008.8
	const rad = math.Pi / 180
	dLat, dLon := math.Sin((lat2-lat1)*rad/2), math.Sin((lon2-lon1)*rad/2)
	h := dLat*dLat + math.Cos(lat1*rad)*math.Cos(lat2*rad)*dLon*dLon
	return 2 * earthRadiusM * math.Asin(math.Min(1, math.Sqrt(h)))
}
