<script setup lang="ts">
import { onMounted, ref } from 'vue';

interface SystemInfo {
    name: string;
    version: string;
    milestone: string;
    request_id: string;
    timestamp: string;
}

interface UserSummary {
    id: string;
    name: string;
    email: string;
}

interface Organization {
    id: string;
    name: string;
}

interface ArtifactSummary {
    id: string;
    name: string;
    artifact_type: string;
    content_sha256: string;
    size_bytes: number;
    created_at?: string;
}

interface IntegrityReport {
    verified: boolean;
    config_snapshot_hash: string;
    head_chain_hash: string;
    checked_entries: number;
    checked_artifacts: number;
    issues: string[];
}

interface WorkItemDetail {
    id: string;
    stage_name?: string;
    title: string;
    status: string;
    agent_version_id: string;
}

interface ApprovalDetail {
    id: string;
    stage_name: string;
    status: string;
    is_final_gate: boolean;
    requested_reason: string;
    decision_note?: string;
}

interface ExecutionDetail {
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

interface RunDetail {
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
    integrity?: IntegrityReport;
    work_items: WorkItemDetail[];
    executions: ExecutionDetail[];
    artifacts: ArtifactSummary[];
    approvals?: ApprovalDetail[];
}

interface SecretSummary {
    secret_id: string;
    name: string;
    provider_type: string;
    masked_preview: string;
    status: string;
}

interface IntegrityCheckSummary {
    id: string;
    status: string;
    checked_runs: number;
    verified_runs: number;
    tampered_runs: number;
    issues_json?: string;
    created_at: string;
}

interface ModelProviderSummary {
    id: string;
    name: string;
    provider_type: string;
    base_url?: string;
    default_model: string;
    secret_id?: string;
    is_default: boolean;
    status: string;
}

const props = defineProps<{
    system: SystemInfo;
    user?: UserSummary;
}>();

type TabKey = 'overview' | 'artifacts' | 'settings';
const activeTab = ref<TabKey>('overview');

const orgs = ref<Organization[]>([]);
const prompt = ref('');
const submitting = ref(false);
const errorMsg = ref('');
const activeRun = ref<RunDetail | null>(null);

// 场景卡：Research（V1.0）、Content（AC-12b）、Development（AC-12c）
const showResearchPanel = ref(false);
const researchTopic = ref('');
const researchTeamMode = ref(true);
const researchSubmitting = ref(false);

const showContentPanel = ref(false);
const contentTopic = ref('');
const contentSubmitting = ref(false);

const showDevelopmentPanel = ref(false);
const developmentTopic = ref('');
const developmentRepo = ref('');
const developmentSubmitting = ref(false);

interface ProjectSummary {
    id: string;
    name: string;
    kind: string;
}
interface ProjectDocument {
    id: string;
    title: string;
    content: string;
}
const projects = ref<ProjectSummary[]>([]);
const documentProjectID = ref('');
const documents = ref<ProjectDocument[]>([]);
const docTitle = ref('');
const docContent = ref('');
const docSaving = ref(false);

// 人工审批
const approvalNote = ref('');
const decidingApproval = ref(false);

// 成果库 & 预览
const allArtifacts = ref<ArtifactSummary[]>([]);
const previewArtifact = ref<{ artifact: ArtifactSummary; content: string } | null>(null);

// 设置（凭据白名单、模型提供商、巡检）
const secrets = ref<SecretSummary[]>([]);
const secretName = ref('');
const secretProvider = ref('openai');
const secretValue = ref('');
const providers = ref<ModelProviderSummary[]>([]);
const providerName = ref('');
const providerType = ref('openai');
const providerBaseURL = ref('');
const providerModel = ref('gpt-4o-mini');
const providerSecretID = ref('');
const providerIsDefault = ref(true);
const integrityRuns = ref<IntegrityCheckSummary[]>([]);
const inspecting = ref(false);

interface MemberRow {
    id: string;
    user_id: string;
    role: string;
}
interface QuotaRow {
    max_mission_cost_micro_usd: number;
    daily_model_calls: number;
    max_concurrent_missions: number;
}
interface AuditRow {
    id: string;
    action: string;
    target_type: string;
    result: string;
}
interface AgentRow {
    id: string;
    name: string;
    description: string;
}
interface TeamRow {
    id: string;
    name: string;
    description: string;
}
interface WorkflowRow {
    id: string;
    name: string;
    description: string;
}
interface AgentVersionRow {
    id: string;
    version_number: number;
    instructions: string;
    model_name: string;
    policies_json: string;
}
interface TeamVersionRow {
    id: string;
    version_number: number;
    members_json: string;
}
interface WorkflowVersionRow {
    id: string;
    version_number: number;
    stages_json: string;
}
const members = ref<MemberRow[]>([]);
const quota = ref<QuotaRow | null>(null);
const auditLogs = ref<AuditRow[]>([]);
const agents = ref<AgentRow[]>([]);
const teams = ref<TeamRow[]>([]);
const workflows = ref<WorkflowRow[]>([]);
const openAgentID = ref('');
const agentVersions = ref<AgentVersionRow[]>([]);
const openTeamID = ref('');
const teamVersions = ref<TeamVersionRow[]>([]);
const openWorkflowID = ref('');
const workflowVersions = ref<WorkflowVersionRow[]>([]);

function allowedTools(policiesJSON: string): string {
    try {
        const parsed = JSON.parse(policiesJSON) as { allowed_tools?: string[] };
        return (parsed.allowed_tools ?? []).join(', ') || '—';
    } catch {
        return '—';
    }
}

function stageNames(stagesJSON: string): string {
    try {
        const stages = JSON.parse(stagesJSON) as { name?: string }[];
        return stages.map((s) => s.name).filter(Boolean).join(' → ') || '—';
    } catch {
        return '—';
    }
}

function memberLines(membersJSON: string): string[] {
    try {
        const members = JSON.parse(membersJSON) as { responsibility?: string; agent_id?: string }[];
        return members.map((m) => `${m.responsibility || '—'} · ${m.agent_id || '—'}`);
    } catch {
        return [];
    }
}

async function loadInitial() {
    if (!props.user) return;
    const res = await fetch('/api/v1/organizations');
    const json = (await res.json()) as { code: number; data?: { items: Organization[] } };
    if (json.code === 0 && json.data) {
        orgs.value = json.data.items;
    }
    await loadWorkspaces();
    await loadProjects();
    await loadCustomMissionOptions();
}

const customMissionForm = ref({ project_id: '', team_id: '', workflow_template_id: '', goal: '' });
const customMissionSubmitting = ref(false);

async function loadCustomMissionOptions() {
    const [tRes, wRes] = await Promise.all([fetch('/api/v1/teams'), fetch('/api/v1/workflows')]);
    const tJson = (await tRes.json()) as { code: number; data?: { items: TeamRow[] } };
    const wJson = (await wRes.json()) as { code: number; data?: { items: WorkflowRow[] } };
    if (tJson.code === 0 && tJson.data) teams.value = tJson.data.items;
    if (wJson.code === 0 && wJson.data) workflows.value = wJson.data.items;
    if (!customMissionForm.value.project_id && projects.value.length > 0) customMissionForm.value.project_id = projects.value[0].id;
    if (!customMissionForm.value.team_id && teams.value.length > 0) customMissionForm.value.team_id = teams.value[0].id;
    if (!customMissionForm.value.workflow_template_id && workflows.value.length > 0) customMissionForm.value.workflow_template_id = workflows.value[0].id;
}

async function submitCustomTeamMission() {
    if (!customMissionForm.value.goal.trim()) return;
    errorMsg.value = '';
    customMissionSubmitting.value = true;
    try {
        const res = await fetch('/api/v1/team-missions', {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify(customMissionForm.value),
        });
        const json = (await res.json()) as { code: number; message?: string; data?: { mission_run: { id: string } } };
        if (json.code !== 0 || !json.data) {
            errorMsg.value = json.message || '提交自定义 Team Mission 失败';
            return;
        }
        customMissionForm.value.goal = '';
        await pollRun(json.data.mission_run.id);
    } finally {
        customMissionSubmitting.value = false;
    }
}

interface WorkspaceSummary {
    id: string;
    name: string;
}
const workspaces = ref<WorkspaceSummary[]>([]);
const workspaceForm = ref({ name: '' });
const workspaceMsg = ref('');
const projectForm = ref({ workspace_id: '', name: '', kind: 'general', description: '' });
const projectMsg = ref('');

type SettingsTabKey = 'workspace' | 'model' | 'versions' | 'governance' | 'integrations' | 'integrity';
const settingsTab = ref<SettingsTabKey>('workspace');
const settingsTabs: Array<{ key: SettingsTabKey; label: string }> = [
    { key: 'workspace', label: '工作区与项目' },
    { key: 'model', label: '模型与凭据' },
    { key: 'versions', label: 'Agent / Team / Workflow' },
    { key: 'governance', label: '成员与治理' },
    { key: 'integrations', label: 'Webhook / MCP' },
    { key: 'integrity', label: '完整性巡检' },
];

interface WebhookRow {
    id: string;
    url: string;
    secret_id: string;
    events: string[];
    status: string;
}
const webhooks = ref<WebhookRow[]>([]);
const webhookForm = ref({
    url: '',
    secret_id: '',
    events: 'mission_run.failed,mission_run.completed',
    allow_private: false,
});
const webhookSecretName = ref('');
const webhookSecretValue = ref('');
const webhookMsg = ref('');
const retryingWorkItemID = ref('');

async function loadWorkspaces() {
    const res = await fetch('/api/v1/workspaces');
    const json = (await res.json()) as { code: number; data?: { items: WorkspaceSummary[] } };
    if (json.code !== 0 || !json.data) return;
    workspaces.value = json.data.items;
    if (!projectForm.value.workspace_id && workspaces.value.length > 0) {
        projectForm.value.workspace_id = workspaces.value[0].id;
    }
}

async function createWorkspace() {
    workspaceMsg.value = '';
    if (!workspaceForm.value.name.trim()) return;
    const res = await fetch('/api/v1/workspaces', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ name: workspaceForm.value.name.trim() }),
    });
    const json = (await res.json()) as { code: number; message?: string };
    workspaceMsg.value = json.code === 0 ? '工作区已创建' : json.message || '创建失败';
    if (json.code === 0) {
        workspaceForm.value.name = '';
        await loadWorkspaces();
    }
}

