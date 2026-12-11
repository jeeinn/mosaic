package inertiaadapter

import (
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"mosaic/application/system"
)

type SystemHandlers struct {
	sys *system.Service
}

func NewSystemHandlers(sys *system.Service) *SystemHandlers {
	return &SystemHandlers{sys: sys}
}

func (h *SystemHandlers) Overview(r *web.Request) *web.Response {
	info := h.sys.Info(r)
	return inertia.Render("Overview", inertia.Props{
		"system": info,
	})
}

func (h *SystemHandlers) Health(r *web.Request) *web.Response {
	return OK(r, map[string]string{
		"status": "ok",
	})
}

func (h *SystemHandlers) SystemInfo(r *web.Request) *web.Response {
	return OK(r, h.sys.Info(r))
}
