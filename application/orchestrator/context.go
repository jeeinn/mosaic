package orchestrator

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	dommsn "mosaic/domain/mission"
	"mosaic/domain/shared"
	"mosaic/domain/tenancy"
)

const contextPromptLimit = 6000

func (s *Service) WithContextStore(store dommsn.ContextStore) {
	s.context = store
}

type MissionContextView struct {
	Refs               []dommsn.ContextRef `json:"refs"`
	DerivedFrom        *dommsn.DerivedFrom `json:"derived_from,omitempty"`
	HasDerivedChildren bool                `json:"has_derived_children"`
}

func (s *Service) missionHasRun(ctx context.Context, tc tenancy.TenantContext, missionID string) (bool, error) {
	if s.context == nil {
		return false, fmt.Errorf("%w: context store is not configured", shared.ErrInvalidArgument)
	}
	return s.context.HasRun(ctx, tc, missionID)
}

func (s *Service) requireDraft(ctx context.Context, tc tenancy.TenantContext, missionID string) (dommsn.Mission, error) {
	msn, err := s.missions.FindMission(ctx, tc, missionID)
	if err != nil {
		return dommsn.Mission{}, err
	}
	has, err := s.missionHasRun(ctx, tc, missionID)
	if err != nil {
		return dommsn.Mission{}, err
	}
	if has {
		return dommsn.Mission{}, fmt.Errorf("%w: context is frozen after a run exists", shared.ErrInvalidArgument)
	}
	return msn, nil
}

func (s *Service) AddContextRef(ctx context.Context, tc tenancy.TenantContext, missionID, sourceType, sourceID string) (dommsn.ContextRef, error) {
	if !tc.Role.CanWriteResources() {
		return dommsn.ContextRef{}, shared.ErrForbidden
	}
	msn, err := s.requireDraft(ctx, tc, missionID)
	if err != nil {
		return dommsn.ContextRef{}, err
	}
	return s.insertRef(ctx, tc, msn, sourceType, sourceID)
}

func (s *Service) DeleteContextRef(ctx context.Context, tc tenancy.TenantContext, missionID, refID string) error {
	if !tc.Role.CanWriteResources() {
		return shared.ErrForbidden
	}
	if _, err := s.requireDraft(ctx, tc, missionID); err != nil {
		return err
	}
	return s.context.DeleteRef(ctx, tc, missionID, refID)
}

func (s *Service) DeleteDerivedFrom(ctx context.Context, tc tenancy.TenantContext, missionID string) error {
	if !tc.Role.CanWriteResources() {
		return shared.ErrForbidden
	}
	if _, err := s.requireDraft(ctx, tc, missionID); err != nil {
		return err
	}
	return s.context.DeleteDerived(ctx, tc, missionID)
}

func (s *Service) GetMissionContext(ctx context.Context, tc tenancy.TenantContext, missionID string) (MissionContextView, error) {
	if !tc.Role.CanRead() {
		return MissionContextView{}, shared.ErrForbidden
	}
	if _, err := s.missions.FindMission(ctx, tc, missionID); err != nil {
		return MissionContextView{}, err
	}
	if s.context == nil {
		return MissionContextView{}, nil
	}
	refs, err := s.context.ListRefs(ctx, tc, missionID)
	if err != nil {
		return MissionContextView{}, err
	}
	msn, _ := s.missions.FindMission(ctx, tc, missionID)
	for i := range refs {
		resolved, resolveErr := s.context.Resolve(ctx, tc, msn.ProjectID, refs[i].SourceType, refs[i].SourceID)
		if resolveErr == nil {
			refs[i].Label = resolved.Label
		}
	}
	derived, ok, err := s.context.FindDerived(ctx, tc, missionID)
	if err != nil {
		return MissionContextView{}, err
	}
	hasKids, err := s.context.HasDerivedChildren(ctx, tc, missionID)
	if err != nil {
		return MissionContextView{}, err
	}
	view := MissionContextView{Refs: refs, HasDerivedChildren: hasKids}
	if ok {
		view.DerivedFrom = &derived
	}
	return view, nil
}

func (s *Service) attachContext(ctx context.Context, tc tenancy.TenantContext, msn dommsn.Mission, in SubmitTeamMissionInput) error {
	if s.context == nil {
		if len(in.ContextRefs) > 0 || strings.TrimSpace(in.DerivedFromMissionID) != "" {
			return fmt.Errorf("%w: context store is not configured", shared.ErrInvalidArgument)
		}
		return nil
	}
	for _, ref := range in.ContextRefs {
		if _, err := s.insertRef(ctx, tc, msn, ref.SourceType, ref.SourceID); err != nil {
			return err
		}
	}
	parentID := strings.TrimSpace(in.DerivedFromMissionID)
	if parentID == "" {
		return nil
	}
	if parentID == msn.ID {
		return fmt.Errorf("%w: a mission cannot derive from itself", shared.ErrInvalidArgument)
	}
	parent, err := s.missions.FindMission(ctx, tc, parentID)
	if err != nil {
		return err
	}
	if parent.ProjectID != msn.ProjectID {
		return fmt.Errorf("%w: derived_from must stay in the same project", shared.ErrInvalidArgument)
	}
	return s.context.InsertDerived(ctx, tc, shared.NewID(shared.PrefixMissionRelation), parent.ID, msn.ID, tc.UserID, s.clock.NowUTC())
}

