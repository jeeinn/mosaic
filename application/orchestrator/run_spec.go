package orchestrator

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	domagt "mosaic/domain/agent"
	domgov "mosaic/domain/governance"
	dommsn "mosaic/domain/mission"
	"mosaic/domain/shared"
	"mosaic/domain/tenancy"
	domwf "mosaic/domain/workflow"
)

const runSpecSchemaVersion = 2

// FrozenAgentSpec is the resolved live Agent configuration used for one work item step.
// It is loaded fresh from the Agent row when the node starts so edits take effect immediately.
type FrozenAgentSpec struct {
	AgentID         string          `json:"agent_id"`
	AgentVersionID  string          `json:"agent_version_id"` // legacy field; holds Agent.ID
	Instructions    string          `json:"instructions"`
	Policies        domagt.Policies `json:"policies"`
	ModelProviderID string          `json:"model_provider_id,omitempty"`
	ModelName       string          `json:"model_name,omitempty"`
	Responsibility  string          `json:"responsibility,omitempty"`
}

// RunSpec is the immutable submission-time execution planning snapshot.
// Agent/Team/Workflow are de-versioned: execution reads the live Agent row at
// each node, so edits apply immediately to running pipelines.
type RunSpec struct {
	SchemaVersion      int               `json:"schema_version"`
	MissionID          string            `json:"mission_id"`
	ProjectID          string            `json:"project_id"`
	Goal               string            `json:"goal"`
	WorkflowTemplateID string            `json:"workflow_template_id"`
	Stages             []domwf.StageSpec `json:"stages"`
	Plan               domwf.MissionPlan `json:"plan"`
	PolicyOverride     *domagt.Policies  `json:"policy_override,omitempty"`
	ModelProviderID    string            `json:"model_provider_id,omitempty"`
}

type runSpecInput struct {
	MissionID          string
	MissionRunID       string
	ProjectID          string
	Goal               string
	WorkflowTemplateID string
	Stages             []domwf.StageSpec
	Plan               domwf.MissionPlan
	PolicyOverride     domagt.Policies
	ModelProviderID    string
	Now                time.Time
}

func encodeJSONField(v any) (string, error) {
	_, canonical, err := shared.PayloadHash(v)
	if err != nil {
		return "", err
	}
	return string(canonical), nil
}

func (s *Service) freezeRunSpec(ctx context.Context, tc tenancy.TenantContext, in runSpecInput) (domgov.RunSpec, error) {
	var overridePtr *domagt.Policies
	normalized := normalizePolicyOverride(in.PolicyOverride)
	if normalized.MaxDurationSec > 0 || normalized.MaxTokens > 0 || normalized.MaxIterations > 0 || normalized.MaxToolCalls > 0 {
		overridePtr = &normalized
	}
	spec := RunSpec{
		SchemaVersion:      runSpecSchemaVersion,
		MissionID:          in.MissionID,
		ProjectID:          in.ProjectID,
		Goal:               in.Goal,
		WorkflowTemplateID: in.WorkflowTemplateID,
		Stages:             in.Stages,
		Plan:               in.Plan,
		PolicyOverride:     overridePtr,
		ModelProviderID:    in.ModelProviderID,
	}
	_, canonical, err := shared.PayloadHash(spec)
	if err != nil {
		return domgov.RunSpec{}, err
	}
	specHash, _, err := shared.PayloadHash(spec)
	if err != nil {
		return domgov.RunSpec{}, err
	}
	return domgov.RunSpec{
		ID:             shared.NewID(shared.PrefixRunSpec),
		OrganizationID: tc.OrganizationID,
		MissionRunID:   in.MissionRunID,
		SpecJSON:       string(canonical),
		SpecHash:       specHash,
		CreatedAt:      in.Now,
	}, nil
}

func (s *Service) findRunSpec(ctx context.Context, tc tenancy.TenantContext, missionRunID string) (RunSpec, bool, error) {
	rec, err := s.evidence.FindRunSpec(ctx, tc, missionRunID)
	if err != nil {
		if errors.Is(err, shared.ErrNotFound) {
			return RunSpec{}, false, nil
		}
		return RunSpec{}, false, err
	}
	var spec RunSpec
	if err := json.Unmarshal([]byte(rec.SpecJSON), &spec); err != nil {
		return RunSpec{}, false, err
	}
	return spec, true, nil
}

