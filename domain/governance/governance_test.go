package governance_test

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"mosaic/domain/governance"
)

func TestAESGCMCipherRoundTripAndRandomNonce(t *testing.T) {
	c, err := governance.NewAESGCMCipher("test-master-secret-key", 1)
	if err != nil {
		t.Fatalf("NewAESGCMCipher: %v", err)
	}

	plain := "sk-proj-abc123456789xyz"
	ct1, n1, v1, err := c.Encrypt(plain)
	if err != nil {
		t.Fatalf("Encrypt 1: %v", err)
	}
	ct2, n2, _, err := c.Encrypt(plain)
	if err != nil {
		t.Fatalf("Encrypt 2: %v", err)
	}
	if n1 == n2 || ct1 == ct2 {
		t.Fatalf("expected unique random nonce and ciphertext per encryption")
	}
	if strings.Contains(ct1, plain) {
		t.Fatalf("ciphertext must not contain plaintext")
	}

	dec, err := c.Decrypt(ct1, n1, v1)
	if err != nil {
		t.Fatalf("Decrypt: %v", err)
	}
	if dec != plain {
		t.Fatalf("decrypted mismatch: got %q want %q", dec, plain)
	}

	if _, err := c.Decrypt(ct1, n1, 99); err == nil {
		t.Fatalf("expected error for unsupported key version")
	}
}

func TestMaskSecretAndWhitelistDTO(t *testing.T) {
	if got := governance.MaskSecret("sk-live-123456789a2f"); got != "sk-***9a2f" {
		t.Fatalf("MaskSecret long: got %q", got)
	}
	if got := governance.MaskSecret("short"); got != "***" {
		t.Fatalf("MaskSecret short: got %q", got)
	}

	sec := governance.Secret{
		ID:            "sec_01TEST",
		Name:          "openai-key",
		Scope:         "organization",
		ProviderType:  "openai",
		CiphertextB64: "SUPER_SECRET_CIPHERTEXT",
		NonceB64:      "SUPER_SECRET_NONCE",
		KeyVersion:    1,
		MaskedPreview: "sk-***9a2f",
		Status:        governance.SecretStatusActive,
		CreatedAt:     time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC),
		UpdatedAt:     time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC),
	}
	raw, err := json.Marshal(sec.ToSummaryDTO())
	if err != nil {
		t.Fatalf("marshal dto: %v", err)
	}
	body := string(raw)
	if strings.Contains(body, "SUPER_SECRET") || strings.Contains(body, "ciphertext") || strings.Contains(body, "nonce") {
		t.Fatalf("DTO leaked forbidden field: %s", body)
	}

	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("unmarshal dto: %v", err)
	}
	allowed := map[string]bool{
		"secret_id": true, "name": true, "scope": true, "provider_type": true,
		"masked_preview": true, "status": true, "created_at": true, "updated_at": true,
	}
	for k := range m {
		if !allowed[k] {
			t.Fatalf("unexpected key %q in SecretSummaryDTO", k)
		}
	}
}