func (s *Service) insertRef(ctx context.Context, tc tenancy.TenantContext, msn dommsn.Mission, sourceType, sourceID string) (dommsn.ContextRef, error) {
	sourceType = strings.ToLower(strings.TrimSpace(sourceType))
	sourceID = strings.TrimSpace(sourceID)
	if sourceType != dommsn.ContextSourceDocument && sourceType != dommsn.ContextSourceArtifact {
		return dommsn.ContextRef{}, fmt.Errorf("%w: source_type must be document or artifact", shared.ErrInvalidArgument)
	}
	resolved, err := s.context.Resolve(ctx, tc, msn.ProjectID, sourceType, sourceID)
	if err != nil {
		return dommsn.ContextRef{}, err
	}
	ref := dommsn.ContextRef{
		ID:              shared.NewID(shared.PrefixContextRef),
		OrganizationID:  tc.OrganizationID,
		MissionID:       msn.ID,
		SourceType:      sourceType,
		SourceID:        sourceID,
		SourceHash:      resolved.ContentSHA256,
		Usage:           dommsn.ContextUsage,
		Label:           resolved.Label,
		CreatedByUserID: tc.UserID,
		CreatedAt:       s.clock.NowUTC(),
	}
	if err := s.context.InsertRef(ctx, tc, ref); err != nil {
		return dommsn.ContextRef{}, err
	}
	return ref, nil
}

func (s *Service) copyContextIntoRun(ctx context.Context, tc tenancy.TenantContext, msn dommsn.Mission, run *dommsn.MissionRun, now time.Time) error {
	if s.context == nil || strings.Contains(run.Background, "### 已选项目资料") {
		return nil
	}
	refs, err := s.context.ListRefs(ctx, tc, msn.ID)
	if err != nil || len(refs) == 0 {
		return err
	}
	var b strings.Builder
	if strings.TrimSpace(run.Background) != "" {
		b.WriteString(run.Background)
		b.WriteString("\n\n")
	}
	b.WriteString("### 已选项目资料")
	for _, ref := range refs {
		resolved, err := s.context.Resolve(ctx, tc, msn.ProjectID, ref.SourceType, ref.SourceID)
		if err != nil {
			return err
		}
		b.WriteString("\n\n#### ")
		b.WriteString(resolved.Label)
		b.WriteString("\n")
		b.WriteString(resolved.Content)
	}
	run.Background = b.String()
	return s.missions.UpdateRunText(ctx, tc, run.ID, run.Goal, run.Background, now)
}

func (s *Service) freezeManifest(ctx context.Context, tc tenancy.TenantContext, msn dommsn.Mission, runID string, now time.Time) (string, error) {
	if s.context == nil {
		return "", nil
	}
	refs, err := s.context.ListRefs(ctx, tc, msn.ID)
	if err != nil {
		return "", err
	}
	if len(refs) == 0 {
		return "", nil
	}
	body := struct {
		Documents []dommsn.ManifestDocument `json:"documents"`
		Artifacts []dommsn.ManifestArtifact `json:"artifacts"`
	}{
		Documents: []dommsn.ManifestDocument{},
		Artifacts: []dommsn.ManifestArtifact{},
	}
	for _, ref := range refs {
		resolved, err := s.context.Resolve(ctx, tc, msn.ProjectID, ref.SourceType, ref.SourceID)
		if err != nil {
			return "", err
		}
		switch ref.SourceType {
		case dommsn.ContextSourceDocument:
			body.Documents = append(body.Documents, dommsn.ManifestDocument{
				ID: resolved.SourceID, Title: resolved.Label, Content: resolved.Content, ContentSHA256: resolved.ContentSHA256,
			})
		case dommsn.ContextSourceArtifact:
			body.Artifacts = append(body.Artifacts, dommsn.ManifestArtifact{
				ID: resolved.SourceID, Name: resolved.Label, ContentSHA256: resolved.ContentSHA256,
			})
		}
	}
	hash, canonical, err := shared.PayloadHash(body)
	if err != nil {
		return "", err
	}
	if err := s.context.InsertManifest(ctx, tc, dommsn.ContextManifest{
		ID:             shared.NewID(shared.PrefixContextManifest),
		OrganizationID: tc.OrganizationID,
		MissionRunID:   runID,
		ManifestJSON:   string(canonical),
		ManifestHash:   hash,
		CreatedAt:      now,
	}); err != nil {
		return "", err
	}
	return hash, nil
}

func (s *Service) contextPrompt(ctx context.Context, tc tenancy.TenantContext, runID string) (string, error) {
	if s.context == nil {
		return "", nil
	}
	row, ok, err := s.context.FindManifest(ctx, tc, runID)
	if err != nil || !ok {
		return "", err
	}
	var body struct {
		Documents []dommsn.ManifestDocument `json:"documents"`
		Artifacts []dommsn.ManifestArtifact `json:"artifacts"`
	}
	if err := json.Unmarshal([]byte(row.ManifestJSON), &body); err != nil {
		return "", err
	}
	var b strings.Builder
	b.WriteString("### 已选项目资料")
	for _, doc := range body.Documents {
		b.WriteString("\n\n#### ")
		b.WriteString(doc.Title)
		b.WriteString("\n")
		b.WriteString(truncateRunes(doc.Content, contextPromptLimit))
	}
	for _, art := range body.Artifacts {
		b.WriteString("\n\n#### 交付物 ")
		b.WriteString(art.Name)
	}
	return b.String(), nil
}

func truncateRunes(s string, limit int) string {
	if utf8.RuneCountInString(s) <= limit {
		return s
	}
	runes := []rune(s)
	return string(runes[:limit]) + "…"
}
