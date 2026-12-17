package feature_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	domrt "mosaic/domain/runtime"
	"mosaic/services"
	"mosaic/tests"
)

func TestStagePauseThenContinue(t *testing.T) {
	client := tests.New(t)
	user := registerUser(t, client, "PauseUser", "pause-user@mosaic.dev", "password123")
	client.PostJSON("/api/v1/model-providers", map[string]any{
		"name": "mock-pause", "provider_type": "mock", "default_model": "mock-mosaic-1", "is_default": true,
	}).AssertStatus(http.StatusCreated)
	agt := client.PostJSON("/api/v1/agents", map[string]any{
		"name": "pause-agent", "instructions": "do the step", "model_name": "mock-pause",
		"policies": map[string]any{"allowed_tools": []string{}},
	}).AssertStatus(http.StatusCreated)
	var agtOut struct {
		Agent struct {
			ID string `json:"id"`
		} `json:"agent"`
	}
	_ = json.Unmarshal(decodeEnv(t, agt.Body).Data, &agtOut)

	wf := client.PostJSON("/api/v1/workflows", map[string]any{
		"name": "pause-wf",
		"stages": []map[string]any{
			{"name": "draft", "required": true, "agent_id": agtOut.Agent.ID, "pause_after": true},
			{"name": "finish", "required": true, "agent_id": agtOut.Agent.ID},
		},
	}).AssertStatus(http.StatusCreated)
	var wfOut struct {
		Template struct {
			ID string `json:"id"`
		} `json:"template"`
	}
	_ = json.Unmarshal(decodeEnv(t, wf.Body).Data, &wfOut)

	started := client.PostJSON("/api/v1/team-missions", map[string]any{
		"project_id":           user.Bootstrap.DefaultProjectID,
		"workflow_template_id": wfOut.Template.ID,
		"goal":                 "pause after the first stage",
		"execute_now":          true,
	}).AssertStatus(http.StatusAccepted)
	var startedOut struct {
		MissionRun struct {
			ID string `json:"id"`
		} `json:"mission_run"`
	}
	_ = json.Unmarshal(decodeEnv(t, started.Body).Data, &startedOut)
	if startedOut.MissionRun.ID == "" {
		t.Fatalf("missing run: %s", started.Body)
	}

	detail := client.GetJSON("/api/v1/mission-runs/" + startedOut.MissionRun.ID).AssertOK()
	var paused struct {
		MissionRun struct {
			Status string `json:"status"`
		} `json:"mission_run"`
		PauseWorkItemID string `json:"pause_work_item_id"`
		WorkItems       []struct {
			StageName string `json:"stage_name"`
			Status    string `json:"status"`
		} `json:"work_items"`
	}
	_ = json.Unmarshal(decodeEnv(t, detail.Body).Data, &paused)
	if paused.MissionRun.Status != "paused" {
		t.Fatalf("status %q body %s", paused.MissionRun.Status, detail.Body)
	}
	if paused.PauseWorkItemID == "" {
		t.Fatal("pause work item id missing")
	}
	for _, wi := range paused.WorkItems {
		if wi.StageName == "finish" && wi.Status != "pending" {
			t.Fatalf("finish should stay pending while paused, got %s", wi.Status)
		}
	}

	client.PostJSON("/api/v1/mission-runs/"+startedOut.MissionRun.ID+"/continue", map[string]any{}).AssertOK()
	after := client.GetJSON("/api/v1/mission-runs/" + startedOut.MissionRun.ID).AssertOK()
	if !strings.Contains(after.Body, `"status":"completed"`) {
		t.Fatalf("expected completed after continue: %s", after.Body)
	}
}

func TestStagePauseRedoStopsAfterThree(t *testing.T) {
	client := tests.New(t)
	user := registerUser(t, client, "RedoUser", "redo-user@mosaic.dev", "password123")
	client.PostJSON("/api/v1/model-providers", map[string]any{
		"name": "mock-redo", "provider_type": "mock", "default_model": "mock-mosaic-1", "is_default": true,
	}).AssertStatus(http.StatusCreated)
	agt := client.PostJSON("/api/v1/agents", map[string]any{
		"name": "redo-agent", "instructions": "do the step", "model_name": "mock-redo",
		"policies": map[string]any{"allowed_tools": []string{}},
	}).AssertStatus(http.StatusCreated)
	var agtOut struct {
		Agent struct {
			ID string `json:"id"`
		} `json:"agent"`
	}
	_ = json.Unmarshal(decodeEnv(t, agt.Body).Data, &agtOut)
	wf := client.PostJSON("/api/v1/workflows", map[string]any{
		"name": "redo-wf",
		"stages": []map[string]any{
			{"name": "draft", "required": true, "agent_id": agtOut.Agent.ID, "pause_after": true},
		},
	}).AssertStatus(http.StatusCreated)
	var wfOut struct {
		Template struct {
			ID string `json:"id"`
		} `json:"template"`
	}
	_ = json.Unmarshal(decodeEnv(t, wf.Body).Data, &wfOut)
	started := client.PostJSON("/api/v1/team-missions", map[string]any{
		"project_id":           user.Bootstrap.DefaultProjectID,
		"workflow_template_id": wfOut.Template.ID,
		"goal":                 "redo the only stage",
		"execute_now":          true,
	}).AssertStatus(http.StatusAccepted)
	var startedOut struct {
		MissionRun struct {
			ID string `json:"id"`
		} `json:"mission_run"`
	}
	_ = json.Unmarshal(decodeEnv(t, started.Body).Data, &startedOut)

	detail := client.GetJSON("/api/v1/mission-runs/" + startedOut.MissionRun.ID).AssertOK()
	var paused struct {
		MissionRun struct {
			Status string `json:"status"`
			Goal   string `json:"goal"`
		} `json:"mission_run"`
		PauseWorkItemID string `json:"pause_work_item_id"`
	}
	_ = json.Unmarshal(decodeEnv(t, detail.Body).Data, &paused)
	if paused.MissionRun.Status != "paused" || paused.PauseWorkItemID == "" {
		t.Fatalf("not paused: %s", detail.Body)
	}
	client.PostJSON("/api/v1/mission-runs/"+startedOut.MissionRun.ID+"/revise", map[string]any{
		"goal":       "revised goal for this run",
		"background": "extra background",
	}).AssertOK()
	again := client.GetJSON("/api/v1/mission-runs/" + startedOut.MissionRun.ID).AssertOK()
	if !strings.Contains(again.Body, "revised goal for this run") || !strings.Contains(again.Body, "extra background") {
		t.Fatalf("revision did not apply: %s", again.Body)
	}
}

