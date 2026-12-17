package vcs

import (
	"os"
	"os/exec"
	"path/filepath"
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

func TestExtractUnifiedDiff(t *testing.T) {
	raw := "变更说明\n\ndiff --git a/x.go b/x.go\n+++ b/x.go\n"
	got := extractUnifiedDiff(raw)
	if !strings.HasPrefix(got, "diff --git ") {
		t.Fatalf("got %q", got)
	}
	if !strings.HasSuffix(got, "\n") {
		t.Fatalf("must keep trailing newline for git apply, got %q", got)
	}
	// TrimSpace regression: body without trailing newline must be restored.
	got2 := extractUnifiedDiff("diff --git a/x.go b/x.go\n+++ b/x.go")
	if !strings.HasSuffix(got2, "\n") {
		t.Fatalf("expected trailing newline, got %q", got2)
	}
	if extractUnifiedDiff("") != "" {
		t.Fatal("empty")
	}
}

// TestChangePatchAppliesCleanly is the CI-safe P1-3 gate (no Gitea/network).
func TestChangePatchAppliesCleanly(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	dir := t.TempDir()
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
		cmd.Env = append(os.Environ(), "GIT_CONFIG_NOSYSTEM=1", "HOME="+dir)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %s", args, out)
		}
	}
	run("init")
	run("config", "user.email", "t@test")
	run("config", "user.name", "t")
	if err := os.WriteFile(filepath.Join(dir, "README"), []byte("root\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run("add", "README")
	run("commit", "-m", "seed")

	// Same shape as mock LLM change.patch: prose preamble + unified diff, no trailing newline after TrimSpace.
	artifact := "变更说明\n\n任务：fix newline\n" +
		"diff --git a/mosaic_change_test.go b/mosaic_change_test.go\n" +
		"new file mode 100644\n" +
		"index 0000000..1111111\n" +
		"--- /dev/null\n" +
		"+++ b/mosaic_change_test.go\n" +
		"@@ -0,0 +1,3 @@\n" +
		"+package mosaicchange\n" +
		"+\n" +
		"+func TestChange() {}\n"
	diff := extractUnifiedDiff(artifact)
	patchPath := filepath.Join(dir, "change.patch")
	if err := os.WriteFile(patchPath, []byte(diff), 0o644); err != nil {
		t.Fatal(err)
	}
	check := exec.Command("git", "-C", dir, "apply", "--check", patchPath)
	if out, err := check.CombinedOutput(); err != nil {
		t.Fatalf("apply --check: %v\n%s\npatch=%q", err, out, diff)
	}
	apply := exec.Command("git", "-C", dir, "apply", "--index", patchPath)
	if out, err := apply.CombinedOutput(); err != nil {
		t.Fatalf("apply --index: %v\n%s", err, out)
	}
	st := exec.Command("git", "-C", dir, "status", "--porcelain")
	out, err := st.CombinedOutput()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), "mosaic_change_test.go") {
		t.Fatalf("expected staged new file, status=%s", out)
	}
}

func TestBuildSSHCommandIsolatesUserConfig(t *testing.T) {
	cmd := buildSSHCommand(`C:\temp\mosaic-key`)
	if !strings.HasPrefix(cmd, "ssh ") {
		t.Fatalf("unexpected command: %s", cmd)
	}
	if !strings.Contains(cmd, "-F none") {
		t.Fatalf("must ignore user ~/.ssh/config to survive broken Include, got: %s", cmd)
	}
	if !strings.Contains(cmd, "-o IdentitiesOnly=yes") || !strings.Contains(cmd, "-o BatchMode=yes") {
		t.Fatalf("missing guardrail options: %s", cmd)
	}
	if strings.Contains(cmd, `\`) {
		t.Fatalf("Windows backslashes must be normalized to forward slashes: %s", cmd)
	}
	if !strings.Contains(cmd, `"C:/temp/mosaic-key"`) {
		t.Fatalf("key path not shell-quoted with slash normalization: %s", cmd)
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
