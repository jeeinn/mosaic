package feature_test

import (
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"

	"mosaic/tests"
)

// TestV11DevelopmentSceneAC12c verifies PRD.md Demo B / AC-12c:
// registered project repo -> read-only clone -> 4 agents -> change.patch -> human approval -> download.
func TestV11DevelopmentSceneAC12c(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Fatal("git is required for the read-only clone")
	}
	t.Setenv("MOSAIC_ALLOW_FILE_GIT", "1")
	client := tests.New(t)
	user := registerUser(t, client, "DevUser", "dev-b@mosaic.dev", "password123")

	client.PostJSON("/api/v1/development/team-missions", map[string]string{
		"topic":    "add a health check",
		"repo_url": "https://github.com/acme/repo.git",
	}).AssertStatus(http.StatusBadRequest)

	client.PostJSON("/api/v1/development/team-missions", map[string]string{
		"topic": "add a health check",
	}).AssertStatus(http.StatusBadRequest)

	devProj := createDevelopmentProject(t, client, user.Bootstrap.DefaultWorkspaceID)

	client.PostJSON("/api/v1/development/team-missions", map[string]string{
		"topic":      "add a health check",
		"project_id": devProj,
	}).AssertStatus(http.StatusBadRequest)

	client.PostJSON("/api/v1/project-repos", map[string]string{
		"project_id": devProj,
		"clone_url":  "file:///C:/no-such-mosaic-repo-ac12c",
	}).AssertStatus(http.StatusCreated)

	badRes := client.PostJSON("/api/v1/development/team-missions", map[string]string{
		"topic":      "add a health check",
		"project_id": devProj,
	}).AssertStatus(http.StatusAccepted)
	var badOut struct {
		MissionRun struct {
			ID string `json:"id"`
		} `json:"mission_run"`
	}
	_ = json.Unmarshal(decodeEnv(t, badRes.Body).Data, &badOut)
	failed := client.GetJSON("/api/v1/mission-runs/" + badOut.MissionRun.ID).AssertOK()
	if !strings.Contains(failed.Body, `"status":"failed"`) {
		t.Fatalf("missing repo should fail the run: %s", failed.Body)
	}

	topic := "为健康检查增加测试"
	repo := initLocalGitRepo(t)
	devProjOK := createDevelopmentProject(t, client, user.Bootstrap.DefaultWorkspaceID)
	client.PostJSON("/api/v1/project-repos", map[string]string{
		"project_id": devProjOK,
		"clone_url":  repo,
	}).AssertStatus(http.StatusCreated)

	client.PostJSON("/api/v1/events", map[string]any{
		"event_type": "mission_intent",
		"payload":    map[string]any{"scene_type": "development"},
	}).AssertStatus(http.StatusCreated)

	subRes := client.PostJSON("/api/v1/development/team-missions", map[string]string{
		"topic":      topic,
		"project_id": devProjOK,
	}).AssertStatus(http.StatusAccepted)
	var subOut struct {
		MissionRun struct {
			ID string `json:"id"`
		} `json:"mission_run"`
	}
	_ = json.Unmarshal(decodeEnv(t, subRes.Body).Data, &subOut)

	pausedRes := client.GetJSON("/api/v1/mission-runs/" + subOut.MissionRun.ID).AssertOK()
	var paused struct {
		Mission struct {
			ProjectID string `json:"project_id"`
		} `json:"mission"`
		MissionRun struct {
			Status string `json:"status"`
		} `json:"mission_run"`
		WorkItems []struct {
			StageName string `json:"stage_name"`
		} `json:"work_items"`
		Executions []struct {
			AgentVersionID string `json:"agent_version_id"`
		} `json:"executions"`
		Approvals []struct {
			ID     string `json:"id"`
			Status string `json:"status"`
		} `json:"approvals"`
		Artifacts []struct {
			ID           string `json:"id"`
			Name         string `json:"name"`
			ArtifactType string `json:"artifact_type"`
		} `json:"artifacts"`
		Integrity struct {
			Verified bool     `json:"verified"`
			Issues   []string `json:"issues"`
		} `json:"integrity"`
	}
	_ = json.Unmarshal(decodeEnv(t, pausedRes.Body).Data, &paused)
	if paused.MissionRun.Status != "waiting_approval" {
		t.Fatalf("development status %q body %s", paused.MissionRun.Status, pausedRes.Body)
	}
	if paused.Mission.ProjectID != devProjOK {
		t.Fatalf("development mission should use selected project, got %q want %q", paused.Mission.ProjectID, devProjOK)
	}
	kind, err := db.SelectOne[string](client.Context(), `SELECT kind FROM projects WHERE organization_id = ? AND id = ?`, user.Bootstrap.DefaultOrganizationID, paused.Mission.ProjectID)
	if err != nil || kind != "development" {
		t.Fatalf("project kind %q err=%v", kind, err)
	}
	repoCount, err := db.SelectOne[int64](client.Context(), `SELECT COUNT(*) FROM project_repos WHERE organization_id = ? AND project_id = ? AND clone_url = ?`, user.Bootstrap.DefaultOrganizationID, paused.Mission.ProjectID, repo)
	if err != nil || repoCount != 1 {
		t.Fatalf("project_repos count %d err=%v", repoCount, err)
	}
	defaultKind, err := db.SelectOne[string](client.Context(), `SELECT kind FROM projects WHERE organization_id = ? AND id = ?`, user.Bootstrap.DefaultOrganizationID, user.Bootstrap.DefaultProjectID)
	if err != nil || defaultKind != "research" {
		t.Fatalf("default project kind %q err=%v", defaultKind, err)
	}
	stages := map[string]bool{}
	for _, wi := range paused.WorkItems {
		stages[wi.StageName] = true
	}
	for _, name := range []string{"team", "develop", "test", "review", "synthesis"} {
		if !stages[name] {
			t.Fatalf("missing stage %s in %+v", name, paused.WorkItems)
		}
	}
	agents := map[string]bool{}
	for _, ex := range paused.Executions {
		agents[ex.AgentVersionID] = true
	}
	if len(agents) != 4 || len(paused.Approvals) != 1 || !paused.Integrity.Verified {
		t.Fatalf("agents=%d approvals=%+v integrity=%+v", len(agents), paused.Approvals, paused.Integrity)
	}
	if len(paused.Artifacts) != 1 || paused.Artifacts[0].ArtifactType != "code_patch" {
		t.Fatalf("artifact %+v", paused.Artifacts)
	}
	assertArtifactNameShape(t, paused.Artifacts[0].Name, "patch")

	// P0-2: push while waiting_approval must be rejected (Human Gate).
	client.PostJSON("/api/v1/mission-runs/"+subOut.MissionRun.ID+"/vcs-push", map[string]any{}).
		AssertForbidden()

	body := client.Get("/api/v1/artifacts/" + paused.Artifacts[0].ID + "/download").AssertOK().Body
	for _, want := range []string{topic, "变更说明", "diff --git"} {
		if !strings.Contains(body, want) {
			t.Fatalf("patch missing %q\n%s", want, body)
		}
	}
	if strings.Contains(body, "git push") {
		t.Fatalf("patch contains a push instruction")
	}

	client.PostJSON("/api/v1/approvals/"+paused.Approvals[0].ID+"/decide", map[string]string{
		"decision": "approved",
	}).AssertOK()
	finalRes := client.GetJSON("/api/v1/mission-runs/" + subOut.MissionRun.ID).AssertOK()
	var final struct {
		MissionRun struct {
			Status string `json:"status"`
		} `json:"mission_run"`
		Integrity struct {
			Verified         bool `json:"verified"`
			CheckedEntries   int  `json:"checked_entries"`
			CheckedArtifacts int  `json:"checked_artifacts"`
		} `json:"integrity"`
	}
	_ = json.Unmarshal(decodeEnv(t, finalRes.Body).Data, &final)
	if final.MissionRun.Status != "completed" || !final.Integrity.Verified || final.Integrity.CheckedEntries != 9 || final.Integrity.CheckedArtifacts != 1 {
		t.Fatalf("completion %+v status=%s", final.Integrity, final.MissionRun.Status)
	}
}

func createDevelopmentProject(t *testing.T, client *laraveltest.Client, workspaceID string) string {
	t.Helper()
	res := client.PostJSON("/api/v1/projects", map[string]string{
		"workspace_id": workspaceID,
		"kind":         "development",
		"name":         "Dev " + sharedSuffix(t),
		"description":  "test development project",
	}).AssertStatus(http.StatusCreated)
	var out struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(decodeEnv(t, res.Body).Data, &out)
	if out.ID == "" {
		t.Fatalf("empty project id: %s", res.Body)
	}
	return out.ID
}

func sharedSuffix(t *testing.T) string {
	t.Helper()
	return strings.ReplaceAll(t.Name(), "/", "-")
}

func initLocalGitRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	git("init")
	git("config", "user.email", "test@mosaic.local")
	git("config", "user.name", "mosaic-test")
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("hello\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/devrepo\n\ngo 1.22\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "ok_test.go"), []byte("package devrepo\nimport \"testing\"\nfunc TestOK(t *testing.T) {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git("add", "README.md", "go.mod", "ok_test.go")
	git("commit", "-m", "init")
	p := filepath.ToSlash(dir)
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	return (&url.URL{Scheme: "file", Path: p}).String()
}
