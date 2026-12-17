package feature_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"go.laravel.com/db"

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
			ID         string `json:"id"`
			Name       string `json:"name"`
			Status     string `json:"status"`
			StagesJSON string `json:"stages_json"`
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

	// 2. The provisioned flow must include the Human Gate stage on the live template.
	if !strings.Contains(page.Items[0].StagesJSON, "human_approval") {
		t.Fatalf("default workflow missing human_approval stage: %+v", page.Items[0])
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

// TestV14WorkflowBackfillOnLogin covers the self-heal path for organizations bootstrapped before
// default workflows existed: the next login re-creates one instead of leaving the wizard empty.
func TestV14WorkflowBackfillOnLogin(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	user := registerUser(t, client, "Backfill", "backfill@mosaic.dev", "password123")
	scoped := client.WithHeader("X-Organization-ID", user.Bootstrap.DefaultOrganizationID)

	// Simulate a legacy org: the default flow was never provisioned (rename + archive the current
	// one). Renaming avoids the (organization_id, name) UNIQUE index, and archiving avoids the
	// Append-Only trigger on workflow_versions which correctly forbids DELETE. The built-in
	// development preset workflow shares the table, so give each archived row a unique name.
	if _, err := db.Exec(ctx,
		`UPDATE workflow_templates SET status = 'archived', name = 'Legacy Flow ' || id, seed_key = NULL WHERE organization_id = ?`,
		user.Bootstrap.DefaultOrganizationID); err != nil {
		t.Fatalf("archive templates: %v", err)
	}
	empty := scoped.GetJSON("/api/v1/workflows").AssertOK()
	if strings.Contains(empty.Body, `"id"`) {
		t.Fatalf("expected empty workflow list, got %s", empty.Body)
	}

	// Login runs EnsureAutoProvision again -> idempotent backfill.
	client.PostJSON("/api/v1/auth/login", map[string]string{
		"email":    "backfill@mosaic.dev",
		"password": "password123",
	}).AssertOK()

	after := scoped.GetJSON("/api/v1/workflows").AssertOK()
	if !strings.Contains(after.Body, "默认调研流程") {
		t.Fatalf("backfill did not recreate the default workflow: %s", after.Body)
	}
}

// TestV14FirstRunDefaultSeedNamesZhCN locks the stage-1 Chinese copy written by
// auto-provision into the main tables (names/descriptions only; version payloads stay untouched).
func TestV14FirstRunDefaultSeedNamesZhCN(t *testing.T) {
	client := tests.New(t)
	user := registerUser(t, client, "SeedCheck", "seed-check@mosaic.dev", "password123")
	scoped := client.WithHeader("X-Organization-ID", user.Bootstrap.DefaultOrganizationID)

	checks := []struct {
		path string
		want string
	}{
		{"/api/v1/organizations", "SeedCheck的组织"},
		{"/api/v1/workspaces", "默认工作区"},
		{"/api/v1/projects", "默认项目"},
		{"/api/v1/projects", "自动创建的默认项目，用于承载任务、仓库与项目资料。"},
		{"/api/v1/agents", "默认调研智能体"},
		{"/api/v1/agents", "自动创建，用于快速提问和调研任务。"},
		{"/api/v1/teams", "默认调研智能体团队"},
		{"/api/v1/teams", "自动创建的默认智能体团队。"},
		{"/api/v1/workflows", "默认调研流程"},
		{"/api/v1/workflows", "自动创建的零配置流程：规划 → 调研 → 报告 → 人工确认。"},
	}
	for _, c := range checks {
		res := scoped.GetJSON(c.path).AssertOK()
		if !strings.Contains(res.Body, c.want) {
			t.Fatalf("%s missing %q: %s", c.path, c.want, res.Body)
		}
	}
}
