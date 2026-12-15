package inertiaadapter

import (
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"mosaic/application/localization"
)

// LocaleViewDataMiddleware attaches root-template locale/title data after inertia.Middleware
// has installed its per-request state (ViewData requires that state and panics before it).
type LocaleViewDataMiddleware struct{}

var _ web.Middleware = LocaleViewDataMiddleware{}

func (LocaleViewDataMiddleware) Handle(r *web.Request, next web.Next) *web.Response {
	locale := RequestLocale(r)
	inertia.ViewData(r, "locale", locale)
	inertia.ViewData(r, "title", localization.AppTitle(locale))
	return next(r)
}
