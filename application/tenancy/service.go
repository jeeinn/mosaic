package tenancy

import (
	"context"
	"fmt"
	"strings"

	appgov "mosaic/application/governance"
	"mosaic/application/ports"
	"mosaic/domain/shared"
	domten "mosaic/domain/tenancy"
	"mosaic/providers/vcs"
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

func countOwners(members []domten.OrganizationMember) int {
	n := 0
	for _, m := range members {
		if m.Role == domten.RoleOwner {
			n++
		}
	}
	return n
}

func (s *Service) UpdateMemberRole(ctx context.Context, tc domten.TenantContext, memberID string, newRole domten.Role) (domten.OrganizationMember, error) {
	if !tc.Role.CanManageMembers() {
		return domten.OrganizationMember{}, shared.ErrForbidden
	}
	if !newRole.IsValid() {
		return domten.OrganizationMember{}, fmt.Errorf("%w: invalid role", shared.ErrInvalidArgument)
	}
	target, err := s.repo.FindMemberByID(ctx, tc, memberID)
	if err != nil {
		return domten.OrganizationMember{}, err
	}
	if (target.Role == domten.RoleOwner || newRole == domten.RoleOwner) && !tc.Role.CanManageOrg() {
		return domten.OrganizationMember{}, shared.ErrForbidden
	}
	if target.Role == domten.RoleOwner && newRole != domten.RoleOwner {
		members, err := s.repo.ListMembers(ctx, tc)
		if err != nil {
			return domten.OrganizationMember{}, err
		}
		if countOwners(members) <= 1 {
			return domten.OrganizationMember{}, fmt.Errorf("%w: organization must retain at least one owner", shared.ErrInvalidArgument)
		}
	}
	now := s.clock.NowUTC()
	oldRole := target.Role
	err = s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		if err := s.repo.UpdateMemberRole(txCtx, tc, memberID, newRole, now); err != nil {
			return err
		}
		return s.gov.AppendAuditLog(txCtx, tc.OrganizationID, tc.UserID, "member.role_updated", "organization_member", memberID, "success", tc.RequestID, map[string]any{
			"target_user_id": target.UserID,
			"old_role":       string(oldRole),
			"new_role":       string(newRole),
		})
	})
	if err != nil {
		return domten.OrganizationMember{}, err
	}
	target.Role = newRole
	target.UpdatedAt = now
	return target, nil
}

func (s *Service) RemoveMember(ctx context.Context, tc domten.TenantContext, memberID string) error {
	if !tc.Role.CanManageMembers() {
		return shared.ErrForbidden
	}
	target, err := s.repo.FindMemberByID(ctx, tc, memberID)
	if err != nil {
		return err
	}
	if target.Role == domten.RoleOwner {
		if !tc.Role.CanManageOrg() {
			return shared.ErrForbidden
		}
		members, err := s.repo.ListMembers(ctx, tc)
		if err != nil {
			return err
		}
		if countOwners(members) <= 1 {
			return fmt.Errorf("%w: organization must retain at least one owner", shared.ErrInvalidArgument)
		}
	}
	return s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		if err := s.repo.RemoveMember(txCtx, tc, memberID); err != nil {
			return err
		}
		return s.gov.AppendAuditLog(txCtx, tc.OrganizationID, tc.UserID, "member.removed", "organization_member", memberID, "success", tc.RequestID, map[string]any{
			"target_user_id": target.UserID,
			"role":           string(target.Role),
		})
	})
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

func (s *Service) FindProject(ctx context.Context, tc domten.TenantContext, projectID string) (domten.Project, error) {
	if !tc.Role.CanRead() {
		return domten.Project{}, shared.ErrForbidden
	}
	return s.repo.FindProject(ctx, tc, projectID)
}

func (s *Service) ListProjectRepos(ctx context.Context, tc domten.TenantContext, projectID string) ([]domten.ProjectRepo, error) {
	if !tc.Role.CanRead() {
		return nil, shared.ErrForbidden
	}
	if strings.TrimSpace(projectID) == "" {
		return nil, fmt.Errorf("%w: project_id is required", shared.ErrInvalidArgument)
	}
	if _, err := s.repo.FindProject(ctx, tc, projectID); err != nil {
		return nil, err
	}
	return s.repo.ListProjectRepos(ctx, tc, projectID)
}

func (s *Service) CreateProjectRepo(ctx context.Context, tc domten.TenantContext, projectID, cloneURL, secretID string) (domten.ProjectRepo, error) {
	if !tc.Role.CanWriteResources() {
		return domten.ProjectRepo{}, shared.ErrForbidden
	}
	if _, err := s.repo.FindProject(ctx, tc, projectID); err != nil {
		return domten.ProjectRepo{}, err
	}
	repo, err := vcs.ValidatePublicRepoURL(cloneURL)
	if err != nil {
		return domten.ProjectRepo{}, err
	}
	secretID = strings.TrimSpace(secretID)
	if secretID != "" {
		if err := s.gov.RequireActiveSecret(ctx, tc, secretID); err != nil {
			return domten.ProjectRepo{}, err
		}
	}
	out, err := s.repo.EnsureProjectRepo(ctx, tc, domten.ProjectRepo{
		ID:             shared.NewID(shared.PrefixProjectRepo),
		OrganizationID: tc.OrganizationID,
		ProjectID:      projectID,
		CloneURL:       repo,
		SecretID:       secretID,
		CreatedAt:      s.clock.NowUTC(),
	})
	if err != nil {
		return domten.ProjectRepo{}, err
	}
	if secretID != "" {
		_ = s.gov.AppendAuditLog(ctx, tc.OrganizationID, tc.UserID, "project_repo.secret_bound", "project_repo", out.ID, "success", tc.RequestID, map[string]any{
			"secret_id": secretID,
		})
	}
	return out, nil
}

func (s *Service) DeleteProjectRepo(ctx context.Context, tc domten.TenantContext, repoID string) error {
	if !tc.Role.CanWriteResources() {
		return shared.ErrForbidden
	}
	return s.repo.DeleteProjectRepo(ctx, tc, repoID)
}
