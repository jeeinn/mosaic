package feature_test

import (
	"net/http"
	"testing"

	"mosaic/tests"
)

func TestSettingsLogsPage(t *testing.T) {
	guest := tests.New(t)
	guest.WithoutRedirects().Get("/settings/logs").AssertStatus(http.StatusFound)

	client := tests.New(t)
	user := registerUser(t, client, "Logs Owner", "logs-owner@mosaic.dev", "password123")
	scoped := client.WithHeader("X-Organization-ID", user.Bootstrap.DefaultOrganizationID)
	scoped.Get("/settings").AssertOK().AssertInertia("Settings/Index")
	scoped.Get("/settings/logs").AssertOK().AssertInertia("Settings/Logs")
	scoped.Get("/preferences").AssertOK().AssertInertia("Preferences/Index")
}
