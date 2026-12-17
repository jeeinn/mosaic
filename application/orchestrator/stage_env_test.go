package orchestrator

import (
	"testing"

	domwf "mosaic/domain/workflow"
)

func TestNormalizeStagesExplicitEnv(t *testing.T) {
	stages, err := normalizeStages([]domwf.StageSpec{{
		Name: "建设", StageRole: "other", AgentID: "agt_1",
		Env: &domwf.StageEnv{Sandbox: true, PushAfterApproval: true},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if stages[0].Env == nil || !stages[0].Env.CloneRepo || !stages[0].Env.Sandbox || !stages[0].Env.PushAfterApproval {
		t.Fatalf("env = %+v", stages[0].Env)
	}
	explicit, allowed := domwf.PushPolicy(stages)
	if !explicit || !allowed {
		t.Fatalf("push policy explicit=%v allowed=%v", explicit, allowed)
	}

	approval, err := normalizeStages([]domwf.StageSpec{{
		Name: "人工审批", RequiresApproval: true,
		Env: &domwf.StageEnv{CloneRepo: true},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if approval[0].Env != nil {
		t.Fatal("approval stage must not keep an environment")
	}

	legacy, err := normalizeStages([]domwf.StageSpec{{
		Name: "develop", StageRole: "develop", AgentID: "agt_1",
	}})
	if err != nil {
		t.Fatal(err)
	}
	if legacy[0].Env != nil {
		t.Fatal("legacy stage must keep a nil environment")
	}
	explicit, allowed = domwf.PushPolicy(legacy)
	if explicit || allowed {
		t.Fatalf("legacy push policy explicit=%v allowed=%v", explicit, allowed)
	}
}
