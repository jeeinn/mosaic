package inertiaadapter

import (
	"net/http"
	"os"
	"strconv"
	"strings"

	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	appgov "mosaic/application/governance"
	appid "mosaic/application/identity"
	"mosaic/application/system"
	appten "mosaic/application/tenancy"
	"mosaic/domain/tenancy"
	"mosaic/models"
)

type SystemHandlers struct {
	sys *system.Service
}

func NewSystemHandlers(sys *system.Service) *SystemHandlers {
	return &SystemHandlers{sys: sys}
}

func (h *SystemHandlers) pageProps(r *web.Request) inertia.Props {
	info := h.sys.Info(r)
	props := inertia.Props{
		"system": info,
	}
	if u := models.CurrentUser(r); u != nil {
		props["user"] = map[string]any{
			"id":         u.ID,
			"name":       u.Name,
			"email":      u.Email,
			"locale":     tenancy.ResolveLocale(u.Locale),
			"timezone":   tenancy.ResolveTimezone(u.Timezone),
			"appearance": tenancy.ResolveAppearance(u.Appearance),
		}
	}
	if r.HasSession() {
		if v, ok := r.Session().Get(SessionActiveOrgKey).(string); ok && strings.TrimSpace(v) != "" {
			props["active_organization_id"] = strings.TrimSpace(v)
		}
		if v, ok := r.Session().Get(SessionActiveWorkspaceKey).(string); ok && strings.TrimSpace(v) != "" {
			props["active_workspace_id"] = strings.TrimSpace(v)
		}
	}
	return props
}

func (h *SystemHandlers) renderAppPage(r *web.Request, component string) *web.Response {
	return inertia.Render(component, h.pageProps(r))
}

func (h *SystemHandlers) requireUser(r *web.Request) *web.Response {
	if models.CurrentUser(r) == nil {
		return web.Redirect("/login")
	}
	return nil
}

func (h *SystemHandlers) Home(r *web.Request) *web.Response {
	return h.renderAppPage(r, "Home")
}

func (h *SystemHandlers) MissionsIndex(r *web.Request) *web.Response {
	if res := h.requireUser(r); res != nil {
		return res
	}
	return h.renderAppPage(r, "Missions/Index")
}

func (h *SystemHandlers) MissionsShow(r *web.Request) *web.Response {
	if res := h.requireUser(r); res != nil {
		return res
	}
	props := h.pageProps(r)
	props["mission_id"] = r.PathValue("mission")
	return inertia.Render("Missions/Show", props)
}

func (h *SystemHandlers) ArtifactsIndex(r *web.Request) *web.Response {
	if res := h.requireUser(r); res != nil {
		return res
	}
	return h.renderAppPage(r, "Artifacts/Index")
}

func (h *SystemHandlers) WorkspaceIndex(r *web.Request) *web.Response {
	if res := h.requireUser(r); res != nil {
		return res
	}
	return h.renderAppPage(r, "Workspace/Index")
}

// ProjectShow renders the V1.6-A project workbench (overview / missions / documents tabs).
func (h *SystemHandlers) ProjectShow(r *web.Request) *web.Response {
	if res := h.requireUser(r); res != nil {
		return res
	}
	props := h.pageProps(r)
	props["project_id"] = r.PathValue("project")
	return inertia.Render("Projects/Show", props)
}

func (h *SystemHandlers) OrchestrationAgents(r *web.Request) *web.Response {
	if res := h.requireUser(r); res != nil {
		return res
	}
	return h.renderAppPage(r, "Orchestration/Agents")
}

func (h *SystemHandlers) OrchestrationTeams(r *web.Request) *web.Response {
	if res := h.requireUser(r); res != nil {
		return res
	}
	return h.renderAppPage(r, "Orchestration/Teams")
}

func (h *SystemHandlers) OrchestrationWorkflows(r *web.Request) *web.Response {
	if res := h.requireUser(r); res != nil {
		return res
	}
	return h.renderAppPage(r, "Orchestration/Workflows")
}

func (h *SystemHandlers) OrchestrationWorkflowNew(r *web.Request) *web.Response {
	if res := h.requireUser(r); res != nil {
		return res
	}
	return h.renderAppPage(r, "Orchestration/WorkflowNew")
}

