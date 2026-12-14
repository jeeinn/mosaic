package feature_test

import (
	"encoding/json"
	"net/http"
	"testing"

	inertiaadapter "mosaic/adapters/inertia"
	"mosaic/tests"
)

func TestV14ProviderModelCatalog(t *testing.T) {
	client := tests.New(t)
	alice := registerUser(t, client, "AliceModels", "alice-models@mosaic.dev", "password123")

	provRes := client.PostJSON("/api/v1/model-providers", map[string]any{
		"name":          "mock-catalog",
		"provider_type": "mock",
		"default_model": "mock-mosaic-1",
		"is_default":    true,
	}).AssertStatus(http.StatusCreated)
	var prov struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(decodeEnv(t, provRes.Body).Data, &prov)
	if prov.ID == "" {
		t.Fatalf("missing provider id: %s", provRes.Body)
	}

	listRes := client.GetJSON("/api/v1/model-providers/" + prov.ID + "/models").AssertOK()
	var catalog struct {
		ID    string `json:"id"`
		Items []struct {
			ID string `json:"id"`
		} `json:"items"`
	}
	_ = json.Unmarshal(decodeEnv(t, listRes.Body).Data, &catalog)
	if catalog.ID != prov.ID || len(catalog.Items) < 1 {
		t.Fatalf("expected mock catalog, got %s", listRes.Body)
	}
	found := false
	for _, it := range catalog.Items {
		if it.ID == "mock-mosaic-1" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("mock-mosaic-1 missing in %s", listRes.Body)
	}

	// Cross-tenant: Bob cannot read Alice's provider models.
	_ = alice
	bobClient := tests.New(t)
	bob := registerUser(t, bobClient, "BobModels", "bob-models@mosaic.dev", "password123")
	_ = bob
	denied := bobClient.GetJSON("/api/v1/model-providers/" + prov.ID + "/models")
	if denied.Status != http.StatusForbidden && denied.Status != http.StatusNotFound {
		env := decodeEnv(t, denied.Body)
		if env.Code != inertiaadapter.CodeCrossTenantDenied && env.Code != inertiaadapter.CodeNotFound {
			t.Fatalf("expected cross-tenant denial, status=%d body=%s", denied.Status, denied.Body)
		}
	}
}
