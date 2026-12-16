export interface SystemInfo {
    name: string;
    version: string;
    milestone: string;
    request_id: string;
    timestamp: string;
}

export interface UserSummary {
    id: string;
    name: string;
    email: string;
    locale?: string;
    timezone?: string;
    appearance?: string;
}

export interface Organization {
    id: string;
    name: string;
}

export interface WorkspaceSummary {
    id: string;
    name: string;
}

export interface ProjectSummary {
    id: string;
    name: string;
    kind: string;
    workspace_id?: string;
    description?: string;
    status?: string;
    created_at?: string;
    updated_at?: string;
}

export interface ArtifactSummary {
    id: string;
    name: string;
    artifact_type: string;
    content_sha256: string;
    size_bytes: number;
    created_at?: string;
    mission_title?: string;
    project_name?: string;
}

export interface IntegrityReport {
    verified: boolean;
    config_snapshot_hash: string;
    head_chain_hash: string;
    checked_entries: number;
    checked_artifacts: number;
    issues: string[];
}

export interface WorkItemDetail {
    id: string;
    node_key?: string;
    stage_name?: string;
    title: string;
    description?: string;
    status: string;
    agent_id?: string;
    agent_version_id: string;
    parent_node_key?: string;
    team_version_id?: string;
    round?: number;
    supersedes_work_item_id?: string;
}

export interface ApprovalDetail {
    id: string;
    stage_name: string;
    status: string;
    is_final_gate: boolean;
    requested_reason: string;
    decision_note?: string;
}

export interface ExecutionDetail {
    id: string;
    work_item_id: string;
    status: string;
    model_provider: string;
    model_name: string;
    output_text: string;
    input_tokens: number;
    output_tokens: number;
    payload_hash?: string;
    error_message?: string;
}

export interface RunDetail {
    mission: { id: string; title: string; status: string };
    mission_run: {
        id: string;
        status: string;
        error_message?: string;
        agent_version_id?: string;
        team_version_id?: string;
        workflow_version_id?: string;
    };
    snapshot?: {
        workflow_version_id?: string;
        team_version_id?: string;
        agent_version_ids_json?: string;
        config_snapshot_hash?: string;
    };
    context?: RunContextView;
    integrity?: IntegrityReport;
    work_items: WorkItemDetail[];
    executions: ExecutionDetail[];
    artifacts: ArtifactSummary[];
    approvals?: ApprovalDetail[];
    pause_work_item_id?: string;
}

export interface MissionListItem {
    id: string;
    project_id: string;
    project_name?: string;
    project_kind?: string;
    workflow_template_id?: string;
    workflow_name?: string;
    team_id?: string;
    title: string;
    goal: string;
    status: string;
    created_at?: string;
    updated_at?: string;
    latest_run_id?: string;
    latest_run_status?: string;
    can_execute?: boolean;
}

export interface RunContextSource {
    source_type: string;
    source_id: string;
    label: string;
}

export interface RunContextView {
    manifest_hash: string;
    sources: RunContextSource[];
}

export interface MissionContextRef {
    id: string;
    source_type: string;
    source_id: string;
    label?: string;
}

export interface MissionDerivedFrom {
    id: string;
    source_mission_id: string;
    source_title?: string;
}

export interface MissionContextView {
    refs: MissionContextRef[];
    derived_from?: MissionDerivedFrom;
    has_derived_children?: boolean;
}

export interface SecretSummary {
    secret_id: string;
    name: string;
    provider_type: string;
    masked_preview: string;
    status: string;
}

export interface ModelProviderSummary {
    id: string;
    name: string;
    provider_type: string;
    base_url?: string;
    default_model: string;
    secret_id?: string;
    is_default: boolean;
    status: string;
}

export interface MemberRow {
    id: string;
    user_id: string;
    role: string;
}

export interface QuotaRow {
    max_mission_cost_micro_usd: number;
    daily_model_calls: number;
    max_concurrent_missions: number;
}

export interface AuditRow {
    id: string;
    action: string;
    target_type: string;
    result: string;
}

export interface AgentRow {
    id: string;
    name: string;
    description: string;
    status?: string;
}

export interface TeamRow {
    id: string;
    name: string;
    description: string;
    workspace_id?: string;
    status?: string;
}

export interface WorkflowRow {
    id: string;
    name: string;
    description: string;
    status?: string;
}

export interface ProjectRepoRow {
    id: string;
    project_id: string;
    clone_url: string;
    secret_id?: string;
    deploy_credential_id?: string;
    created_at?: string;
}

export interface DeployCredentialRow {
    id: string;
    scope_type: string;
    scope_id: string;
    name: string;
    public_key: string;
    fingerprint: string;
    host_fingerprint?: string;
    status: string;
    created_at?: string;
    updated_at?: string;
}

export interface ToolCatalogItem {
    name: string;
    description: string;
    required_permission?: string;
    has_side_effect?: boolean;
    requires_approval?: boolean;
}

export interface AgentVersionRow {
    id: string;
    version_number: number;
    instructions: string;
    model_name: string;
    model_provider_id?: string;
    policies_json: string;
}

export interface TeamVersionRow {
    id: string;
    version_number: number;
    members_json: string;
    lead_agent_id?: string;
}

export interface WorkflowVersionRow {
    id: string;
    version_number: number;
    stages_json: string;
}

export interface WebhookRow {
    id: string;
    url: string;
    secret_id: string;
    events: string[];
    status: string;
}

export interface IntegrityCheckSummary {
    id: string;
    status: string;
    checked_runs: number;
    verified_runs: number;
    tampered_runs: number;
    batch_size?: number;
    sleep_ms?: number;
    max_duration_ms?: number;
    scan_cursor?: string;
    issues_json?: string;
    started_at?: string;
    finished_at?: string;
    created_at: string;
}

export interface ProjectDocument {
    id: string;
    title: string;
    content: string;
    archived_at?: string;
    created_at?: string;
    updated_at?: string;
}

export interface DocumentVersion {
    id: string;
    document_id: string;
    project_id?: string;
    version_number: number;
    title: string;
    content: string;
    content_sha256: string;
    created_by_user_id?: string;
    created_at: string;
}

export interface ApiEnvelope<T = unknown> {
    code: number;
    message?: string;
    data?: T;
}

export interface AppPageProps {
    system: SystemInfo;
    user?: UserSummary;
    locale: string;
    timezone: string;
    appearance: string;
    active_organization_id?: string;
    active_workspace_id?: string;
}
