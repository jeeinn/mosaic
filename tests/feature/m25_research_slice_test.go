package feature_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"go.laravel.com/db"

	inertiaadapter "mosaic/adapters/inertia"
	"mosaic/services"
	"mosaic/tests"
)

func TestM25ResearchVerticalSliceTamperDetectionAndTelemetry(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()

	// Fresh user registers: zero-config auto-provision creates default Org/WS/Research Project/Team/Agent
	user := registerUser(t, client, "NewUser", "m25@mosaic.dev", "password123")

	// Step 1: User clicks Research scene card -> scene_card_click telemetry written to events
	client.WithHeader(inertiaadapter.HeaderRequestID, "req_m25_click_1").
		PostJSON("/api/v1/events", map[string]any{
			"event_type": "scene_card_click",
			"payload":    map[string]any{"scene_type": "research"},
		}).AssertStatus(http.StatusCreated)

	// Step 2: User submits Research topic (0 prior config!)
	subRes := client.WithHeader(inertiaadapter.HeaderRequestID, "req_m25_submit_1").
		PostJSON("/api/v1/research/missions", map[string]string{
			"topic": "开源 AI Agent 记忆系统技术选型",
		}).AssertStatus(http.StatusAccepted)

	var subData struct {
		MissionRun struct {
			ID string `json:"id"`
		} `json:"mission_run"`
		RunSnapshot struct {
			ConfigSnapshotHash string `json:"config_snapshot_hash"`
		} `json:"run_snapshot"`
	}
	_ = json.Unmarshal(decodeEnv(t, subRes.Body).Data, &subData)
	if len(subData.RunSnapshot.ConfigSnapshotHash) != 64 {
		t.Fatalf("expected 64-hex config_snapshot_hash, got %q", subData.RunSnapshot.ConfigSnapshotHash)
	}

	// Step 3: Inspect MissionRun detail -> Artifact generated + SHA-256 evidence chain verified!
	detailRes := client.GetJSON("/api/v1/mission-runs/" + subData.MissionRun.ID).AssertOK()
	var detail struct {
		MissionRun struct {
			Status string `json:"status"`
		} `json:"mission_run"`
		Integrity struct {
			Verified           bool     `json:"verified"`
			CheckedEntries     int      `json:"checked_entries"`
			CheckedArtifacts   int      `json:"checked_artifacts"`
			ConfigSnapshotHash string   `json:"config_snapshot_hash"`
			HeadChainHash      string   `json:"head_chain_hash"`
			Issues             []string `json:"issues"`
		} `json:"integrity"`
		Artifacts []struct {
			ID            string `json:"id"`
			Name          string `json:"name"`
			StoragePath   string `json:"storage_path"`
			ContentSHA256 string `json:"content_sha256"`
		} `json:"artifacts"`
	}
	_ = json.Unmarshal(decodeEnv(t, detailRes.Body).Data, &detail)

	if detail.MissionRun.Status != "completed" {
		t.Fatalf("expected completed research run, got %q", detail.MissionRun.Status)
	}
	if len(detail.Artifacts) != 1 || detail.Artifacts[0].Name != "research-report.md" {
		t.Fatalf("expected research-report.md artifact, got: %+v", detail.Artifacts)
	}
	if !detail.Integrity.Verified || detail.Integrity.CheckedEntries != 3 || detail.Integrity.CheckedArtifacts != 1 {
		t.Fatalf("expected verified integrity (3 entries: config+exe+artifact, 1 artifact), got: %+v", detail.Integrity)
	}

	art := detail.Artifacts[0]

	// View & Download Artifact -> triggers artifact_view(view) and artifact_view(download) in events
	viewRes := client.WithHeader(inertiaadapter.HeaderRequestID, "req_m25_view_1").
		GetJSON("/api/v1/artifacts/" + art.ID).AssertOK()
	if !strings.Contains(viewRes.Body, "开源 AI Agent 记忆系统技术选型") {
		t.Fatalf("expected research topic in artifact preview: %s", viewRes.Body)
	}

	dlRes := client.WithHeader(inertiaadapter.HeaderRequestID, "req_m25_dl_1").
		Get("/api/v1/artifacts/" + art.ID + "/download").AssertOK()
	if dlRes.Header.Get("X-Content-SHA256") != art.ContentSHA256 || !strings.Contains(dlRes.Header.Get("Content-Disposition"), "research-report.md") {
		t.Fatalf("unexpected download headers: %+v", dlRes.Header)
	}

	// Verify all 3 telemetry events landed in events table (with request_id) and ZERO leaked into audit_logs
	for _, evType := range []string{"scene_card_click", "mission_submit", "artifact_view"} {
		cnt, err := db.SelectOne[int64](ctx,
			`SELECT COUNT(*) FROM events WHERE organization_id = ? AND event_type = ? AND request_id <> ''`,
			user.Bootstrap.DefaultOrganizationID, evType)
		if err != nil || cnt == 0 {
			t.Fatalf("expected event %q in events table with request_id, got %d (err=%v)", evType, cnt, err)
		}
		audCnt, err := db.SelectOne[int64](ctx,
			`SELECT COUNT(*) FROM audit_logs WHERE organization_id = ? AND action = ?`,
			user.Bootstrap.DefaultOrganizationID, evType)
		if err != nil || audCnt != 0 {
			t.Fatalf("telemetry event %q must NOT pollute audit_logs, found %d", evType, audCnt)
		}
	}

	// Append-Only triggers forbid UPDATE and DELETE on run_snapshots and evidence_ledger
	for _, tbl := range []string{"run_snapshots", "evidence_ledger"} {
		if _, err := db.Exec(ctx, "UPDATE "+tbl+" SET organization_id = organization_id"); err == nil || !strings.Contains(err.Error(), "append_only_violation") {
			t.Fatalf("expected append_only_violation on UPDATE %s, got %v", tbl, err)
		}
		if _, err := db.Exec(ctx, "DELETE FROM "+tbl); err == nil || !strings.Contains(err.Error(), "append_only_violation") {
			t.Fatalf("expected append_only_violation on DELETE %s, got %v", tbl, err)
		}
	}

	// Tamper detection: modify the artifact file on disk and assert /integrity detects it!
	if _, _, err := services.From(ctx).Storage.Put(ctx, art.StoragePath, strings.NewReader("# TAMPERED REPORT")); err != nil {
		t.Fatalf("overwrite artifact file: %v", err)
	}
	tamperRes := client.GetJSON("/api/v1/mission-runs/" + subData.MissionRun.ID + "/integrity").AssertOK()
	var tamperReport struct {
		Verified bool     `json:"verified"`
		Issues   []string `json:"issues"`
	}
	_ = json.Unmarshal(decodeEnv(t, tamperRes.Body).Data, &tamperReport)
	if tamperReport.Verified || len(tamperReport.Issues) == 0 || !strings.Contains(strings.Join(tamperReport.Issues, ";"), "tampered") {
		t.Fatalf("expected tamper detection to fail verification, got: %+v", tamperReport)
	}

	// Cross-tenant isolation on Artifact preview & download (AC-01 + AC-11)
	client.PostJSON("/api/v1/auth/logout", nil).AssertOK()
	registerUser(t, client, "Intruder", "intruder-m25@mosaic.dev", "password123")
	client.GetJSON("/api/v1/artifacts/" + art.ID).AssertStatus(http.StatusNotFound)
	client.Get("/api/v1/artifacts/" + art.ID + "/download").AssertStatus(http.StatusNotFound)
	client.WithHeader(inertiaadapter.HeaderOrganizationID, user.Bootstrap.DefaultOrganizationID).
		Get("/api/v1/artifacts/" + art.ID + "/download").AssertStatus(http.StatusForbidden)
}
