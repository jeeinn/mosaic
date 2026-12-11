package tools

import (
	"context"
	"strings"
	"testing"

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
