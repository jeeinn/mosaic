package routes

import (
	"go.laravel.com/config"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	inertiaadapter "mosaic/adapters/inertia"
	"mosaic/services"
)

func API(route *routing.Router, cfg *config.Config) {
	route.Prefix("/v1").Group(func(v1 *routing.Router) {
		v1.Get("/health", func(r *web.Request) *web.Response {
			return inertiaadapter.NewSystemHandlers(services.From(r).System).Health(r)
		})
		v1.Get("/system/info", func(r *web.Request) *web.Response {
			return inertiaadapter.NewSystemHandlers(services.From(r).System).SystemInfo(r)
		})
	})
}