async function createProject() {
    projectMsg.value = '';
    if (!projectForm.value.workspace_id || !projectForm.value.name.trim()) {
        projectMsg.value = '请选择工作区并填写项目名称';
        return;
    }
    const res = await fetch('/api/v1/projects', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
            workspace_id: projectForm.value.workspace_id,
            kind: projectForm.value.kind,
            name: projectForm.value.name.trim(),
            description: projectForm.value.description,
        }),
    });
    const json = (await res.json()) as { code: number; message?: string };
    projectMsg.value = json.code === 0 ? '项目已创建' : json.message || '创建失败';
    if (json.code === 0) {
        projectForm.value.name = '';
        projectForm.value.description = '';
        await loadProjects();
    }
}

async function loadProjects() {
    const res = await fetch('/api/v1/projects');
    const json = (await res.json()) as { code: number; data?: { items: ProjectSummary[] } };
    if (json.code !== 0 || !json.data) return;
    projects.value = json.data.items;
    const research = json.data.items.find((p) => p.kind === 'research') ?? json.data.items[0];
    if (research && !documentProjectID.value) {
        documentProjectID.value = research.id;
    }
    await loadDocuments();
}

async function loadDocuments() {
    if (!documentProjectID.value) return;
    const res = await fetch(`/api/v1/documents?project_id=${encodeURIComponent(documentProjectID.value)}&q=`);
    const json = (await res.json()) as { code: number; data?: { items: ProjectDocument[] } };
    if (json.code === 0 && json.data) {
        documents.value = json.data.items;
    }
}

async function saveDocument() {
    if (!documentProjectID.value || !docTitle.value.trim()) return;
    docSaving.value = true;
    errorMsg.value = '';
    try {
        const res = await fetch('/api/v1/documents', {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({
                project_id: documentProjectID.value,
                title: docTitle.value,
                content: docContent.value,
            }),
        });
        const json = (await res.json()) as { code: number; message: string };
        if (json.code !== 0) {
            errorMsg.value = json.message || '资料保存失败';
            return;
        }
        docTitle.value = '';
        docContent.value = '';
        await loadDocuments();
    } finally {
        docSaving.value = false;
    }
}

async function loadArtifacts() {
    if (!props.user) return;
    const res = await fetch('/api/v1/artifacts');
    const json = (await res.json()) as { code: number; data?: { items: ArtifactSummary[] } };
    if (json.code === 0 && json.data) {
        allArtifacts.value = json.data.items;
    }
}

async function loadSettings() {
    if (!props.user) return;
    const [secRes, provRes, chkRes, memRes, quotaRes, auditRes, agentRes, teamRes, wfRes, whRes] = await Promise.all([
        fetch('/api/v1/secrets'),
        fetch('/api/v1/model-providers'),
        fetch('/api/v1/integrity-checks'),
        fetch('/api/v1/members'),
        fetch('/api/v1/quotas'),
        fetch('/api/v1/audit-logs'),
        fetch('/api/v1/agents'),
        fetch('/api/v1/teams'),
        fetch('/api/v1/workflows'),
        fetch('/api/v1/webhooks'),
    ]);
    const secJson = (await secRes.json()) as { code: number; data?: { items: SecretSummary[] } };
    if (secJson.code === 0 && secJson.data) {
        secrets.value = secJson.data.items;
        if (!providerSecretID.value && secrets.value.length > 0) {
            providerSecretID.value = secrets.value[0].secret_id;
        }
        const webhookSecrets = secrets.value.filter((s) => s.provider_type === 'webhook' && s.status === 'active');
        if (!webhookForm.value.secret_id && webhookSecrets.length > 0) {
            webhookForm.value.secret_id = webhookSecrets[0].secret_id;
        }
    }
    const provJson = (await provRes.json()) as { code: number; data?: { items: ModelProviderSummary[] } };
    if (provJson.code === 0 && provJson.data) providers.value = provJson.data.items;
    const chkJson = (await chkRes.json()) as { code: number; data?: { items: IntegrityCheckSummary[] } };
    if (chkJson.code === 0 && chkJson.data) integrityRuns.value = chkJson.data.items;
    const memJson = (await memRes.json()) as { code: number; data?: { items: MemberRow[] } };
    if (memJson.code === 0 && memJson.data) members.value = memJson.data.items;
    const quotaJson = (await quotaRes.json()) as { code: number; data?: QuotaRow };
    if (quotaJson.code === 0 && quotaJson.data) quota.value = quotaJson.data;
    const auditJson = (await auditRes.json()) as { code: number; data?: { items: AuditRow[] } };
    if (auditJson.code === 0 && auditJson.data) auditLogs.value = auditJson.data.items;
    const agentJson = (await agentRes.json()) as { code: number; data?: { items: AgentRow[] } };
    if (agentJson.code === 0 && agentJson.data) agents.value = agentJson.data.items;
    const teamJson = (await teamRes.json()) as { code: number; data?: { items: TeamRow[] } };
    if (teamJson.code === 0 && teamJson.data) teams.value = teamJson.data.items;
    const wfJson = (await wfRes.json()) as { code: number; data?: { items: WorkflowRow[] } };
    if (wfJson.code === 0 && wfJson.data) workflows.value = wfJson.data.items;
    const whJson = (await whRes.json()) as { code: number; data?: { items: WebhookRow[] } };
    if (whJson.code === 0 && whJson.data) webhooks.value = whJson.data.items;
}

const webhookSecrets = () => secrets.value.filter((s) => s.provider_type === 'webhook' && s.status === 'active');

async function createWebhookSecret() {
    webhookMsg.value = '';
    if (!webhookSecretName.value.trim() || !webhookSecretValue.value.trim()) return;
    const res = await fetch('/api/v1/secrets', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
            name: webhookSecretName.value,
            provider_type: 'webhook',
            value: webhookSecretValue.value,
        }),
    });
    const json = (await res.json()) as { code: number; message?: string; data?: { secret_id?: string } };
    if (json.code !== 0) {
        webhookMsg.value = json.message || '创建签名密钥失败';
        return;
    }
    webhookSecretName.value = '';
    webhookSecretValue.value = '';
    webhookMsg.value = 'Webhook 签名密钥已加密保存';
    await loadSettings();
    if (json.data?.secret_id) webhookForm.value.secret_id = json.data.secret_id;
}

async function createWebhook() {
    webhookMsg.value = '';
    if (!webhookForm.value.url.trim() || !webhookForm.value.secret_id) return;
    const events = webhookForm.value.events
        .split(',')
        .map((e) => e.trim())
        .filter(Boolean);
    const res = await fetch('/api/v1/webhooks', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
            url: webhookForm.value.url.trim(),
            secret_id: webhookForm.value.secret_id,
            events,
            allow_private: webhookForm.value.allow_private,
        }),
    });
    const json = (await res.json()) as { code: number; message?: string };
    if (json.code !== 0) {
        webhookMsg.value = json.message || '创建 Webhook 失败';
        return;
    }
    webhookForm.value.url = '';
    webhookMsg.value = 'Webhook 已创建（投递使用 HMAC-SHA256 签名）';
    await loadSettings();
}

async function deleteWebhook(id: string) {
    webhookMsg.value = '';
    const res = await fetch(`/api/v1/webhooks/${id}`, { method: 'DELETE' });
    const json = (await res.json()) as { code: number; message?: string };
    webhookMsg.value = json.code === 0 ? 'Webhook 已删除' : json.message || '删除失败';
    if (json.code === 0) await loadSettings();
}

async function retryFailedWorkItem(workItemID: string) {
    if (!activeRun.value) return;
    errorMsg.value = '';
    retryingWorkItemID.value = workItemID;
    try {
        const res = await fetch(`/api/v1/work-items/${workItemID}/retry`, { method: 'POST' });
        const json = (await res.json()) as { code: number; message?: string };
        if (json.code !== 0) {
            errorMsg.value = json.message || '重试失败';
            return;
        }
        await pollRun(activeRun.value.mission_run.id);
    } finally {
        retryingWorkItemID.value = '';
    }
}

async function toggleAgent(agentID: string) {
    if (openAgentID.value === agentID) {
        openAgentID.value = '';
        return;
    }
    const res = await fetch(`/api/v1/agents/${agentID}/versions`);
    const json = (await res.json()) as { code: number; data?: { items: AgentVersionRow[] } };
    agentVersions.value = json.code === 0 && json.data ? json.data.items : [];
    const latest = agentVersions.value[agentVersions.value.length - 1];
    agentEditForm.value = {
        instructions: latest?.instructions || '',
        model_name: latest?.model_name || 'default',
        allowed_tools: latest ? allowedTools(latest.policies_json).replace(/^无$/, '') : '',
    };
    openAgentID.value = agentID;
}

const agentEditForm = ref({ instructions: '', model_name: 'default', allowed_tools: '' });
const teamEditForm = ref({ agent_id: '', responsibility: 'analyst' });
const workflowEditForm = ref({ stages: 'planning, execution, human_approval' });
const versionEditMsg = ref('');
const memberInviteForm = ref({ email: '', role: 'member' });
const memberActionMsg = ref('');

async function inviteMember() {
    memberActionMsg.value = '';
    if (!memberInviteForm.value.email.trim()) return;
    const res = await fetch('/api/v1/members', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(memberInviteForm.value),
    });
    const json = (await res.json()) as { code: number; message?: string };
    memberActionMsg.value = json.code === 0 ? '已添加成员并写入审计日志' : json.message || '添加失败';
    if (json.code === 0) {
        memberInviteForm.value.email = '';
        await loadSettings();
    }
}

async function changeMemberRole(memberID: string, role: string) {
    memberActionMsg.value = '';
    const res = await fetch(`/api/v1/members/${memberID}`, {
        method: 'PUT',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ role }),
    });
    const json = (await res.json()) as { code: number; message?: string };
    memberActionMsg.value = json.code === 0 ? '角色已更新并写入审计日志' : json.message || '更新失败';
    await loadSettings();
}

async function removeMember(memberID: string) {
    memberActionMsg.value = '';
    const res = await fetch(`/api/v1/members/${memberID}`, { method: 'DELETE' });
    const json = (await res.json()) as { code: number; message?: string };
    memberActionMsg.value = json.code === 0 ? '成员已移除并写入审计日志' : json.message || '移除失败';
    await loadSettings();
}

