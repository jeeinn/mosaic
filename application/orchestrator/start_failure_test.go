package orchestrator

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	dommsn "mosaic/domain/mission"
	"mosaic/domain/tenancy"
)

type stubClock struct{}

func (stubClock) NowUTC() time.Time { return time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC) }

type statusRepo struct {
	dommsn.MissionRepository
	from dommsn.RunStatus
	to   dommsn.RunStatus
	msg  string
}

func (r *statusRepo) TransitionRunStatus(_ context.Context, _ tenancy.TenantContext, _ string, from, to dommsn.RunStatus, errMsg string, _ time.Time) error {
	r.from, r.to, r.msg = from, to, errMsg
	return nil
}

func TestFailQueuedRunMarksTheRunFailed(t *testing.T) {
	repo := &statusRepo{}
	svc := &Service{missions: repo, clock: stubClock{}}
	err := svc.failQueuedRun(context.Background(), tenancy.TenantContext{OrganizationID: "org_1"}, "run_1", errors.New("start boom"))
	if err == nil || !strings.Contains(err.Error(), "start boom") {
		t.Fatalf("err = %v", err)
	}
	if repo.from != dommsn.RunQueued || repo.to != dommsn.RunFailed || !strings.Contains(repo.msg, "start boom") {
		t.Fatalf("transition %s -> %s (%q)", repo.from, repo.to, repo.msg)
	}
}
