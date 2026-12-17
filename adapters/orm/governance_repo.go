package orm

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"go.laravel.com/db"

	"mosaic/domain/governance"
	"mosaic/domain/shared"
	"mosaic/domain/tenancy"
)

// --- SecretRepository ---

type SecretRepository struct{}

var _ governance.SecretRepository = SecretRepository{}

type secretRow struct {
	ID              string    `db:"id"`
	OrganizationID  string    `db:"organization_id"`
	Name            string    `db:"name"`
	Scope           string    `db:"scope"`
	ProviderType    string    `db:"provider_type"`
	CiphertextB64   string    `db:"ciphertext_b64"`
	NonceB64        string    `db:"nonce_b64"`
	KeyVersion      int64     `db:"key_version"`
	MaskedPreview   string    `db:"masked_preview"`
	Status          string    `db:"status"`
	CreatedByUserID string    `db:"created_by_user_id"`
	CreatedAt       time.Time `db:"created_at"`
	UpdatedAt       time.Time `db:"updated_at"`
}

func (r secretRow) toDomain() governance.Secret {
	return governance.Secret{
		ID:              r.ID,
		OrganizationID:  r.OrganizationID,
		Name:            r.Name,
		Scope:           r.Scope,
		ProviderType:    r.ProviderType,
		CiphertextB64:   r.CiphertextB64,
		NonceB64:        r.NonceB64,
		KeyVersion:      int(r.KeyVersion),
		MaskedPreview:   r.MaskedPreview,
		Status:          governance.SecretStatus(r.Status),
		CreatedByUserID: r.CreatedByUserID,
		CreatedAt:       r.CreatedAt.UTC(),
		UpdatedAt:       r.UpdatedAt.UTC(),
	}
}