async function publishAgentVersion(agentID: string) {
    versionEditMsg.value = '';
    const tools = agentEditForm.value.allowed_tools.split(',').map((s) => s.trim()).filter(Boolean);
    const res = await fetch(`/api/v1/agents/${agentID}`, {
        method: 'PUT',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
            instructions: agentEditForm.value.instructions,
            model_name: agentEditForm.value.model_name,
            policies: { allowed_tools: tools },
        }),
    });
    const json = (await res.json()) as { code: number; message?: string };
    versionEditMsg.value = json.code === 0 ? '已发布 Agent 新版本（Append-Only）' : json.message || '发布失败';
    if (json.code === 0) {
        openAgentID.value = '';
        await toggleAgent(agentID);
    }
}

async function toggleTeam(teamID: string) {
    if (openTeamID.value === teamID) {
        openTeamID.value = '';
        return;
    }
    const res = await fetch(`/api/v1/teams/${teamID}/versions`);
    const json = (await res.json()) as { code: number; data?: { items: TeamVersionRow[] } };
    teamVersions.value = json.code === 0 && json.data ? json.data.items : [];
    teamEditForm.value = { agent_id: agents.value[0]?.id || '', responsibility: 'analyst' };
    openTeamID.value = teamID;
}

async function publishTeamVersion(teamID: string) {
    versionEditMsg.value = '';
    if (!teamEditForm.value.agent_id) return;
    const res = await fetch(`/api/v1/teams/${teamID}`, {
        method: 'PUT',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
            members: [{ agent_id: teamEditForm.value.agent_id, responsibility: teamEditForm.value.responsibility, enabled: true }],
        }),
    });
    const json = (await res.json()) as { code: number; message?: string };
    versionEditMsg.value = json.code === 0 ? '已发布 Team 新版本（Append-Only）' : json.message || '发布失败';
    if (json.code === 0) {
        openTeamID.value = '';
        await toggleTeam(teamID);
    }
}

async function toggleWorkflow(workflowID: string) {
    if (openWorkflowID.value === workflowID) {
        openWorkflowID.value = '';
        return;
    }
    const res = await fetch(`/api/v1/workflows/${workflowID}/versions`);
    const json = (await res.json()) as { code: number; data?: { items: WorkflowVersionRow[] } };
    workflowVersions.value = json.code === 0 && json.data ? json.data.items : [];
    const latest = workflowVersions.value[workflowVersions.value.length - 1];
    workflowEditForm.value = { stages: latest ? stageNames(latest.stages_json).replace(/\s*→\s*/g, ', ') : 'planning, execution' };
    openWorkflowID.value = workflowID;
}

async function publishWorkflowVersion(workflowID: string) {
    versionEditMsg.value = '';
    const stages = workflowEditForm.value.stages
        .split(',')
        .map((s) => s.trim())
        .filter(Boolean)
        .map((name) => ({ name, required: true, requires_approval: name.toLowerCase().includes('approval') }));
    const res = await fetch(`/api/v1/workflows/${workflowID}`, {
        method: 'PUT',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ stages }),
    });
    const json = (await res.json()) as { code: number; message?: string };
    versionEditMsg.value = json.code === 0 ? '已发布 Workflow 新版本（Append-Only）' : json.message || '发布失败';
    if (json.code === 0) {
        openWorkflowID.value = '';
        await toggleWorkflow(workflowID);
    }
}

function parseIssues(raw?: string): Array<{ mission_run_id: string; issues: string[] }> {
    if (!raw) return [];
    try {
        const parsed = JSON.parse(raw) as Array<{ mission_run_id: string; issues: string[] }>;
        return Array.isArray(parsed) ? parsed : [];
    } catch {
        return [];
    }
}

async function createProvider() {
    if (!providerName.value.trim() || !providerModel.value.trim()) return;
    errorMsg.value = '';
    const res = await fetch('/api/v1/model-providers', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
            name: providerName.value,
            provider_type: providerType.value,
            base_url: providerBaseURL.value,
            default_model: providerModel.value,
            secret_id: providerType.value === 'mock' ? '' : providerSecretID.value,
            is_default: providerIsDefault.value,
        }),
    });
    const json = (await res.json()) as { code: number; message: string };
    if (json.code === 0) {
        providerName.value = '';
        providerBaseURL.value = '';
        await loadSettings();
    } else {
        errorMsg.value = json.message;
    }
}

function switchTab(tab: TabKey) {
    activeTab.value = tab;
    if (tab === 'artifacts') void loadArtifacts();
    if (tab === 'settings') void loadSettings();
}

async function loadFullRun(runID: string) {
    const res = await fetch(`/api/v1/mission-runs/${runID}`);
    const json = (await res.json()) as { code: number; data?: RunDetail };
    if (json.code === 0 && json.data) {
        activeRun.value = json.data;
    }
}

async function pollRun(runID: string) {
    await loadFullRun(runID);
    let cursor = '';
    for (let i = 0; i < 60; i++) {
        const qs = cursor ? `?since=${encodeURIComponent(cursor)}` : '';
        const res = await fetch(`/api/v1/mission-runs/${runID}/stream${qs}`);
        const json = (await res.json()) as {
            code: number;
            data?: {
                cursor: string;
                changed: boolean;
                is_terminal: boolean;
                mission_run?: RunDetail['mission_run'];
                work_items?: RunDetail['work_items'];
                executions?: RunDetail['executions'];
                approvals?: RunDetail['approvals'];
            };
        };
        if (json.code === 0 && json.data) {
            cursor = json.data.cursor;
            if (json.data.changed && activeRun.value && json.data.mission_run) {
                activeRun.value = {
                    ...activeRun.value,
                    mission_run: json.data.mission_run,
                    work_items: json.data.work_items ?? activeRun.value.work_items,
                    executions: json.data.executions ?? activeRun.value.executions,
                    approvals: json.data.approvals ?? activeRun.value.approvals,
                };
            }
            if (json.data.is_terminal) {
                await loadFullRun(runID);
                return;
            }
        }
        await new Promise((resolve) => setTimeout(resolve, 450));
    }
}

async function cancelActiveRun() {
    if (!activeRun.value) return;
    const runID = activeRun.value.mission_run.id;
    const res = await fetch(`/api/v1/mission-runs/${runID}/cancel`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ reason: 'cancelled by user' }),
    });
    const json = (await res.json()) as { code: number; message?: string };
    if (json.code !== 0) {
        errorMsg.value = json.message || '取消失败';
        return;
    }
    await loadFullRun(runID);
}

async function submitQuickAsk() {
    if (!prompt.value.trim()) return;
    errorMsg.value = '';
    previewArtifact.value = null;
    submitting.value = true;
    try {
        const res = await fetch('/api/v1/quick-ask', {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ prompt: prompt.value, entry_source: 'quick_ask' }),
        });
        const json = (await res.json()) as {
            code: number;
            message: string;
            data?: { mission_run: { id: string } };
        };
        if (json.code !== 0 || !json.data) {
            errorMsg.value = json.message || '提交失败';
            return;
        }
        prompt.value = '';
        await pollRun(json.data.mission_run.id);
    } finally {
        submitting.value = false;
    }
}

async function openResearchCard() {
    showResearchPanel.value = true;
    if (props.user) {
        void fetch('/api/v1/events', {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({
                event_type: 'scene_card_click',
                payload: { scene_type: 'research' },
            }),
        });
    }
}

async function submitResearch() {
    if (!researchTopic.value.trim()) return;
    errorMsg.value = '';
    previewArtifact.value = null;
    researchSubmitting.value = true;
    try {
        const endpoint = researchTeamMode.value ? '/api/v1/research/team-missions' : '/api/v1/research/missions';
        const res = await fetch(endpoint, {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ topic: researchTopic.value }),
        });
        const json = (await res.json()) as {
            code: number;
            message: string;
            data?: { mission_run: { id: string } };
        };
        if (json.code !== 0 || !json.data) {
            errorMsg.value = json.message || '调研提交失败';
            return;
        }
        researchTopic.value = '';
        showResearchPanel.value = false;
        await pollRun(json.data.mission_run.id);
    } finally {
        researchSubmitting.value = false;
    }
}

async function openContentCard() {
    showContentPanel.value = true;
    if (props.user) {
        void fetch('/api/v1/events', {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({
                event_type: 'scene_card_click',
                payload: { scene_type: 'content' },
            }),
        });
    }
}

async function submitContent() {
    if (!contentTopic.value.trim()) return;
    errorMsg.value = '';
    previewArtifact.value = null;
    contentSubmitting.value = true;
    try {
        const res = await fetch('/api/v1/content/team-missions', {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ topic: contentTopic.value }),
        });
        const json = (await res.json()) as {
            code: number;
            message: string;
            data?: { mission_run: { id: string } };
        };
        if (json.code !== 0 || !json.data) {
            errorMsg.value = json.message || '内容任务提交失败';
            return;
        }
        contentTopic.value = '';
        showContentPanel.value = false;
        await pollRun(json.data.mission_run.id);
    } finally {
        contentSubmitting.value = false;
    }
}

async function openDevelopmentCard() {
    showDevelopmentPanel.value = true;
    if (props.user) {
        void fetch('/api/v1/events', {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({
                event_type: 'scene_card_click',
                payload: { scene_type: 'development' },
            }),
        });
    }
}

async function submitDevelopment() {
    if (!developmentTopic.value.trim() || !developmentRepo.value.trim()) return;
    errorMsg.value = '';
    previewArtifact.value = null;
    developmentSubmitting.value = true;
    try {
        const res = await fetch('/api/v1/development/team-missions', {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ topic: developmentTopic.value, repo_url: developmentRepo.value }),
        });
        const json = (await res.json()) as {
            code: number;
            message: string;
            data?: { mission_run: { id: string } };
        };
        if (json.code !== 0 || !json.data) {
            errorMsg.value = json.message || '研发任务提交失败';
            return;
        }
        developmentTopic.value = '';
        developmentRepo.value = '';
        showDevelopmentPanel.value = false;
        await pollRun(json.data.mission_run.id);
    } finally {
        developmentSubmitting.value = false;
    }
}

async function decideApproval(approvalID: string, decision: 'approved' | 'rejected') {
    if (!activeRun.value) return;
    decidingApproval.value = true;
    try {
        const res = await fetch(`/api/v1/approvals/${approvalID}/decide`, {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ decision, note: approvalNote.value }),
        });
        const json = (await res.json()) as { code: number; message: string };
        if (json.code !== 0) {
            errorMsg.value = json.message || '审批提交失败';
            return;
        }
        approvalNote.value = '';
        await pollRun(activeRun.value.mission_run.id);
    } finally {
        decidingApproval.value = false;
    }
}

