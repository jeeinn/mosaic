package inertiaadapter

import (
	"net/http"
	"strconv"
	"strings"

	"go.laravel.com/web"

	"mosaic/application/orchestrator"
	dommsn "mosaic/domain/mission"
	domtm "mosaic/domain/team"
	"mosaic/domain/tenancy"
	domwf "mosaic/domain/workflow"
)

type OrchestratorHandlers struct {
	svc *orchestrator.Service
}

func NewOrchestratorHandlers(svc *orchestrator.Service) *OrchestratorHandlers {
	return &OrchestratorHandlers{svc: svc}
}

type createTeamReq struct {
	WorkspaceID string             `json:"workspace_id"`
	Name        string             `json:"name"`
	Description string             `json:"description"`
	LeadAgentID string             `json:"lead_agent_id"`
	Members     []domtm.MemberSpec `json:"members"`
}

func (h *OrchestratorHandlers) CreateTeam(r *web.Request) *web.Response {
	tc, err := tenancy.FromContext(r)
	if err != nil {
		return MapDomainError(r, err)
	}
	req, err := r.JSON[createTeamReq]()
	if err != nil {
		return FailKey(r, http.StatusBadRequest, CodeInvalidParam, "api.invalid_json", nil)
	}
	tm, ver, err := h.svc.CreateTeam(r, tc, orchestrator.CreateTeamInput{
		WorkspaceID: req.WorkspaceID,
		Name:        req.Name,
		Description: req.Description,
		LeadAgentID: req.LeadAgentID,
		Members:     req.Members,
	})
	if err != nil {
		return MapDomainError(r, err)
	}
	return Created(r, map[string]any{"team": tm, "version": ver})
}

type updateTeamReq struct {
	Name        string             `json:"name"`
	Description string             `json:"description"`
	LeadAgentID string             `json:"lead_agent_id"`
	Members     []domtm.MemberSpec `json:"members"`
}

func (h *OrchestratorHandlers) UpdateTeam(r *web.Request) *web.Response {
	tc, err := tenancy.FromContext(r)
	if err != nil {
		return MapDomainError(r, err)
	}
	req, err := r.JSON[updateTeamReq]()
	if err != nil {
		return FailKey(r, http.StatusBadRequest, CodeInvalidParam, "api.invalid_json", nil)
	}
	tm, ver, err := h.svc.UpdateTeam(r, tc, r.PathValue("team"), orchestrator.UpdateTeamInput{
		Name:        req.Name,
		Description: req.Description,
		LeadAgentID: req.LeadAgentID,
		Members:     req.Members,
	})
	if err != nil {
		return MapDomainError(r, err)
	}
	return OK(r, map[string]any{"team": tm, "version": ver})
}

func (h *OrchestratorHandlers) ListTeamVersions(r *web.Request) *web.Response {
	tc, err := tenancy.FromContext(r)
	if err != nil {
		return MapDomainError(r, err)
	}
	items, err := h.svc.ListTeamVersions(r, tc, r.PathValue("team"))
	if err != nil {
		return MapDomainError(r, err)
	}
	return OK(r, map[string]any{"items": items})
}

func (h *OrchestratorHandlers) ListTeams(r *web.Request) *web.Response {
	tc, err := tenancy.FromContext(r)
	if err != nil {
		return MapDomainError(r, err)
	}
	items, err := h.svc.ListTeams(r, tc)
	if err != nil {
		return MapDomainError(r, err)
	}
	return OK(r, map[string]any{"items": items})
}

func (h *OrchestratorHandlers) ArchiveTeam(r *web.Request) *web.Response {
	tc, err := tenancy.FromContext(r)
	if err != nil {
		return MapDomainError(r, err)
	}
	tm, err := h.svc.ArchiveTeam(r, tc, r.PathValue("team"))
	if err != nil {
		return MapDomainError(r, err)
	}
	return OK(r, tm)
}

type createWorkflowReq struct {
	Name        string            `json:"name"`
	Description string            `json:"description"`
	Stages      []domwf.StageSpec `json:"stages"`
}

func (h *OrchestratorHandlers) CreateWorkflowTemplate(r *web.Request) *web.Response {
	tc, err := tenancy.FromContext(r)
	if err != nil {
		return MapDomainError(r, err)
	}
	req, err := r.JSON[createWorkflowReq]()
	if err != nil {
		return FailKey(r, http.StatusBadRequest, CodeInvalidParam, "api.invalid_json", nil)
	}
	tpl, ver, err := h.svc.CreateWorkflowTemplate(r, tc, orchestrator.CreateWorkflowInput{
		Name:        req.Name,
		Description: req.Description,
		Stages:      req.Stages,
	})
	if err != nil {
		return MapDomainError(r, err)
	}
	return Created(r, map[string]any{"template": tpl, "version": ver})
}

