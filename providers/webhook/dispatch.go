package webhook

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const maxBodyBytes = 64 * 1024

// Dispatch POSTs a signed JSON payload to an organization webhook endpoint.
// Signature: hex(HMAC-SHA256(secret, timestamp+"."+body)); never logs the secret.
func Dispatch(ctx context.Context, endpointURL, secretPlain, event, idempotencyKey string, body []byte, allowPrivate bool) error {
	if err := validateURL(endpointURL, allowPrivate); err != nil {
		return err
	}
	if len(body) > maxBodyBytes {
		return fmt.Errorf("webhook payload too large")
	}
	ts := strconv.FormatInt(time.Now().UTC().Unix(), 10)
	mac := hmac.New(sha256.New, []byte(secretPlain))
	_, _ = mac.Write([]byte(ts + "."))
	_, _ = mac.Write(body)
	sig := hex.EncodeToString(mac.Sum(nil))

	reqCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, endpointURL, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Mosaic-Event", event)
	req.Header.Set("X-Mosaic-Timestamp", ts)
	req.Header.Set("X-Mosaic-Signature", "sha256="+sig)
	req.Header.Set("X-Mosaic-Idempotency-Key", idempotencyKey)

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("webhook http status %d", resp.StatusCode)
	}
	return nil
}

func validateURL(raw string, allowPrivate bool) error {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" {
		return fmt.Errorf("webhook url must be a valid http(s) URL")
	}
	if allowPrivate {
		return nil
	}
	host := strings.ToLower(u.Hostname())
	if host == "localhost" || strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".internal") {
		return fmt.Errorf("private/localhost webhook url blocked")
	}
	if ip := net.ParseIP(host); ip != nil {
		if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsUnspecified() {
			return fmt.Errorf("private IP webhook url blocked")
		}
	}
	return nil
}

// ValidatePublicURL is used at registration time (SSRF guard).
func ValidatePublicURL(raw string, allowPrivate bool) error {
	return validateURL(raw, allowPrivate)
}
