package orchestrator

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"mosaic/domain/shared"
	"mosaic/domain/tenancy"
)

// DevelopmentPresetIDs identifies the live rows of the built-in development preset.
type DevelopmentPresetIDs struct {
	TeamID     string
	WorkflowID string
}

// EnsureDevelopmentPreset ensures the built-in development scene preset exists for the
// organization: the four role agents (Architect / Programmer / Tester / Reviewer), their team
// in workspaceID, and the team workflow. When projectID is provided and belongs to the
// organization, the team is also linked to that project. It is idempotent and safe to call on
// every login and from `db:seed`.
//
// repair=false only creates missing rows and never rewrites live edits; repair=true
// reconciles catalog instructions/tools/roster (same path as SyncPresetCatalog).
func (s *Service) EnsureDevelopmentPreset(ctx context.Context, tc tenancy.TenantContext, workspaceID, projectID string, repair bool) (DevelopmentPresetIDs, error) {
	if !tc.Role.CanWriteResources() {
		return DevelopmentPresetIDs{}, shared.ErrForbidden
	}
	workspaceID = strings.TrimSpace(workspaceID)
	if workspaceID == "" {
		workspaceID = strings.TrimSpace(tc.WorkspaceID)
	}
	if workspaceID == "" {
		return DevelopmentPresetIDs{}, fmt.Errorf("%w: workspace_id is required for development preset", shared.ErrInvalidArgument)
	}
	preset := developmentPresetSpec()
	teamID, err := s.ensurePresetTeam(ctx, tc, workspaceID, preset, repair)
	if err != nil {
		return DevelopmentPresetIDs{}, err
	}
	workflowID, err := s.ensurePresetWorkflow(ctx, tc, preset, teamID, repair)
	if err != nil {
		return DevelopmentPresetIDs{}, err
	}
	if projectID = strings.TrimSpace(projectID); projectID != "" {
		if err := s.ensurePresetProjectLink(ctx, tc, projectID, teamID); err != nil {
			return DevelopmentPresetIDs{}, err
		}
	}
	return DevelopmentPresetIDs{TeamID: teamID, WorkflowID: workflowID}, nil
}

// ensurePresetProjectLink links teamID to projectID once. A missing project is ignored
// (the preset still lives in the workspace); concurrent link races are treated as success.
func (s *Service) ensurePresetProjectLink(ctx context.Context, tc tenancy.TenantContext, projectID, teamID string) error {
	if s.tenancy == nil || s.teams == nil {
		return nil
	}
	if _, err := s.tenancy.FindProject(ctx, tc, projectID); err != nil {
		if errors.Is(err, shared.ErrNotFound) {
			return nil
		}
		return err
	}
	linked, err := s.teams.ListByProject(ctx, tc, projectID)
	if err != nil {
		return err
	}
	for _, tm := range linked {
		if tm.ID == teamID {
			return nil
		}
	}
	if err := s.teams.LinkProject(ctx, tc, projectID, teamID, s.clock.NowUTC()); err != nil {
		// Another login / seed run may have linked the same pair between the read and the insert.
		again, listErr := s.teams.ListByProject(ctx, tc, projectID)
		if listErr == nil {
			for _, tm := range again {
				if tm.ID == teamID {
					return nil
				}
			}
		}
		return err
	}
	return nil
}