type updateWorkflowReq struct {
	Name        string            `json:"name"`
	Description string            `json:"description"`
	Stages      []domwf.StageSpec `json:"stages"`
}

func (h *OrchestratorHandlers) UpdateWorkflowTemplate(r *web.Request) *web.Response {
	tc, err := tenancy.FromContext(r)
	if err != nil {
		return MapDomainError(r, err)
	}
	req, err := r.JSON[updateWorkflowReq]()
	if err != nil {
		return FailKey(r, http.StatusBadRequest, CodeInvalidParam, "api.invalid_json", nil)
	}
	tpl, ver, err := h.svc.UpdateWorkflowTemplate(r, tc, r.PathValue("workflow"), orchestrator.UpdateWorkflowInput{
		Name:        req.Name,
		Description: req.Description,
		Stages:      req.Stages,
	})
	if err != nil {
		return MapDomainError(r, err)
	}
	return OK(r, map[string]any{"template": tpl, "version": ver})
}

func (h *OrchestratorHandlers) ListWorkflowVersions(r *web.Request) *web.Response {
	tc, err := tenancy.FromContext(r)
	if err != nil {
		return MapDomainError(r, err)
	}
	items, err := h.svc.ListWorkflowVersions(r, tc, r.PathValue("workflow"))
	if err != nil {
		return MapDomainError(r, err)
	}
	return OK(r, map[string]any{"items": items})
}

func (h *OrchestratorHandlers) ListWorkflowTemplates(r *web.Request) *web.Response {
	tc, err := tenancy.FromContext(r)
	if err != nil {
		return MapDomainError(r, err)
	}
	items, err := h.svc.ListWorkflowTemplates(r, tc)
	if err != nil {
		return MapDomainError(r, err)
	}
	return OK(r, map[string]any{"items": items})
}

func (h *OrchestratorHandlers) ArchiveWorkflowTemplate(r *web.Request) *web.Response {
	tc, err := tenancy.FromContext(r)
	if err != nil {
		return MapDomainError(r, err)
	}
	tpl, err := h.svc.ArchiveWorkflowTemplate(r, tc, r.PathValue("workflow"))
	if err != nil {
		return MapDomainError(r, err)
	}
	return OK(r, tpl)
}

type submitTeamMissionReq struct {
	ProjectID            string              `json:"project_id"`
	TeamID               string              `json:"team_id"`
	WorkflowTemplateID   string              `json:"workflow_template_id"`
	Goal                 string              `json:"goal"`
	ModelProviderID      string              `json:"model_provider_id"`
	EntrySource          string              `json:"entry_source"`
	SceneType            string              `json:"scene_type"`
	ExecuteNow           *bool               `json:"execute_now"`
	CandidatePlan        *domwf.MissionPlan  `json:"candidate_plan,omitempty"`
	ContextRefs          []dommsn.ContextRef `json:"context_refs,omitempty"`
	DerivedFromMissionID string              `json:"derived_from_mission_id,omitempty"`
}

func (h *OrchestratorHandlers) SubmitTeamMission(r *web.Request) *web.Response {
	tc, err := tenancy.FromContext(r)
	if err != nil {
		return MapDomainError(r, err)
	}
	req, err := r.JSON[submitTeamMissionReq]()
	if err != nil {
		return FailKey(r, http.StatusBadRequest, CodeInvalidParam, "api.invalid_json", nil)
	}
	executeNow := true
	if req.ExecuteNow != nil {
		executeNow = *req.ExecuteNow
	}
	res, err := h.svc.SubmitTeamMission(r, tc, orchestrator.SubmitTeamMissionInput{
		ProjectID:            req.ProjectID,
		TeamID:               req.TeamID,
		WorkflowTemplateID:   req.WorkflowTemplateID,
		Goal:                 req.Goal,
		ModelProviderID:      req.ModelProviderID,
		EntrySource:          req.EntrySource,
		SceneType:            req.SceneType,
		ExecuteNow:           executeNow,
		CandidatePlan:        req.CandidatePlan,
		ContextRefs:          req.ContextRefs,
		DerivedFromMissionID: req.DerivedFromMissionID,
	})
	if err != nil {
		if domwf.IsDAGError(err) {
			return FailKey(r, http.StatusUnprocessableEntity, CodeDAGInvalid, "error.dag_invalid", nil)
		}
		return MapDomainError(r, err)
	}
	status := http.StatusAccepted
	msg := "accepted"
	if !executeNow {
		status = http.StatusCreated
		msg = "created"
	}
	return jsonWithStatus(status, Envelope{
		Code:      CodeOK,
		Message:   msg,
		Data:      res,
		RequestID: tenancy.RequestIDFromContext(r),
	})
}

