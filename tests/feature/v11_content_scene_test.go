package feature_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"mosaic/tests"
)

// TestV11ContentSceneAC12b verifies PRD.md AC-12b:
// Content card -> 5 agents (planning/research/writing/editing/review) -> approval -> article.md
// with title options, body, and citations.
func TestV11ContentSceneAC12b(t *testing.T) {
	client := tests.New(t)
	registerUser(t, client, "ContentUser", "content@mosaic.dev", "password123")

	client.PostJSON("/api/v1/content/team-missions", map[string]string{"topic": "  "}).AssertStatus(http.StatusBadRequest)

	client.PostJSON("/api/v1/events", map[string]any{
		"event_type": "mission_intent",
		"payload":    map[string]any{"scene_type": "content"},
	}).AssertStatus(http.StatusCreated)

	topic := "AI 编程工具的发展"
	subRes := client.PostJSON("/api/v1/content/team-missions", map[string]string{
		"topic": topic,
	}).AssertStatus(http.StatusAccepted)
	var subOut struct {
		MissionRun struct {
			ID string `json:"id"`
		} `json:"mission_run"`
	}
	_ = json.Unmarshal(decodeEnv(t, subRes.Body).Data, &subOut)
	if subOut.MissionRun.ID == "" {
		t.Fatalf("content submit missing run id: %s", subRes.Body)
	}

	pausedRes := client.GetJSON("/api/v1/mission-runs/" + subOut.MissionRun.ID).AssertOK()
	var paused struct {
		MissionRun struct {
			Status string `json:"status"`
		} `json:"mission_run"`
		WorkItems []struct {
			StageName string `json:"stage_name"`
			Step      string `json:"step"`
		} `json:"work_items"`
		Executions []struct {
			AgentVersionID string `json:"agent_version_id"`
		} `json:"executions"`
		Approvals []struct {
			ID     string `json:"id"`
			Status string `json:"status"`
		} `json:"approvals"`
		Integrity struct {
			Verified bool     `json:"verified"`
			Issues   []string `json:"issues"`
		} `json:"integrity"`
		Artifacts []struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"artifacts"`
	}
	_ = json.Unmarshal(decodeEnv(t, pausedRes.Body).Data, &paused)
	if paused.MissionRun.Status != "waiting_approval" {
		t.Fatalf("content run status %q", paused.MissionRun.Status)
	}
	stages := map[string]bool{}
	for _, wi := range paused.WorkItems {
		stages[wi.StageName] = true
	}
	for _, name := range []string{"team"} {
		if !stages[name] {
			t.Fatalf("missing stage %s in %+v", name, paused.WorkItems)
		}
	}
	steps := map[string]bool{}
	for _, wi := range paused.WorkItems {
		steps[wi.Step] = true
	}
	for _, step := range []string{"dispatch", "advice", "ruling", "execute"} {
		if !steps[step] {
			t.Fatalf("missing team step %s in %+v", step, paused.WorkItems)
		}
	}
	if stages["analysis"] || stages["report"] {
		t.Fatalf("content run reused research stages: %+v", paused.WorkItems)
	}
	agents := map[string]bool{}
	for _, ex := range paused.Executions {
		agents[ex.AgentVersionID] = true
	}
	if len(agents) != 5 || len(paused.Approvals) != 1 || paused.Approvals[0].Status != "pending" {
		t.Fatalf("expected 5 agents and 1 pending approval, agents=%d approvals=%+v", len(agents), paused.Approvals)
	}
	if len(paused.Artifacts) != 1 {
		t.Fatalf("expected 1 artifact, got %+v", paused.Artifacts)
	}
	assertArtifactNameShape(t, paused.Artifacts[0].Name, "report")
	if !paused.Integrity.Verified {
		t.Fatalf("waiting_approval should not look tampered before FinalizeRun seals artifacts: %v", paused.Integrity.Issues)
	}

	client.PostJSON("/api/v1/approvals/"+paused.Approvals[0].ID+"/decide", map[string]string{
		"decision": "approved",
	}).AssertOK()

	finalRes := client.GetJSON("/api/v1/mission-runs/" + subOut.MissionRun.ID).AssertOK()
	var final struct {
		MissionRun struct {
			Status string `json:"status"`
		} `json:"mission_run"`
		Integrity struct {
			Verified         bool `json:"verified"`
			CheckedEntries   int  `json:"checked_entries"`
			CheckedArtifacts int  `json:"checked_artifacts"`
		} `json:"integrity"`
	}
	_ = json.Unmarshal(decodeEnv(t, finalRes.Body).Data, &final)
	if final.MissionRun.Status != "completed" || !final.Integrity.Verified || final.Integrity.CheckedArtifacts != 1 {
		t.Fatalf("content completion/integrity: %+v status=%s", final.Integrity, final.MissionRun.Status)
	}

	body := client.Get("/api/v1/artifacts/" + paused.Artifacts[0].ID + "/download").AssertOK().Body
	for _, want := range []string{topic, "标题备选", "引用"} {
		if !strings.Contains(body, want) {
			t.Fatalf("article.md missing %q", want)
		}
	}
	if strings.Contains(body, "Upstream Team Outputs") {
		t.Fatalf("article.md embedded upstream prompts")
	}
}
