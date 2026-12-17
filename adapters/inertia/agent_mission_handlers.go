package inertiaadapter

import (
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"

	"go.laravel.com/web"

	appagt "mosaic/application/agent"
	appmsn "mosaic/application/mission"
	domagt "mosaic/domain/agent"
	"mosaic/domain/tenancy"
	"mosaic/runtime/tools"
)

// --- Agent & ModelProvider Handlers ---

type AgentHandlers struct {
	svc *appagt.Service
}

func NewAgentHandlers(svc *appagt.Service) *AgentHandlers {
	return &AgentHandlers{svc: svc}
}

type createProviderReq struct {
	Name         string              `json:"name"`
	ProviderType domagt.ProviderType `json:"provider_type"`
	BaseURL      string              `json:"base_url"`
	DefaultModel string              `json:"default_model"`
	SecretID     string              `json:"secret_id"`
	IsDefault    bool                `json:"is_default"`
}

func (h *AgentHandlers) CreateModelProvider(r *web.Request) *web.Response {
	tc, err := tenancy.FromContext(r)
	if err != nil {
		return MapDomainError(r, err)
	}
	req, err := r.JSON[createProviderReq]()
	if err != nil {
		return FailKey(r, http.StatusBadRequest, CodeInvalidParam, "api.invalid_json", nil)
	}
	dto, err := h.svc.CreateModelProvider(r, tc, appagt.CreateModelProviderInput{
		Name:         req.Name,
		ProviderType: req.ProviderType,
		BaseURL:      req.BaseURL,
		DefaultModel: req.DefaultModel,
		SecretID:     req.SecretID,
		IsDefault:    req.IsDefault,
	})
	if err != nil {
		return MapDomainError(r, err)
	}
	return Created(r, dto)
}

func (h *AgentHandlers) UpdateModelProvider(r *web.Request) *web.Response {
	tc, err := tenancy.FromContext(r)
	if err != nil {
		return MapDomainError(r, err)
	}
	req, err := r.JSON[createProviderReq]()
	if err != nil {
		return FailKey(r, http.StatusBadRequest, CodeInvalidParam, "api.invalid_json", nil)
	}
	dto, err := h.svc.UpdateModelProvider(r, tc, r.PathValue("provider"), appagt.CreateModelProviderInput{
		Name:         req.Name,
		ProviderType: req.ProviderType,
		BaseURL:      req.BaseURL,
		DefaultModel: req.DefaultModel,
		SecretID:     req.SecretID,
		IsDefault:    req.IsDefault,
	})
	if err != nil {
		return MapDomainError(r, err)
	}
	return OK(r, dto)
}

func (h *AgentHandlers) DeleteModelProvider(r *web.Request) *web.Response {
	tc, err := tenancy.FromContext(r)
	if err != nil {
		return MapDomainError(r, err)
	}
	if err := h.svc.DeleteModelProvider(r, tc, r.PathValue("provider")); err != nil {
		return MapDomainError(r, err)
	}
	return OK(r, map[string]any{"deleted": true})
}

func (h *AgentHandlers) ListModelProviders(r *web.Request) *web.Response {
	tc, err := tenancy.FromContext(r)
	if err != nil {
		return MapDomainError(r, err)
	}
	items, err := h.svc.ListModelProviders(r, tc)
	if err != nil {
		return MapDomainError(r, err)
	}
	return OK(r, map[string]any{"items": items})
}

func (h *AgentHandlers) ListProviderModels(r *web.Request) *web.Response {
	tc, err := tenancy.FromContext(r)
	if err != nil {
		return MapDomainError(r, err)
	}
	providerID := strings.TrimSpace(r.PathValue("provider"))
	items, err := h.svc.ListProviderModels(r, tc, providerID)
	if err != nil {
		return MapDomainError(r, err)
	}
	return OK(r, map[string]any{"id": providerID, "items": items})
}

