package tenancy

import (
	"context"

	"mosaic/domain/shared"
)

type Role string

const (
	RoleOwner  Role = "owner"
	RoleAdmin  Role = "admin"
	RoleMember Role = "member"
	RoleViewer Role = "viewer"
)

// TenantContext carries trusted multi-tenant identity built exclusively by server middleware
// or verified Worker context restoration (SSOT: ARCHITECTURE.md §6.1).
type TenantContext struct {
	OrganizationID string
	WorkspaceID    string
	UserID         string
	UserLocale     string
	Role           Role
	RequestID      string
}

type (
	tenantKey    struct{}
	requestIDKey struct{}
)

func WithTenant(ctx context.Context, tc TenantContext) context.Context {
	return context.WithValue(ctx, tenantKey{}, tc)
}

func FromContext(ctx context.Context) (TenantContext, error) {
	tc, ok := ctx.Value(tenantKey{}).(TenantContext)
	if !ok || tc.OrganizationID == "" {
		return TenantContext{}, shared.ErrUnauthorized
	}
	return tc, nil
}

func WithRequestID(ctx context.Context, reqID string) context.Context {
	return context.WithValue(ctx, requestIDKey{}, reqID)
}

func RequestIDFromContext(ctx context.Context) string {
	if id, ok := ctx.Value(requestIDKey{}).(string); ok {
		return id
	}
	if tc, ok := ctx.Value(tenantKey{}).(TenantContext); ok && tc.RequestID != "" {
		return tc.RequestID
	}
	return ""
}
