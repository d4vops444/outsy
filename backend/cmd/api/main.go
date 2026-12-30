package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/d4vops444/outsy/backend/internal/db"
)

// Must finish well before docker stop sends SIGKILL (10 s after SIGTERM).
const shutdownTimeout = 5 * time.Second

func main() {
	os.Exit(execute(context.Background(), os.Args[1:], os.Getenv, os.Stdout, os.Stderr))
}

// execute picks the mode from the arguments and returns the exit code: 0 and 1 as
// usual, 2 for a usage error. No argument starts the server; "-healthcheck" checks
// it and exits (Docker reserves 2 for healthchecks, but a usage error never happens
// there). Anything else is an error, so a typo can never start the server by accident.
func execute(ctx context.Context, args []string, getenv func(string) string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("api", flag.ContinueOnError)
	fs.SetOutput(stderr)
	check := fs.Bool("healthcheck", false, "check GET /healthz on the loopback and exit 0 (healthy) or 1, without starting the server")
	if err := fs.Parse(args); err != nil { // the flag package has already printed the error and the usage
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintln(stderr, "api: unexpected argument (see -h)")
		return 2
	}

	if *check {
		if err := healthcheck(ctx, getenv); err != nil {
			fmt.Fprintln(stderr, "api: unhealthy:", err) // exit 1, never 2
			return 1
		}
		return 0
	}
	if err := run(ctx, getenv, stdout); err != nil {
		fmt.Fprintln(stderr, "api:", err)
		return 1
	}
	return 0
}

// run takes its dependencies as parameters so tests never touch the real
// environment, stdout or process signals.
func run(ctx context.Context, getenv func(string) string, stdout io.Writer) error {
	cfg, err := loadConfig(getenv)
	if err != nil {
		return err
	}
	logger := newLogger(cfg, stdout)

	// The pool opens connections on demand, so the API starts even if Postgres is down
	// and /readyz says 503 until it is back. Close runs after Shutdown (defers run last in, first out).
	// Do not set a pgx QueryTracer that logs arguments (tracelog does by default): the
	// arguments of a query can be the location of the user, which never goes to a log.
	pool, err := pgxpool.NewWithConfig(ctx, cfg.pool)
	if err != nil {
		return fmt.Errorf("database pool: %w", err)
	}
	defer pool.Close()

	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()

	// Listen before serving so a busy port fails here with a clear error, and
	// port 0 gives us the real address to log.
	ln, err := net.Listen("tcp", cfg.Addr)
	if err != nil {
		return fmt.Errorf("listen: %w", err) // the net error already names the address
	}

	// A nil interface, not a nil *valhallaClient: the handler tests rt == nil.
	var rt router
	if cfg.ValhallaURL != "" {
		rt = newValhallaClient(cfg.ValhallaURL)
	}

	srv := &http.Server{
		Handler:           newHandler(logger, routesWithRouting(logger, pool, db.New(pool), rt)),
		ReadHeaderTimeout: 5 * time.Second, // slowloris
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      serverWriteTimeout, // streaming handlers extend it with http.ResponseController
		IdleTimeout:       60 * time.Second,
		ErrorLog:          slog.NewLogLogger(logger.Handler(), slog.LevelError),
	}

	logger.Info("api listening", "addr", ln.Addr().String(), "log_level", cfg.LogLevel, "log_format", cfg.LogFormat)

	serveErr := make(chan error, 1)
	go func() { serveErr <- srv.Serve(ln) }()

	select {
	case err := <-serveErr:
		return fmt.Errorf("serve: %w", err)
	case <-ctx.Done():
	}

	// Restore default signal handling so a second Ctrl+C kills the process at once.
	stop()
	logger.Info("shutting down")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		_ = srv.Close()
		return fmt.Errorf("shutdown: %w", err)
	}
	// After Shutdown, Serve returns ErrServerClosed: that is the normal end, not a failure.
	if err := <-serveErr; !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("serve: %w", err)
	}

	logger.Info("stopped")
	return nil
}

func newLogger(cfg config, w io.Writer) *slog.Logger {
	opts := &slog.HandlerOptions{Level: cfg.LogLevel}
	if cfg.LogFormat == "json" {
		return slog.New(slog.NewJSONHandler(w, opts))
	}
	return slog.New(slog.NewTextHandler(w, opts))
}

// serverWriteTimeout is the WriteTimeout of the server. The slowest answer (a search with "within") spends
// reachableTimeout + searchTimeout before writing, so the sum has to stay below it (TestTimeoutBudget).
const serverWriteTimeout = 15 * time.Second
