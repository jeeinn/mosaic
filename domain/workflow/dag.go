package workflow

import (
	"errors"
	"fmt"
	"sort"
	"strings"

	"mosaic/domain/shared"
)

var (
	ErrEmptyPlan           = fmt.Errorf("%w: mission plan has no nodes", shared.ErrInvalidArgument)
	ErrDuplicateNodeKey    = fmt.Errorf("%w: duplicate DAG node key", shared.ErrInvalidArgument)
	ErrUnknownDependency   = fmt.Errorf("%w: unknown DAG dependency", shared.ErrInvalidArgument)
	ErrDAGCycle            = fmt.Errorf("%w: DAG contains a dependency cycle", shared.ErrInvalidArgument)
	ErrMissingStage        = fmt.Errorf("%w: missing required workflow stage", shared.ErrInvalidArgument)
	ErrUnauthorizedAgent   = fmt.Errorf("%w: plan references agent outside frozen team", shared.ErrInvalidArgument)
	ErrPlanExceedsMaxNodes = fmt.Errorf("%w: plan exceeds maximum node count", shared.ErrInvalidArgument)
)

// ValidatePlan enforces Mosaic's DAG invariants (ARCHITECTURE.md §5.1, AC-04):
//   - Non-empty, bounded node count, unique keys
//   - All dependencies exist and contain no cycles (Kahn topological sort)
//   - Every required WorkflowVersion stage is covered
//   - Every assigned AgentID belongs to the frozen TeamVersion's enabled members
//
// Returns nodes in deterministic topological order.
func ValidatePlan(plan MissionPlan, stages []StageSpec, allowedAgentIDs map[string]bool, maxNodes int) ([]PlanNode, error) {
	if len(plan.Nodes) == 0 {
		return nil, ErrEmptyPlan
	}
	if maxNodes <= 0 {
		maxNodes = 32
	}
	if len(plan.Nodes) > maxNodes {
		return nil, fmt.Errorf("%w (%d > %d)", ErrPlanExceedsMaxNodes, len(plan.Nodes), maxNodes)
	}

	nodeMap := make(map[string]PlanNode, len(plan.Nodes))
	coveredStages := make(map[string]bool)

	for _, n := range plan.Nodes {
		key := strings.TrimSpace(n.Key)
		if key == "" {
			return nil, fmt.Errorf("%w: empty node key", shared.ErrInvalidArgument)
		}
		if _, dup := nodeMap[key]; dup {
			return nil, fmt.Errorf("%w: %s", ErrDuplicateNodeKey, key)
		}
		if strings.TrimSpace(n.Title) == "" {
			return nil, fmt.Errorf("%w: node %s missing title", shared.ErrInvalidArgument, key)
		}
		if len(allowedAgentIDs) > 0 && !allowedAgentIDs[n.AgentID] {
			return nil, fmt.Errorf("%w: node %s references agent %s", ErrUnauthorizedAgent, key, n.AgentID)
		}
		nodeMap[key] = n
		if st := strings.TrimSpace(strings.ToLower(n.Stage)); st != "" {
			coveredStages[st] = true
		}
	}

	// Verify required workflow stages are all covered
	for _, st := range stages {
		if st.Required {
			name := strings.TrimSpace(strings.ToLower(st.Name))
			if name != "" && !coveredStages[name] {
				return nil, fmt.Errorf("%w: %s", ErrMissingStage, st.Name)
			}
		}
	}

	// Build adjacency & in-degree for Kahn topological sort
	inDegree := make(map[string]int, len(nodeMap))
	dependents := make(map[string][]string, len(nodeMap))
	for key := range nodeMap {
		inDegree[key] = 0
	}

	for _, n := range plan.Nodes {
		seenDep := make(map[string]bool, len(n.DependsOn))
		for _, dep := range n.DependsOn {
			dep = strings.TrimSpace(dep)
			if dep == "" {
				continue
			}
			if dep == n.Key {
				return nil, fmt.Errorf("%w: self-dependency on %s", ErrDAGCycle, n.Key)
			}
			if _, ok := nodeMap[dep]; !ok {
				return nil, fmt.Errorf("%w: node %s depends on missing %s", ErrUnknownDependency, n.Key, dep)
			}
			if !seenDep[dep] {
				seenDep[dep] = true
				inDegree[n.Key]++
				dependents[dep] = append(dependents[dep], n.Key)
			}
		}
	}

	var ready []string
	for k, deg := range inDegree {
		if deg == 0 {
			ready = append(ready, k)
		}
	}
	sort.Strings(ready)

	ordered := make([]PlanNode, 0, len(nodeMap))
	for len(ready) > 0 {
		cur := ready[0]
		ready = ready[1:]
		ordered = append(ordered, nodeMap[cur])

		nextKeys := dependents[cur]
		sort.Strings(nextKeys)
		for _, nxt := range nextKeys {
			inDegree[nxt]--
			if inDegree[nxt] == 0 {
				ready = append(ready, nxt)
			}
		}
		sort.Strings(ready)
	}

	if len(ordered) != len(nodeMap) {
		return nil, ErrDAGCycle
	}
	return ordered, nil
}

// WorkNode is one schedulable step. DependsOn holds other node keys.
type WorkNode struct {
	Key       string
	DependsOn []string
}

// PartitionReady splits nodes into those whose dependencies are done, those still
// waiting, and those blocked because a dependency failed. A single worker runs
// the ready set one by one; a failed sibling must not cancel the rest of that set.
func PartitionReady(nodes []WorkNode, succeeded, failed map[string]bool) (ready, waiting, blocked []WorkNode) {
	for _, n := range nodes {
		depFailed := false
		waitingOn := false
		for _, dep := range n.DependsOn {
			dep = strings.TrimSpace(dep)
			if dep == "" {
				continue
			}
			if failed[dep] {
				depFailed = true
				break
			}
			if !succeeded[dep] {
				waitingOn = true
			}
		}
		switch {
		case depFailed:
			blocked = append(blocked, n)
		case waitingOn:
			waiting = append(waiting, n)
		default:
			ready = append(ready, n)
		}
	}
	return ready, waiting, blocked
}

// IsDAGError reports whether err is a DAG validation error.
func IsDAGError(err error) bool {
	return errors.Is(err, ErrEmptyPlan) ||
		errors.Is(err, ErrDuplicateNodeKey) ||
		errors.Is(err, ErrUnknownDependency) ||
		errors.Is(err, ErrDAGCycle) ||
		errors.Is(err, ErrMissingStage) ||
		errors.Is(err, ErrUnauthorizedAgent) ||
		errors.Is(err, ErrPlanExceedsMaxNodes)
}
