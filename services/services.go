package services

import (
	"context"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"

	"mosaic/adapters/orm"
	queueadapter "mosaic/adapters/queue"
	appagt "mosaic/application/agent"
	appgov "mosaic/application/governance"
	appid "mosaic/application/identity"
	appmsn "mosaic/application/mission"
	"mosaic/application/orchestrator"
	"mosaic/application/ports"
	"mosaic/application/system"
	appten "mosaic/application/tenancy"
	domgov "mosaic/domain/governance"
	dommsn "mosaic/domain/mission"
	domrt "mosaic/domain/runtime"
	domten "mosaic/domain/tenancy"
	"mosaic/providers/llm"
	"mosaic/providers/storage"
	"mosaic/providers/vcs"
	"mosaic/providers/webhook"
	"mosaic/runtime/loop"
	"mosaic/runtime/policy"
	"mosaic/runtime/tools"
)

func init() {
	queueadapter.RegisterRunnerResolver(func(ctx context.Context) queueadapter.SingleAgentRunner {
		svc := From(ctx)
		if svc == nil {
			return nil
		}
		return svc.Mission
	})
	queueadapter.RegisterOrchestratorResolver(func(ctx context.Context) queueadapter.TeamOrchestratorRunner {
		svc := From(ctx)
		if svc == nil {
			return nil
		}
		return svc.Orchestrator
	})
	queueadapter.RegisterCloneGCResolver(func(ctx context.Context) queueadapter.CloneGCRunner {
		svc := From(ctx)
		if svc == nil {
			return nil
		}
		return cloneGCRunner{svc: svc}
	})
	queueadapter.RegisterIntegrityInspectorResolver(func(ctx context.Context) queueadapter.IntegrityInspectorRunner {
		svc := From(ctx)
		if svc == nil {
			return nil
		}
		return integrityInspector{svc: svc}
	})
}

// integrityInspector adapts Governance + Mission to the queue runner interface so the Job only
// needs a check id (ARCHITECTURE.md §7.2, V1.5-S3).
type integrityInspector struct{ svc *Services }

var _ queueadapter.IntegrityInspectorRunner = integrityInspector{}

func (i integrityInspector) ExecuteIntegrityInspection(ctx context.Context, tc domten.TenantContext, checkID string) error {
	// The sweep reads through the dedicated read-only connection when configured
	// (ARCHITECTURE.md §7.2); progress/result writes stay on the default connection.
	verify := func(vctx context.Context, vtc domten.TenantContext, runID string) (domgov.RunIntegrityReport, error) {
		return i.svc.Mission.VerifyRunIntegrity(orm.IntegrityReadContext(vctx), vtc, runID)
	}
	return i.svc.Governance.ExecuteIntegrityInspection(ctx, tc, checkID, verify)
}

// cloneGCRunner adapts the orchestrator to the queue runner so the Job only carries primitives.
type cloneGCRunner struct{ svc *Services }

var _ queueadapter.CloneGCRunner = cloneGCRunner{}

func (r cloneGCRunner) ExecuteCloneGC(ctx context.Context, tc domten.TenantContext, retentionHours, keepPerProject int, dryRun bool) error {
	return r.svc.Orchestrator.ExecuteCloneGC(ctx, tc, orchestrator.CloneGCInput{
		RetentionHours: retentionHours,
		KeepPerProject: keepPerProject,
		DryRun:         dryRun,
	})
}

type builtinToolBuilder struct {
	docs        dommsn.DocumentRepository
	artifacts   dommsn.ArtifactRepository
	sideEffects dommsn.SideEffectRepository
	storage     domrt.ArtifactStorage
}

var _ domrt.ToolProvider = builtinToolBuilder{}

func (b builtinToolBuilder) Name() string { return "builtin" }

func (b builtinToolBuilder) BuildForRun(workspaceID, projectID, missionRunID, executionID, missionTitle string) []domrt.Tool {
	mdTool := tools.MarkdownArtifactCreateTool{
		WorkspaceID:  workspaceID,
		ProjectID:    projectID,
		MissionRunID: missionRunID,
		ExecutionID:  executionID,
		MissionTitle: missionTitle,
		Storage:      b.storage,
		Artifacts:    b.artifacts,
	}
	return []domrt.Tool{
		tools.ProjectDocumentsSearchTool{ProjectID: projectID, Docs: b.docs},
		tools.ProjectDocumentsReadTool{Docs: b.docs},
		tools.ProjectFileReadTool{WorkspaceID: workspaceID, ProjectID: projectID, Storage: b.storage},
		tools.HTTPGetTool{},
		tools.SandboxTestRunTool{
			WorkDir: vcs.PrimaryCloneDir(workspaceID, projectID, missionRunID),
			Timeout: 20 * time.Second,
		},
		tools.IdempotentToolWrapper{
			Inner:        mdTool,
			MissionRunID: missionRunID,
			ExecutionID:  executionID,
			ScopeKey:     missionRunID,
			Repo:         b.sideEffects,
		},
	}
}

// Services wires application services to concrete framework adapters.
type Services struct {
	Tx           ports.TxManager
	Clock        ports.Clock
	Jobs         ports.JobDispatcher
	Workflows    ports.WorkflowEnginePort
	Idempotency  domgov.IdempotencyRepository
	Storage      domrt.ArtifactStorage
	MockLLM      *llm.MockProvider
	Runtime      *loop.NativeRuntime
	System       *system.Service
	Governance   *appgov.Service
	Identity     *appid.Service
	Tenancy      *appten.Service
	Agent        *appagt.Service
	Mission      *appmsn.Service
	Orchestrator *orchestrator.Service
}

