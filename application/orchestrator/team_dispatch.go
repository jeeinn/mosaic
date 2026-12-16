package orchestrator

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	domgov "mosaic/domain/governance"
	dommsn "mosaic/domain/mission"
	"mosaic/domain/shared"
	domtm "mosaic/domain/team"
	"mosaic/domain/tenancy"
	domwf "mosaic/domain/workflow"
)

const (
	leadDispatchMarker  = "TEAM_LEAD_DISPATCH"
	leadSynthesisMarker = "TEAM_LEAD_SYNTHESIS"
	maxLeadPlanNodes    = 8
	synthesisStageName  = "synthesis"
)

func pickLead(lead string, members []domtm.MemberSpec) (string, error) {
	lead = strings.TrimSpace(lead)
	var enabled []string
	for _, m := range members {
		if memberActive(m) {
			enabled = append(enabled, m.AgentID)
		}
	}
	if len(enabled) == 0 {
		return "", fmt.Errorf("%w: team has no enabled member", shared.ErrInvalidArgument)
	}
	if lead == "" {
		return enabled[0], nil
	}
	for _, id := range enabled {
		if id == lead {
			return lead, nil
		}
	}
	return "", fmt.Errorf("%w: lead %s is not an enabled member", shared.ErrInvalidArgument, lead)
}

func teamVersionPayload(lead string, members []domtm.MemberSpec) (string, []byte, error) {
	hash, _, err := shared.PayloadHash(map[string]any{
		"lead_agent_id": lead,
		"members":       members,
	})
	if err != nil {
		return "", nil, err
	}
	_, membersJSON, err := shared.PayloadHash(members)
	if err != nil {
		return "", nil, err
	}
	return hash, membersJSON, nil
}

type leadRosterMember struct {
	AgentID        string
	Responsibility string
	Instructions   string
	Tools          string
}

func leadDispatchPrompt(goal, leadID string, roster []leadRosterMember) string {
	var b strings.Builder
	b.WriteString(leadDispatchMarker)
	b.WriteString("\nYou are the team lead. Dispatch only. Do not produce specialist work.\n")
	b.WriteString("Mission goal: ")
	b.WriteString(strings.TrimSpace(goal))
	b.WriteString("\nLead: ")
	b.WriteString(leadID)
	b.WriteString("\nMembers:\n")
	for _, m := range roster {
		fmt.Fprintf(&b, "- id=%s responsibility=%s tools=%s\n  instructions: %s\n", m.AgentID, m.Responsibility, m.Tools, trimRunes(m.Instructions, 240))
	}
	b.WriteString("\nReturn JSON only. Either {\"declined\":true,\"reason\":\"...\"} when no member can do the work, or {\"nodes\":[{\"key\":\"...\",\"title\":\"...\",\"agent_id\":\"...\",\"depends_on\":[],\"brief\":\"...\",\"role\":\"research|report|writing|develop|test|review|other\"}]}.\n")
	b.WriteString("At most 8 nodes. agent_id must be a member and must not be the lead. Omit members the task does not need.\n")
	return b.String()
}

func trimRunes(s string, n int) string {
	s = strings.TrimSpace(s)
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	out := make([]rune, 0, n)
	for _, r := range s {
		if len(out) == n {
			break
		}
		out = append(out, r)
	}
	return string(out) + "…"
}

type leadPlanNode struct {
	Key       string   `json:"key"`
	Title     string   `json:"title"`
	AgentID   string   `json:"agent_id"`
	DependsOn []string `json:"depends_on"`
	Brief     string   `json:"brief"`
	Role      string   `json:"role"`
}

type leadPlanDoc struct {
	Declined bool           `json:"declined"`
	Reason   string         `json:"reason"`
	Nodes    []leadPlanNode `json:"nodes"`
}

func parseLeadPlan(raw string) (leadPlanDoc, error) {
	text := strings.TrimSpace(raw)
	if i := strings.Index(text, "```"); i >= 0 {
		text = text[i+3:]
		if strings.HasPrefix(text, "json") {
			text = strings.TrimPrefix(text, "json")
		}
		if j := strings.LastIndex(text, "```"); j >= 0 {
			text = text[:j]
		}
		text = strings.TrimSpace(text)
	}
	if i := strings.Index(text, "{"); i >= 0 {
		if j := strings.LastIndex(text, "}"); j > i {
			text = text[i : j+1]
		}
	}
	var doc leadPlanDoc
	if err := json.Unmarshal([]byte(text), &doc); err != nil {
		return leadPlanDoc{}, fmt.Errorf("%w: lead plan is not JSON", shared.ErrInvalidArgument)
	}
	return doc, nil
}

