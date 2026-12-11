package mission

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	appgov "mosaic/application/governance"
	"mosaic/application/ports"
	domagt "mosaic/domain/agent"
	domgov "mosaic/domain/governance"
	dommsn "mosaic/domain/mission"
	domrt "mosaic/domain/runtime"
	"mosaic/domain/shared"
	"mosaic/domain/tenancy"
)

type QuickAskInput struct {
	Prompt          string
	ProjectID       string // optional: defaults to user's auto-provisioned project
	AgentID         string // optional: defaults to user's auto-provisioned default agent
	ModelProviderID string // optional: defaults to org's default provider or mock fallback
	EntrySource     string // "quick_ask" | "scene_card"
}

type QuickAskResult struct {
	Mission    dommsn.Mission    `json:"mission"`
	MissionRun dommsn.MissionRun `json:"mission_run"`
	Execution  dommsn.Execution  `json:"execution"`
}

type RunDetail struct {
	Mission    dommsn.Mission     `json:"mission"`
	MissionRun dommsn.MissionRun  `json:"mission_run"`
	WorkItems  []dommsn.WorkItem  `json:"work_items"`
	Executions []dommsn.Execution `json:"executions"`
	Artifacts  []dommsn.Artifact  `json:"artifacts"`
}

type Service struct {
	tx              ports.TxManager
	clock           ports.Clock
	jobs            ports.JobDispatcher
	jobFactory      ports.SingleAgentJobFactory
	providerBuilder ports.ModelProviderBuilder
	toolBuilder     ports.ToolSetBuilder
	runtime         domrt.AgentRuntime
	cipher          domgov.SecretCipher

	tenancy   tenancy.TenancyRepository
	agents    domagt.AgentRepository
	providers domagt.ModelProviderRepository
	secrets   domgov.SecretRepository
	usage     domagt.UsageRepository
	missions  dommsn.MissionRepository
	docs      dommsn.DocumentRepository
	artifacts dommsn.ArtifactRepository
	gov       *appgov.Service
}

func NewService(
	tx ports.TxManager,
	clock ports.Clock,
	jobs ports.JobDispatcher,
	jobFactory ports.SingleAgentJobFactory,
	providerBuilder ports.ModelProviderBuilder,
	toolBuilder ports.ToolSetBuilder,
	rt domrt.AgentRuntime,
	cipher domgov.SecretCipher,
	tenancyRepo tenancy.TenancyRepository,
	agentRepo domagt.AgentRepository,
	providerRepo domagt.ModelProviderRepository,
	secretRepo domgov.SecretRepository,
	usageRepo domagt.UsageRepository,
	missionRepo dommsn.MissionRepository,
	docRepo dommsn.DocumentRepository,
	artifactRepo dommsn.ArtifactRepository,
	gov *appgov.Service,
) *Service {
	return &Service{
		tx:              tx,
		clock:           clock,
		jobs:            jobs,
		jobFactory:      jobFactory,
		providerBuilder: providerBuilder,
		toolBuilder:     toolBuilder,
		runtime:         rt,
		cipher:          cipher,
		tenancy:         tenancyRepo,
		agents:          agentRepo,
		providers:       providerRepo,
		secrets:         secretRepo,
		usage:           usageRepo,
		missions:        missionRepo,
		docs:            docRepo,
		artifacts:       artifactRepo,
		gov:             gov,
	}
}

