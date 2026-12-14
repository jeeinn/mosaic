package feature_test

import (
	"encoding/json"
	"net/http"
	"testing"

	"mosaic/tests"
)

// TestV15CloneGCEnqueuesJob covers ARCHITECTURE.md §7.3 / V1.5-S4: the endpoint only validates and
// dispatches; filesystem work happens on the Worker. dry_run is used so the test never deletes.
func TestV15CloneGCEnqueuesJob(t *testing.T) {
	client := tests.New(t)
	user := registerUser(t, client, "Reclaimer", "reclaimer@mosaic.dev", "password123")
	scoped := client.WithHeader("X-Organization-ID", user.Bootstrap.DefaultOrganizationID)

	res := scoped.PostJSON("/api/v1/maintenance/clone-gc", map[string]any{
		"retention_hours":  24,
		"keep_per_project": 5,
		"dry_run":          true,
	}).AssertStatus(http.StatusAccepted)

	var out struct {
		Dispatched     bool `json:"dispatched"`
		DryRun         bool `json:"dry_run"`
		RetentionHours int  `json:"retention_hours"`
		KeepPerProject int  `json:"keep_per_project"`
	}
	if err := json.Unmarshal(decodeEnv(t, res.Body).Data, &out); err != nil {
		t.Fatalf("decode clone gc: %v body=%s", err, res.Body)
	}
	if !out.Dispatched || !out.DryRun {
		t.Fatalf("expected dispatched=true dry_run=true, got %+v", out)
	}
	if out.RetentionHours != 24 || out.KeepPerProject != 5 {
		t.Fatalf("params not echoed: %+v", out)
	}
}

// Out-of-range knobs must be clamped instead of rejected (defaults documented in §7.3).
func TestV15CloneGCNormalisesParams(t *testing.T) {
	client := tests.New(t)
	user := registerUser(t, client, "Clamper", "clamper@mosaic.dev", "password123")
	scoped := client.WithHeader("X-Organization-ID", user.Bootstrap.DefaultOrganizationID)

	res := scoped.PostJSON("/api/v1/maintenance/clone-gc", map[string]any{
		"retention_hours":  -10,
		"keep_per_project": 9999,
		"dry_run":          true,
	}).AssertStatus(http.StatusAccepted)

	var out struct {
		RetentionHours int `json:"retention_hours"`
		KeepPerProject int `json:"keep_per_project"`
	}
	if err := json.Unmarshal(decodeEnv(t, res.Body).Data, &out); err != nil {
		t.Fatalf("decode clone gc: %v", err)
	}
	if out.RetentionHours != 168 {
		t.Fatalf("retention_hours = %d, want default 168", out.RetentionHours)
	}
	if out.KeepPerProject != 200 {
		t.Fatalf("keep_per_project = %d, want cap 200", out.KeepPerProject)
	}
}