func (h *OrchestratorHandlers) ListMissions(r *web.Request) *web.Response {
	tc, err := tenancy.FromContext(r)
	if err != nil {
		return MapDomainError(r, err)
	}
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	pageSize, _ := strconv.Atoi(r.URL.Query().Get("page_size"))
	if pageSize <= 0 {
		if lim, _ := strconv.Atoi(r.URL.Query().Get("limit")); lim > 0 {
			pageSize = lim
		}
	}
	statusFilter := strings.TrimSpace(r.URL.Query().Get("status"))
	query := strings.TrimSpace(r.URL.Query().Get("q"))
	projectID := strings.TrimSpace(r.URL.Query().Get("project_id"))
	pageData, err := h.svc.ListMissions(r, tc, page, pageSize, statusFilter, query, projectID)
	if err != nil {
		return MapDomainError(r, err)
	}
	return OK(r, pageData)
}

func (h *OrchestratorHandlers) ExecuteMission(r *web.Request) *web.Response {
	tc, err := tenancy.FromContext(r)
	if err != nil {
		return MapDomainError(r, err)
	}
	res, err := h.svc.ExecuteMission(r, tc, r.PathValue("mission"))
	if err != nil {
		return MapDomainError(r, err)
	}
	return jsonWithStatus(http.StatusAccepted, Envelope{
		Code:      CodeOK,
		Message:   "accepted",
		Data:      res,
		RequestID: tenancy.RequestIDFromContext(r),
	})
}

func (h *OrchestratorHandlers) ListPendingApprovals(r *web.Request) *web.Response {
	tc, err := tenancy.FromContext(r)
	if err != nil {
		return MapDomainError(r, err)
	}
	items, err := h.svc.ListPendingApprovals(r, tc)
	if err != nil {
		return MapDomainError(r, err)
	}
	return OK(r, map[string]any{"items": items})
}

type decideApprovalReq struct {
	Decision string `json:"decision"`
	Note     string `json:"note"`
}

func (h *OrchestratorHandlers) DecideApproval(r *web.Request) *web.Response {
	tc, err := tenancy.FromContext(r)
	if err != nil {
		return MapDomainError(r, err)
	}
	approvalID := r.PathValue("approval")
	req, err := r.JSON[decideApprovalReq]()
	if err != nil {
		return FailKey(r, http.StatusBadRequest, CodeInvalidParam, "api.invalid_json", nil)
	}
	apr, err := h.svc.DecideApproval(r, tc, approvalID, orchestrator.DecideApprovalInput{
		Decision: req.Decision,
		Note:     req.Note,
	})
	if err != nil {
		return MapDomainError(r, err)
	}
	return OK(r, apr)
}

func (h *OrchestratorHandlers) CancelMissionRun(r *web.Request) *web.Response {
	tc, err := tenancy.FromContext(r)
	if err != nil {
		return MapDomainError(r, err)
	}
	runID := r.PathValue("run")
	run, err := h.svc.CancelMissionRun(r, tc, runID)
	if err != nil {
		return MapDomainError(r, err)
	}
	return OK(r, run)
}

func (h *OrchestratorHandlers) ContinueMissionRun(r *web.Request) *web.Response {
	tc, err := tenancy.FromContext(r)
	if err != nil {
		return MapDomainError(r, err)
	}
	if err := h.svc.ResumePausedRun(r, tc, r.PathValue("run"), "continue"); err != nil {
		return MapDomainError(r, err)
	}
	return OK(r, map[string]string{"status": "continued"})
}

type reviseRunReq struct {
	Action           string `json:"action"`
	Note             string `json:"note"`
	TargetWorkItemID string `json:"target_work_item_id"`
}

