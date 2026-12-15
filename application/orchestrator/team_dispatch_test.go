package orchestrator

import (
	"strings"
	"testing"
	"time"

	dommsn "mosaic/domain/mission"
	domtm "mosaic/domain/team"
)

func roster() []domtm.MemberSpec {
	return []domtm.MemberSpec{
		{AgentID: "agt_lead", AgentVersionID: "agv_lead", Responsibility: "planning", Enabled: true},
		{AgentID: "agt_design", AgentVersionID: "agv_design", Responsibility: "design", Enabled: true},
		{AgentID: "agt_dev", AgentVersionID: "agv_dev", Responsibility: "develop", Enabled: true},
	}
}

func TestValidateLeadPlanDecline(t *testing.T) {
	doc, err := validateLeadPlan(leadPlanDoc{Declined: true, Reason: "no designer for a drawing task"}, roster(), "agt_lead")
	if err != nil {
		t.Fatal(err)
	}
	if !doc.Declined || doc.Reason == "" {
		t.Fatalf("decline not kept: %+v", doc)
	}
}

func TestValidateLeadPlanRejectsOutsiderCycleAndLead(t *testing.T) {
	if _, err := validateLeadPlan(leadPlanDoc{Nodes: []leadPlanNode{{
		Key: "draw", Title: "Draw", AgentID: "agt_other", Brief: "draw it",
	}}}, roster(), "agt_lead"); err == nil {
		t.Fatal("outsider agent must be rejected")
	}
	if _, err := validateLeadPlan(leadPlanDoc{Nodes: []leadPlanNode{{
		Key: "plan", Title: "Plan", AgentID: "agt_lead", Brief: "I will do it",
	}}}, roster(), "agt_lead"); err == nil {
		t.Fatal("lead must not take specialist work")
	}
	if _, err := validateLeadPlan(leadPlanDoc{Nodes: []leadPlanNode{
		{Key: "a", Title: "A", AgentID: "agt_design", Brief: "a", DependsOn: []string{"b"}},
		{Key: "b", Title: "B", AgentID: "agt_dev", Brief: "b", DependsOn: []string{"a"}},
	}}, roster(), "agt_lead"); err == nil {
		t.Fatal("cycle must be rejected")
	}
	nodes := make([]leadPlanNode, 0, 9)
	for i := 0; i < 9; i++ {
		nodes = append(nodes, leadPlanNode{Key: "t", Title: "T", AgentID: "agt_design", Brief: "b"})
	}
	if _, err := validateLeadPlan(leadPlanDoc{Nodes: nodes}, roster(), "agt_lead"); err == nil {
		t.Fatal("more than 8 nodes must be rejected")
	}
}

func TestMemberPromptOmitsLeadTranscript(t *testing.T) {
	leadRaw := leadDispatchMarker + "\nlong reasoning the member must not see"
	got := memberPrompt("draw the homepage", "\n\n### Upstream Team Outputs\n- [design]: sketch")
	if strings.Contains(got, leadRaw) || strings.Contains(got, leadDispatchMarker) {
		t.Fatalf("member prompt leaked the lead transcript: %s", got)
	}
	if !strings.Contains(got, "draw the homepage") || !strings.Contains(got, "sketch") {
		t.Fatalf("member prompt dropped brief or upstream: %s", got)
	}
}

func TestSynthesisRequiresEveryMemberOutput(t *testing.T) {
	items := []dommsn.WorkItem{
		{ID: "wi_a", ParentNodeKey: "stage_01_team", StageName: "design", Status: dommsn.WorkItemSucceeded},
		{ID: "wi_b", ParentNodeKey: "stage_01_team", StageName: "develop", Status: dommsn.WorkItemSucceeded},
		{ID: "wi_s", ParentNodeKey: "stage_01_team", StageName: synthesisStageName, Status: dommsn.WorkItemReady},
	}
	if err := missingMemberOutputs(items, map[string]string{"wi_a": "sketch"}, "stage_01_team"); err == nil {
		t.Fatal("missing develop output must fail synthesis")
	}
	if err := missingMemberOutputs(items, map[string]string{"wi_a": "sketch", "wi_b": "patch"}, "stage_01_team"); err != nil {
		t.Fatal(err)
	}
}

func TestBuildDispatchedItemsRewritesDownstreamToSynthesis(t *testing.T) {
	doc, err := validateLeadPlan(leadPlanDoc{Nodes: []leadPlanNode{
		{Key: "design", Title: "Design", AgentID: "agt_design", Brief: "draw"},
		{Key: "dev", Title: "Build", AgentID: "agt_dev", Brief: "code", DependsOn: []string{"design"}},
	}}, roster(), "agt_lead")
	if err != nil {
		t.Fatal(err)
	}
	items, err := buildDispatchedItems("org", "run", "stage_01_team", "agt_lead", "agv_lead", doc, map[string]string{
		"agt_design": "agv_design",
		"agt_dev":    "agv_dev",
	}, time.Unix(0, 0).UTC())
	if err != nil {
		t.Fatal(err)
	}
	if items[0].Item.Description != "draw" || strings.Contains(items[0].Item.Description, leadDispatchMarker) {
		t.Fatalf("member description = %q", items[0].Item.Description)
	}
	next, changed := replaceDepKey([]string{"stage_01_team"}, "stage_01_team", "stage_01_team/synthesis")
	if !changed || len(next) != 1 || next[0] != "stage_01_team/synthesis" {
		t.Fatalf("downstream dep = %+v changed=%v", next, changed)
	}
	if items[len(items)-1].Item.StageName != synthesisStageName {
		t.Fatalf("last item = %+v", items[len(items)-1].Item)
	}
}
