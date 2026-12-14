package vcs

import (
	"strings"
	"testing"
)

func TestValidateSSHRepoURL(t *testing.T) {
	ok := []string{
		"git@140.10.3.6:owner/repo.git",
		"git@github.com:acme/demo.git",
		"ssh://git@140.10.3.6:2222/owner/repo.git",
		"ssh://git@gitea.local/owner/repo.git",
	}
	for _, u := range ok {
		got, err := ValidateSSHRepoURL(u)
		if err != nil || got != u {
			t.Fatalf("ValidateSSHRepoURL(%q)=%q err=%v", u, got, err)
		}
		if !IsSSHRepoURL(u) {
			t.Fatalf("IsSSHRepoURL(%q)=false", u)
		}
	}
	bad := []string{
		"",
		"https://github.com/acme/demo.git",
		"git@host",
		"ssh://user@host/path",
		"git@host:../escape",
	}
	for _, u := range bad {
		if _, err := ValidateSSHRepoURL(u); err == nil {
			t.Fatalf("expected error for %q", u)
		}
	}
}

func TestValidatePushBranch(t *testing.T) {
	if err := ValidatePushBranch("ai/task-run_abc"); err != nil {
		t.Fatal(err)
	}
	for _, b := range []string{"main", "ai/task", "feature/x", "ai/task-../x"} {
		if err := ValidatePushBranch(b); err == nil {
			t.Fatalf("expected reject %q", b)
		}
	}
}

func TestGenerateEd25519DeployKey(t *testing.T) {
	kp, err := GenerateEd25519DeployKey()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(kp.PublicKey, "ssh-ed25519 ") {
		t.Fatalf("public key: %s", kp.PublicKey)
	}
	if !strings.Contains(kp.PrivatePEM, "PRIVATE KEY") {
		t.Fatalf("missing PEM: %s", kp.PrivatePEM[:40])
	}
	if !strings.HasPrefix(kp.Fingerprint, "SHA256:") {
		t.Fatalf("fingerprint: %s", kp.Fingerprint)
	}
}
