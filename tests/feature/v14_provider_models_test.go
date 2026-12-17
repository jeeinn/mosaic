package feature_test

import (
	"encoding/json"
	"net/http"
	"strings"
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

	probe := client.PostJSON("/api/v1/model-providers/probe", map[string]any{
		"provider_type": "mock",
	}).AssertOK()
	var probed struct {
		Items []struct {
			ID string `json:"id"`
		} `json:"items"`
	}
	_ = json.Unmarshal(decodeEnv(t, probe.Body).Data, &probed)
	if len(probed.Items) < 1 || probed.Items[0].ID == "" {
		t.Fatalf("expected probed mock models, got %s", probe.Body)
	}
	client.PostJSON("/api/v1/model-providers/probe", map[string]any{
		"provider_type": "openai",
	}).AssertStatus(http.StatusBadRequest)

	patched := client.PatchJSON("/api/v1/model-providers/"+prov.ID, map[string]any{
		"name":          "mock-catalog-renamed",
		"provider_type": "mock",
		"default_model": "mock-mosaic-fast",
		"is_default":    true,
	}).AssertOK()
	var updated struct {
		Name         string `json:"name"`
		DefaultModel string `json:"default_model"`
	}
	_ = json.Unmarshal(decodeEnv(t, patched.Body).Data, &updated)
	if updated.Name != "mock-catalog-renamed" || updated.DefaultModel != "mock-mosaic-fast" {
		t.Fatalf("provider not updated: %s", patched.Body)
	}
	client.PatchJSON("/api/v1/model-providers/"+prov.ID, map[string]any{
		"name":          " ",
		"provider_type": "mock",
		"default_model": "mock-mosaic-1",
	}).AssertStatus(http.StatusBadRequest)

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

	const originalKey = "sk-test-credential-aa11"
	secRes := client.PostJSON("/api/v1/secrets", map[string]string{
		"name":          "catalog-key",
		"provider_type": "openai",
		"value":         originalKey,
	}).AssertStatus(http.StatusCreated)
	if strings.Contains(secRes.Body, originalKey) {
		t.Fatalf("secret create leaked plaintext: %s", secRes.Body)
	}
	var sec struct {
		SecretID      string `json:"secret_id"`
		Name          string `json:"name"`
		MaskedPreview string `json:"masked_preview"`
	}
	_ = json.Unmarshal(decodeEnv(t, secRes.Body).Data, &sec)
	if sec.SecretID == "" || sec.MaskedPreview == "" || sec.MaskedPreview == originalKey {
		t.Fatalf("unexpected secret dto: %s", secRes.Body)
	}

	renamed := client.PatchJSON("/api/v1/secrets/"+sec.SecretID, map[string]string{
		"name":          "catalog-key-renamed",
		"provider_type": "openai",
	}).AssertOK()
	var renamedSec struct {
		Name          string `json:"name"`
		MaskedPreview string `json:"masked_preview"`
	}
	_ = json.Unmarshal(decodeEnv(t, renamed.Body).Data, &renamedSec)
	if renamedSec.Name != "catalog-key-renamed" || renamedSec.MaskedPreview != sec.MaskedPreview {
		t.Fatalf("rename should keep the key, got %s", renamed.Body)
	}

	const replacedKey = "sk-replaced-key-zz99"
	replaced := client.PatchJSON("/api/v1/secrets/"+sec.SecretID, map[string]string{
		"name":          "catalog-key-renamed",
		"provider_type": "anthropic",
		"value":         replacedKey,
	}).AssertOK()
	if strings.Contains(replaced.Body, replacedKey) || strings.Contains(replaced.Body, originalKey) {
		t.Fatalf("secret update leaked plaintext: %s", replaced.Body)
	}
	var replacedSec struct {
		ProviderType  string `json:"provider_type"`
		MaskedPreview string `json:"masked_preview"`
	}
	_ = json.Unmarshal(decodeEnv(t, replaced.Body).Data, &replacedSec)
	if replacedSec.ProviderType != "anthropic" || replacedSec.MaskedPreview == "" || replacedSec.MaskedPreview == sec.MaskedPreview {
		t.Fatalf("expected a new masked key, got %s", replaced.Body)
	}
	client.PatchJSON("/api/v1/secrets/"+sec.SecretID, map[string]string{
		"name":          " ",
		"provider_type": "openai",
	}).AssertStatus(http.StatusBadRequest)

	bound := client.PostJSON("/api/v1/model-providers", map[string]any{
		"name":          "openai-bound",
		"provider_type": "openai",
		"default_model": "gpt-4o-mini",
		"secret_id":     sec.SecretID,
		"is_default":    false,
	}).AssertStatus(http.StatusCreated)
	var boundProv struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(decodeEnv(t, bound.Body).Data, &boundProv)
	if boundProv.ID == "" {
		t.Fatalf("missing bound provider: %s", bound.Body)
	}
	bobClient.DeleteJSON("/api/v1/secrets/" + sec.SecretID).AssertStatus(http.StatusNotFound)
	inUse := client.DeleteJSON("/api/v1/secrets/" + sec.SecretID).AssertStatus(http.StatusBadRequest)
	if !strings.Contains(inUse.Body, "仍被") {
		t.Fatalf("expected in-use message, got %s", inUse.Body)
	}
	client.DeleteJSON("/api/v1/model-providers/" + boundProv.ID).AssertOK()
	client.DeleteJSON("/api/v1/secrets/" + sec.SecretID).AssertOK()
	client.DeleteJSON("/api/v1/secrets/" + sec.SecretID).AssertStatus(http.StatusNotFound)

	held := client.PostJSON("/api/v1/model-providers", map[string]any{
		"name":          "held-by-agent",
		"provider_type": "mock",
		"default_model": "mock-mosaic-1",
	}).AssertStatus(http.StatusCreated)
	var heldProv struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(decodeEnv(t, held.Body).Data, &heldProv)
	client.PostJSON("/api/v1/agents", map[string]any{
		"name":              "Holds Provider",
		"instructions":      "Stay bound to this provider.",
		"model_name":        "mock-mosaic-1",
		"model_provider_id": heldProv.ID,
	}).AssertStatus(http.StatusCreated)
	blocked := client.DeleteJSON("/api/v1/model-providers/" + heldProv.ID).AssertStatus(http.StatusBadRequest)
	if !strings.Contains(blocked.Body, "智能体") {
		t.Fatalf("expected agent-in-use message, got %s", blocked.Body)
	}
	client.DeleteJSON("/api/v1/model-providers/" + prov.ID).AssertOK()
}
