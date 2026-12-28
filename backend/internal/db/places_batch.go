package db

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
)

// Batcher is what *pgxpool.Pool and pgx.Tx offer to send a pgx.Batch.
type Batcher interface {
	SendBatch(context.Context, *pgx.Batch) pgx.BatchResults
}

// UpsertPlaceResult is the outcome of one UpsertPlace inside a batch. Ignored means the same as
// pgx.ErrNoRows from UpsertPlace: the stored row is newer and was left untouched.
type UpsertPlaceResult struct {
	UpsertPlaceRow
	Ignored bool
}

// UpsertPlaces runs UpsertPlace for every element of params in ONE round trip and returns one
// result per element, in order. It uses the same SQL as UpsertPlace (the integration test compares
// the two), and the arguments are in the order of the generated function.
//
// A batch sent on a pool is one implicit transaction: when a statement fails, the later ones do
// not run and the whole batch is rolled back, so on an error NOTHING was written and the results
// must not be used. The error is the first failure, unchanged (a *pgconn.PgError for a refused
// row); the caller finds the bad row by retrying the elements one by one with UpsertPlace.
func UpsertPlaces(ctx context.Context, b Batcher, params []UpsertPlaceParams) ([]UpsertPlaceResult, error) {
	if len(params) == 0 {
		return nil, nil
	}
	batch := &pgx.Batch{}
	for _, p := range params {
		batch.Queue(upsertPlace, p.Name, p.Lon, p.Lat, p.CategorySlug, p.SourceKey, p.SourceRecordID,
			p.SourceLabel, p.Sources, p.ExternalUpdatedAt)
	}
	br := b.SendBatch(ctx, batch)
	out := make([]UpsertPlaceResult, len(params))
	for i := range params {
		err := br.QueryRow().Scan(&out[i].ID, &out[i].Inserted)
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			out[i] = UpsertPlaceResult{Ignored: true}
		case err != nil:
			_ = br.Close()
			return nil, err
		}
	}
	if err := br.Close(); err != nil {
		return nil, err
	}
	return out, nil
}
