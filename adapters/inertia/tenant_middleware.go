package inertiaadapter

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"strings"
	"time"

	"go.laravel.com/web"

	appten "mosaic/application/tenancy"
	domgov "mosaic/domain/governance"
	"mosaic/domain/tenancy"
	"mosaic/models"
)

const (
	HeaderOrganizationID      = "X-Organization-ID"
	HeaderWorkspaceID         = "X-Workspace-ID"
	HeaderIdempotencyKey      = "Idempotency-Key"
	SessionActiveOrgKey       = "active_organization_id"
	SessionActiveWorkspaceKey = "active_workspace_id"
)

// RequireAuthMiddleware ensures a valid authenticated session user exists on /api/v1 endpoints.
type RequireAuthMiddleware struct{}

var _ web.Middleware = RequireAuthMiddleware{}

func (RequireAuthMiddleware) Handle(r *web.Request, next web.Next) *web.Response {
	if models.CurrentUser(r) == nil {
		return FailKey(r, http.StatusUnauthorized, CodeUnauthenticated, "api.auth_required", nil)
	}
	return next(r)
}

// TenantContextMiddleware resolves and verifies the caller's Organization membership,
// builds trusted TenantContext, and blocks cross-tenant access (SSOT: ARCHITECTURE.md §6.1, AC-01).
type TenantContextMiddleware struct {
	Resolve func(r *web.Request) *appten.Service
}

var _ web.Middleware = TenantContextMiddleware{}

func (m TenantContextMiddleware) Handle(r *web.Request, next web.Next) *web.Response {
	user := models.CurrentUser(r)
	if user == nil {
		return FailKey(r, http.StatusUnauthorized, CodeUnauthenticated, "api.auth_required", nil)
	}

	reqOrgID := strings.TrimSpace(r.Header.Get(HeaderOrganizationID))
	reqWSID := strings.TrimSpace(r.Header.Get(HeaderWorkspaceID))
	if r.HasSession() {
		if reqOrgID == "" {
			if v, ok := r.Session().Get(SessionActiveOrgKey).(string); ok {
				reqOrgID = strings.TrimSpace(v)
			}
		}
		if reqWSID == "" {
			if v, ok := r.Session().Get(SessionActiveWorkspaceKey).(string); ok {
				reqWSID = strings.TrimSpace(v)
			}
		}
	}
	reqID := tenancy.RequestIDFromContext(r)

	tc, err := m.Resolve(r).ResolveTenantContext(r, user.ID, reqOrgID, reqWSID, reqID)
	if err != nil {
		return MapDomainError(r, err)
	}
	tc.UserLocale = tenancy.ResolveLocale(user.Locale)

	ctx := tenancy.WithTenant(r, tc)
	return next(r.WithContext(ctx))
}

// IdempotencyMiddleware enforces Idempotency-Key deduplication on mutating /api/v1 endpoints
// scoped by (organization_id, endpoint, idempotency_key) with 24h TTL (SSOT: ARCHITECTURE.md §8.5).
type IdempotencyMiddleware struct {
	Repo func(r *web.Request) domgov.IdempotencyRepository
}

var _ web.Middleware = IdempotencyMiddleware{}

func (m IdempotencyMiddleware) Handle(r *web.Request, next web.Next) *web.Response {
	switch r.Method {
	case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
	default:
		return next(r)
	}

	key := strings.TrimSpace(r.Header.Get(HeaderIdempotencyKey))
	if key == "" {
		return next(r)
	}

	tc, err := tenancy.FromContext(r)
	if err != nil {
		return next(r)
	}

	body, err := r.PeekBody(1 << 20)
	if err != nil {
		return FailKey(r, http.StatusBadRequest, CodeInvalidParam, "api.invalid_body", nil)
	}
	sum := sha256.Sum256(body)
	reqHash := hex.EncodeToString(sum[:])
	endpoint := r.Method + " " + r.URL.Path

	repo := m.Repo(r)
	now := time.Now().UTC()
	if existing, ok, err := repo.Find(r, tc.OrganizationID, endpoint, key); err == nil && ok && existing.ExpiresAt.After(now) {
		if existing.RequestHash != reqHash {
			return FailKey(r, http.StatusConflict, CodeIdempotencyConflict, "api.idempotency_key_conflict", nil)
		}
		res := &web.Response{
			Status: existing.StatusCode,
			Header: http.Header{
				"Content-Type":         {"application/json"},
				"Idempotency-Replayed": {"true"},
			},
			Body: []byte(existing.ResponseBody),
		}
		return res
	}

	res := next(r)
	if res != nil && res.Status < 500 && len(res.Body) > 0 {
		_ = repo.Save(r, domgov.IdempotencyRecord{
			OrganizationID: tc.OrganizationID,
			Endpoint:       endpoint,
			IdempotencyKey: key,
			RequestHash:    reqHash,
			StatusCode:     res.Status,
			ResponseBody:   string(res.Body),
			CreatedAt:      now,
			ExpiresAt:      now.Add(24 * time.Hour),
		})
	}
	return res
}