func (h *SystemHandlers) OrchestrationAgentEdit(r *web.Request) *web.Response {
	if res := h.requireUser(r); res != nil {
		return res
	}
	props := h.pageProps(r)
	props["agent_id"] = r.PathValue("agent")
	return inertia.Render("Orchestration/AgentEdit", props)
}

func (h *SystemHandlers) OrchestrationTeamEdit(r *web.Request) *web.Response {
	if res := h.requireUser(r); res != nil {
		return res
	}
	props := h.pageProps(r)
	props["team_id"] = r.PathValue("team")
	return inertia.Render("Orchestration/TeamEdit", props)
}

func (h *SystemHandlers) OrchestrationWorkflowEdit(r *web.Request) *web.Response {
	if res := h.requireUser(r); res != nil {
		return res
	}
	props := h.pageProps(r)
	props["workflow_id"] = r.PathValue("workflow")
	return inertia.Render("Orchestration/WorkflowEdit", props)
}

func (h *SystemHandlers) OrchestrationRepos(r *web.Request) *web.Response {
	if res := h.requireUser(r); res != nil {
		return res
	}
	return h.renderAppPage(r, "Orchestration/Repos")
}

func (h *SystemHandlers) SettingsIndex(r *web.Request) *web.Response {
	if res := h.requireUser(r); res != nil {
		return res
	}
	return h.renderAppPage(r, "Settings/Index")
}

func (h *SystemHandlers) PreferencesIndex(r *web.Request) *web.Response {
	if res := h.requireUser(r); res != nil {
		return res
	}
	return h.renderAppPage(r, "Preferences/Index")
}

func (h *SystemHandlers) Health(r *web.Request) *web.Response {
	return OK(r, map[string]string{
		"status": "ok",
	})
}

func (h *SystemHandlers) SystemInfo(r *web.Request) *web.Response {
	return OK(r, h.sys.Info(r))
}

// --- Auth Handlers ---

type AuthHandlers struct {
	id *appid.Service
}

func NewAuthHandlers(id *appid.Service) *AuthHandlers {
	return &AuthHandlers{id: id}
}

type registerReq struct {
	Name     string `json:"name"`
	Email    string `json:"email"`
	Password string `json:"password"`
	Locale   string `json:"locale"`
}

func (h *AuthHandlers) Register(r *web.Request) *web.Response {
	req, err := r.JSON[registerReq]()
	if err != nil {
		return FailKey(r, http.StatusBadRequest, CodeInvalidParam, "api.invalid_json", nil)
	}
	respLocale := tenancy.DefaultLocale
	if loc, locErr := tenancy.NormalizeLocale(req.Locale); locErr == nil {
		respLocale = loc
	}
	res, err := h.id.Register(r, appid.RegisterInput{
		Name:     req.Name,
		Email:    req.Email,
		Password: req.Password,
		Locale:   req.Locale,
	})
	if err != nil {
		return MapDomainErrorWithLocale(r, respLocale, err)
	}

	modelUser := models.User{
		ID:         res.User.ID,
		Name:       res.User.Name,
		Email:      res.User.Email,
		Password:   res.User.PasswordHash,
		Locale:     res.User.Locale,
		Timezone:   tenancy.ResolveTimezone(res.User.Timezone),
		Appearance: tenancy.ResolveAppearance(res.User.Appearance),
		CreatedAt:  res.User.CreatedAt,
		UpdatedAt:  res.User.UpdatedAt,
	}
	if err := auth.Login(r, &modelUser, false); err != nil {
		return FailKeyWithLocale(r, respLocale, http.StatusInternalServerError, CodeInternalError, "api.session_failed", nil)
	}
	if r.HasSession() {
		r.Session().Put(SessionActiveOrgKey, res.Bootstrap.DefaultOrganizationID)
	}

	return CreatedWithLocale(r, respLocale, res)
}

type loginReq struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

