package feature_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"go.laravel.com/db"

	"mosaic/tests"
)

type documentVersionPayload struct {
	ID              string `json:"id"`
	DocumentID      string `json:"document_id"`
	VersionNumber   int    `json:"version_number"`
	Title           string `json:"title"`
	Content         string `json:"content"`
	ContentSHA256   string `json:"content_sha256"`
	CreatedByUserID string `json:"created_by_user_id"`
}

func TestV18DocumentVersionsAppendReadAndArchive(t *testing.T) {
	client := tests.New(t)
	user := registerUser(t, client, "VersionOwner", "version-owner@mosaic.dev", "password123")
	scoped := client.WithHeader("X-Organization-ID", user.Bootstrap.DefaultOrganizationID)
	projectID := user.Bootstrap.DefaultProjectID

	created := scoped.PostJSON("/api/v1/documents", map[string]string{
		"project_id": projectID,
		"title":      "版本标题 v1",
		"content":    "版本正文 v1",
	}).AssertStatus(http.StatusCreated)
	var doc struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(decodeEnv(t, created.Body).Data, &doc); err != nil {
		t.Fatalf("decode doc: %v", err)
	}
	if len(doc.ID) < 4 || !strings.HasPrefix(doc.ID, "doc_") {
		t.Fatalf("unexpected document id %q", doc.ID)
	}

	scoped.PatchJSON("/api/v1/documents/"+doc.ID, map[string]string{
		"title":   "版本标题 v2",
		"content": "版本正文 v2",
	}).AssertOK()

	current := scoped.GetJSON("/api/v1/documents?project_id=" + projectID + "&q=版本正文").AssertOK()
	if !strings.Contains(current.Body, "版本正文 v2") || strings.Contains(current.Body, "版本正文 v1") {
		t.Fatalf("document keeps only the current body: %s", current.Body)
	}

	// Archive (DELETE): hidden from search, cannot be edited or referenced.
	scoped.DeleteJSON("/api/v1/documents/" + doc.ID).AssertOK()
	hidden := scoped.GetJSON("/api/v1/documents?project_id=" + projectID + "&q=版本正文").AssertOK()
	if strings.Contains(hidden.Body, doc.ID) {
		t.Fatalf("archived document must not appear in search: %s", hidden.Body)
	}
	scoped.PatchJSON("/api/v1/documents/"+doc.ID, map[string]string{"title": "x", "content": "y"}).AssertStatus(http.StatusNotFound)
	scoped.DeleteJSON("/api/v1/documents/" + doc.ID).AssertStatus(http.StatusNotFound)

	// Archived document is hidden by default but visible with explicit include_archived=1 (for UI history access).
	withArchived := scoped.GetJSON("/api/v1/documents?project_id=" + projectID + "&q=版本正文&include_archived=1").AssertOK()
	if !strings.Contains(withArchived.Body, doc.ID) || !strings.Contains(withArchived.Body, "archived_at") {
		t.Fatalf("include_archived=1 must list archived document with archived_at: %s", withArchived.Body)
	}

	// Archived document cannot be used as new context ref.
	wfID := createResearchWorkflow(t, scoped, user.Bootstrap.DefaultAgentID)
	scoped.PostJSON("/api/v1/team-missions", map[string]any{
		"project_id":           projectID,
		"workflow_template_id": wfID,
		"goal":                 "引用已归档资料",
		"execute_now":          false,
		"context_refs": []map[string]string{{
			"source_type": "document",
			"source_id":   doc.ID,
		}},
	}).AssertStatus(http.StatusNotFound)

	ctx := client.Context()
	n, err := db.SelectOne[int64](ctx, `SELECT COUNT(*) FROM sqlite_master WHERE type = 'trigger' AND tbl_name = 'run_specs'`)
	if err != nil || n < 1 {
		t.Fatalf("run_specs append-only trigger missing: n=%d err=%v", n, err)
	}
}

