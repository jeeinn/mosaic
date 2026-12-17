package inertiaadapter

import (
	"strings"

	"go.laravel.com/web"

	"mosaic/domain/shared"
	"mosaic/domain/tenancy"
)

const HeaderRequestID = "X-Request-ID"

// RequestIDMiddleware propagates a client X-Request-ID or generates a prefixed req_<ULID>,
// attaches it to the Go context for downstream services/events/audit logs, and echoes it on the response
// (SSOT: ARCHITECTURE.md §8.5).
type RequestIDMiddleware struct{}

var _ web.Middleware = RequestIDMiddleware{}

func (RequestIDMiddleware) Handle(r *web.Request, next web.Next) *web.Response {
	reqID := strings.TrimSpace(r.Header.Get(HeaderRequestID))
	if reqID == "" || len(reqID) > 128 {
		reqID = shared.NewID(shared.PrefixRequest)
	}

	ctx := tenancy.WithRequestID(r, reqID)
	res := next(r.WithContext(ctx))
	if res != nil {
		if res.Header == nil {
			res.Header = make(map[string][]string)
		}
		res.Header.Set(HeaderRequestID, reqID)
	}
	return res
}
