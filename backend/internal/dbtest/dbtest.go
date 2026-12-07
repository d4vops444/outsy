//go:build integration

// Package dbtest starts the PostGIS container that the integration tests share.
//
// The image is read from infra/docker-compose.yml, so the tests always run on the
// same bytes (tag and digest) as the local database, and a Dependabot bump of the
// digest reaches them with no second copy to update. Without a working Docker the
// helper returns an error: the tests fail, they are never skipped.
package dbtest

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
)

// imageRe finds the PostGIS image line of the compose file and insists on a digest.
// \s* before the end of the line also swallows a Windows "\r".
var imageRe = regexp.MustCompile(`(?m)^\s*image:\s*(postgis/postgis:\S+@sha256:[0-9a-f]{64})\s*$`)

// imageFrom returns the "postgis/postgis:<tag>@sha256:<digest>" line of a compose file.
func imageFrom(compose []byte) (string, error) {
	m := imageRe.FindSubmatch(compose)
	if m == nil {
		return "", errors.New("no postgis/postgis image pinned by digest (tag@sha256:...) in the compose file")
	}
	return string(m[1]), nil
}

// repoRoot is found from this file, not from the working directory, which differs
// from one test package to the next.
func repoRoot() string {
	_, file, _, _ := runtime.Caller(0)
	return filepath.Join(filepath.Dir(file), "..", "..", "..")
}

// DB is a running PostGIS container with all migrations applied.
type DB struct {
	// URL holds a random password. Never log it.
	URL string
	ctr *postgres.PostgresContainer
}

// Start creates the container and applies db/migrations. Call it once per test
// package, from TestMain, and Close the result.
func Start(ctx context.Context) (*DB, error) {
	compose, err := os.ReadFile(filepath.Join(repoRoot(), "infra", "docker-compose.yml"))
	if err != nil {
		return nil, fmt.Errorf("read compose file: %w", err)
	}
	image, err := imageFrom(compose)
	if err != nil {
		return nil, err
	}

	password, err := randomPassword()
	if err != nil {
		return nil, err
	}
	ctr, err := postgres.Run(ctx, image,
		postgres.WithDatabase("outsy"),
		postgres.WithUsername("outsy"),
		postgres.WithPassword(password),
		postgres.BasicWaitStrategies(), // the image restarts Postgres once after creating the extensions
	)
	if err != nil {
		// Run can return a container together with the error (e.g. the wait failed): remove it.
		if ctr != nil {
			if terr := ctr.Terminate(context.Background()); terr != nil {
				fmt.Fprintln(os.Stderr, "dbtest: removing the container failed:", terr)
			}
		}
		return nil, fmt.Errorf("start postgis container (is Docker running and its socket mounted?): %w", err)
	}
	d := &DB{ctr: ctr}
	if d.URL, err = ctr.ConnectionString(ctx, "sslmode=disable"); err != nil {
		d.Close()
		return nil, fmt.Errorf("connection string: %w", err)
	}

	provider, sqlDB, err := newProvider(d.URL)
	if err != nil {
		d.Close()
		return nil, err
	}
	defer sqlDB.Close()
	if _, err := provider.Up(ctx); err != nil {
		d.Close()
		return nil, fmt.Errorf("apply migrations: %w", err)
	}
	return d, nil
}

// Close removes the container.
func (d *DB) Close() {
	if err := d.ctr.Terminate(context.Background()); err != nil {
		fmt.Fprintln(os.Stderr, "dbtest: removing the container failed:", err)
	}
}

// Provider returns the goose provider over db/migrations, the same one cmd/migrate uses.
func Provider(t testing.TB, url string) *goose.Provider {
	t.Helper()
	p, sqlDB, err := newProvider(url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	return p
}

// Tx begins a transaction that is rolled back when the test ends, so each test
// sees an empty places table whatever the others did.
func Tx(t testing.TB, pool *pgxpool.Pool) pgx.Tx {
	t.Helper()
	tx, err := pool.Begin(context.Background())
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	t.Cleanup(func() { _ = tx.Rollback(context.Background()) })
	return tx
}

func newProvider(url string) (*goose.Provider, *sql.DB, error) {
	cfg, err := pgx.ParseConfig(url)
	if err != nil {
		return nil, nil, errors.New("invalid database URL")
	}
	sqlDB := stdlib.OpenDB(*cfg)
	p, err := goose.NewProvider(goose.DialectPostgres, sqlDB, os.DirFS(filepath.Join(repoRoot(), "db", "migrations")))
	if err != nil {
		_ = sqlDB.Close()
		return nil, nil, fmt.Errorf("goose provider: %w", err)
	}
	return p, sqlDB, nil
}

func randomPassword() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}