func TestV18DocumentVersionsCrossTenantDenied(t *testing.T) {
	client := tests.New(t)
	owner := registerUser(t, client, "VersionOwner2", "version-owner2@mosaic.dev", "password123")
	scoped := client.WithHeader("X-Organization-ID", owner.Bootstrap.DefaultOrganizationID)
	created := scoped.PostJSON("/api/v1/documents", map[string]string{
		"project_id": owner.Bootstrap.DefaultProjectID,
		"title":      "私有版本资料",
		"content":    "仅租户 A 可见",
	}).AssertStatus(http.StatusCreated)
	var doc struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(decodeEnv(t, created.Body).Data, &doc); err != nil {
		t.Fatalf("decode doc: %v", err)
	}

	client.PostJSON("/api/v1/auth/logout", nil).AssertOK()
	stranger := registerUser(t, client, "VersionStranger", "version-stranger@mosaic.dev", "password123")
	str := client.WithHeader("X-Organization-ID", stranger.Bootstrap.DefaultOrganizationID)
	str.GetJSON("/api/v1/documents/" + doc.ID + "/versions").AssertStatus(http.StatusNotFound)
	str.GetJSON("/api/v1/documents/" + doc.ID + "/versions/1").AssertStatus(http.StatusNotFound)
}

func TestV18FrozenManifestSurvivesDocumentArchive(t *testing.T) {
	client := tests.New(t)
	user := registerUser(t, client, "DocFreezeArchive", "doc-freeze-archive@mosaic.dev", "password123")
	scoped := client.WithHeader("X-Organization-ID", user.Bootstrap.DefaultOrganizationID)
	projectID := user.Bootstrap.DefaultProjectID

	created := scoped.PostJSON("/api/v1/documents", map[string]string{
		"project_id": projectID,
		"title":      "归档冻结来源",
		"content":    "归档前的正文",
	}).AssertStatus(http.StatusCreated)
	var doc struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(decodeEnv(t, created.Body).Data, &doc); err != nil {
		t.Fatalf("decode doc: %v", err)
	}

	wfID := createResearchWorkflow(t, scoped, user.Bootstrap.DefaultAgentID)
	sub := scoped.PostJSON("/api/v1/team-missions", map[string]any{
		"project_id":           projectID,
		"workflow_template_id": wfID,
		"goal":                 "归档后冻结清单不变",
		"execute_now":          true,
		"entry_source":         "wizard",
		"context_refs": []map[string]string{{
			"source_type": "document",
			"source_id":   doc.ID,
		}},
	}).AssertStatus(http.StatusAccepted)
	var submitted struct {
		MissionRun struct {
			ID string `json:"id"`
		} `json:"mission_run"`
	}
	if err := json.Unmarshal(decodeEnv(t, sub.Body).Data, &submitted); err != nil {
		t.Fatalf("decode submit: %v", err)
	}
	before := scoped.GetJSON("/api/v1/mission-runs/" + submitted.MissionRun.ID).AssertOK().Body
	if !strings.Contains(before, "归档前的正文") {
		t.Fatalf("frozen text missing before archive: %s", before)
	}

	scoped.DeleteJSON("/api/v1/documents/" + doc.ID).AssertOK()

	after := scoped.GetJSON("/api/v1/mission-runs/" + submitted.MissionRun.ID).AssertOK().Body
	if !strings.Contains(after, "归档前的正文") {
		t.Fatalf("frozen manifest must keep the original text after archive: %s", after)
	}
	if manifestHash(t, before) != manifestHash(t, after) {
		t.Fatal("manifest hash changed after document archive")
	}
}

