package feature_test

import (
	"encoding/json"
	"net/http"
	"testing"

	"mosaic/tests"
)

func TestV12RunStreamIncrementalAndIsolation(t *testing.T) {
	client := tests.New(t)
	_ = registerUser(t, client, "StreamOwner", "stream-owner@mosaic.dev", "password123")

	// Submit a Quick Ask run
	ask := client.PostJSON("/api/v1/quick-ask", map[string]string{
		"prompt": "stream status verification",
	}).AssertStatus(http.StatusAccepted)
	var askOut struct {
		MissionRun struct {
			ID string `json:"id"`
		} `json:"mission_run"`
	}
	_ = json.Unmarshal(decodeEnv(t, ask.Body).Data, &askOut)
	runID := askOut.MissionRun.ID

	// 1. Initial stream fetch returns changed=true with cursor and execution summary
	s1 := client.GetJSON("/api/v1/mission-runs/" + runID + "/stream").AssertOK()
	var snap1 struct {
		Cursor     string `json:"cursor"`
		Changed    bool   `json:"changed"`
		IsTerminal bool   `json:"is_terminal"`
		MissionRun *struct {
			ID     string `json:"id"`
			Status string `json:"status"`
		} `json:"mission_run"`
	}
	_ = json.Unmarshal(decodeEnv(t, s1.Body).Data, &snap1)
	if !snap1.Changed || snap1.Cursor == "" || snap1.MissionRun == nil || snap1.MissionRun.ID != runID {
		t.Fatalf("expected initial stream snapshot with cursor, got %+v", snap1)
	}

	// 2. Incremental poll with ?since=<cursor> short-circuits with changed=false
	s2 := client.GetJSON("/api/v1/mission-runs/" + runID + "/stream?since=" + snap1.Cursor).AssertOK()
	var snap2 struct {
		Cursor  string `json:"cursor"`
		Changed bool   `json:"changed"`
	}
	_ = json.Unmarshal(decodeEnv(t, s2.Body).Data, &snap2)
	if snap2.Changed || snap2.Cursor != snap1.Cursor {
		t.Fatalf("expected unchanged incremental response, got %+v", snap2)
	}

	// 3. Negative: cancelling an already terminal (completed) run is rejected by state machine + CAS
	if snap1.IsTerminal {
		client.PostJSON("/api/v1/mission-runs/"+runID+"/cancel", map[string]string{
			"reason": "too late",
		}).AssertStatus(http.StatusConflict)
	}

	// 4. Negative: cross-tenant stream subscription is rejected (404)
	client.PostJSON("/api/v1/auth/logout", nil).AssertOK()
	_ = registerUser(t, client, "StreamOther", "stream-other@mosaic.dev", "password123")
	client.GetJSON("/api/v1/mission-runs/" + runID + "/stream").AssertStatus(http.StatusNotFound)
}