func (h *AuthHandlers) Login(r *web.Request) *web.Response {
	req, err := r.JSON[loginReq]()
	if err != nil {
		return FailKey(r, http.StatusBadRequest, CodeInvalidParam, "api.invalid_json", nil)
	}
	res, err := h.id.Authenticate(r, req.Email, req.Password)
	if err != nil {
		return MapDomainError(r, err)
	}

	modelUser := models.User{
		ID:         res.User.ID,
		Name:       res.User.Name,
		Email:      res.User.Email,
		Password:   res.User.PasswordHash,
		Locale:     res.User.Locale,
		Timezone:   tenancy.ResolveTimezone(res.User.Timezone),
		Appearance: tenancy.ResolveAppearance(res.User.Appearance),
		CreatedAt:  res.User.CreatedAt,
		UpdatedAt:  res.User.UpdatedAt,
	}
	if err := auth.Login(r, &modelUser, false); err != nil {
		return FailKey(r, http.StatusInternalServerError, CodeInternalError, "api.session_failed", nil)
	}
	if r.HasSession() {
		r.Session().Put(SessionActiveOrgKey, res.Bootstrap.DefaultOrganizationID)
	}

	return OK(r, res)
}

func (h *AuthHandlers) Logout(r *web.Request) *web.Response {
	if err := auth.Logout(r); err != nil {
		return FailKey(r, http.StatusInternalServerError, CodeInternalError, "api.logout_failed", nil)
	}
	return OK(r, map[string]bool{"logged_out": true})
}

func (h *AuthHandlers) Me(r *web.Request) *web.Response {
	u := models.CurrentUser(r)
	if u == nil {
		return FailKey(r, http.StatusUnauthorized, CodeUnauthenticated, "api.auth_required", nil)
	}
	return OK(r, map[string]any{
		"id":         u.ID,
		"name":       u.Name,
		"email":      u.Email,
		"locale":     tenancy.ResolveLocale(u.Locale),
		"timezone":   tenancy.ResolveTimezone(u.Timezone),
		"appearance": tenancy.ResolveAppearance(u.Appearance),
	})
}

type updatePreferencesReq struct {
	Locale     *string `json:"locale"`
	Timezone   *string `json:"timezone"`
	Appearance *string `json:"appearance"`
}

// GetPreferences returns the authenticated user's user-level preferences.
func (h *AuthHandlers) GetPreferences(r *web.Request) *web.Response {
	u := models.CurrentUser(r)
	if u == nil {
		return FailKey(r, http.StatusUnauthorized, CodeUnauthenticated, "api.auth_required", nil)
	}
	prefs, err := h.id.GetPreferences(r, u.ID)
	if err != nil {
		return MapDomainError(r, err)
	}
	return OK(r, prefs)
}

// UpdatePreferences updates the authenticated user's locale/timezone/appearance preference (user-scoped, not tenant-scoped).
func (h *AuthHandlers) UpdatePreferences(r *web.Request) *web.Response {
	u := models.CurrentUser(r)
	if u == nil {
		return FailKey(r, http.StatusUnauthorized, CodeUnauthenticated, "api.auth_required", nil)
	}
	req, err := r.JSON[updatePreferencesReq]()
	if err != nil {
		return FailKey(r, http.StatusBadRequest, CodeInvalidParam, "api.invalid_json", nil)
	}
	prefs, err := h.id.UpdatePreferences(r, u.ID, req.Locale, req.Timezone, req.Appearance)
	if err != nil {
		return MapDomainError(r, err)
	}
	return OKWithLocale(r, prefs.Locale, prefs)
}

// --- Tenancy Handlers ---

type TenancyHandlers struct {
	ten *appten.Service
}

func NewTenancyHandlers(ten *appten.Service) *TenancyHandlers {
	return &TenancyHandlers{ten: ten}
}

func (h *TenancyHandlers) ListOrganizations(r *web.Request) *web.Response {
	u := models.CurrentUser(r)
	orgs, err := h.ten.ListOrganizations(r, u.ID)
	if err != nil {
		return MapDomainError(r, err)
	}
	return OK(r, map[string]any{"items": orgs})
}

type activeContextReq struct {
	OrganizationID string `json:"organization_id"`
	WorkspaceID    string `json:"workspace_id"`
}

