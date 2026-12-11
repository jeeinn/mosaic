package inertiaadapter

import (
	"net/http"

	"go.laravel.com/web"

	"mosaic/domain/tenancy"
)

// API error code ranges (SSOT: ARCHITECTURE.md §8.3).
const (
	CodeOK = 0

	CodeUnauthenticated   = 10001
	CodeForbidden         = 10003
	CodeCrossTenantDenied = 10004

	CodeInvalidParam        = 20001
	CodeInvalidStateChange  = 20010
	CodeStateConflict       = 20011
	CodeDAGInvalid          = 20012

	CodeNotFound            = 30001
	CodeIdempotencyConflict = 30002

	CodeQuotaCostExceeded = 40001
	CodeQuotaDailyLimit   = 40002
	CodeRateLimited       = 40003

	CodeInternalError  = 50001
	CodeUpstreamError  = 50010
	CodeIntegrityError = 50020
)

// Envelope is the uniform JSON wrapper for all /api/v1 responses (SSOT: ARCHITECTURE.md §8.2).
type Envelope struct {
	Code      int    `json:"code"`
	Message   string `json:"message"`
	Data      any    `json:"data,omitempty"`
	RequestID string `json:"request_id"`
}

func OK(r *web.Request, data any) *web.Response {
	return jsonWithStatus(http.StatusOK, Envelope{
		Code:      CodeOK,
		Message:   "ok",
		Data:      data,
		RequestID: tenancy.RequestIDFromContext(r),
	})
}

func Created(r *web.Request, data any) *web.Response {
	return jsonWithStatus(http.StatusCreated, Envelope{
		Code:      CodeOK,
		Message:   "ok",
		Data:      data,
		RequestID: tenancy.RequestIDFromContext(r),
	})
}

func Fail(r *web.Request, httpStatus int, code int, message string, details any) *web.Response {
	return jsonWithStatus(httpStatus, Envelope{
		Code:      code,
		Message:   message,
		Data:      details,
		RequestID: tenancy.RequestIDFromContext(r),
	})
}

func jsonWithStatus(status int, payload Envelope) *web.Response {
	res := web.JSON(payload)
	res.Status = status
	return res
}
