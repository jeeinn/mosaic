package governance

import (
	"context"
	"time"

	"mosaic/domain/tenancy"
)

type WebhookStatus string

const (
	WebhookStatusActive   WebhookStatus = "active"
	WebhookStatusDisabled WebhookStatus = "disabled"
)

// WebhookEndpoint is org-scoped outbound notification config (V1.3-T4).
// Signing secrets live in Secret (provider_type=webhook); never serialize ciphertext.
type WebhookEndpoint struct {
	ID             string
	OrganizationID string
	URL            string
	SecretID       string
	EventsJSON     string
	Status         WebhookStatus
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

// WebhookEndpointDTO is the whitelist response (no signing secret plaintext).
type WebhookEndpointDTO struct {
	ID             string        `json:"id"`
	URL            string        `json:"url"`
	SecretID       string        `json:"secret_id"`
	Events         []string      `json:"events"`
	Status         WebhookStatus `json:"status"`
	CreatedAt      string        `json:"created_at"`
	UpdatedAt      string        `json:"updated_at"`
}

type WebhookRepository interface {
	Create(ctx context.Context, tc tenancy.TenantContext, ep WebhookEndpoint) error
	List(ctx context.Context, tc tenancy.TenantContext) ([]WebhookEndpoint, error)
	FindByID(ctx context.Context, tc tenancy.TenantContext, id string) (WebhookEndpoint, error)
	Delete(ctx context.Context, tc tenancy.TenantContext, id string) error
}
