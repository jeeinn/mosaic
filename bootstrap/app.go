package bootstrap

import (
	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/postgres"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/inertia"
	"go.laravel.com/middleware"
	"go.laravel.com/web"

	inertiaadapter "mosaic/adapters/inertia"
	ormadapter "mosaic/adapters/orm"
	"mosaic/commands"
	"mosaic/database/migrations"
	"mosaic/database/schema"
	"mosaic/database/seeders"
	"mosaic/domain/tenancy"
	"mosaic/jobs"
	"mosaic/listeners"
	"mosaic/models"
	"mosaic/resources"
	"mosaic/routes"
	"mosaic/services"
	"mosaic/workflows"
)

func Options() laravel.Options {
	return laravel.Options{
		Routes: laravel.Routes{
			Web:      routes.Web,
			API:      routes.API,
			Channels: routes.Channels,
			Health:   "/up",
		},
		Middleware: func(m *laravel.Middleware, cfg *config.Config) {
			m.Web.Append(inertiaadapter.RequestIDMiddleware{})
			m.Web.Append(auth.Session[models.User]{})
			m.Web.Append(inertia.Middleware{
				Share:     share,
				ErrorPage: "Error",
			})
			m.Web.Append(inertiaadapter.LocaleViewDataMiddleware{})

			m.API.Append(inertiaadapter.RequestIDMiddleware{})
			for _, mw := range m.Web {
				switch mw.(type) {
				case middleware.EncryptCookies, middleware.StartSession:
					m.API.Append(mw)
				}
			}
			m.API.Append(auth.Session[models.User]{})
		},
		Views: resources.Views,

		Drivers:    []db.Driver{sqlite.Driver, postgres.Driver},
		Migrations: migrations.All,
		Schema:     schema.Dumps,
		Seeders:    seeders.All,

		Commands:  commands.All,
		Schedule:  commands.Schedule,
		Listeners: listeners.All,
		Jobs:      jobs.All,
		Workflows: workflows.All,

		Configure: ormadapter.ConfigureIntegrityReadConnection,

		Services: laravel.BuildServices(services.New),
	}
}

func share(r *web.Request) (inertia.Props, error) {
	locale := tenancy.DefaultLocale
	timezone := tenancy.DefaultTimezone
	appearance := tenancy.DefaultAppearance
	if u := models.CurrentUser(r); u != nil {
		locale = tenancy.ResolveLocale(u.Locale)
		timezone = tenancy.ResolveTimezone(u.Timezone)
		appearance = tenancy.ResolveAppearance(u.Appearance)
	}
	return inertia.Props{
		"name":       config.From(r).App.Name,
		"status":     r.Session().Get("status"),
		"locale":     locale,
		"timezone":   timezone,
		"appearance": appearance,
	}, nil
}
