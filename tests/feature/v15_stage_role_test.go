package feature_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"mosaic/tests"
)

// TestV15StageRoleDrivesExecutionWithRenamedStages is the regression for P2-2: a stage renamed to
// 中文 must still trigger Development cloning because stage_role says develop. Before the fix the
// executor matched on stage_name, so a renamed stage silently skipped cloning.
func TestV15StageRoleDrivesExecutionWithRenamedStages(t *testing.T) {
	client := tests.New(t)
	user := registerUser(t, client, "RoleOwner", "role-owner@mosaic.dev", "password123")
	scoped := client.WithHeader("X-Organization-ID", user.Bootstrap.DefaultOrganizationID)

	projectID := createDevelopmentProject(t, scoped, user.Bootstrap.DefaultWorkspaceID)

	// Renamed stages + explicit roles; the project has no repos on purpose.
	created := scoped.PostJSON("/api/v1/workflows", map[string]any{
		"name":        "改名语义验证流",
		"description": "renamed stages keep their role",
		"stages": []map[string]any{
			{"name": "建设", "required": true, "stage_role": "develop", "agent_id": user.Bootstrap.DefaultAgentID},
			{"name": "验证", "required": true, "stage_role": "test", "agent_id": user.Bootstrap.DefaultAgentID},
			{"name": "合规复核", "required": true, "requires_approval": true, "stage_role": "review"},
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
		t.Fatalf("decode workflow: %v body=%s", err, created.Body)
	}
	if !strings.Contains(wf.Version.StagesJSON, `"stage_role":"develop"`) {
		t.Fatalf("stage_role must be persisted explicitly: %s", wf.Version.StagesJSON)
	}

	sub := scoped.PostJSON("/api/v1/team-missions", map[string]any{
		"project_id":           projectID,
		"workflow_template_id": wf.Template.ID,
		"goal":                 "改名阶段仍应触发克隆",
		"execute_now":          true,
		"entry_source":         "wizard",
		"scene_type":           "development",
	}).AssertStatus(http.StatusAccepted)
	var submitted struct {
		MissionRun struct {
			ID string `json:"id"`
		} `json:"mission_run"`
	}
	if err := json.Unmarshal(decodeEnv(t, sub.Body).Data, &submitted); err != nil {
		t.Fatalf("decode submit: %v body=%s", err, sub.Body)
	}

	detail := scoped.GetJSON("/api/v1/mission-runs/" + submitted.MissionRun.ID).AssertOK()
	var run struct {
		MissionRun struct {
			Status       string `json:"status"`
			ErrorMessage string `json:"error_message"`
		} `json:"mission_run"`
		WorkItems []struct {
			StageName string `json:"stage_name"`
			StageRole string `json:"stage_role"`
			Status    string `json:"status"`
		} `json:"work_items"`
	}
	if err := json.Unmarshal(decodeEnv(t, detail.Body).Data, &run); err != nil {
		t.Fatalf("decode run: %v body=%s", err, detail.Body)
	}

	if len(run.WorkItems) != 2 {
		t.Fatalf("work items = %d, want 2 (approval gate is not a work item): %s", len(run.WorkItems), detail.Body)
	}
	if run.WorkItems[0].StageName != "建设" || run.WorkItems[0].StageRole != "develop" {
		t.Fatalf("work item must carry name+role: %+v", run.WorkItems[0])
	}
	if run.WorkItems[1].StageRole != "test" {
		t.Fatalf("second work item role = %q, want test", run.WorkItems[1].StageRole)
	}

	// Role honoured -> cloning attempted -> fails because the project has no repositories.
	if run.MissionRun.Status != "failed" {
		t.Fatalf("run status = %s, want failed (develop role must attempt clone); body=%s", run.MissionRun.Status, detail.Body)
	}
	if !strings.Contains(strings.ToLower(run.MissionRun.ErrorMessage), "repositor") {
		t.Fatalf("expected a repository error, got %q", run.MissionRun.ErrorMessage)
	}
}

// Renaming a Human Gate away from "human_approval" must still create the approval, because the gate
// is now identified by requires_approval rather than its name.
func TestV15RenamedApprovalStageStillGates(t *testing.T) {
	client := tests.New(t)
	user := registerUser(t, client, "GateOwner", "gate-owner@mosaic.dev", "password123")
	scoped := client.WithHeader("X-Organization-ID", user.Bootstrap.DefaultOrganizationID)

	created := scoped.PostJSON("/api/v1/workflows", map[string]any{
		"name":        "改名审批流",
		"description": "renamed gate",
		"stages": []map[string]any{
			{"name": "调研", "required": true, "stage_role": "research", "agent_id": user.Bootstrap.DefaultAgentID},
			{"name": "人工确认", "required": true, "requires_approval": true, "stage_role": "review"},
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

	sub := scoped.PostJSON("/api/v1/team-missions", map[string]any{
		"project_id":           user.Bootstrap.DefaultProjectID,
		"workflow_template_id": wf.Template.ID,
		"goal":                 "改名审批仍应挂号",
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

	detail := scoped.GetJSON("/api/v1/mission-runs/" + submitted.MissionRun.ID).AssertOK()
	if !strings.Contains(detail.Body, `"status":"waiting_approval"`) {
		t.Fatalf("renamed gate must still block on approval: %s", detail.Body)
	}
}
