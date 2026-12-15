package feature_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"go.laravel.com/db"

	inertiaadapter "mosaic/adapters/inertia"
	domrt "mosaic/domain/runtime"
	"mosaic/services"
	"mosaic/tests"
)

func TestM2QuickAskToolUseVersioningSealedExecutionAndUsage(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()

	user := registerUser(t, client, "Researcher", "res-m2@mosaic.dev", "password123")

	// 1. Create a Secret + ModelProvider (verify whitelist DTO never returns secret value)
	secRes := client.PostJSON("/api/v1/secrets", map[string]string{
		"name":          "openai-test-key",
		"provider_type": "openai",
		"value":         "sk-m2-test-secret-8899",
	}).AssertStatus(http.StatusCreated)
	var secData struct {
		SecretID string `json:"secret_id"`
	}
	_ = json.Unmarshal(decodeEnv(t, secRes.Body).Data, &secData)

	provRes := client.PostJSON("/api/v1/model-providers", map[string]any{
		"name":          "mock-default",
		"provider_type": "mock",
		"default_model": "mock-mosaic-1",
		"is_default":    true,
	}).AssertStatus(http.StatusCreated)
	if strings.Contains(provRes.Body, "sk-m2-test-secret") {
		t.Fatalf("provider DTO leaked secret: %s", provRes.Body)
	}

	// 2. Add a project document so the built-in search tool finds tenant-scoped knowledge
	client.PostJSON("/api/v1/documents", map[string]string{
		"project_id": user.Bootstrap.DefaultProjectID,
		"title":      "Memory Systems Notes",
		"content":    "Mem0 and Letta are popular open-source AI agent memory systems.",
	}).AssertStatus(http.StatusCreated)

	// 3. Create custom Agent v1 with allowed tools: project.read + artifact.markdown.create (NO http.get!)
	agtRes := client.PostJSON("/api/v1/agents", map[string]any{
		"name":         "Solo Researcher",
		"description":  "M2 test agent",
		"instructions": "Search project docs and produce a Markdown report.",
		"model_name":   "mock-mosaic-1",
		"capabilities": []string{"research"},
		"policies": map[string]any{
			"allowed_tools":    []string{"project.read", "artifact.markdown.create"},
			"max_iterations":   5,
			"max_tokens":       10000,
			"max_duration_sec": 30,
			"max_tool_calls":   6,
		},
	}).AssertStatus(http.StatusCreated)

	var agtCreated struct {
		Agent struct {
			ID               string `json:"id"`
			CurrentVersionID string `json:"current_version_id"`
		} `json:"agent"`
	}
	_ = json.Unmarshal(decodeEnv(t, agtRes.Body).Data, &agtCreated)
	agentV1ID := agtCreated.Agent.CurrentVersionID

	// Script MockProvider: turn 1 calls allowed search + allowed artifact create + forbidden http.get (AC-02!)
	services.From(ctx).MockLLM.ScriptedResponses = []*domrt.ModelResponse{
		{
			ToolCalls: []domrt.ToolCall{
				{ID: "c1", Name: "project.documents.search", Arguments: map[string]any{"query": "Mem0"}},
				{ID: "c2", Name: "http.get", Arguments: map[string]any{"url": "https://example.com"}},
				{ID: "c3", Name: "artifact.markdown.create", Arguments: map[string]any{"name": "memory-report.md", "content": "# Memory Report\n\nMem0 & Letta overview."}},
			},
			InputTokens:  120,
			OutputTokens: 45,
			CostMicroUSD: 300,
		},
		{
			Content:      "Done! Created memory-report.md based on project documents.",
			InputTokens:  180,
			OutputTokens: 60,
			CostMicroUSD: 420,
		},
	}

	// 4. Submit Quick Ask (no Team, NO Mission.mode!) -> 202 Accepted
	qaRes := client.PostJSON("/api/v1/quick-ask", map[string]string{
		"prompt":   "Summarize memory systems and save a report",
		"agent_id": agtCreated.Agent.ID,
	}).AssertStatus(http.StatusAccepted)

	var qaData struct {
		Mission struct {
			ID     string  `json:"id"`
			TeamID *string `json:"team_id"`
		} `json:"mission"`
		MissionRun struct {
			ID string `json:"id"`
		} `json:"mission_run"`
		Execution struct {
			ID string `json:"id"`
		} `json:"execution"`
	}
	_ = json.Unmarshal(decodeEnv(t, qaRes.Body).Data, &qaData)
	if qaData.Mission.TeamID != nil {
		t.Fatalf("expected Quick Ask mission.team_id to be nil, got %v", *qaData.Mission.TeamID)
	}

	// 5. Inspect completed run detail (sync queue ran in test)
	detailRes := client.GetJSON("/api/v1/mission-runs/" + qaData.MissionRun.ID).AssertOK()
	var detail struct {
		MissionRun struct {
			Status         string `json:"status"`
			AgentVersionID string `json:"agent_version_id"`
		} `json:"mission_run"`
		Executions []struct {
			ID            string `json:"id"`
			Status        string `json:"status"`
			OutputText    string `json:"output_text"`
			ToolCallsJSON string `json:"tool_calls_json"`
			PayloadHash   string `json:"payload_hash"`
		} `json:"executions"`
		Artifacts []struct {
			ID            string `json:"id"`
			Name          string `json:"name"`
			ContentSHA256 string `json:"content_sha256"`
		} `json:"artifacts"`
	}
	_ = json.Unmarshal(decodeEnv(t, detailRes.Body).Data, &detail)

	if detail.MissionRun.Status != "completed" || detail.MissionRun.AgentVersionID != agentV1ID {
		t.Fatalf("unexpected run detail: %+v", detail.MissionRun)
	}
	if len(detail.Executions) != 1 || detail.Executions[0].Status != "succeeded" || len(detail.Executions[0].PayloadHash) != 64 {
		t.Fatalf("unexpected execution detail: %+v", detail.Executions)
	}
	var toolCalls []struct {
		ToolName string `json:"tool_name"`
		Allowed  bool   `json:"allowed"`
	}
	if err := json.Unmarshal([]byte(detail.Executions[0].ToolCallsJSON), &toolCalls); err != nil {
		t.Fatalf("unmarshal tool_calls_json: %v", err)
	}
	foundDeniedHTTP := false
	for _, tc := range toolCalls {
		if tc.ToolName == "http.get" && !tc.Allowed {
			foundDeniedHTTP = true
		}
	}
	if !foundDeniedHTTP {
		t.Fatalf("AC-02 check failed: expected denied http.get record in tool_calls_json: %s", detail.Executions[0].ToolCallsJSON)
	}
	if len(detail.Artifacts) != 1 || len(detail.Artifacts[0].ContentSHA256) != 64 {
		t.Fatalf("expected 1 SHA-256 verified Markdown artifact, got: %+v", detail.Artifacts)
	}
	assertArtifactNameShape(t, detail.Artifacts[0].Name, "report")

	// 6. Verify UsageRecord summary & mission_submit telemetry in events table
	usageRes := client.GetJSON("/api/v1/usage/summary").AssertOK()
	if !strings.Contains(usageRes.Body, `"total_input_tokens":300`) || !strings.Contains(usageRes.Body, `"total_output_tokens":105`) {
		t.Fatalf("unexpected usage summary: %s", usageRes.Body)
	}
	evtCount, err := db.SelectOne[int64](ctx, `SELECT COUNT(*) FROM events WHERE organization_id = ? AND event_type = 'mission_submit'`, user.Bootstrap.DefaultOrganizationID)
	if err != nil || evtCount != 1 {
		t.Fatalf("expected 1 mission_submit event in events table, got %d (err=%v)", evtCount, err)
	}

	// 7. Sealed execution is immutable via SQLite trigger
	if _, err := db.Exec(ctx, `UPDATE executions SET output_text = 'tampered' WHERE id = ?`, qaData.Execution.ID); err == nil || !strings.Contains(err.Error(), "append_only_violation") {
		t.Fatalf("expected append_only_violation updating sealed execution, got: %v", err)
	}

	// 8. Updating Agent creates v2 without affecting historical run's AgentVersion v1 (AC-07)
	updRes := client.PutJSON("/api/v1/agents/"+agtCreated.Agent.ID, map[string]any{
		"instructions": "Updated v2 instructions.",
		"model_name":   "mock-mosaic-1",
	}).AssertOK()
	if !strings.Contains(updRes.Body, `"version_number":2`) {
		t.Fatalf("expected version_number 2 after update, got: %s", updRes.Body)
	}
	verListRes := client.GetJSON("/api/v1/agents/" + agtCreated.Agent.ID + "/versions").AssertOK()
	if !strings.Contains(verListRes.Body, agentV1ID) || !strings.Contains(verListRes.Body, `"version_number":2`) {
		t.Fatalf("expected both v1 and v2 preserved: %s", verListRes.Body)
	}

	// 9. Tenant B cannot read Tenant A's MissionRun
	client.PostJSON("/api/v1/auth/logout", nil).AssertOK()
	registerUser(t, client, "OtherTenant", "other-m2@mosaic.dev", "password123")
	client.GetJSON("/api/v1/mission-runs/" + qaData.MissionRun.ID).AssertStatus(http.StatusNotFound)
	client.WithHeader(inertiaadapter.HeaderOrganizationID, user.Bootstrap.DefaultOrganizationID).
		GetJSON("/api/v1/mission-runs/" + qaData.MissionRun.ID).
		AssertStatus(http.StatusForbidden)
}
