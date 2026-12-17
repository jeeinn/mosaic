package mission

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"time"
	"unicode/utf8"

	domgov "mosaic/domain/governance"
	dommsn "mosaic/domain/mission"
	"mosaic/domain/shared"
	"mosaic/domain/tenancy"
)

type ArtifactDetail struct {
	Artifact dommsn.Artifact `json:"artifact"`
	Content  string          `json:"content"`
}

func (s *Service) appendEvidenceNode(
	ctx context.Context,
	tc tenancy.TenantContext,
	runID string,
	recType domgov.EvidenceRecordType,
	recordID string,
	canonicalJSON []byte,
	payloadHash string,
	ts time.Time,
) error {
	latest, hasLatest, err := s.evidence.LatestEvidence(ctx, tc, runID)
	if err != nil {
		return err
	}
	seq := 0
	prevHash := shared.GenesisPrevHash
	if hasLatest {
		seq = latest.Seq + 1
		prevHash = latest.ChainHash
	}
	entry := domgov.EvidenceEntry{
		ID:             shared.NewID(shared.PrefixEvidence),
		OrganizationID: tc.OrganizationID,
		MissionRunID:   runID,
		Seq:            seq,
		RecordType:     recType,
		RecordID:       recordID,
		PayloadJSON:    string(canonicalJSON),
		PayloadHash:    payloadHash,
		PrevChainHash:  prevHash,
		ChainHash:      shared.ChainHash(prevHash, payloadHash),
		CreatedAt:      ts,
	}
	return s.evidence.AppendEvidence(ctx, tc, entry)
}

