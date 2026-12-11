package inertiaadapter

import (
	"fmt"
	"io"
	"net/http"
	"strconv"

	"go.laravel.com/web"

	appagt "mosaic/application/agent"
	appmsn "mosaic/application/mission"
	domagt "mosaic/domain/agent"
	"mosaic/domain/tenancy"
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
		return Fail(r, http.StatusBadRequest, CodeInvalidParam, "invalid JSON payload", nil)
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

type createAgentReq struct {
	Name         string          `json:"name"`
	Description  string          `json:"description"`
	Instructions string          `json:"instructions"`
	ModelName    string          `json:"model_name"`
	Capabilities []string        `json:"capabilities"`
	Policies     domagt.Policies `json:"policies"`
}

func (h *AgentHandlers) CreateAgent(r *web.Request) *web.Response {
	tc, err := tenancy.FromContext(r)
	if err != nil {
		return MapDomainError(r, err)
	}
	req, err := r.JSON[createAgentReq]()
	if err != nil {
		return Fail(r, http.StatusBadRequest, CodeInvalidParam, "invalid JSON payload", nil)
	}
	agt, ver, err := h.svc.CreateAgent(r, tc, appagt.CreateAgentInput{
		Name:         req.Name,
		Description:  req.Description,
		Instructions: req.Instructions,
		ModelName:    req.ModelName,
		Capabilities: req.Capabilities,
		Policies:     req.Policies,
	})
	if err != nil {
		return MapDomainError(r, err)
	}
	return Created(r, map[string]any{"agent": agt, "version": ver})
}

func (h *AgentHandlers) UpdateAgent(r *web.Request) *web.Response {
	tc, err := tenancy.FromContext(r)
	if err != nil {
		return MapDomainError(r, err)
	}
	agentID := r.PathValue("agent")
	req, err := r.JSON[createAgentReq]()
	if err != nil {
		return Fail(r, http.StatusBadRequest, CodeInvalidParam, "invalid JSON payload", nil)
	}
	agt, ver, err := h.svc.UpdateAgent(r, tc, agentID, appagt.UpdateAgentInput{
		Name:         req.Name,
		Description:  req.Description,
		Instructions: req.Instructions,
		ModelName:    req.ModelName,
		Capabilities: req.Capabilities,
		Policies:     req.Policies,
	})
	if err != nil {
		return MapDomainError(r, err)
	}
	return OK(r, map[string]any{"agent": agt, "version": ver})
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

func (h *AgentHandlers) ListAgentVersions(r *web.Request) *web.Response {
	tc, err := tenancy.FromContext(r)
	if err != nil {
		return MapDomainError(r, err)
	}
	agentID := r.PathValue("agent")
	items, err := h.svc.ListAgentVersions(r, tc, agentID)
	if err != nil {
		return MapDomainError(r, err)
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
		return Fail(r, http.StatusBadRequest, CodeInvalidParam, "invalid JSON payload", nil)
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
	items, err := h.svc.ListMissions(r, tc, limit)
	if err != nil {
		return MapDomainError(r, err)
	}
	return OK(r, map[string]any{"items": items})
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
		return Fail(r, http.StatusBadRequest, CodeInvalidParam, "invalid JSON payload", nil)
	}
	doc, err := h.svc.CreateDocument(r, tc, req.ProjectID, req.Title, req.Content)
	if err != nil {
		return MapDomainError(r, err)
	}
	return Created(r, doc)
}

func (h *MissionHandlers) SearchDocuments(r *web.Request) *web.Response {
	tc, err := tenancy.FromContext(r)
	if err != nil {
		return MapDomainError(r, err)
	}
	projID := r.URL.Query().Get("project_id")
	q := r.URL.Query().Get("q")
	docs, err := h.svc.SearchDocuments(r, tc, projID, q)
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
		return Fail(r, http.StatusBadRequest, CodeInvalidParam, "invalid JSON payload", nil)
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
	items, err := h.svc.ListArtifacts(r, tc, limit)
	if err != nil {
		return MapDomainError(r, err)
	}
	return OK(r, map[string]any{"items": items})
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
		return Fail(r, http.StatusInternalServerError, CodeInternalError, "failed to read artifact", nil)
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