// SubmitQuickAsk creates a solo single-agent Mission (team_id = NULL, NO mode field per DOMAIN-MODEL.md §4.1)
// and dispatches async execution to the Queue Worker (ARCHITECTURE.md §9 request/execution isolation).
func (s *Service) SubmitQuickAsk(ctx context.Context, tc tenancy.TenantContext, in QuickAskInput) (QuickAskResult, error) {
	if !tc.Role.CanWriteResources() {
		return QuickAskResult{}, shared.ErrForbidden
	}
	prompt := strings.TrimSpace(in.Prompt)
	if prompt == "" {
		return QuickAskResult{}, fmt.Errorf("%w: prompt is required", shared.ErrInvalidArgument)
	}

	projectID := strings.TrimSpace(in.ProjectID)
	agentID := strings.TrimSpace(in.AgentID)

	if projectID == "" || agentID == "" {
		boot, ok, err := s.tenancy.FindBootstrapState(ctx, tc.UserID)
		if err != nil {
			return QuickAskResult{}, err
		}
		if ok && boot.DefaultOrganizationID == tc.OrganizationID {
			if projectID == "" {
				projectID = boot.DefaultProjectID
			}
			if agentID == "" {
				agentID = boot.DefaultAgentID
			}
		}
		if projectID == "" {
			projects, err := s.tenancy.ListProjects(ctx, tc, "")
			if err != nil || len(projects) == 0 {
				return QuickAskResult{}, fmt.Errorf("%w: no project available in organization", shared.ErrNotFound)
			}
			projectID = projects[0].ID
		}
		if agentID == "" {
			agents, err := s.agents.List(ctx, tc)
			if err != nil || len(agents) == 0 {
				return QuickAskResult{}, fmt.Errorf("%w: no agent available in organization", shared.ErrNotFound)
			}
			agentID = agents[0].ID
		}
	}

	agt, err := s.agents.FindByID(ctx, tc, agentID)
	if err != nil {
		return QuickAskResult{}, err
	}
	if agt.CurrentVersionID == "" {
		return QuickAskResult{}, fmt.Errorf("%w: agent has no active version", shared.ErrInvalidArgument)
	}

	var providerIDPtr *string
	if pid := strings.TrimSpace(in.ModelProviderID); pid != "" {
		if _, err := s.providers.FindByID(ctx, tc, pid); err != nil {
			return QuickAskResult{}, err
		}
		providerIDPtr = &pid
	}

	now := s.clock.NowUTC()
	title := prompt
	if len([]rune(title)) > 60 {
		title = string([]rune(title)[:60]) + "..."
	}

	msnID := shared.NewID(shared.PrefixMission)
	runID := shared.NewID(shared.PrefixMissionRun)
	wiID := shared.NewID(shared.PrefixWorkItem)
	exeID := shared.NewID(shared.PrefixExecution)

	defaultAgentID := agt.ID
	msn := dommsn.Mission{
		ID:              msnID,
		OrganizationID:  tc.OrganizationID,
		ProjectID:       projectID,
		TeamID:          nil, // Quick Ask / single-agent: team_id = NULL, no mode field!
		DefaultAgentID:  &defaultAgentID,
		Title:           title,
		Goal:            prompt,
		Status:          dommsn.MissionReady,
		Version:         1,
		CreatedByUserID: tc.UserID,
		CreatedAt:       now,
		UpdatedAt:       now,
	}
	run := dommsn.MissionRun{
		ID:              runID,
		OrganizationID:  tc.OrganizationID,
		MissionID:       msnID,
		Status:          dommsn.RunQueued,
		Version:         1,
		AgentVersionID:  agt.CurrentVersionID, // frozen AgentVersion snapshot!
		ModelProviderID: providerIDPtr,
		CreatedAt:       now,
		UpdatedAt:       now,
	}
	wi := dommsn.WorkItem{
		ID:             wiID,
		OrganizationID: tc.OrganizationID,
		MissionRunID:   runID,
		Title:          title,
		Description:    prompt,
		AgentID:        agt.ID,
		AgentVersionID: agt.CurrentVersionID,
		DependsOnJSON:  "[]",
		Status:         dommsn.WorkItemReady,
		Version:        1,
		Priority:       0,
		CreatedAt:      now,
		UpdatedAt:      now,
	}
	_, inputRaw, _ := shared.PayloadHash(map[string]any{"prompt": prompt, "project_id": projectID})
	exe := dommsn.Execution{
		ID:             exeID,
		OrganizationID: tc.OrganizationID,
		MissionRunID:   runID,
		WorkItemID:     wiID,
		AgentVersionID: agt.CurrentVersionID,
		ModelProvider:  "pending",
		ModelName:      "pending",
		Status:         dommsn.ExecutionLeased,
		Version:        1,
		InputJSON:      string(inputRaw),
		ToolCallsJSON:  "[]",
		CreatedAt:      now,
		UpdatedAt:      now,
	}

	entrySource := strings.TrimSpace(in.EntrySource)
	if entrySource == "" {
		entrySource = "quick_ask"
	}

	err = s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		if err := s.missions.CreateMissionBundle(txCtx, tc, msn, run, wi, exe); err != nil {
			return err
		}
		_, err := s.gov.RecordEvent(txCtx, tc, "mission_submit", map[string]any{
			"entry_source": entrySource,
			"mission_id":   msn.ID,
			"has_team":     false,
		})
		return err
	})
	if err != nil {
		return QuickAskResult{}, err
	}

	// Dispatch async execution to Queue Worker (never run LLM loop on HTTP goroutine)
	if _, err := s.jobs.Dispatch(ctx, s.jobFactory.NewSingleAgentJob(tc, run.ID, exe.ID)); err != nil {
		return QuickAskResult{}, fmt.Errorf("dispatch single-agent execution: %w", err)
	}

	return QuickAskResult{
		Mission:    msn,
		MissionRun: run,
		Execution:  exe,
	}, nil
}