func (h *TenancyHandlers) SetActiveContext(r *web.Request) *web.Response {
	u := models.CurrentUser(r)
	req, err := r.JSON[activeContextReq]()
	if err != nil {
		return FailKey(r, http.StatusBadRequest, CodeInvalidParam, "api.invalid_json", nil)
	}
	orgID := strings.TrimSpace(req.OrganizationID)
	wsID := strings.TrimSpace(req.WorkspaceID)
	if orgID == "" {
		return FailKey(r, http.StatusBadRequest, CodeInvalidParam, "api.organization_required", nil)
	}
	tc, err := h.ten.ResolveTenantContext(r, u.ID, orgID, wsID, tenancy.RequestIDFromContext(r))
	if err != nil {
		return MapDomainError(r, err)
	}
	if wsID != "" {
		workspaces, err := h.ten.ListWorkspaces(r, tc)
		if err != nil {
			return MapDomainError(r, err)
		}
		found := false
		for _, ws := range workspaces {
			if ws.ID == wsID {
				found = true
				break
			}
		}
		if !found {
			return FailKey(r, http.StatusBadRequest, CodeInvalidParam, "api.workspace_not_found", nil)
		}
	}
	if r.HasSession() {
		r.Session().Put(SessionActiveOrgKey, tc.OrganizationID)
		if wsID != "" {
			r.Session().Put(SessionActiveWorkspaceKey, wsID)
		} else {
			r.Session().Forget(SessionActiveWorkspaceKey)
		}
	}
	return OK(r, map[string]any{
		"organization_id": tc.OrganizationID,
		"workspace_id":    wsID,
		"role":            tc.Role,
	})
}

type createOrgReq struct {
	Name string `json:"name"`
}

func (h *TenancyHandlers) CreateOrganization(r *web.Request) *web.Response {
	u := models.CurrentUser(r)
	req, err := r.JSON[createOrgReq]()
	if err != nil {
		return FailKey(r, http.StatusBadRequest, CodeInvalidParam, "api.invalid_json", nil)
	}
	org, err := h.ten.CreateOrganization(r, u.ID, req.Name)
	if err != nil {
		return MapDomainError(r, err)
	}
	return Created(r, org)
}

type addMemberReq struct {
	Email string       `json:"email"`
	Role  tenancy.Role `json:"role"`
}

func (h *TenancyHandlers) AddMember(r *web.Request) *web.Response {
	tc, err := tenancy.FromContext(r)
	if err != nil {
		return MapDomainError(r, err)
	}
	req, err := r.JSON[addMemberReq]()
	if err != nil {
		return FailKey(r, http.StatusBadRequest, CodeInvalidParam, "api.invalid_json", nil)
	}
	mem, err := h.ten.AddMemberByEmail(r, tc, req.Email, req.Role)
	if err != nil {
		return MapDomainError(r, err)
	}
	return Created(r, mem)
}

func (h *TenancyHandlers) ListMembers(r *web.Request) *web.Response {
	tc, err := tenancy.FromContext(r)
	if err != nil {
		return MapDomainError(r, err)
	}
	list, err := h.ten.ListMembers(r, tc)
	if err != nil {
		return MapDomainError(r, err)
	}
	return OK(r, map[string]any{"items": list})
}

type updateMemberRoleReq struct {
	Role tenancy.Role `json:"role"`
}

func (h *TenancyHandlers) UpdateMemberRole(r *web.Request) *web.Response {
	tc, err := tenancy.FromContext(r)
	if err != nil {
		return MapDomainError(r, err)
	}
	req, err := r.JSON[updateMemberRoleReq]()
	if err != nil {
		return FailKey(r, http.StatusBadRequest, CodeInvalidParam, "api.invalid_json", nil)
	}
	mem, err := h.ten.UpdateMemberRole(r, tc, r.PathValue("member"), req.Role)
	if err != nil {
		return MapDomainError(r, err)
	}
	return OK(r, mem)
}

func (h *TenancyHandlers) RemoveMember(r *web.Request) *web.Response {
	tc, err := tenancy.FromContext(r)
	if err != nil {
		return MapDomainError(r, err)
	}
	if err := h.ten.RemoveMember(r, tc, r.PathValue("member")); err != nil {
		return MapDomainError(r, err)
	}
	return OK(r, map[string]any{"removed": true})
}

type createWorkspaceReq struct {
	Name string `json:"name"`
}