// TestLiveAgentEditAppliesWhenPausedPipelineReachesNode verifies the de-versioned
// execution contract: after a run is paused, editing the Agent updates the live row
// and the next Agent node in the SAME run uses the new instructions immediately.
func TestLiveAgentEditAppliesWhenPausedPipelineReachesNode(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	user := registerUser(t, client, "LiveEditUser", "live-edit@mosaic.dev", "password123")
	client.PostJSON("/api/v1/model-providers", map[string]any{
		"name": "mock-live-edit", "provider_type": "mock", "default_model": "mock-mosaic-1", "is_default": true,
	}).AssertStatus(http.StatusCreated)
	agt := client.PostJSON("/api/v1/agents", map[string]any{
		"name": "live-edit-agent", "instructions": "OLD_INSTRUCTIONS_MARKER", "model_name": "mock-live-edit",
		"policies": map[string]any{"allowed_tools": []string{}},
	}).AssertStatus(http.StatusCreated)
	var agtOut struct {
		Agent struct {
			ID string `json:"id"`
		} `json:"agent"`
	}
	_ = json.Unmarshal(decodeEnv(t, agt.Body).Data, &agtOut)

	wf := client.PostJSON("/api/v1/workflows", map[string]any{
		"name": "live-edit-wf",
		"stages": []map[string]any{
			{"name": "draft", "required": true, "agent_id": agtOut.Agent.ID, "pause_after": true},
			{"name": "finish", "required": true, "agent_id": agtOut.Agent.ID},
		},
	}).AssertStatus(http.StatusCreated)
	var wfOut struct {
		Template struct {
			ID string `json:"id"`
		} `json:"template"`
	}
	_ = json.Unmarshal(decodeEnv(t, wf.Body).Data, &wfOut)

	started := client.PostJSON("/api/v1/team-missions", map[string]any{
		"project_id":           user.Bootstrap.DefaultProjectID,
		"workflow_template_id": wfOut.Template.ID,
		"goal":                 "live edit applies at next node",
		"execute_now":          true,
	}).AssertStatus(http.StatusAccepted)
	var startedOut struct {
		MissionRun struct {
			ID string `json:"id"`
		} `json:"mission_run"`
	}
	_ = json.Unmarshal(decodeEnv(t, started.Body).Data, &startedOut)

	// The first node already ran with OLD instructions and paused the run.
	paused := client.GetJSON("/api/v1/mission-runs/" + startedOut.MissionRun.ID).AssertOK()
	if !strings.Contains(paused.Body, `"status":"paused"`) {
		t.Fatalf("expected paused run: %s", paused.Body)
	}
	firstReq, ok := services.From(ctx).MockLLM.LastRequest()
	if !ok || !requestHasSystemMarker(firstReq, "OLD_INSTRUCTIONS_MARKER") {
		t.Fatalf("first node did not use initial instructions: ok=%v req=%+v", ok, firstReq)
	}

	// Edit the live Agent row while the run is paused.
	client.PutJSON("/api/v1/agents/"+agtOut.Agent.ID, map[string]any{
		"name":         "live-edit-agent",
		"instructions": "NEW_INSTRUCTIONS_MARKER",
		"model_name":   "mock-live-edit",
		"policies":     map[string]any{"allowed_tools": []string{"project.documents.search"}},
	}).AssertOK()

	client.PostJSON("/api/v1/mission-runs/"+startedOut.MissionRun.ID+"/continue", map[string]any{}).AssertOK()
	after := client.GetJSON("/api/v1/mission-runs/" + startedOut.MissionRun.ID).AssertOK()
	if !strings.Contains(after.Body, `"status":"completed"`) {
		t.Fatalf("expected completed after continue: %s", after.Body)
	}
	nextReq, ok := services.From(ctx).MockLLM.LastRequest()
	if !ok || !requestHasSystemMarker(nextReq, "NEW_INSTRUCTIONS_MARKER") || requestHasSystemMarker(nextReq, "OLD_INSTRUCTIONS_MARKER") {
		t.Fatalf("next node did not pick up live Agent instructions: ok=%v req=%+v", ok, nextReq)
	}
	foundTool := false
	for _, tl := range nextReq.Tools {
		if tl.Name == "project.documents.search" {
			foundTool = true
		}
	}
	if !foundTool {
		t.Fatalf("next node did not pick up live Agent allowed_tools: %+v", nextReq.Tools)
	}
}

func requestHasSystemMarker(req domrt.ModelRequest, marker string) bool {
	for _, msg := range req.Messages {
		if msg.Role == domrt.RoleSystem && strings.Contains(msg.Content, marker) {
			return true
		}
	}
	return false
}
