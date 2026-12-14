package inertiaadapter

import (
	"errors"
	"net/http"

	"go.laravel.com/web"

	"mosaic/domain/shared"
	"mosaic/domain/tenancy"
)

// API error code ranges (SSOT: ARCHITECTURE.md §8.3).
const (
	CodeOK = 0

	CodeUnauthenticated   = 10001
	CodeForbidden         = 10003
	CodeCrossTenantDenied = 10004

	CodeInvalidParam       = 20001
	CodeInvalidStateChange = 20010
	CodeStateConflict      = 20011
	CodeDAGInvalid         = 20012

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

// CursorPage is the standard paginated list payload (SSOT: ARCHITECTURE.md §8.4).
type CursorPage struct {
	Items      any    `json:"items"`
	NextCursor string `json:"next_cursor,omitempty"`
	HasMore    bool   `json:"has_more"`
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

// Accepted acknowledges a request that only enqueues background work (red line 9:
// request does validation/enqueue only — ARCHITECTURE.md §7.2, V1.5-S3).
func Accepted(r *web.Request, data any) *web.Response {
	return jsonWithStatus(http.StatusAccepted, Envelope{
		Code:      CodeOK,
		Message:   "accepted",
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

func MapDomainError(r *web.Request, err error) *web.Response {
	switch {
	case errors.Is(err, shared.ErrInvalidArgument):
		return Fail(r, http.StatusBadRequest, CodeInvalidParam, err.Error(), nil)
	case errors.Is(err, shared.ErrUnauthorized):
		return Fail(r, http.StatusUnauthorized, CodeUnauthenticated, "authentication required", nil)
	case errors.Is(err, shared.ErrCrossTenantAccess):
		return Fail(r, http.StatusForbidden, CodeCrossTenantDenied, "cross-tenant access denied", nil)
	case errors.Is(err, shared.ErrForbidden):
		return Fail(r, http.StatusForbidden, CodeForbidden, "insufficient permissions", nil)
	case errors.Is(err, shared.ErrNotFound):
		return Fail(r, http.StatusNotFound, CodeNotFound, "resource not found", nil)
	case errors.Is(err, shared.ErrInvalidStateTransition):
		return Fail(r, http.StatusConflict, CodeInvalidStateChange, err.Error(), nil)
	case errors.Is(err, shared.ErrStateConflict):
		return Fail(r, http.StatusConflict, CodeStateConflict, err.Error(), nil)
	case errors.Is(err, shared.ErrIdempotencyConflict):
		return Fail(r, http.StatusConflict, CodeIdempotencyConflict, "idempotency key payload mismatch", nil)
	case errors.Is(err, shared.ErrQuotaExceeded):
		return Fail(r, http.StatusTooManyRequests, CodeQuotaCostExceeded, err.Error(), nil)
	case errors.Is(err, shared.ErrIntegrityViolation):
		return Fail(r, http.StatusInternalServerError, CodeIntegrityError, err.Error(), nil)
	default:
		return Fail(r, http.StatusInternalServerError, CodeInternalError, "internal server error", nil)
	}
}

func jsonWithStatus(status int, payload Envelope) *web.Response {
	res := web.JSON(payload)
	res.Status = status
	return res
}
