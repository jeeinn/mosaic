package feature_test

import (
	"os"
	"testing"

	"go.laravel.com/laraveltest"

	"mosaic/bootstrap"
)

// TestSessionDatabaseDriverSmoke covers audit P0-1: register/login must work with
// SESSION_DRIVER=database (not only memory). On PostgreSQL this requires sessions.user_id TEXT.
func TestSessionDatabaseDriverSmoke(t *testing.T) {
	dbURL := os.Getenv("MOSAIC_TEST_DATABASE_URL")
	if dbURL == "" {
		dbURL = "sqlite::memory:"
	}
	client := laraveltest.New(t, bootstrap.Options(), laraveltest.Env(map[string]string{
		"APP_ENV":              "testing",
		"APP_DEBUG":            "true",
		"ARTIFACT_STORAGE_DIR": t.TempDir(),
		"DATABASE_URL":         dbURL,
		"DB_MAX_CONNECTIONS":   "4",
		"BCRYPT_ROUNDS":        "4",
		"BROADCAST_CONNECTION": "discard",
		"CACHE_STORE":          "memory",
		"FEATURE_STORE":        "memory",
		"INERTIA_SSR":          "false",
		"MAIL_MAILER":          "log",
		"OTEL_SDK_DISABLED":    "true",
		"QUEUE_CONNECTION":     "sync",
		"SEARCH_ENGINE":        "database",
		"SESSION_DRIVER":       "database",
		"SMS_SENDER":           "log",
		"WORKFLOW_STORE":       "memory",
	}), laraveltest.RefreshDatabase)

	client.PostJSON("/api/v1/auth/register", map[string]string{
		"name":                  "SessionDB",
		"email":                 "session-db@mosaic.dev",
		"password":              "password123",
		"password_confirmation": "password123",
	}).AssertSuccessful()
	client.GetJSON("/api/v1/auth/me").AssertOK()
}
