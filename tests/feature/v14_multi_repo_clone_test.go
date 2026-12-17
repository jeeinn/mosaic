package feature_test

import (
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"go.laravel.com/db"

	"mosaic/tests"
)

func TestV14MultiRepoDevelopmentClone(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Fatal("git is required")
	}
	t.Setenv("MOSAIC_ALLOW_FILE_GIT", "1")
	client := tests.New(t)
	user := registerUser(t, client, "MultiRepo", "multi-repo@mosaic.dev", "password123")

	repoA := initLocalGitRepo(t)
	repoB := initLocalGitRepo(t)
	devProj := createDevelopmentProject(t, client, user.Bootstrap.DefaultWorkspaceID)

	r1 := client.PostJSON("/api/v1/project-repos", map[string]string{
		"project_id": devProj,
		"clone_url":  repoA,
	}).AssertStatus(http.StatusCreated)
	r2 := client.PostJSON("/api/v1/project-repos", map[string]string{
		"project_id": devProj,
		"clone_url":  repoB,
	}).AssertStatus(http.StatusCreated)
	var first, second struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(decodeEnv(t, r1.Body).Data, &first)
	_ = json.Unmarshal(decodeEnv(t, r2.Body).Data, &second)
	if first.ID == "" || second.ID == "" {
		t.Fatalf("repo ids missing: %s / %s", r1.Body, r2.Body)
	}

	subRes := client.PostJSON("/api/v1/development/team-missions", map[string]string{
		"topic":      "multi-repo patch",
		"project_id": devProj,
	}).AssertStatus(http.StatusAccepted)
	var subOut struct {
		MissionRun struct {
			ID string `json:"id"`
		} `json:"mission_run"`
	}
	_ = json.Unmarshal(decodeEnv(t, subRes.Body).Data, &subOut)

	pausedRes := client.GetJSON("/api/v1/mission-runs/" + subOut.MissionRun.ID).AssertOK()
	var paused struct {
		MissionRun struct {
			Status string `json:"status"`
			ID     string `json:"id"`
		} `json:"mission_run"`
		Mission struct {
			ProjectID string `json:"project_id"`
		} `json:"mission"`
	}
	_ = json.Unmarshal(decodeEnv(t, pausedRes.Body).Data, &paused)
	if paused.MissionRun.Status != "waiting_approval" {
		t.Fatalf("status %q body %s", paused.MissionRun.Status, pausedRes.Body)
	}

	// Orchestrator TenantContext.WorkspaceID may be empty; filepath.Join skips empty segments.
	root := filepath.Join("storage", "clones", paused.Mission.ProjectID, paused.MissionRun.ID)
	primaryMarker, err := os.ReadFile(filepath.Join(root, ".primary"))
	if err != nil {
		t.Fatalf("primary marker under %s: %v", root, err)
	}
	primaryID := strings.TrimSpace(string(primaryMarker))
	if primaryID != first.ID {
		t.Fatalf("primary want %s got %s", first.ID, primaryID)
	}
	for _, id := range []string{first.ID, second.ID} {
		gitDir := filepath.Join(root, id, ".git")
		if _, err := os.Stat(gitDir); err != nil {
			t.Fatalf("missing clone for %s: %v (root=%s)", id, err, root)
		}
	}

	count, err := db.SelectOne[int64](client.Context(), `SELECT COUNT(*) FROM project_repos WHERE organization_id = ? AND project_id = ?`, user.Bootstrap.DefaultOrganizationID, devProj)
	if err != nil || count != 2 {
		t.Fatalf("project_repos count=%d err=%v", count, err)
	}
}
