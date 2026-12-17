package tools

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"mosaic/domain/tenancy"
	"mosaic/providers/storage"
)

func TestProjectFileReadStaysInSandbox(t *testing.T) {
	ctx := context.Background()
	store := storage.NewLocalStorage(t.TempDir())
	const key = "organizations/org_a/workspaces/ws_a/projects/prj_a/files/notes.txt"
	if _, _, err := store.Put(ctx, key, strings.NewReader("sandbox-ok")); err != nil {
		t.Fatal(err)
	}
	tool := ProjectFileReadTool{WorkspaceID: "ws_a", ProjectID: "prj_a", Storage: store}
	got, err := tool.Execute(ctx, tenancy.TenantContext{OrganizationID: "org_a"}, map[string]any{"path": "notes.txt"})
	if err != nil || got != "sandbox-ok" {
		t.Fatalf("read %q err=%v", got, err)
	}
	for _, bad := range []string{"../secrets.txt", "/etc/passwd", `..\notes.txt`, "sub/../../notes.txt"} {
		if _, err := tool.Execute(ctx, tenancy.TenantContext{OrganizationID: "org_a"}, map[string]any{"path": bad}); err == nil {
			t.Fatalf("accepted %q", bad)
		}
	}
	if _, err := tool.Execute(ctx, tenancy.TenantContext{OrganizationID: "org_b"}, map[string]any{"path": "notes.txt"}); err == nil {
		t.Fatal("other organization read the file")
	}
}

func TestSandboxTestRunWhitelistTimeoutAndEnvScrub(t *testing.T) {
	ctx := context.Background()
	tc := tenancy.TenantContext{OrganizationID: "org_a"}
	dir := t.TempDir()

	// Minimal Go module with a passing test that also asserts secret env vars are scrubbed
	t.Setenv("OPENAI_API_KEY", "sk-secret-should-not-leak")
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/sbx\n\ngo 1.22\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	testSrc := `package sbx
import (
	"os"
	"testing"
)
func TestOK(t *testing.T) {
	if os.Getenv("OPENAI_API_KEY") != "" {
		t.Fatal("secret leaked into sandbox")
	}
}
`
	if err := os.WriteFile(filepath.Join(dir, "sbx_test.go"), []byte(testSrc), 0o600); err != nil {
		t.Fatal(err)
	}

	tool := SandboxTestRunTool{WorkDir: dir, Timeout: 20 * time.Second}

	// 1. Positive: whitelisted `go test ./...` passes and secrets are scrubbed
	raw, err := tool.Execute(ctx, tc, map[string]any{
		"command": "go",
		"args":    []string{"test", "./..."},
	})
	if err != nil {
		t.Fatalf("expected whitelisted go test to succeed, got err=%v out=%s", err, raw)
	}
	var res struct {
		ExitCode int  `json:"exit_code"`
		TimedOut bool `json:"timed_out"`
	}
	if err := json.Unmarshal([]byte(raw), &res); err != nil || res.ExitCode != 0 || res.TimedOut {
		t.Fatalf("unexpected sandbox result: %s", raw)
	}

	// 2. Negative: non-whitelisted commands rejected
	for _, bad := range []map[string]any{
		{"command": "sh", "args": []string{"-c", "echo hi"}},
		{"command": "git", "args": []string{"push"}},
		{"command": "go", "args": []string{"run", "."}},
		{"command": "rm", "args": []string{"-rf", "."}},
	} {
		if _, err := tool.Execute(ctx, tc, bad); err == nil {
			t.Fatalf("expected command %v to be rejected", bad)
		}
	}

	// 3. Negative: subdir escape rejected
	if _, err := tool.Execute(ctx, tc, map[string]any{
		"command": "go",
		"args":    []string{"test", "./..."},
		"subdir":  "../",
	}); err == nil {
		t.Fatal("expected subdir traversal to be rejected")
	}

	// 4. Negative: tight timeout kills slow command
	slowTool := SandboxTestRunTool{WorkDir: dir, Timeout: 1 * time.Millisecond}
	if _, err := slowTool.Execute(ctx, tc, map[string]any{
		"command": "go",
		"args":    []string{"test", "./..."},
	}); err == nil {
		t.Fatal("expected 1ms timeout to fail")
	}
}
