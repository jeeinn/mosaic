package mission

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"time"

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
	EntrySource     string // "quick_ask" | "wizard" | "preset"
	SceneType       string // optional for mission_intent: research|content|development|custom
}

type ResearchMissionInput struct {
	Topic           string
	ProjectID       string
	AgentID         string
	ModelProviderID string
}

type QuickAskResult struct {
	Mission     dommsn.Mission     `json:"mission"`
	MissionRun  dommsn.MissionRun  `json:"mission_run"`
	Execution   dommsn.Execution   `json:"execution"`
	RunSnapshot domgov.RunSnapshot `json:"run_snapshot"`
}

type RunDetail struct {
	Mission         dommsn.Mission             `json:"mission"`
	MissionRun      dommsn.MissionRun          `json:"mission_run"`
	Snapshot        *domgov.RunSnapshot        `json:"snapshot,omitempty"`
	Integrity       *domgov.RunIntegrityReport `json:"integrity,omitempty"`
	WorkItems       []dommsn.WorkItem          `json:"work_items"`
	Executions      []dommsn.Execution         `json:"executions"`
	Artifacts       []dommsn.Artifact          `json:"artifacts"`
	Approvals       []dommsn.Approval          `json:"approvals,omitempty"`
	Context         *RunContextView            `json:"context,omitempty"`
	PauseWorkItemID string                     `json:"pause_work_item_id,omitempty"`
}

type RunContextView struct {
	ManifestHash string             `json:"manifest_hash"`
	Sources      []RunContextSource `json:"sources"`
}

type RunContextSource struct {
	SourceType string `json:"source_type"`
	SourceID   string `json:"source_id"`
	Label      string `json:"label"`
}

// RunStreamSnapshot is a lightweight incremental polling payload (V1.2-T2).
// It intentionally skips full integrity hash recomputation to avoid blocking SQLite writes.
type RunStreamSnapshot struct {
	Cursor          string             `json:"cursor"`
	Changed         bool               `json:"changed"`
	IsTerminal      bool               `json:"is_terminal"`
	MissionRun      *dommsn.MissionRun `json:"mission_run,omitempty"`
	WorkItems       []dommsn.WorkItem  `json:"work_items,omitempty"`
	Executions      []dommsn.Execution `json:"executions,omitempty"`
	Approvals       []dommsn.Approval  `json:"approvals,omitempty"`
	PauseWorkItemID string             `json:"pause_work_item_id,omitempty"`
}

type Service struct {
	tx              ports.TxManager
	clock           ports.Clock
	jobs            ports.JobDispatcher
	jobFactory      ports.SingleAgentJobFactory
	providerBuilder ports.ModelProviderBuilder
	toolBuilder     ports.ToolSetBuilder
	runtime         domrt.AgentRuntime
	storage         domrt.ArtifactStorage
	cipher          domgov.SecretCipher

	tenancy   tenancy.TenancyRepository
	agents    domagt.AgentRepository
	providers domagt.ModelProviderRepository
	secrets   domgov.SecretRepository
	usage     domagt.UsageRepository
	missions  dommsn.MissionRepository
	docs      dommsn.DocumentRepository
	artifacts dommsn.ArtifactRepository
	evidence  domgov.EvidenceRepository
	approvals dommsn.ApprovalRepository
	context   dommsn.ContextStore
	gov       *appgov.Service
}

func (s *Service) WithContextStore(store dommsn.ContextStore) {
	s.context = store
}

func (s *Service) WithApprovals(approvals dommsn.ApprovalRepository) {
	s.approvals = approvals
}

