package feature_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"mosaic/tests"
)

// TestM5DemoAFull5AgentResearchTeamE2E verifies PRD.md Demo A Stage 2 & AC-12a:
// Zero-config new user -> Research scene card -> 5-Agent Team (Planner, Researcher, Analyst, Writer, Reviewer)
// -> Human Approval pause -> Approve (waiting_approval -> completed) -> Markdown Artifact download -> SHA-256 chain & sweep verified.
func TestM5DemoAFull5AgentResearchTeamE2E(t *testing.T) {
	client := tests.New(t)

	// 1. Brand-new user registers with zero manual setup
	registerUser(t, client, "DemoUser", "demo-a@mosaic.dev", "password123")

	// 2. Click Research scene card (telemetry)
	client.PostJSON("/api/v1/events", map[string]any{
		"event_type": "mission_intent",
		"payload":    map[string]any{"scene_type": "research"},
	}).AssertStatus(http.StatusCreated)

	// 3. Launch full 5-Agent Research Team Mission (zero prior Team/Agent/Workflow configuration!)
	subRes := client.PostJSON("/api/v1/research/team-missions", map[string]string{
		"topic": "主流开源 AI Agent 记忆系统架构对比与选型",
	}).AssertStatus(http.StatusAccepted)
	var subOut struct {
		MissionRun struct {
			ID string `json:"id"`
		} `json:"mission_run"`
		WorkflowID string `json:"workflow_id"`
	}
	_ = json.Unmarshal(decodeEnv(t, subRes.Body).Data, &subOut)
	if subOut.MissionRun.ID == "" || subOut.WorkflowID == "" {
		t.Fatalf("unexpected Demo A submit response: %s", subRes.Body)
	}

	// 4. Verify all 5 agents completed and run paused at waiting_approval
	pausedRes := client.GetJSON("/api/v1/mission-runs/" + subOut.MissionRun.ID).AssertOK()
	var pausedDetail struct {
		MissionRun struct {
			Status string `json:"status"`
		} `json:"mission_run"`
		WorkItems []struct {
			StageName string `json:"stage_name"`
			Status    string `json:"status"`
		} `json:"work_items"`
		Executions []struct {
			Status         string `json:"status"`
			AgentVersionID string `json:"agent_version_id"`
		} `json:"executions"`
		Approvals []struct {
			ID     string `json:"id"`
			Status string `json:"status"`
		} `json:"approvals"`
		Artifacts []struct {
			ID            string `json:"id"`
			Name          string `json:"name"`
			ContentSHA256 string `json:"content_sha256"`
		} `json:"artifacts"`
	}
	_ = json.Unmarshal(decodeEnv(t, pausedRes.Body).Data, &pausedDetail)

	if pausedDetail.MissionRun.Status != "waiting_approval" {
		t.Fatalf("Demo A expected waiting_approval, got %q", pausedDetail.MissionRun.Status)
	}
	if len(pausedDetail.WorkItems) != 5 || len(pausedDetail.Executions) != 5 {
		t.Fatalf("Demo A expected 5 work items & 5 executions (Planner/Researcher/Analyst/Writer/Reviewer), got wi=%d exe=%d",
			len(pausedDetail.WorkItems), len(pausedDetail.Executions))
	}
	distinctAgents := map[string]bool{}
	for _, ex := range pausedDetail.Executions {
		distinctAgents[ex.AgentVersionID] = true
	}
	if len(distinctAgents) != 5 {
		t.Fatalf("Demo A expected 5 distinct AgentVersions, got %d", len(distinctAgents))
	}
	if len(pausedDetail.Approvals) != 1 || pausedDetail.Approvals[0].Status != "pending" {
		t.Fatalf("Demo A expected 1 pending human approval, got: %+v", pausedDetail.Approvals)
	}
	if len(pausedDetail.Artifacts) != 1 || pausedDetail.Artifacts[0].Name != "research-report.md" {
		t.Fatalf("Demo A expected research-report.md artifact, got: %+v", pausedDetail.Artifacts)
	}

	// 5. Human approves final gate -> waiting_approval -> completed!
	client.PostJSON("/api/v1/approvals/"+pausedDetail.Approvals[0].ID+"/decide", map[string]string{
		"decision": "approved",
		"note":     "Demo A report approved",
	}).AssertOK()

	// 6. Verify completed run, 8-node SHA-256 evidence chain (config + 5 executions + 1 approval + 1 artifact), and downloadable Artifact
	finalRes := client.GetJSON("/api/v1/mission-runs/" + subOut.MissionRun.ID).AssertOK()
	var finalDetail struct {
		Mission struct {
			Status string `json:"status"`
		} `json:"mission"`
		MissionRun struct {
			Status string `json:"status"`
		} `json:"mission_run"`
		Integrity struct {
			Verified         bool     `json:"verified"`
			CheckedEntries   int      `json:"checked_entries"`
			CheckedArtifacts int      `json:"checked_artifacts"`
			Issues           []string `json:"issues"`
		} `json:"integrity"`
	}
	_ = json.Unmarshal(decodeEnv(t, finalRes.Body).Data, &finalDetail)
	if finalDetail.Mission.Status != "completed" || finalDetail.MissionRun.Status != "completed" {
		t.Fatalf("Demo A expected completed, got mission=%s run=%s", finalDetail.Mission.Status, finalDetail.MissionRun.Status)
	}
	if !finalDetail.Integrity.Verified || finalDetail.Integrity.CheckedEntries != 8 || finalDetail.Integrity.CheckedArtifacts != 1 {
		t.Fatalf("Demo A expected verified 8-node SHA-256 evidence chain, got: %+v", finalDetail.Integrity)
	}

	dlRes := client.Get("/api/v1/artifacts/" + pausedDetail.Artifacts[0].ID + "/download").AssertOK()
	if !strings.Contains(dlRes.Body, "主流开源 AI Agent 记忆系统架构对比与选型") {
		t.Fatalf("Demo A downloaded report missing expected topic")
	}

	// 7. Rate-limited integrity sweep: API only enqueues (202 + check_id), polling returns the result
	chkRes := client.PostJSON("/api/v1/integrity-checks", map[string]any{"batch_size": 10, "sleep_ms": 1}).AssertStatus(http.StatusAccepted)
	var enqueued struct {
		CheckID string `json:"check_id"`
		Status  string `json:"status"`
	}
	if err := json.Unmarshal(decodeEnv(t, chkRes.Body).Data, &enqueued); err != nil {
		t.Fatalf("decode inspection enqueue: %v body=%s", err, chkRes.Body)
	}
	if enqueued.CheckID == "" || enqueued.Status != "queued" {
		t.Fatalf("Demo A expected queued check_id, got %s", chkRes.Body)
	}
	pollRes := client.GetJSON("/api/v1/integrity-checks/" + enqueued.CheckID).AssertOK()
	if !strings.Contains(pollRes.Body, `"status":"completed"`) || !strings.Contains(pollRes.Body, `"verified_runs":1`) {
		t.Fatalf("Demo A integrity inspection failed: %s", pollRes.Body)
	}
}