func (h *OrchestratorHandlers) ReviseMissionRun(r *web.Request) *web.Response {
	tc, err := tenancy.FromContext(r)
	if err != nil {
		return MapDomainError(r, err)
	}
	req, err := r.JSON[reviseRunReq]()
	if err != nil {
		return FailKey(r, http.StatusBadRequest, CodeInvalidParam, "api.invalid_json", nil)
	}
	runID := r.PathValue("run")
	if err := h.svc.RevisePausedRun(r, tc, runID, req.Action, req.TargetWorkItemID, req.Note); err != nil {
		return MapDomainError(r, err)
	}
	if err := h.svc.ResumePausedRun(r, tc, runID, "continue"); err != nil {
		return MapDomainError(r, err)
	}
	return OK(r, map[string]string{"status": "revised"})
}

func (h *OrchestratorHandlers) PushMissionBranch(r *web.Request) *web.Response {
	tc, err := tenancy.FromContext(r)
	if err != nil {
		return MapDomainError(r, err)
	}
	branch, err := h.svc.PushMissionBranch(r, tc, r.PathValue("run"))
	if err != nil {
		return MapDomainError(r, err)
	}
	return OK(r, map[string]any{"branch": branch})
}

func (h *OrchestratorHandlers) RetryFailedWorkItem(r *web.Request) *web.Response {
	tc, err := tenancy.FromContext(r)
	if err != nil {
		return MapDomainError(r, err)
	}
	wi, err := h.svc.RetryFailedWorkItem(r, tc, r.PathValue("work_item"))
	if err != nil {
		return MapDomainError(r, err)
	}
	return OK(r, wi)
}

func (h *OrchestratorHandlers) RecoverExpiredLeases(r *web.Request) *web.Response {
	tc, err := tenancy.FromContext(r)
	if err != nil {
		return MapDomainError(r, err)
	}
	rep, err := h.svc.RecoverExpiredLeases(r, tc)
	if err != nil {
		return MapDomainError(r, err)
	}
	return OK(r, rep)
}

type startResearchTeamReq struct {
	Topic           string `json:"topic"`
	ProjectID       string `json:"project_id"`
	ModelProviderID string `json:"model_provider_id"`
}

func (h *OrchestratorHandlers) StartResearchTeamMission(r *web.Request) *web.Response {
	tc, err := tenancy.FromContext(r)
	if err != nil {
		return MapDomainError(r, err)
	}
	req, err := r.JSON[startResearchTeamReq]()
	if err != nil {
		return FailKey(r, http.StatusBadRequest, CodeInvalidParam, "api.invalid_json", nil)
	}
	res, err := h.svc.StartDefaultResearchTeamMission(r, tc, orchestrator.StartResearchTeamMissionInput{
		Topic:           req.Topic,
		ProjectID:       req.ProjectID,
		ModelProviderID: req.ModelProviderID,
	})
	if err != nil {
		return MapDomainError(r, err)
	}
	return jsonWithStatus(http.StatusAccepted, Envelope{
		Code:      CodeOK,
		Message:   "accepted",
		Data:      res,
		RequestID: tenancy.RequestIDFromContext(r),
	})
}

type startDevelopmentTeamReq struct {
	Topic           string `json:"topic"`
	ProjectID       string `json:"project_id"`
	ModelProviderID string `json:"model_provider_id"`
	// RepoURL is rejected by the service; kept only so unknown clients get a clear 400.
	RepoURL string `json:"repo_url"`
}

func (h *OrchestratorHandlers) StartDevelopmentTeamMission(r *web.Request) *web.Response {
	tc, err := tenancy.FromContext(r)
	if err != nil {
		return MapDomainError(r, err)
	}
	req, err := r.JSON[startDevelopmentTeamReq]()
	if err != nil {
		return FailKey(r, http.StatusBadRequest, CodeInvalidParam, "api.invalid_json", nil)
	}
	res, err := h.svc.StartDefaultDevelopmentTeamMission(r, tc, orchestrator.StartPresetMissionInput{
		Topic:           req.Topic,
		RepoURL:         req.RepoURL,
		ProjectID:       req.ProjectID,
		ModelProviderID: req.ModelProviderID,
	})
	if err != nil {
		return MapDomainError(r, err)
	}
	return jsonWithStatus(http.StatusAccepted, Envelope{
		Code:      CodeOK,
		Message:   "accepted",
		Data:      res,
		RequestID: tenancy.RequestIDFromContext(r),
	})
}