// ExecuteSingleAgentRun runs inside the Queue Worker with a restored & verified TenantContext.
func (s *Service) ExecuteSingleAgentRun(ctx context.Context, tc tenancy.TenantContext, missionRunID, executionID string) error {
	run, err := s.missions.FindRun(ctx, tc, missionRunID)
	if err != nil {
		return err
	}
	msn, err := s.missions.FindMission(ctx, tc, run.MissionID)
	if err != nil {
		return err
	}
	exe, err := s.missions.FindExecution(ctx, tc, executionID)
	if err != nil {
		return err
	}
	agentVer, err := s.agents.FindVersionByID(ctx, tc, exe.AgentVersionID)
	if err != nil {
		return err
	}

	// Resolve ModelProvider (explicit -> org default -> mock fallback)
	var providerCfg *domagt.ModelProviderConfig
	var apiKey string
	if run.ModelProviderID != nil && *run.ModelProviderID != "" {
		cfg, err := s.providers.FindByID(ctx, tc, *run.ModelProviderID)
		if err != nil {
			return err
		}
		providerCfg = &cfg
	} else if defCfg, ok, err := s.providers.FindDefault(ctx, tc); err == nil && ok {
		providerCfg = &defCfg
	}
	if providerCfg != nil && providerCfg.SecretID != "" {
		sec, err := s.secrets.FindByID(ctx, tc, providerCfg.SecretID)
		if err != nil {
			return err
		}
		if sec.Status != domgov.SecretStatusActive {
			return fmt.Errorf("%w: model provider secret is revoked", shared.ErrForbidden)
		}
		apiKey, err = s.cipher.Decrypt(sec.CiphertextB64, sec.NonceB64, sec.KeyVersion)
		if err != nil {
			return err
		}
	}

	provider, err := s.providerBuilder.Build(providerCfg, apiKey)
	if err != nil {
		return err
	}

	modelName := agentVer.ModelName
	if (modelName == "" || modelName == "default") && providerCfg != nil && providerCfg.DefaultModel != "" {
		modelName = providerCfg.DefaultModel
	}
	if modelName == "" || modelName == "default" {
		modelName = "mock-mosaic-1"
	}

	// Transition Mission/Run/WorkItem/Execution -> running via explicit state machine + CAS!
	now := s.clock.NowUTC()
	if err := s.missions.TransitionMissionStatus(ctx, tc, msn.ID, dommsn.MissionReady, dommsn.MissionRunning, now); err != nil {
		return err
	}
	if err := s.missions.TransitionRunStatus(ctx, tc, run.ID, dommsn.RunQueued, dommsn.RunRunning, "", now); err != nil {
		return err
	}
	if err := s.missions.TransitionWorkItemStatus(ctx, tc, exe.WorkItemID, dommsn.WorkItemReady, dommsn.WorkItemRunning, now); err != nil {
		return err
	}
	if err := s.missions.MarkExecutionRunning(ctx, tc, exe.ID, provider.Name(), modelName, now); err != nil {
		return err
	}

	var policies domagt.Policies
	_ = json.Unmarshal([]byte(agentVer.PoliciesJSON), &policies)
	policies = policies.WithDefaults()

	toolSet := s.toolBuilder.BuildForRun(tc.WorkspaceID, msn.ProjectID, run.ID, exe.ID)

	execRes, execErr := s.runtime.Execute(ctx, domrt.ExecutionInput{
		ExecutionID:  exe.ID,
		MissionRunID: run.ID,
		ProjectID:    msn.ProjectID,
		WorkspaceID:  tc.WorkspaceID,
		Tenant:       tc,
		Instructions: agentVer.Instructions,
		UserPrompt:   msn.Goal,
		ModelName:    modelName,
		Policies:     policies,
		Provider:     provider,
		Tools:        toolSet,
	})

	finishedAt := s.clock.NowUTC()
	if execRes == nil {
		execRes = &domrt.ExecutionResult{
			ProviderName: provider.Name(),
			ModelName:    modelName,
			ToolCalls:    []domrt.ToolCallRecord{},
		}
	}

	toolCallsBytes, _ := json.Marshal(execRes.ToolCalls)
	exeStatus := dommsn.ExecutionSucceeded
	wiStatus := dommsn.WorkItemSucceeded
	runStatus := dommsn.RunCompleted
	msnStatus := dommsn.MissionCompleted
	errMsg := ""

	if execErr != nil {
		errMsg = execErr.Error()
		wiStatus = dommsn.WorkItemFailed
		runStatus = dommsn.RunFailed
		msnStatus = dommsn.MissionFailed
		switch {
		case execRes.TimedOut:
			exeStatus = dommsn.ExecutionTimedOut
		case execRes.Cancelled:
			exeStatus = dommsn.ExecutionCancelled
			wiStatus = dommsn.WorkItemCancelled
			runStatus = dommsn.RunCancelled
			msnStatus = dommsn.MissionCancelled
		default:
			exeStatus = dommsn.ExecutionFailed
		}
	}

	payloadHash, _, _ := shared.PayloadHash(map[string]any{
		"execution_id":     exe.ID,
		"agent_version_id": exe.AgentVersionID,
		"model_provider":   execRes.ProviderName,
		"model_name":       execRes.ModelName,
		"status":           string(exeStatus),
		"output_text":      execRes.OutputText,
		"tool_calls":       execRes.ToolCalls,
		"input_tokens":     execRes.InputTokens,
		"output_tokens":    execRes.OutputTokens,
		"cost_micro_usd":   execRes.CostMicroUSD,
		"error_message":    errMsg,
		"finished_at":      finishedAt.Format("2006-01-02T15:04:05.000Z"),
	})

	sealed := dommsn.Execution{
		ID:             exe.ID,
		OrganizationID: tc.OrganizationID,
		MissionRunID:   run.ID,
		WorkItemID:     exe.WorkItemID,
		AgentVersionID: exe.AgentVersionID,
		ModelProvider:  execRes.ProviderName,
		ModelName:      execRes.ModelName,
		Status:         exeStatus,
		OutputText:     execRes.OutputText,
		ToolCallsJSON:  string(toolCallsBytes),
		InputTokens:    execRes.InputTokens,
		OutputTokens:   execRes.OutputTokens,
		CostMicroUSD:   execRes.CostMicroUSD,
		ErrorMessage:   errMsg,
		PayloadHash:    payloadHash,
		FinishedAt:     &finishedAt,
		SealedAt:       &finishedAt,
		UpdatedAt:      finishedAt,
	}

	return s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		if err := s.missions.SealExecution(txCtx, tc, sealed, dommsn.ExecutionRunning); err != nil {
			return err
		}
		if execRes.InputTokens > 0 || execRes.OutputTokens > 0 {
			if err := s.usage.Append(txCtx, domagt.UsageRecord{
				ID:             shared.NewID(shared.PrefixUsageRecord),
				OrganizationID: tc.OrganizationID,
				MissionRunID:   run.ID,
				ExecutionID:    exe.ID,
				ModelProvider:  execRes.ProviderName,
				ModelName:      execRes.ModelName,
				InputTokens:    execRes.InputTokens,
				OutputTokens:   execRes.OutputTokens,
				CostMicroUSD:   execRes.CostMicroUSD,
				CreatedAt:      finishedAt,
			}); err != nil {
				return err
			}
		}
		if err := s.missions.TransitionWorkItemStatus(txCtx, tc, exe.WorkItemID, dommsn.WorkItemRunning, wiStatus, finishedAt); err != nil {
			return err
		}
		if err := s.missions.TransitionRunStatus(txCtx, tc, run.ID, dommsn.RunRunning, runStatus, errMsg, finishedAt); err != nil {
			return err
		}
		return s.missions.TransitionMissionStatus(txCtx, tc, msn.ID, dommsn.MissionRunning, msnStatus, finishedAt)
	})
}