func (h *TenancyHandlers) CreateWorkspace(r *web.Request) *web.Response {
	tc, err := tenancy.FromContext(r)
	if err != nil {
		return MapDomainError(r, err)
	}
	req, err := r.JSON[createWorkspaceReq]()
	if err != nil {
		return FailKey(r, http.StatusBadRequest, CodeInvalidParam, "api.invalid_json", nil)
	}
	ws, err := h.ten.CreateWorkspace(r, tc, req.Name)
	if err != nil {
		return MapDomainError(r, err)
	}
	return Created(r, ws)
}

func (h *TenancyHandlers) ListWorkspaces(r *web.Request) *web.Response {
	tc, err := tenancy.FromContext(r)
	if err != nil {
		return MapDomainError(r, err)
	}
	list, err := h.ten.ListWorkspaces(r, tc)
	if err != nil {
		return MapDomainError(r, err)
	}
	return OK(r, map[string]any{"items": list})
}

type createProjectReq struct {
	WorkspaceID string              `json:"workspace_id"`
	Kind        tenancy.ProjectKind `json:"kind"`
	Name        string              `json:"name"`
	Description string              `json:"description"`
}

func (h *TenancyHandlers) CreateProject(r *web.Request) *web.Response {
	tc, err := tenancy.FromContext(r)
	if err != nil {
		return MapDomainError(r, err)
	}
	req, err := r.JSON[createProjectReq]()
	if err != nil {
		return FailKey(r, http.StatusBadRequest, CodeInvalidParam, "api.invalid_json", nil)
	}
	proj, err := h.ten.CreateProject(r, tc, req.WorkspaceID, req.Kind, req.Name, req.Description)
	if err != nil {
		return MapDomainError(r, err)
	}
	return Created(r, proj)
}

func (h *TenancyHandlers) ListProjects(r *web.Request) *web.Response {
	tc, err := tenancy.FromContext(r)
	if err != nil {
		return MapDomainError(r, err)
	}
	wsID := r.URL.Query().Get("workspace_id")
	list, err := h.ten.ListProjects(r, tc, wsID)
	if err != nil {
		return MapDomainError(r, err)
	}
	return OK(r, map[string]any{"items": list})
}

type updateProjectReq struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

// UpdateProject (V1.6-A) edits name/description; kind is immutable and any kind field in the
// payload is ignored (ARCHITECTURE.md §8.7).
func (h *TenancyHandlers) UpdateProject(r *web.Request) *web.Response {
	tc, err := tenancy.FromContext(r)
	if err != nil {
		return MapDomainError(r, err)
	}
	req, err := r.JSON[updateProjectReq]()
	if err != nil {
		return FailKey(r, http.StatusBadRequest, CodeInvalidParam, "api.invalid_json", nil)
	}
	proj, err := h.ten.UpdateProject(r, tc, r.PathValue("project"), req.Name, req.Description)
	if err != nil {
		return MapDomainError(r, err)
	}
	return OK(r, proj)
}

type updateWorkspaceReq struct {
	Name string `json:"name"`
}

func (h *TenancyHandlers) UpdateWorkspace(r *web.Request) *web.Response {
	tc, err := tenancy.FromContext(r)
	if err != nil {
		return MapDomainError(r, err)
	}
	req, err := r.JSON[updateWorkspaceReq]()
	if err != nil {
		return FailKey(r, http.StatusBadRequest, CodeInvalidParam, "api.invalid_json", nil)
	}
	ws, err := h.ten.UpdateWorkspace(r, tc, r.PathValue("workspace"), req.Name)
	if err != nil {
		return MapDomainError(r, err)
	}
	return OK(r, ws)
}

func (h *TenancyHandlers) ArchiveProject(r *web.Request) *web.Response {
	tc, err := tenancy.FromContext(r)
	if err != nil {
		return MapDomainError(r, err)
	}
	proj, err := h.ten.SetProjectArchived(r, tc, r.PathValue("project"), true)
	if err != nil {
		return MapDomainError(r, err)
	}
	return OK(r, proj)
}

func (h *TenancyHandlers) UnarchiveProject(r *web.Request) *web.Response {
	tc, err := tenancy.FromContext(r)
	if err != nil {
		return MapDomainError(r, err)
	}
	proj, err := h.ten.SetProjectArchived(r, tc, r.PathValue("project"), false)
	if err != nil {
		return MapDomainError(r, err)
	}
	return OK(r, proj)
}

