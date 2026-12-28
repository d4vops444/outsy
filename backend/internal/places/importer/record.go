package importer

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"math"
	"strings"
	"time"

	"github.com/d4vops444/outsy/backend/internal/places"
)

// Record is one line of the input file, the contract with the filtering script (see
// backend/README.md, "Importing places"). The struct IS the schema: a line with any other key
// (a phone, an address, a website, anything) is rejected as a whole, because decoding disallows
// unknown fields. There is deliberately no field for them (decision D6 of plan 56).
type Record struct {
	SourceKey      string               `json:"source_key"`
	SourceRecordID string               `json:"source_record_id"`
	Name           string               `json:"name"`
	Lon            *float64             `json:"lon"` // a pointer: a missing coordinate is rejected, not read as 0
	Lat            *float64             `json:"lat"`
	Label          string               `json:"label"`     // the source's primary taxonomy label
	Hierarchy      []string             `json:"hierarchy"` // general to specific; the primary label may repeat at the end
	Confidence     *float64             `json:"confidence"`
	Status         string               `json:"operating_status"`
	Sources        []places.SourceEntry `json:"sources"`
	UpdatedAt      *time.Time           `json:"external_updated_at"` // RFC 3339
}

// Candidate converts the record for places.Validate. A missing coordinate becomes NaN, which
// Validate rejects as invalid_coordinates.
func (r Record) Candidate() places.Candidate {
	lon, lat := math.NaN(), math.NaN()
	if r.Lon != nil {
		lon = *r.Lon
	}
	if r.Lat != nil {
		lat = *r.Lat
	}
	return places.Candidate{
		SourceKey: r.SourceKey, SourceRecordID: r.SourceRecordID, Name: r.Name,
		Lon: lon, Lat: lat, PrimaryLabel: r.Label, Hierarchy: r.Hierarchy,
		Confidence: r.Confidence, OperatingStatus: r.Status, Sources: r.Sources,
		ExternalUpdatedAt: r.UpdatedAt,
	}
}

// Reasons of the importer itself (the others are the names of places.Reason).
const (
	reasonMalformed    = "malformed_json" // not one JSON object of the right types
	reasonUnknownField = "unknown_field"  // a key that is not in Record
	reasonLineTooLong  = "line_too_long"
	reasonDevName      = "dev_name" // the name starts with "[dev] ": those rows belong to the seed
)

// decodeLine parses one line into a Record. On failure it returns only the reason name: the
// decoder's error text can hold a key or a value, so it is dropped here.
func decodeLine(line []byte) (Record, string) {
	var rec Record
	dec := json.NewDecoder(bytes.NewReader(line))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&rec); err != nil {
		// encoding/json has no error type for this one: it is the only message with this prefix.
		if strings.HasPrefix(err.Error(), "json: unknown field") {
			return Record{}, reasonUnknownField
		}
		return Record{}, reasonMalformed
	}
	// Exactly one value per line: anything after it (a second object, text) is malformed.
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return Record{}, reasonMalformed
	}
	return rec, ""
}

// lineReader reads lines of at most max bytes (the newline included) from r, in constant memory.
// A longer line is skipped to its end and reported as tooLong; its content is never kept.
type lineReader struct{ r *bufio.Reader }

func newLineReader(r io.Reader, max int) *lineReader {
	return &lineReader{bufio.NewReaderSize(r, max)}
}

// next returns the next line without its newline. The slice is valid until the next call. A last
// line with no newline is returned too. io.EOF comes only when there is nothing left.
func (l *lineReader) next() (line []byte, tooLong bool, err error) {
	line, err = l.r.ReadSlice('\n')
	switch {
	case errors.Is(err, bufio.ErrBufferFull):
		for errors.Is(err, bufio.ErrBufferFull) { // skip to the end of the line
			_, err = l.r.ReadSlice('\n')
		}
		if err != nil && !errors.Is(err, io.EOF) {
			return nil, true, err
		}
		return nil, true, nil
	case errors.Is(err, io.EOF) && len(line) > 0:
		return bytes.TrimSuffix(line, []byte{'\r'}), false, nil
	case err != nil:
		return nil, false, err
	}
	return bytes.TrimSuffix(line[:len(line)-1], []byte{'\r'}), false, nil
}
