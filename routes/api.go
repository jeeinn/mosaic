package routes

import (
	"go.laravel.com/config"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	inertiaadapter "mosaic/adapters/inertia"
	appten "mosaic/application/tenancy"
	domgov "mosaic/domain/governance"
	"mosaic/services"
)

func API(route *routing.Router, cfg *config.Config) {
	route.Prefix("/v1").Group(func(v1 *routing.Router) {
		// Public health & info
		v1.Get("/health", func(r *web.Request) *web.Response {
			return inertiaadapter.NewSystemHandlers(services.From(r).System).Health(r)
		})
		v1.Get("/system/info", func(r *web.Request) *web.Response {
			return inertiaadapter.NewSystemHandlers(services.From(r).System).SystemInfo(r)
		})

		// Authentication
		v1.Post("/auth/register", func(r *web.Request) *web.Response {
			return inertiaadapter.NewAuthHandlers(services.From(r).Identity).Register(r)
		})
		v1.Post("/auth/login", func(r *web.Request) *web.Response {
			return inertiaadapter.NewAuthHandlers(services.From(r).Identity).Login(r)
		})
		v1.Post("/auth/logout", func(r *web.Request) *web.Response {
			return inertiaadapter.NewAuthHandlers(services.From(r).Identity).Logout(r)
		})

		// Authenticated (user-level, before selecting a single tenant)
		v1.Middleware(inertiaadapter.RequireAuthMiddleware{}).Group(func(authed *routing.Router) {
			authed.Get("/auth/me", func(r *web.Request) *web.Response {
				return inertiaadapter.NewAuthHandlers(services.From(r).Identity).Me(r)
			})
			authed.Get("/auth/me/preferences", func(r *web.Request) *web.Response {
				return inertiaadapter.NewAuthHandlers(services.From(r).Identity).GetPreferences(r)
			})
			authed.Patch("/auth/me/preferences", func(r *web.Request) *web.Response {
				return inertiaadapter.NewAuthHandlers(services.From(r).Identity).UpdatePreferences(r)
			})
			authed.Get("/organizations", func(r *web.Request) *web.Response {
				return inertiaadapter.NewTenancyHandlers(services.From(r).Tenancy).ListOrganizations(r)
			})
			authed.Post("/organizations", func(r *web.Request) *web.Response {
				return inertiaadapter.NewTenancyHandlers(services.From(r).Tenancy).CreateOrganization(r)
			})
			authed.Put("/active-context", func(r *web.Request) *web.Response {
				return inertiaadapter.NewTenancyHandlers(services.From(r).Tenancy).SetActiveContext(r)
			})
		})

		// Tenant-scoped routes (strict TenantContext + Idempotency-Key protection)
		tenantMW := inertiaadapter.TenantContextMiddleware{
			Resolve: func(r *web.Request) *appten.Service {
				return services.From(r).Tenancy
			},
		}
		idemMW := inertiaadapter.IdempotencyMiddleware{
			Repo: func(r *web.Request) domgov.IdempotencyRepository {
				return services.From(r).Idempotency
			},
		}

		v1.Middleware(tenantMW, idemMW).Group(func(scoped *routing.Router) {
			// Tenancy
			scoped.Get("/members", func(r *web.Request) *web.Response {
				return inertiaadapter.NewTenancyHandlers(services.From(r).Tenancy).ListMembers(r)
			})
			scoped.Post("/members", func(r *web.Request) *web.Response {
				return inertiaadapter.NewTenancyHandlers(services.From(r).Tenancy).AddMember(r)
			})
			scoped.Put("/members/{member}", func(r *web.Request) *web.Response {
				return inertiaadapter.NewTenancyHandlers(services.From(r).Tenancy).UpdateMemberRole(r)
			})
			scoped.Delete("/members/{member}", func(r *web.Request) *web.Response {
				return inertiaadapter.NewTenancyHandlers(services.From(r).Tenancy).RemoveMember(r)
			})
			scoped.Get("/workspaces", func(r *web.Request) *web.Response {
				return inertiaadapter.NewTenancyHandlers(services.From(r).Tenancy).ListWorkspaces(r)
			})
			scoped.Post("/workspaces", func(r *web.Request) *web.Response {
				return inertiaadapter.NewTenancyHandlers(services.From(r).Tenancy).CreateWorkspace(r)
			})
			scoped.Patch("/workspaces/{workspace}", func(r *web.Request) *web.Response {
				return inertiaadapter.NewTenancyHandlers(services.From(r).Tenancy).UpdateWorkspace(r)
			})
			scoped.Get("/projects", func(r *web.Request) *web.Response {
				return inertiaadapter.NewTenancyHandlers(services.From(r).Tenancy).ListProjects(r)
			})
			scoped.Post("/projects", func(r *web.Request) *web.Response {
				return inertiaadapter.NewTenancyHandlers(services.From(r).Tenancy).CreateProject(r)
			})
			scoped.Patch("/projects/{project}", func(r *web.Request) *web.Response {
				return inertiaadapter.NewTenancyHandlers(services.From(r).Tenancy).UpdateProject(r)
			})
			scoped.Post("/projects/{project}/archive", func(r *web.Request) *web.Response {
				return inertiaadapter.NewTenancyHandlers(services.From(r).Tenancy).ArchiveProject(r)
			})
			scoped.Post("/projects/{project}/unarchive", func(r *web.Request) *web.Response {
				return inertiaadapter.NewTenancyHandlers(services.From(r).Tenancy).UnarchiveProject(r)
			})
			scoped.Delete("/projects/{project}", func(r *web.Request) *web.Response {
				return inertiaadapter.NewTenancyHandlers(services.From(r).Tenancy).DeleteProject(r)
			})
			scoped.Get("/project-repos", func(r *web.Request) *web.Response {
				return inertiaadapter.NewTenancyHandlers(services.From(r).Tenancy).ListProjectRepos(r)
			})
			scoped.Post("/project-repos", func(r *web.Request) *web.Response {
				return inertiaadapter.NewTenancyHandlers(services.From(r).Tenancy).CreateProjectRepo(r)
			})
			scoped.Post("/project-repos/{repo}/probe", func(r *web.Request) *web.Response {
				return inertiaadapter.NewTenancyHandlers(services.From(r).Tenancy).ProbeProjectRepo(r)
			})
			scoped.Delete("/project-repos/{repo}", func(r *web.Request) *web.Response {
				return inertiaadapter.NewTenancyHandlers(services.From(r).Tenancy).DeleteProjectRepo(r)
			})
			scoped.Get("/deploy-credentials", func(r *web.Request) *web.Response {
				return inertiaadapter.NewTenancyHandlers(services.From(r).Tenancy).ListDeployCredentials(r)
			})
			scoped.Post("/deploy-credentials", func(r *web.Request) *web.Response {
				return inertiaadapter.NewTenancyHandlers(services.From(r).Tenancy).CreateDeployCredential(r)
			})
			scoped.Post("/deploy-credentials/{credential}/revoke", func(r *web.Request) *web.Response {
				return inertiaadapter.NewTenancyHandlers(services.From(r).Tenancy).RevokeDeployCredential(r)
			})

			// Governance (Secrets whitelist DTO, Events, AuditLogs)
			scoped.Get("/secrets", func(r *web.Request) *web.Response {
				return inertiaadapter.NewGovernanceHandlers(services.From(r).Governance).ListSecrets(r)
			})
			scoped.Post("/secrets", func(r *web.Request) *web.Response {
				return inertiaadapter.NewGovernanceHandlers(services.From(r).Governance).CreateSecret(r)
			})
			scoped.Post("/secrets/{secret}/revoke", func(r *web.Request) *web.Response {
				return inertiaadapter.NewGovernanceHandlers(services.From(r).Governance).RevokeSecret(r)
			})
			scoped.Post("/events", func(r *web.Request) *web.Response {
				return inertiaadapter.NewGovernanceHandlers(services.From(r).Governance).RecordEvent(r)
			})
			scoped.Get("/audit-logs", func(r *web.Request) *web.Response {
				return inertiaadapter.NewGovernanceHandlers(services.From(r).Governance).ListAuditLogs(r)
			})

			// M2: ModelProviders, Agents, Usage
			scoped.Get("/model-providers", func(r *web.Request) *web.Response {
				return inertiaadapter.NewAgentHandlers(services.From(r).Agent).ListModelProviders(r)
			})
			scoped.Post("/model-providers", func(r *web.Request) *web.Response {
				return inertiaadapter.NewAgentHandlers(services.From(r).Agent).CreateModelProvider(r)
			})
			scoped.Get("/model-providers/{provider}/models", func(r *web.Request) *web.Response {
				return inertiaadapter.NewAgentHandlers(services.From(r).Agent).ListProviderModels(r)
			})
			scoped.Get("/tools", func(r *web.Request) *web.Response {
				return inertiaadapter.NewAgentHandlers(services.From(r).Agent).ListTools(r)
			})
			scoped.Get("/agents", func(r *web.Request) *web.Response {
				return inertiaadapter.NewAgentHandlers(services.From(r).Agent).ListAgents(r)
			})
			scoped.Post("/agents", func(r *web.Request) *web.Response {
				return inertiaadapter.NewAgentHandlers(services.From(r).Agent).CreateAgent(r)
			})
			scoped.Put("/agents/{agent}", func(r *web.Request) *web.Response {
				return inertiaadapter.NewAgentHandlers(services.From(r).Agent).UpdateAgent(r)
			})
			scoped.Post("/agents/{agent}/archive", func(r *web.Request) *web.Response {
				return inertiaadapter.NewAgentHandlers(services.From(r).Agent).ArchiveAgent(r)
			})
			scoped.Get("/agents/{agent}/versions", func(r *web.Request) *web.Response {
				return inertiaadapter.NewAgentHandlers(services.From(r).Agent).ListAgentVersions(r)
			})
			scoped.Get("/usage/summary", func(r *web.Request) *web.Response {
				return inertiaadapter.NewAgentHandlers(services.From(r).Agent).UsageSummary(r)
			})

			// M2: Documents, Quick Ask (zero-card default entry), Missions & MissionRuns
			scoped.Get("/documents", func(r *web.Request) *web.Response {
				return inertiaadapter.NewMissionHandlers(services.From(r).Mission).SearchDocuments(r)
			})
			scoped.Get("/documents/{document}/versions", func(r *web.Request) *web.Response {
				return inertiaadapter.NewMissionHandlers(services.From(r).Mission).ListDocumentVersions(r)
			})
			scoped.Get("/documents/{document}/versions/{version}", func(r *web.Request) *web.Response {
				return inertiaadapter.NewMissionHandlers(services.From(r).Mission).GetDocumentVersion(r)
			})
			scoped.Post("/documents", func(r *web.Request) *web.Response {
				return inertiaadapter.NewMissionHandlers(services.From(r).Mission).CreateDocument(r)
			})
			scoped.Patch("/documents/{document}", func(r *web.Request) *web.Response {
				return inertiaadapter.NewMissionHandlers(services.From(r).Mission).UpdateDocument(r)
			})
			scoped.Delete("/documents/{document}", func(r *web.Request) *web.Response {
				return inertiaadapter.NewMissionHandlers(services.From(r).Mission).DeleteDocument(r)
			})
			scoped.Post("/quick-ask", func(r *web.Request) *web.Response {
				return inertiaadapter.NewMissionHandlers(services.From(r).Mission).SubmitQuickAsk(r)
			})
			scoped.Post("/research/missions", func(r *web.Request) *web.Response {
				return inertiaadapter.NewMissionHandlers(services.From(r).Mission).SubmitResearchMission(r)
			})
			scoped.Post("/research/team-missions", func(r *web.Request) *web.Response {
				return inertiaadapter.NewOrchestratorHandlers(services.From(r).Orchestrator).StartResearchTeamMission(r)
			})
			scoped.Post("/content/team-missions", func(r *web.Request) *web.Response {
				return inertiaadapter.NewOrchestratorHandlers(services.From(r).Orchestrator).StartContentTeamMission(r)
			})
			scoped.Post("/development/team-missions", func(r *web.Request) *web.Response {
				return inertiaadapter.NewOrchestratorHandlers(services.From(r).Orchestrator).StartDevelopmentTeamMission(r)
			})
			scoped.Get("/missions", func(r *web.Request) *web.Response {
				return inertiaadapter.NewOrchestratorHandlers(services.From(r).Orchestrator).ListMissions(r)
			})
			scoped.Post("/missions/{mission}/execute", func(r *web.Request) *web.Response {
				return inertiaadapter.NewOrchestratorHandlers(services.From(r).Orchestrator).ExecuteMission(r)
			})
			scoped.Get("/mission-runs/{run}", func(r *web.Request) *web.Response {
				return inertiaadapter.NewMissionHandlers(services.From(r).Mission).GetRunDetail(r)
			})
			scoped.Get("/mission-runs/{run}/stream", func(r *web.Request) *web.Response {
				return inertiaadapter.NewMissionHandlers(services.From(r).Mission).GetRunStream(r)
			})
			scoped.Get("/mission-runs/{run}/integrity", func(r *web.Request) *web.Response {
				return inertiaadapter.NewMissionHandlers(services.From(r).Mission).VerifyRunIntegrity(r)
			})

			// M2.5: Artifacts (tenant-authenticated view & download + artifact_view telemetry)
			scoped.Get("/artifacts", func(r *web.Request) *web.Response {
				return inertiaadapter.NewMissionHandlers(services.From(r).Mission).ListArtifacts(r)
			})
			scoped.Post("/artifacts/{artifact}/save-as-document", func(r *web.Request) *web.Response {
				return inertiaadapter.NewMissionHandlers(services.From(r).Mission).SaveArtifactAsDocument(r)
			})
			scoped.Get("/artifacts/{artifact}", func(r *web.Request) *web.Response {
				return inertiaadapter.NewMissionHandlers(services.From(r).Mission).GetArtifactDetail(r)
			})
			scoped.Get("/artifacts/{artifact}/download", func(r *web.Request) *web.Response {
				return inertiaadapter.NewMissionHandlers(services.From(r).Mission).DownloadArtifact(r)
			})

			// M3: Teams, WorkflowTemplates & Multi-Agent Orchestration
			scoped.Get("/teams", func(r *web.Request) *web.Response {
				return inertiaadapter.NewOrchestratorHandlers(services.From(r).Orchestrator).ListTeams(r)
			})
			scoped.Get("/teams/{team}/versions", func(r *web.Request) *web.Response {
				return inertiaadapter.NewOrchestratorHandlers(services.From(r).Orchestrator).ListTeamVersions(r)
			})
			scoped.Post("/teams", func(r *web.Request) *web.Response {
				return inertiaadapter.NewOrchestratorHandlers(services.From(r).Orchestrator).CreateTeam(r)
			})
			scoped.Put("/teams/{team}", func(r *web.Request) *web.Response {
				return inertiaadapter.NewOrchestratorHandlers(services.From(r).Orchestrator).UpdateTeam(r)
			})
			scoped.Post("/teams/{team}/archive", func(r *web.Request) *web.Response {
				return inertiaadapter.NewOrchestratorHandlers(services.From(r).Orchestrator).ArchiveTeam(r)
			})
			scoped.Get("/workflows", func(r *web.Request) *web.Response {
				return inertiaadapter.NewOrchestratorHandlers(services.From(r).Orchestrator).ListWorkflowTemplates(r)
			})
			scoped.Get("/workflows/{workflow}/versions", func(r *web.Request) *web.Response {
				return inertiaadapter.NewOrchestratorHandlers(services.From(r).Orchestrator).ListWorkflowVersions(r)
			})
			scoped.Post("/workflows", func(r *web.Request) *web.Response {
				return inertiaadapter.NewOrchestratorHandlers(services.From(r).Orchestrator).CreateWorkflowTemplate(r)
			})
			scoped.Put("/workflows/{workflow}", func(r *web.Request) *web.Response {
				return inertiaadapter.NewOrchestratorHandlers(services.From(r).Orchestrator).UpdateWorkflowTemplate(r)
			})
			scoped.Post("/workflows/{workflow}/archive", func(r *web.Request) *web.Response {
				return inertiaadapter.NewOrchestratorHandlers(services.From(r).Orchestrator).ArchiveWorkflowTemplate(r)
			})
			scoped.Post("/team-missions", func(r *web.Request) *web.Response {
				return inertiaadapter.NewOrchestratorHandlers(services.From(r).Orchestrator).SubmitTeamMission(r)
			})
			scoped.Get("/missions/{mission}/context", func(r *web.Request) *web.Response {
				return inertiaadapter.NewOrchestratorHandlers(services.From(r).Orchestrator).GetMissionContext(r)
			})
			scoped.Patch("/missions/{mission}", func(r *web.Request) *web.Response {
				return inertiaadapter.NewOrchestratorHandlers(services.From(r).Orchestrator).UpdateMissionProject(r)
			})
			scoped.Post("/missions/{mission}/context-refs", func(r *web.Request) *web.Response {
				return inertiaadapter.NewOrchestratorHandlers(services.From(r).Orchestrator).AddContextRef(r)
			})
			scoped.Delete("/missions/{mission}/context-refs/{ref}", func(r *web.Request) *web.Response {
				return inertiaadapter.NewOrchestratorHandlers(services.From(r).Orchestrator).DeleteContextRef(r)
			})
			scoped.Delete("/missions/{mission}/derived-from", func(r *web.Request) *web.Response {
				return inertiaadapter.NewOrchestratorHandlers(services.From(r).Orchestrator).DeleteDerivedFrom(r)
			})

			// M4: Human Gate Approvals, Cancellation, Lease Recovery, Quotas & Integrity Inspection
			scoped.Get("/approvals", func(r *web.Request) *web.Response {
				return inertiaadapter.NewOrchestratorHandlers(services.From(r).Orchestrator).ListPendingApprovals(r)
			})
			scoped.Post("/approvals/{approval}/decide", func(r *web.Request) *web.Response {
				return inertiaadapter.NewOrchestratorHandlers(services.From(r).Orchestrator).DecideApproval(r)
			})
			scoped.Post("/mission-runs/{run}/cancel", func(r *web.Request) *web.Response {
				return inertiaadapter.NewOrchestratorHandlers(services.From(r).Orchestrator).CancelMissionRun(r)
			})
			scoped.Post("/mission-runs/{run}/continue", func(r *web.Request) *web.Response {
				return inertiaadapter.NewOrchestratorHandlers(services.From(r).Orchestrator).ContinueMissionRun(r)
			})
			scoped.Post("/mission-runs/{run}/revise", func(r *web.Request) *web.Response {
				return inertiaadapter.NewOrchestratorHandlers(services.From(r).Orchestrator).ReviseMissionRun(r)
			})
			scoped.Post("/mission-runs/{run}/vcs-push", func(r *web.Request) *web.Response {
				return inertiaadapter.NewOrchestratorHandlers(services.From(r).Orchestrator).PushMissionBranch(r)
			})
			scoped.Post("/work-items/{work_item}/retry", func(r *web.Request) *web.Response {
				return inertiaadapter.NewOrchestratorHandlers(services.From(r).Orchestrator).RetryFailedWorkItem(r)
			})
			scoped.Get("/webhooks", func(r *web.Request) *web.Response {
				return inertiaadapter.NewGovernanceHandlers(services.From(r).Governance).ListWebhooks(r)
			})
			scoped.Post("/webhooks", func(r *web.Request) *web.Response {
				return inertiaadapter.NewGovernanceHandlers(services.From(r).Governance).CreateWebhook(r)
			})
			scoped.Delete("/webhooks/{webhook}", func(r *web.Request) *web.Response {
				return inertiaadapter.NewGovernanceHandlers(services.From(r).Governance).DeleteWebhook(r)
			})
			scoped.Post("/recovery/leases", func(r *web.Request) *web.Response {
				return inertiaadapter.NewOrchestratorHandlers(services.From(r).Orchestrator).RecoverExpiredLeases(r)
			})
			scoped.Get("/quotas", func(r *web.Request) *web.Response {
				return inertiaadapter.NewGovernanceHandlers(services.From(r).Governance).GetQuota(r)
			})
			scoped.Put("/quotas", func(r *web.Request) *web.Response {
				return inertiaadapter.NewGovernanceHandlers(services.From(r).Governance).UpdateQuota(r)
			})
			scoped.Post("/integrity-checks", func(r *web.Request) *web.Response {
				return inertiaadapter.NewGovernanceHandlers(services.From(r).Governance).RunIntegrityInspection(r)
			})
			scoped.Get("/integrity-checks", func(r *web.Request) *web.Response {
				return inertiaadapter.NewGovernanceHandlers(services.From(r).Governance).ListIntegrityChecks(r)
			})
			scoped.Get("/integrity-checks/{id}", func(r *web.Request) *web.Response {
				return inertiaadapter.NewGovernanceHandlers(services.From(r).Governance).GetIntegrityCheck(r)
			})
			scoped.Post("/maintenance/clone-gc", func(r *web.Request) *web.Response {
				return inertiaadapter.NewOrchestratorHandlers(services.From(r).Orchestrator).StartCloneGC(r)
			})
		})
	})
}