func (h *OrchestratorHandlers) StartContentTeamMission(r *web.Request) *web.Response {
	tc, err := tenancy.FromContext(r)
	if err != nil {
		return MapDomainError(r, err)
	}
	req, err := r.JSON[startResearchTeamReq]()
	if err != nil {
		return FailKey(r, http.StatusBadRequest, CodeInvalidParam, "api.invalid_json", nil)
	}
	res, err := h.svc.StartDefaultContentTeamMission(r, tc, orchestrator.StartPresetMissionInput{
		Topic:           req.Topic,
		ProjectID:       req.ProjectID,
		ModelProviderID: req.ModelProviderID,
	})
	if err != nil {
		return MapDomainError(r, err)
	}
	return jsonWithStatus(http.StatusAccepted, Envelope{
		Code:      CodeOK,
		Message:   "accepted",
		Data:      res,
		RequestID: tenancy.RequestIDFromContext(r),
	})
}

type cloneGCReq struct {
	RetentionHours int   `json:"retention_hours"`
	KeepPerProject int   `json:"keep_per_project"`
	DryRun         *bool `json:"dry_run"`
}

// StartCloneGC only validates and enqueues the reclamation Job (ARCHITECTURE.md §7.3, V1.5-S4);
// filesystem traversal happens on the Worker.
func (h *OrchestratorHandlers) StartCloneGC(r *web.Request) *web.Response {
	tc, err := tenancy.FromContext(r)
	if err != nil {
		return MapDomainError(r, err)
	}
	req, _ := r.JSON[cloneGCReq]()
	dryRun := false
	if req.DryRun != nil {
		dryRun = *req.DryRun
	}
	out, err := h.svc.StartCloneGC(r, tc, orchestrator.CloneGCInput{
		RetentionHours: req.RetentionHours,
		KeepPerProject: req.KeepPerProject,
		DryRun:         dryRun,
	})
	if err != nil {
		return MapDomainError(r, err)
	}
	return Accepted(r, map[string]any{
		"dispatched":       true,
		"dry_run":          out.DryRun,
		"retention_hours":  out.RetentionHours,
		"keep_per_project": out.KeepPerProject,
	})
}

type updateMissionReq struct {
	ProjectID string `json:"project_id"`
}

// UpdateMissionProject reassigns the mission to another project (V1.6 backfill).
func (h *OrchestratorHandlers) UpdateMissionProject(r *web.Request) *web.Response {
	tc, err := tenancy.FromContext(r)
	if err != nil {
		return MapDomainError(r, err)
	}
	req, err := r.JSON[updateMissionReq]()
	if err != nil {
		return FailKey(r, http.StatusBadRequest, CodeInvalidParam, "api.invalid_json", nil)
	}
	msn, err := h.svc.UpdateMissionProject(r, tc, r.PathValue("mission"), req.ProjectID)
	if err != nil {
		return MapDomainError(r, err)
	}
	return OK(r, msn)
}

func (h *OrchestratorHandlers) GetMissionContext(r *web.Request) *web.Response {
	tc, err := tenancy.FromContext(r)
	if err != nil {
		return MapDomainError(r, err)
	}
	view, err := h.svc.GetMissionContext(r, tc, r.PathValue("mission"))
	if err != nil {
		return MapDomainError(r, err)
	}
	return OK(r, view)
}

func (h *OrchestratorHandlers) AddContextRef(r *web.Request) *web.Response {
	tc, err := tenancy.FromContext(r)
	if err != nil {
		return MapDomainError(r, err)
	}
	req, err := r.JSON[dommsn.ContextRef]()
	if err != nil {
		return FailKey(r, http.StatusBadRequest, CodeInvalidParam, "api.invalid_json", nil)
	}
	ref, err := h.svc.AddContextRef(r, tc, r.PathValue("mission"), req.SourceType, req.SourceID)
	if err != nil {
		return MapDomainError(r, err)
	}
	return OK(r, ref)
}

func (h *OrchestratorHandlers) DeleteContextRef(r *web.Request) *web.Response {
	tc, err := tenancy.FromContext(r)
	if err != nil {
		return MapDomainError(r, err)
	}
	if err := h.svc.DeleteContextRef(r, tc, r.PathValue("mission"), r.PathValue("ref")); err != nil {
		return MapDomainError(r, err)
	}
	return OK(r, map[string]any{"deleted": true})
}

func (h *OrchestratorHandlers) DeleteDerivedFrom(r *web.Request) *web.Response {
	tc, err := tenancy.FromContext(r)
	if err != nil {
		return MapDomainError(r, err)
	}
	if err := h.svc.DeleteDerivedFrom(r, tc, r.PathValue("mission")); err != nil {
		return MapDomainError(r, err)
	}
	return OK(r, map[string]any{"deleted": true})
}
