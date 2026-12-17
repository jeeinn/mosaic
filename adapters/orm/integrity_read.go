package orm

import (
	"context"
	"net/url"
	"strings"

	"go.laravel.com/config"
	"go.laravel.com/db"
)

// IntegrityReadConnection is the named read-only database connection used by
// background integrity inspection sweeps (ARCHITECTURE.md §7.2).
const IntegrityReadConnection = "integrity_read"

// ConfigureIntegrityReadConnection registers the dedicated read-only connection
// derived from the application's default DATABASE_URL. It is wired through
// laravel.Options.Configure in bootstrap/app.go.
//
// The connection is intentionally not registered in the testing environment or
// for in-memory SQLite: RefreshDatabase wraps each test in a transaction on the
// default connection, which a separate pool could not observe. Those cases fall
// back to the shared default connection via IntegrityReadContext.
func ConfigureIntegrityReadConnection(cfg *config.Config, _ *config.Env) {
	if cfg == nil || cfg.App.Env == config.Testing {
		return
	}
	maxConns := cfg.Database.MaxConnections
	if maxConns <= 0 {
		maxConns = 10
	}
	conn, ok := BuildIntegrityReadConnection(cfg.Database.URL, maxConns)
	if !ok {
		return
	}
	if cfg.Database.Connections == nil {
		cfg.Database.Connections = map[string]config.Connection{}
	}
	cfg.Database.Connections[IntegrityReadConnection] = conn
}

// BuildIntegrityReadConnection derives a read-only connection config for the
// supported backends. SQLite opens the file with mode=ro; PostgreSQL opens a
// separate pool whose connections run with default_transaction_read_only=on.
// Empty, in-memory SQLite, and unsupported URLs return ok=false (caller falls
// back to the default connection).
func BuildIntegrityReadConnection(rawURL string, maxConns int) (config.Connection, bool) {
	trimmed := strings.TrimSpace(rawURL)
	if trimmed == "" || maxConns <= 0 {
		return config.Connection{}, false
	}
	lower := strings.ToLower(trimmed)

	switch {
	case strings.HasPrefix(lower, "sqlite:"):
		if strings.Contains(lower, ":memory:") || strings.Contains(lower, "mode=memory") {
			return config.Connection{}, false
		}
		rest := trimmed[len("sqlite:"):]
		path, query, _ := strings.Cut(rest, "?")
		params, err := url.ParseQuery(query)
		if err != nil {
			return config.Connection{}, false
		}
		// The framework's SQLite driver uses a plain filename DSN, so SQLite's
		// URI mode=ro parameter would be ignored; _query_only is consumed by the
		// underlying driver and enforces read-only on every pooled connection.
		params.Set("_query_only", "1")
		roURL := "sqlite:" + path + "?" + params.Encode()
		return config.Connection{
			URL:            roURL,
			MaxConnections: 1,
			Init:           []string{"PRAGMA query_only = ON"},
		}, true

	case strings.HasPrefix(lower, "postgres://"), strings.HasPrefix(lower, "postgresql://"):
		return config.Connection{
			URL:            trimmed,
			MaxConnections: maxConns,
			Init:           []string{"SET default_transaction_read_only = on"},
		}, true

	default:
		return config.Connection{}, false
	}
}

// IntegrityReadContext returns ctx bound to the dedicated read-only database
// connection when it is configured, otherwise ctx unchanged (testing / memory
// fallback).
func IntegrityReadContext(ctx context.Context) context.Context {
	cfg := config.From(ctx)
	if cfg == nil {
		return ctx
	}
	if _, ok := cfg.Database.Connections[IntegrityReadConnection]; !ok {
		return ctx
	}
	return db.Connection(ctx, IntegrityReadConnection)
}
