package mission

import (
	"context"
	"time"

	"mosaic/domain/tenancy"
)

const (
	ContextSourceDocument = "document"
	ContextSourceArtifact = "artifact"
	ContextUsage          = "context"
	RelationDerivedFrom   = "derived_from"
)

type ContextRef struct {
	ID              string    `json:"id"`
	OrganizationID  string    `json:"organization_id"`
	MissionID       string    `json:"mission_id"`
	SourceType      string    `json:"source_type"`
	SourceID        string    `json:"source_id"`
	SourceHash      string    `json:"source_hash,omitempty"`
	Usage           string    `json:"usage"`
	Label           string    `json:"label,omitempty"`
	CreatedByUserID string    `json:"created_by_user_id"`
	CreatedAt       time.Time `json:"created_at"`
}

type DerivedFrom struct {
	ID              string `json:"id"`
	SourceMissionID string `json:"source_mission_id"`
	SourceTitle     string `json:"source_title,omitempty"`
}

type ResolvedSource struct {
	SourceType    string
	SourceID      string
	Label         string
	Content       string
	ContentSHA256 string
}

type ManifestDocument struct {
	ID            string `json:"id"`
	Title         string `json:"title"`
	Content       string `json:"content"`
	ContentSHA256 string `json:"content_sha256"`
}

type ManifestArtifact struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	ContentSHA256 string `json:"content_sha256"`
}

type ContextManifest struct {
	ID             string
	OrganizationID string
	MissionRunID   string
	ManifestJSON   string
	ManifestHash   string
	CreatedAt      time.Time
}

type ContextStore interface {
	HasRun(ctx context.Context, tc tenancy.TenantContext, missionID string) (bool, error)
	HasAnyRelation(ctx context.Context, tc tenancy.TenantContext, missionID string) (bool, error)
	HasDerivedChildren(ctx context.Context, tc tenancy.TenantContext, missionID string) (bool, error)
	ListRefs(ctx context.Context, tc tenancy.TenantContext, missionID string) ([]ContextRef, error)
	InsertRef(ctx context.Context, tc tenancy.TenantContext, ref ContextRef) error
	DeleteRef(ctx context.Context, tc tenancy.TenantContext, missionID, refID string) error
	Resolve(ctx context.Context, tc tenancy.TenantContext, projectID, sourceType, sourceID string) (ResolvedSource, error)
	InsertDerived(ctx context.Context, tc tenancy.TenantContext, id, sourceMissionID, targetMissionID, userID string, at time.Time) error
	DeleteDerived(ctx context.Context, tc tenancy.TenantContext, targetMissionID string) error
	FindDerived(ctx context.Context, tc tenancy.TenantContext, targetMissionID string) (DerivedFrom, bool, error)
	InsertManifest(ctx context.Context, tc tenancy.TenantContext, row ContextManifest) error
	FindManifest(ctx context.Context, tc tenancy.TenantContext, runID string) (ContextManifest, bool, error)
}
