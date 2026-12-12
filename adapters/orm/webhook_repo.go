package orm

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"go.laravel.com/db"

	"mosaic/domain/governance"
	"mosaic/domain/shared"
	"mosaic/domain/tenancy"
)

type WebhookRepository struct{}

var _ governance.WebhookRepository = WebhookRepository{}

type webhookRow struct {
	ID             string    `db:"id"`
	OrganizationID string    `db:"organization_id"`
	URL            string    `db:"url"`
	SecretID       string    `db:"secret_id"`
	EventsJSON     string    `db:"events_json"`
	Status         string    `db:"status"`
	CreatedAt      time.Time `db:"created_at"`
	UpdatedAt      time.Time `db:"updated_at"`
}

func (r webhookRow) toDomain() governance.WebhookEndpoint {
	return governance.WebhookEndpoint{
		ID:             r.ID,
		OrganizationID: r.OrganizationID,
		URL:            r.URL,
		SecretID:       r.SecretID,
		EventsJSON:     r.EventsJSON,
		Status:         governance.WebhookStatus(r.Status),
		CreatedAt:      r.CreatedAt.UTC(),
		UpdatedAt:      r.UpdatedAt.UTC(),
	}
}

func (WebhookRepository) Create(ctx context.Context, tc tenancy.TenantContext, ep governance.WebhookEndpoint) error {
	if ep.OrganizationID != tc.OrganizationID {
		return shared.ErrCrossTenantAccess
	}
	_, err := db.Exec(ctx,
		`INSERT INTO webhook_endpoints (id, organization_id, url, secret_id, events_json, status, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		ep.ID, tc.OrganizationID, ep.URL, ep.SecretID, ep.EventsJSON, string(ep.Status), ep.CreatedAt.UTC(), ep.UpdatedAt.UTC())
	if err != nil && db.FailureOf(err) == db.ForeignKeyViolation {
		return shared.ErrCrossTenantAccess
	}
	return err
}

func (WebhookRepository) List(ctx context.Context, tc tenancy.TenantContext) ([]governance.WebhookEndpoint, error) {
	rows, err := db.Select[webhookRow](ctx,
		`SELECT id, organization_id, url, secret_id, events_json, status, created_at, updated_at
		 FROM webhook_endpoints WHERE organization_id = ? ORDER BY id ASC`, tc.OrganizationID)
	if err != nil {
		return nil, err
	}
	out := make([]governance.WebhookEndpoint, 0, len(rows))
	for _, r := range rows {
		out = append(out, r.toDomain())
	}
	return out, nil
}

func (WebhookRepository) FindByID(ctx context.Context, tc tenancy.TenantContext, id string) (governance.WebhookEndpoint, error) {
	row, err := db.SelectOne[webhookRow](ctx,
		`SELECT id, organization_id, url, secret_id, events_json, status, created_at, updated_at
		 FROM webhook_endpoints WHERE organization_id = ? AND id = ?`, tc.OrganizationID, id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) || isNotFound(err) {
			return governance.WebhookEndpoint{}, shared.ErrNotFound
		}
		return governance.WebhookEndpoint{}, err
	}
	return row.toDomain(), nil
}

func (WebhookRepository) Delete(ctx context.Context, tc tenancy.TenantContext, id string) error {
	res, err := db.Exec(ctx,
		`DELETE FROM webhook_endpoints WHERE organization_id = ? AND id = ?`, tc.OrganizationID, id)
	if err != nil {
		return err
	}
	aff, _ := res.RowsAffected()
	if aff == 0 {
		return shared.ErrNotFound
	}
	return nil
}
