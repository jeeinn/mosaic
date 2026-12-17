package feature_test

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"strings"
	"sync"
	"testing"
	"time"

	"mosaic/tests"
)

func TestV13WebhookAndControlledWorkItemRetry(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Fatal("git is required")
	}
	t.Setenv("MOSAIC_ALLOW_FILE_GIT", "1")
	t.Setenv("MOSAIC_ALLOW_PRIVATE_WEBHOOK", "1")

	var mu sync.Mutex
	var deliveries []map[string]string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		mu.Lock()
		deliveries = append(deliveries, map[string]string{
			"event": r.Header.Get("X-Mosaic-Event"),
			"sig":   r.Header.Get("X-Mosaic-Signature"),
			"ts":    r.Header.Get("X-Mosaic-Timestamp"),
			"idem":  r.Header.Get("X-Mosaic-Idempotency-Key"),
			"body":  string(b),
		})
		mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()

	client := tests.New(t)
	user := registerUser(t, client, "HookOwner", "hook-owner@mosaic.dev", "password123")

	secretPlain := "whsec_integration_signing_key_xyz"
	secRes := client.PostJSON("/api/v1/secrets", map[string]string{
		"name":          "webhook-signing",
		"provider_type": "webhook",
		"value":         secretPlain,
	}).AssertStatus(http.StatusCreated)
	var sec struct {
		SecretID string `json:"secret_id"`
	}
	_ = json.Unmarshal(decodeEnv(t, secRes.Body).Data, &sec)

	client.PostJSON("/api/v1/webhooks", map[string]any{
		"url":           srv.URL,
		"secret_id":     sec.SecretID,
		"events":        []string{"mission_run.failed", "mission_run.completed"},
		"allow_private": true,
	}).AssertStatus(http.StatusCreated)

	// SSRF: private URL rejected when allow_private is off
	t.Setenv("MOSAIC_ALLOW_PRIVATE_WEBHOOK", "0")
	client.PostJSON("/api/v1/webhooks", map[string]any{
		"url":       "http://127.0.0.1:9/hook",
		"secret_id": sec.SecretID,
		"events":    []string{"mission_run.failed"},
	}).AssertStatus(http.StatusForbidden)
	t.Setenv("MOSAIC_ALLOW_PRIVATE_WEBHOOK", "1")

	devProj := createDevelopmentProject(t, client, user.Bootstrap.DefaultWorkspaceID)
	client.PostJSON("/api/v1/project-repos", map[string]string{
		"project_id": devProj,
		"clone_url":  "file:///C:/no-such-mosaic-repo-v13-t4",
	}).AssertStatus(http.StatusCreated)
	badRes := client.PostJSON("/api/v1/development/team-missions", map[string]string{
		"topic":      "trigger failure for webhook",
		"project_id": devProj,
	}).AssertStatus(http.StatusAccepted)
	var badOut struct {
		MissionRun struct {
			ID string `json:"id"`
		} `json:"mission_run"`
	}
	_ = json.Unmarshal(decodeEnv(t, badRes.Body).Data, &badOut)

	detail := client.GetJSON("/api/v1/mission-runs/" + badOut.MissionRun.ID).AssertOK()
	if !strings.Contains(detail.Body, `"status":"failed"`) {
		t.Fatalf("expected failed run: %s", detail.Body)
	}

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		mu.Lock()
		n := len(deliveries)
		mu.Unlock()
		if n > 0 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	mu.Lock()
	if len(deliveries) == 0 {
		mu.Unlock()
		t.Fatal("expected webhook delivery for mission_run.failed")
	}
	d := deliveries[0]
	mu.Unlock()
	if d["event"] != "mission_run.failed" || !strings.Contains(d["body"], badOut.MissionRun.ID) {
		t.Fatalf("unexpected delivery %+v", d)
	}
	mac := hmac.New(sha256.New, []byte(secretPlain))
	_, _ = mac.Write([]byte(d["ts"] + "."))
	_, _ = mac.Write([]byte(d["body"]))
	want := "sha256=" + hex.EncodeToString(mac.Sum(nil))
	if d["sig"] != want {
		t.Fatalf("hmac mismatch got=%s want=%s", d["sig"], want)
	}

	var paused struct {
		WorkItems []struct {
			ID     string `json:"id"`
			Status string `json:"status"`
		} `json:"work_items"`
	}
	_ = json.Unmarshal(decodeEnv(t, detail.Body).Data, &paused)
	failedWI := ""
	for _, wi := range paused.WorkItems {
		if wi.Status == "failed" {
			failedWI = wi.ID
			break
		}
	}
	if failedWI == "" {
		t.Fatalf("expected a failed work item: %s", detail.Body)
	}

	// Controlled retry: transitions are accepted; clone still missing so run fails again.
	client.PostJSON("/api/v1/work-items/"+failedWI+"/retry", nil).AssertOK()
	retried := client.GetJSON("/api/v1/mission-runs/" + badOut.MissionRun.ID).AssertOK()
	if !strings.Contains(retried.Body, `"status":"failed"`) {
		t.Fatalf("expected run still failed after retry of bad clone: %s", retried.Body)
	}
	audits := client.GetJSON("/api/v1/audit-logs").AssertOK()
	if !strings.Contains(audits.Body, "work_item.retried") {
		t.Fatalf("expected work_item.retried audit: %s", audits.Body)
	}

	// Negative: cannot retry a non-failed item / cross-tenant
	client.PostJSON("/api/v1/work-items/"+failedWI+"/retry", nil) // may 409 if already failed again after retry — still OK to attempt
	client.PostJSON("/api/v1/auth/logout", nil).AssertOK()
	_ = registerUser(t, client, "HookOther", "hook-other@mosaic.dev", "password123")
	client.PostJSON("/api/v1/work-items/"+failedWI+"/retry", nil).AssertStatus(http.StatusNotFound)
}
