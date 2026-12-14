package tests

import (
	"os"
	"strings"
	"testing"

	"go.laravel.com/laraveltest"

	"mosaic/bootstrap"
)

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
