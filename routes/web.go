package routes

import (
	"net/http"

	"go.laravel.com/config"
	"go.laravel.com/inertia"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	inertiaadapter "mosaic/adapters/inertia"
	"mosaic/services"
)

func Web(route *routing.Router, cfg *config.Config) {
	route.Get("/", func(r *web.Request) *web.Response {
		return inertiaadapter.NewSystemHandlers(services.From(r).System).Home(r)
	})
	route.Get("/missions", func(r *web.Request) *web.Response {
		return inertiaadapter.NewSystemHandlers(services.From(r).System).MissionsIndex(r)
	})
	route.Get("/missions/{mission}", func(r *web.Request) *web.Response {
		return inertiaadapter.NewSystemHandlers(services.From(r).System).MissionsShow(r)
	})
	route.Get("/artifacts", func(r *web.Request) *web.Response {
		return inertiaadapter.NewSystemHandlers(services.From(r).System).ArtifactsIndex(r)
	})
	route.Get("/workspace", func(r *web.Request) *web.Response {
		return inertiaadapter.NewSystemHandlers(services.From(r).System).WorkspaceIndex(r)
	})
	route.Get("/projects/{project}", func(r *web.Request) *web.Response {
		return inertiaadapter.NewSystemHandlers(services.From(r).System).ProjectShow(r)
	})
	route.Get("/orchestration", func(r *web.Request) *web.Response {
		return web.Redirect("/orchestration/agents")
	})
	route.Get("/orchestration/agents", func(r *web.Request) *web.Response {
		return inertiaadapter.NewSystemHandlers(services.From(r).System).OrchestrationAgents(r)
	})
	route.Get("/orchestration/agents/{agent}", func(r *web.Request) *web.Response {
		return inertiaadapter.NewSystemHandlers(services.From(r).System).OrchestrationAgentEdit(r)
	})
	route.Get("/orchestration/teams", func(r *web.Request) *web.Response {
		return inertiaadapter.NewSystemHandlers(services.From(r).System).OrchestrationTeams(r)
	})
	route.Get("/orchestration/teams/{team}", func(r *web.Request) *web.Response {
		return inertiaadapter.NewSystemHandlers(services.From(r).System).OrchestrationTeamEdit(r)
	})
	route.Get("/orchestration/workflows/new", func(r *web.Request) *web.Response {
		return inertiaadapter.NewSystemHandlers(services.From(r).System).OrchestrationWorkflowNew(r)
	})
	route.Get("/orchestration/workflows/{workflow}", func(r *web.Request) *web.Response {
		return inertiaadapter.NewSystemHandlers(services.From(r).System).OrchestrationWorkflowEdit(r)
	})
	route.Get("/orchestration/workflows", func(r *web.Request) *web.Response {
		return inertiaadapter.NewSystemHandlers(services.From(r).System).OrchestrationWorkflows(r)
	})
	route.Get("/orchestration/repos", func(r *web.Request) *web.Response {
		return inertiaadapter.NewSystemHandlers(services.From(r).System).OrchestrationRepos(r)
	})
	route.Get("/settings/logs", func(r *web.Request) *web.Response {
		return inertiaadapter.NewSystemHandlers(services.From(r).System).SettingsLogs(r)
	})
	route.Get("/settings", func(r *web.Request) *web.Response {
		return inertiaadapter.NewSystemHandlers(services.From(r).System).SettingsIndex(r)
	})
	route.Get("/preferences", func(r *web.Request) *web.Response {
		return inertiaadapter.NewSystemHandlers(services.From(r).System).PreferencesIndex(r)
	})
	route.Get("/login", func(r *web.Request) *web.Response {
		return inertia.Render("Auth/Login", inertia.Props{})
	})
	route.Get("/register", func(r *web.Request) *web.Response {
		return inertia.Render("Auth/Register", inertia.Props{})
	})

	route.Fallback(func(*web.Request) *web.Response {
		return web.Abort(http.StatusNotFound)
	})
}
