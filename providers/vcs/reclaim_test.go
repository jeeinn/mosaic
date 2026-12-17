package vcs

import (
	"os"
	"path/filepath"
	"testing"
)

func mkRun(t *testing.T, root, ws, prj, run string) string {
	t.Helper()
	dir := filepath.Join(root, ws, prj, run, "rep_1")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte("package main\n"), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	return filepath.Join(root, ws, prj, run)
}

func TestScanClonesReadsThreeLevels(t *testing.T) {
	root := t.TempDir()
	runDir := mkRun(t, root, "ws_1", "prj_1", "run_1")
	// noise: a file at workspace level and an extra depth level must be ignored
	if err := os.WriteFile(filepath.Join(root, "ws_1", "note.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	dirs, err := NewReclaimerAt(root).ScanClones()
	if err != nil {
		t.Fatalf("scan: %v", err)
	}
	if len(dirs) != 1 {
		t.Fatalf("want 1 clone dir, got %d: %+v", len(dirs), dirs)
	}
	d := dirs[0]
	if d.WorkspaceID != "ws_1" || d.ProjectID != "prj_1" || d.MissionRunID != "run_1" {
		t.Fatalf("unexpected ids: %+v", d)
	}
	if filepath.Clean(d.Path) != filepath.Clean(runDir) {
		t.Fatalf("path = %s, want %s", d.Path, runDir)
	}
	if d.Bytes <= 0 {
		t.Fatalf("bytes should be counted, got %d", d.Bytes)
	}
}

func TestScanClonesSkipsSymlinkedRunDir(t *testing.T) {
	root := t.TempDir()
	target := mkRun(t, root, "ws_1", "prj_1", "run_real")
	link := filepath.Join(root, "ws_1", "prj_1", "run_link")
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlink unsupported: %v", err)
	}
	dirs, err := NewReclaimerAt(root).ScanClones()
	if err != nil {
		t.Fatalf("scan: %v", err)
	}
	for _, d := range dirs {
		if d.MissionRunID == "run_link" {
			t.Fatalf("symlinked run dir must be skipped: %+v", d)
		}
	}
}

func TestRemoveCloneRejectsUnsafePaths(t *testing.T) {
	root := t.TempDir()
	runDir := mkRun(t, root, "ws_1", "prj_1", "run_1")
	r := NewReclaimerAt(root)

	cases := []string{
		root,                                 // the root itself
		filepath.Join(root, "ws_1"),          // depth 1
		filepath.Join(root, "ws_1", "prj_1"), // depth 2
		filepath.Join(root, "ws_1", "prj_1", "r", "x"), // depth 4
		filepath.Join(root, "..", "outside"),           // traversal
	}
	for _, c := range cases {
		if err := r.RemoveClone(c); err == nil {
			t.Fatalf("expected refusal for %s", c)
		}
	}
	if _, err := os.Stat(runDir); err != nil {
		t.Fatalf("unsafe attempts must not delete the real dir: %v", err)
	}
}

func TestRemoveCloneDeletesValidRunRoot(t *testing.T) {
	root := t.TempDir()
	runDir := mkRun(t, root, "ws_1", "prj_1", "run_1")

	if err := NewReclaimerAt(root).RemoveClone(runDir); err != nil {
		t.Fatalf("remove: %v", err)
	}
	if _, err := os.Stat(runDir); !os.IsNotExist(err) {
		t.Fatalf("run dir should be gone, stat err=%v", err)
	}
	// parent levels stay so the layout keeps working
	if _, err := os.Stat(filepath.Join(root, "ws_1", "prj_1")); err != nil {
		t.Fatalf("parent project dir must survive: %v", err)
	}
}

func TestRemoveCloneRejectsSymlinkedIntermediate(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	// ws_evil -> outside, then outside/prj_1/run_1
	if err := os.MkdirAll(filepath.Join(outside, "prj_1", "run_1"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "ws_evil")); err != nil {
		t.Skipf("symlink unsupported: %v", err)
	}
	dir := filepath.Join(root, "ws_evil", "prj_1", "run_1")
	if err := NewReclaimerAt(root).RemoveClone(dir); err == nil {
		t.Fatalf("must refuse to delete through a symlinked workspace")
	}
	if _, err := os.Stat(filepath.Join(outside, "prj_1", "run_1")); err != nil {
		t.Fatalf("outside dir must survive: %v", err)
	}
}
