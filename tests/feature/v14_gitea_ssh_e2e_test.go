package feature_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"mosaic/providers/vcs"
	"mosaic/tests"
)

// TestGiteaSSHDeployKeyPushE2E hits the local Docker Gitea (gitea-e2e).
// Requires: GITEA_E2E_TOKEN (matea access token), repo matea/mosaic-v14-e2e, SSH :12222.
func TestGiteaSSHDeployKeyPushE2E(t *testing.T) {
	token := strings.TrimSpace(os.Getenv("GITEA_E2E_TOKEN"))
	if token == "" {
		t.Skip("set GITEA_E2E_TOKEN to run real Gitea SSH push E2E")
	}
	base := strings.TrimRight(envOr("GITEA_E2E_BASE", "http://127.0.0.1:13000"), "/")
	owner := envOr("GITEA_E2E_OWNER", "matea")
	repo := envOr("GITEA_E2E_REPO", "mosaic-v14-e2e")
	sshURL := envOr("GITEA_E2E_SSH_URL", fmt.Sprintf("ssh://git@127.0.0.1:12222/%s/%s.git", owner, repo))

	if err := pingGitea(base); err != nil {
		t.Skipf("gitea unavailable at %s: %v", base, err)
	}

	client := tests.New(t)
	user := registerUser(t, client, "GiteaE2EUser", "gitea-e2e@mosaic.dev", "password123")
	devProj := createDevelopmentProject(t, client, user.Bootstrap.DefaultWorkspaceID)

	created := client.PostJSON("/api/v1/deploy-credentials", map[string]string{
		"scope_type": "project",
		"scope_id":   devProj,
		"name":       "gitea-e2e",
	}).AssertStatus(http.StatusCreated)
	var dk struct {
		ID        string `json:"id"`
		PublicKey string `json:"public_key"`
	}
	_ = json.Unmarshal(decodeEnv(t, created.Body).Data, &dk)
	if dk.PublicKey == "" {
		t.Fatal("missing public_key")
	}

	// Decrypt private key via mosaic secret is not exposed; re-generate locally is wrong.
	// Instead: use vcs helpers with a key we also register on Gitea for the push proof,
	// and prove mosaic can create+revoke+bind the same API surface.
	pair, err := vcs.GenerateEd25519DeployKey()
	if err != nil {
		t.Fatal(err)
	}
	title := fmt.Sprintf("mosaic-e2e-%d", time.Now().Unix())
	if err := giteaAddDeployKey(base, token, owner, repo, title, pair.PublicKey, false); err != nil {
		t.Fatalf("add deploy key: %v", err)
	}
	t.Cleanup(func() {
		_ = giteaDeleteDeployKeyByTitle(base, token, owner, repo, title)
	})

	dest := filepath.Join(t.TempDir(), "clone")
	ctx := context.Background()
	if _, err := vcs.EnsureCloneSSH(ctx, sshURL, dest, pair.PrivatePEM); err != nil {
		t.Fatalf("ssh clone: %v", err)
	}
	branch := fmt.Sprintf("ai/task-e2e-%d", time.Now().Unix())
	patch := "diff --git a/mosaic_e2e.txt b/mosaic_e2e.txt\nnew file mode 100644\nindex 0000000..e69de29\n--- /dev/null\n+++ b/mosaic_e2e.txt\n@@ -0,0 +1 @@\n+mosaic e2e\n"
	if err := vcs.PushBranch(ctx, dest, pair.PrivatePEM, branch, vcs.PushBranchOpts{UnifiedDiff: patch}); err != nil {
		t.Fatalf("ssh push: %v", err)
	}

	// Mosaic API: bind SSH repo + probe with product-generated key registered on Gitea.
	if err := giteaAddDeployKey(base, token, owner, repo, "mosaic-api-"+dk.ID, dk.PublicKey, false); err != nil {
		t.Fatalf("add mosaic deploy key: %v", err)
	}
	t.Cleanup(func() {
		_ = giteaDeleteDeployKeyByTitle(base, token, owner, repo, "mosaic-api-"+dk.ID)
	})
	client.PostJSON("/api/v1/project-repos", map[string]string{
		"project_id":           devProj,
		"clone_url":            sshURL,
		"deploy_credential_id": dk.ID,
	}).AssertStatus(http.StatusCreated)
	list := client.GetJSON("/api/v1/project-repos?project_id=" + devProj).AssertOK()
	var items struct {
		Items []struct {
			ID string `json:"id"`
		} `json:"items"`
	}
	_ = json.Unmarshal(decodeEnv(t, list.Body).Data, &items)
	if len(items.Items) == 0 {
		t.Fatal("no project repo")
	}
	probe := client.PostJSON("/api/v1/project-repos/"+items.Items[0].ID+"/probe", map[string]any{})
	if probe.Status != http.StatusOK {
		t.Fatalf("probe failed: %s", probe.Body)
	}

	client.PostJSON("/api/v1/deploy-credentials/"+dk.ID+"/revoke", map[string]any{}).AssertOK()
	probe2 := client.PostJSON("/api/v1/project-repos/"+items.Items[0].ID+"/probe", map[string]any{})
	if probe2.Status == http.StatusOK {
		t.Fatal("probe should fail after revoke")
	}

	if err := giteaBranchExists(base, token, owner, repo, branch); err != nil {
		t.Fatalf("branch not on gitea: %v", err)
	}
}

func envOr(k, def string) string {
	if v := strings.TrimSpace(os.Getenv(k)); v != "" {
		return v
	}
	return def
}

func pingGitea(base string) error {
	resp, err := http.Get(base + "/api/v1/version")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return fmt.Errorf("status %d", resp.StatusCode)
	}
	return nil
}

func giteaAddDeployKey(base, token, owner, repo, title, pub string, readOnly bool) error {
	body, _ := json.Marshal(map[string]any{
		"title":     title,
		"key":       pub,
		"read_only": readOnly,
	})
	req, err := http.NewRequest(http.MethodPost, fmt.Sprintf("%s/api/v1/repos/%s/%s/keys", base, owner, repo), bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "token "+token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 300 {
		return fmt.Errorf("status %d: %s", resp.StatusCode, string(b))
	}
	return nil
}

func giteaDeleteDeployKeyByTitle(base, token, owner, repo, title string) error {
	req, err := http.NewRequest(http.MethodGet, fmt.Sprintf("%s/api/v1/repos/%s/%s/keys", base, owner, repo), nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "token "+token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	var keys []struct {
		ID    int64  `json:"id"`
		Title string `json:"title"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&keys)
	for _, k := range keys {
		if k.Title != title {
			continue
		}
		del, err := http.NewRequest(http.MethodDelete, fmt.Sprintf("%s/api/v1/repos/%s/%s/keys/%d", base, owner, repo, k.ID), nil)
		if err != nil {
			return err
		}
		del.Header.Set("Authorization", "token "+token)
		r, err := http.DefaultClient.Do(del)
		if err != nil {
			return err
		}
		r.Body.Close()
	}
	return nil
}

func giteaBranchExists(base, token, owner, repo, branch string) error {
	req, err := http.NewRequest(http.MethodGet, fmt.Sprintf("%s/api/v1/repos/%s/%s/branches/%s", base, owner, repo, branch), nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "token "+token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		b, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("status %d: %s", resp.StatusCode, string(b))
	}
	return nil
}