// VerifyRunIntegrity independently recomputes every evidence_ledger SHA-256 hash, chain link,
// RunSnapshot root hash, and every Artifact file's live content SHA-256 on disk
// (SSOT: DOMAIN-MODEL.md §6, ARCHITECTURE.md §7.2, AC-07, AC-11).
func (s *Service) VerifyRunIntegrity(ctx context.Context, tc tenancy.TenantContext, runID string) (domgov.RunIntegrityReport, error) {
	if !tc.Role.CanRead() {
		return domgov.RunIntegrityReport{}, shared.ErrForbidden
	}
	// Ensure run belongs to caller's organization.
	// Artifact evidence is appended in FinalizeRun, so a still-open team run
	// can have the file on disk before that ledger node exists.
	run, err := s.missions.FindRun(ctx, tc, runID)
	if err != nil {
		return domgov.RunIntegrityReport{}, err
	}
	sealDeferred := run.Status == dommsn.RunRunning || run.Status == dommsn.RunWaitingApproval || run.Status == dommsn.RunPaused

	report := domgov.RunIntegrityReport{
		MissionRunID: runID,
		Issues:       []string{},
	}

	entries, err := s.evidence.ListEvidenceByRun(ctx, tc, runID)
	if err != nil {
		return domgov.RunIntegrityReport{}, err
	}
	if len(entries) == 0 {
		arts, artErr := s.artifacts.ListByRun(ctx, tc, runID)
		if artErr != nil {
			return domgov.RunIntegrityReport{}, artErr
		}
		for _, art := range arts {
			report.CheckedArtifacts++
			rc, err := s.storage.Get(ctx, art.StoragePath)
			if err != nil {
				report.Issues = append(report.Issues, fmt.Sprintf("artifact %s missing from storage: %v", art.ID, err))
				continue
			}
			h := sha256.New()
			_, copyErr := io.Copy(h, rc)
			_ = rc.Close()
			if copyErr != nil {
				report.Issues = append(report.Issues, fmt.Sprintf("artifact %s read error: %v", art.ID, copyErr))
				continue
			}
			liveSHA := hex.EncodeToString(h.Sum(nil))
			if liveSHA != art.ContentSHA256 {
				report.Issues = append(report.Issues, fmt.Sprintf("artifact %s file tampered: disk=%s db=%s", art.ID, liveSHA, art.ContentSHA256))
			}
		}
		report.Verified = len(report.Issues) == 0
		return report, nil
	}
	snap, err := s.evidence.FindRunSnapshot(ctx, tc, runID)
	if err != nil {
		report.Issues = append(report.Issues, fmt.Sprintf("missing run_snapshot: %v", err))
		return report, nil
	}
	report.ConfigSnapshotHash = snap.ConfigSnapshotHash

	prevHash := shared.GenesisPrevHash
	ledgerArtifactHashes := map[string]string{}

	for idx, entry := range entries {
		if entry.Seq != idx {
			report.Issues = append(report.Issues, fmt.Sprintf("evidence seq gap at index %d: got seq=%d", idx, entry.Seq))
		}
		if entry.PrevChainHash != prevHash {
			report.Issues = append(report.Issues, fmt.Sprintf("broken prev_chain_hash at seq=%d", entry.Seq))
		}

		// Recompute payload_hash from stored payload_json normalized via CanonicalJSON
		var rawObj any
		if err := json.Unmarshal([]byte(entry.PayloadJSON), &rawObj); err != nil {
			report.Issues = append(report.Issues, fmt.Sprintf("invalid payload_json at seq=%d: %v", entry.Seq, err))
		} else {
			recomputedPayloadHash, _, err := shared.PayloadHash(rawObj)
			if err != nil || recomputedPayloadHash != entry.PayloadHash {
				report.Issues = append(report.Issues, fmt.Sprintf("payload_hash mismatch at seq=%d", entry.Seq))
			}
		}

		expectedChain := shared.ChainHash(entry.PrevChainHash, entry.PayloadHash)
		if expectedChain != entry.ChainHash {
			report.Issues = append(report.Issues, fmt.Sprintf("chain_hash mismatch at seq=%d", entry.Seq))
		}

		if idx == 0 {
			// Compare the stored hashes. Payloads written before schema_version 1 omit
			// that field (version 0) and are not rewritten.
			if entry.RecordType != domgov.EvidenceConfigSnapshot || entry.PayloadHash != snap.ConfigSnapshotHash {
				report.Issues = append(report.Issues, "genesis evidence entry does not match run_snapshot.config_snapshot_hash")
			}
		}
		if entry.RecordType == domgov.EvidenceArtifactCreated {
			var artPayload struct {
				ArtifactID    string `json:"artifact_id"`
				ContentSHA256 string `json:"content_sha256"`
			}
			if err := json.Unmarshal([]byte(entry.PayloadJSON), &artPayload); err == nil && artPayload.ArtifactID != "" {
				ledgerArtifactHashes[artPayload.ArtifactID] = artPayload.ContentSHA256
			}
		}

		prevHash = entry.ChainHash
		report.HeadChainHash = entry.ChainHash
		report.CheckedEntries++
	}

	// Verify live SHA-256 of every Artifact file on disk against both DB metadata and evidence_ledger
	arts, err := s.artifacts.ListByRun(ctx, tc, runID)
	if err != nil {
		return domgov.RunIntegrityReport{}, err
	}
	for _, art := range arts {
		report.CheckedArtifacts++
		rc, err := s.storage.Get(ctx, art.StoragePath)
		if err != nil {
			report.Issues = append(report.Issues, fmt.Sprintf("artifact %s missing from storage: %v", art.ID, err))
			continue
		}
		h := sha256.New()
		_, copyErr := io.Copy(h, rc)
		_ = rc.Close()
		if copyErr != nil {
			report.Issues = append(report.Issues, fmt.Sprintf("artifact %s read error: %v", art.ID, copyErr))
			continue
		}
		liveSHA := hex.EncodeToString(h.Sum(nil))
		if liveSHA != art.ContentSHA256 {
			report.Issues = append(report.Issues, fmt.Sprintf("artifact %s file tampered: disk=%s db=%s", art.ID, liveSHA, art.ContentSHA256))
		}
		if ledgerSHA, ok := ledgerArtifactHashes[art.ID]; !ok {
			if !sealDeferred {
				report.Issues = append(report.Issues, fmt.Sprintf("artifact %s missing from evidence_ledger", art.ID))
			}
		} else if ledgerSHA != liveSHA {
			report.Issues = append(report.Issues, fmt.Sprintf("artifact %s ledger hash mismatch: disk=%s ledger=%s", art.ID, liveSHA, ledgerSHA))
		}
	}

	report.Verified = len(report.Issues) == 0
	return report, nil
}

func (s *Service) ListArtifacts(ctx context.Context, tc tenancy.TenantContext, projectID, query string, limit int) ([]dommsn.Artifact, error) {
	if !tc.Role.CanRead() {
		return nil, shared.ErrForbidden
	}
	return s.artifacts.ListByOrg(ctx, tc, projectID, query, limit)
}

