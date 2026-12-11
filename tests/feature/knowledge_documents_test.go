package feature_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"mosaic/tests"
)

func TestProjectDocumentsStayInsideTenant(t *testing.T) {
	client := tests.New(t)
	owner := registerUser(t, client, "DocOwner", "docs@mosaic.dev", "password123")

	client.PostJSON("/api/v1/documents", map[string]string{
		"project_id": owner.Bootstrap.DefaultProjectID,
		"title":      "   ",
		"content":    "ignored",
	}).AssertStatus(http.StatusBadRequest)

	client.PostJSON("/api/v1/documents", map[string]string{
		"project_id": owner.Bootstrap.DefaultProjectID,
		"title":      "北京办公备忘",
		"content":    "周一例会在三层会议室。",
	}).AssertStatus(http.StatusCreated)

	found := client.Get("/api/v1/documents?project_id=" + owner.Bootstrap.DefaultProjectID + "&q=例会").AssertOK()
	if !strings.Contains(found.Body, "北京办公备忘") {
		t.Fatalf("owner search missed the document: %s", found.Body)
	}

	client.PostJSON("/api/v1/auth/logout", nil).AssertOK()
	registerUser(t, client, "DocOther", "docs-other@mosaic.dev", "password123")
	foreign := client.Get("/api/v1/documents?project_id=" + owner.Bootstrap.DefaultProjectID + "&q=例会").AssertOK()
	var body struct {
		Items []struct {
			Title string `json:"title"`
		} `json:"items"`
	}
	_ = json.Unmarshal(decodeEnv(t, foreign.Body).Data, &body)
	if len(body.Items) != 0 {
		t.Fatalf("other tenant saw documents: %+v", body.Items)
	}
}
