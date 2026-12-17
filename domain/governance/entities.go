package governance

import (
	"context"
	"time"

	"mosaic/domain/tenancy"
)

type SecretStatus string

const (
	SecretStatusActive  SecretStatus = "active"
	SecretStatusRevoked SecretStatus = "revoked"
)

// Secret is the internal storage entity. NEVER serialize directly into HTTP/Inertia responses!
type Secret struct {
	ID              string
	OrganizationID  string
	Name            string
	Scope           string
	ProviderType    string
	CiphertextB64   string
	NonceB64        string
	KeyVersion      int
	MaskedPreview   string
	Status          SecretStatus
	CreatedByUserID string
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

// SecretSummaryDTO is the ONLY permitted outward representation of a Secret
// (SSOT: DOMAIN-MODEL.md §4.4, AC-14).
type SecretSummaryDTO struct {
	SecretID      string       `json:"secret_id"`
	Name          string       `json:"name"`
	Scope         string       `json:"scope"`
	ProviderType  string       `json:"provider_type"`
	MaskedPreview string       `json:"masked_preview"`
	Status        SecretStatus `json:"status"`
	CreatedAt     string       `json:"created_at"`
	UpdatedAt     string       `json:"updated_at"`
}

func (s Secret) ToSummaryDTO() SecretSummaryDTO {
	return SecretSummaryDTO{
		SecretID:      s.ID,
		Name:          s.Name,
		Scope:         s.Scope,
		ProviderType:  s.ProviderType,
		MaskedPreview: s.MaskedPreview,
		Status:        s.Status,
		CreatedAt:     s.CreatedAt.UTC().Format("2006-01-02T15:04:05.000Z"),
		UpdatedAt:     s.UpdatedAt.UTC().Format("2006-01-02T15:04:05.000Z"),
	}
}

// MaskSecret applies fixed masking rules (first 3 + *** + last 4; shorter than 10 -> ***).
func MaskSecret(plain string) string {
	r := []rune(plain)
	if len(r) < 10 {
		return "***"
	}
	return string(r[:3]) + "***" + string(r[len(r)-4:])
}

type Event struct {
	ID             string    `json:"id"`
	OrganizationID string    `json:"organization_id"`
	EventType      string    `json:"event_type"`
	ActorUserID    string    `json:"actor_user_id,omitempty"`
	RequestID      string    `json:"request_id"`
	PayloadJSON    string    `json:"payload_json"`
	OccurredAt     time.Time `json:"occurred_at"`
}

// AuditLog is strictly Append-Only and protected by database triggers (DOMAIN-MODEL.md §4.2 & §6.3).
type AuditLog struct {
	ID             string    `json:"id"`
	OrganizationID string    `json:"organization_id"`
	ActorUserID    string    `json:"actor_user_id,omitempty"`
	Action         string    `json:"action"`
	TargetType     string    `json:"target_type"`
	TargetID       string    `json:"target_id"`
	Result         string    `json:"result"`
	RequestID      string    `json:"request_id"`
	PayloadJSON    string    `json:"payload_json"`
	PayloadHash    string    `json:"payload_hash"`
	CreatedAt      time.Time `json:"created_at"`
}

type IdempotencyRecord struct {
	OrganizationID string
	Endpoint       string
	IdempotencyKey string
	RequestHash    string
	StatusCode     int
	ResponseBody   string
	CreatedAt      time.Time
	ExpiresAt      time.Time
}

type SecretCipher interface {
	Encrypt(plaintext string) (ciphertextB64 string, nonceB64 string, keyVersion int, err error)
	Decrypt(ciphertextB64 string, nonceB64 string, keyVersion int) (string, error)
}

type SecretRepository interface {
	Create(ctx context.Context, tc tenancy.TenantContext, secret Secret) error
	Update(ctx context.Context, tc tenancy.TenantContext, secret Secret) error
	Delete(ctx context.Context, tc tenancy.TenantContext, secretID string) error
	List(ctx context.Context, tc tenancy.TenantContext) ([]Secret, error)
	FindByID(ctx context.Context, tc tenancy.TenantContext, secretID string) (Secret, error)
	Revoke(ctx context.Context, tc tenancy.TenantContext, secretID string, updatedAt time.Time) error
}

type EventRepository interface {
	Append(ctx context.Context, evt Event) error
	List(ctx context.Context, tc tenancy.TenantContext, eventType string, cursor string, limit int) ([]Event, string, bool, error)
}

type AuditLogRepository interface {
	Append(ctx context.Context, entry AuditLog) error
	List(ctx context.Context, tc tenancy.TenantContext, cursor string, limit int) ([]AuditLog, string, bool, error)
}

type IdempotencyRepository interface {
	Find(ctx context.Context, orgID, endpoint, key string) (IdempotencyRecord, bool, error)
	Save(ctx context.Context, rec IdempotencyRecord) error
}
