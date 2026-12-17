package orchestrator

import (
	"testing"
	"time"

	domvcs "mosaic/domain/vcs"
)

func cloneInfo(ws, prj, run string, ageHours int) domvcs.CloneDirInfo {
	return domvcs.CloneDirInfo{
		WorkspaceID:  ws,
		ProjectID:    prj,
		MissionRunID: run,
		Path:         "storage/clones/" + ws + "/" + prj + "/" + run,
		ModTime:      time.Now().UTC().Add(-time.Duration(ageHours) * time.Hour),
		Bytes:        1024,
	}
}

func statuses(m map[string]string) func(string) (string, bool) {
	return func(runID string) (string, bool) {
		s, ok := m[runID]
		return s, ok
	}
}

// 运行中的 run 永不删除，哪怕很旧、且超出保留数量。
func TestPlanCloneGCKeepsActiveRuns(t *testing.T) {
	dirs := []domvcs.CloneDirInfo{
		cloneInfo("ws_1", "prj_1", "run_running", 10000),
		cloneInfo("ws_1", "prj_1", "run_waiting", 10000),
	}
	plan := planCloneGC(dirs,
		map[string]struct{}{"ws_1": {}},
		statuses(map[string]string{"run_running": "running", "run_waiting": "waiting_approval"}),
		CloneGCInput{RetentionHours: 1, KeepPerProject: 0},
		time.Now().UTC(),
	)
	if len(plan.Eligible) != 0 {
		t.Fatalf("active runs must never be eligible, got %d", len(plan.Eligible))
	}
	if plan.KeptActive != 2 {
		t.Fatalf("kept_active = %d, want 2", plan.KeptActive)
	}
}

// 每个 project 的最新 N 个目录无条件保留（即便已过期）。
func TestPlanCloneGCKeepsNewestPerProject(t *testing.T) {
	dirs := []domvcs.CloneDirInfo{
		cloneInfo("ws_1", "prj_1", "run_new1", 1),
		cloneInfo("ws_1", "prj_1", "run_new2", 2),
		cloneInfo("ws_1", "prj_1", "run_old", 500),
	}
	plan := planCloneGC(dirs,
		map[string]struct{}{"ws_1": {}},
		statuses(map[string]string{"run_new1": "completed", "run_new2": "completed", "run_old": "completed"}),
		CloneGCInput{RetentionHours: 168, KeepPerProject: 2},
		time.Now().UTC(),
	)
	if plan.KeptRecent != 2 {
		t.Fatalf("kept_recent = %d, want 2", plan.KeptRecent)
	}
	if len(plan.Eligible) != 1 || plan.Eligible[0].MissionRunID != "run_old" {
		t.Fatalf("want only run_old eligible, got %+v", plan.Eligible)
	}
	if plan.BytesFreed != 1024 {
		t.Fatalf("bytes_freed = %d, want 1024", plan.BytesFreed)
	}
}

// 终态但未过期 -> 保留；未知 run -> 跳过而不删。
func TestPlanCloneGCRespectsRetentionAndUnknownRuns(t *testing.T) {
	dirs := []domvcs.CloneDirInfo{
		cloneInfo("ws_1", "prj_1", "run_fresh", 2),
		cloneInfo("ws_1", "prj_1", "run_unknown", 400),
	}
	plan := planCloneGC(dirs,
		map[string]struct{}{"ws_1": {}},
		statuses(map[string]string{"run_fresh": "completed"}),
		CloneGCInput{RetentionHours: 168, KeepPerProject: 1},
		time.Now().UTC(),
	)
	if len(plan.Eligible) != 0 {
		t.Fatalf("nothing should be eligible: fresh kept by retention, unknown skipped; got %+v", plan.Eligible)
	}
	if plan.Skipped != 1 {
		t.Fatalf("skipped = %d, want 1 (unknown run)", plan.Skipped)
	}
}

// 其它租户的 workspace 目录一律不碰。
func TestPlanCloneGCFiltersForeignWorkspaces(t *testing.T) {
	dirs := []domvcs.CloneDirInfo{
		cloneInfo("ws_other", "prj_x", "run_x", 10000),
	}
	plan := planCloneGC(dirs,
		map[string]struct{}{"ws_1": {}},
		statuses(map[string]string{"run_x": "completed"}),
		CloneGCInput{RetentionHours: 1, KeepPerProject: 1},
		time.Now().UTC(),
	)
	if len(plan.Eligible) != 0 || plan.KeptForeign != 1 {
		t.Fatalf("foreign workspace must be untouched: eligible=%d foreign=%d", len(plan.Eligible), plan.KeptForeign)
	}
}

func TestNormaliseCloneGCClampsBounds(t *testing.T) {
	got := normaliseCloneGC(CloneGCInput{RetentionHours: -5, KeepPerProject: 9999})
	if got.RetentionHours != DefaultCloneRetentionHours {
		t.Fatalf("retention = %d, want default", got.RetentionHours)
	}
	if got.KeepPerProject != MaxCloneKeepPerProject {
		t.Fatalf("keep = %d, want cap %d", got.KeepPerProject, MaxCloneKeepPerProject)
	}
	if got := normaliseCloneGC(CloneGCInput{RetentionHours: 999999}); got.RetentionHours != MaxCloneRetentionHours {
		t.Fatalf("retention cap not applied: %d", got.RetentionHours)
	}
}
