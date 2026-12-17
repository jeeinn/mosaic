package orchestrator

import (
	"context"
	"fmt"
	"sort"
	"time"

	"mosaic/domain/shared"
	"mosaic/domain/tenancy"
	domvcs "mosaic/domain/vcs"
)

// CloneGCInput carries the caller-tunable retention knobs; values are normalised before use.
type CloneGCInput struct {
	RetentionHours int
	KeepPerProject int
	DryRun         bool
}

const (
	DefaultCloneRetentionHours = 168 // 7 days
	DefaultCloneKeepPerProject = 20
	MinCloneRetentionHours     = 1
	MaxCloneRetentionHours     = 24 * 90
	MaxCloneKeepPerProject     = 200
)

func normaliseCloneGC(in CloneGCInput) CloneGCInput {
	if in.RetentionHours <= 0 {
		in.RetentionHours = DefaultCloneRetentionHours
	}
	if in.RetentionHours < MinCloneRetentionHours {
		in.RetentionHours = MinCloneRetentionHours
	}
	if in.RetentionHours > MaxCloneRetentionHours {
		in.RetentionHours = MaxCloneRetentionHours
	}
	if in.KeepPerProject <= 0 {
		in.KeepPerProject = DefaultCloneKeepPerProject
	}
	if in.KeepPerProject > MaxCloneKeepPerProject {
		in.KeepPerProject = MaxCloneKeepPerProject
	}
	return in
}

// CloneGCPlan is the pure decision output: what to delete and why the rest survives.
type CloneGCPlan struct {
	Scanned     int
	Eligible    []domvcs.CloneDirInfo
	KeptActive  int
	KeptRecent  int
	KeptForeign int
	Skipped     int
	BytesFreed  int64
}

// planCloneGC is deliberately pure: no IO, no clock, no registry. It encodes the four delete
// conditions from ARCHITECTURE.md §7.3 so they can be unit-tested exhaustively.
//
//	statusOf returns (status, true) when the run is known to this tenant.
func planCloneGC(
	dirs []domvcs.CloneDirInfo,
	allowedWorkspaces map[string]struct{},
	statusOf func(runID string) (string, bool),
	in CloneGCInput,
	now time.Time,
) CloneGCPlan {
	plan := CloneGCPlan{Scanned: len(dirs)}
	cutoff := now.Add(-time.Duration(in.RetentionHours) * time.Hour)

	// Group by project after the tenant filter so "keep newest N" is per project, not global.
	byProject := map[string][]domvcs.CloneDirInfo{}
	for _, d := range dirs {
		if _, ok := allowedWorkspaces[d.WorkspaceID]; !ok {
			plan.KeptForeign++
			continue
		}
		key := d.WorkspaceID + "/" + d.ProjectID
		byProject[key] = append(byProject[key], d)
	}

	keys := make([]string, 0, len(byProject))
	for k := range byProject {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	for _, key := range keys {
		group := byProject[key]
		sort.Slice(group, func(i, j int) bool {
			if group[i].ModTime.Equal(group[j].ModTime) {
				return group[i].MissionRunID > group[j].MissionRunID
			}
			return group[i].ModTime.After(group[j].ModTime)
		})
		for idx, d := range group {
			if idx < in.KeepPerProject {
				plan.KeptRecent++
				continue
			}
			status, known := statusOf(d.MissionRunID)
			if !known {
				plan.Skipped++
				continue
			}
			switch status {
			case "completed", "failed", "cancelled":
				// terminal: eligible below
			default:
				// queued | running | waiting_approval | paused: never touched.
				plan.KeptActive++
				continue
			}
			if d.ModTime.After(cutoff) {
				plan.KeptRecent++
				continue
			}
			plan.Eligible = append(plan.Eligible, d)
			plan.BytesFreed += d.Bytes
		}
	}
	return plan
}

// StartCloneGC validates and enqueues the reclamation Job; the request never walks the filesystem.
func (s *Service) StartCloneGC(ctx context.Context, tc tenancy.TenantContext, in CloneGCInput) (CloneGCInput, error) {
	if !tc.Role.CanManageMembers() {
		return CloneGCInput{}, shared.ErrForbidden
	}
	if s.jobs == nil || s.cloneGCJob == nil {
		return CloneGCInput{}, fmt.Errorf("%w: job dispatcher not configured", shared.ErrInvalidArgument)
	}
	if s.reclaimer == nil {
		return CloneGCInput{}, fmt.Errorf("%w: clone reclaimer not configured", shared.ErrInvalidArgument)
	}
	in = normaliseCloneGC(in)
	if _, err := s.jobs.Dispatch(ctx, s.cloneGCJob.NewCloneGCJob(tc, in.RetentionHours, in.KeepPerProject, in.DryRun)); err != nil {
		return CloneGCInput{}, fmt.Errorf("clone gc dispatch: %w", err)
	}
	return in, nil
}

// ExecuteCloneGC runs on the Worker: scan -> plan (pure) -> delete unless dry_run -> audit.
func (s *Service) ExecuteCloneGC(ctx context.Context, tc tenancy.TenantContext, in CloneGCInput) error {
	if s.reclaimer == nil {
		return fmt.Errorf("%w: clone reclaimer not configured", shared.ErrInvalidArgument)
	}
	in = normaliseCloneGC(in)

	workspaces, err := s.tenancy.ListWorkspaces(ctx, tc)
	if err != nil {
		return err
	}
	allowed := make(map[string]struct{}, len(workspaces))
	for _, ws := range workspaces {
		allowed[ws.ID] = struct{}{}
	}

	dirs, err := s.reclaimer.ScanClones()
	if err != nil {
		return err
	}

	statusOf := func(runID string) (string, bool) {
		run, err := s.missions.FindRun(ctx, tc, runID)
		if err != nil {
			return "", false
		}
		return string(run.Status), true
	}
	plan := planCloneGC(dirs, allowed, statusOf, in, s.clock.NowUTC())

	deleted, bytes := 0, int64(0)
	for _, d := range plan.Eligible {
		if in.DryRun {
			continue
		}
		if err := s.reclaimer.RemoveClone(d.Path); err != nil {
			_ = s.gov.AppendAuditLog(ctx, tc.OrganizationID, tc.UserID, "clones.reclaim_failed", "clone_dir", d.MissionRunID, "error", tc.RequestID, map[string]any{
				"path": d.Path, "reason": err.Error(),
			})
			continue
		}
		deleted++
		bytes += d.Bytes
	}

	payload := map[string]any{
		"dry_run":          in.DryRun,
		"retention_hours":  in.RetentionHours,
		"keep_per_project": in.KeepPerProject,
		"scanned":          plan.Scanned,
		"eligible":         len(plan.Eligible),
		"deleted":          deleted,
		"kept_active":      plan.KeptActive,
		"kept_recent":      plan.KeptRecent,
		"kept_foreign":     plan.KeptForeign,
		"skipped":          plan.Skipped,
		"bytes_freed":      bytes,
	}
	return s.gov.AppendAuditLog(ctx, tc.OrganizationID, tc.UserID, "clones.reclaimed", "organization", tc.OrganizationID, "success", tc.RequestID, payload)
}
