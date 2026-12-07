# db/migrations

Versioned SQL migrations for PostgreSQL + PostGIS, applied with [goose](https://github.com/pressly/goose) (decision: [ADR 0003](../../docs/adr/0003-ferramenta-de-migracoes.md)).

- Files are `NNNNN_name.sql`: five digits, sequential, written by hand (`00003_add_x.sql`).
- Each file has a `-- +goose Up` section and a `-- +goose Down` section. Write both: a test applies Up, rolls everything back with Down, and applies Up again.
- Each migration runs in a transaction: if a statement fails, nothing of that file is applied. Statements that cannot run in a transaction (`CREATE INDEX CONCURRENTLY`) need `-- +goose NO TRANSACTION` and lose that guarantee.
- sqlc reads these files as the schema and ignores the Down sections.
- The API never migrates on startup. Run `backend/cmd/migrate` (`up`, `down` for one step, `status`) first: see [backend/README.md](../../backend/README.md#migrations).
- `CREATE EXTENSION` needs a superuser (or the right privileges on a managed database).
- Never edit a migration that was merged: add a new one.
