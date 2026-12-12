package webhook_test

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"mosaic/providers/webhook"
)

func TestWebhookDispatchSignsAndBlocksSSRF(t *testing.T) {
	var gotSig, gotTS, gotEvent, gotIdem, gotBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		gotBody = string(b)
		gotSig = r.Header.Get("X-Mosaic-Signature")
		gotTS = r.Header.Get("X-Mosaic-Timestamp")
		gotEvent = r.Header.Get("X-Mosaic-Event")
		gotIdem = r.Header.Get("X-Mosaic-Idempotency-Key")
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()

	secret := "whsec_test_signing_key"
	body := []byte(`{"event":"mission_run.failed","mission_run_id":"run_1"}`)
	if err := webhook.Dispatch(t.Context(), srv.URL, secret, "mission_run.failed", "webhook:ep:mission_run.failed:run_1", body, true); err != nil {
		t.Fatal(err)
	}
	if gotEvent != "mission_run.failed" || !strings.HasPrefix(gotSig, "sha256=") || gotIdem == "" {
		t.Fatalf("headers event=%s sig=%s idem=%s", gotEvent, gotSig, gotIdem)
	}
	ts, _ := strconv.ParseInt(gotTS, 10, 64)
	if time.Now().Unix()-ts > 30 {
		t.Fatalf("stale timestamp %s", gotTS)
	}
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(gotTS + "."))
	_, _ = mac.Write(body)
	want := "sha256=" + hex.EncodeToString(mac.Sum(nil))
	if gotSig != want || gotBody != string(body) {
		t.Fatalf("signature mismatch got=%s want=%s body=%s", gotSig, want, gotBody)
	}

	for _, bad := range []string{"http://127.0.0.1/hook", "http://10.0.0.1/hook", "file:///tmp"} {
		if err := webhook.ValidatePublicURL(bad, false); err == nil {
			t.Fatalf("expected SSRF reject for %s", bad)
		}
	}
}
