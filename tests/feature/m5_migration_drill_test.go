package feature_test

import (
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"go.laravel.com/laraveltest"

	"mosaic/bootstrap"
	"mosaic/domain/tenancy"
	"mosaic/services"
)

// TestM5SQLiteToPostgresMigrationDrill executes a live SQLite -> PostgreSQL migration drill
// (ARCHITECTURE.md §6.4 & ROADMAP.md M5) when MOSAIC_PG_DRILL_DSN is set.
func TestM5SQLiteToPostgresMigrationDrill(t *testing.T) {
	pgDSN := os.Getenv("MOSAIC_PG_DRILL_DSN")
	if pgDSN == "" {
		t.Skip("set MOSAIC_PG_DRILL_DSN to run live SQLite -> PostgreSQL migration drill")
	}

	tmpDir := t.TempDir()
	sqliteFile := filepath.Join(tmpDir, "source.sqlite")
	artifactDir := filepath.Join(tmpDir, "artifacts")

	// 1. Boot Mosaic on real file-backed SQLite, run full Demo A (5 Agents + Approval + Artifact + Evidence Ledger)
	sqliteClient := laraveltest.New(t, bootstrap.Options(), laraveltest.Env(map[string]string{
		"APP_ENV":              "testing",
		"APP_DEBUG":            "true",
		"ARTIFACT_STORAGE_DIR": artifactDir,
		"DATABASE_URL":         "sqlite:" + filepath.ToSlash(sqliteFile),
		"DB_MAX_CONNECTIONS":   "1",
		"BCRYPT_ROUNDS":        "4",
		"BROADCAST_CONNECTION": "discard",
		"CACHE_STORE":          "memory",
		"INERTIA_SSR":          "false",
		"OTEL_SDK_DISABLED":    "true",
		"QUEUE_CONNECTION":     "sync",
		"SESSION_DRIVER":       "memory",
		"WORKFLOW_STORE":       "memory",
	}))
	sqliteClient.Command("migrate").AssertSuccessful()

	user := registerUser(t, sqliteClient, "DrillUser", "drill@mosaic.dev", "password123")
	subRes := sqliteClient.PostJSON("/api/v1/research/team-missions", map[string]string{
		"topic": "SQLite to PostgreSQL migration drill verification",
	}).AssertStatus(http.StatusAccepted)
	var subOut struct {
		MissionRun struct {
			ID string `json:"id"`
		} `json:"mission_run"`
	}
	_ = json.Unmarshal(decodeEnv(t, subRes.Body).Data, &subOut)

	// Approve final Human Gate on SQLite so full 8-node chain is sealed
	aprListRes := sqliteClient.GetJSON("/api/v1/approvals").AssertOK()
	var aprs struct {
		Items []struct {
			ID string `json:"id"`
		} `json:"items"`
	}
	_ = json.Unmarshal(decodeEnv(t, aprListRes.Body).Data, &aprs)
	if len(aprs.Items) != 1 {
		t.Fatalf("expected 1 pending approval before migration, got %d", len(aprs.Items))
	}
	sqliteClient.PostJSON("/api/v1/approvals/"+aprs.Items[0].ID+"/decide", map[string]string{
		"decision": "approved",
		"note":     "Approved prior to PG cutover",
	}).AssertOK()

	// 2. Boot Mosaic on target PostgreSQL and apply fresh Schema Migrations
	pgClient := laraveltest.New(t, bootstrap.Options(), laraveltest.Env(map[string]string{
		"APP_ENV":              "testing",
		"APP_DEBUG":            "true",
		"ARTIFACT_STORAGE_DIR": artifactDir,
		"DATABASE_URL":         pgDSN,
		"DB_MAX_CONNECTIONS":   "5",
		"BCRYPT_ROUNDS":        "4",
		"BROADCAST_CONNECTION": "discard",
		"CACHE_STORE":          "memory",
		"INERTIA_SSR":          "false",
		"OTEL_SDK_DISABLED":    "true",
		"QUEUE_CONNECTION":     "sync",
		"SESSION_DRIVER":       "memory",
		"WORKFLOW_STORE":       "memory",
	}))
	pgClient.Command("migrate").AssertSuccessful()

	// 3. Run the real SQLite -> PostgreSQL migration CLI tool
	repoRoot, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatalf("resolve repo root: %v", err)
	}
	cmd := exec.Command("go", "run", "./scripts/migrate-sqlite-to-pg", "--sqlite", sqliteFile, "--pg", pgDSN)
	cmd.Dir = repoRoot
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("SQLite -> PG migration tool failed: %v\noutput:\n%s", err, string(out))
	}
	t.Logf("Migration tool output:\n%s", string(out))

	// 4. Verify SHA-256 integrity chain & Artifact file hashes directly against PostgreSQL!
	tc := tenancy.TenantContext{
		OrganizationID: user.Bootstrap.DefaultOrganizationID,
		WorkspaceID:    user.Bootstrap.DefaultWorkspaceID,
		UserID:         user.User.ID,
		Role:           tenancy.RoleOwner,
	}
	report, err := services.From(pgClient.Context()).Mission.VerifyRunIntegrity(pgClient.Context(), tc, subOut.MissionRun.ID)
	if err != nil {
		t.Fatalf("VerifyRunIntegrity on PostgreSQL failed: %v", err)
	}
	if !report.Verified || report.CheckedEntries != 10 || report.CheckedArtifacts != 1 {
		t.Fatalf("post-migration integrity verification on PostgreSQL failed: %+v", report)
	}
}