func (s *Service) GetRunDetail(ctx context.Context, tc tenancy.TenantContext, runID string) (RunDetail, error) {
	if !tc.Role.CanRead() {
		return RunDetail{}, shared.ErrForbidden
	}
	run, err := s.missions.FindRun(ctx, tc, runID)
	if err != nil {
		return RunDetail{}, err
	}
	msn, err := s.missions.FindMission(ctx, tc, run.MissionID)
	if err != nil {
		return RunDetail{}, err
	}
	wis, err := s.missions.ListWorkItemsByRun(ctx, tc, runID)
	if err != nil {
		return RunDetail{}, err
	}
	exes, err := s.missions.ListExecutionsByRun(ctx, tc, runID)
	if err != nil {
		return RunDetail{}, err
	}
	arts, err := s.artifacts.ListByRun(ctx, tc, runID)
	if err != nil {
		return RunDetail{}, err
	}
	return RunDetail{
		Mission:    msn,
		MissionRun: run,
		WorkItems:  wis,
		Executions: exes,
		Artifacts:  arts,
	}, nil
}

func (s *Service) ListMissions(ctx context.Context, tc tenancy.TenantContext, limit int) ([]dommsn.Mission, error) {
	if !tc.Role.CanRead() {
		return nil, shared.ErrForbidden
	}
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	return s.missions.ListMissions(ctx, tc, limit)
}

