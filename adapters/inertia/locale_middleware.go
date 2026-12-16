package inertiaadapter

import (
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"mosaic/application/localization"
	"mosaic/domain/tenancy"
	"mosaic/models"
)

// LocaleViewDataMiddleware attaches root-template locale/title data after inertia.Middleware
// has installed its per-request state (ViewData requires that state and panics before it).
type LocaleViewDataMiddleware struct{}

var _ web.Middleware = LocaleViewDataMiddleware{}

func (LocaleViewDataMiddleware) Handle(r *web.Request, next web.Next) *web.Response {
	locale := RequestLocale(r)
	inertia.ViewData(r, "locale", locale)
	inertia.ViewData(r, "title", localization.AppTitle(locale))
	appearance := ""
	if u := models.CurrentUser(r); u != nil {
		appearance = tenancy.ResolveAppearance(u.Appearance)
	}
	inertia.ViewData(r, "appearance", appearance)
	return next(r)
}