func TestV18SaveArtifactAsDocumentStartsAtVersionOne(t *testing.T) {
	client := tests.New(t)
	user := registerUser(t, client, "SaveVersion", "save-version@mosaic.dev", "password123")
	scoped := client.WithHeader("X-Organization-ID", user.Bootstrap.DefaultOrganizationID)

	sub := scoped.PostJSON("/api/v1/research/missions", map[string]string{
		"topic": "资料版本起点",
	}).AssertStatus(http.StatusAccepted)
	var submitted struct {
		MissionRun struct {
			ID string `json:"id"`
		} `json:"mission_run"`
	}
	if err := json.Unmarshal(decodeEnv(t, sub.Body).Data, &submitted); err != nil {
		t.Fatalf("decode submit: %v", err)
	}
	detail := scoped.GetJSON("/api/v1/mission-runs/" + submitted.MissionRun.ID).AssertOK()
	var run struct {
		Artifacts []struct {
			ID string `json:"id"`
		} `json:"artifacts"`
	}
	if err := json.Unmarshal(decodeEnv(t, detail.Body).Data, &run); err != nil {
		t.Fatalf("decode run: %v", err)
	}
	if len(run.Artifacts) != 1 {
		t.Fatalf("artifacts = %d, want 1", len(run.Artifacts))
	}
	saved := scoped.PostJSON("/api/v1/artifacts/"+run.Artifacts[0].ID+"/save-as-document", map[string]any{}).
		AssertStatus(http.StatusCreated)
	var doc struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(decodeEnv(t, saved.Body).Data, &doc); err != nil {
		t.Fatalf("decode doc: %v", err)
	}
	listed := scoped.GetJSON("/api/v1/documents?project_id=" + user.Bootstrap.DefaultProjectID).AssertOK()
	if !strings.Contains(listed.Body, doc.ID) {
		t.Fatalf("saved artifact document missing from the project: %s", listed.Body)
	}
}

func TestV18ArchivedDocumentListScopedByTenant(t *testing.T) {
	client := tests.New(t)
	owner := registerUser(t, client, "ArchivedListOwner", "archived-list-owner@mosaic.dev", "password123")
	scoped := client.WithHeader("X-Organization-ID", owner.Bootstrap.DefaultOrganizationID)
	projectID := owner.Bootstrap.DefaultProjectID

	created := scoped.PostJSON("/api/v1/documents", map[string]string{
		"project_id": projectID,
		"title":      "归档列表资料",
		"content":    "归档列表正文",
	}).AssertStatus(http.StatusCreated)
	var doc struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(decodeEnv(t, created.Body).Data, &doc); err != nil {
		t.Fatalf("decode doc: %v", err)
	}
	scoped.DeleteJSON("/api/v1/documents/" + doc.ID).AssertOK()

	hidden := scoped.GetJSON("/api/v1/documents?project_id=" + projectID + "&q=归档列表").AssertOK()
	if strings.Contains(hidden.Body, doc.ID) {
		t.Fatalf("archived document must stay hidden by default: %s", hidden.Body)
	}
	listed := scoped.GetJSON("/api/v1/documents?project_id=" + projectID + "&q=归档列表&include_archived=1").AssertOK()
	if !strings.Contains(listed.Body, doc.ID) || !strings.Contains(listed.Body, "archived_at") {
		t.Fatalf("include_archived=1 must include archived document and archived_at: %s", listed.Body)
	}
	// A different query still filters out unrelated archived documents.
	filtered := scoped.GetJSON("/api/v1/documents?project_id=" + projectID + "&q=完全无关&include_archived=1").AssertOK()
	if strings.Contains(filtered.Body, doc.ID) {
		t.Fatalf("include_archived=1 must still apply q filter: %s", filtered.Body)
	}

	client.PostJSON("/api/v1/auth/logout", nil).AssertOK()
	stranger := registerUser(t, client, "ArchivedListStranger", "archived-list-stranger@mosaic.dev", "password123")
	str := client.WithHeader("X-Organization-ID", stranger.Bootstrap.DefaultOrganizationID)
	leaked := str.GetJSON("/api/v1/documents?project_id=" + projectID + "&q=归档列表&include_archived=1").AssertOK()
	if strings.Contains(leaked.Body, doc.ID) {
		t.Fatalf("include_archived=1 must not cross tenant boundary: %s", leaked.Body)
	}
}
