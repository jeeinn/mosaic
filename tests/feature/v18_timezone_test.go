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
		ID       string `json:"id"`
		Locale   string `json:"locale"`
		Timezone string `json:"timezone"`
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

	reg := client.PostJSON("/api/v1/auth/register", map[string]string{
		"name": "TZ User", "email": "tz@mosaic.dev", "password": "password123",
	}).AssertStatus(http.StatusCreated)
	var regData timezoneRegisterPayload
	if err := json.Unmarshal(decodeEnv(t, reg.Body).Data, &regData); err != nil {
		t.Fatalf("decode register: %v body=%s", err, reg.Body)
	}
	if regData.User.Locale != "zh-CN" || regData.User.Timezone != "UTC" {
		t.Fatalf("register defaults locale=%q timezone=%q", regData.User.Locale, regData.User.Timezone)
	}
	scoped := client.WithHeader("X-Organization-ID", regData.Bootstrap.DefaultOrganizationID)

	prefs := scoped.GetJSON("/api/v1/auth/me/preferences").AssertOK()
	if !strings.Contains(prefs.Body, `"locale":"zh-CN"`) || !strings.Contains(prefs.Body, `"timezone":"UTC"`) {
		t.Fatalf("default preferences: %s", prefs.Body)
	}
	me := scoped.GetJSON("/api/v1/auth/me").AssertOK()
	if !strings.Contains(me.Body, `"timezone":"UTC"`) {
		t.Fatalf("/auth/me missing timezone: %s", me.Body)
	}

	// PATCH only timezone keeps locale.
	patched := scoped.PatchJSON("/api/v1/auth/me/preferences", map[string]string{"timezone": "Asia/Shanghai"}).AssertOK()
	if !strings.Contains(patched.Body, `"locale":"zh-CN"`) || !strings.Contains(patched.Body, `"timezone":"Asia/Shanghai"`) {
		t.Fatalf("timezone patch response: %s", patched.Body)
	}
	// PATCH only locale keeps timezone.
	localePatched := scoped.PatchJSON("/api/v1/auth/me/preferences", map[string]string{"locale": "en-US"}).AssertOK()
	if !strings.Contains(localePatched.Body, `"locale":"en-US"`) || !strings.Contains(localePatched.Body, `"timezone":"Asia/Shanghai"`) {
		t.Fatalf("locale patch response: %s", localePatched.Body)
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
	// Whitespace resets to UTC.
	reset := scoped.PatchJSON("/api/v1/auth/me/preferences", map[string]string{"timezone": "   "}).AssertOK()
	if !strings.Contains(reset.Body, `"timezone":"UTC"`) {
		t.Fatalf("blank timezone reset response: %s", reset.Body)
	}
	scoped.PatchJSON("/api/v1/auth/me/preferences", map[string]string{"timezone": "Europe/London"}).AssertOK()

	// Persists across logout/login (user-scoped, not tenant-scoped).
	scoped.PostJSON("/api/v1/auth/logout", map[string]any{}).AssertOK()
	client.PostJSON("/api/v1/auth/login", map[string]string{"email": "tz@mosaic.dev", "password": "password123"}).AssertOK()
	afterLogin := client.WithHeader("X-Organization-ID", regData.Bootstrap.DefaultOrganizationID).GetJSON("/api/v1/auth/me/preferences").AssertOK()
	if !strings.Contains(afterLogin.Body, `"locale":"en-US"`) || !strings.Contains(afterLogin.Body, `"timezone":"Europe/London"`) {
		t.Fatalf("preferences not persisted across login: %s", afterLogin.Body)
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
	if !strings.Contains(otherPrefs.Body, `"timezone":"UTC"`) {
		t.Fatalf("second user should have default timezone: %s", otherPrefs.Body)
	}
}
