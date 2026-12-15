package feature_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"mosaic/services"
	"mosaic/tests"
)

func TestV16SaveArtifactAsDocument(t *testing.T) {
	client := tests.New(t)
	user := registerUser(t, client, "SaveDoc", "save-doc@mosaic.dev", "password123")
	scoped := client.WithHeader("X-Organization-ID", user.Bootstrap.DefaultOrganizationID)

	sub := scoped.PostJSON("/api/v1/research/missions", map[string]string{
		"topic": "把报告存成资料",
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
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"artifacts"`
	}
	if err := json.Unmarshal(decodeEnv(t, detail.Body).Data, &run); err != nil {
		t.Fatalf("decode run: %v", err)
	}
	if len(run.Artifacts) != 1 {
		t.Fatalf("artifacts = %d, want 1; body=%s", len(run.Artifacts), detail.Body)
	}
	assertArtifactNameShape(t, run.Artifacts[0].Name, "report")

	// List view carries provenance labels (read-model, not stored columns).
	list := scoped.GetJSON("/api/v1/artifacts?project_id=" + user.Bootstrap.DefaultProjectID).AssertOK()
	if !strings.Contains(list.Body, `"mission_title":"把报告存成资料"`) || !strings.Contains(list.Body, `"project_name":`) {
		t.Fatalf("artifact list missing provenance labels: %s", list.Body)
	}

	saved := scoped.PostJSON("/api/v1/artifacts/"+run.Artifacts[0].ID+"/save-as-document", map[string]any{}).
		AssertStatus(http.StatusCreated)
	var doc struct {
		ID        string `json:"id"`
		ProjectID string `json:"project_id"`
		Title     string `json:"title"`
		Content   string `json:"content"`
	}
	if err := json.Unmarshal(decodeEnv(t, saved.Body).Data, &doc); err != nil {
		t.Fatalf("decode doc: %v body=%s", err, saved.Body)
	}
	if doc.Title != run.Artifacts[0].Name || doc.ProjectID != user.Bootstrap.DefaultProjectID || doc.Content == "" {
		t.Fatalf("document = %+v", doc)
	}

	other := registerUser(t, client, "SaveOther", "save-other@mosaic.dev", "password123")
	client.WithHeader("X-Organization-ID", other.Bootstrap.DefaultOrganizationID).
		PostJSON("/api/v1/artifacts/"+run.Artifacts[0].ID+"/save-as-document", map[string]any{}).
		AssertStatus(http.StatusNotFound)
}

// TestV16SaveArtifactAsDocumentRejectsInvalidContent covers the three rejection paths of AC-19:
// empty body, non-UTF-8 (binary) bytes, and content over the 256KB limit.
func TestV16SaveArtifactAsDocumentRejectsInvalidContent(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	user := registerUser(t, client, "SaveReject", "save-reject@mosaic.dev", "password123")
	scoped := client.WithHeader("X-Organization-ID", user.Bootstrap.DefaultOrganizationID)

	sub := scoped.PostJSON("/api/v1/research/missions", map[string]string{
		"topic": "非法交付物拒绝",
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
			ID          string `json:"id"`
			Name        string `json:"name"`
			StoragePath string `json:"storage_path"`
		} `json:"artifacts"`
	}
	if err := json.Unmarshal(decodeEnv(t, detail.Body).Data, &run); err != nil {
		t.Fatalf("decode run: %v", err)
	}
	if len(run.Artifacts) != 1 {
		t.Fatalf("artifacts = %d, want 1; body=%s", len(run.Artifacts), detail.Body)
	}
	assertArtifactNameShape(t, run.Artifacts[0].Name, "report")
	art := run.Artifacts[0]

	cases := []struct {
		name    string
		content string
		wantMsg string
	}{
		{"empty", "", "empty"},
		{"binary", "\x00\x01\xff\xfe not utf-8", "UTF-8"},
		{"oversized", strings.Repeat("a", 256*1024+1), "limit"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if _, _, err := services.From(ctx).Storage.Put(ctx, art.StoragePath, strings.NewReader(c.content)); err != nil {
				t.Fatalf("overwrite artifact storage: %v", err)
			}
			res := scoped.PostJSON("/api/v1/artifacts/"+art.ID+"/save-as-document", map[string]any{}).
				AssertStatus(http.StatusBadRequest)
			env := decodeEnv(t, res.Body)
			if env.Code == 0 {
				t.Fatalf("expected non-zero error code, got %+v", env)
			}
			if !strings.Contains(env.Message, c.wantMsg) {
				t.Fatalf("message %q does not mention %q", env.Message, c.wantMsg)
			}
		})
	}
}
