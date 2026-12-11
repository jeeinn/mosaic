package tenancy

import (
	"context"
	"fmt"
	"strings"

	appgov "mosaic/application/governance"
	"mosaic/application/ports"
	"mosaic/domain/shared"
	domten "mosaic/domain/tenancy"
)

type Service struct {
	tx      ports.TxManager
	clock   ports.Clock
	repo    domten.TenancyRepository
	users   domten.UserRepository
	gov     *appgov.Service
}

func NewService(tx ports.TxManager, clock ports.Clock, repo domten.TenancyRepository, users domten.UserRepository, gov *appgov.Service) *Service {
	return &Service{tx: tx, clock: clock, repo: repo, users: users, gov: gov}
}

// ResolveTenantContext verifies membership for the requested organization (or falls back to the user's
// default organization) and rejects cross-tenant access attempts (SSOT: ARCHITECTURE.md §6.1, AC-01).
func (s *Service) ResolveTenantContext(ctx context.Context, userID, requestedOrgID, workspaceID, requestID string) (domten.TenantContext, error) {
	if userID == "" {
		return domten.TenantContext{}, shared.ErrUnauthorized
	}

	orgID := strings.TrimSpace(requestedOrgID)
	if orgID == "" {
		boot, ok, err := s.repo.FindBootstrapState(ctx, userID)
		if err != nil {
			return domten.TenantContext{}, err
		}
		if ok {
			orgID = boot.DefaultOrganizationID
			if workspaceID == "" {
				workspaceID = boot.DefaultWorkspaceID
			}
		} else {
			orgs, err := s.repo.ListOrganizationsForUser(ctx, userID)
			if err != nil {
				return domten.TenantContext{}, err
			}
			if len(orgs) == 0 {
				return domten.TenantContext{}, shared.ErrForbidden
			}
			orgID = orgs[0].ID
		}
	}

	mem, err := s.repo.FindMembership(ctx, orgID, userID)
	if err != nil {
		return domten.TenantContext{}, shared.ErrCrossTenantAccess
	}

	return domten.TenantContext{
		OrganizationID: mem.OrganizationID,
		WorkspaceID:    workspaceID,
		UserID:         userID,
		Role:           mem.Role,
		RequestID:      requestID,
	}, nil
}

func (s *Service) ListOrganizations(ctx context.Context, userID string) ([]domten.Organization, error) {
	return s.repo.ListOrganizationsForUser(ctx, userID)
}

func (s *Service) CreateOrganization(ctx context.Context, userID, name string) (domten.Organization, error) {
	clean := strings.TrimSpace(name)
	if clean == "" {
		return domten.Organization{}, fmt.Errorf("%w: organization name is required", shared.ErrInvalidArgument)
	}
	now := s.clock.NowUTC()
	orgID := shared.NewID(shared.PrefixOrganization)
	org := domten.Organization{
		ID:              orgID,
		Name:            clean,
		Slug:            "org-" + strings.ToLower(orgID[len("org_"):]),
		CreatedByUserID: userID,
		CreatedAt:       now,
		UpdatedAt:       now,
	}
	owner := domten.OrganizationMember{
		ID:             shared.NewID(shared.PrefixMember),
		OrganizationID: orgID,
		UserID:         userID,
		Role:           domten.RoleOwner,
		CreatedAt:      now,
		UpdatedAt:      now,
	}
	err := s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		if err := s.repo.CreateOrganization(txCtx, org, owner); err != nil {
			return err
		}
		return s.gov.AppendAuditLog(txCtx, orgID, userID, "organization.created", "organization", orgID, "success", domten.RequestIDFromContext(ctx), map[string]any{
			"name": org.Name,
		})
	})
	if err != nil {
		return domten.Organization{}, err
	}
	return org, nil
}