// validateLeadPlan checks a dispatch decision against the frozen roster.
// A decline is valid and returns err == nil with declined set.
func validateLeadPlan(doc leadPlanDoc, members []domtm.MemberSpec, leadID string) (leadPlanDoc, error) {
	if doc.Declined {
		if strings.TrimSpace(doc.Reason) == "" {
			return doc, fmt.Errorf("%w: decline requires a reason", shared.ErrInvalidArgument)
		}
		doc.Nodes = nil
		return doc, nil
	}
	if len(doc.Nodes) == 0 {
		return doc, fmt.Errorf("%w: lead plan has no nodes", shared.ErrInvalidArgument)
	}
	if len(doc.Nodes) > maxLeadPlanNodes {
		return doc, fmt.Errorf("%w: lead plan exceeds %d nodes", shared.ErrInvalidArgument, maxLeadPlanNodes)
	}
	allowed := map[string]bool{}
	for _, m := range members {
		if memberActive(m) && m.AgentID != leadID {
			allowed[m.AgentID] = true
		}
	}
	plan := domwf.MissionPlan{Nodes: make([]domwf.PlanNode, 0, len(doc.Nodes))}
	seen := map[string]bool{}
	for i, n := range doc.Nodes {
		key := strings.ToLower(strings.TrimSpace(n.Key))
		if key == "" {
			key = fmt.Sprintf("task_%02d", i+1)
		}
		if seen[key] {
			return doc, fmt.Errorf("%w: duplicate lead task %s", shared.ErrInvalidArgument, key)
		}
		seen[key] = true
		if strings.TrimSpace(n.Brief) == "" {
			return doc, fmt.Errorf("%w: lead task %s missing brief", shared.ErrInvalidArgument, key)
		}
		agentID := strings.TrimSpace(n.AgentID)
		if agentID == leadID {
			return doc, fmt.Errorf("%w: lead cannot assign specialist work to itself", shared.ErrInvalidArgument)
		}
		if !allowed[agentID] {
			return doc, fmt.Errorf("%w: lead task %s agent %s is not a member", shared.ErrInvalidArgument, key, agentID)
		}
		role := strings.ToLower(strings.TrimSpace(n.Role))
		if !domwf.IsValidStageRole(role) || role == "" {
			role = domwf.RoleOther
		}
		doc.Nodes[i].Key = key
		doc.Nodes[i].AgentID = agentID
		doc.Nodes[i].Role = role
		doc.Nodes[i].Brief = strings.TrimSpace(n.Brief)
		title := strings.TrimSpace(n.Title)
		if title == "" {
			title = key
		}
		doc.Nodes[i].Title = title
		deps := make([]string, 0, len(n.DependsOn))
		for _, d := range n.DependsOn {
			d = strings.ToLower(strings.TrimSpace(d))
			if d != "" {
				deps = append(deps, d)
			}
		}
		doc.Nodes[i].DependsOn = deps
		plan.Nodes = append(plan.Nodes, domwf.PlanNode{
			Key:       key,
			Title:     title,
			AgentID:   agentID,
			DependsOn: deps,
		})
	}
	if _, err := domwf.ValidatePlan(plan, nil, nil, maxLeadPlanNodes); err != nil {
		return doc, err
	}
	return doc, nil
}

type dispatchedItem struct {
	Item dommsn.WorkItem
	Deps []string
}

