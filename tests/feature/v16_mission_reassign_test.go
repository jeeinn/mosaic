package feature_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"go.laravel.com/laraveltest"

	"mosaic/tests"
)

// report role is what triggers the mock's artifact.markdown.create turn ([Research] prompt prefix).
func createReportWorkflow(t *testing.T, scoped *laraveltest.Client, agentID, name string) string {
	t.Helper()
	created := scoped.PostJSON("/api/v1/workflows", map[string]any{
		"name":        name,
		"description": "research + report",
		"stages": []map[string]any{
			{"name": "调研", "required": true, "stage_role": "research", "agent_id": agentID},
			{"name": "报告", "required": true, "stage_role": "report", "agent_id": agentID},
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
	return wf.Template.ID
}

// V1.6 backfill: PATCH /missions/{mission} reassigns a mission to another project;
// artifacts follow, derived_from and context refs block the move (AC-18).
func TestV16MissionReassignProject(t *testing.T) {
	client := tests.New(t)
	user := registerUser(t, client, "MoveOwner", "move-owner@mosaic.dev", "password123")
	scoped := client.WithHeader("X-Organization-ID", user.Bootstrap.DefaultOrganizationID)

	created := scoped.PostJSON("/api/v1/projects", map[string]any{
		"workspace_id": user.Bootstrap.DefaultWorkspaceID,
		"kind":         "research",
		"name":         "归档项目",
	}).AssertStatus(http.StatusCreated)
	var projB struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(decodeEnv(t, created.Body).Data, &projB); err != nil {
		t.Fatalf("decode project: %v", err)
	}

	wfID := createReportWorkflow(t, scoped, user.Bootstrap.DefaultAgentID, "补挂验证流A")
	runID := submitTeamMission(t, scoped, user.Bootstrap.DefaultProjectID, wfID, "补挂前的任务")
	body := scoped.GetJSON("/api/v1/mission-runs/" + runID).AssertOK().Body
	var detail struct {
		MissionRun struct {
			MissionID string `json:"mission_id"`
		} `json:"mission_run"`
	}
	if err := json.Unmarshal(decodeEnv(t, body).Data, &detail); err != nil {
		t.Fatalf("decode run: %v", err)
	}
	msnID := detail.MissionRun.MissionID

	// Sanity: the run produced an artifact under the original project.
	inOld := scoped.GetJSON("/api/v1/artifacts?project_id=" + user.Bootstrap.DefaultProjectID).AssertOK()
	if !strings.Contains(inOld.Body, "research-report.md") {
		t.Fatalf("expected a mock report artifact before the move: %s", inOld.Body)
	}

	// Move to project B; the run's artifacts must follow.
	patched := scoped.PatchJSON("/api/v1/missions/"+msnID, map[string]string{"project_id": projB.ID}).AssertOK()
	if !strings.Contains(patched.Body, projB.ID) {
		t.Fatalf("mission must carry the new project: %s", patched.Body)
	}
	inB := scoped.GetJSON("/api/v1/artifacts?project_id=" + projB.ID).AssertOK()
	var arts struct {
		Items []struct {
			ProjectID string `json:"project_id"`
		} `json:"items"`
	}
	if err := json.Unmarshal(decodeEnv(t, inB.Body).Data, &arts); err != nil {
		t.Fatalf("decode artifacts: %v", err)
	}
	if len(arts.Items) == 0 {
		t.Fatalf("artifacts must follow the mission to project B: %s", inB.Body)
	}
	for _, a := range arts.Items {
		if a.ProjectID != projB.ID {
			t.Fatalf("artifact project not updated: %+v", a)
		}
	}

	// Same project is a no-op; empty target is rejected.
	scoped.PatchJSON("/api/v1/missions/"+msnID, map[string]string{"project_id": projB.ID}).AssertOK()
	scoped.PatchJSON("/api/v1/missions/"+msnID, map[string]string{"project_id": "  "}).AssertStatus(http.StatusBadRequest)
	scoped.PatchJSON("/api/v1/missions/"+msnID, map[string]string{"project_id": "prj_missing"}).AssertStatus(http.StatusNotFound)
}

func TestV16MissionReassignDenied(t *testing.T) {
	client := tests.New(t)
	user := registerUser(t, client, "MoveOwner2", "move-owner2@mosaic.dev", "password123")
	scoped := client.WithHeader("X-Organization-ID", user.Bootstrap.DefaultOrganizationID)

	created := scoped.PostJSON("/api/v1/projects", map[string]any{
		"workspace_id": user.Bootstrap.DefaultWorkspaceID,
		"kind":         "research",
		"name":         "目标项目",
	}).AssertStatus(http.StatusCreated)
	var projB struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(decodeEnv(t, created.Body).Data, &projB); err != nil {
		t.Fatalf("decode project: %v", err)
	}
	wfID := createReportWorkflow(t, scoped, user.Bootstrap.DefaultAgentID, "补挂验证流B")

	// Child mission created with derived_from cannot move; neither can the parent.
	parent := scoped.PostJSON("/api/v1/team-missions", map[string]any{
		"project_id":           user.Bootstrap.DefaultProjectID,
		"goal":                 "父任务",
		"execute_now":          false,
		"entry_source":         "wizard",
		"workflow_template_id": wfID,
	}).AssertStatus(http.StatusCreated)
	var parentBody struct {
		Mission struct {
			ID string `json:"id"`
		} `json:"mission"`
	}
	if err := json.Unmarshal(decodeEnv(t, parent.Body).Data, &parentBody); err != nil {
		t.Fatalf("decode parent: %v", err)
	}
	child := scoped.PostJSON("/api/v1/team-missions", map[string]any{
		"project_id":              user.Bootstrap.DefaultProjectID,
		"goal":                    "延续任务",
		"execute_now":             false,
		"entry_source":            "wizard",
		"derived_from_mission_id": parentBody.Mission.ID,
		"workflow_template_id":    wfID,
	}).AssertStatus(http.StatusCreated)
	var childBody struct {
		Mission struct {
			ID string `json:"id"`
		} `json:"mission"`
	}
	if err := json.Unmarshal(decodeEnv(t, child.Body).Data, &childBody); err != nil {
		t.Fatalf("decode child: %v", err)
	}

	// The parent must report derived children so the UI hides the reassign control too
	// (server refuses both directions; the button used to leak on the parent side).
	pctx := scoped.GetJSON("/api/v1/missions/" + parentBody.Mission.ID + "/context").AssertOK()
	if !strings.Contains(pctx.Body, `"has_derived_children":true`) {
		t.Fatalf("parent must report derived children: %s", pctx.Body)
	}
	cctx := scoped.GetJSON("/api/v1/missions/" + childBody.Mission.ID + "/context").AssertOK()
	if !strings.Contains(cctx.Body, `"has_derived_children":false`) || !strings.Contains(cctx.Body, `"derived_from"`) {
		t.Fatalf("child view must show derived_from without children: %s", cctx.Body)
	}

	scoped.PatchJSON("/api/v1/missions/"+childBody.Mission.ID, map[string]string{"project_id": projB.ID}).
		AssertStatus(http.StatusBadRequest)
	scoped.PatchJSON("/api/v1/missions/"+parentBody.Mission.ID, map[string]string{"project_id": projB.ID}).
		AssertStatus(http.StatusBadRequest)

	// A mission with context refs cannot move either.
	doc := scoped.PostJSON("/api/v1/documents", map[string]string{
		"project_id": user.Bootstrap.DefaultProjectID,
		"title":      "钉住资料",
		"content":    "用于钉住任务",
	}).AssertStatus(http.StatusCreated)
	var docBody struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(decodeEnv(t, doc.Body).Data, &docBody); err != nil {
		t.Fatalf("decode doc: %v", err)
	}
	pinned := scoped.PostJSON("/api/v1/team-missions", map[string]any{
		"project_id":           user.Bootstrap.DefaultProjectID,
		"goal":                 "带引用的任务",
		"execute_now":          false,
		"entry_source":         "wizard",
		"workflow_template_id": wfID,
		"context_refs":         []map[string]string{{"source_type": "document", "source_id": docBody.ID}},
	}).AssertStatus(http.StatusCreated)
	var pinnedBody struct {
		Mission struct {
			ID string `json:"id"`
		} `json:"mission"`
	}
	if err := json.Unmarshal(decodeEnv(t, pinned.Body).Data, &pinnedBody); err != nil {
		t.Fatalf("decode pinned: %v", err)
	}
	scoped.PatchJSON("/api/v1/missions/"+pinnedBody.Mission.ID, map[string]string{"project_id": projB.ID}).
		AssertStatus(http.StatusBadRequest)

	// Cross-tenant reassignment is not found.
	client.PostJSON("/api/v1/auth/logout", nil).AssertOK()
	stranger := registerUser(t, client, "MoveStranger", "move-stranger@mosaic.dev", "password123")
	str := client.WithHeader("X-Organization-ID", stranger.Bootstrap.DefaultOrganizationID)
	str.PatchJSON("/api/v1/missions/"+pinnedBody.Mission.ID, map[string]string{"project_id": stranger.Bootstrap.DefaultProjectID}).
		AssertStatus(http.StatusNotFound)
}
