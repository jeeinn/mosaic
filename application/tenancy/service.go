package tenancy

import (
	"context"
	"errors"
	"fmt"
	"strings"

	appgov "mosaic/application/governance"
	"mosaic/application/ports"
	"mosaic/domain/shared"
	domten "mosaic/domain/tenancy"
	domvcs "mosaic/domain/vcs"
)

type Service struct {
	tx      ports.TxManager
	clock   ports.Clock
	repo    domten.TenancyRepository
	users   domten.UserRepository
	gov     *appgov.Service
	vcsRepo domvcs.RepoProvider
}

// WithRepoProvider injects the VCS Port used for repo URL validation, deploy keys and probes
// (ARCHITECTURE.md §3.4). Without it, repo/deploy-credential endpoints fail fast.
func (s *Service) WithRepoProvider(repo domvcs.RepoProvider) { s.vcsRepo = repo }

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
		Status:         domten.ProjectStatusActive,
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

// UpdateProject edits name/description only (V1.6-A, ARCHITECTURE.md §8.7); kind stays as created.
func (s *Service) UpdateProject(ctx context.Context, tc domten.TenantContext, projectID, name, description string) (domten.Project, error) {
	if !tc.Role.CanManageMembers() {
		return domten.Project{}, shared.ErrForbidden
	}
	projectID = strings.TrimSpace(projectID)
	name = strings.TrimSpace(name)
	if projectID == "" || name == "" {
		return domten.Project{}, fmt.Errorf("%w: project id and name are required", shared.ErrInvalidArgument)
	}
	proj, err := s.repo.FindProject(ctx, tc, projectID)
	if err != nil {
		return domten.Project{}, err
	}
	if err := s.repo.UpdateProject(ctx, tc, projectID, name, strings.TrimSpace(description), s.clock.NowUTC()); err != nil {
		return domten.Project{}, err
	}
	proj.Name = name
	proj.Description = strings.TrimSpace(description)
	return proj, nil
}

// UpdateWorkspace renames a workspace (name is the only editable field).
func (s *Service) UpdateWorkspace(ctx context.Context, tc domten.TenantContext, workspaceID, name string) (domten.Workspace, error) {
	if !tc.Role.CanManageMembers() {
		return domten.Workspace{}, shared.ErrForbidden
	}
	workspaceID = strings.TrimSpace(workspaceID)
	name = strings.TrimSpace(name)
	if workspaceID == "" || name == "" {
		return domten.Workspace{}, fmt.Errorf("%w: workspace id and name are required", shared.ErrInvalidArgument)
	}
	if err := s.repo.UpdateWorkspaceName(ctx, tc, workspaceID, name, s.clock.NowUTC()); err != nil {
		return domten.Workspace{}, err
	}
	list, err := s.repo.ListWorkspaces(ctx, tc)
	if err != nil {
		return domten.Workspace{}, err
	}
	for _, ws := range list {
		if ws.ID == workspaceID {
			return ws, nil
		}
	}
	return domten.Workspace{ID: workspaceID, OrganizationID: tc.OrganizationID, Name: name}, nil
}

// SetProjectArchived archives or unarchives a project. Archived projects stay fully
// readable (history/evidence preserved) but reject new missions; delete stays
// available only while the project is empty (D1).
func (s *Service) SetProjectArchived(ctx context.Context, tc domten.TenantContext, projectID string, archived bool) (domten.Project, error) {
	if !tc.Role.CanManageMembers() {
		return domten.Project{}, shared.ErrForbidden
	}
	status := domten.ProjectStatusActive
	if archived {
		status = domten.ProjectStatusArchived
	}
	if err := s.repo.SetProjectStatus(ctx, tc, strings.TrimSpace(projectID), status, s.clock.NowUTC()); err != nil {
		return domten.Project{}, err
	}
	return s.repo.FindProject(ctx, tc, projectID)
}

