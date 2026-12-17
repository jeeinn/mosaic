package tests

import (
	"context"
	"os"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"

	"mosaic/bootstrap"
)

// CountTableTriggers counts user-defined triggers bound to table across SQLite and PostgreSQL.
func CountTableTriggers(ctx context.Context, table string) (int64, error) {
	if db.From(ctx).Dialect() == db.Postgres {
		return db.SelectOne[int64](ctx,
			`SELECT COUNT(*) FROM pg_trigger t JOIN pg_class c ON c.oid = t.tgrelid WHERE NOT t.tgisinternal AND c.relname = ?`,
			table)
	}
	return db.SelectOne[int64](ctx, `SELECT COUNT(*) FROM sqlite_master WHERE type = 'trigger' AND tbl_name = ?`, table)
}

func New(t testing.TB, with ...laraveltest.Option) *laraveltest.Client {
	dbURL := os.Getenv("MOSAIC_TEST_DATABASE_URL")
	if dbURL == "" {
		dbURL = "sqlite::memory:"
	}

	sessionDriver := os.Getenv("MOSAIC_TEST_SESSION_DRIVER")
	if sessionDriver == "" {
		sessionDriver = "memory"
	}
	workflowStore := os.Getenv("MOSAIC_TEST_WORKFLOW_STORE")
	if workflowStore == "" {
		workflowStore = "memory"
	}
	dbMaxConn := "1"
	if strings.HasPrefix(dbURL, "postgres") {
		dbMaxConn = "4"
	}
	if v := os.Getenv("MOSAIC_TEST_DB_MAX_CONNECTIONS"); v != "" {
		dbMaxConn = v
	}

	with = append([]laraveltest.Option{
		laraveltest.Env(map[string]string{
			"APP_ENV":              "testing",
			"APP_DEBUG":            "true",
			"ARTIFACT_STORAGE_DIR": t.TempDir(),
			"DATABASE_URL":         dbURL,
			"DB_MAX_CONNECTIONS":   dbMaxConn,
			"BCRYPT_ROUNDS":        "4",
			"BROADCAST_CONNECTION": "discard",
			"CACHE_STORE":          "memory",
			"FEATURE_STORE":        "memory",
			"INERTIA_SSR":          "false",
			"MAIL_MAILER":          "log",
			"OTEL_SDK_DISABLED":    "true",
			"QUEUE_CONNECTION":     "sync",
			"SEARCH_ENGINE":        "database",
			"SESSION_DRIVER":       sessionDriver,
			"SMS_SENDER":           "log",
			"WORKFLOW_STORE":       workflowStore,
		}),
		laraveltest.RefreshDatabase,
	}, with...)

	return laraveltest.New(t, bootstrap.Options(), with...)
}
