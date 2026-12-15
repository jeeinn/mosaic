package feature_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"go.laravel.com/laraveltest"

	"mosaic/tests"
)

func TestV15ParallelBranchesJoin(t *testing.T) {
	client := tests.New(t)
	user := registerUser(t, client, "DagOwner", "dag-owner@mosaic.dev", "password123")
	scoped := client.WithHeader("X-Organization-ID", user.Bootstrap.DefaultOrganizationID)
	agent := user.Bootstrap.DefaultAgentID

	created := scoped.PostJSON("/api/v1/workflows", map[string]any{
		"name":        "并行汇聚",
		"description": "two roots join",
		"stages": []map[string]any{
			{"name": "调研甲", "required": true, "stage_role": "research", "agent_id": agent},
			{"name": "调研乙", "required": true, "stage_role": "research", "agent_id": agent},
			{"name": "汇总", "required": true, "stage_role": "report", "agent_id": agent, "depends_on": []string{"调研甲", "调研乙"}},
		},
	}).AssertStatus(http.StatusCreated)
	var wf struct {
		Template struct {
			ID string `json:"id"`
		} `json:"template"`
		Version struct {
			StagesJSON string `json:"stages_json"`
		} `json:"version"`
	}
	if err := json.Unmarshal(decodeEnv(t, created.Body).Data, &wf); err != nil {
		t.Fatalf("decode workflow: %v", err)
	}
	if !strings.Contains(wf.Version.StagesJSON, `"depends_on"`) {
		t.Fatalf("depends_on must be stored: %s", wf.Version.StagesJSON)
	}

	runID := submitTeamMission(t, scoped, user.Bootstrap.DefaultProjectID, wf.Template.ID, "两条调研再汇总")
	body := scoped.GetJSON("/api/v1/mission-runs/" + runID).AssertOK().Body
	if !strings.Contains(body, `"verified":true`) {
		t.Fatalf("schema v1 snapshot must still verify: %s", body)
	}
	var detail struct {
		MissionRun struct {
			Status string `json:"status"`
		} `json:"mission_run"`
		WorkItems []struct {
			StageName string `json:"stage_name"`
			Status    string `json:"status"`
		} `json:"work_items"`
	}
	if err := json.Unmarshal(decodeEnv(t, body).Data, &detail); err != nil {
		t.Fatalf("decode run: %v", err)
	}
	if detail.MissionRun.Status != "completed" {
		t.Fatalf("status = %s, want completed; body=%s", detail.MissionRun.Status, body)
	}
	if len(detail.WorkItems) != 3 {
		t.Fatalf("work items = %d, want 3", len(detail.WorkItems))
	}
	for _, wi := range detail.WorkItems {
		if wi.Status != "succeeded" {
			t.Fatalf("stage %s status = %s, want succeeded", wi.StageName, wi.Status)
		}
	}
}

func TestV15FailedBranchDoesNotStartJoin(t *testing.T) {
	client := tests.New(t)
	user := registerUser(t, client, "DagFail", "dag-fail@mosaic.dev", "password123")
	scoped := client.WithHeader("X-Organization-ID", user.Bootstrap.DefaultOrganizationID)
	agent := user.Bootstrap.DefaultAgentID

	created := scoped.PostJSON("/api/v1/workflows", map[string]any{
		"name":        "失败不误杀兄弟",
		"description": "develop fails, research still finishes, join stays pending",
		"stages": []map[string]any{
			{"name": "调研", "required": true, "stage_role": "research", "agent_id": agent},
			{"name": "建设", "required": true, "stage_role": "develop", "agent_id": agent},
			{"name": "汇总", "required": true, "stage_role": "report", "agent_id": agent, "depends_on": []string{"调研", "建设"}},
		},
	}).AssertStatus(http.StatusCreated)
	var wf struct {
		Template struct {
			ID string `json:"id"`
		} `json:"template"`
	}
	if err := json.Unmarshal(decodeEnv(t, created.Body).Data, &wf); err != nil {
		t.Fatalf("decode workflow: %v", err)
	}

	runID := submitTeamMission(t, scoped, user.Bootstrap.DefaultProjectID, wf.Template.ID, "建设会因没有仓库失败")
	body := scoped.GetJSON("/api/v1/mission-runs/" + runID).AssertOK().Body
	var detail struct {
		MissionRun struct {
			Status string `json:"status"`
		} `json:"mission_run"`
		WorkItems []struct {
			StageName string `json:"stage_name"`
			Status    string `json:"status"`
		} `json:"work_items"`
	}
	if err := json.Unmarshal(decodeEnv(t, body).Data, &detail); err != nil {
		t.Fatalf("decode run: %v body=%s", err, body)
	}
	if detail.MissionRun.Status != "failed" {
		t.Fatalf("status = %s, want failed; body=%s", detail.MissionRun.Status, body)
	}
	got := map[string]string{}
	for _, wi := range detail.WorkItems {
		got[wi.StageName] = wi.Status
	}
	if got["调研"] != "succeeded" {
		t.Fatalf("sibling research = %q, want succeeded; %v", got["调研"], got)
	}
	if got["建设"] != "failed" {
		t.Fatalf("develop = %q, want failed; %v", got["建设"], got)
	}
	if got["汇总"] != "pending" {
		t.Fatalf("join must stay pending, got %q", got["汇总"])
	}
}

func submitTeamMission(t *testing.T, scoped *laraveltest.Client, projectID, workflowID, goal string) string {
	t.Helper()
	sub := scoped.PostJSON("/api/v1/team-missions", map[string]any{
		"project_id":           projectID,
		"workflow_template_id": workflowID,
		"goal":                 goal,
		"execute_now":          true,
		"entry_source":         "wizard",
		"scene_type":           "research",
	}).AssertStatus(http.StatusAccepted)
	var submitted struct {
		MissionRun struct {
			ID string `json:"id"`
		} `json:"mission_run"`
	}
	if err := json.Unmarshal(decodeEnv(t, sub.Body).Data, &submitted); err != nil {
		t.Fatalf("decode submit: %v", err)
	}
	return submitted.MissionRun.ID
}
