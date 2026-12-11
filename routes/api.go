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
			authed.Get("/organizations", func(r *web.Request) *web.Response {
				return inertiaadapter.NewTenancyHandlers(services.From(r).Tenancy).ListOrganizations(r)
			})
			authed.Post("/organizations", func(r *web.Request) *web.Response {
				return inertiaadapter.NewTenancyHandlers(services.From(r).Tenancy).CreateOrganization(r)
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
			scoped.Get("/members", func(r *web.Request) *web.Response {
				return inertiaadapter.NewTenancyHandlers(services.From(r).Tenancy).ListMembers(r)
			})
			scoped.Post("/members", func(r *web.Request) *web.Response {
				return inertiaadapter.NewTenancyHandlers(services.From(r).Tenancy).AddMember(r)
			})

			scoped.Get("/workspaces", func(r *web.Request) *web.Response {
				return inertiaadapter.NewTenancyHandlers(services.From(r).Tenancy).ListWorkspaces(r)
			})
			scoped.Post("/workspaces", func(r *web.Request) *web.Response {
				return inertiaadapter.NewTenancyHandlers(services.From(r).Tenancy).CreateWorkspace(r)
			})

			scoped.Get("/projects", func(r *web.Request) *web.Response {
				return inertiaadapter.NewTenancyHandlers(services.From(r).Tenancy).ListProjects(r)
			})
			scoped.Post("/projects", func(r *web.Request) *web.Response {
				return inertiaadapter.NewTenancyHandlers(services.From(r).Tenancy).CreateProject(r)
			})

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
		})
	})
}