func (s *Service) persistRunSpec(ctx context.Context, tc tenancy.TenantContext, spec domgov.RunSpec) error {
	return s.evidence.CreateRunSpec(ctx, tc, spec)
}

func (s *Service) validatePlanWithFrozenSpec(members []interface{}, stages []domwf.StageSpec, plan domwf.MissionPlan) ([]domwf.PlanNode, error) {
	var agentStages []domwf.StageSpec
	for _, st := range stages {
		if domwf.IsApprovalStage(st) {
			continue
		}
		agentStages = append(agentStages, st)
	}
	allowed := map[string]bool{}
	for _, st := range stages {
		if st.AgentID != "" {
			allowed[st.AgentID] = true
		}
	}
	for _, n := range plan.Nodes {
		if n.AgentID != "" {
			allowed[n.AgentID] = true
		}
	}
	return domwf.ValidatePlan(plan, agentStages, allowed, 32)
}

// runWorkSpecAgent resolves the live Agent row at node execution time and merges
// the per-run guardrail override (if any). This is what makes edits to an agent
// take effect immediately when a running pipeline reaches an agent node.
func (s *Service) runWorkSpecAgent(ctx context.Context, tc tenancy.TenantContext, wi dommsn.WorkItem, spec RunSpec, ok bool) (FrozenAgentSpec, error) {
	agentID := wi.AgentID
	if agentID == "" {
		agentID = wi.AgentVersionID // legacy rows stored agent id here after de-versioning
	}
	agt, err := s.agents.FindByID(ctx, tc, agentID)
	if err != nil {
		return FrozenAgentSpec{}, err
	}
	var policies domagt.Policies
	_ = json.Unmarshal([]byte(agt.PoliciesJSON), &policies)
	policies = policies.WithDefaults()
	if ok && spec.PolicyOverride != nil {
		policies = mergePolicyOverride(policies, *spec.PolicyOverride)
	}
	return FrozenAgentSpec{
		AgentID:         agt.ID,
		AgentVersionID:  agt.ID,
		Instructions:    agt.Instructions,
		Policies:        policies,
		ModelProviderID: agt.ModelProviderID,
		ModelName:       agt.ModelName,
	}, nil
}

func clampPositive(v, max int) int {
	if v <= 0 {
		return 0
	}
	if v > max {
		return max
	}
	return v
}

// normalizePolicyOverride keeps only server-enforceable numeric guardrails and clamps
// them to the hard ceilings. Client-supplied allowed_tools are always discarded.
func normalizePolicyOverride(p domagt.Policies) domagt.Policies {
	return domagt.Policies{
		MaxDurationSec: clampPositive(p.MaxDurationSec, 600),
		MaxTokens:      clampPositive(p.MaxTokens, 64000),
		MaxIterations:  clampPositive(p.MaxIterations, 32),
		MaxToolCalls:   clampPositive(p.MaxToolCalls, 32),
	}
}

func mergePolicyOverride(base, override domagt.Policies) domagt.Policies {
	if override.MaxDurationSec > base.MaxDurationSec {
		base.MaxDurationSec = override.MaxDurationSec
		if base.MaxDurationSec > 600 {
			base.MaxDurationSec = 600
		}
	}
	if override.MaxTokens > base.MaxTokens {
		base.MaxTokens = override.MaxTokens
		if base.MaxTokens > 64000 {
			base.MaxTokens = 64000
		}
	}
	if override.MaxIterations > base.MaxIterations {
		base.MaxIterations = override.MaxIterations
		if base.MaxIterations > 32 {
			base.MaxIterations = 32
		}
	}
	if override.MaxToolCalls > base.MaxToolCalls {
		base.MaxToolCalls = override.MaxToolCalls
		if base.MaxToolCalls > 32 {
			base.MaxToolCalls = 32
		}
	}
	return base
}