type probeModelsReq struct {
	ProviderType domagt.ProviderType `json:"provider_type"`
	BaseURL      string              `json:"base_url"`
	SecretID     string              `json:"secret_id"`
}

func (h *AgentHandlers) ProbeModels(r *web.Request) *web.Response {
	tc, err := tenancy.FromContext(r)
	if err != nil {
		return MapDomainError(r, err)
	}
	req, err := r.JSON[probeModelsReq]()
	if err != nil {
		return FailKey(r, http.StatusBadRequest, CodeInvalidParam, "api.invalid_json", nil)
	}
	items, err := h.svc.ProbeModels(r, tc, req.ProviderType, req.BaseURL, req.SecretID)
	if err != nil {
		return MapDomainError(r, err)
	}
	return OK(r, map[string]any{"items": items})
}

type createAgentReq struct {
	Name            string          `json:"name"`
	Description     string          `json:"description"`
	Instructions    string          `json:"instructions"`
	ModelName       string          `json:"model_name"`
	ModelProviderID string          `json:"model_provider_id"`
	Capabilities    []string        `json:"capabilities"`
	Policies        domagt.Policies `json:"policies"`
}

func (h *AgentHandlers) CreateAgent(r *web.Request) *web.Response {
	tc, err := tenancy.FromContext(r)
	if err != nil {
		return MapDomainError(r, err)
	}
	req, err := r.JSON[createAgentReq]()
	if err != nil {
		return FailKey(r, http.StatusBadRequest, CodeInvalidParam, "api.invalid_json", nil)
	}
	agt, err := h.svc.CreateAgent(r, tc, appagt.CreateAgentInput{
		Name:            req.Name,
		Description:     req.Description,
		Instructions:    req.Instructions,
		ModelName:       req.ModelName,
		ModelProviderID: req.ModelProviderID,
		Capabilities:    req.Capabilities,
		Policies:        req.Policies,
	})
	if err != nil {
		return MapDomainError(r, err)
	}
	return Created(r, map[string]any{"agent": agt})
}

func (h *AgentHandlers) UpdateAgent(r *web.Request) *web.Response {
	tc, err := tenancy.FromContext(r)
	if err != nil {
		return MapDomainError(r, err)
	}
	agentID := r.PathValue("agent")
	req, err := r.JSON[createAgentReq]()
	if err != nil {
		return FailKey(r, http.StatusBadRequest, CodeInvalidParam, "api.invalid_json", nil)
	}
	agt, err := h.svc.UpdateAgent(r, tc, agentID, appagt.UpdateAgentInput{
		Name:            req.Name,
		Description:     req.Description,
		Instructions:    req.Instructions,
		ModelName:       req.ModelName,
		ModelProviderID: req.ModelProviderID,
		Capabilities:    req.Capabilities,
		Policies:        req.Policies,
	})
	if err != nil {
		return MapDomainError(r, err)
	}
	return OK(r, map[string]any{"agent": agt})
}

func (h *AgentHandlers) ArchiveAgent(r *web.Request) *web.Response {
	tc, err := tenancy.FromContext(r)
	if err != nil {
		return MapDomainError(r, err)
	}
	agt, err := h.svc.ArchiveAgent(r, tc, r.PathValue("agent"))
	if err != nil {
		return MapDomainError(r, err)
	}
	return OK(r, agt)
}

func (h *AgentHandlers) ListAgents(r *web.Request) *web.Response {
	tc, err := tenancy.FromContext(r)
	if err != nil {
		return MapDomainError(r, err)
	}
	items, err := h.svc.ListAgents(r, tc)
	if err != nil {
		return MapDomainError(r, err)
	}
	return OK(r, map[string]any{"items": items})
}

