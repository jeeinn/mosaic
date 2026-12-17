package feature_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"mosaic/tests"
)

// V1.6 hardening: documents become editable/removable, and a frozen run manifest
// keeps its content hash after the source document changes (ROADMAP §3.9 negative).
func TestV16DocumentCrud(t *testing.T) {
	client := tests.New(t)
	user := registerUser(t, client, "DocOwner", "doc-owner@mosaic.dev", "password123")
	scoped := client.WithHeader("X-Organization-ID", user.Bootstrap.DefaultOrganizationID)
	projectID := user.Bootstrap.DefaultProjectID

	created := scoped.PostJSON("/api/v1/documents", map[string]string{
		"project_id": projectID,
		"title":      "原始标题",
		"content":    "原始内容",
	}).AssertStatus(http.StatusCreated)
	var doc struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(decodeEnv(t, created.Body).Data, &doc); err != nil {
		t.Fatalf("decode doc: %v", err)
	}

	// PATCH updates title and content.
	patched := scoped.PatchJSON("/api/v1/documents/"+doc.ID, map[string]string{
		"title":   "更新后标题",
		"content": "更新后内容",
	}).AssertOK()
	if !strings.Contains(patched.Body, "更新后标题") || !strings.Contains(patched.Body, "更新后内容") {
		t.Fatalf("patch not applied: %s", patched.Body)
	}

	// Empty title is rejected.
	scoped.PatchJSON("/api/v1/documents/"+doc.ID, map[string]string{"title": "  "}).AssertStatus(http.StatusBadRequest)

	// DELETE removes it from search results.
	scoped.DeleteJSON("/api/v1/documents/" + doc.ID).AssertOK()
	found := scoped.GetJSON("/api/v1/documents?project_id=" + projectID + "&q=更新后").AssertOK()
	if strings.Contains(found.Body, doc.ID) {
		t.Fatalf("deleted document must not appear in search: %s", found.Body)
	}
	scoped.DeleteJSON("/api/v1/documents/" + doc.ID).AssertStatus(http.StatusNotFound)
}

// Cross-tenant: another org cannot edit or delete the document (404, tenant-scoped).
func TestV16DocumentCrossTenantDenied(t *testing.T) {
	client := tests.New(t)
	owner := registerUser(t, client, "DocOwner2", "doc-owner2@mosaic.dev", "password123")
	scoped := client.WithHeader("X-Organization-ID", owner.Bootstrap.DefaultOrganizationID)
	created := scoped.PostJSON("/api/v1/documents", map[string]string{
		"project_id": owner.Bootstrap.DefaultProjectID,
		"title":      "私有资料",
		"content":    "仅本租户可见",
	}).AssertStatus(http.StatusCreated)
	var doc struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(decodeEnv(t, created.Body).Data, &doc); err != nil {
		t.Fatalf("decode doc: %v", err)
	}

	client.PostJSON("/api/v1/auth/logout", nil).AssertOK()
	stranger := registerUser(t, client, "DocStranger", "doc-stranger@mosaic.dev", "password123")
	str := client.WithHeader("X-Organization-ID", stranger.Bootstrap.DefaultOrganizationID)
	str.PatchJSON("/api/v1/documents/"+doc.ID, map[string]string{"title": "stolen"}).AssertStatus(http.StatusNotFound)
	str.DeleteJSON("/api/v1/documents/" + doc.ID).AssertStatus(http.StatusNotFound)
}

// Editing a document after the run started must not change the frozen manifest hash.
func TestV16FrozenManifestSurvivesDocumentEdit(t *testing.T) {
	client := tests.New(t)
	user := registerUser(t, client, "DocFreeze", "doc-freeze@mosaic.dev", "password123")
	scoped := client.WithHeader("X-Organization-ID", user.Bootstrap.DefaultOrganizationID)
	projectID := user.Bootstrap.DefaultProjectID

	created := scoped.PostJSON("/api/v1/documents", map[string]string{
		"project_id": projectID,
		"title":      "冻结来源",
		"content":    "执行前的正文",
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
		"goal":                 "冻结后改资料",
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
	if !strings.Contains(before, "执行前的正文") {
		t.Fatalf("frozen text missing before edit: %s", before)
	}

	scoped.PatchJSON("/api/v1/documents/"+doc.ID, map[string]string{
		"title":   "冻结来源",
		"content": "执行后的正文（不应进入历史）",
	}).AssertOK()

	after := scoped.GetJSON("/api/v1/mission-runs/" + submitted.MissionRun.ID).AssertOK().Body
	if !strings.Contains(after, "执行前的正文") {
		t.Fatalf("frozen manifest must keep the original text: %s", after)
	}
	if strings.Contains(after, "不应进入历史") {
		t.Fatalf("later edits must not leak into the frozen run: %s", after)
	}
	if manifestHash(t, before) != manifestHash(t, after) {
		t.Fatal("manifest hash changed after document edit")
	}
}
