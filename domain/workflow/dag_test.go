package workflow_test

import (
	"errors"
	"testing"

	"mosaic/domain/workflow"
)

func TestValidatePlanDiamondDAGOrder(t *testing.T) {
	stages := []workflow.StageSpec{
		{Name: "research", Required: true},
		{Name: "analysis", Required: true},
		{Name: "report", Required: true},
	}
	allowed := map[string]bool{"agent_r": true, "agent_a": true, "agent_w": true}

	plan := workflow.MissionPlan{
		Nodes: []workflow.PlanNode{
			{Key: "report", Title: "Write Report", Stage: "report", AgentID: "agent_w", DependsOn: []string{"analysis"}},
			{Key: "research_a", Title: "Research A", Stage: "research", AgentID: "agent_r"},
			{Key: "research_b", Title: "Research B", Stage: "research", AgentID: "agent_r"},
			{Key: "analysis", Title: "Analyze", Stage: "analysis", AgentID: "agent_a", DependsOn: []string{"research_a", "research_b"}},
		},
	}

	ordered, err := workflow.ValidatePlan(plan, stages, allowed, 16)
	if err != nil {
		t.Fatalf("expected valid diamond DAG, got err: %v", err)
	}
	if len(ordered) != 4 {
		t.Fatalf("expected 4 ordered nodes, got %d", len(ordered))
	}
	if ordered[0].Key != "research_a" || ordered[1].Key != "research_b" || ordered[2].Key != "analysis" || ordered[3].Key != "report" {
		t.Fatalf("unexpected topological order: %+v", ordered)
	}
}

func TestValidatePlanRejectsCyclesMissingStageAndUnauthorizedAgentAC04(t *testing.T) {
	stages := []workflow.StageSpec{
		{Name: "research", Required: true},
		{Name: "report", Required: true},
	}
	allowed := map[string]bool{"agent_r": true, "agent_w": true}

	// 1. Cycle A -> B -> A
	_, err := workflow.ValidatePlan(workflow.MissionPlan{
		Nodes: []workflow.PlanNode{
			{Key: "a", Title: "A", Stage: "research", AgentID: "agent_r", DependsOn: []string{"b"}},
			{Key: "b", Title: "B", Stage: "report", AgentID: "agent_w", DependsOn: []string{"a"}},
		},
	}, stages, allowed, 16)
	if !errors.Is(err, workflow.ErrDAGCycle) {
		t.Fatalf("expected ErrDAGCycle, got %v", err)
	}

	// 2. Missing required stage ("report")
	_, err = workflow.ValidatePlan(workflow.MissionPlan{
		Nodes: []workflow.PlanNode{
			{Key: "a", Title: "A", Stage: "research", AgentID: "agent_r"},
		},
	}, stages, allowed, 16)
	if !errors.Is(err, workflow.ErrMissingStage) {
		t.Fatalf("expected ErrMissingStage, got %v", err)
	}

	// 3. Unauthorized agent outside frozen team
	_, err = workflow.ValidatePlan(workflow.MissionPlan{
		Nodes: []workflow.PlanNode{
			{Key: "a", Title: "A", Stage: "research", AgentID: "agent_intruder"},
			{Key: "b", Title: "B", Stage: "report", AgentID: "agent_w", DependsOn: []string{"a"}},
		},
	}, stages, allowed, 16)
	if !errors.Is(err, workflow.ErrUnauthorizedAgent) {
		t.Fatalf("expected ErrUnauthorizedAgent, got %v", err)
	}

	// 4. Unknown dependency
	_, err = workflow.ValidatePlan(workflow.MissionPlan{
		Nodes: []workflow.PlanNode{
			{Key: "a", Title: "A", Stage: "research", AgentID: "agent_r", DependsOn: []string{"nonexistent"}},
			{Key: "b", Title: "B", Stage: "report", AgentID: "agent_w", DependsOn: []string{"a"}},
		},
	}, stages, allowed, 16)
	if !errors.Is(err, workflow.ErrUnknownDependency) {
		t.Fatalf("expected ErrUnknownDependency, got %v", err)
	}
}