func NewService(
	tx ports.TxManager,
	clock ports.Clock,
	jobs ports.JobDispatcher,
	jobFactory ports.SingleAgentJobFactory,
	providerBuilder ports.ModelProviderBuilder,
	toolBuilder ports.ToolSetBuilder,
	rt domrt.AgentRuntime,
	store domrt.ArtifactStorage,
	cipher domgov.SecretCipher,
	tenancyRepo tenancy.TenancyRepository,
	agentRepo domagt.AgentRepository,
	providerRepo domagt.ModelProviderRepository,
	secretRepo domgov.SecretRepository,
	usageRepo domagt.UsageRepository,
	missionRepo dommsn.MissionRepository,
	docRepo dommsn.DocumentRepository,
	artifactRepo dommsn.ArtifactRepository,
	evidenceRepo domgov.EvidenceRepository,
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
		storage:         store,
		cipher:          cipher,
		tenancy:         tenancyRepo,
		agents:          agentRepo,
		providers:       providerRepo,
		secrets:         secretRepo,
		usage:           usageRepo,
		missions:        missionRepo,
		docs:            docRepo,
		artifacts:       artifactRepo,
		evidence:        evidenceRepo,
		gov:             gov,
	}
}

// SubmitResearchMission launches the M2.5 single-agent Research vertical slice (PRD.md §5.1 & Demo A stage 1)
// using the same solo Mission model (team_id = NULL, NO Mission.mode field).
func (s *Service) SubmitResearchMission(ctx context.Context, tc tenancy.TenantContext, in ResearchMissionInput) (QuickAskResult, error) {
	topic := strings.TrimSpace(in.Topic)
	if topic == "" {
		return QuickAskResult{}, fmt.Errorf("%w: research topic is required", shared.ErrInvalidArgument)
	}
	return s.SubmitQuickAsk(ctx, tc, QuickAskInput{
		Prompt:          "[Research] " + topic,
		ProjectID:       in.ProjectID,
		AgentID:         in.AgentID,
		ModelProviderID: in.ModelProviderID,
		EntrySource:     "preset",
		SceneType:       "research",
	})
}