func (h *TenancyHandlers) DeleteProject(r *web.Request) *web.Response {
	tc, err := tenancy.FromContext(r)
	if err != nil {
		return MapDomainError(r, err)
	}
	if err := h.ten.DeleteProject(r, tc, r.PathValue("project")); err != nil {
		return MapDomainError(r, err)
	}
	return OK(r, map[string]any{"deleted": true})
}

func (h *TenancyHandlers) ListProjectRepos(r *web.Request) *web.Response {
	tc, err := tenancy.FromContext(r)
	if err != nil {
		return MapDomainError(r, err)
	}
	projectID := strings.TrimSpace(r.URL.Query().Get("project_id"))
	list, err := h.ten.ListProjectRepos(r, tc, projectID)
	if err != nil {
		return MapDomainError(r, err)
	}
	return OK(r, map[string]any{"items": list})
}

type createProjectRepoReq struct {
	ProjectID          string `json:"project_id"`
	CloneURL           string `json:"clone_url"`
	SecretID           string `json:"secret_id"`
	DeployCredentialID string `json:"deploy_credential_id"`
}

func (h *TenancyHandlers) CreateProjectRepo(r *web.Request) *web.Response {
	tc, err := tenancy.FromContext(r)
	if err != nil {
		return MapDomainError(r, err)
	}
	req, err := r.JSON[createProjectRepoReq]()
	if err != nil {
		return FailKey(r, http.StatusBadRequest, CodeInvalidParam, "api.invalid_json", nil)
	}
	repo, err := h.ten.CreateProjectRepo(r, tc, req.ProjectID, req.CloneURL, req.SecretID, req.DeployCredentialID)
	if err != nil {
		return MapDomainError(r, err)
	}
	return Created(r, repo)
}

func (h *TenancyHandlers) DeleteProjectRepo(r *web.Request) *web.Response {
	tc, err := tenancy.FromContext(r)
	if err != nil {
		return MapDomainError(r, err)
	}
	if err := h.ten.DeleteProjectRepo(r, tc, r.PathValue("repo")); err != nil {
		return MapDomainError(r, err)
	}
	return OK(r, map[string]any{"deleted": true})
}

func (h *TenancyHandlers) ProbeProjectRepo(r *web.Request) *web.Response {
	tc, err := tenancy.FromContext(r)
	if err != nil {
		return MapDomainError(r, err)
	}
	if err := h.ten.ProbeProjectRepo(r, tc, r.PathValue("repo")); err != nil {
		return MapDomainError(r, err)
	}
	return OK(r, map[string]any{"ok": true})
}

type createDeployCredentialReq struct {
	ScopeType string `json:"scope_type"`
	ScopeID   string `json:"scope_id"`
	Name      string `json:"name"`
}

func (h *TenancyHandlers) CreateDeployCredential(r *web.Request) *web.Response {
	tc, err := tenancy.FromContext(r)
	if err != nil {
		return MapDomainError(r, err)
	}
	req, err := r.JSON[createDeployCredentialReq]()
	if err != nil {
		return FailKey(r, http.StatusBadRequest, CodeInvalidParam, "api.invalid_json", nil)
	}
	dto, err := h.ten.CreateDeployCredential(r, tc, req.ScopeType, req.ScopeID, req.Name)
	if err != nil {
		return MapDomainError(r, err)
	}
	return Created(r, dto)
}

func (h *TenancyHandlers) ListDeployCredentials(r *web.Request) *web.Response {
	tc, err := tenancy.FromContext(r)
	if err != nil {
		return MapDomainError(r, err)
	}
	scopeType := strings.TrimSpace(r.URL.Query().Get("scope_type"))
	scopeID := strings.TrimSpace(r.URL.Query().Get("scope_id"))
	items, err := h.ten.ListDeployCredentials(r, tc, scopeType, scopeID)
	if err != nil {
		return MapDomainError(r, err)
	}
	return OK(r, map[string]any{"items": items})
}

func (h *TenancyHandlers) RevokeDeployCredential(r *web.Request) *web.Response {
	tc, err := tenancy.FromContext(r)
	if err != nil {
		return MapDomainError(r, err)
	}
	if err := h.ten.RevokeDeployCredential(r, tc, r.PathValue("credential")); err != nil {
		return MapDomainError(r, err)
	}
	return OK(r, map[string]any{"revoked": true})
}

