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
		return inertiaadapter.NewSystemHandlers(services.From(r).System).Overview(r)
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
