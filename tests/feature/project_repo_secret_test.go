package feature_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"mosaic/tests"
)

// TestProjectRepoReadOnlySecretBinding covers private-repo read-only Secret binding:
// valid bind, response has no plaintext, cross-tenant secret rejected, public repo still works.
func TestProjectRepoReadOnlySecretBinding(t *testing.T) {
	client := tests.New(t)
	user := registerUser(t, client, "RepoSecretUser", "repo-secret@mosaic.dev", "password123")
	devProj := createDevelopmentProject(t, client, user.Bootstrap.DefaultWorkspaceID)

	plain := "ghp_readonly_test_token_never_leak_xyz"
	secRes := client.PostJSON("/api/v1/secrets", map[string]string{
		"name":          "github-readonly",
		"provider_type": "openai",
		"value":         plain,
	}).AssertStatus(http.StatusCreated)
	var secData struct {
		SecretID      string `json:"secret_id"`
		MaskedPreview string `json:"masked_preview"`
	}
	_ = json.Unmarshal(decodeEnv(t, secRes.Body).Data, &secData)
	if secData.SecretID == "" {
		t.Fatal("missing secret_id")
	}
	if strings.Contains(secRes.Body, plain) {
		t.Fatalf("secret create leaked plaintext: %s", secRes.Body)
	}

	t.Setenv("MOSAIC_ALLOW_FILE_GIT", "1")
	repoURL := "https://github.com/acme/private-demo.git"

	created := client.PostJSON("/api/v1/project-repos", map[string]string{
		"project_id": devProj,
		"clone_url":  repoURL,
		"secret_id":  secData.SecretID,
	}).AssertStatus(http.StatusCreated)
	if strings.Contains(created.Body, plain) {
		t.Fatalf("project-repo create leaked plaintext: %s", created.Body)
	}
	var repo struct {
		ID       string `json:"id"`
		CloneURL string `json:"clone_url"`
		SecretID string `json:"secret_id"`
	}
	_ = json.Unmarshal(decodeEnv(t, created.Body).Data, &repo)
	if repo.SecretID != secData.SecretID || repo.CloneURL != repoURL {
		t.Fatalf("unexpected repo payload: %+v", repo)
	}

	list := client.GetJSON("/api/v1/project-repos?project_id=" + devProj).AssertOK()
	if strings.Contains(list.Body, plain) {
		t.Fatalf("project-repo list leaked plaintext: %s", list.Body)
	}
	if !strings.Contains(list.Body, secData.SecretID) {
		t.Fatalf("list missing secret_id: %s", list.Body)
	}

	// Cross-tenant: second org user cannot bind first org's secret_id.
	clientB := tests.New(t)
	userB := registerUser(t, clientB, "RepoSecretUserB", "repo-secret-b@mosaic.dev", "password123")
	devProjB := createDevelopmentProject(t, clientB, userB.Bootstrap.DefaultWorkspaceID)
	clientB.PostJSON("/api/v1/project-repos", map[string]string{
		"project_id": devProjB,
		"clone_url":  "https://github.com/acme/other.git",
		"secret_id":  secData.SecretID,
	}).AssertStatus(http.StatusNotFound)

	// Public repo without secret still OK.
	client.PostJSON("/api/v1/project-repos", map[string]string{
		"project_id": devProj,
		"clone_url":  "https://github.com/acme/public-demo.git",
	}).AssertStatus(http.StatusCreated)

	// Invalid secret_id rejected.
	client.PostJSON("/api/v1/project-repos", map[string]string{
		"project_id": devProj,
		"clone_url":  "https://github.com/acme/bad-secret.git",
		"secret_id":  "sec_does_not_exist",
	}).AssertStatus(http.StatusNotFound)
}