// GetArtifactDetail returns tenant-verified artifact metadata + UTF-8 preview and logs artifact_view(view) to events.
func (s *Service) GetArtifactDetail(ctx context.Context, tc tenancy.TenantContext, artifactID string) (ArtifactDetail, error) {
	if !tc.Role.CanRead() {
		return ArtifactDetail{}, shared.ErrForbidden
	}
	art, err := s.artifacts.FindByID(ctx, tc, artifactID)
	if err != nil {
		return ArtifactDetail{}, err
	}
	rc, err := s.storage.Get(ctx, art.StoragePath)
	if err != nil {
		return ArtifactDetail{}, err
	}
	defer rc.Close()

	data, err := io.ReadAll(io.LimitReader(rc, 512*1024))
	if err != nil {
		return ArtifactDetail{}, err
	}

	_, _ = s.gov.RecordEvent(ctx, tc, "artifact_view", map[string]any{
		"artifact_id":   art.ID,
		"artifact_type": art.ArtifactType,
		"action":        "view",
	})

	return ArtifactDetail{
		Artifact: art,
		Content:  string(data),
	}, nil
}

// SaveArtifactAsDocument copies the artifact's current UTF-8 bytes into a new project document (AC-19).
// Creating the document writes document_versions version 1 (V1.8) and does not touch run snapshots.
func (s *Service) SaveArtifactAsDocument(ctx context.Context, tc tenancy.TenantContext, artifactID string) (dommsn.Document, error) {
	if !tc.Role.CanWriteResources() {
		return dommsn.Document{}, shared.ErrForbidden
	}
	art, err := s.artifacts.FindByID(ctx, tc, artifactID)
	if err != nil {
		return dommsn.Document{}, err
	}
	if strings.TrimSpace(art.ProjectID) == "" {
		return dommsn.Document{}, shared.NewMessageError(shared.ErrInvalidArgument, "error.artifact_no_project")
	}
	rc, err := s.storage.Get(ctx, art.StoragePath)
	if err != nil {
		return dommsn.Document{}, err
	}
	defer rc.Close()
	data, err := io.ReadAll(io.LimitReader(rc, 256*1024+1))
	if err != nil {
		return dommsn.Document{}, err
	}
	if len(data) == 0 {
		return dommsn.Document{}, shared.NewMessageError(shared.ErrInvalidArgument, "error.artifact_empty")
	}
	if len(data) > 256*1024 {
		return dommsn.Document{}, shared.NewMessageError(shared.ErrInvalidArgument, "error.artifact_too_large", len(data), 256*1024)
	}
	if !utf8.Valid(data) {
		return dommsn.Document{}, shared.NewMessageError(shared.ErrInvalidArgument, "error.artifact_not_utf8")
	}
	title := strings.TrimSpace(art.Name)
	if title == "" {
		title = "交付物"
	}
	doc, err := s.CreateDocument(ctx, tc, art.ProjectID, title, string(data))
	if err != nil {
		return dommsn.Document{}, err
	}
	_, _ = s.gov.RecordEvent(ctx, tc, "artifact_view", map[string]any{
		"artifact_id": art.ID,
		"action":      "save_as_document",
		"document_id": doc.ID,
	})
	return doc, nil
}

// OpenArtifactDownload authorizes tenant access, records artifact_view(download) to events, and returns the content stream.
func (s *Service) OpenArtifactDownload(ctx context.Context, tc tenancy.TenantContext, artifactID string) (dommsn.Artifact, io.ReadCloser, error) {
	if !tc.Role.CanRead() {
		return dommsn.Artifact{}, nil, shared.ErrForbidden
	}
	art, err := s.artifacts.FindByID(ctx, tc, artifactID)
	if err != nil {
		return dommsn.Artifact{}, nil, err
	}
	rc, err := s.storage.Get(ctx, art.StoragePath)
	if err != nil {
		return dommsn.Artifact{}, nil, err
	}

	_, _ = s.gov.RecordEvent(ctx, tc, "artifact_view", map[string]any{
		"artifact_id":   art.ID,
		"artifact_type": art.ArtifactType,
		"action":        "download",
	})

	return art, rc, nil
}
