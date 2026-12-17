package feature_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"mosaic/tests"
)

type timezoneRegisterPayload struct {
	User struct {
		ID         string `json:"id"`
		Locale     string `json:"locale"`
		Timezone   string `json:"timezone"`
		Appearance string `json:"appearance"`
	} `json:"user"`
	Bootstrap struct {
		DefaultOrganizationID string `json:"default_organization_id"`
	} `json:"bootstrap"`
}

func TestV18TimezonePreference(t *testing.T) {
	client := tests.New(t)

	guest := tests.New(t)
	guest.GetJSON("/api/v1/auth/me/preferences").AssertStatus(http.StatusUnauthorized)
	guest.PatchJSON("/api/v1/auth/me/preferences", map[string]string{"timezone": "Asia/Shanghai"}).
		AssertStatus(http.StatusUnauthorized)
	guest.WithoutRedirects().Get("/preferences").AssertStatus(http.StatusFound)

	reg := client.PostJSON("/api/v1/auth/register", map[string]string{
		"name": "TZ User", "email": "tz@mosaic.dev", "password": "password123",
	}).AssertStatus(http.StatusCreated)
	var regData timezoneRegisterPayload
	if err := json.Unmarshal(decodeEnv(t, reg.Body).Data, &regData); err != nil {
		t.Fatalf("decode register: %v body=%s", err, reg.Body)
	}
	if regData.User.Locale != "zh-CN" || regData.User.Timezone != "UTC" || regData.User.Appearance != "auto" {
		t.Fatalf("register defaults locale=%q timezone=%q appearance=%q", regData.User.Locale, regData.User.Timezone, regData.User.Appearance)
	}
	scoped := client.WithHeader("X-Organization-ID", regData.Bootstrap.DefaultOrganizationID)
	scoped.Get("/preferences").AssertOK().AssertInertia("Preferences/Index")

	prefs := scoped.GetJSON("/api/v1/auth/me/preferences").AssertOK()
	if !strings.Contains(prefs.Body, `"locale":"zh-CN"`) || !strings.Contains(prefs.Body, `"timezone":"UTC"`) || !strings.Contains(prefs.Body, `"appearance":"auto"`) {
		t.Fatalf("default preferences: %s", prefs.Body)
	}
	me := scoped.GetJSON("/api/v1/auth/me").AssertOK()
	if !strings.Contains(me.Body, `"timezone":"UTC"`) || !strings.Contains(me.Body, `"appearance":"auto"`) {
		t.Fatalf("/auth/me missing timezone/appearance: %s", me.Body)
	}

	// PATCH only timezone keeps locale.
	patched := scoped.PatchJSON("/api/v1/auth/me/preferences", map[string]string{"timezone": "Asia/Shanghai"}).AssertOK()
	if !strings.Contains(patched.Body, `"locale":"zh-CN"`) || !strings.Contains(patched.Body, `"timezone":"Asia/Shanghai"`) {
		t.Fatalf("timezone patch response: %s", patched.Body)
	}
	// PATCH only locale keeps timezone and appearance.
	localePatched := scoped.PatchJSON("/api/v1/auth/me/preferences", map[string]string{"locale": "en-US"}).AssertOK()
	if !strings.Contains(localePatched.Body, `"locale":"en-US"`) || !strings.Contains(localePatched.Body, `"timezone":"Asia/Shanghai"`) || !strings.Contains(localePatched.Body, `"appearance":"auto"`) {
		t.Fatalf("locale patch response: %s", localePatched.Body)
	}
	// PATCH only appearance keeps locale and timezone.
	appearancePatched := scoped.PatchJSON("/api/v1/auth/me/preferences", map[string]string{"appearance": "dark"}).AssertOK()
	if !strings.Contains(appearancePatched.Body, `"locale":"en-US"`) || !strings.Contains(appearancePatched.Body, `"timezone":"Asia/Shanghai"`) || !strings.Contains(appearancePatched.Body, `"appearance":"dark"`) {
		t.Fatalf("appearance patch response: %s", appearancePatched.Body)
	}
	// Empty body and invalid values are rejected.
	scoped.PatchJSON("/api/v1/auth/me/preferences", map[string]any{}).AssertStatus(http.StatusBadRequest)
	for _, bad := range []string{"Mars/Olympus", "Local", "asia/shanghai"} {
		res := scoped.PatchJSON("/api/v1/auth/me/preferences", map[string]string{"timezone": bad}).AssertStatus(http.StatusBadRequest)
		env := decodeEnv(t, res.Body)
		if env.Code != 20001 {
			t.Fatalf("timezone %q: code=%d, want 20001", bad, env.Code)
		}
	}
	for _, bad := range []string{"sepia", "system-dark"} {
		res := scoped.PatchJSON("/api/v1/auth/me/preferences", map[string]string{"appearance": bad}).AssertStatus(http.StatusBadRequest)
		env := decodeEnv(t, res.Body)
		if env.Code != 20001 {
			t.Fatalf("appearance %q: code=%d, want 20001", bad, env.Code)
		}
	}
	// Whitespace resets to defaults.
	reset := scoped.PatchJSON("/api/v1/auth/me/preferences", map[string]string{"timezone": "   "}).AssertOK()
	if !strings.Contains(reset.Body, `"timezone":"UTC"`) || !strings.Contains(reset.Body, `"appearance":"dark"`) {
		t.Fatalf("blank timezone reset response: %s", reset.Body)
	}
	resetAppearance := scoped.PatchJSON("/api/v1/auth/me/preferences", map[string]string{"appearance": "   "}).AssertOK()
	if !strings.Contains(resetAppearance.Body, `"appearance":"auto"`) {
		t.Fatalf("blank appearance reset response: %s", resetAppearance.Body)
	}
	scoped.PatchJSON("/api/v1/auth/me/preferences", map[string]string{"timezone": "Europe/London"}).AssertOK()
	scoped.PatchJSON("/api/v1/auth/me/preferences", map[string]string{"appearance": "dark"}).AssertOK()

	// Persists across logout/login (user-scoped, not tenant-scoped).
	scoped.PostJSON("/api/v1/auth/logout", map[string]any{}).AssertOK()
	client.PostJSON("/api/v1/auth/login", map[string]string{"email": "tz@mosaic.dev", "password": "password123"}).AssertOK()
	afterLogin := client.WithHeader("X-Organization-ID", regData.Bootstrap.DefaultOrganizationID).GetJSON("/api/v1/auth/me/preferences").AssertOK()
	if !strings.Contains(afterLogin.Body, `"locale":"en-US"`) || !strings.Contains(afterLogin.Body, `"timezone":"Europe/London"`) || !strings.Contains(afterLogin.Body, `"appearance":"dark"`) {
		t.Fatalf("preferences not persisted across login: %s", afterLogin.Body)
	}
	// Root template receives the account appearance for first paint.
	page := client.WithHeader("X-Organization-ID", regData.Bootstrap.DefaultOrganizationID).Get("/preferences").AssertOK()
	if !strings.Contains(page.Body, `var serverMode = "dark"`) {
		t.Fatalf("preferences page missing server appearance bootstrap")
	}

	// Another user cannot influence this user's preferences (session user only).
	client.PostJSON("/api/v1/auth/logout", map[string]any{}).AssertOK()
	other := client.PostJSON("/api/v1/auth/register", map[string]string{
		"name": "TZ Other", "email": "tz-other@mosaic.dev", "password": "password123",
	}).AssertStatus(http.StatusCreated)
	var otherData timezoneRegisterPayload
	if err := json.Unmarshal(decodeEnv(t, other.Body).Data, &otherData); err != nil {
		t.Fatalf("decode other: %v", err)
	}
	otherScoped := client.WithHeader("X-Organization-ID", otherData.Bootstrap.DefaultOrganizationID)
	otherPrefs := otherScoped.GetJSON("/api/v1/auth/me/preferences").AssertOK()
	if !strings.Contains(otherPrefs.Body, `"timezone":"UTC"`) || !strings.Contains(otherPrefs.Body, `"appearance":"auto"`) {
		t.Fatalf("second user should have default timezone/appearance: %s", otherPrefs.Body)
	}
}