// DeleteProject removes a project only while it references nothing (D1 semantics):
// 0 missions, documents, artifacts and repos. Anything with history must be archived.
func (s *Service) DeleteProject(ctx context.Context, tc domten.TenantContext, projectID string) error {
	if !tc.Role.CanManageMembers() {
		return shared.ErrForbidden
	}
	projectID = strings.TrimSpace(projectID)
	if projectID == "" {
		return fmt.Errorf("%w: project id is required", shared.ErrInvalidArgument)
	}
	if boot, ok, err := s.repo.FindBootstrapState(ctx, tc.UserID); err == nil && ok && boot.DefaultProjectID == projectID {
		return fmt.Errorf("%w: the default project cannot be deleted (archive it instead)", shared.ErrStateConflict)
	}
	n, err := s.repo.CountProjectReferences(ctx, tc, projectID)
	if err != nil {
		return err
	}
	if n > 0 {
		return fmt.Errorf("%w: project still has %d references (missions/documents/artifacts/repos), archive it instead", shared.ErrStateConflict, n)
	}
	return s.repo.DeleteProject(ctx, tc, projectID)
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

func (s *Service) CreateProjectRepo(ctx context.Context, tc domten.TenantContext, projectID, cloneURL, secretID, deployCredentialID string) (domten.ProjectRepo, error) {
	if !tc.Role.CanWriteResources() {
		return domten.ProjectRepo{}, shared.ErrForbidden
	}
	if s.vcsRepo == nil {
		return domten.ProjectRepo{}, fmt.Errorf("%w: vcs provider not configured", shared.ErrInvalidArgument)
	}
	proj, err := s.repo.FindProject(ctx, tc, projectID)
	if err != nil {
		return domten.ProjectRepo{}, err
	}
	cloneURL = strings.TrimSpace(cloneURL)
	deployCredentialID = strings.TrimSpace(deployCredentialID)
	secretID = strings.TrimSpace(secretID)

	var repo string
	if s.vcsRepo.IsSSHURL(cloneURL) {
		repo, err = s.vcsRepo.NormalizeSSHURL(cloneURL)
		if err != nil {
			return domten.ProjectRepo{}, err
		}
		if deployCredentialID != "" {
			if _, err := s.repo.FindDeployCredential(ctx, tc, deployCredentialID); err != nil {
				return domten.ProjectRepo{}, err
			}
		}
	} else {
		// Legacy HTTPS read-only path (compatibility).
		repo, err = s.vcsRepo.NormalizeHTTPSURL(cloneURL)
		if err != nil {
			return domten.ProjectRepo{}, err
		}
		if secretID != "" {
			if err := s.gov.RequireActiveSecret(ctx, tc, secretID); err != nil {
				return domten.ProjectRepo{}, err
			}
		}
	}
	_ = proj
	out, err := s.repo.EnsureProjectRepo(ctx, tc, domten.ProjectRepo{
		ID:                 shared.NewID(shared.PrefixProjectRepo),
		OrganizationID:     tc.OrganizationID,
		ProjectID:          projectID,
		CloneURL:           repo,
		SecretID:           secretID,
		DeployCredentialID: deployCredentialID,
		CreatedAt:          s.clock.NowUTC(),
	})
	if err != nil {
		return domten.ProjectRepo{}, err
	}
	if deployCredentialID != "" {
		_ = s.gov.AppendAuditLog(ctx, tc.OrganizationID, tc.UserID, "project_repo.deploy_key_bound", "project_repo", out.ID, "success", tc.RequestID, map[string]any{
			"deploy_credential_id": deployCredentialID,
		})
	} else if secretID != "" {
		_ = s.gov.AppendAuditLog(ctx, tc.OrganizationID, tc.UserID, "project_repo.secret_bound", "project_repo", out.ID, "success", tc.RequestID, map[string]any{
			"secret_id": secretID,
		})
	}
	return out, nil
}

func (s *Service) CreateDeployCredential(ctx context.Context, tc domten.TenantContext, scopeType, scopeID, name string) (domten.DeployCredentialDTO, error) {
	if !tc.Role.CanManageSecrets() {
		return domten.DeployCredentialDTO{}, shared.ErrForbidden
	}
	st := domten.DeployCredentialScope(strings.TrimSpace(scopeType))
	scopeID = strings.TrimSpace(scopeID)
	name = strings.TrimSpace(name)
	if name == "" {
		return domten.DeployCredentialDTO{}, fmt.Errorf("%w: name (备注) is required", shared.ErrInvalidArgument)
	}
	switch st {
	case domten.DeployScopeProject:
		if _, err := s.repo.FindProject(ctx, tc, scopeID); err != nil {
			return domten.DeployCredentialDTO{}, err
		}
	case domten.DeployScopeWorkspace:
		list, err := s.repo.ListWorkspaces(ctx, tc)
		if err != nil {
			return domten.DeployCredentialDTO{}, err
		}
		found := false
		for _, ws := range list {
			if ws.ID == scopeID {
				found = true
				break
			}
		}
		if !found {
			return domten.DeployCredentialDTO{}, shared.ErrNotFound
		}
	default:
		return domten.DeployCredentialDTO{}, fmt.Errorf("%w: scope_type must be project or workspace", shared.ErrInvalidArgument)
	}
	pair, err := s.vcsRepo.GenerateDeployKey()
	if err != nil {
		return domten.DeployCredentialDTO{}, err
	}
	credID := shared.NewID(shared.PrefixDeployCredential)
	secDTO, err := s.gov.CreateSecret(ctx, tc, appgov.CreateSecretInput{
		Name:         "ssh-dk-" + credID,
		ProviderType: "ssh_deploy_key",
		Plaintext:    pair.PrivatePEM,
	})
	if err != nil {
		return domten.DeployCredentialDTO{}, err
	}
	now := s.clock.NowUTC()
	cred := domten.DeployCredential{
		ID:             credID,
		OrganizationID: tc.OrganizationID,
		ScopeType:      st,
		ScopeID:        scopeID,
		Name:           name,
		PublicKey:      pair.PublicKey,
		Fingerprint:    pair.Fingerprint,
		SecretID:       secDTO.SecretID,
		Status:         "active",
		CreatedAt:      now,
		UpdatedAt:      now,
	}
	if err := s.repo.CreateDeployCredential(ctx, tc, cred); err != nil {
		return domten.DeployCredentialDTO{}, err
	}
	_ = s.gov.AppendAuditLog(ctx, tc.OrganizationID, tc.UserID, "deploy_credential.created", "deploy_credential", cred.ID, "success", tc.RequestID, map[string]any{
		"scope_type":  string(st),
		"scope_id":    scopeID,
		"fingerprint": pair.Fingerprint,
	})
	return cred.ToDTO(), nil
}

func (s *Service) ListDeployCredentials(ctx context.Context, tc domten.TenantContext, scopeType, scopeID string) ([]domten.DeployCredentialDTO, error) {
	if !tc.Role.CanRead() {
		return nil, shared.ErrForbidden
	}
	list, err := s.repo.ListDeployCredentials(ctx, tc, domten.DeployCredentialScope(scopeType), scopeID)
	if err != nil {
		return nil, err
	}
	out := make([]domten.DeployCredentialDTO, 0, len(list))
	for _, c := range list {
		out = append(out, c.ToDTO())
	}
	return out, nil
}

func (s *Service) RevokeDeployCredential(ctx context.Context, tc domten.TenantContext, id string) error {
	if !tc.Role.CanManageSecrets() {
		return shared.ErrForbidden
	}
	cred, err := s.repo.FindDeployCredential(ctx, tc, id)
	if err != nil {
		return err
	}
	if cred.Status != "active" {
		return shared.ErrNotFound
	}
	if err := s.repo.RevokeDeployCredential(ctx, tc, id, s.clock.NowUTC()); err != nil {
		return err
	}
	if _, err := s.gov.RevokeSecret(ctx, tc, cred.SecretID); err != nil && !errors.Is(err, shared.ErrNotFound) {
		return err
	}
	_ = s.gov.AppendAuditLog(ctx, tc.OrganizationID, tc.UserID, "deploy_credential.revoked", "deploy_credential", id, "success", tc.RequestID, map[string]any{
		"scope_type":  string(cred.ScopeType),
		"scope_id":    cred.ScopeID,
		"fingerprint": cred.Fingerprint,
	})
	return nil
}

func (s *Service) ProbeProjectRepo(ctx context.Context, tc domten.TenantContext, repoID string) error {
	if !tc.Role.CanWriteResources() {
		return shared.ErrForbidden
	}
	if s.vcsRepo == nil {
		return fmt.Errorf("%w: vcs provider not configured", shared.ErrInvalidArgument)
	}
	repo, err := s.repo.FindProjectRepo(ctx, tc, repoID)
	if err != nil {
		return err
	}
	priv, err := s.resolveRepoPrivateKey(ctx, tc, repo)
	if err != nil {
		return err
	}
	if priv == "" {
		return fmt.Errorf("%w: bind a deploy credential before probing SSH repo", shared.ErrInvalidArgument)
	}
	return s.vcsRepo.Probe(ctx, repo.CloneURL, priv)
}

// ResolveRepoAuth returns SSH private key PEM and whether the URL is SSH.
func (s *Service) ResolveRepoAuth(ctx context.Context, tc domten.TenantContext, repo domten.ProjectRepo) (privatePEM string, isSSH bool, err error) {
	if s.vcsRepo == nil {
		return "", false, fmt.Errorf("%w: vcs provider not configured", shared.ErrInvalidArgument)
	}
	if s.vcsRepo.IsSSHURL(repo.CloneURL) {
		pem, err := s.resolveRepoPrivateKey(ctx, tc, repo)
		return pem, true, err
	}
	return "", false, nil
}

func (s *Service) resolveRepoPrivateKey(ctx context.Context, tc domten.TenantContext, repo domten.ProjectRepo) (string, error) {
	credID := strings.TrimSpace(repo.DeployCredentialID)
	if credID == "" {
		if c, ok, err := s.repo.FindDefaultDeployCredential(ctx, tc, domten.DeployScopeProject, repo.ProjectID); err != nil {
			return "", err
		} else if ok {
			credID = c.ID
		}
	}
	if credID == "" {
		proj, err := s.repo.FindProject(ctx, tc, repo.ProjectID)
		if err != nil {
			return "", err
		}
		if c, ok, err := s.repo.FindDefaultDeployCredential(ctx, tc, domten.DeployScopeWorkspace, proj.WorkspaceID); err != nil {
			return "", err
		} else if ok {
			credID = c.ID
		}
	}
	if credID == "" {
		return "", nil
	}
	cred, err := s.repo.FindDeployCredential(ctx, tc, credID)
	if err != nil {
		return "", err
	}
	if cred.Status != "active" {
		return "", fmt.Errorf("%w: deploy credential is not active", shared.ErrInvalidArgument)
	}
	return s.gov.DecryptSecretPlain(ctx, tc, cred.SecretID)
}

func (s *Service) DeleteProjectRepo(ctx context.Context, tc domten.TenantContext, repoID string) error {
	if !tc.Role.CanWriteResources() {
		return shared.ErrForbidden
	}
	return s.repo.DeleteProjectRepo(ctx, tc, repoID)
}
