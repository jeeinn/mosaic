package feature_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"mosaic/tests"
)

// AC-20 / D1: workspace rename, project archive/unarchive, delete-only-while-empty.
func TestV16WorkspaceRenameAndProjectArchiveDelete(t *testing.T) {
	client := tests.New(t)
	user := registerUser(t, client, "AdminOps", "admin-ops@mosaic.dev", "password123")
	scoped := client.WithHeader("X-Organization-ID", user.Bootstrap.DefaultOrganizationID)

	// 1. Workspace rename.
	renamed := scoped.PatchJSON("/api/v1/workspaces/"+user.Bootstrap.DefaultWorkspaceID, map[string]string{"name": "重命名后的工作区"}).AssertOK()
	if !strings.Contains(renamed.Body, "重命名后的工作区") {
		t.Fatalf("workspace rename: %s", renamed.Body)
	}
	scoped.PatchJSON("/api/v1/workspaces/"+user.Bootstrap.DefaultWorkspaceID, map[string]string{"name": "  "}).AssertStatus(http.StatusBadRequest)

	// 2. Empty project can be deleted (D1).
	created := scoped.PostJSON("/api/v1/projects", map[string]string{
		"workspace_id": user.Bootstrap.DefaultWorkspaceID,
		"kind":         "general",
		"name":         "空项目可删",
	}).AssertStatus(http.StatusCreated)
	var proj struct {
		ID     string `json:"id"`
		Status string `json:"status"`
	}
	if err := json.Unmarshal(decodeEnv(t, created.Body).Data, &proj); err != nil {
		t.Fatalf("decode project: %v", err)
	}
	if proj.Status != "active" {
		t.Fatalf("new project status = %q, want active", proj.Status)
	}
	scoped.Delete("/api/v1/projects/" + proj.ID).AssertOK()

	// 3. Default project refuses delete even while empty (bootstrap anchor);
	//    non-empty projects refuse delete with an archive hint.
	guarded := scoped.Delete("/api/v1/projects/" + user.Bootstrap.DefaultProjectID).AssertStatus(http.StatusConflict)
	if !strings.Contains(guarded.Body, "archive") {
		t.Fatalf("default project delete should hint archive: %s", guarded.Body)
	}
	scoped.PostJSON("/api/v1/research/missions", map[string]string{"topic": "填充默认项目"}).AssertStatus(http.StatusAccepted)
	notEmpty := scoped.Delete("/api/v1/projects/" + user.Bootstrap.DefaultProjectID).AssertStatus(http.StatusConflict)
	if !strings.Contains(notEmpty.Body, "archive") {
		t.Fatalf("delete non-empty should hint archive: %s", notEmpty.Body)
	}

	// 4. Archive blocks new missions; unarchive restores.
	archived := scoped.PostJSON("/api/v1/projects/"+user.Bootstrap.DefaultProjectID+"/archive", map[string]any{}).AssertOK()
	if !strings.Contains(archived.Body, `"status":"archived"`) {
		t.Fatalf("archive: %s", archived.Body)
	}
	scoped.PostJSON("/api/v1/research/missions", map[string]string{"topic": "归档后不得新建"}).AssertStatus(http.StatusConflict)
	un := scoped.PostJSON("/api/v1/projects/"+user.Bootstrap.DefaultProjectID+"/unarchive", map[string]any{}).AssertOK()
	if !strings.Contains(un.Body, `"status":"active"`) {
		t.Fatalf("unarchive: %s", un.Body)
	}
	scoped.PostJSON("/api/v1/research/missions", map[string]string{"topic": "恢复后可新建"}).AssertStatus(http.StatusAccepted)

	// 5. Cross-tenant rename/archive/delete all 404.
	other := registerUser(t, client, "OtherOrg", "other-org@mosaic.dev", "password123")
	alien := client.WithHeader("X-Organization-ID", other.Bootstrap.DefaultOrganizationID)
	alien.PatchJSON("/api/v1/workspaces/"+user.Bootstrap.DefaultWorkspaceID, map[string]string{"name": "x"}).
		AssertStatus(http.StatusNotFound)
	alien.PostJSON("/api/v1/projects/"+user.Bootstrap.DefaultProjectID+"/archive", map[string]any{}).
		AssertStatus(http.StatusNotFound)
	alien.Delete("/api/v1/projects/" + user.Bootstrap.DefaultProjectID).AssertStatus(http.StatusNotFound)
}
