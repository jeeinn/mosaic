package feature_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"mosaic/tests"
)

func TestMissionCreateWithoutExecuteThenExecute(t *testing.T) {
	client := tests.New(t)
	user := registerUser(t, client, "DraftExecUser", "draft-exec@mosaic.dev", "password123")

	client.PostJSON("/api/v1/model-providers", map[string]any{
		"name": "mock-default", "provider_type": "mock", "default_model": "mock-mosaic-1", "is_default": true,
	}).AssertStatus(http.StatusCreated)

	agt := client.PostJSON("/api/v1/agents", map[string]any{
		"name": "draft-agent", "instructions": "do work", "model_name": "mock-default",
		"policies": map[string]any{"allowed_tools": []string{}},
	}).AssertStatus(http.StatusCreated)
	var agtOut struct {
		Agent struct {
			ID string `json:"id"`
		} `json:"agent"`
	}
	_ = json.Unmarshal(decodeEnv(t, agt.Body).Data, &agtOut)

	tm := client.PostJSON("/api/v1/teams", map[string]any{
		"workspace_id": user.Bootstrap.DefaultWorkspaceID,
		"name":         "draft-team",
		"members": []map[string]any{
			{"agent_id": agtOut.Agent.ID, "responsibility": "execution", "enabled": true},
		},
	}).AssertStatus(http.StatusCreated)
	var tmOut struct {
		Team struct {
			ID string `json:"id"`
		} `json:"team"`
	}
	_ = json.Unmarshal(decodeEnv(t, tm.Body).Data, &tmOut)

	wf := client.PostJSON("/api/v1/workflows", map[string]any{
		"name": "draft-wf",
		"stages": []map[string]any{
			{"name": "execution", "required": true, "agent_id": agtOut.Agent.ID},
		},
	}).AssertStatus(http.StatusCreated)
	var wfOut struct {
		Template struct {
			ID string `json:"id"`
		} `json:"template"`
	}
	_ = json.Unmarshal(decodeEnv(t, wf.Body).Data, &wfOut)

	created := client.PostJSON("/api/v1/team-missions", map[string]any{
		"project_id":           user.Bootstrap.DefaultProjectID,
		"team_id":              tmOut.Team.ID,
		"workflow_template_id": wfOut.Template.ID,
		"goal":                 "draft then execute later",
		"execute_now":          false,
	}).AssertStatus(http.StatusCreated)

	var createdOut struct {
		Mission struct {
			ID                 string `json:"id"`
			Status             string `json:"status"`
			WorkflowTemplateID string `json:"workflow_template_id"`
		} `json:"mission"`
		MissionRun any `json:"mission_run"`
	}
	_ = json.Unmarshal(decodeEnv(t, created.Body).Data, &createdOut)
	if createdOut.Mission.ID == "" || createdOut.Mission.Status != "ready" {
		t.Fatalf("unexpected mission: %+v body=%s", createdOut.Mission, created.Body)
	}
	if createdOut.Mission.WorkflowTemplateID != wfOut.Template.ID {
		t.Fatalf("workflow_template_id not persisted: %+v", createdOut.Mission)
	}
	if createdOut.MissionRun != nil {
		t.Fatalf("expected no mission_run on deferred create: %s", created.Body)
	}

	list := client.GetJSON("/api/v1/missions?limit=20").AssertOK()
	if !strings.Contains(list.Body, `"can_execute":true`) || !strings.Contains(list.Body, createdOut.Mission.ID) {
		t.Fatalf("list missing can_execute mission: %s", list.Body)
	}
	if !strings.Contains(list.Body, `"workflow_name":"draft-wf"`) {
		t.Fatalf("list missing workflow_name: %s", list.Body)
	}

	exec := client.PostJSON("/api/v1/missions/"+createdOut.Mission.ID+"/execute", map[string]any{}).
		AssertStatus(http.StatusAccepted)
	var execOut struct {
		MissionRun struct {
			ID string `json:"id"`
		} `json:"mission_run"`
	}
	_ = json.Unmarshal(decodeEnv(t, exec.Body).Data, &execOut)
	if execOut.MissionRun.ID == "" {
		t.Fatalf("execute missing run: %s", exec.Body)
	}

	client.PostJSON("/api/v1/missions/"+createdOut.Mission.ID+"/execute", map[string]any{}).
		AssertStatus(http.StatusBadRequest)
}