// buildDispatchedItems expands a validated lead plan into member work items plus one synthesis item.
// Member descriptions are the briefs only.
func buildDispatchedItems(orgID, runID, parentKey, leadID, leadVersionID string, doc leadPlanDoc, versions map[string]string, now time.Time) ([]dispatchedItem, error) {
	prefix := parentKey + "/"
	keySet := map[string]bool{}
	for _, n := range doc.Nodes {
		keySet[n.Key] = true
	}
	dependents := map[string]int{}
	out := make([]dispatchedItem, 0, len(doc.Nodes)+1)
	for i, n := range doc.Nodes {
		deps := make([]string, 0, len(n.DependsOn))
		for _, d := range n.DependsOn {
			if !keySet[d] {
				return nil, fmt.Errorf("%w: task %s depends on unknown %s", shared.ErrInvalidArgument, n.Key, d)
			}
			deps = append(deps, prefix+d)
			dependents[d]++
		}
		_, depJSON, _ := shared.PayloadHash(deps)
		st := dommsn.WorkItemPending
		if len(deps) == 0 {
			st = dommsn.WorkItemReady
		}
		out = append(out, dispatchedItem{
			Deps: deps,
			Item: dommsn.WorkItem{
				ID:             shared.NewID(shared.PrefixWorkItem),
				OrganizationID: orgID,
				MissionRunID:   runID,
				NodeKey:        prefix + n.Key,
				StageName:      n.Key,
				StageRole:      n.Role,
				Title:          n.Title,
				Description:    n.Brief,
				AgentID:        n.AgentID,
				AgentVersionID: versions[n.AgentID],
				DependsOnJSON:  string(depJSON),
				ParentNodeKey:  parentKey,
				Status:         st,
				Version:        1,
				Priority:       len(doc.Nodes) - i,
				CreatedAt:      now,
				UpdatedAt:      now,
			},
		})
	}
	var exits []string
	for _, n := range doc.Nodes {
		if dependents[n.Key] == 0 {
			exits = append(exits, prefix+n.Key)
		}
	}
	_, depJSON, _ := shared.PayloadHash(exits)
	out = append(out, dispatchedItem{
		Deps: exits,
		Item: dommsn.WorkItem{
			ID:             shared.NewID(shared.PrefixWorkItem),
			OrganizationID: orgID,
			MissionRunID:   runID,
			NodeKey:        prefix + synthesisStageName,
			StageName:      synthesisStageName,
			StageRole:      domwf.RoleOther,
			Title:          "收尾",
			Description:    leadSynthesisMarker + "\nAssemble member outputs only. Do not invent specialist content that members did not produce.",
			AgentID:        leadID,
			AgentVersionID: leadVersionID,
			DependsOnJSON:  string(depJSON),
			ParentNodeKey:  parentKey,
			Status:         dommsn.WorkItemPending,
			Version:        1,
			Priority:       0,
			CreatedAt:      now,
			UpdatedAt:      now,
		},
	})
	return out, nil
}

func replaceDepKey(deps []string, from, to string) ([]string, bool) {
	changed := false
	out := make([]string, 0, len(deps))
	seen := map[string]bool{}
	for _, d := range deps {
		if d == from {
			d = to
			changed = true
		}
		if d == "" || seen[d] {
			continue
		}
		seen[d] = true
		out = append(out, d)
	}
	return out, changed
}

// missingMemberOutputs fails synthesis when a planned member has no sealed output.
func missingMemberOutputs(items []dommsn.WorkItem, outputByID map[string]string, parentKey string) error {
	for _, item := range items {
		if item.ParentNodeKey != parentKey || item.StageName == synthesisStageName {
			continue
		}
		if item.Status != dommsn.WorkItemSucceeded || strings.TrimSpace(outputByID[item.ID]) == "" {
			return fmt.Errorf("%w: member %s has no output to assemble", shared.ErrInvalidArgument, item.StageName)
		}
	}
	return nil
}

func memberPrompt(brief, upstream string) string {
	return strings.TrimSpace(brief) + upstream
}

func (s *Service) workItemPrompt(ctx context.Context, tc tenancy.TenantContext, msn dommsn.Mission, run dommsn.MissionRun, wi dommsn.WorkItem, upstream string, items []dommsn.WorkItem, outputByID map[string]string) (string, error) {
	if wi.SupersedesWorkItemID != "" {
		if prev := strings.TrimSpace(outputByID[wi.SupersedesWorkItemID]); prev != "" {
			upstream = "\n\n### Previous output\n" + prev + upstream
		}
	}
	if wi.StageName == synthesisStageName && wi.ParentNodeKey != "" {
		if err := missingMemberOutputs(items, outputByID, wi.ParentNodeKey); err != nil {
			return "", err
		}
		return wi.Description + upstream, nil
	}
	if strings.TrimSpace(wi.TeamVersionID) != "" {
		return wi.Description + upstream, nil
	}
	if wi.ParentNodeKey != "" {
		prompt := memberPrompt(wi.Description, upstream)
		switch domwf.ResolveStageRole(wi.StageRole, wi.StageName) {
		case domwf.RoleReport:
			return "[Research] " + prompt, nil
		case domwf.RoleWriting:
			return "[Content] " + prompt, nil
		case domwf.RoleDevelop:
			listing, primaryDir, err := s.ensureProjectReposCloned(ctx, tc, msn.ProjectID, run.ID)
			if err != nil {
				return "", err
			}
			return "[Development] " + prompt + "\n\n### Read-only clones\n" + listing + "\n\n### Primary workdir (sandbox default)\n" + primaryDir, nil
		case domwf.RoleTest:
			listing, primaryDir, err := s.ensureProjectReposCloned(ctx, tc, msn.ProjectID, run.ID)
			if err != nil {
				return "", err
			}
			return "[Development Test] " + prompt + "\n\n### Read-only clones\n" + listing + "\n\n### Sandbox workdir (primary)\n" + primaryDir + "\nUse tool sandbox.test.run with command=go and args=[\"test\",\"./...\"] (or npm test / pytest). Do not push.", nil
		default:
			return prompt, nil
		}
	}

	promptText := fmt.Sprintf("Mission Goal: %s\nStage: %s\nTask: %s%s", msn.Goal, wi.StageName, wi.Description, upstream)
	switch domwf.ResolveStageRole(wi.StageRole, wi.StageName) {
	case domwf.RoleReport:
		promptText = "[Research] " + msn.Goal + upstream
	case domwf.RoleWriting:
		promptText = "[Content] " + msn.Goal + upstream
	case domwf.RoleDevelop:
		listing, primaryDir, err := s.ensureProjectReposCloned(ctx, tc, msn.ProjectID, run.ID)
		if err != nil {
			return "", err
		}
		promptText = "[Development] " + msn.Goal + upstream + "\n\n### Read-only clones\n" + listing + "\n\n### Primary workdir (sandbox default)\n" + primaryDir
	case domwf.RoleTest:
		listing, primaryDir, err := s.ensureProjectReposCloned(ctx, tc, msn.ProjectID, run.ID)
		if err != nil {
			return "", err
		}
		promptText = "[Development Test] " + msn.Goal + upstream + "\n\n### Read-only clones\n" + listing + "\n\n### Sandbox workdir (primary)\n" + primaryDir + "\nUse tool sandbox.test.run with command=go and args=[\"test\",\"./...\"] (or npm test / pytest). Do not push."
	}
	if block, err := s.contextPrompt(ctx, tc, run.ID); err != nil {
		return "", err
	} else if block != "" {
		promptText += "\n\n" + block
	}
	return promptText, nil
}