func (s *Service) AddMemberByEmail(ctx context.Context, tc domten.TenantContext, email string, role domten.Role) (domten.OrganizationMember, error) {
	if !tc.Role.CanManageMembers() {
		return domten.OrganizationMember{}, shared.ErrForbidden
	}
	if !role.IsValid() || (role == domten.RoleOwner && !tc.Role.CanManageOrg()) {
		return domten.OrganizationMember{}, shared.ErrForbidden
	}
	targetUser, err := s.users.FindByEmail(ctx, strings.TrimSpace(strings.ToLower(email)))
	if err != nil {
		return domten.OrganizationMember{}, shared.ErrNotFound
	}
	now := s.clock.NowUTC()
	mem := domten.OrganizationMember{
		ID:             shared.NewID(shared.PrefixMember),
		OrganizationID: tc.OrganizationID,
		UserID:         targetUser.ID,
		Role:           role,
		CreatedAt:      now,
		UpdatedAt:      now,
	}
	err = s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		if err := s.repo.AddMember(txCtx, mem); err != nil {
			return err
		}
		return s.gov.AppendAuditLog(txCtx, tc.OrganizationID, tc.UserID, "member.added", "user", targetUser.ID, "success", tc.RequestID, map[string]any{
			"role": string(role),
		})
	})
	if err != nil {
		return domten.OrganizationMember{}, err
	}
	return mem, nil
}

func (s *Service) ListMembers(ctx context.Context, tc domten.TenantContext) ([]domten.OrganizationMember, error) {
	if !tc.Role.CanRead() {
		return nil, shared.ErrForbidden
	}
	return s.repo.ListMembers(ctx, tc)
}

func (s *Service) CreateWorkspace(ctx context.Context, tc domten.TenantContext, name string) (domten.Workspace, error) {
	if !tc.Role.CanManageMembers() {
		return domten.Workspace{}, shared.ErrForbidden
	}
	clean := strings.TrimSpace(name)
	if clean == "" {
		return domten.Workspace{}, fmt.Errorf("%w: workspace name is required", shared.ErrInvalidArgument)
	}
	now := s.clock.NowUTC()
	ws := domten.Workspace{
		ID:             shared.NewID(shared.PrefixWorkspace),
		OrganizationID: tc.OrganizationID,
		Name:           clean,
		CreatedAt:      now,
		UpdatedAt:      now,
	}
	if err := s.repo.CreateWorkspace(ctx, tc, ws); err != nil {
		return domten.Workspace{}, err
	}
	return ws, nil
}

func (s *Service) ListWorkspaces(ctx context.Context, tc domten.TenantContext) ([]domten.Workspace, error) {
	if !tc.Role.CanRead() {
		return nil, shared.ErrForbidden
	}
	return s.repo.ListWorkspaces(ctx, tc)
}

func (s *Service) CreateProject(ctx context.Context, tc domten.TenantContext, workspaceID string, kind domten.ProjectKind, name, description string) (domten.Project, error) {
	if !tc.Role.CanWriteResources() {
		return domten.Project{}, shared.ErrForbidden
	}
	if kind == "" {
		kind = domten.ProjectKindGeneral
	}
	if !kind.IsValid() || strings.TrimSpace(name) == "" || strings.TrimSpace(workspaceID) == "" {
		return domten.Project{}, fmt.Errorf("%w: workspace_id, valid kind, and name are required", shared.ErrInvalidArgument)
	}
	now := s.clock.NowUTC()
	proj := domten.Project{
		ID:             shared.NewID(shared.PrefixProject),
		OrganizationID: tc.OrganizationID,
		WorkspaceID:    strings.TrimSpace(workspaceID),
		Kind:           kind,
		Name:           strings.TrimSpace(name),
		Description:    strings.TrimSpace(description),
		CreatedAt:      now,
		UpdatedAt:      now,
	}
	if err := s.repo.CreateProject(ctx, tc, proj); err != nil {
		return domten.Project{}, err
	}
	return proj, nil
}

func (s *Service) ListProjects(ctx context.Context, tc domten.TenantContext, workspaceID string) ([]domten.Project, error) {
	if !tc.Role.CanRead() {
		return nil, shared.ErrForbidden
	}
	return s.repo.ListProjects(ctx, tc, workspaceID)
}
