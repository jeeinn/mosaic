package feature_test

import (
	"encoding/json"
	"net/http"
	"testing"

	"mosaic/tests"
)

func TestV13CustomTeamMissionClosedLoopAndNegatives(t *testing.T) {
	client := tests.New(t)
	user := registerUser(t, client, "CustomOwner", "custom-owner@mosaic.dev", "password123")

	// 1. Create two custom agents (and bump agent1 to v2 to verify latest version binding)
	a1Res := client.PostJSON("/api/v1/agents", map[string]any{
		"name":         "Custom Planner",
		"instructions": "Plan tasks step by step.",
		"model_name":   "mock-default",
		"policies":     map[string]any{"allowed_tools": []string{}},
	}).AssertStatus(http.StatusCreated)
	var a1 struct {
		Agent struct {
			ID string `json:"id"`
		} `json:"agent"`
	}
	_ = json.Unmarshal(decodeEnv(t, a1Res.Body).Data, &a1)
	client.PutJSON("/api/v1/agents/"+a1.Agent.ID, map[string]any{
		"instructions": "Plan tasks step by step (v2).",
		"model_name":   "mock-default",
		"policies":     map[string]any{"allowed_tools": []string{}},
	}).AssertOK()

	a2Res := client.PostJSON("/api/v1/agents", map[string]any{
		"name":         "Custom Executor",
		"instructions": "Execute planned tasks.",
		"model_name":   "mock-default",
		"policies":     map[string]any{"allowed_tools": []string{}},
	}).AssertStatus(http.StatusCreated)
	var a2 struct {
		Agent struct {
			ID string `json:"id"`
		} `json:"agent"`
	}
	_ = json.Unmarshal(decodeEnv(t, a2Res.Body).Data, &a2)

	// 2. Create custom Team & custom WorkflowTemplate
	tmRes := client.PostJSON("/api/v1/teams", map[string]any{
		"workspace_id": user.Bootstrap.DefaultWorkspaceID,
		"name":         "Custom Delivery Team",
		"description":  "L3 user-defined team",
		"members": []map[string]any{
			{"agent_id": a1.Agent.ID, "responsibility": "planning", "enabled": true},
			{"agent_id": a2.Agent.ID, "responsibility": "execution", "enabled": true},
		},
	}).AssertStatus(http.StatusCreated)
	var tm struct {
		Team struct {
			ID               string `json:"id"`
			CurrentVersionID string `json:"current_version_id"`
		} `json:"team"`
	}
	_ = json.Unmarshal(decodeEnv(t, tmRes.Body).Data, &tm)

	wfRes := client.PostJSON("/api/v1/workflows", map[string]any{
		"name":        "Custom Two-Stage Flow",
		"description": "planning then execution",
		"stages": []map[string]any{
			{"name": "planning", "required": true, "agent_id": a1.Agent.ID},
			{"name": "execution", "required": true, "agent_id": a2.Agent.ID},
		},
	}).AssertStatus(http.StatusCreated)
	var wf struct {
		Template struct {
			ID               string `json:"id"`
			CurrentVersionID string `json:"current_version_id"`
		} `json:"template"`
	}
	_ = json.Unmarshal(decodeEnv(t, wfRes.Body).Data, &wf)

	// 3. Positive: Submit custom Team Mission without preset endpoint (reusing POST /api/v1/team-missions)
	sub := client.PostJSON("/api/v1/team-missions", map[string]any{
		"project_id":           user.Bootstrap.DefaultProjectID,
		"team_id":              tm.Team.ID,
		"workflow_template_id": wf.Template.ID,
		"goal":                 "Deliver custom L3 team analysis",
	}).AssertStatus(http.StatusAccepted)
	var subOut struct {
		MissionRun struct {
			ID                string `json:"id"`
			TeamVersionID     string `json:"team_version_id"`
			WorkflowVersionID string `json:"workflow_version_id"`
		} `json:"mission_run"`
	}
	_ = json.Unmarshal(decodeEnv(t, sub.Body).Data, &subOut)
	if subOut.MissionRun.TeamVersionID != tm.Team.CurrentVersionID || subOut.MissionRun.WorkflowVersionID != wf.Template.CurrentVersionID {
		t.Fatalf("expected run to pin current team/workflow versions, got %+v", subOut.MissionRun)
	}

	// 4. Negative: Cyclic candidate plan rejected with 422
	client.PostJSON("/api/v1/team-missions", map[string]any{
		"project_id":           user.Bootstrap.DefaultProjectID,
		"team_id":              tm.Team.ID,
		"workflow_template_id": wf.Template.ID,
		"goal":                 "Cyclic plan must fail",
		"candidate_plan": map[string]any{
			"nodes": []map[string]any{
				{"key": "n1", "title": "A", "stage": "planning", "agent_id": a1.Agent.ID, "depends_on": []string{"n2"}},
				{"key": "n2", "title": "B", "stage": "execution", "agent_id": a2.Agent.ID, "depends_on": []string{"n1"}},
			},
		},
	}).AssertStatus(http.StatusUnprocessableEntity)

	// 5. Negative: Cross-tenant team/workflow reference rejected (404)
	client.PostJSON("/api/v1/auth/logout", nil).AssertOK()
	other := registerUser(t, client, "CustomOther", "custom-other@mosaic.dev", "password123")
	client.PostJSON("/api/v1/team-missions", map[string]any{
		"project_id":           other.Bootstrap.DefaultProjectID,
		"team_id":              tm.Team.ID,
		"workflow_template_id": wf.Template.ID,
		"goal":                 "Cross tenant hijack",
	}).AssertStatus(http.StatusNotFound)
}