async function openArtifact(artifactID: string) {
    const res = await fetch(`/api/v1/artifacts/${artifactID}`);
    const json = (await res.json()) as {
        code: number;
        data?: { artifact: ArtifactSummary; content: string };
    };
    if (json.code === 0 && json.data) {
        previewArtifact.value = json.data;
    }
}

async function createSecret() {
    if (!secretName.value.trim() || !secretValue.value.trim()) return;
    const res = await fetch('/api/v1/secrets', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
            name: secretName.value,
            provider_type: secretProvider.value,
            value: secretValue.value,
        }),
    });
    const json = (await res.json()) as { code: number; message: string };
    if (json.code === 0) {
        secretName.value = '';
        secretValue.value = '';
        await loadSettings();
    } else {
        errorMsg.value = json.message;
    }
}

async function triggerInspection() {
    inspecting.value = true;
    try {
        await fetch('/api/v1/integrity-checks', {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ batch_size: 25, sleep_ms: 50 }),
        });
        await loadSettings();
    } finally {
        inspecting.value = false;
    }
}

async function logout() {
    await fetch('/api/v1/auth/logout', { method: 'POST' });
    window.location.href = '/login';
}

onMounted(() => {
    void loadInitial();
});
</script>

<template>
    <main class="mx-auto flex min-h-screen max-w-4xl flex-col px-6 py-8">
        <header class="mb-6 flex flex-wrap items-center justify-between gap-4 border-b border-zinc-200 pb-4">
            <div class="flex items-center gap-3">
                <h1 class="text-xl font-semibold tracking-tight text-zinc-900">{{ system.name }}</h1>
                <span class="rounded-full bg-zinc-900 px-2.5 py-0.5 text-xs font-medium text-white">V1.0</span>
                <nav v-if="user" class="ml-3 flex items-center gap-1 text-xs">
                    <button
                        type="button"
                        :class="activeTab === 'overview' ? 'bg-zinc-900 text-white' : 'text-zinc-600 hover:bg-zinc-100'"
                        class="rounded-md px-2.5 py-1 font-medium"
                        @click="switchTab('overview')"
                    >
                        工作台
                    </button>
                    <button
                        type="button"
                        :class="activeTab === 'artifacts' ? 'bg-zinc-900 text-white' : 'text-zinc-600 hover:bg-zinc-100'"
                        class="rounded-md px-2.5 py-1 font-medium"
                        @click="switchTab('artifacts')"
                    >
                        成果库
                    </button>
                    <button
                        type="button"
                        :class="activeTab === 'settings' ? 'bg-zinc-900 text-white' : 'text-zinc-600 hover:bg-zinc-100'"
                        class="rounded-md px-2.5 py-1 font-medium"
                        @click="switchTab('settings')"
                    >
                        设置与巡检
                    </button>
                </nav>
            </div>
            <div class="flex items-center gap-3 text-xs">
                <template v-if="user">
                    <span class="text-zinc-600">{{ user.name }}</span>
                    <span v-if="orgs.length > 0" class="rounded bg-zinc-100 px-2 py-0.5 text-zinc-700">
                        {{ orgs[0].name }}
                    </span>
                    <button type="button" class="text-zinc-500 underline" @click="logout">退出</button>
                </template>
                <template v-else>
                    <a href="/login" class="font-medium text-zinc-900 underline">登录</a>
                    <a href="/register" class="rounded bg-zinc-900 px-2.5 py-1 font-medium text-white">注册</a>
                </template>
            </div>
        </header>

        <!-- TAB 1: 工作台（Quick Ask + V1.0 Research 单卡 + 执行详情与审批） -->
        <template v-if="activeTab === 'overview'">
            <section class="rounded-xl border border-zinc-200 bg-white p-6 shadow-xs">
                <h2 class="text-sm font-medium text-zinc-900">快速提问（Quick Ask）</h2>
                <p class="mt-1 text-xs text-zinc-500">
                    零前置配置直连内置默认 Agent（单 Agent NativeRuntime + 策略校验 + 不可变双快照）。
                </p>

                <form v-if="user" class="mt-4 space-y-3" @submit.prevent="submitQuickAsk">
                    <textarea
                        v-model="prompt"
                        rows="3"
                        placeholder="输入你想快速解决的问题或指令..."
                        class="w-full rounded-lg border border-zinc-300 px-3 py-2 text-sm focus:border-zinc-900 focus:outline-none"
                    />
                    <div class="flex items-center justify-between">
                        <span v-if="errorMsg" class="text-xs text-red-600">{{ errorMsg }}</span>
                        <span v-else class="font-mono text-xs text-zinc-400">Request: {{ system.request_id }}</span>
                        <button
                            type="submit"
                            :disabled="submitting || !prompt.trim()"
                            class="rounded-md bg-zinc-900 px-4 py-2 text-sm font-medium text-white hover:bg-zinc-800 disabled:opacity-50"
                        >
                            {{ submitting ? '执行中...' : '立即执行' }}
                        </button>
                    </div>
                </form>

                <div v-else class="mt-4 rounded-lg bg-zinc-50 p-4 text-xs text-zinc-600">
                    请先 <a href="/register" class="font-medium text-zinc-900 underline">注册</a> 或
                    <a href="/login" class="font-medium text-zinc-900 underline">登录</a>，系统将自动置备默认工作空间与 Agent，0 配置直接开始。
                </div>
            </section>

            <!-- 快速创建：工作区与项目（工作台直接入口） -->
            <section v-if="user" class="mt-5 grid grid-cols-1 gap-4 sm:grid-cols-2">
                <div class="rounded-xl border border-zinc-200 bg-white p-5 shadow-xs">
                    <h2 class="text-sm font-medium text-zinc-900">新建工作区（Workspace）</h2>
                    <p class="mt-1 text-xs text-zinc-500">工作区用于组织团队资料与项目，同一组织内可创建多个。</p>
                    <form class="mt-3 flex gap-2" @submit.prevent="createWorkspace">
                        <input
                            v-model="workspaceForm.name"
                            placeholder="工作区名称"
                            class="flex-1 rounded border border-zinc-300 px-2.5 py-1.5 text-xs"
                        />
                        <button type="submit" class="rounded bg-zinc-900 px-3 py-1.5 text-xs font-medium text-white">创建工作区</button>
                    </form>
                    <p v-if="workspaceMsg" class="mt-2 text-xs text-emerald-700">{{ workspaceMsg }}</p>
                </div>
                <div class="rounded-xl border border-zinc-200 bg-white p-5 shadow-xs">
                    <h2 class="text-sm font-medium text-zinc-900">新建项目（Project）</h2>
                    <p class="mt-1 text-xs text-zinc-500">项目类型决定场景资料与 Development 只读仓库的归属（不新增 Mission.mode）。</p>
                    <form class="mt-3 space-y-2" @submit.prevent="createProject">
                        <select v-model="projectForm.workspace_id" class="w-full rounded border border-zinc-300 px-2.5 py-1.5 text-xs">
                            <option value="" disabled>请选择工作区</option>
                            <option v-for="ws in workspaces" :key="ws.id" :value="ws.id">{{ ws.name }}</option>
                        </select>
                        <div class="flex gap-2">
                            <input
                                v-model="projectForm.name"
                                placeholder="项目名称"
                                class="flex-1 rounded border border-zinc-300 px-2.5 py-1.5 text-xs"
                            />
                            <select v-model="projectForm.kind" class="rounded border border-zinc-300 px-2.5 py-1.5 text-xs">
                                <option value="general">general · 通用</option>
                                <option value="research">research · 调研</option>
                                <option value="content">content · 内容</option>
                                <option value="development">development · 开发</option>
                            </select>
                        </div>
                        <input
                            v-model="projectForm.description"
                            placeholder="项目描述（可选）"
                            class="w-full rounded border border-zinc-300 px-2.5 py-1.5 text-xs"
                        />
                        <button type="submit" class="rounded bg-zinc-900 px-3 py-1.5 text-xs font-medium text-white">创建项目</button>
                    </form>
                    <p v-if="projectMsg" class="mt-2 text-xs text-emerald-700">{{ projectMsg }}</p>
                </div>
            </section>

            <!-- 场景入口：Research（V1.0）+ Content（V1.1） -->
            <section v-if="user" class="mt-5">
                <div class="mb-2 flex items-center justify-between">
                    <h2 class="text-xs font-medium tracking-wide text-zinc-500 uppercase">场景入口</h2>
                    <span class="text-[11px] text-zinc-400">Research、Content 与 Development 均在人工审批后交付</span>
                </div>

                <div class="rounded-xl border border-zinc-200 bg-white p-5 shadow-xs">
                    <div class="flex items-start justify-between gap-4">
                        <div>
                            <span class="inline-block rounded bg-emerald-50 px-2 py-0.5 text-[11px] font-medium text-emerald-700">
                                Research · 深度调研
                            </span>
                            <h3 class="mt-2 text-base font-semibold text-zinc-900">研究与技术选型调研</h3>
                            <p class="mt-1 text-xs leading-relaxed text-zinc-600">
                                由 Planner → Researcher → Analyst → Writer → Reviewer 协作交付结构化 Markdown 报告，支持 Human Approval 人工审批与 SHA-256 证据链校验。
                            </p>
                        </div>
                        <button
                            type="button"
                            class="shrink-0 rounded-md bg-zinc-900 px-3.5 py-2 text-xs font-medium text-white hover:bg-zinc-800"
                            @click="openResearchCard"
                        >
                            发起调研
                        </button>
                    </div>

                    <form v-if="showResearchPanel" class="mt-4 border-t border-zinc-100 pt-4" @submit.prevent="submitResearch">
                        <div class="mb-3 flex items-center gap-4 text-xs">
                            <label class="flex cursor-pointer items-center gap-1.5">
                                <input v-model="researchTeamMode" type="radio" :value="true" />
                                <span class="font-medium text-zinc-800">5-Agent 协作团队 + 人工审批（Demo A 完整版）</span>
                            </label>
                            <label class="flex cursor-pointer items-center gap-1.5">
                                <input v-model="researchTeamMode" type="radio" :value="false" />
                                <span class="text-zinc-600">单 Agent 快速直出</span>
                            </label>
                        </div>
                        <label class="block text-xs font-medium text-zinc-700">调研主题</label>
                        <input
                            v-model="researchTopic"
                            type="text"
                            required
                            placeholder="例如：调研目前主流的开源 AI Agent 记忆系统，比较架构、特点与适用场景"
                            class="mt-1.5 w-full rounded-lg border border-zinc-300 px-3 py-2 text-sm focus:border-zinc-900 focus:outline-none"
                        />
                        <div class="mt-3 flex justify-end gap-2">
                            <button
                                type="button"
                                class="rounded-md border border-zinc-300 px-3 py-1.5 text-xs text-zinc-600 hover:bg-zinc-50"
                                @click="showResearchPanel = false"
                            >
                                取消
                            </button>
                            <button
                                type="submit"
                                :disabled="researchSubmitting || !researchTopic.trim()"
                                class="rounded-md bg-emerald-700 px-4 py-1.5 text-xs font-medium text-white hover:bg-emerald-800 disabled:opacity-50"
                            >
                                {{ researchSubmitting ? '执行中...' : '启动调研 Mission' }}
                            </button>
                        </div>
                    </form>
                </div>

                <div class="mt-3 rounded-xl border border-zinc-200 bg-white p-5 shadow-xs">
                    <div class="flex items-start justify-between gap-4">
                        <div>
                            <span class="inline-block rounded bg-sky-50 px-2 py-0.5 text-[11px] font-medium text-sky-700">
                                Content · 内容生产
                            </span>
                            <h3 class="mt-2 text-base font-semibold text-zinc-900">技术文章与标题备选</h3>
                            <p class="mt-1 text-xs leading-relaxed text-zinc-600">
                                由 Planner → Researcher → Writer → Editor → Reviewer 协作交付文章 Markdown（标题备选、正文、引用），经人工审批后写入 SHA-256 证据链。
                            </p>
                        </div>
                        <button
                            type="button"
                            class="shrink-0 rounded-md bg-zinc-900 px-3.5 py-2 text-xs font-medium text-white hover:bg-zinc-800"
                            @click="openContentCard"
                        >
                            发起写作
                        </button>
                    </div>

                    <form v-if="showContentPanel" class="mt-4 border-t border-zinc-100 pt-4" @submit.prevent="submitContent">
                        <label class="block text-xs font-medium text-zinc-700">文章主题</label>
                        <input
                            v-model="contentTopic"
                            type="text"
                            required
                            placeholder="例如：围绕 AI 编程工具的发展，写一篇适合技术公众号发布的文章"
                            class="mt-1.5 w-full rounded-lg border border-zinc-300 px-3 py-2 text-sm focus:border-zinc-900 focus:outline-none"
                        />
                        <div class="mt-3 flex justify-end gap-2">
                            <button
                                type="button"
                                class="rounded-md border border-zinc-300 px-3 py-1.5 text-xs text-zinc-600 hover:bg-zinc-50"
                                @click="showContentPanel = false"
                            >
                                取消
                            </button>
                            <button
                                type="submit"
                                :disabled="contentSubmitting || !contentTopic.trim()"
                                class="rounded-md bg-sky-700 px-4 py-1.5 text-xs font-medium text-white hover:bg-sky-800 disabled:opacity-50"
                            >
                                {{ contentSubmitting ? '执行中...' : '启动写作 Mission' }}
                            </button>
                        </div>
                    </form>
                </div>

                <div class="mt-3 rounded-xl border border-zinc-200 bg-white p-5 shadow-xs">
                    <div class="flex items-start justify-between gap-4">
                        <div>
                            <span class="inline-block rounded bg-amber-50 px-2 py-0.5 text-[11px] font-medium text-amber-800">
                                Development · 只读补丁
                            </span>
                            <h3 class="mt-2 text-base font-semibold text-zinc-900">本地代码补丁</h3>
                            <p class="mt-1 text-xs leading-relaxed text-zinc-600">
                                只读克隆公开 HTTPS 仓库，由 Planner → Developer → Tester → Reviewer 交付 change.patch。不推送远端、不创建 PR。审批后请自行下载并在本地应用。
                            </p>
                        </div>
                        <button
                            type="button"
                            class="shrink-0 rounded-md bg-zinc-900 px-3.5 py-2 text-xs font-medium text-white hover:bg-zinc-800"
                            @click="openDevelopmentCard"
                        >
                            发起补丁
                        </button>
                    </div>

                    <form v-if="showDevelopmentPanel" class="mt-4 space-y-3 border-t border-zinc-100 pt-4" @submit.prevent="submitDevelopment">
                        <div>
                            <label class="block text-xs font-medium text-zinc-700">公开仓库 HTTPS 地址</label>
                            <input
                                v-model="developmentRepo"
                                type="url"
                                required
                                placeholder="https://github.com/org/repo"
                                class="mt-1.5 w-full rounded-lg border border-zinc-300 px-3 py-2 text-sm focus:border-zinc-900 focus:outline-none"
                            />
                        </div>
                        <div>
                            <label class="block text-xs font-medium text-zinc-700">变更目标</label>
                            <input
                                v-model="developmentTopic"
                                type="text"
                                required
                                placeholder="例如：为健康检查增加一个测试"
                                class="mt-1.5 w-full rounded-lg border border-zinc-300 px-3 py-2 text-sm focus:border-zinc-900 focus:outline-none"
                            />
                        </div>
                        <div class="flex justify-end gap-2">
                            <button
                                type="button"
                                class="rounded-md border border-zinc-300 px-3 py-1.5 text-xs text-zinc-600 hover:bg-zinc-50"
                                @click="showDevelopmentPanel = false"
                            >
                                取消
                            </button>
                            <button
                                type="submit"
                                :disabled="developmentSubmitting || !developmentTopic.trim() || !developmentRepo.trim()"
                                class="rounded-md bg-amber-700 px-4 py-1.5 text-xs font-medium text-white hover:bg-amber-800 disabled:opacity-50"
                            >
                                {{ developmentSubmitting ? '执行中...' : '启动补丁 Mission' }}
                            </button>
                        </div>
                    </form>
                </div>

                <div class="mt-3 rounded-xl border border-zinc-200 bg-white p-5 shadow-xs">
                    <h3 class="text-base font-semibold text-zinc-900">项目资料</h3>
                    <p class="mt-1 text-xs leading-relaxed text-zinc-600">
                        写入当前项目的参考文档。Research 与 Content 的 <span class="font-mono">project.read</span> 只会检索这里的标题和正文。
                    </p>
                    <label class="mt-3 block text-xs font-medium text-zinc-700">项目</label>
                    <select
                        v-model="documentProjectID"
                        class="mt-1.5 w-full rounded-lg border border-zinc-300 px-3 py-2 text-sm"
                        @change="loadDocuments"
                    >
                        <option v-for="proj in projects" :key="proj.id" :value="proj.id">
                            {{ proj.name }}（{{ proj.kind }}）
                        </option>
                    </select>
                    <ul v-if="documents.length" class="mt-3 space-y-2">
                        <li v-for="doc in documents" :key="doc.id" class="rounded-lg bg-zinc-50 px-3 py-2 text-xs">
                            <p class="font-medium text-zinc-900">{{ doc.title }}</p>
                            <p class="mt-1 line-clamp-3 whitespace-pre-wrap text-zinc-600">{{ doc.content }}</p>
                        </li>
                    </ul>
                    <p v-else class="mt-3 text-xs text-zinc-400">这个项目还没有资料。</p>
                    <form class="mt-3 space-y-2 border-t border-zinc-100 pt-3" @submit.prevent="saveDocument">
                        <input
                            v-model="docTitle"
                            type="text"
                            required
                            placeholder="资料标题"
                            class="w-full rounded-lg border border-zinc-300 px-3 py-2 text-sm"
                        />
                        <textarea
                            v-model="docContent"
                            rows="3"
                            placeholder="正文，供项目内检索"
                            class="w-full rounded-lg border border-zinc-300 px-3 py-2 text-sm"
                        />
                        <div class="flex justify-end">
                            <button
                                type="submit"
                                :disabled="docSaving || !docTitle.trim()"
                                class="rounded-md bg-zinc-900 px-4 py-1.5 text-xs font-medium text-white disabled:opacity-50"
                            >
                                {{ docSaving ? '保存中...' : '保存资料' }}
                            </button>
                        </div>
                    </form>
                </div>
            </section>

            <!-- Mission 执行详情、DAG 进度、人工审批与 Artifact -->
            <!-- 自定义 Team Mission（V1.3-T2 L3 编排入口） -->
            <section v-if="user && teams.length > 0 && workflows.length > 0" class="mt-5 rounded-xl border border-zinc-200 bg-white p-5 shadow-xs">
                <h2 class="text-sm font-medium text-zinc-900">自定义 Team Mission（L3 编排）</h2>
                <p class="mt-1 text-xs text-zinc-500">直接选择已配置的 Project、Team 与 WorkflowTemplate，由 Planner 自动生成 DAG 并执行。</p>
                <form class="mt-3 grid grid-cols-1 gap-2 sm:grid-cols-3" @submit.prevent="submitCustomTeamMission">
                    <select v-model="customMissionForm.project_id" class="rounded border border-zinc-300 px-2.5 py-1.5 text-xs">
                        <option v-for="p in projects" :key="p.id" :value="p.id">{{ p.name }} ({{ p.kind }})</option>
                    </select>
                    <select v-model="customMissionForm.team_id" class="rounded border border-zinc-300 px-2.5 py-1.5 text-xs">
                        <option v-for="t in teams" :key="t.id" :value="t.id">{{ t.name }}</option>
                    </select>
                    <select v-model="customMissionForm.workflow_template_id" class="rounded border border-zinc-300 px-2.5 py-1.5 text-xs">
                        <option v-for="w in workflows" :key="w.id" :value="w.id">{{ w.name }}</option>
                    </select>
                    <input
                        v-model="customMissionForm.goal"
                        placeholder="输入自定义 Team 任务目标..."
                        class="rounded border border-zinc-300 px-2.5 py-1.5 text-xs sm:col-span-2"
                    />
                    <button
                        type="submit"
                        :disabled="customMissionSubmitting || !customMissionForm.goal.trim()"
                        class="rounded bg-zinc-900 px-3 py-1.5 text-xs font-medium text-white disabled:opacity-50"
                    >
                        {{ customMissionSubmitting ? '启动中...' : '启动自定义 Team Mission' }}
                    </button>
                </form>
            </section>

            <section v-if="activeRun" class="mt-6 rounded-xl border border-zinc-200 bg-white p-6 shadow-xs">
                <div class="flex flex-wrap items-center justify-between gap-2">
                    <h3 class="text-sm font-semibold text-zinc-900">{{ activeRun.mission.title }}</h3>
                    <div class="flex flex-wrap items-center gap-2">
                        <span
                            v-if="activeRun.integrity"
                            :class="
                                activeRun.integrity.verified
                                    ? 'bg-emerald-50 text-emerald-700 border-emerald-200'
                                    : 'bg-red-50 text-red-700 border-red-200'
                            "
                            class="rounded-full border px-2.5 py-0.5 text-[11px] font-medium"
                        >
                            {{
                                activeRun.integrity.verified
                                    ? `✓ SHA-256 证据链校验通过 (${activeRun.integrity.checked_entries} 节点)`
                                    : '✕ 完整性校验异常'
                            }}
                        </span>
                        <span
                            :class="
                                activeRun.mission_run.status === 'waiting_approval'
                                    ? 'bg-amber-100 text-amber-800'
                                    : 'bg-zinc-100 text-zinc-700'
                            "
                            class="rounded px-2 py-0.5 font-mono text-xs"
                        >
                            {{ activeRun.mission_run.status }}
                        </span>
                        <button
                            v-if="['queued', 'running', 'waiting_approval'].includes(activeRun.mission_run.status)"
                            type="button"
                            class="rounded border border-red-300 bg-red-50 px-2 py-0.5 text-xs text-red-700 hover:bg-red-100"
                            @click="cancelActiveRun"
                        >
                            取消执行
                        </button>
                    </div>
                </div>
                <p
                    v-if="activeRun.mission_run.error_message"
                    class="mt-3 rounded-lg border border-red-200 bg-red-50 px-3 py-2 text-xs text-red-700"
                >
                    失败/中止原因：{{ activeRun.mission_run.error_message }}
                </p>

                <!-- Human Approval 审批卡 -->
                <div
                    v-for="apr in (activeRun.approvals || []).filter((a) => a.status === 'pending')"
                    :key="apr.id"
                    class="mt-4 rounded-lg border border-amber-300 bg-amber-50 p-4"
                >
                    <p class="text-xs font-semibold text-amber-900">等待人工审批（Human Gate · {{ apr.stage_name }}）</p>
                    <p class="mt-1 text-xs text-amber-800">{{ apr.requested_reason }}</p>
                    <input
                        v-model="approvalNote"
                        type="text"
                        placeholder="审批备注（可选）"
                        class="mt-2.5 w-full rounded border border-amber-300 bg-white px-3 py-1.5 text-xs"
                    />
                    <div class="mt-3 flex gap-2">
                        <button
                            type="button"
                            :disabled="decidingApproval"
                            class="rounded bg-emerald-700 px-3.5 py-1.5 text-xs font-medium text-white hover:bg-emerald-800 disabled:opacity-50"
                            @click="decideApproval(apr.id, 'approved')"
                        >
                            批准并完成交付
                        </button>
                        <button
                            type="button"
                            :disabled="decidingApproval"
                            class="rounded border border-red-300 bg-white px-3.5 py-1.5 text-xs font-medium text-red-700 hover:bg-red-50 disabled:opacity-50"
                            @click="decideApproval(apr.id, 'rejected')"
                        >
                            驳回
                        </button>
                    </div>
                </div>

                <!-- DAG WorkItem 列表 -->
                <div v-if="activeRun.work_items && activeRun.work_items.length > 0" class="mt-4">
                    <p class="text-xs font-medium text-zinc-600">协作阶段（{{ activeRun.work_items.length }} 步 DAG）</p>
                    <div class="mt-2 flex flex-wrap gap-2">
                        <span
                            v-for="wi in activeRun.work_items"
                            :key="wi.id"
                            class="inline-flex items-center gap-1.5 rounded border border-zinc-200 bg-zinc-50 px-2.5 py-1 text-[11px] text-zinc-700"
                        >
                            <span class="font-medium">{{ wi.stage_name || wi.title }}</span>
                            <span class="font-mono" :class="wi.status === 'failed' ? 'text-red-700' : 'text-emerald-700'">{{ wi.status }}</span>
                            <button
                                v-if="wi.status === 'failed'"
                                type="button"
                                class="rounded border border-amber-300 bg-white px-1.5 py-0.5 text-[10px] font-medium text-amber-800 hover:bg-amber-50 disabled:opacity-50"
                                :disabled="retryingWorkItemID === wi.id"
                                @click="retryFailedWorkItem(wi.id)"
                            >
                                {{ retryingWorkItemID === wi.id ? '重试中…' : '受控重试' }}
                            </button>
                        </span>
                    </div>
                </div>

                <!-- 最新执行输出 -->
                <div v-if="activeRun.executions.length > 0" class="mt-4 space-y-3">
                    <pre class="overflow-x-auto whitespace-pre-wrap break-all rounded-lg bg-zinc-50 p-4 text-xs leading-relaxed text-zinc-800">{{
                        activeRun.executions[activeRun.executions.length - 1].output_text ||
                        activeRun.executions[activeRun.executions.length - 1].error_message ||
                        '等待 Worker 调度...'
                    }}</pre>
                    <div class="flex flex-wrap gap-4 font-mono text-[11px] text-zinc-500">
                        <span>Workflow: {{ activeRun.snapshot?.workflow_version_id || activeRun.mission_run.workflow_version_id || '—' }}</span>
                        <span>Team: {{ activeRun.snapshot?.team_version_id || activeRun.mission_run.team_version_id || '—' }}</span>
                        <span>Agent: {{ activeRun.snapshot?.agent_version_ids_json || activeRun.mission_run.agent_version_id || '—' }}</span>
                        <span>Plan: {{ activeRun.snapshot?.config_snapshot_hash?.slice(0, 16) || '—' }}</span>
                        <span>Executions: {{ activeRun.executions.length }}</span>
                        <span v-if="activeRun.integrity?.head_chain_hash">
                            ChainHead: {{ activeRun.integrity.head_chain_hash.slice(0, 16) }}…
                        </span>
                    </div>
                </div>

                <!-- 交付 Artifact 列表 -->
                <div v-if="activeRun.artifacts && activeRun.artifacts.length > 0" class="mt-5 border-t border-zinc-100 pt-4">
                    <p class="text-xs font-medium text-zinc-700">交付成果（Artifacts）</p>
                    <ul class="mt-2 space-y-2">
                        <li
                            v-for="art in activeRun.artifacts"
                            :key="art.id"
                            class="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-zinc-200 bg-zinc-50 px-3 py-2 text-xs"
                        >
                            <div>
                                <span class="font-medium text-zinc-900">{{ art.name }}</span>
                                <span class="ml-2 font-mono text-[11px] text-zinc-500">
                                    SHA256: {{ art.content_sha256.slice(0, 16) }}… · {{ art.size_bytes }} B
                                </span>
                            </div>
                            <div class="flex items-center gap-2">
                                <button
                                    type="button"
                                    class="rounded border border-zinc-300 bg-white px-2.5 py-1 text-xs font-medium text-zinc-700 hover:bg-zinc-100"
                                    @click="openArtifact(art.id)"
                                >
                                    预览
                                </button>
                                <a
                                    :href="`/api/v1/artifacts/${art.id}/download`"
                                    class="rounded bg-zinc-900 px-2.5 py-1 text-xs font-medium text-white hover:bg-zinc-800"
                                >
                                    下载
                                </a>
                            </div>
                        </li>
                    </ul>
                </div>

                <div v-if="previewArtifact" class="mt-4 rounded-lg border border-zinc-200 bg-zinc-50 p-4">
                    <div class="mb-2 flex items-center justify-between">
                        <span class="text-xs font-semibold text-zinc-800">{{ previewArtifact.artifact.name }}</span>
                        <button type="button" class="text-xs text-zinc-500 underline" @click="previewArtifact = null">
                            关闭预览
                        </button>
                    </div>
                    <pre class="max-h-96 overflow-auto whitespace-pre-wrap break-words text-xs leading-relaxed text-zinc-800">{{
                        previewArtifact.content
                    }}</pre>
                </div>
            </section>
        </template>

        <!-- TAB 2: 成果库 -->
        <section v-if="activeTab === 'artifacts'" class="rounded-xl border border-zinc-200 bg-white p-6 shadow-xs">
            <h2 class="text-sm font-semibold text-zinc-900">组织成果库（Artifacts）</h2>
            <p class="mt-1 text-xs text-zinc-500">所有交付产物均受租户权限隔离并附带内容 SHA-256 校验。</p>
            <ul v-if="allArtifacts.length > 0" class="mt-4 space-y-2">
                <li
                    v-for="art in allArtifacts"
                    :key="art.id"
                    class="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-zinc-200 bg-zinc-50 px-3 py-2 text-xs"
                >
                    <div>
                        <span class="font-medium text-zinc-900">{{ art.name }}</span>
                        <span class="ml-2 font-mono text-[11px] text-zinc-500">{{ art.content_sha256.slice(0, 16) }}…</span>
                    </div>
                    <div class="flex gap-2">
                        <button
                            type="button"
                            class="rounded border border-zinc-300 bg-white px-2.5 py-1 text-xs"
                            @click="openArtifact(art.id)"
                        >
                            预览
                        </button>
                        <a
                            :href="`/api/v1/artifacts/${art.id}/download`"
                            class="rounded bg-zinc-900 px-2.5 py-1 text-xs text-white"
                        >
                            下载
                        </a>
                    </div>
                </li>
            </ul>
            <p v-else class="mt-4 text-xs text-zinc-400">暂无 Artifact，请先在工作台发起一次调研。</p>

            <div v-if="previewArtifact" class="mt-4 rounded-lg border border-zinc-200 bg-zinc-50 p-4">
                <div class="mb-2 flex items-center justify-between">
                    <span class="text-xs font-semibold text-zinc-800">{{ previewArtifact.artifact.name }}</span>
                    <button type="button" class="text-xs text-zinc-500 underline" @click="previewArtifact = null">关闭</button>
                </div>
                <pre class="max-h-96 overflow-auto whitespace-pre-wrap break-words text-xs leading-relaxed text-zinc-800">{{
                    previewArtifact.content
                }}</pre>
            </div>
        </section>

        <!-- TAB 3: 设置与完整性巡检 -->
        <section v-if="activeTab === 'settings'" class="space-y-5">
            <nav class="flex flex-wrap gap-1.5 rounded-xl border border-zinc-200 bg-white p-2 shadow-xs">
                <button
                    v-for="t in settingsTabs"
                    :key="t.key"
                    type="button"
                    class="rounded-md px-3 py-1.5 text-xs font-medium"
                    :class="settingsTab === t.key ? 'bg-zinc-900 text-white' : 'text-zinc-600 hover:bg-zinc-100'"
                    @click="settingsTab = t.key"
                >
                    {{ t.label }}
                </button>
            </nav>
            <div v-if="settingsTab === 'workspace'" class="rounded-xl border border-zinc-200 bg-white p-6 shadow-xs">
                <h2 class="text-sm font-semibold text-zinc-900">工作区与项目（只读）</h2>
                <p class="mt-1 text-xs text-zinc-500">新建工作区与项目请在「工作台」页面完成。</p>
                <p class="mt-3 text-xs font-medium text-zinc-700">工作区</p>
                <ul class="mt-1 space-y-1 text-xs">
                    <li v-for="ws in workspaces" :key="ws.id" class="rounded bg-zinc-50 px-3 py-1.5">{{ ws.name }}</li>
                    <li v-if="workspaces.length === 0" class="text-zinc-400">暂无工作区</li>
                </ul>
                <p class="mt-3 text-xs font-medium text-zinc-700">项目</p>
                <ul class="mt-1 space-y-1 text-xs">
                    <li v-for="p in projects" :key="p.id" class="flex items-center justify-between rounded bg-zinc-50 px-3 py-1.5">
                        <span class="font-medium">{{ p.name }}</span>
                        <span class="font-mono text-zinc-500">{{ p.kind }}</span>
                    </li>
                    <li v-if="projects.length === 0" class="text-zinc-400">暂无项目</li>
                </ul>
            </div>

            <div v-if="settingsTab === 'model'" class="rounded-xl border border-zinc-200 bg-white p-6 shadow-xs">
                <h2 class="text-sm font-semibold text-zinc-900">1. 模型凭据（Secret 白名单脱敏）</h2>
                <p class="mt-1 text-xs text-zinc-500">
                    凭据仅加密存库，对外只返回掩码预览；保存后请在下方绑定为默认模型提供商（官方 OpenAI / Anthropic 可不填自定义端点）。
                </p>
                <form class="mt-3 grid grid-cols-1 gap-2 sm:grid-cols-4" @submit.prevent="createSecret">
                    <input v-model="secretName" placeholder="凭据名称（如 openai-key）" class="rounded border border-zinc-300 px-2.5 py-1.5 text-xs" />
                    <select v-model="secretProvider" class="rounded border border-zinc-300 px-2.5 py-1.5 text-xs">
                        <option value="openai">OpenAI 兼容</option>
                        <option value="anthropic">Anthropic</option>
                    </select>
                    <input v-model="secretValue" type="password" placeholder="API Key（加密存储）" class="rounded border border-zinc-300 px-2.5 py-1.5 text-xs" />
                    <button type="submit" class="rounded bg-zinc-900 px-3 py-1.5 text-xs font-medium text-white">加密保存</button>
                </form>
                <ul v-if="secrets.length > 0" class="mt-3 space-y-1.5 text-xs">
                    <li v-for="sec in secrets" :key="sec.secret_id" class="flex items-center justify-between rounded bg-zinc-50 px-3 py-2">
                        <span>{{ sec.name }} ({{ sec.provider_type }})</span>
                        <span class="font-mono text-zinc-500">{{ sec.masked_preview }} · {{ sec.status }}</span>
                    </li>
                </ul>
            </div>

            <div v-if="settingsTab === 'model'" class="rounded-xl border border-zinc-200 bg-white p-6 shadow-xs">
                <h2 class="text-sm font-semibold text-zinc-900">2. 模型提供商与端点（ModelProvider）</h2>
                <p class="mt-1 text-xs text-zinc-500">
                    官方端点可留空 Base URL（OpenAI 默认 <code class="font-mono">https://api.openai.com/v1</code>，Anthropic 默认 <code class="font-mono">https://api.anthropic.com</code>）；接入 DeepSeek / OpenRouter / 私有网关时填写自定义 Base URL。
                </p>
                <form class="mt-3 grid grid-cols-1 gap-2 sm:grid-cols-2" @submit.prevent="createProvider">
                    <input v-model="providerName" placeholder="提供商名称（如 openai-prod）" class="rounded border border-zinc-300 px-2.5 py-1.5 text-xs" />
                    <select v-model="providerType" class="rounded border border-zinc-300 px-2.5 py-1.5 text-xs">
                        <option value="openai">OpenAI 兼容</option>
                        <option value="anthropic">Anthropic</option>
                        <option value="mock">内置 Mock（本地演示）</option>
                    </select>
                    <input v-model="providerBaseURL" placeholder="Base URL（可选，留空用官方端点）" class="rounded border border-zinc-300 px-2.5 py-1.5 text-xs" />
                    <input v-model="providerModel" placeholder="默认模型（如 gpt-4o-mini / deepseek-chat）" class="rounded border border-zinc-300 px-2.5 py-1.5 text-xs" />
                    <select
                        v-if="providerType !== 'mock'"
                        v-model="providerSecretID"
                        class="rounded border border-zinc-300 px-2.5 py-1.5 text-xs"
                    >
                        <option value="" disabled>选择上方已保存的 Secret</option>
                        <option v-for="sec in secrets" :key="sec.secret_id" :value="sec.secret_id">
                            {{ sec.name }} ({{ sec.masked_preview }})
                        </option>
                    </select>
                    <div class="flex items-center justify-between gap-2">
                        <label class="flex items-center gap-1.5 text-xs text-zinc-600">
                            <input v-model="providerIsDefault" type="checkbox" />
                            设为组织默认
                        </label>
                        <button type="submit" class="rounded bg-zinc-900 px-3 py-1.5 text-xs font-medium text-white">保存提供商</button>
                    </div>
                </form>
                <p v-if="errorMsg" class="mt-2 text-xs text-red-600">{{ errorMsg }}</p>
                <ul v-if="providers.length > 0" class="mt-3 space-y-1.5 text-xs">
                    <li v-for="p in providers" :key="p.id" class="flex flex-wrap items-center justify-between gap-2 rounded bg-zinc-50 px-3 py-2">
                        <span>
                            <strong>{{ p.name }}</strong> ({{ p.provider_type }} · {{ p.default_model }})
                            <span v-if="p.is_default" class="ml-1 rounded bg-emerald-100 px-1.5 py-0.5 text-[10px] text-emerald-800">默认</span>
                        </span>
                        <span class="font-mono text-[11px] text-zinc-500">{{ p.base_url || '官方默认端点' }}</span>
                    </li>
                </ul>
            </div>

            <div v-if="settingsTab === 'integrity'" class="rounded-xl border border-zinc-200 bg-white p-6 shadow-xs">
                <div class="flex items-center justify-between">
                    <div>
                        <h2 class="text-sm font-semibold text-zinc-900">3. 只读完整性巡检（真实 SHA-256 证据链校验）</h2>
                        <p class="mt-0.5 text-xs text-zinc-500">限流批处理逐条重算数据库证据链与磁盘 Artifact 文件的真实 SHA-256。</p>
                    </div>
                    <button
                        type="button"
                        :disabled="inspecting"
                        class="rounded bg-emerald-700 px-3.5 py-1.5 text-xs font-medium text-white hover:bg-emerald-800 disabled:opacity-50"
                        @click="triggerInspection"
                    >
                        {{ inspecting ? '巡检中...' : '立即执行巡检' }}
                    </button>
                </div>
                <ul v-if="integrityRuns.length > 0" class="mt-3 space-y-2 text-xs">
                    <li v-for="chk in integrityRuns" :key="chk.id" class="rounded bg-zinc-50 px-3 py-2">
                        <div class="flex items-center justify-between font-mono">
                            <span :class="chk.tampered_runs > 0 ? 'text-amber-700' : 'text-emerald-700'">
                                {{ chk.status }} · 已查 {{ chk.checked_runs }} / 通过 {{ chk.verified_runs }} / 异常 {{ chk.tampered_runs }}
                            </span>
                            <span class="text-zinc-400">{{ chk.id }}</span>
                        </div>
                        <ul v-if="parseIssues(chk.issues_json).length > 0" class="mt-1.5 space-y-1 border-t border-zinc-200 pt-1.5 font-mono text-[11px] text-amber-800">
                            <li v-for="item in parseIssues(chk.issues_json)" :key="item.mission_run_id">
                                {{ item.mission_run_id }}: {{ item.issues.join('; ') }}
                            </li>
                        </ul>
                    </li>
                </ul>
            </div>

            <div v-if="settingsTab === 'integrations'" class="rounded-xl border border-zinc-200 bg-white p-6 shadow-xs">
                <h2 class="text-sm font-semibold text-zinc-900">Webhook 出站通知</h2>
                <p class="mt-1 text-xs text-zinc-500">
                    组织级 HMAC-SHA256 签名投递（Secret 白名单 DTO，永不回明文）。事件：
                    <code class="font-mono">mission_run.completed|failed|waiting_approval|cancelled</code>。
                </p>
                <div class="mt-3 grid grid-cols-1 gap-2 sm:grid-cols-3">
                    <input v-model="webhookSecretName" type="text" placeholder="签名密钥名称" class="rounded border border-zinc-300 bg-white px-2.5 py-1 text-xs" />
                    <input v-model="webhookSecretValue" type="password" placeholder="签名密钥明文（加密存储）" class="rounded border border-zinc-300 bg-white px-2.5 py-1 text-xs" />
                    <button type="button" class="rounded bg-zinc-900 px-2.5 py-1 text-xs text-white" @click="createWebhookSecret">保存 Webhook Secret</button>
                </div>
                <div class="mt-3 grid grid-cols-1 gap-2 sm:grid-cols-2">
                    <input v-model="webhookForm.url" type="url" placeholder="https://example.com/hooks/mosaic" class="rounded border border-zinc-300 bg-white px-2.5 py-1 text-xs" />
                    <select v-model="webhookForm.secret_id" class="rounded border border-zinc-300 bg-white px-2.5 py-1 text-xs">
                        <option value="" disabled>选择 webhook 类型 Secret</option>
                        <option v-for="sec in webhookSecrets()" :key="sec.secret_id" :value="sec.secret_id">
                            {{ sec.name }} ({{ sec.masked_preview }})
                        </option>
                    </select>
                    <input v-model="webhookForm.events" type="text" placeholder="事件（逗号分隔）" class="rounded border border-zinc-300 bg-white px-2.5 py-1 text-xs sm:col-span-2" />
                    <label class="flex items-center gap-1.5 text-xs text-zinc-600">
                        <input v-model="webhookForm.allow_private" type="checkbox" />
                        允许私网 URL（仅本地/测试；生产默认 SSRF 拦截）
                    </label>
                    <button type="button" class="rounded bg-zinc-900 px-2.5 py-1 text-xs text-white" @click="createWebhook">创建 Webhook</button>
                </div>
                <p v-if="webhookMsg" class="mt-2 text-xs text-emerald-700">{{ webhookMsg }}</p>
                <ul class="mt-3 space-y-1 text-xs">
                    <li v-for="wh in webhooks" :key="wh.id" class="flex items-center justify-between gap-2 rounded bg-zinc-50 px-3 py-1.5">
                        <span class="min-w-0 truncate font-mono text-[11px]">{{ wh.url }} · {{ (wh.events || []).join(',') }} · {{ wh.status }}</span>
                        <button type="button" class="shrink-0 text-[11px] text-red-600 underline" @click="deleteWebhook(wh.id)">删除</button>
                    </li>
                    <li v-if="webhooks.length === 0" class="text-zinc-400">暂无 Webhook</li>
                </ul>
            </div>

            <div v-if="settingsTab === 'integrations'" class="rounded-xl border border-zinc-200 bg-white p-6 shadow-xs">
                <h2 class="text-sm font-semibold text-zinc-900">MCP ToolProvider（只读说明）</h2>
                <p class="mt-1 text-xs leading-relaxed text-zinc-600">
                    V1.3 已提供 HTTP JSON-RPC MCP 适配（<code class="font-mono">providers/mcp</code>）：
                    <code class="font-mono">tools/list</code> 发现与 <code class="font-mono">tools/call</code> 代理，受 PolicyEngine 白名单、超时与 SSRF 护栏约束。
                    工具名形如 <code class="font-mono">mcp.SERVER.TOOL</code>，须写入对应 Agent 版本的
                    <code class="font-mono">allowed_tools</code>（在「Agent / Team / Workflow」子页发布新版本）。
                    当前不提供进程式 MCP SDK，也不在此页持久化远端 endpoint——运行时由部署配置注入；Bearer Token 走 Secret 加密存储。
                </p>
                <p class="mt-2 text-[11px] text-zinc-500">
                    提示：在 Agent 编辑框的 allowed_tools 中加入例如
                    <code class="font-mono">mcp.demo.lookup</code> 后发布新版本，即可在受策略允许时调用。
                </p>
            </div>

            <div v-if="settingsTab === 'governance'" class="rounded-xl border border-zinc-200 bg-white p-6 shadow-xs">
                <h2 class="text-sm font-semibold text-zinc-900">4. 成员、配额与审计</h2>
                <p v-if="quota" class="mt-2 font-mono text-[11px] text-zinc-600">
                    单任务上限 {{ quota.max_mission_cost_micro_usd }} micro-USD · 每日调用 {{ quota.daily_model_calls }} · 并发
                    {{ quota.max_concurrent_missions }}
                </p>
                <div class="mt-3 flex flex-wrap items-center gap-1.5 text-xs">
                    <input
                        v-model="memberInviteForm.email"
                        type="email"
                        placeholder="成员邮箱（已注册账号）"
                        class="min-w-48 flex-1 rounded border border-zinc-300 bg-white px-2.5 py-1"
                    />
                    <select v-model="memberInviteForm.role" class="rounded border border-zinc-300 bg-white px-2 py-1">
                        <option value="viewer">viewer</option>
                        <option value="member">member</option>
                        <option value="admin">admin</option>
                        <option value="owner">owner</option>
                    </select>
                    <button type="button" class="rounded bg-zinc-900 px-2.5 py-1 text-white" @click="inviteMember">添加成员</button>
                </div>
                <p v-if="memberActionMsg" class="mt-2 text-xs text-emerald-700">{{ memberActionMsg }}</p>
                <ul class="mt-3 space-y-1 text-xs">
                    <li v-for="mem in members" :key="mem.id" class="flex items-center justify-between gap-2 rounded bg-zinc-50 px-3 py-1.5">
                        <span class="font-mono">{{ mem.user_id }}</span>
                        <span class="flex items-center gap-1.5">
                            <select
                                :value="mem.role"
                                class="rounded border border-zinc-300 bg-white px-1.5 py-0.5 text-[11px]"
                                @change="changeMemberRole(mem.id, ($event.target as HTMLSelectElement).value)"
                            >
                                <option value="viewer">viewer</option>
                                <option value="member">member</option>
                                <option value="admin">admin</option>
                                <option value="owner">owner</option>
                            </select>
                            <button type="button" class="text-[11px] text-red-600 underline" @click="removeMember(mem.id)">移除</button>
                        </span>
                    </li>
                </ul>
                <ul class="mt-3 space-y-1 text-[11px] text-zinc-600">
                    <li v-for="log in auditLogs" :key="log.id">
                        {{ log.action }} · {{ log.target_type }} · {{ log.result }}
                    </li>
                    <li v-if="auditLogs.length === 0" class="text-zinc-400">暂无审计记录</li>
                </ul>
            </div>

            <div v-if="settingsTab === 'versions'" class="rounded-xl border border-zinc-200 bg-white p-6 shadow-xs">
                <h2 class="text-sm font-semibold text-zinc-900">5. Agent、Team 与 Workflow（L3 可控版本编辑）</h2>
                <p v-if="versionEditMsg" class="mt-2 text-xs text-emerald-700">{{ versionEditMsg }}</p>
                <ul class="mt-3 space-y-1 text-xs">
                    <li v-for="agt in agents" :key="agt.id" class="rounded bg-zinc-50 px-3 py-1.5">
                        <div class="flex items-center justify-between gap-2">
                            <span><span class="font-medium">{{ agt.name }}</span><span class="ml-2 text-zinc-500">{{ agt.description }}</span></span>
                            <button type="button" class="text-zinc-600 underline" @click="toggleAgent(agt.id)">版本与编辑</button>
                        </div>
                        <div v-if="openAgentID === agt.id" class="mt-2 space-y-2 border-t border-zinc-200 pt-2 text-[11px] text-zinc-600">
                            <ul class="space-y-1">
                                <li v-for="ver in agentVersions" :key="ver.id">
                                    v{{ ver.version_number }} · {{ ver.model_name }} · {{ allowedTools(ver.policies_json) }}
                                    <p class="mt-0.5 whitespace-pre-wrap">{{ ver.instructions }}</p>
                                </li>
                            </ul>
                            <div class="grid gap-1.5 border-t border-zinc-200 pt-2">
                                <input v-model="agentEditForm.model_name" type="text" placeholder="模型名称" class="rounded border border-zinc-300 bg-white px-2 py-1" />
                                <input v-model="agentEditForm.allowed_tools" type="text" placeholder="allowed_tools（逗号分隔）" class="rounded border border-zinc-300 bg-white px-2 py-1" />
                                <textarea v-model="agentEditForm.instructions" rows="2" placeholder="新版本指令" class="rounded border border-zinc-300 bg-white px-2 py-1"></textarea>
                                <button type="button" class="w-fit rounded bg-zinc-900 px-2.5 py-1 text-white" @click="publishAgentVersion(agt.id)">发布 Agent 新版本</button>
                            </div>
                        </div>
                    </li>
                    <li v-if="agents.length === 0" class="text-zinc-400">暂无 Agent</li>
                </ul>
                <ul class="mt-3 space-y-1 text-xs">
                    <li v-for="tm in teams" :key="tm.id" class="rounded bg-zinc-50 px-3 py-1.5">
                        <div class="flex items-center justify-between gap-2">
                            <span><span class="font-medium">{{ tm.name }}</span><span class="ml-2 text-zinc-500">{{ tm.description }}</span></span>
                            <button type="button" class="text-zinc-600 underline" @click="toggleTeam(tm.id)">职责与编辑</button>
                        </div>
                        <div v-if="openTeamID === tm.id" class="mt-2 space-y-2 border-t border-zinc-200 pt-2 font-mono text-[11px] text-zinc-600">
                            <ul class="space-y-1">
                                <li v-for="ver in teamVersions" :key="ver.id">
                                    v{{ ver.version_number }}
                                    <p v-for="line in memberLines(ver.members_json)" :key="line">{{ line }}</p>
                                </li>
                            </ul>
                            <div class="flex flex-wrap items-center gap-1.5 border-t border-zinc-200 pt-2 font-sans">
                                <select v-model="teamEditForm.agent_id" class="rounded border border-zinc-300 bg-white px-2 py-1">
                                    <option v-for="agt in agents" :key="agt.id" :value="agt.id">{{ agt.name }}</option>
                                </select>
                                <input v-model="teamEditForm.responsibility" type="text" placeholder="职责（如 analyst）" class="rounded border border-zinc-300 bg-white px-2 py-1" />
                                <button type="button" class="rounded bg-zinc-900 px-2.5 py-1 text-white" @click="publishTeamVersion(tm.id)">发布 Team 新版本</button>
                            </div>
                        </div>
                    </li>
                    <li v-if="teams.length === 0" class="text-zinc-400">暂无 Team。发起 Content 或 Development 后会自动生成。</li>
                </ul>
                <ul class="mt-3 space-y-1 text-xs">
                    <li v-for="wf in workflows" :key="wf.id" class="rounded bg-zinc-50 px-3 py-1.5">
                        <div class="flex items-center justify-between gap-2">
                            <span><span class="font-medium">{{ wf.name }}</span><span class="ml-2 text-zinc-500">{{ wf.description }}</span></span>
                            <button type="button" class="text-zinc-600 underline" @click="toggleWorkflow(wf.id)">阶段与编辑</button>
                        </div>
                        <div v-if="openWorkflowID === wf.id" class="mt-2 space-y-2 border-t border-zinc-200 pt-2 text-[11px] text-zinc-600">
                            <p class="space-x-2"><span v-for="ver in workflowVersions" :key="ver.id">v{{ ver.version_number }} · {{ stageNames(ver.stages_json) }}</span></p>
                            <div class="flex flex-wrap items-center gap-1.5 border-t border-zinc-200 pt-2">
                                <input v-model="workflowEditForm.stages" type="text" placeholder="阶段列表（逗号分隔，含 approval 自动需审批）" class="min-w-60 flex-1 rounded border border-zinc-300 bg-white px-2 py-1" />
                                <button type="button" class="rounded bg-zinc-900 px-2.5 py-1 text-white" @click="publishWorkflowVersion(wf.id)">发布 Workflow 新版本</button>
                            </div>
                        </div>
                    </li>
                    <li v-if="workflows.length === 0" class="text-zinc-400">暂无 Workflow 模板。</li>
                </ul>
            </div>
        </section>
    </main>
</template>
