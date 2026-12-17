package feature_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"mosaic/tests"
)

// T2: the context picker reuses existing list APIs; search is tenant/project scoped and
// archives are excluded.
func TestV18ContextPickerSearchFiltering(t *testing.T) {
	client := tests.New(t)
	user := registerUser(t, client, "PickerUser", "picker@mosaic.dev", "password123")
	scoped := client.WithHeader("X-Organization-ID", user.Bootstrap.DefaultOrganizationID)
	projectID := user.Bootstrap.DefaultProjectID

	scoped.PostJSON("/api/v1/documents", map[string]string{
		"project_id": projectID, "title": "Alpha 架构说明", "content": "alpha content",
	}).AssertStatus(http.StatusCreated)
	beta := scoped.PostJSON("/api/v1/documents", map[string]string{
		"project_id": projectID, "title": "Beta 运营清单", "content": "beta content",
	}).AssertStatus(http.StatusCreated)
	var betaDoc struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(decodeEnv(t, beta.Body).Data, &betaDoc); err != nil {
		t.Fatalf("decode beta doc: %v", err)
	}
	scoped.DeleteJSON("/api/v1/documents/" + betaDoc.ID).AssertOK()

	// Create an artifact whose source mission title contains "Alpha".
	sub := scoped.PostJSON("/api/v1/research/missions", map[string]string{"topic": "Alpha 调研"}).AssertStatus(http.StatusAccepted)
	var submitted struct {
		MissionRun struct {
			ID string `json:"id"`
		} `json:"mission_run"`
	}
	if err := json.Unmarshal(decodeEnv(t, sub.Body).Data, &submitted); err != nil {
		t.Fatalf("decode research submit: %v", err)
	}
	if len(submitted.MissionRun.ID) == 0 {
		t.Fatalf("missing mission run id: %s", sub.Body)
	}

	docs := scoped.GetJSON("/api/v1/documents?project_id=" + projectID + "&q=Alpha").AssertOK()
	if !strings.Contains(docs.Body, "Alpha 架构说明") || strings.Contains(docs.Body, "Beta 运营清单") {
		t.Fatalf("document search mismatch (archived must be hidden): %s", docs.Body)
	}
	noDocs := scoped.GetJSON("/api/v1/documents?project_id=" + projectID + "&q=NoSuchKeyword").AssertOK()
	if !strings.Contains(noDocs.Body, `"items":[]`) {
		t.Fatalf("document search should be empty: %s", noDocs.Body)
	}

	arts := scoped.GetJSON("/api/v1/artifacts?project_id=" + projectID + "&limit=50&q=Alpha").AssertOK()
	if !strings.Contains(arts.Body, `"items":[`) || !strings.Contains(arts.Body, `"name":"`) {
		t.Fatalf("artifact search missing items: %s", arts.Body)
	}
	noArts := scoped.GetJSON("/api/v1/artifacts?project_id=" + projectID + "&limit=50&q=NoSuchKeyword").AssertOK()
	if !strings.Contains(noArts.Body, `"items":[]`) {
		t.Fatalf("artifact search should be empty: %s", noArts.Body)
	}

	// Cross-tenant search never leaks.
	client.PostJSON("/api/v1/auth/logout", nil).AssertOK()
	stranger := registerUser(t, client, "PickerStranger", "picker-stranger@mosaic.dev", "password123")
	str := client.WithHeader("X-Organization-ID", stranger.Bootstrap.DefaultOrganizationID)
	foreignDocs := str.GetJSON("/api/v1/documents?project_id=" + projectID + "&q=Alpha").AssertOK()
	if strings.Contains(foreignDocs.Body, "Alpha 架构说明") {
		t.Fatalf("cross-tenant document search leaked: %s", foreignDocs.Body)
	}
	foreignArts := str.GetJSON("/api/v1/artifacts?project_id=" + projectID + "&q=Alpha").AssertOK()
	if strings.Contains(foreignArts.Body, `"items":[{`) {
		t.Fatalf("cross-tenant artifact search leaked: %s", foreignArts.Body)
	}
}