func New(env *config.Env, app *laravel.App) Services {
	tx := orm.TxManager{}
	clock := orm.SystemClock{}
	hasher := orm.BcryptPasswordHasher{}
	userRepo := orm.UserRepository{}
	tenancyRepo := orm.TenancyRepository{}
	secretRepo := orm.SecretRepository{}
	eventRepo := orm.EventRepository{}
	auditRepo := orm.AuditLogRepository{}
	idemRepo := orm.IdempotencyRepository{}
	providerRepo := orm.ModelProviderRepository{}
	agentRepo := orm.AgentRepository{}
	usageRepo := orm.UsageRepository{}
	missionRepo := orm.MissionRepository{}
	docRepo := orm.DocumentRepository{}
	artifactRepo := orm.ArtifactRepository{}
	evidenceRepo := orm.EvidenceRepository{}
	teamRepo := orm.TeamRepository{}
	wfRepo := orm.WorkflowRepository{}
	approvalRepo := orm.ApprovalRepository{}
	leaseRepo := orm.LeaseRepository{}
	sideEffectRepo := orm.SideEffectRepository{}
	quotaRepo := orm.QuotaRepository{}
	inspectorRepo := orm.IntegrityCheckRepository{}

	masterKey := env.String("SECRET_MASTER_KEY", "")
	if masterKey == "" {
		masterKey = env.String("APP_KEY", "mosaic-dev-fallback-key")
	}
	cipher, err := domgov.NewAESGCMCipher(masterKey, 1)
	if err != nil {
		panic(err)
	}

	artifactDir := env.String("ARTIFACT_STORAGE_DIR", "storage/artifacts")
	localStore := storage.NewLocalStorage(artifactDir)
	mockLLM := &llm.MockProvider{}
	providerFactory := llm.Factory{MockFallback: mockLLM}
	nativeRT := loop.NewNativeRuntime(policy.NewEngine())
	toolBuilder := builtinToolBuilder{docs: docRepo, artifacts: artifactRepo, sideEffects: sideEffectRepo, storage: localStore}

	jobDispatcher := queueadapter.JobDispatcher{}
	wfEngine := queueadapter.WorkflowEngine{}

	// External-system Ports (ARCHITECTURE.md §3.4): application/ only sees these interfaces.
	repoProvider := vcs.NewProvider()
	cloneReclaimer := vcs.NewReclaimer()
	modelCatalog := llm.NewCatalog()
	webhookSender := webhook.NewSender()

	webhookRepo := orm.WebhookRepository{}
	govSvc := appgov.NewService(tx, clock, cipher, secretRepo, eventRepo, auditRepo)
	govSvc.WithQuotaAndInspector(quotaRepo, inspectorRepo)
	govSvc.WithWebhooks(webhookRepo)
	govSvc.WithWebhookSender(webhookSender)
	govSvc.WithInspectionJobQueue(jobDispatcher, queueadapter.IntegrityInspectionJobFactory{})
	idSvc := appid.NewService(tx, clock, hasher, userRepo, tenancyRepo, govSvc)
	tenSvc := appten.NewService(tx, clock, tenancyRepo, userRepo, govSvc)
	tenSvc.WithRepoProvider(repoProvider)
	agtSvc := appagt.NewService(tx, clock, cipher, providerRepo, agentRepo, secretRepo, usageRepo, govSvc)
	agtSvc.WithModelCatalog(modelCatalog)
	msnSvc := appmsn.NewService(
		tx,
		clock,
		jobDispatcher,
		queueadapter.SingleAgentJobFactory{},
		providerFactory,
		toolBuilder,
		nativeRT,
		localStore,
		cipher,
		tenancyRepo,
		agentRepo,
		providerRepo,
		secretRepo,
		usageRepo,
		missionRepo,
		docRepo,
		artifactRepo,
		evidenceRepo,
		govSvc,
	)
	msnSvc.WithApprovals(approvalRepo)
	orchSvc := orchestrator.NewService(
		tx,
		clock,
		wfEngine,
		queueadapter.TeamWorkflowFactory{},
		providerFactory,
		toolBuilder,
		nativeRT,
		cipher,
		teamRepo,
		wfRepo,
		agentRepo,
		providerRepo,
		secretRepo,
		usageRepo,
		missionRepo,
		artifactRepo,
		evidenceRepo,
		govSvc,
	)
	contextRepo := orm.ContextRepository{}
	msnSvc.WithContextStore(contextRepo)
	orchSvc.WithContextStore(contextRepo)
	orchSvc.WithReliabilityRepos(approvalRepo, leaseRepo, tenancyRepo)
	orchSvc.WithSideEffects(sideEffectRepo)
	orchSvc.WithArtifactStorage(localStore)
	orchSvc.WithRepoProvider(repoProvider)
	orchSvc.WithCloneReclaimer(cloneReclaimer)
	orchSvc.WithCloneGCQueue(jobDispatcher, queueadapter.CloneGCJobFactory{})
	orchSvc.WithWebhookSender(webhookSender)

	return Services{
		Tx:           tx,
		Clock:        clock,
		Jobs:         jobDispatcher,
		Workflows:    wfEngine,
		Idempotency:  idemRepo,
		Storage:      localStore,
		MockLLM:      mockLLM,
		Runtime:      nativeRT,
		System:       system.NewService(clock),
		Governance:   govSvc,
		Identity:     idSvc,
		Tenancy:      tenSvc,
		Agent:        agtSvc,
		Mission:      msnSvc,
		Orchestrator: orchSvc,
	}
}

func From(ctx context.Context) *Services {
	return laravel.ServicesOf[*Services](ctx)
}
