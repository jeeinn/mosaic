package migrations

import "go.laravel.com/db"

var All = []db.Migration{
	{Name: "0001_01_01_000000_create_users_table", Run: createUsersTable},
	{Name: "0001_01_01_000001_create_sessions_table", Run: createSessionsTable},
	{Name: "0001_01_01_000002_create_cache_table", Run: createCacheTable},
	{Name: "0001_01_01_000003_create_jobs_table", Run: createJobsTable},
	{Name: "0001_01_01_000004_create_workflow_tables", Run: createWorkflowTables},
	{Name: "2026_12_11_000010_create_tenancy_tables", Run: createTenancyTables},
	{Name: "2026_12_11_000011_create_governance_tables", Run: createGovernanceTables},
	{Name: "2026_12_11_000020_create_agent_and_mission_tables", Run: createAgentAndMissionTables},
	{Name: "2026_12_11_000025_create_evidence_ledger_tables", Run: createEvidenceLedgerTables},
	{Name: "2026_12_11_000030_create_workflow_team_tables", Run: createWorkflowTeamTables},
	{Name: "2026_12_11_000040_create_reliability_governance_tables", Run: createReliabilityGovernanceTables},
	{Name: "2026_12_11_000050_create_project_repos_table", Run: createProjectReposTable},
	{Name: "2026_12_12_000060_create_webhook_tables", Run: createWebhookTables},
	{Name: "2026_12_14_000070_add_orchestration_status", Run: addOrchestrationStatus},
	{Name: "2026_12_14_000080_add_agent_version_model_provider", Run: addAgentVersionModelProvider},
	{Name: "2026_12_14_000090_add_project_repo_secret", Run: addProjectRepoSecret},
	{Name: "2026_12_14_000100_create_deploy_credentials", Run: createDeployCredentials},
	{Name: "2026_12_14_000110_add_mission_workflow_template", Run: addMissionWorkflowTemplate},
	{Name: "2026_12_14_000120_fix_sessions_user_id_text", Run: fixSessionsUserIDText},
	{Name: "2026_12_14_000130_add_integrity_check_async_columns", Run: addIntegrityCheckAsyncColumns},
	{Name: "2026_12_14_000140_add_work_item_stage_role", Run: addWorkItemStageRole},
	{Name: "2026_12_15_000150_create_context_tables", Run: createContextTables},
	{Name: "2026_12_15_000160_add_project_status", Run: addProjectStatus},
	{Name: "2026_12_15_000170_add_user_locale", Run: addUserLocale},
	{Name: "2026_12_15_000180_add_seed_keys", Run: addSeedKeys},
	{Name: "2026_12_15_000190_add_team_lead_dispatch", Run: addTeamLeadDispatch},
	{Name: "2026_12_16_000200_add_stage_pause_and_revisions", Run: addStagePauseAndRevisions},
}
