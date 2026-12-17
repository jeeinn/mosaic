package inertiaadapter

import (
	"errors"
	"net/http"

	"go.laravel.com/web"

	"mosaic/application/localization"
	"mosaic/domain/shared"
	"mosaic/domain/tenancy"
	"mosaic/models"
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

// RequestLocale resolves the response locale: authenticated users follow users.locale,
// while guests and unauthenticated requests always use zh-CN (no Accept-Language detection).
func RequestLocale(r *web.Request) string {
	if u := models.CurrentUser(r); u != nil {
		return tenancy.ResolveLocale(u.Locale)
	}
	return tenancy.DefaultLocale
}

func OK(r *web.Request, data any) *web.Response {
	return OKWithLocale(r, RequestLocale(r), data)
}

func OKWithLocale(r *web.Request, locale string, data any) *web.Response {
	return jsonWithStatus(http.StatusOK, Envelope{
		Code:      CodeOK,
		Message:   localization.Message(locale, "api.ok"),
		Data:      data,
		RequestID: tenancy.RequestIDFromContext(r),
	})
}

func Created(r *web.Request, data any) *web.Response {
	return CreatedWithLocale(r, RequestLocale(r), data)
}

func CreatedWithLocale(r *web.Request, locale string, data any) *web.Response {
	return jsonWithStatus(http.StatusCreated, Envelope{
		Code:      CodeOK,
		Message:   localization.Message(locale, "api.ok"),
		Data:      data,
		RequestID: tenancy.RequestIDFromContext(r),
	})
}

// Accepted acknowledges a request that only enqueues background work (red line 9:
// request does validation/enqueue only — ARCHITECTURE.md §7.2, V1.5-S3).
func Accepted(r *web.Request, data any) *web.Response {
	return jsonWithStatus(http.StatusAccepted, Envelope{
		Code:      CodeOK,
		Message:   localization.Message(RequestLocale(r), "api.accepted"),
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

// FailKey returns a localized failure envelope for the request locale.
func FailKey(r *web.Request, httpStatus, code int, key string, details any) *web.Response {
	return FailKeyWithLocale(r, RequestLocale(r), httpStatus, code, key, details)
}

// FailKeyWithLocale returns a localized failure envelope for an explicit locale (used by
// register, where the request body locale selects the response language).
func FailKeyWithLocale(r *web.Request, locale string, httpStatus, code int, key string, details any) *web.Response {
	return Fail(r, httpStatus, code, localization.Message(locale, key), details)
}

// FailMessageWithLocale returns a localized failure envelope with format arguments.
func FailMessageWithLocale(r *web.Request, locale string, httpStatus, code int, key string, args []any, details any) *web.Response {
	return Fail(r, httpStatus, code, localization.Message(locale, key, args...), details)
}

func MapDomainError(r *web.Request, err error) *web.Response {
	return MapDomainErrorWithLocale(r, RequestLocale(r), err)
}

func sentinelEnvelope(err error) (httpStatus, code int, fallbackKey string) {
	switch {
	case errors.Is(err, shared.ErrInvalidArgument):
		return http.StatusBadRequest, CodeInvalidParam, "error.invalid_argument"
	case errors.Is(err, shared.ErrUnauthorized):
		return http.StatusUnauthorized, CodeUnauthenticated, "error.unauthorized"
	case errors.Is(err, shared.ErrCrossTenantAccess):
		return http.StatusForbidden, CodeCrossTenantDenied, "error.cross_tenant"
	case errors.Is(err, shared.ErrForbidden):
		return http.StatusForbidden, CodeForbidden, "error.forbidden"
	case errors.Is(err, shared.ErrNotFound):
		return http.StatusNotFound, CodeNotFound, "error.not_found"
	case errors.Is(err, shared.ErrInvalidStateTransition):
		return http.StatusConflict, CodeInvalidStateChange, "error.invalid_state_transition"
	case errors.Is(err, shared.ErrStateConflict):
		return http.StatusConflict, CodeStateConflict, "error.state_conflict"
	case errors.Is(err, shared.ErrIdempotencyConflict):
		return http.StatusConflict, CodeIdempotencyConflict, "error.idempotency_conflict"
	case errors.Is(err, shared.ErrQuotaExceeded):
		return http.StatusTooManyRequests, CodeQuotaCostExceeded, "error.quota_exceeded"
	case errors.Is(err, shared.ErrIntegrityViolation):
		return http.StatusInternalServerError, CodeIntegrityError, "error.integrity_violation"
	default:
		return http.StatusInternalServerError, CodeInternalError, "api.internal_error"
	}
}

// MapDomainErrorWithLocale maps domain sentinel errors to localized envelopes.
func MapDomainErrorWithLocale(r *web.Request, locale string, err error) *web.Response {
	httpStatus, code, key := sentinelEnvelope(err)
	var args []any
	var msgErr *shared.MessageError
	if errors.As(err, &msgErr) && msgErr.Key != "" {
		key = msgErr.Key
		args = msgErr.Args
	}
	return FailMessageWithLocale(r, locale, httpStatus, code, key, args, nil)
}

func jsonWithStatus(status int, payload Envelope) *web.Response {
	res := web.JSON(payload)
	res.Status = status
	return res
}
