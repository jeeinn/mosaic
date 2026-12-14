package feature_test

import (
	"encoding/json"
	"net/http"
	"testing"

	"mosaic/tests"
)

type integrityCheckBody struct {
	CheckID   string `json:"check_id"`
	Status    string `json:"status"`
	Checked   int    `json:"checked_runs"`
	Verified  int    `json:"verified_runs"`
	Tampered  int    `json:"tampered_runs"`
	Cursor    string `json:"scan_cursor"`
	MaxDurMS  int    `json:"max_duration_ms"`
	BatchSize int    `json:"batch_size"`
}

func terminal(status string) bool {
	switch status {
	case "completed", "tampered", "failed", "aborted":
		return true
	}
	return false
}

// TestV15IntegrityInspectionEnqueuesJob covers audit P1-7 / V1.5-S3: the API must only accept,
// persist a queued row and dispatch a Job — never scan inside the request.
func TestV15IntegrityInspectionEnqueuesJob(t *testing.T) {
	client := tests.New(t)
	user := registerUser(t, client, "Inspector", "inspector@mosaic.dev", "password123")
	scoped := client.WithHeader("X-Organization-ID", user.Bootstrap.DefaultOrganizationID)

	// One completed run so the sweep actually verifies a hash chain.
	sub := scoped.PostJSON("/api/v1/quick-ask", map[string]any{
		"prompt":       "完整性问题样本：验证证据链",
		"entry_source": "quick_ask",
	}).AssertStatus(http.StatusAccepted)
	var submitted struct {
		MissionRun struct {
			ID string `json:"id"`
		} `json:"mission_run"`
	}
	if err := json.Unmarshal(decodeEnv(t, sub.Body).Data, &submitted); err != nil {
		t.Fatalf("decode quick ask: %v body=%s", err, sub.Body)
	}

	res := scoped.PostJSON("/api/v1/integrity-checks", map[string]any{"batch_size": 25, "sleep_ms": 50}).
		AssertStatus(http.StatusAccepted)
	var created integrityCheckBody
	if err := json.Unmarshal(decodeEnv(t, res.Body).Data, &created); err != nil {
		t.Fatalf("decode created check: %v body=%s", err, res.Body)
	}
	if created.CheckID == "" {
		t.Fatalf("202 must return check_id: %s", res.Body)
	}

	// The sync test queue runs the Job inline, so polling already sees a terminal row.
	got := scoped.GetJSON("/api/v1/integrity-checks/" + created.CheckID).AssertOK()
	var check integrityCheckBody
	if err := json.Unmarshal(decodeEnv(t, got.Body).Data, &check); err != nil {
		t.Fatalf("decode check: %v body=%s", err, got.Body)
	}
	if !terminal(check.Status) {
		t.Fatalf("status = %s, want terminal", check.Status)
	}
	if check.Checked < 1 {
		t.Fatalf("checked_runs = %d, want >= 1 (sweep must have run): %s", check.Checked, got.Body)
	}
	if check.Checked != check.Verified+check.Tampered {
		t.Fatalf("counters inconsistent: checked=%d verified=%d tampered=%d", check.Checked, check.Verified, check.Tampered)
	}
}

// TestV15IntegrityInspectionAbortsAtMaxDuration covers the wall-clock budget: with a 1ms cap the
// sweep must stop with status=aborted and still persist what it managed to check.
func TestV15IntegrityInspectionAbortsAtMaxDuration(t *testing.T) {
	client := tests.New(t)
	user := registerUser(t, client, "Aborter", "aborter@mosaic.dev", "password123")
	scoped := client.WithHeader("X-Organization-ID", user.Bootstrap.DefaultOrganizationID)

	scoped.PostJSON("/api/v1/quick-ask", map[string]any{
		"prompt":       "超时样本 A",
		"entry_source": "quick_ask",
	}).AssertStatus(http.StatusAccepted)
	scoped.PostJSON("/api/v1/quick-ask", map[string]any{
		"prompt":       "超时样本 B",
		"entry_source": "quick_ask",
	}).AssertStatus(http.StatusAccepted)

	res := scoped.PostJSON("/api/v1/integrity-checks", map[string]any{
		"batch_size":      1,
		"sleep_ms":        1,
		"max_duration_ms": 1,
	}).AssertStatus(http.StatusAccepted)
	var created integrityCheckBody
	if err := json.Unmarshal(decodeEnv(t, res.Body).Data, &created); err != nil {
		t.Fatalf("decode created check: %v body=%s", err, res.Body)
	}

	got := scoped.GetJSON("/api/v1/integrity-checks/" + created.CheckID).AssertOK()
	var check integrityCheckBody
	if err := json.Unmarshal(decodeEnv(t, got.Body).Data, &check); err != nil {
		t.Fatalf("decode check: %v body=%s", err, got.Body)
	}
	if check.Status != "aborted" {
		t.Fatalf("status = %s, want aborted (max_duration_ms reached): %s", check.Status, got.Body)
	}
	if check.MaxDurMS != 1 {
		t.Fatalf("max_duration_ms = %d, want 1", check.MaxDurMS)
	}
	// A budget this small may abort before the first batch, so only consistency is guaranteed.
	if check.Checked != check.Verified+check.Tampered {
		t.Fatalf("aborted sweep counters inconsistent: checked=%d verified=%d tampered=%d", check.Checked, check.Verified, check.Tampered)
	}
}

// TestV15IntegrityInspectionUnknownCheck ensures polling a foreign/unknown id is a 404, not a leak.
func TestV15IntegrityInspectionUnknownCheck(t *testing.T) {
	client := tests.New(t)
	user := registerUser(t, client, "Poller", "poller@mosaic.dev", "password123")
	scoped := client.WithHeader("X-Organization-ID", user.Bootstrap.DefaultOrganizationID)

	scoped.GetJSON("/api/v1/integrity-checks/chk_does_not_exist").AssertNotFound()
}