// SubmitQuickAsk creates a solo single-agent Mission (team_id = NULL, NO mode field per DOMAIN-MODEL.md §4.1),
// freezes the RunSnapshot + genesis evidence_ledger node, records mission_submit telemetry, and dispatches async execution.
func (s *Service) SubmitQuickAsk(ctx context.Context, tc tenancy.TenantContext, in QuickAskInput) (QuickAskResult, error) {
	if !tc.Role.CanWriteResources() {
		return QuickAskResult{}, shared.ErrForbidden
	}
	if err := s.gov.CheckQuota(ctx, tc, ""); err != nil {
		return QuickAskResult{}, err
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

	if proj, err := s.tenancy.FindProject(ctx, tc, projectID); err == nil && proj.Status == tenancy.ProjectStatusArchived {
		return QuickAskResult{}, fmt.Errorf("%w: project is archived", shared.ErrStateConflict)
	}

	agt, err := s.agents.FindByID(ctx, tc, agentID)
	if err != nil {
		return QuickAskResult{}, err
	}
	var providerIDPtr *string
	if pid := strings.TrimSpace(in.ModelProviderID); pid != "" {
		if _, err := s.providers.FindByID(ctx, tc, pid); err != nil {
			return QuickAskResult{}, err
		}
		providerIDPtr = &pid
	}

	now := s.clock.NowUTC()
	title := strings.TrimSpace(strings.TrimPrefix(prompt, "[Research]"))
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
		TeamID:          nil, // Quick Ask / single-agent Research: team_id = NULL, no mode field!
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
		AgentVersionID:  agt.ID,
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
		AgentVersionID: agt.ID,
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
		AgentVersionID: agt.ID,
		ModelProvider:  "pending",
		ModelName:      "pending",
		Status:         dommsn.ExecutionLeased,
		Version:        1,
		InputJSON:      string(inputRaw),
		ToolCallsJSON:  "[]",
		CreatedAt:      now,
		UpdatedAt:      now,
	}

	// Build frozen configuration snapshot + genesis evidence_ledger entry (DOMAIN-MODEL.md §6.1 & §6.2)
	agentIDs := []string{agt.ID}
	_, agentIDsJSON, _ := shared.PayloadHash(agentIDs)
	_, agentHash, _ := shared.PayloadHash(agt)
	planPayload := map[string]any{
		"mission_id":     msnID,
		"mission_run_id": runID,
		"project_id":     projectID,
		"goal":           prompt,
		"agent_id":       agt.ID,
		"agent_hash":     agentHash,
	}
	_, planJSON, _ := shared.PayloadHash(planPayload)
	configSnapPayload := domgov.ConfigSnapshotV1("", "", "", "", agentIDs, planPayload, "")
	configSnapHash, configSnapCanonical, err := shared.PayloadHash(configSnapPayload)
	if err != nil {
		return QuickAskResult{}, err
	}

	snap := domgov.RunSnapshot{
		ID:                  shared.NewID(shared.PrefixRunSnapshot),
		OrganizationID:      tc.OrganizationID,
		MissionRunID:        runID,
		WorkflowVersionID:   "",
		TeamVersionID:       "",
		AgentVersionIDsJSON: string(agentIDsJSON),
		PlanSnapshotJSON:    string(planJSON),
		ConfigSnapshotHash:  configSnapHash,
		CreatedAt:           now,
	}
	genesisEvidence := domgov.EvidenceEntry{
		ID:             shared.NewID(shared.PrefixEvidence),
		OrganizationID: tc.OrganizationID,
		MissionRunID:   runID,
		Seq:            0,
		RecordType:     domgov.EvidenceConfigSnapshot,
		RecordID:       snap.ID,
		PayloadJSON:    string(configSnapCanonical),
		PayloadHash:    configSnapHash,
		PrevChainHash:  shared.GenesisPrevHash,
		ChainHash:      shared.ChainHash(shared.GenesisPrevHash, configSnapHash),
		CreatedAt:      now,
	}

	entrySource := normalizeEntrySource(in.EntrySource)
	sceneType := strings.TrimSpace(in.SceneType)
	if sceneType == "" && entrySource == "preset" {
		sceneType = "research"
	}

	err = s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		if err := s.missions.CreateMissionBundle(txCtx, tc, msn, run, wi, exe); err != nil {
			return err
		}
		if err := s.evidence.CreateRunSnapshot(txCtx, tc, snap); err != nil {
			return err
		}
		if err := s.evidence.AppendEvidence(txCtx, tc, genesisEvidence); err != nil {
			return err
		}
		if entrySource == "wizard" || entrySource == "preset" {
			st := sceneType
			if st == "" {
				st = "custom"
			}
			if _, err := s.gov.RecordEvent(txCtx, tc, "mission_intent", map[string]any{
				"scene_type": st,
			}); err != nil {
				return err
			}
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

	if _, err := s.jobs.Dispatch(ctx, s.jobFactory.NewSingleAgentJob(tc, run.ID, exe.ID)); err != nil {
		return QuickAskResult{}, fmt.Errorf("dispatch single-agent execution: %w", err)
	}

	return QuickAskResult{
		Mission:     msn,
		MissionRun:  run,
		Execution:   exe,
		RunSnapshot: snap,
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
	agt, err := s.agents.FindByID(ctx, tc, exe.AgentVersionID)
	if err != nil {
		return err
	}

	var providerCfg *domagt.ModelProviderConfig
	var apiKey string
	pickID := ""
	if run.ModelProviderID != nil && strings.TrimSpace(*run.ModelProviderID) != "" {
		pickID = strings.TrimSpace(*run.ModelProviderID)
	} else if id := strings.TrimSpace(agt.ModelProviderID); id != "" {
		pickID = id
	}
	if pickID != "" {
		cfg, err := s.providers.FindByID(ctx, tc, pickID)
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

	modelName := agt.ModelName
	if (modelName == "" || modelName == "default") && providerCfg != nil && providerCfg.DefaultModel != "" {
		modelName = providerCfg.DefaultModel
	}
	if modelName == "" || modelName == "default" {
		modelName = "mock-mosaic-1"
	}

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
	_ = json.Unmarshal([]byte(agt.PoliciesJSON), &policies)
	policies = policies.WithDefaults()

	toolSet := s.toolBuilder.BuildForRun(tc.WorkspaceID, msn.ProjectID, run.ID, exe.ID, msn.Title)

	execRes, execErr := s.runtime.Execute(ctx, domrt.ExecutionInput{
		ExecutionID:  exe.ID,
		MissionRunID: run.ID,
		ProjectID:    msn.ProjectID,
		WorkspaceID:  tc.WorkspaceID,
		Tenant:       tc,
		Instructions: agt.Instructions,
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

	exeEvidencePayload := map[string]any{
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
	}
	payloadHash, exeCanonical, _ := shared.PayloadHash(exeEvidencePayload)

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

		// Append execution_sealed node to per-run SHA-256 evidence_ledger
		if err := s.appendEvidenceNode(txCtx, tc, run.ID, domgov.EvidenceExecutionSealed, exe.ID, exeCanonical, payloadHash, finishedAt); err != nil {
			return err
		}

		// Append artifact_created evidence node for each artifact produced in this run
		arts, err := s.artifacts.ListByRun(txCtx, tc, run.ID)
		if err != nil {
			return err
		}
		for _, art := range arts {
			artHash, artCanonical, err := shared.PayloadHash(map[string]any{
				"artifact_id":    art.ID,
				"execution_id":   art.ExecutionID,
				"name":           art.Name,
				"storage_path":   art.StoragePath,
				"content_sha256": art.ContentSHA256,
				"size_bytes":     art.SizeBytes,
			})
			if err != nil {
				return err
			}
			if err := s.appendEvidenceNode(txCtx, tc, run.ID, domgov.EvidenceArtifactCreated, art.ID, artCanonical, artHash, finishedAt); err != nil {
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
	agentIDsJSON := run.AgentVersionID
	seenAgents := map[string]bool{}
	var runAgentIDs []string
	addRunAgent := func(id string) {
		id = strings.TrimSpace(id)
		if id == "" || seenAgents[id] {
			return
		}
		seenAgents[id] = true
		runAgentIDs = append(runAgentIDs, id)
	}
	for _, wi := range wis {
		if wi.AgentID != "" {
			addRunAgent(wi.AgentID)
		} else {
			addRunAgent(wi.AgentVersionID)
		}
	}
	if len(runAgentIDs) == 0 {
		addRunAgent(run.AgentVersionID)
	}
	if len(runAgentIDs) > 0 {
		if encoded, encErr := json.Marshal(runAgentIDs); encErr == nil {
			agentIDsJSON = string(encoded)
		}
	}
	snapPtr := &domgov.RunSnapshot{
		MissionRunID:        run.ID,
		OrganizationID:      run.OrganizationID,
		WorkflowVersionID:   run.WorkflowVersionID,
		TeamVersionID:       run.TeamVersionID,
		AgentVersionIDsJSON: agentIDsJSON,
	}
	var reportPtr *domgov.RunIntegrityReport
	if report, err := s.VerifyRunIntegrity(ctx, tc, runID); err == nil {
		reportPtr = &report
	}
	var aprs []dommsn.Approval
	if s.approvals != nil {
		aprs, _ = s.approvals.ListByRun(ctx, tc, runID)
	}
	detail := RunDetail{
		Mission:    msn,
		MissionRun: run,
		Snapshot:   snapPtr,
		Integrity:  reportPtr,
		WorkItems:  wis,
		Executions: exes,
		Artifacts:  arts,
		Approvals:  aprs,
	}
	if ctrl, ok, ctrlErr := s.missions.FindRunControl(ctx, tc, runID); ctrlErr == nil && ok {
		detail.PauseWorkItemID = ctrl.PauseWorkItemID
	}
	if view, viewErr := s.runContextView(ctx, tc, runID); viewErr == nil && view != nil {
		detail.Context = view
	}
	return detail, nil
}

func (s *Service) runContextView(ctx context.Context, tc tenancy.TenantContext, runID string) (*RunContextView, error) {
	run, err := s.missions.FindRun(ctx, tc, runID)
	if err != nil {
		return nil, err
	}
	if strings.Contains(run.Background, "### 已选项目资料") {
		hash, _, hashErr := shared.PayloadHash(run.Background)
		if hashErr != nil {
			return nil, hashErr
		}
		return &RunContextView{ManifestHash: hash, Sources: []RunContextSource{}}, nil
	}
	if s.context == nil {
		return nil, nil
	}
	row, ok, err := s.context.FindManifest(ctx, tc, runID)
	if err != nil || !ok {
		return nil, err
	}
	var body struct {
		Documents []dommsn.ManifestDocument `json:"documents"`
		Artifacts []dommsn.ManifestArtifact `json:"artifacts"`
	}
	if err := json.Unmarshal([]byte(row.ManifestJSON), &body); err != nil {
		return nil, err
	}
	view := &RunContextView{ManifestHash: row.ManifestHash, Sources: []RunContextSource{}}
	for _, doc := range body.Documents {
		view.Sources = append(view.Sources, RunContextSource{SourceType: dommsn.ContextSourceDocument, SourceID: doc.ID, Label: doc.Title})
	}
	for _, art := range body.Artifacts {
		view.Sources = append(view.Sources, RunContextSource{SourceType: dommsn.ContextSourceArtifact, SourceID: art.ID, Label: art.Name})
	}
	return view, nil
}

func (s *Service) GetRunStream(ctx context.Context, tc tenancy.TenantContext, runID, since string) (RunStreamSnapshot, error) {
	if !tc.Role.CanRead() {
		return RunStreamSnapshot{}, shared.ErrForbidden
	}
	run, err := s.missions.FindRun(ctx, tc, runID)
	if err != nil {
		return RunStreamSnapshot{}, err
	}
	wis, err := s.missions.ListWorkItemsByRun(ctx, tc, runID)
	if err != nil {
		return RunStreamSnapshot{}, err
	}
	exes, err := s.missions.ListExecutionsByRun(ctx, tc, runID)
	if err != nil {
		return RunStreamSnapshot{}, err
	}
	var aprs []dommsn.Approval
	if s.approvals != nil {
		aprs, _ = s.approvals.ListByRun(ctx, tc, runID)
	}

	isTerminal := run.Status == dommsn.RunCompleted ||
		run.Status == dommsn.RunFailed ||
		run.Status == dommsn.RunCancelled ||
		run.Status == dommsn.RunWaitingApproval

	cursor := fmt.Sprintf("%s:%d:%d:%d:%d", run.Status, run.UpdatedAt.UnixNano(), len(wis), len(exes), len(aprs))
	if since != "" && since == cursor {
		return RunStreamSnapshot{
			Cursor:     cursor,
			Changed:    false,
			IsTerminal: isTerminal,
		}, nil
	}
	snap := RunStreamSnapshot{
		Cursor:     cursor,
		Changed:    true,
		IsTerminal: isTerminal,
		MissionRun: &run,
		WorkItems:  wis,
		Executions: exes,
		Approvals:  aprs,
	}
	if ctrl, ok, ctrlErr := s.missions.FindRunControl(ctx, tc, runID); ctrlErr == nil && ok {
		snap.PauseWorkItemID = ctrl.PauseWorkItemID
	}
	return snap, nil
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

func (s *Service) FindLatestRunByMission(ctx context.Context, tc tenancy.TenantContext, missionID string) (dommsn.MissionRun, error) {
	if !tc.Role.CanRead() {
		return dommsn.MissionRun{}, shared.ErrForbidden
	}
	return s.missions.FindLatestRunByMission(ctx, tc, missionID)
}

func normalizeEntrySource(raw string) string {
	switch strings.TrimSpace(raw) {
	case "", "quick_ask":
		return "quick_ask"
	case "wizard":
		return "wizard"
	case "preset":
		return "preset"
	case "team_mission":
		return "wizard"
	default:
		return "quick_ask"
	}
}

func documentContentSHA256(content string) string {
	sum := sha256.Sum256([]byte(content))
	return hex.EncodeToString(sum[:])
}

func (s *Service) appendDocumentVersion(ctx context.Context, tc tenancy.TenantContext, doc dommsn.Document, versionNumber int, userID string, now time.Time) error {
	version := dommsn.DocumentVersion{
		ID:              shared.NewID(shared.PrefixDocumentVersion),
		OrganizationID:  tc.OrganizationID,
		DocumentID:      doc.ID,
		ProjectID:       doc.ProjectID,
		VersionNumber:   versionNumber,
		Title:           doc.Title,
		Content:         doc.Content,
		ContentSHA256:   documentContentSHA256(doc.Content),
		CreatedByUserID: userID,
		CreatedAt:       now.UTC(),
	}
	return s.docs.AppendVersion(ctx, tc, version)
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
	err := s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		if err := s.docs.Create(txCtx, tc, doc); err != nil {
			return err
		}
		return s.appendDocumentVersion(txCtx, tc, doc, 1, tc.UserID, now)
	})
	if err != nil {
		return dommsn.Document{}, err
	}
	return doc, nil
}

func (s *Service) SearchDocuments(ctx context.Context, tc tenancy.TenantContext, projectID, query string, includeArchived bool) ([]dommsn.Document, error) {
	if !tc.Role.CanRead() {
		return nil, shared.ErrForbidden
	}
	return s.docs.Search(ctx, tc, projectID, query, includeArchived, 20)
}

// UpdateDocument edits title/content of a project document (current head, not evidence) and
// appends an immutable document_versions snapshot in the same transaction (V1.8).
func (s *Service) UpdateDocument(ctx context.Context, tc tenancy.TenantContext, docID, title, content string) (dommsn.Document, error) {
	if !tc.Role.CanWriteResources() {
		return dommsn.Document{}, shared.ErrForbidden
	}
	title = strings.TrimSpace(title)
	if title == "" {
		return dommsn.Document{}, fmt.Errorf("%w: title is required", shared.ErrInvalidArgument)
	}
	now := s.clock.NowUTC()
	var updated dommsn.Document
	err := s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		existing, err := s.docs.FindByID(txCtx, tc, docID)
		if err != nil {
			return err
		}
		if err := s.docs.Update(txCtx, tc, docID, title, content, now); err != nil {
			return err
		}
		next, err := s.docs.NextVersionNumber(txCtx, tc, docID)
		if err != nil {
			return err
		}
		updated = existing
		updated.Title = title
		updated.Content = content
		updated.UpdatedAt = now
		return s.appendDocumentVersion(txCtx, tc, updated, next+1, tc.UserID, now)
	})
	if err != nil {
		return dommsn.Document{}, err
	}
	return updated, nil
}

// DeleteDocument archives a project document: lists/search hide it and new context refs reject
// it, while document_versions stay readable and frozen manifests keep their own copy (DOMAIN-MODEL §6.1b).
func (s *Service) DeleteDocument(ctx context.Context, tc tenancy.TenantContext, docID string) error {
	if !tc.Role.CanWriteResources() {
		return shared.ErrForbidden
	}
	return s.docs.Archive(ctx, tc, docID, s.clock.NowUTC())
}

// ListDocumentVersions returns immutable versions for one document (archived documents included).
func (s *Service) ListDocumentVersions(ctx context.Context, tc tenancy.TenantContext, docID string) ([]dommsn.DocumentVersion, error) {
	if !tc.Role.CanRead() {
		return nil, shared.ErrForbidden
	}
	docID = strings.TrimSpace(docID)
	if docID == "" {
		return nil, fmt.Errorf("%w: document_id is required", shared.ErrInvalidArgument)
	}
	versions, err := s.docs.ListVersions(ctx, tc, docID)
	if err != nil {
		return nil, err
	}
	if len(versions) == 0 {
		return nil, shared.ErrNotFound
	}
	return versions, nil
}

// GetDocumentVersion returns one immutable version for one document (tenant-scoped).
func (s *Service) GetDocumentVersion(ctx context.Context, tc tenancy.TenantContext, docID string, versionNumber int) (dommsn.DocumentVersion, error) {
	if !tc.Role.CanRead() {
		return dommsn.DocumentVersion{}, shared.ErrForbidden
	}
	docID = strings.TrimSpace(docID)
	if docID == "" || versionNumber <= 0 {
		return dommsn.DocumentVersion{}, fmt.Errorf("%w: valid document_id and version_number are required", shared.ErrInvalidArgument)
	}
	return s.docs.FindVersion(ctx, tc, docID, versionNumber)
}
