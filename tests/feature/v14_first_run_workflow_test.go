package feature_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"mosaic/tests"
)

// TestV14FirstRunDefaultWorkflow covers audit U-1: a brand-new account must have a selectable
// Workflow so the 「新建任务」wizard is not a dead end on first login (PRD §3.1 zero-config promise).
func TestV14FirstRunDefaultWorkflow(t *testing.T) {
	client := tests.New(t)
	user := registerUser(t, client, "FirstRun", "first-run@mosaic.dev", "password123")
	scoped := client.WithHeader("X-Organization-ID", user.Bootstrap.DefaultOrganizationID)

	// 1. Auto-provision must expose exactly one runnable workflow.
	list := scoped.GetJSON("/api/v1/workflows").AssertOK()
	var page struct {
		Items []struct {
			ID     string `json:"id"`
			Name   string `json:"name"`
			Status string `json:"status"`
		} `json:"items"`
	}
	if err := json.Unmarshal(decodeEnv(t, list.Body).Data, &page); err != nil {
		t.Fatalf("decode workflows: %v body=%s", err, list.Body)
	}
	if len(page.Items) == 0 {
		t.Fatalf("first-run org has no workflow (wizard dead end): %s", list.Body)
	}
	if page.Items[0].Status != "active" {
		t.Fatalf("workflow status = %s, want active", page.Items[0].Status)
	}

	// 2. The provisioned flow must include the Human Gate stage.
	vers := scoped.GetJSON("/api/v1/workflows/" + page.Items[0].ID + "/versions").AssertOK()
	if !strings.Contains(vers.Body, "human_approval") {
		t.Fatalf("default workflow missing human_approval stage: %s", vers.Body)
	}

	// 3. Wizard main path: start a team mission from the default project + default workflow.
	sub := scoped.PostJSON("/api/v1/team-missions", map[string]any{
		"project_id":           user.Bootstrap.DefaultProjectID,
		"workflow_template_id": page.Items[0].ID,
		"goal":                 "首登零配置调研：验证默认工作流可跑通",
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
		t.Fatalf("decode submit: %v body=%s", err, sub.Body)
	}
	if submitted.MissionRun.ID == "" {
		t.Fatalf("no mission run created: %s", sub.Body)
	}

	// 4. Run must reach the Human Gate with the three planned stages executed.
	detail := scoped.GetJSON("/api/v1/mission-runs/" + submitted.MissionRun.ID).AssertOK()
	var run struct {
		MissionRun struct {
			Status string `json:"status"`
		} `json:"mission_run"`
		WorkItems []struct {
			Status string `json:"status"`
		} `json:"work_items"`
		Approvals []struct {
			ID string `json:"id"`
		} `json:"approvals"`
	}
	if err := json.Unmarshal(decodeEnv(t, detail.Body).Data, &run); err != nil {
		t.Fatalf("decode run: %v body=%s", err, detail.Body)
	}
	if run.MissionRun.Status != "waiting_approval" {
		t.Fatalf("run status = %s, want waiting_approval; body=%s", run.MissionRun.Status, detail.Body)
	}
	if len(run.WorkItems) != 3 {
		t.Fatalf("work items = %d, want 3 (human_approval is a gate, not a work item)", len(run.WorkItems))
	}
	for _, wi := range run.WorkItems {
		if wi.Status != "succeeded" {
			t.Fatalf("work item status = %s, want succeeded", wi.Status)
		}
	}
	if len(run.Approvals) != 1 {
		t.Fatalf("approvals = %d, want 1", len(run.Approvals))
	}

	// 5. Approving the final gate completes the mission (zero-config happy path).
	scoped.PostJSON("/api/v1/approvals/"+run.Approvals[0].ID+"/decide", map[string]string{
		"decision": "approved",
		"note":     "first-run e2e",
	}).AssertOK()

	final := scoped.GetJSON("/api/v1/mission-runs/" + submitted.MissionRun.ID).AssertOK()
	if !strings.Contains(final.Body, `"status":"completed"`) {
		t.Fatalf("run not completed after approval: %s", final.Body)
	}
}