func (SecretRepository) Create(ctx context.Context, tc tenancy.TenantContext, s governance.Secret) error {
	if s.OrganizationID != tc.OrganizationID {
		return shared.ErrCrossTenantAccess
	}
	_, err := db.Exec(ctx,
		`INSERT INTO secrets (id, organization_id, name, scope, provider_type, ciphertext_b64, nonce_b64, key_version, masked_preview, status, created_by_user_id, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		s.ID, tc.OrganizationID, s.Name, s.Scope, s.ProviderType, s.CiphertextB64, s.NonceB64, s.KeyVersion, s.MaskedPreview, string(s.Status), s.CreatedByUserID, formatUTC(s.CreatedAt), formatUTC(s.UpdatedAt))
	if err != nil && db.FailureOf(err) == db.UniqueViolation {
		return fmt.Errorf("%w: secret name already exists in organization", shared.ErrInvalidArgument)
	}
	return err
}

func (SecretRepository) Update(ctx context.Context, tc tenancy.TenantContext, s governance.Secret) error {
	if s.OrganizationID != tc.OrganizationID {
		return shared.ErrCrossTenantAccess
	}
	res, err := db.Exec(ctx,
		`UPDATE secrets
		 SET name = ?, provider_type = ?, ciphertext_b64 = ?, nonce_b64 = ?, key_version = ?, masked_preview = ?, updated_at = ?
		 WHERE organization_id = ? AND id = ?`,
		s.Name, s.ProviderType, s.CiphertextB64, s.NonceB64, s.KeyVersion, s.MaskedPreview, formatUTC(s.UpdatedAt), tc.OrganizationID, s.ID)
	if err != nil {
		if db.FailureOf(err) == db.UniqueViolation {
			return fmt.Errorf("%w: secret name already exists in organization", shared.ErrInvalidArgument)
		}
		return err
	}
	aff, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if aff == 0 {
		return shared.ErrNotFound
	}
	return nil
}

func (SecretRepository) Delete(ctx context.Context, tc tenancy.TenantContext, secretID string) error {
	res, err := db.Exec(ctx, `DELETE FROM secrets WHERE organization_id = ? AND id = ?`, tc.OrganizationID, secretID)
	if err != nil {
		if db.FailureOf(err) == db.ForeignKeyViolation {
			return shared.NewMessageError(shared.ErrInvalidArgument, "error.secret_in_use")
		}
		return err
	}
	aff, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if aff == 0 {
		return shared.ErrNotFound
	}
	return nil
}

func (SecretRepository) List(ctx context.Context, tc tenancy.TenantContext) ([]governance.Secret, error) {
	rows, err := db.Select[secretRow](ctx,
		`SELECT id, organization_id, name, scope, provider_type, ciphertext_b64, nonce_b64, key_version, masked_preview, status, created_by_user_id, created_at, updated_at
		 FROM secrets WHERE organization_id = ? ORDER BY id DESC`, tc.OrganizationID)
	if err != nil {
		return nil, err
	}
	out := make([]governance.Secret, 0, len(rows))
	for _, r := range rows {
		out = append(out, r.toDomain())
	}
	return out, nil
}

func (SecretRepository) FindByID(ctx context.Context, tc tenancy.TenantContext, secretID string) (governance.Secret, error) {
	row, err := db.SelectOne[secretRow](ctx,
		`SELECT id, organization_id, name, scope, provider_type, ciphertext_b64, nonce_b64, key_version, masked_preview, status, created_by_user_id, created_at, updated_at
		 FROM secrets WHERE organization_id = ? AND id = ?`, tc.OrganizationID, secretID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) || isNotFound(err) {
			return governance.Secret{}, shared.ErrNotFound
		}
		return governance.Secret{}, err
	}
	return row.toDomain(), nil
}

func (SecretRepository) Revoke(ctx context.Context, tc tenancy.TenantContext, secretID string, updatedAt time.Time) error {
	res, err := db.Exec(ctx,
		`UPDATE secrets SET status = ?, updated_at = ? WHERE organization_id = ? AND id = ?`,
		string(governance.SecretStatusRevoked), formatUTC(updatedAt), tc.OrganizationID, secretID)
	if err != nil {
		return err
	}
	aff, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if aff == 0 {
		return shared.ErrNotFound
	}
	return nil
}

// --- EventRepository ---

type EventRepository struct{}

var _ governance.EventRepository = EventRepository{}

type eventRow struct {
	ID             string    `db:"id"`
	OrganizationID string    `db:"organization_id"`
	EventType      string    `db:"event_type"`
	ActorUserID    string    `db:"actor_user_id"`
	RequestID      string    `db:"request_id"`
	PayloadJSON    string    `db:"payload_json"`
	OccurredAt     time.Time `db:"occurred_at"`
}

func (EventRepository) Append(ctx context.Context, evt governance.Event) error {
	_, err := db.Exec(ctx,
		`INSERT INTO events (id, organization_id, event_type, actor_user_id, request_id, payload_json, occurred_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?)`,
		evt.ID, evt.OrganizationID, evt.EventType, evt.ActorUserID, evt.RequestID, evt.PayloadJSON, formatUTC(evt.OccurredAt))
	return err
}

func (EventRepository) List(ctx context.Context, tc tenancy.TenantContext, eventType string, cursor string, limit int) ([]governance.Event, string, bool, error) {
	fetch := limit + 1
	var (
		rows []eventRow
		err  error
	)
	switch {
	case eventType != "" && cursor != "":
		rows, err = db.Select[eventRow](ctx,
			`SELECT id, organization_id, event_type, actor_user_id, request_id, payload_json, occurred_at
			 FROM events WHERE organization_id = ? AND event_type = ? AND id < ? ORDER BY id DESC LIMIT ?`,
			tc.OrganizationID, eventType, cursor, fetch)
	case eventType != "":
		rows, err = db.Select[eventRow](ctx,
			`SELECT id, organization_id, event_type, actor_user_id, request_id, payload_json, occurred_at
			 FROM events WHERE organization_id = ? AND event_type = ? ORDER BY id DESC LIMIT ?`,
			tc.OrganizationID, eventType, fetch)
	case cursor != "":
		rows, err = db.Select[eventRow](ctx,
			`SELECT id, organization_id, event_type, actor_user_id, request_id, payload_json, occurred_at
			 FROM events WHERE organization_id = ? AND id < ? ORDER BY id DESC LIMIT ?`,
			tc.OrganizationID, cursor, fetch)
	default:
		rows, err = db.Select[eventRow](ctx,
			`SELECT id, organization_id, event_type, actor_user_id, request_id, payload_json, occurred_at
			 FROM events WHERE organization_id = ? ORDER BY id DESC LIMIT ?`,
			tc.OrganizationID, fetch)
	}
	if err != nil {
		return nil, "", false, err
	}

	hasMore := len(rows) > limit
	if hasMore {
		rows = rows[:limit]
	}
	out := make([]governance.Event, 0, len(rows))
	for _, r := range rows {
		out = append(out, governance.Event{
			ID:             r.ID,
			OrganizationID: r.OrganizationID,
			EventType:      r.EventType,
			ActorUserID:    r.ActorUserID,
			RequestID:      r.RequestID,
			PayloadJSON:    r.PayloadJSON,
			OccurredAt:     r.OccurredAt.UTC(),
		})
	}
	nextCursor := ""
	if hasMore && len(out) > 0 {
		nextCursor = out[len(out)-1].ID
	}
	return out, nextCursor, hasMore, nil
}

// --- AuditLogRepository ---

type AuditLogRepository struct{}

var _ governance.AuditLogRepository = AuditLogRepository{}

type auditRow struct {
	ID             string    `db:"id"`
	OrganizationID string    `db:"organization_id"`
	ActorUserID    string    `db:"actor_user_id"`
	Action         string    `db:"action"`
	TargetType     string    `db:"target_type"`
	TargetID       string    `db:"target_id"`
	Result         string    `db:"result"`
	RequestID      string    `db:"request_id"`
	PayloadJSON    string    `db:"payload_json"`
	PayloadHash    string    `db:"payload_hash"`
	CreatedAt      time.Time `db:"created_at"`
}

func (AuditLogRepository) Append(ctx context.Context, e governance.AuditLog) error {
	_, err := db.Exec(ctx,
		`INSERT INTO audit_logs (id, organization_id, actor_user_id, action, target_type, target_id, result, request_id, payload_json, payload_hash, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		e.ID, e.OrganizationID, e.ActorUserID, e.Action, e.TargetType, e.TargetID, e.Result, e.RequestID, e.PayloadJSON, e.PayloadHash, formatUTC(e.CreatedAt))
	return err
}

func (AuditLogRepository) List(ctx context.Context, tc tenancy.TenantContext, cursor string, limit int) ([]governance.AuditLog, string, bool, error) {
	fetch := limit + 1
	var (
		rows []auditRow
		err  error
	)
	if cursor != "" {
		rows, err = db.Select[auditRow](ctx,
			`SELECT id, organization_id, actor_user_id, action, target_type, target_id, result, request_id, payload_json, payload_hash, created_at
			 FROM audit_logs WHERE organization_id = ? AND id < ? ORDER BY id DESC LIMIT ?`,
			tc.OrganizationID, cursor, fetch)
	} else {
		rows, err = db.Select[auditRow](ctx,
			`SELECT id, organization_id, actor_user_id, action, target_type, target_id, result, request_id, payload_json, payload_hash, created_at
			 FROM audit_logs WHERE organization_id = ? ORDER BY id DESC LIMIT ?`,
			tc.OrganizationID, fetch)
	}
	if err != nil {
		return nil, "", false, err
	}

	hasMore := len(rows) > limit
	if hasMore {
		rows = rows[:limit]
	}
	out := make([]governance.AuditLog, 0, len(rows))
	for _, r := range rows {
		out = append(out, governance.AuditLog{
			ID:             r.ID,
			OrganizationID: r.OrganizationID,
			ActorUserID:    r.ActorUserID,
			Action:         r.Action,
			TargetType:     r.TargetType,
			TargetID:       r.TargetID,
			Result:         r.Result,
			RequestID:      r.RequestID,
			PayloadJSON:    r.PayloadJSON,
			PayloadHash:    r.PayloadHash,
			CreatedAt:      r.CreatedAt.UTC(),
		})
	}
	nextCursor := ""
	if hasMore && len(out) > 0 {
		nextCursor = out[len(out)-1].ID
	}
	return out, nextCursor, hasMore, nil
}

// --- IdempotencyRepository ---

type IdempotencyRepository struct{}

var _ governance.IdempotencyRepository = IdempotencyRepository{}

type idemRow struct {
	OrganizationID string    `db:"organization_id"`
	Endpoint       string    `db:"endpoint"`
	IdempotencyKey string    `db:"idempotency_key"`
	RequestHash    string    `db:"request_hash"`
	StatusCode     int64     `db:"status_code"`
	ResponseBody   string    `db:"response_body"`
	CreatedAt      time.Time `db:"created_at"`
	ExpiresAt      time.Time `db:"expires_at"`
}

func (IdempotencyRepository) Find(ctx context.Context, orgID, endpoint, key string) (governance.IdempotencyRecord, bool, error) {
	row, err := db.SelectOne[idemRow](ctx,
		`SELECT organization_id, endpoint, idempotency_key, request_hash, status_code, response_body, created_at, expires_at
		 FROM idempotency_records WHERE organization_id = ? AND endpoint = ? AND idempotency_key = ?`,
		orgID, endpoint, key)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) || isNotFound(err) {
			return governance.IdempotencyRecord{}, false, nil
		}
		return governance.IdempotencyRecord{}, false, err
	}
	return governance.IdempotencyRecord{
		OrganizationID: row.OrganizationID,
		Endpoint:       row.Endpoint,
		IdempotencyKey: row.IdempotencyKey,
		RequestHash:    row.RequestHash,
		StatusCode:     int(row.StatusCode),
		ResponseBody:   row.ResponseBody,
		CreatedAt:      row.CreatedAt.UTC(),
		ExpiresAt:      row.ExpiresAt.UTC(),
	}, true, nil
}

func (IdempotencyRepository) Save(ctx context.Context, rec governance.IdempotencyRecord) error {
	_, err := db.Exec(ctx,
		`INSERT INTO idempotency_records (organization_id, endpoint, idempotency_key, request_hash, status_code, response_body, created_at, expires_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		rec.OrganizationID, rec.Endpoint, rec.IdempotencyKey, rec.RequestHash, rec.StatusCode, rec.ResponseBody, formatUTC(rec.CreatedAt), formatUTC(rec.ExpiresAt))
	return err
}