func (s *Service) CreateDocument(ctx context.Context, tc tenancy.TenantContext, projectID, title, content string) (dommsn.Document, error) {
	if !tc.Role.CanWriteResources() {
		return dommsn.Document{}, shared.ErrForbidden
	}
	if strings.TrimSpace(projectID) == "" || strings.TrimSpace(title) == "" {
		return dommsn.Document{}, fmt.Errorf("%w: project_id and title are required", shared.ErrInvalidArgument)
	}
	now := s.clock.NowUTC()
	doc := dommsn.Document{
		ID:             shared.NewID(shared.PrefixDocument),
		OrganizationID: tc.OrganizationID,
		ProjectID:      strings.TrimSpace(projectID),
		Title:          strings.TrimSpace(title),
		Content:        content,
		CreatedAt:      now,
		UpdatedAt:      now,
	}
	if err := s.docs.Create(ctx, tc, doc); err != nil {
		return dommsn.Document{}, err
	}
	return doc, nil
}

func (s *Service) SearchDocuments(ctx context.Context, tc tenancy.TenantContext, projectID, query string) ([]dommsn.Document, error) {
	if !tc.Role.CanRead() {
		return nil, shared.ErrForbidden
	}
	return s.docs.Search(ctx, tc, projectID, query, 20)
}
