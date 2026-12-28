package importer

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/d4vops444/outsy/backend/internal/db"
)

// PGStore is the Store over a pgx pool.
type PGStore struct{ Pool *pgxpool.Pool }

func (s PGStore) UpsertBatch(ctx context.Context, ps []db.UpsertPlaceParams) ([]db.UpsertPlaceResult, error) {
	return db.UpsertPlaces(ctx, s.Pool, ps)
}

func (s PGStore) Upsert(ctx context.Context, p db.UpsertPlaceParams) (db.UpsertPlaceRow, error) {
	return db.New(s.Pool).UpsertPlace(ctx, p)
}
