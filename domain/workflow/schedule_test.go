package workflow

import "testing"

func TestPartitionReadyRunsIndependentRootsTogether(t *testing.T) {
	nodes := []WorkNode{
		{Key: "a"},
		{Key: "b"},
		{Key: "join", DependsOn: []string{"a", "b"}},
	}
	ready, waiting, blocked := PartitionReady(nodes, map[string]bool{}, map[string]bool{})
	if len(ready) != 2 || ready[0].Key != "a" || ready[1].Key != "b" {
		t.Fatalf("roots = %+v", ready)
	}
	if len(waiting) != 1 || waiting[0].Key != "join" || len(blocked) != 0 {
		t.Fatalf("waiting=%+v blocked=%+v", waiting, blocked)
	}

	ready, waiting, blocked = PartitionReady(waiting, map[string]bool{"a": true}, map[string]bool{"b": true})
	if len(ready) != 0 || len(waiting) != 0 || len(blocked) != 1 || blocked[0].Key != "join" {
		t.Fatalf("join must stay unstarted when one branch failed: ready=%+v waiting=%+v blocked=%+v", ready, waiting, blocked)
	}
}

func TestPartitionReadyKeepsALinearChain(t *testing.T) {
	nodes := []WorkNode{
		{Key: "a"},
		{Key: "b", DependsOn: []string{"a"}},
	}
	ready, waiting, _ := PartitionReady(nodes, map[string]bool{}, map[string]bool{})
	if len(ready) != 1 || ready[0].Key != "a" || len(waiting) != 1 {
		t.Fatalf("ready=%+v waiting=%+v", ready, waiting)
	}
}
