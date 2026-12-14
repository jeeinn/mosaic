package feature_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"mosaic/tests"
)

func TestDeployCredentialCreateNoPrivateKeyLeak(t *testing.T) {
	client := tests.New(t)
	user := registerUser(t, client, "DeployKeyUser", "deploy-key@mosaic.dev", "password123")
	devProj := createDevelopmentProject(t, client, user.Bootstrap.DefaultWorkspaceID)

	created := client.PostJSON("/api/v1/deploy-credentials", map[string]string{
		"scope_type": "project",
		"scope_id":   devProj,
		"name":       "gitea-write",
	}).AssertStatus(http.StatusCreated)

	lower := strings.ToLower(created.Body)
	for _, leak := range []string{"private key", "begin openssh private", "begin private key", "private_pem", "ciphertext"} {
		if strings.Contains(lower, leak) {
			t.Fatalf("deploy credential response leaked sensitive material (%s): %s", leak, created.Body)
		}
	}

	var dto struct {
		ID          string `json:"id"`
		PublicKey   string `json:"public_key"`
		Fingerprint string `json:"fingerprint"`
		Status      string `json:"status"`
		SecretID    string `json:"secret_id"`
	}
	_ = json.Unmarshal(decodeEnv(t, created.Body).Data, &dto)
	if dto.ID == "" || !strings.HasPrefix(dto.ID, "dk_") {
		t.Fatalf("bad id: %+v", dto)
	}
	if !strings.HasPrefix(dto.PublicKey, "ssh-ed25519 ") {
		t.Fatalf("bad public key: %s", dto.PublicKey)
	}
	if dto.Fingerprint == "" || dto.Status != "active" {
		t.Fatalf("unexpected dto: %+v", dto)
	}
	if dto.SecretID != "" {
		t.Fatalf("secret_id must not appear in whitelist DTO: %s", created.Body)
	}

	list := client.GetJSON("/api/v1/deploy-credentials?scope_type=project&scope_id=" + devProj).AssertOK()
	if strings.Contains(strings.ToLower(list.Body), "begin private") {
		t.Fatalf("list leaked private key: %s", list.Body)
	}
	if !strings.Contains(list.Body, dto.ID) {
		t.Fatalf("list missing credential: %s", list.Body)
	}

	repo := client.PostJSON("/api/v1/project-repos", map[string]string{
		"project_id":           devProj,
		"clone_url":            "git@140.10.3.6:owner/demo.git",
		"deploy_credential_id": dto.ID,
	}).AssertStatus(http.StatusCreated)
	var bound struct {
		CloneURL           string `json:"clone_url"`
		DeployCredentialID string `json:"deploy_credential_id"`
	}
	_ = json.Unmarshal(decodeEnv(t, repo.Body).Data, &bound)
	if bound.CloneURL != "git@140.10.3.6:owner/demo.git" || bound.DeployCredentialID != dto.ID {
		t.Fatalf("unexpected repo: %+v", bound)
	}

	// Cross-tenant cannot bind foreign deploy credential.
	clientB := tests.New(t)
	userB := registerUser(t, clientB, "DeployKeyUserB", "deploy-key-b@mosaic.dev", "password123")
	devProjB := createDevelopmentProject(t, clientB, userB.Bootstrap.DefaultWorkspaceID)
	clientB.PostJSON("/api/v1/project-repos", map[string]string{
		"project_id":           devProjB,
		"clone_url":            "git@140.10.3.6:owner/other.git",
		"deploy_credential_id": dto.ID,
	}).AssertStatus(http.StatusNotFound)

	// Bad branch push rejected at API without needing real SSH (no clone → invalid argument).
	client.PostJSON("/api/v1/mission-runs/run_does_not_exist/vcs-push", map[string]any{}).
		AssertStatus(http.StatusNotFound)
}

func TestDeployCredentialNameRequired(t *testing.T) {
	client := tests.New(t)
	user := registerUser(t, client, "DKNameUser", "dk-name@mosaic.dev", "password123")
	devProj := createDevelopmentProject(t, client, user.Bootstrap.DefaultWorkspaceID)
	client.PostJSON("/api/v1/deploy-credentials", map[string]string{
		"scope_type": "project",
		"scope_id":   devProj,
		"name":       "   ",
	}).AssertStatus(http.StatusBadRequest)
	// Unlimited rotation: multiple named keys on same project are allowed.
	client.PostJSON("/api/v1/deploy-credentials", map[string]string{
		"scope_type": "project",
		"scope_id":   devProj,
		"name":       "gitea-a",
	}).AssertStatus(http.StatusCreated)
	client.PostJSON("/api/v1/deploy-credentials", map[string]string{
		"scope_type": "project",
		"scope_id":   devProj,
		"name":       "gitea-b",
	}).AssertStatus(http.StatusCreated)
}

func TestRevokeDeployCredential(t *testing.T) {
	client := tests.New(t)
	user := registerUser(t, client, "RevokeDKUser", "revoke-dk@mosaic.dev", "password123")
	devProj := createDevelopmentProject(t, client, user.Bootstrap.DefaultWorkspaceID)

	created := client.PostJSON("/api/v1/deploy-credentials", map[string]string{
		"scope_type": "workspace",
		"scope_id":   user.Bootstrap.DefaultWorkspaceID,
		"name":       "ws-key",
	}).AssertStatus(http.StatusCreated)
	var dto struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(decodeEnv(t, created.Body).Data, &dto)
	if dto.ID == "" {
		t.Fatal("missing id")
	}

	client.PostJSON("/api/v1/deploy-credentials/"+dto.ID+"/revoke", map[string]any{}).AssertOK()
	list := client.GetJSON("/api/v1/deploy-credentials?scope_type=workspace&scope_id=" + user.Bootstrap.DefaultWorkspaceID).AssertOK()
	if strings.Contains(list.Body, dto.ID) {
		t.Fatalf("revoked key still listed as active: %s", list.Body)
	}
	client.PostJSON("/api/v1/deploy-credentials/"+dto.ID+"/revoke", map[string]any{}).AssertStatus(http.StatusNotFound)

	// Project-scoped create still works after workspace revoke.
	_ = devProj
	client.PostJSON("/api/v1/deploy-credentials", map[string]string{
		"scope_type": "project",
		"scope_id":   devProj,
		"name":       "proj-key",
	}).AssertStatus(http.StatusCreated)
}

func TestSSHRepoURLValidationOnCreate(t *testing.T) {
	client := tests.New(t)
	user := registerUser(t, client, "SSHURLUser", "ssh-url@mosaic.dev", "password123")
	devProj := createDevelopmentProject(t, client, user.Bootstrap.DefaultWorkspaceID)
	client.PostJSON("/api/v1/project-repos", map[string]string{
		"project_id": devProj,
		"clone_url":  "https://github.com/acme/legacy-https.git",
	}).AssertStatus(http.StatusCreated)
	client.PostJSON("/api/v1/project-repos", map[string]string{
		"project_id": devProj,
		"clone_url":  "ssh://user@host/path",
	}).AssertStatus(http.StatusBadRequest)
}
