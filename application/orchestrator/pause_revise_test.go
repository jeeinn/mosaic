package orchestrator

import (
	"testing"

	dommsn "mosaic/domain/mission"
)

func TestShouldPauseAfterTeamSynthesisOnly(t *testing.T) {
	lead := dommsn.WorkItem{NodeKey: "stage_01_team", TeamVersionID: "tmv_1", PauseAfter: true, Status: dommsn.WorkItemSucceeded}
	member := dommsn.WorkItem{NodeKey: "stage_01_team/design", ParentNodeKey: "stage_01_team", Status: dommsn.WorkItemSucceeded}
	synth := dommsn.WorkItem{NodeKey: "stage_01_team/synthesis", ParentNodeKey: "stage_01_team", StageName: synthesisStageName, Status: dommsn.WorkItemSucceeded}
	items := []dommsn.WorkItem{lead, member, synth}
	if shouldPauseAfter(lead, items) {
		t.Fatal("lead dispatch must not pause the run")
	}
	if shouldPauseAfter(member, items) {
		t.Fatal("team member must not pause the run")
	}
	if !shouldPauseAfter(synth, items) {
		t.Fatal("synthesis should pause when the outer stage asked for it")
	}
}