func (s *Service) prepareLeadDispatch(ctx context.Context, tc tenancy.TenantContext, wi dommsn.WorkItem, output string, now time.Time) ([]dispatchedItem, error) {
	ver, err := s.teams.FindVersionByID(ctx, tc, wi.TeamVersionID)
	if err != nil {
		return nil, err
	}
	var members []domtm.MemberSpec
	if err := json.Unmarshal([]byte(ver.MembersJSON), &members); err != nil {
		return nil, err
	}
	doc, err := parseLeadPlan(output)
	if err != nil {
		return nil, err
	}
	doc, err = validateLeadPlan(doc, members, ver.LeadAgentID)
	if err != nil {
		return nil, err
	}
	if doc.Declined {
		return nil, fmt.Errorf("%w: %s", shared.ErrInvalidArgument, strings.TrimSpace(doc.Reason))
	}
	versions := make(map[string]string, len(members))
	for _, m := range members {
		if memberActive(m) {
			versions[m.AgentID] = m.AgentVersionID
		}
	}
	return buildDispatchedItems(tc.OrganizationID, wi.MissionRunID, wi.NodeKey, ver.LeadAgentID, wi.AgentVersionID, doc, versions, now)
}

func (s *Service) persistLeadDispatch(ctx context.Context, tc tenancy.TenantContext, parentKey string, dispatched []dispatchedItem, now time.Time) error {
	items := make([]dommsn.WorkItem, 0, len(dispatched))
	for _, d := range dispatched {
		items = append(items, d.Item)
	}
	if err := s.missions.CreateWorkItems(ctx, tc, items); err != nil {
		return err
	}
	synthKey := parentKey + "/" + synthesisStageName
	existing, err := s.missions.ListWorkItemsByRun(ctx, tc, items[0].MissionRunID)
	if err != nil {
		return err
	}
	for _, item := range existing {
		if item.Status != dommsn.WorkItemPending {
			continue
		}
		var deps []string
		_ = json.Unmarshal([]byte(item.DependsOnJSON), &deps)
		next, changed := replaceDepKey(deps, parentKey, synthKey)
		if !changed {
			continue
		}
		_, raw, err := shared.PayloadHash(next)
		if err != nil {
			return err
		}
		if err := s.missions.UpdateWorkItemDepends(ctx, tc, item.ID, string(raw), now); err != nil {
			return err
		}
	}
	ids := make([]string, len(items))
	for i := range items {
		ids[i] = items[i].NodeKey
	}
	hash, canonical, err := shared.PayloadHash(map[string]any{
		"parent_node_key": parentKey,
		"node_keys":       ids,
	})
	if err != nil {
		return err
	}
	return s.appendEvidence(ctx, tc, items[0].MissionRunID, domgov.EvidenceTeamPlan, items[len(items)-1].ID, canonical, hash, now)
}