// ListTools returns the read-only builtin tool catalog for Agent allowed_tools pickers.
func (h *AgentHandlers) ListTools(r *web.Request) *web.Response {
	if _, err := tenancy.FromContext(r); err != nil {
		return MapDomainError(r, err)
	}
	type toolItem struct {
		Name               string `json:"name"`
		Description        string `json:"description"`
		RequiredPermission string `json:"required_permission,omitempty"`
		HasSideEffect      bool   `json:"has_side_effect"`
		RequiresApproval   bool   `json:"requires_approval"`
	}
	specs := tools.BuiltinCatalog()
	items := make([]toolItem, 0, len(specs))
	for _, s := range specs {
		items = append(items, toolItem{
			Name:               s.Name,
			Description:        s.Description,
			RequiredPermission: s.RequiredPermission,
			HasSideEffect:      s.HasSideEffect,
			RequiresApproval:   s.RequiresApproval,
		})
	}
	return OK(r, map[string]any{"items": items})
}

func (h *AgentHandlers) UsageSummary(r *web.Request) *web.Response {
	tc, err := tenancy.FromContext(r)
	if err != nil {
		return MapDomainError(r, err)
	}
	sum, err := h.svc.UsageSummary(r, tc)
	if err != nil {
		return MapDomainError(r, err)
	}
	return OK(r, sum)
}

// --- Quick Ask, Mission & Document Handlers ---

type MissionHandlers struct {
	svc *appmsn.Service
}

func NewMissionHandlers(svc *appmsn.Service) *MissionHandlers {
	return &MissionHandlers{svc: svc}
}

type quickAskReq struct {
	Prompt          string `json:"prompt"`
	ProjectID       string `json:"project_id"`
	AgentID         string `json:"agent_id"`
	ModelProviderID string `json:"model_provider_id"`
	EntrySource     string `json:"entry_source"`
}

