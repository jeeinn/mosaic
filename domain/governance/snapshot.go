package governance

// ConfigSnapshotV1 is the canonical configuration payload hashed into
// config_snapshot_hash (DOMAIN-MODEL.md §6.1). schema_version 1 always includes
// context.manifest_hash; V1.6-B fills that hash without changing the shape.
// Runs written before this version omit the field and stay version 0.
func ConfigSnapshotV1(workflowVersionID, workflowHash, teamVersionID, teamHash string, agentVersionIDs []string, plan any, manifestHash string) map[string]any {
	return map[string]any{
		"schema_version":      1,
		"workflow_version_id": workflowVersionID,
		"workflow_hash":       workflowHash,
		"team_version_id":     teamVersionID,
		"team_hash":           teamHash,
		"agent_version_ids":   agentVersionIDs,
		"plan_snapshot":       plan,
		"context": map[string]any{
			"manifest_hash": manifestHash,
		},
	}
}
