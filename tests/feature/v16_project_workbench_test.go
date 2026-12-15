package feature_test

import (
	"encoding/json"
	"net/http"
	"testing"

	"mosaic/tests"
)

// V1.6-A: project workbench — PATCH name/description, project_id list filters,
// permission + cross-tenant negatives (ROADMAP §3.9 acceptance, AC-15).
func TestV16ProjectWorkbenchUpdateAndFilters(t *testing.T) {
	client := tests.New(t)
	user := registerUser(t, client, "WorkbenchOwner", "wb-owner@mosaic.dev", "password123")
	scoped := client.WithHeader("X-Organization-ID", user.Bootstrap.DefaultOrganizationID)

	// PATCH name/description; a kind field in the payload must be ignored (immutable).
	patchRes := scoped.PatchJSON("/api/v1/projects/"+user.Bootstrap.DefaultProjectID, map[string]any{
		"name":        "重构工作台",
		"description": "V1.6-A 工作台验证",
		"kind":        "content",
	}).AssertOK()
	var proj struct {
		Kind        string `json:"kind"`
		Name        string `json:"name"`
		Description string `json:"description"`
	}
	if err := json.Unmarshal(decodeEnv(t, patchRes.Body).Data, &proj); err != nil {
		t.Fatalf("decode project: %v", err)
	}
	if proj.Kind == "content" {
		t.Fatalf("kind must stay immutable, got %s", proj.Kind)
	}
	if proj.Name != "重构工作台" || proj.Description != "V1.6-A 工作台验证" {
		t.Fatalf("patch not applied: %+v", proj)
	}

	// Empty name is rejected.
	scoped.PatchJSON("/api/v1/projects/"+user.Bootstrap.DefaultProjectID, map[string]any{"name": "  "}).
		AssertStatus(http.StatusBadRequest)

	// Second project + one mission in each project.
	created := scoped.PostJSON("/api/v1/projects", map[string]any{
		"workspace_id": user.Bootstrap.DefaultWorkspaceID,
		"kind":         "research",
		"name":         "第二项目",
	}).AssertStatus(http.StatusCreated)
	var projB struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(decodeEnv(t, created.Body).Data, &projB); err != nil {
		t.Fatalf("decode project B: %v", err)
	}

	wfRes := scoped.GetJSON("/api/v1/workflows").AssertOK()
	var wfList struct {
		Items []struct {
			ID string `json:"id"`
		} `json:"items"`
	}
	if err := json.Unmarshal(decodeEnv(t, wfRes.Body).Data, &wfList); err != nil {
		t.Fatalf("decode workflows: %v", err)
	}
	if len(wfList.Items) == 0 {
		t.Fatal("expected the auto-provisioned default workflow")
	}
	wfID := wfList.Items[0].ID

	submitTeamMission(t, scoped, user.Bootstrap.DefaultProjectID, wfID, "工作台过滤 A")
	submitTeamMission(t, scoped, projB.ID, wfID, "工作台过滤 B")

	// Missions filter: only the requested project comes back.
	missRes := scoped.GetJSON("/api/v1/missions?project_id=" + projB.ID).AssertOK()
	var missPage struct {
		Items []struct {
			ID        string `json:"id"`
			ProjectID string `json:"project_id"`
		} `json:"items"`
		Total int `json:"total"`
	}
	if err := json.Unmarshal(decodeEnv(t, missRes.Body).Data, &missPage); err != nil {
		t.Fatalf("decode missions: %v", err)
	}
	if missPage.Total == 0 {
		t.Fatal("expected at least one mission in project B")
	}
	for _, m := range missPage.Items {
		if m.ProjectID != projB.ID {
			t.Fatalf("project filter leaked mission %s (project %s)", m.ID, m.ProjectID)
		}
	}

	// Artifacts filter: same isolation for deliverables.
	artRes := scoped.GetJSON("/api/v1/artifacts?project_id=" + projB.ID).AssertOK()
	var artList struct {
		Items []struct {
			ID        string `json:"id"`
			ProjectID string `json:"project_id"`
		} `json:"items"`
	}
	if err := json.Unmarshal(decodeEnv(t, artRes.Body).Data, &artList); err != nil {
		t.Fatalf("decode artifacts: %v", err)
	}
	for _, a := range artList.Items {
		if a.ProjectID != projB.ID {
			t.Fatalf("artifact filter leaked %s (project %s)", a.ID, a.ProjectID)
		}
	}

	// Workbench page renders for the owner.
	scoped.Get("/projects/" + user.Bootstrap.DefaultProjectID).AssertOK().AssertInertia("Projects/Show")
}

// Negative cases: a member may not edit project basics; another tenant cannot see or edit it.
func TestV16ProjectWorkbenchUpdateDenied(t *testing.T) {
	client := tests.New(t)
	owner := registerUser(t, client, "WbOwner2", "wb-owner2@mosaic.dev", "password123")
	client.PostJSON("/api/v1/auth/logout", nil).AssertOK()
	registerUser(t, client, "WbMember", "wb-member@mosaic.dev", "password123")
	client.PostJSON("/api/v1/auth/logout", nil).AssertOK()

	client.PostJSON("/api/v1/auth/login", map[string]string{"email": "wb-owner2@mosaic.dev", "password": "password123"}).AssertOK()
	client.PostJSON("/api/v1/members", map[string]string{"email": "wb-member@mosaic.dev", "role": "member"}).
		AssertStatus(http.StatusCreated)

	// Member role: PATCH is refused (CanManageMembers gate).
	client.PostJSON("/api/v1/auth/logout", nil).AssertOK()
	client.PostJSON("/api/v1/auth/login", map[string]string{"email": "wb-member@mosaic.dev", "password": "password123"}).AssertOK()
	mem := client.WithHeader("X-Organization-ID", owner.Bootstrap.DefaultOrganizationID)
	mem.PatchJSON("/api/v1/projects/"+owner.Bootstrap.DefaultProjectID, map[string]any{"name": "hacked"}).
		AssertStatus(http.StatusForbidden)

	// Cross-tenant: the project id is not found in another organization.
	client.PostJSON("/api/v1/auth/logout", nil).AssertOK()
	stranger := registerUser(t, client, "WbStranger", "wb-stranger@mosaic.dev", "password123")
	str := client.WithHeader("X-Organization-ID", stranger.Bootstrap.DefaultOrganizationID)
	str.PatchJSON("/api/v1/projects/"+owner.Bootstrap.DefaultProjectID, map[string]any{"name": "stolen"}).
		AssertStatus(http.StatusNotFound)

	listRes := str.GetJSON("/api/v1/projects").AssertOK()
	var list struct {
		Items []struct {
			ID string `json:"id"`
		} `json:"items"`
	}
	if err := json.Unmarshal(decodeEnv(t, listRes.Body).Data, &list); err != nil {
		t.Fatalf("decode projects: %v", err)
	}
	for _, p := range list.Items {
		if p.ID == owner.Bootstrap.DefaultProjectID {
			t.Fatal("cross-tenant project must not appear in the list")
		}
	}
}
