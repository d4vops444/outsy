// Command migrate applies the SQL migrations of db/migrations with goose.
//
//	migrate up       apply every pending migration
//	migrate down     roll back one migration
//	migrate status   list the migrations and whether they are applied
//
// DATABASE_URL is required. MIGRATIONS_DIR defaults to ../db/migrations (relative
// to backend/), because go:embed cannot reach a folder outside the Go module.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

const usage = "usage: migrate up|down|status"

func main() {
	if err := run(context.Background(), os.Args[1:], os.Getenv, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "migrate:", err)
		os.Exit(1)
	}
}

// run takes its dependencies as parameters, like the API, so tests never touch the
// real environment or stdout.
func run(ctx context.Context, args []string, getenv func(string) string, stdout io.Writer) error {
	if len(args) != 1 || (args[0] != "up" && args[0] != "down" && args[0] != "status") {
		return errors.New(usage)
	}

	// Fixed messages: the URL holds the password, so neither it nor the parse error is repeated.
	url := getenv("DATABASE_URL")
	if url == "" {
		return errors.New("DATABASE_URL is required")
	}
	cfg, err := pgx.ParseConfig(url)
	if err != nil {
		return errors.New("DATABASE_URL must be a valid PostgreSQL connection string")
	}
	dir := getenv("MIGRATIONS_DIR")
	if dir == "" {
		dir = "../db/migrations"
	}

	db := stdlib.OpenDB(*cfg)
	defer db.Close()
	p, err := goose.NewProvider(goose.DialectPostgres, db, os.DirFS(dir))
	if err != nil {
		return fmt.Errorf("open migrations in %s: %w", dir, err)
	}

	switch args[0] {
	case "up":
		results, err := p.Up(ctx)
		if err != nil {
			return fmt.Errorf("up: %w", err)
		}
		if len(results) == 0 {
			fmt.Fprintln(stdout, "nothing to do")
		}
		for _, r := range results {
			fmt.Fprintf(stdout, "applied %s (%s)\n", r.Source.Path, r.Duration)
		}
	case "down":
		r, err := p.Down(ctx)
		if errors.Is(err, goose.ErrNoNextVersion) {
			fmt.Fprintln(stdout, "nothing to roll back")
			return nil
		}
		if err != nil {
			return fmt.Errorf("down: %w", err)
		}
		fmt.Fprintf(stdout, "rolled back %s (%s)\n", r.Source.Path, r.Duration)
	case "status":
		statuses, err := p.Status(ctx)
		if err != nil {
			return fmt.Errorf("status: %w", err)
		}
		for _, s := range statuses {
			fmt.Fprintf(stdout, "%-8s %s\n", s.State, s.Source.Path)
		}
	}
	return nil
}