// --- Governance Handlers (Secrets whitelist DTO, Events, AuditLogs) ---

type GovernanceHandlers struct {
	gov *appgov.Service
}

func NewGovernanceHandlers(gov *appgov.Service) *GovernanceHandlers {
	return &GovernanceHandlers{gov: gov}
}

type createSecretReq struct {
	Name         string `json:"name"`
	ProviderType string `json:"provider_type"`
	Value        string `json:"value"`
}

func (h *GovernanceHandlers) CreateSecret(r *web.Request) *web.Response {
	tc, err := tenancy.FromContext(r)
	if err != nil {
		return MapDomainError(r, err)
	}
	req, err := r.JSON[createSecretReq]()
	if err != nil {
		return FailKey(r, http.StatusBadRequest, CodeInvalidParam, "api.invalid_json", nil)
	}
	dto, err := h.gov.CreateSecret(r, tc, appgov.CreateSecretInput{
		Name:         req.Name,
		ProviderType: req.ProviderType,
		Plaintext:    req.Value,
	})
	if err != nil {
		return MapDomainError(r, err)
	}
	return Created(r, dto)
}

func (h *GovernanceHandlers) ListSecrets(r *web.Request) *web.Response {
	tc, err := tenancy.FromContext(r)
	if err != nil {
		return MapDomainError(r, err)
	}
	list, err := h.gov.ListSecrets(r, tc)
	if err != nil {
		return MapDomainError(r, err)
	}
	return OK(r, map[string]any{"items": list})
}

func (h *GovernanceHandlers) RevokeSecret(r *web.Request) *web.Response {
	tc, err := tenancy.FromContext(r)
	if err != nil {
		return MapDomainError(r, err)
	}
	secretID := r.PathValue("secret")
	dto, err := h.gov.RevokeSecret(r, tc, secretID)
	if err != nil {
		return MapDomainError(r, err)
	}
	return OK(r, dto)
}

type recordEventReq struct {
	EventType string         `json:"event_type"`
	Payload   map[string]any `json:"payload"`
}

func (h *GovernanceHandlers) RecordEvent(r *web.Request) *web.Response {
	tc, err := tenancy.FromContext(r)
	if err != nil {
		return MapDomainError(r, err)
	}
	req, err := r.JSON[recordEventReq]()
	if err != nil {
		return FailKey(r, http.StatusBadRequest, CodeInvalidParam, "api.invalid_json", nil)
	}
	evt, err := h.gov.RecordEvent(r, tc, req.EventType, req.Payload)
	if err != nil {
		return MapDomainError(r, err)
	}
	return Created(r, evt)
}

func (h *GovernanceHandlers) ListAuditLogs(r *web.Request) *web.Response {
	tc, err := tenancy.FromContext(r)
	if err != nil {
		return MapDomainError(r, err)
	}
	cursor := r.URL.Query().Get("cursor")
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	items, nextCursor, hasMore, err := h.gov.ListAuditLogs(r, tc, cursor, limit)
	if err != nil {
		return MapDomainError(r, err)
	}
	return OK(r, CursorPage{
		Items:      items,
		NextCursor: nextCursor,
		HasMore:    hasMore,
	})
}

func (h *GovernanceHandlers) GetQuota(r *web.Request) *web.Response {
	tc, err := tenancy.FromContext(r)
	if err != nil {
		return MapDomainError(r, err)
	}
	q, err := h.gov.GetQuota(r, tc)
	if err != nil {
		return MapDomainError(r, err)
	}
	return OK(r, q)
}

type updateQuotaReq struct {
	MaxMissionCostMicroUSD int64 `json:"max_mission_cost_micro_usd"`
	DailyModelCalls        int64 `json:"daily_model_calls"`
	MaxConcurrentMissions  int64 `json:"max_concurrent_missions"`
}