func (h *MissionHandlers) SubmitQuickAsk(r *web.Request) *web.Response {
	tc, err := tenancy.FromContext(r)
	if err != nil {
		return MapDomainError(r, err)
	}
	req, err := r.JSON[quickAskReq]()
	if err != nil {
		return FailKey(r, http.StatusBadRequest, CodeInvalidParam, "api.invalid_json", nil)
	}
	res, err := h.svc.SubmitQuickAsk(r, tc, appmsn.QuickAskInput{
		Prompt:          req.Prompt,
		ProjectID:       req.ProjectID,
		AgentID:         req.AgentID,
		ModelProviderID: req.ModelProviderID,
		EntrySource:     req.EntrySource,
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

func (h *MissionHandlers) ListMissions(r *web.Request) *web.Response {
	tc, err := tenancy.FromContext(r)
	if err != nil {
		return MapDomainError(r, err)
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	statusFilter := strings.TrimSpace(r.URL.Query().Get("status"))
	items, err := h.svc.ListMissions(r, tc, limit)
	if err != nil {
		return MapDomainError(r, err)
	}
	type missionListItem struct {
		ID              string `json:"id"`
		ProjectID       string `json:"project_id"`
		Title           string `json:"title"`
		Goal            string `json:"goal"`
		Status          string `json:"status"`
		CreatedAt       any    `json:"created_at"`
		UpdatedAt       any    `json:"updated_at"`
		LatestRunID     string `json:"latest_run_id,omitempty"`
		LatestRunStatus string `json:"latest_run_status,omitempty"`
	}
	out := make([]missionListItem, 0, len(items))
	for _, m := range items {
		if statusFilter != "" && string(m.Status) != statusFilter {
			continue
		}
		item := missionListItem{
			ID:        m.ID,
			ProjectID: m.ProjectID,
			Title:     m.Title,
			Goal:      m.Goal,
			Status:    string(m.Status),
			CreatedAt: m.CreatedAt,
			UpdatedAt: m.UpdatedAt,
		}
		if run, err := h.svc.FindLatestRunByMission(r, tc, m.ID); err == nil {
			item.LatestRunID = run.ID
			item.LatestRunStatus = string(run.Status)
		}
		out = append(out, item)
	}
	return OK(r, map[string]any{"items": out})
}

func (h *MissionHandlers) GetRunDetail(r *web.Request) *web.Response {
	tc, err := tenancy.FromContext(r)
	if err != nil {
		return MapDomainError(r, err)
	}
	runID := r.PathValue("run")
	detail, err := h.svc.GetRunDetail(r, tc, runID)
	if err != nil {
		return MapDomainError(r, err)
	}
	return OK(r, detail)
}

func (h *MissionHandlers) GetRunStream(r *web.Request) *web.Response {
	tc, err := tenancy.FromContext(r)
	if err != nil {
		return MapDomainError(r, err)
	}
	runID := r.PathValue("run")
	since := r.URL.Query().Get("since")
	snap, err := h.svc.GetRunStream(r, tc, runID, since)
	if err != nil {
		return MapDomainError(r, err)
	}
	return OK(r, snap)
}

type createDocReq struct {
	ProjectID string `json:"project_id"`
	Title     string `json:"title"`
	Content   string `json:"content"`
}

func (h *MissionHandlers) CreateDocument(r *web.Request) *web.Response {
	tc, err := tenancy.FromContext(r)
	if err != nil {
		return MapDomainError(r, err)
	}
	req, err := r.JSON[createDocReq]()
	if err != nil {
		return FailKey(r, http.StatusBadRequest, CodeInvalidParam, "api.invalid_json", nil)
	}
	doc, err := h.svc.CreateDocument(r, tc, req.ProjectID, req.Title, req.Content)
	if err != nil {
		return MapDomainError(r, err)
	}
	return Created(r, doc)
}

func (h *MissionHandlers) UpdateDocument(r *web.Request) *web.Response {
	tc, err := tenancy.FromContext(r)
	if err != nil {
		return MapDomainError(r, err)
	}
	req, err := r.JSON[createDocReq]()
	if err != nil {
		return FailKey(r, http.StatusBadRequest, CodeInvalidParam, "api.invalid_json", nil)
	}
	doc, err := h.svc.UpdateDocument(r, tc, r.PathValue("document"), req.Title, req.Content)
	if err != nil {
		return MapDomainError(r, err)
	}
	return OK(r, doc)
}

func (h *MissionHandlers) DeleteDocument(r *web.Request) *web.Response {
	tc, err := tenancy.FromContext(r)
	if err != nil {
		return MapDomainError(r, err)
	}
	if err := h.svc.DeleteDocument(r, tc, r.PathValue("document")); err != nil {
		return MapDomainError(r, err)
	}
	return OK(r, map[string]any{"deleted": true})
}

func (h *MissionHandlers) ListDocumentVersions(r *web.Request) *web.Response {
	tc, err := tenancy.FromContext(r)
	if err != nil {
		return MapDomainError(r, err)
	}
	versions, err := h.svc.ListDocumentVersions(r, tc, r.PathValue("document"))
	if err != nil {
		return MapDomainError(r, err)
	}
	return OK(r, map[string]any{"items": versions})
}

func (h *MissionHandlers) GetDocumentVersion(r *web.Request) *web.Response {
	tc, err := tenancy.FromContext(r)
	if err != nil {
		return MapDomainError(r, err)
	}
	versionNumber, err := strconv.Atoi(r.PathValue("version"))
	if err != nil || versionNumber <= 0 {
		return FailKey(r, http.StatusBadRequest, CodeInvalidParam, "error.invalid_argument", nil)
	}
	version, err := h.svc.GetDocumentVersion(r, tc, r.PathValue("document"), versionNumber)
	if err != nil {
		return MapDomainError(r, err)
	}
	return OK(r, version)
}

func (h *MissionHandlers) SearchDocuments(r *web.Request) *web.Response {
	tc, err := tenancy.FromContext(r)
	if err != nil {
		return MapDomainError(r, err)
	}
	projID := r.URL.Query().Get("project_id")
	q := r.URL.Query().Get("q")
	includeArchived := r.URL.Query().Get("include_archived") == "1"
	docs, err := h.svc.SearchDocuments(r, tc, projID, q, includeArchived)
	if err != nil {
		return MapDomainError(r, err)
	}
	return OK(r, map[string]any{"items": docs})
}

type researchMissionReq struct {
	Topic           string `json:"topic"`
	ProjectID       string `json:"project_id"`
	AgentID         string `json:"agent_id"`
	ModelProviderID string `json:"model_provider_id"`
}

func (h *MissionHandlers) SubmitResearchMission(r *web.Request) *web.Response {
	tc, err := tenancy.FromContext(r)
	if err != nil {
		return MapDomainError(r, err)
	}
	req, err := r.JSON[researchMissionReq]()
	if err != nil {
		return FailKey(r, http.StatusBadRequest, CodeInvalidParam, "api.invalid_json", nil)
	}
	res, err := h.svc.SubmitResearchMission(r, tc, appmsn.ResearchMissionInput{
		Topic:           req.Topic,
		ProjectID:       req.ProjectID,
		AgentID:         req.AgentID,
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

func (h *MissionHandlers) VerifyRunIntegrity(r *web.Request) *web.Response {
	tc, err := tenancy.FromContext(r)
	if err != nil {
		return MapDomainError(r, err)
	}
	runID := r.PathValue("run")
	report, err := h.svc.VerifyRunIntegrity(r, tc, runID)
	if err != nil {
		return MapDomainError(r, err)
	}
	return OK(r, report)
}

func (h *MissionHandlers) ListArtifacts(r *web.Request) *web.Response {
	tc, err := tenancy.FromContext(r)
	if err != nil {
		return MapDomainError(r, err)
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	projectID := strings.TrimSpace(r.URL.Query().Get("project_id"))
	query := strings.TrimSpace(r.URL.Query().Get("q"))
	items, err := h.svc.ListArtifacts(r, tc, projectID, query, limit)
	if err != nil {
		return MapDomainError(r, err)
	}
	return OK(r, map[string]any{"items": items})
}

func (h *MissionHandlers) SaveArtifactAsDocument(r *web.Request) *web.Response {
	tc, err := tenancy.FromContext(r)
	if err != nil {
		return MapDomainError(r, err)
	}
	doc, err := h.svc.SaveArtifactAsDocument(r, tc, r.PathValue("artifact"))
	if err != nil {
		return MapDomainError(r, err)
	}
	return Created(r, doc)
}

func (h *MissionHandlers) GetArtifactDetail(r *web.Request) *web.Response {
	tc, err := tenancy.FromContext(r)
	if err != nil {
		return MapDomainError(r, err)
	}
	artID := r.PathValue("artifact")
	detail, err := h.svc.GetArtifactDetail(r, tc, artID)
	if err != nil {
		return MapDomainError(r, err)
	}
	return OK(r, detail)
}

func (h *MissionHandlers) DownloadArtifact(r *web.Request) *web.Response {
	tc, err := tenancy.FromContext(r)
	if err != nil {
		return MapDomainError(r, err)
	}
	artID := r.PathValue("artifact")
	art, rc, err := h.svc.OpenArtifactDownload(r, tc, artID)
	if err != nil {
		return MapDomainError(r, err)
	}
	defer rc.Close()

	data, err := io.ReadAll(io.LimitReader(rc, 10<<20))
	if err != nil {
		return FailKey(r, http.StatusInternalServerError, CodeInternalError, "api.artifact_read_failed", nil)
	}
	mime := art.MIMEType
	if mime == "" {
		mime = "application/octet-stream"
	}
	hdr := make(http.Header)
	hdr.Set("Content-Type", mime)
	hdr.Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, art.Name))
	hdr.Set("X-Content-SHA256", art.ContentSHA256)
	return &web.Response{
		Status: http.StatusOK,
		Header: hdr,
		Body:   data,
	}
}