func (h *GovernanceHandlers) UpdateQuota(r *web.Request) *web.Response {
	tc, err := tenancy.FromContext(r)
	if err != nil {
		return MapDomainError(r, err)
	}
	req, err := r.JSON[updateQuotaReq]()
	if err != nil {
		return FailKey(r, http.StatusBadRequest, CodeInvalidParam, "api.invalid_json", nil)
	}
	q, err := h.gov.UpdateQuota(r, tc, appgov.UpdateQuotaInput{
		MaxMissionCostMicroUSD: req.MaxMissionCostMicroUSD,
		DailyModelCalls:        req.DailyModelCalls,
		MaxConcurrentMissions:  req.MaxConcurrentMissions,
	})
	if err != nil {
		return MapDomainError(r, err)
	}
	return OK(r, q)
}

type runIntegrityReq struct {
	BatchSize     int `json:"batch_size"`
	SleepMS       int `json:"sleep_ms"`
	MaxDurationMS int `json:"max_duration_ms"`
}

// RunIntegrityInspection only enqueues the sweep and returns 202 with the check id; the Worker
// performs the scan (ARCHITECTURE.md §7.2, V1.5-S3 — red line 9).
func (h *GovernanceHandlers) RunIntegrityInspection(r *web.Request) *web.Response {
	tc, err := tenancy.FromContext(r)
	if err != nil {
		return MapDomainError(r, err)
	}
	req, _ := r.JSON[runIntegrityReq]()
	res, err := h.gov.StartIntegrityInspection(r, tc, appgov.StartInspectionInput{
		BatchSize:     req.BatchSize,
		SleepMS:       req.SleepMS,
		MaxDurationMS: req.MaxDurationMS,
	})
	if err != nil {
		return MapDomainError(r, err)
	}
	return Accepted(r, map[string]any{
		"check_id": res.ID,
		"status":   res.Status,
	})
}

// GetIntegrityCheck serves polling for one sweep's status and progress.
func (h *GovernanceHandlers) GetIntegrityCheck(r *web.Request) *web.Response {
	tc, err := tenancy.FromContext(r)
	if err != nil {
		return MapDomainError(r, err)
	}
	res, err := h.gov.GetIntegrityCheck(r, tc, r.PathValue("id"))
	if err != nil {
		return MapDomainError(r, err)
	}
	return OK(r, res)
}

func (h *GovernanceHandlers) ListIntegrityChecks(r *web.Request) *web.Response {
	tc, err := tenancy.FromContext(r)
	if err != nil {
		return MapDomainError(r, err)
	}
	items, err := h.gov.ListIntegrityChecks(r, tc, 20)
	if err != nil {
		return MapDomainError(r, err)
	}
	return OK(r, map[string]any{"items": items})
}

type createWebhookReq struct {
	URL          string   `json:"url"`
	SecretID     string   `json:"secret_id"`
	Events       []string `json:"events"`
	AllowPrivate bool     `json:"allow_private"`
}

func (h *GovernanceHandlers) CreateWebhook(r *web.Request) *web.Response {
	tc, err := tenancy.FromContext(r)
	if err != nil {
		return MapDomainError(r, err)
	}
	req, err := r.JSON[createWebhookReq]()
	if err != nil {
		return FailKey(r, http.StatusBadRequest, CodeInvalidParam, "api.invalid_json", nil)
	}
	dto, err := h.gov.CreateWebhookEndpoint(r, tc, appgov.CreateWebhookInput{
		URL:          req.URL,
		SecretID:     req.SecretID,
		Events:       req.Events,
		AllowPrivate: req.AllowPrivate || os.Getenv("MOSAIC_ALLOW_PRIVATE_WEBHOOK") == "1",
	})
	if err != nil {
		return MapDomainError(r, err)
	}
	return Created(r, dto)
}

func (h *GovernanceHandlers) ListWebhooks(r *web.Request) *web.Response {
	tc, err := tenancy.FromContext(r)
	if err != nil {
		return MapDomainError(r, err)
	}
	items, err := h.gov.ListWebhookEndpoints(r, tc)
	if err != nil {
		return MapDomainError(r, err)
	}
	return OK(r, map[string]any{"items": items})
}

func (h *GovernanceHandlers) DeleteWebhook(r *web.Request) *web.Response {
	tc, err := tenancy.FromContext(r)
	if err != nil {
		return MapDomainError(r, err)
	}
	if err := h.gov.DeleteWebhookEndpoint(r, tc, r.PathValue("webhook")); err != nil {
		return MapDomainError(r, err)
	}
	return OK(r, map[string]any{"removed": true})
}
