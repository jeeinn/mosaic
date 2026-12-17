<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import { apiFetch } from '@/lib/api';
import { useToast } from '@/composables/useToast';
import ConfirmDialog from '@/components/ConfirmDialog.vue';
import MarkdownView from '@/components/MarkdownView.vue';
import { splitReceipt } from '@/lib/artifactReceipt';
import type { ApprovalDetail, RunDetail } from '@/lib/types';
import { t } from '@/lib/i18n';

const props = defineProps<{ runId: string; workflowTemplateId?: string }>();
const emit = defineEmits<{ (e: 'status', status: string): void }>();

const activeRun = ref<RunDetail | null>(null);
const approvalNote = ref('');
const decidingApproval = ref(false);
const retryingWorkItemID = ref('');
const pushingBranch = ref(false);
const confirmCancelOpen = ref(false);
const revisionNote = ref('');
const toast = useToast();
const previewArtifact = ref<{ artifact: { id: string; name: string }; content: string } | null>(null);
const savedDocs = ref<Record<string, boolean>>({});
const savingArtifactID = ref('');
const agentNames = ref<Record<string, string>>({});
const teamNames = ref<Record<string, string>>({});
const workflowStages = ref<WorkflowStage[]>([]);
let stagesLoadedKey = '';
let pollToken = 0;

type WorkflowStage = {
    name: string;
    requires_approval?: boolean;
    executor_kind?: 'agent' | 'team';
    agent_id?: string;
    team_id?: string;
    stage_role?: string;
    depends_on?: string[];
};

type StepStatus = 'pending' | 'ready' | 'running' | 'waiting' | 'completed' | 'failed' | 'blocked' | 'cancelled';

type SubStepView = {
    key: string;
    label: string;
    status: StepStatus;
    agent?: string;
};

type StepView = {
    key: string;
    label: string;
    status: StepStatus;
    kind: 'agent' | 'team' | 'approval';
    meta: string;
    subSteps?: SubStepView[];
};

// Human-readable run states (audit U-8: no bare machine status in the UI).
const statusLabel: Record<string, string> = {
    queued: t('queued'),
    planning: t('planning_2'),
    running: t('running'),
    waiting_approval: t('waiting_approval'),
    paused: t('paused'),
    completed: t('completed'),
    failed: t('failed'),
    cancelled: t('cancelled'),
};
const workItemLabel: Record<string, string> = {
    pending: t('pending'),
    ready: t('ready'),
    running: t('running'),
    succeeded: t('completed'),
    failed: t('failed'),
    blocked: t('blocked'),
    cancelled: t('cancelled'),
};

type LeadPlanNode = {
    key: string;
    title?: string;
    agent_id?: string;
    depends_on?: string[];
    brief?: string;
    role?: string;
};

type LeadPlanDoc = {
    declined?: boolean;
    reason?: string;
    nodes?: LeadPlanNode[];
};

function parseLeadPlan(raw: string): LeadPlanDoc | null {
    const text = (raw || '').trim();
    if (!text) return null;
    let candidate = text;
    const fence = candidate.indexOf('```');
    if (fence >= 0) {
        candidate = candidate.slice(fence + 3).replace(/^json/, '');
        const endFence = candidate.lastIndexOf('```');
        if (endFence >= 0) candidate = candidate.slice(0, endFence);
    }
    const start = candidate.indexOf('{');
    const end = candidate.lastIndexOf('}');
    if (start < 0 || end <= start) return null;
    try {
        const parsed = JSON.parse(candidate.slice(start, end + 1)) as LeadPlanDoc;
        return parsed && typeof parsed === 'object' ? parsed : null;
    } catch {
        return null;
    }
}

function shortAgent(id?: string): string {
    if (!id) return '';
    return id.length > 12 ? `${id.slice(0, 10)}…` : id;
}

function agentLabel(id?: string): string {
    if (!id) return '';
    return agentNames.value[id] || shortAgent(id);
}

async function loadAgentNames() {
    const [ag, tm] = await Promise.all([
        apiFetch<{ items: { id: string; name: string }[] }>('/api/v1/agents'),
        apiFetch<{ items: { id: string; name: string }[] }>('/api/v1/teams'),
    ]);
    if (ag.code === 0 && ag.data) {
        agentNames.value = Object.fromEntries(ag.data.items.map((a) => [a.id, a.name]));
    }
    if (tm.code === 0 && tm.data) {
        teamNames.value = Object.fromEntries(tm.data.items.map((v) => [v.id, v.name]));
    }
}

async function loadWorkflowStages() {
    const templateId = (props.workflowTemplateId || '').trim();
    if (!templateId) return;
    const key = templateId;
    if (stagesLoadedKey === key && workflowStages.value.length) return;
    const json = await apiFetch<{ items: { id: string; stages_json: string }[] }>('/api/v1/workflows');
    if (json.code === 0 && json.data) {
        const items = json.data.items || [];
        const hit = items.find((v) => v.id === templateId);
        if (hit?.stages_json) {
            try {
                const parsed = JSON.parse(hit.stages_json) as WorkflowStage[];
                workflowStages.value = Array.isArray(parsed) ? parsed : [];
                stagesLoadedKey = key;
            } catch {
                workflowStages.value = [];
            }
        }
    }
}

function workItemStepStatus(status?: string): StepStatus {
    switch (status) {
        case 'succeeded':
            return 'completed';
        case 'running':
            return 'running';
        case 'failed':
            return 'failed';
        case 'blocked':
            return 'blocked';
        case 'cancelled':
            return 'cancelled';
        case 'ready':
            return 'ready';
        default:
            return 'pending';
    }
}

function approvalStepStatus(approval?: ApprovalDetail, runStatus?: string): StepStatus {
    if (!approval) return 'pending';
    if (approval.status === 'approved') return 'completed';
    if (approval.status === 'rejected') return 'failed';
    return runStatus === 'waiting_approval' ? 'waiting' : 'waiting';
}

function stepStatusLabel(status: StepStatus): string {
    switch (status) {
        case 'completed':
            return t('completed');
        case 'running':
            return t('running');
        case 'waiting':
            return t('waiting_approval');
        case 'failed':
            return t('failed');
        case 'blocked':
            return t('blocked');
        case 'cancelled':
            return t('cancelled');
        case 'ready':
            return t('ready');
        default:
            return t('pending');
    }
}

function stepCardClass(status: StepStatus): string {
    switch (status) {
        case 'completed':
            return 'border-emerald-200';
        case 'running':
            return 'border-indigo-300';
        case 'waiting':
            return 'border-amber-300';
        case 'failed':
            return 'border-red-300';
        case 'blocked':
            return 'border-orange-300';
        default:
            return 'border-zinc-200';
    }
}

function stepBadgeClass(status: StepStatus): string {
    switch (status) {
        case 'completed':
            return 'border-emerald-500 bg-emerald-50 text-emerald-700';
        case 'running':
            return 'border-indigo-500 bg-indigo-50 text-indigo-700';
        case 'waiting':
            return 'border-amber-500 bg-amber-50 text-amber-800';
        case 'failed':
            return 'border-red-500 bg-red-50 text-red-700';
        case 'blocked':
            return 'border-orange-400 bg-orange-50 text-orange-700';
        case 'cancelled':
            return 'border-zinc-300 bg-zinc-100 text-zinc-500';
        case 'ready':
            return 'border-sky-400 bg-sky-50 text-sky-700';
        default:
            return 'border-zinc-300 bg-white text-zinc-500';
    }
}

function stepStatusPillClass(status: StepStatus): string {
    switch (status) {
        case 'completed':
            return 'bg-emerald-50 text-emerald-700';
        case 'running':
            return 'bg-indigo-50 text-indigo-700';
        case 'waiting':
            return 'bg-amber-50 text-amber-800';
        case 'failed':
            return 'bg-red-50 text-red-700';
        case 'blocked':
            return 'bg-orange-50 text-orange-700';
        case 'cancelled':
            return 'bg-zinc-100 text-zinc-500';
        case 'ready':
            return 'bg-sky-50 text-sky-700';
        default:
            return 'bg-zinc-100 text-zinc-500';
    }
}

function stepDotClass(status: StepStatus): string {
    switch (status) {
        case 'completed':
            return 'bg-emerald-500';
        case 'running':
            return 'bg-indigo-500';
        case 'waiting':
            return 'bg-amber-500';
        case 'failed':
            return 'bg-red-500';
        case 'blocked':
            return 'bg-orange-400';
        case 'ready':
            return 'bg-sky-400';
        default:
            return 'bg-zinc-300';
    }
}

function supersededIds(items: RunDetail['work_items']): Set<string> {
    const ids = new Set<string>();
    for (const wi of items) {
        if (wi.supersedes_work_item_id) ids.add(wi.supersedes_work_item_id);
    }
    return ids;
}

function isPreviousRound(wi: RunDetail['work_items'][number], items: RunDetail['work_items']): boolean {
    return supersededIds(items).has(wi.id);
}

function withRound(label: string, round?: number): string {
    if (!round || round <= 1) return label;
    return `${label} ${t('round_n', { n: round })}`;
}

function workItemDisplayName(wi: RunDetail['work_items'][number]): string {
    return withRound(wi.stage_name || wi.title || wi.node_key || '', wi.round);
}

function latestMatch(
    items: RunDetail['work_items'],
    matches: RunDetail['work_items'],
): RunDetail['work_items'][number] | undefined {
    const live = matches.filter((wi) => !isPreviousRound(wi, items));
    const pool = live.length ? live : matches;
    return [...pool].sort((a, b) => (b.round || 1) - (a.round || 1))[0];
}

function stepTextClass(status: StepStatus): string {
    switch (status) {
        case 'completed':
            return 'text-emerald-700';
        case 'running':
            return 'text-indigo-700';
        case 'waiting':
            return 'text-amber-800';
        case 'failed':
            return 'text-red-700';
        case 'blocked':
            return 'text-orange-700';
        default:
            return 'text-zinc-500';
    }
}

function buildTeamStep(
    key: string,
    label: string,
    root: RunDetail['work_items'][number] | undefined,
    items: RunDetail['work_items'],
): StepView {
    const children = root ? items.filter((wi) => wi.parent_node_key === root.node_key) : [];
    const subSteps: SubStepView[] = root
        ? [
              {
                  key: root.id,
                  label: withRound(t('lead_dispatch_step'), root.round),
                  status: workItemStepStatus(root.status),
                  agent: root.agent_id,
              },
              ...children.map((child) => ({
                  key: child.id,
                  label: withRound(
                      child.stage_name === 'synthesis'
                          ? t('lead_synthesis')
                          : child.title || child.stage_name || child.node_key || '',
                      child.round,
                  ),
                  status: workItemStepStatus(child.status),
                  agent: child.agent_id,
              })),
          ]
        : [];
    let status = workItemStepStatus(root?.status);
    if (root && status !== 'failed' && status !== 'cancelled') {
        const childStatuses = children.map((child) => workItemStepStatus(child.status));
        if (childStatuses.some((s) => s === 'failed')) status = 'failed';
        else if (childStatuses.some((s) => s === 'blocked')) status = 'blocked';
        else if (childStatuses.some((s) => s === 'running')) status = 'running';
        else if (children.length > 0 && childStatuses.every((s) => s === 'completed')) status = 'completed';
        else if (childStatuses.some((s) => s === 'ready' || s === 'pending')) status = 'running';
    }
    return { key, label, status, kind: 'team', meta: t('agent_team_node'), subSteps };
}

const progressSteps = computed<StepView[]>(() => {
    const run = activeRun.value;
    if (!run) return [];
    const items = run.work_items || [];
    const roots = items.filter((wi) => !wi.parent_node_key);
    const stages = workflowStages.value;
    if (stages.length) {
        return stages.map((stage) => {
            const lower = (stage.name || '').trim().toLowerCase();
            const isApproval = !!stage.requires_approval || lower === 'human_approval';
            if (isApproval) {
                const approval = (run.approvals || []).find(
                    (apr) => (apr.stage_name || '').trim().toLowerCase() === lower,
                );
                return {
                    key: `stage:${stage.name}`,
                    label: stage.name,
                    status: approvalStepStatus(approval, run.mission_run.status),
                    kind: 'approval',
                    meta: t('human_approval'),
                };
            }
            const matches = roots.filter(
                (wi) =>
                    (wi.stage_name || '').trim().toLowerCase() === lower ||
                    (wi.node_key || '').trim().toLowerCase().endsWith(lower),
            );
            const root = latestMatch(items, matches);
            const isTeam = stage.executor_kind === 'team' || !!root?.team_version_id;
            if (isTeam) {
                return buildTeamStep(`stage:${stage.name}`, withRound(stage.name, root?.round), root, items);
            }
            const agentID = root?.agent_id || stage.agent_id;
            return {
                key: `stage:${stage.name}`,
                label: withRound(stage.name, root?.round),
                status: workItemStepStatus(root?.status),
                kind: 'agent',
                meta: agentID ? agentLabel(agentID) : t('single_agent_node'),
            };
        });
    }
    const fallback: StepView[] = roots.map((root) => {
        if (root.team_version_id) {
            return buildTeamStep(`root:${root.id}`, workItemDisplayName(root), root, items);
        }
        return {
            key: `root:${root.id}`,
            label: workItemDisplayName(root),
            status: workItemStepStatus(root.status),
            kind: 'agent',
            meta: root.agent_id ? agentLabel(root.agent_id) : t('single_agent_node'),
        };
    });
    for (const approval of run.approvals || []) {
        if (!fallback.some((step) => step.label.toLowerCase() === (approval.stage_name || '').toLowerCase())) {
            fallback.push({
                key: `approval:${approval.id}`,
                label: approval.stage_name,
                status: approvalStepStatus(approval, run.mission_run.status),
                kind: 'approval',
                meta: t('human_approval'),
            });
        }
    }
    return fallback;
});

const progressSummary = computed(() => {
    const steps = progressSteps.value;
    const completed = steps.filter((step) => step.status === 'completed').length;
    return { total: steps.length, completed };
});

// Snapshot agent ids arrive as a JSON array string; render them as a readable list (audit U-7).
const groupedWork = computed(() => {
    const items = activeRun.value?.work_items || [];
    const children = new Map<string, typeof items>();
    const roots = [];
    for (const wi of items) {
        if (wi.parent_node_key) {
            const list = children.get(wi.parent_node_key) || [];
            list.push(wi);
            children.set(wi.parent_node_key, list);
        } else {
            roots.push(wi);
        }
    }
    return roots.map((item) => {
        const planRaw = item.team_version_id
            ? activeRun.value?.executions.find((ex) => ex.work_item_id === item.id)?.output_text || ''
            : '';
        const planDoc = planRaw ? parseLeadPlan(planRaw) : null;
        const planNodes = planDoc?.nodes || [];
        const groupChildren = (children.get(item.node_key || '') || []).map((child) => ({
            child,
            planNode: planNodes.find((n) => n.key.toLowerCase() === (child.stage_name || '').toLowerCase()),
        }));
        return {
            item,
            children: groupChildren,
            planRaw,
            planDoc,
            previous: isPreviousRound(item, items),
        };
    });
});

type ProtocolSummary = {
    kind: 'consults' | 'ruling' | 'plan' | 'declined';
    lines: string[];
};

const latestExecutionView = computed(() => {
    const list = activeRun.value?.executions || [];
    if (!list.length) return null;
    const exe = list[list.length - 1];
    if (exe.error_message && !exe.output_text) {
        return { kind: 'error' as const, error: exe.error_message, protocol: null, body: '', receipts: [] };
    }
    const raw = (exe.output_text || '').trim();
    const protocol = parseProtocolOutput(raw);
    if (protocol) {
        return { kind: 'protocol' as const, raw, protocol, body: '', receipts: [] };
    }
    const split = splitReceipt(raw);
    return { kind: 'markdown' as const, raw, protocol: null, body: split.body, receipts: split.receipts };
});

const previewSplit = computed(() => {
    if (!previewArtifact.value) return null;
    return splitReceipt(previewArtifact.value.content || '');
});

function parseProtocolOutput(raw: string): ProtocolSummary | null {
    const text = (raw || '').trim();
    if (!text.startsWith('{') || !text.endsWith('}')) return null;
    let doc: Record<string, any>;
    try {
        doc = JSON.parse(text) as Record<string, any>;
    } catch {
        return null;
    }
    if (!doc || typeof doc !== 'object') return null;
    if (Array.isArray(doc.consults)) {
        const lines = doc.consults.map(
            (c: { agent_id?: string; question?: string }) => `${agentLabel(c.agent_id)}：${c.question || ''}`,
        );
        return { kind: 'consults', lines: lines.length ? lines : ['—'] };
    }
    if (doc.declined) {
        return { kind: 'declined', lines: [String(doc.reason || '—')] };
    }
    if (Array.isArray(doc.steps) && doc.steps.length) {
        const lines = doc.steps.map(
            (s: { agent_id?: string; decision?: string }) => `${agentLabel(s.agent_id)}：${s.decision || ''}`,
        );
        if (doc.decision) lines.unshift(String(doc.decision));
        return { kind: 'ruling', lines };
    }
    if (typeof doc.executor_agent_id === 'string') {
        const lines = [`${agentLabel(doc.executor_agent_id)}：${doc.decision || ''}`];
        return { kind: 'ruling', lines };
    }
    if (Array.isArray(doc.nodes)) {
        const lines = doc.nodes.map((n: { title?: string; key?: string; agent_id?: string }) => {
            const name = n.title || n.key || '—';
            return n.agent_id ? `${name} — ${agentLabel(n.agent_id)}` : name;
        });
        return { kind: 'plan', lines: lines.length ? lines : ['—'] };
    }
    return null;
}

const snapshotAgentIDs = computed<string[]>(() => {
    const raw = activeRun.value?.snapshot?.agent_version_ids_json;
    if (!raw) {
        const single = activeRun.value?.mission_run.agent_version_id;
        return single ? [single] : [];
    }
    try {
        const parsed = JSON.parse(raw);
        return Array.isArray(parsed) ? parsed.filter((v) => typeof v === 'string' && v) : [];
    } catch {
        return raw ? [raw] : [];
    }
});

const snapshotTeamID = computed(() => activeRun.value?.snapshot?.team_version_id || activeRun.value?.mission_run.team_version_id || '');
const snapshotTeamLabel = computed(() => {
    const id = snapshotTeamID.value;
    if (!id) return '';
    return teamNames.value[id] ? `${teamNames.value[id]} (${id})` : id;
});

async function loadFullRun(runID: string) {
    const json = await apiFetch<RunDetail>(`/api/v1/mission-runs/${runID}`);
    if (json.code === 0 && json.data) {
        activeRun.value = json.data;
        if (Object.keys(agentNames.value).length === 0 || Object.keys(teamNames.value).length === 0) void loadAgentNames();
        void loadWorkflowStages();
        emit('status', json.data.mission_run.status);
    }
}

async function pollRun(runID: string) {
    const token = ++pollToken;
    await loadFullRun(runID);
    let cursor = '';
    for (let i = 0; i < 60; i++) {
        if (token !== pollToken) return;
        const qs = cursor ? `?since=${encodeURIComponent(cursor)}` : '';
        const json = await apiFetch<{
            cursor: string;
            changed: boolean;
            is_terminal: boolean;
            mission_run?: RunDetail['mission_run'];
            work_items?: RunDetail['work_items'];
            executions?: RunDetail['executions'];
            approvals?: RunDetail['approvals'];
            pause_work_item_id?: string;
        }>(`/api/v1/mission-runs/${runID}/stream${qs}`);
        if (json.code === 0 && json.data) {
            cursor = json.data.cursor;
            if (json.data.changed && activeRun.value && json.data.mission_run) {
                activeRun.value = {
                    ...activeRun.value,
                    mission_run: json.data.mission_run,
                    work_items: json.data.work_items ?? activeRun.value.work_items,
                    executions: json.data.executions ?? activeRun.value.executions,
                    approvals: json.data.approvals ?? activeRun.value.approvals,
                    pause_work_item_id: json.data.pause_work_item_id ?? activeRun.value.pause_work_item_id,
                };
                emit('status', json.data.mission_run.status);
            }
            if (json.data.is_terminal) {
                await loadFullRun(runID);
                return;
            }
        }
        await new Promise((resolve) => setTimeout(resolve, 450));
    }
}

async function continuePausedRun() {
    if (!activeRun.value) return;
    const runID = activeRun.value.mission_run.id;
    const json = await apiFetch(`/api/v1/mission-runs/${runID}/continue`, { method: 'POST' });
    if (json.code !== 0) {
        toast.error(json.message || t('continue_failed'));
        return;
    }
    revisionNote.value = '';
    await pollRun(runID);
}

async function revisePausedRun() {
    if (!activeRun.value || !revisionNote.value.trim()) {
        toast.error(t('revision_note_required'));
        return;
    }
    const runID = activeRun.value.mission_run.id;
    const json = await apiFetch(`/api/v1/mission-runs/${runID}/revise`, {
        method: 'POST',
        body: JSON.stringify({
            background: revisionNote.value.trim(),
        }),
    });
    if (json.code !== 0) {
        toast.error(json.message || t('revise_failed'));
        return;
    }
    revisionNote.value = '';
    await pollRun(runID);
}

async function cancelActiveRun() {
    if (!activeRun.value) return;
    const runID = activeRun.value.mission_run.id;
    const json = await apiFetch(`/api/v1/mission-runs/${runID}/cancel`, {
        method: 'POST',
        body: JSON.stringify({ reason: 'cancelled by user' }),
    });
    if (json.code !== 0) {
        toast.error(json.message || t('cancel_failed'));
        return;
    }
    await loadFullRun(runID);
}

async function pushMissionBranch() {
    if (!activeRun.value) return;
    pushingBranch.value = true;
    try {
        const runID = activeRun.value.mission_run.id;
        const json = await apiFetch<{ branch: string }>(`/api/v1/mission-runs/${runID}/vcs-push`, {
            method: 'POST',
        });
        if (json.code !== 0) {
            toast.error(json.message || t('push_failed'));
            return;
        }
        toast.success(json.data?.branch ? t('pushed_branch', { branch: json.data.branch }) : t('pushed'));
    } finally {
        pushingBranch.value = false;
    }
}

async function decideApproval(approvalID: string, decision: 'approved' | 'rejected') {
    if (!activeRun.value) return;
    decidingApproval.value = true;
    try {
        const json = await apiFetch(`/api/v1/approvals/${approvalID}/decide`, {
            method: 'POST',
            body: JSON.stringify({ decision, note: approvalNote.value }),
        });
        if (json.code !== 0) {
            toast.error(json.message || t('failed_to_submit_approval'));
            return;
        }
        approvalNote.value = '';
        await pollRun(activeRun.value.mission_run.id);
    } finally {
        decidingApproval.value = false;
    }
}

async function retryFailedWorkItem(workItemID: string) {
    if (!activeRun.value) return;
    retryingWorkItemID.value = workItemID;
    try {
        const json = await apiFetch(`/api/v1/work-items/${workItemID}/retry`, { method: 'POST' });
        if (json.code !== 0) {
            toast.error(json.message || t('retry_failed'));
            return;
        }
        await pollRun(activeRun.value.mission_run.id);
    } finally {
        retryingWorkItemID.value = '';
    }
}

async function saveArtifact(artifactID: string) {
    if (savingArtifactID.value) return;
    savingArtifactID.value = artifactID;
    try {
        const json = await apiFetch(`/api/v1/artifacts/${artifactID}/save-as-document`, { method: 'POST' });
        if (json.code !== 0) {
            toast.error(json.message || t('failed_to_save_as_document'));
            return;
        }
        savedDocs.value = { ...savedDocs.value, [artifactID]: true };
        toast.success(t('saved_as_project_document'));
    } finally {
        savingArtifactID.value = '';
    }
}

async function openArtifact(artifactID: string) {
    const json = await apiFetch<{ artifact: { id: string; name: string }; content: string }>(
        `/api/v1/artifacts/${artifactID}`,
    );
    if (json.code === 0 && json.data) {
        previewArtifact.value = json.data;
    }
}

watch(
    () => props.runId,
    (id) => {
        if (id) void pollRun(id);
    },
    { immediate: true },
);

watch(
    () => props.workflowTemplateId,
    () => {
        if (activeRun.value) void loadWorkflowStages();
    },
);

defineExpose({ pollRun, loadFullRun });
</script>

<template>
    <section v-if="activeRun" class="rounded-xl border border-zinc-200 bg-white p-5 shadow-xs sm:p-6">
        <div class="flex flex-wrap items-center justify-between gap-2">
            <h3 class="text-sm font-semibold text-zinc-900">{{ activeRun.mission.title }}</h3>
            <div class="flex flex-wrap items-center gap-2">
                <span
                    v-if="activeRun.integrity"
                    :class="
                        activeRun.integrity.verified
                            ? 'border-emerald-200 bg-emerald-50 text-emerald-700'
                            : 'border-red-200 bg-red-50 text-red-700'
                    "
                    class="rounded-full border px-2.5 py-0.5 text-[11px] font-medium"
                >
                    {{
                        activeRun.integrity.verified
                            ? t('integrity_verified_count_evidence_entries', { count: activeRun.integrity.checked_entries })
                            : t('integrity_issue')
                    }}
                </span>
                <span
                    :class="
                        activeRun.mission_run.status === 'waiting_approval'
                            ? 'bg-amber-100 text-amber-800'
                            : 'bg-zinc-100 text-zinc-700'
                    "
                    class="rounded px-2 py-0.5 text-xs"
                >
                    {{ statusLabel[activeRun.mission_run.status] || activeRun.mission_run.status }}
                </span>
                <button
                    v-if="['queued', 'running', 'waiting_approval', 'paused'].includes(activeRun.mission_run.status)"
                    type="button"
                    class="text-xs text-zinc-500 underline decoration-dotted hover:text-red-700"
                    @click="confirmCancelOpen = true"
                >
                    {{ t('cancel_run') }}
                </button>
                <template v-if="activeRun.mission_run.status === 'paused'">
                    <button type="button" class="rounded bg-zinc-900 px-2 py-0.5 text-xs text-white" @click="continuePausedRun">
                        {{ t('continue_run') }}
                    </button>
                </template>
                <button
                    v-if="activeRun.mission_run.status === 'completed' && (activeRun.artifacts || []).some((a) => a.artifact_type === 'code_patch')"
                    type="button"
                    class="rounded border border-zinc-300 bg-white px-2 py-0.5 text-xs text-zinc-700 disabled:opacity-50"
                    :disabled="pushingBranch"
                    @click="pushMissionBranch"
                >
                    {{ pushingBranch ? t('pushing') : t('push_ai_task_branch') }}
                </button>
            </div>
        </div>

        <p
            v-if="activeRun.mission_run.error_message"
            class="mt-3 rounded-lg border border-red-200 bg-red-50 px-3 py-2 text-xs text-red-700"
        >
            {{ activeRun.mission_run.error_message }}
        </p>
        <div v-if="activeRun.mission_run.status === 'paused'" class="mt-3 space-y-2 rounded-lg border border-amber-200 bg-amber-50 p-3">
            <p class="text-xs text-amber-900">{{ t('paused_for_review') }}</p>
            <textarea v-model="revisionNote" rows="2" class="w-full rounded border border-amber-200 px-2 py-1 text-xs" :placeholder="t('revision_note')" />
            <div class="flex flex-wrap gap-2">
                <button type="button" class="rounded border border-zinc-300 bg-white px-2 py-1 text-xs" @click="revisePausedRun()">
                    {{ t('follow_up') }}
                </button>
            </div>
        </div>

        <div v-if="progressSteps.length" class="mt-4 rounded-lg border border-zinc-200 bg-zinc-50/70 p-3">
            <div class="flex flex-wrap items-center justify-between gap-2">
                <p class="text-xs font-medium text-zinc-700">{{ t('workflow_progress') }}</p>
                <span class="text-[11px] text-zinc-500">
                    {{ t('step_progress_summary', { completed: progressSummary.completed, total: progressSummary.total }) }}
                </span>
            </div>
            <div class="mt-3 flex gap-2 overflow-x-auto pb-1">
                <div
                    v-for="(step, idx) in progressSteps"
                    :key="step.key"
                    class="min-w-[10rem] flex-1 rounded-lg border bg-white p-2"
                    :class="stepCardClass(step.status)"
                >
                    <div class="flex items-center gap-2">
                        <span
                            class="flex size-5 shrink-0 items-center justify-center rounded-full border text-[10px] font-semibold"
                            :class="stepBadgeClass(step.status)"
                        >
                            <template v-if="step.status === 'completed'">✓</template>
                            <template v-else-if="step.status === 'failed'">✕</template>
                            <template v-else>{{ idx + 1 }}</template>
                        </span>
                        <span class="truncate text-xs font-medium text-zinc-800">{{ step.label }}</span>
                    </div>
                    <p class="mt-1 flex flex-wrap items-center gap-1 text-[10px] text-zinc-500">
                        <span class="truncate">{{ step.meta }}</span>
                        <span class="rounded px-1 py-0.5" :class="stepStatusPillClass(step.status)">{{ stepStatusLabel(step.status) }}</span>
                    </p>
                    <div v-if="step.subSteps?.length" class="mt-2 space-y-1 border-t border-zinc-100 pt-1.5">
                        <p class="text-[10px] font-medium text-zinc-400">{{ t('team_substeps') }}</p>
                        <div v-for="sub in step.subSteps" :key="sub.key" class="flex items-center gap-1.5 text-[10px] text-zinc-600">
                            <span class="size-1.5 shrink-0 rounded-full" :class="stepDotClass(sub.status)"></span>
                            <span class="min-w-0 truncate">{{ sub.label }}</span>
                            <span v-if="sub.agent" class="truncate text-zinc-400">{{ agentLabel(sub.agent) }}</span>
                            <span class="ml-auto shrink-0" :class="stepTextClass(sub.status)">{{ stepStatusLabel(sub.status) }}</span>
                        </div>
                    </div>
                </div>
            </div>
        </div>

        <div v-if="activeRun.work_items?.length" class="mt-4">
            <p class="text-xs font-medium text-zinc-600">{{ t('execution_steps') }}{{ activeRun.work_items.length }} {{ t('text') }}</p>
            <div class="mt-2 space-y-2">
                <div
                    v-for="group in groupedWork"
                    :key="group.item.id"
                    class="rounded border px-2.5 py-1.5 text-[11px]"
                    :class="group.previous ? 'border-zinc-100 bg-zinc-50 text-zinc-400' : 'border-zinc-200 bg-zinc-50'"
                >
                    <div class="flex flex-wrap items-center gap-1.5">
                        <span v-if="group.previous" class="rounded bg-zinc-200 px-1.5 py-0.5 text-[10px] text-zinc-500">{{ t('previous_round') }}</span>
                        <span v-if="group.item.team_version_id" class="rounded bg-indigo-50 px-1.5 py-0.5 text-[10px] text-indigo-700">{{ t('agent_team_node') }}</span>
                        <span class="font-medium" :class="group.previous ? 'text-zinc-400 line-through' : ''">{{ workItemDisplayName(group.item) }}</span>
                        <span v-if="group.item.agent_id" class="font-mono text-[10px] text-zinc-400">{{ agentLabel(group.item.agent_id) }}</span>
                        <span :class="group.item.status === 'failed' ? 'text-red-700' : 'text-emerald-700'">{{ workItemLabel[group.item.status] || group.item.status }}</span>
                        <button
                            v-if="group.item.status === 'failed'"
                            type="button"
                            class="rounded border border-amber-300 bg-white px-1.5 py-0.5 text-[10px] text-amber-800 disabled:opacity-50"
                            :disabled="retryingWorkItemID === group.item.id"
                            @click="retryFailedWorkItem(group.item.id)"
                        >
                            {{ retryingWorkItemID === group.item.id ? t('retrying') : t('retry') }}
                        </button>
                    </div>
                    <div v-if="group.planDoc" class="mt-1.5 rounded border border-zinc-200 bg-white p-2">
                        <p class="mb-1 text-[10px] font-medium text-zinc-500">{{ t('lead_plan') }}</p>
                        <p v-if="group.planDoc.declined" class="text-[11px] text-red-700">
                            {{ t('lead_plan_declined') }}：{{ group.planDoc.reason || '—' }}
                        </p>
                        <ul v-else-if="group.planDoc.nodes?.length" class="space-y-1">
                            <li v-for="node in group.planDoc.nodes" :key="node.key" class="text-[11px] text-zinc-700">
                                <span class="font-medium">{{ node.title || node.key }}</span>
                                <span v-if="node.agent_id" class="ml-1 font-mono text-[10px] text-zinc-400">{{ agentLabel(node.agent_id) }}</span>
                                <span v-if="node.depends_on?.length" class="ml-1 text-[10px] text-zinc-400">← {{ node.depends_on.join(', ') }}</span>
                                <span v-if="node.brief" class="mt-0.5 block text-[10px] leading-relaxed text-zinc-500">{{ node.brief }}</span>
                            </li>
                        </ul>
                        <details class="mt-1.5">
                            <summary class="cursor-pointer text-[10px] text-zinc-400">{{ t('view_raw_lead_plan') }}</summary>
                            <pre class="mt-1 max-h-40 overflow-auto whitespace-pre-wrap break-all text-[10px] text-zinc-500">{{ group.planRaw }}</pre>
                        </details>
                    </div>
                    <details v-else-if="group.planRaw" class="mt-1.5">
                        <summary class="cursor-pointer text-[10px] text-zinc-400">{{ t('view_raw_lead_plan') }}</summary>
                        <pre class="mt-1 max-h-40 overflow-auto whitespace-pre-wrap break-all text-[10px] text-zinc-600">{{ group.planRaw }}</pre>
                    </details>
                    <div v-if="group.children.length" class="mt-1.5 space-y-1 border-l-2 border-indigo-100 pl-2">
                        <div v-for="entry in group.children" :key="entry.child.id" class="flex flex-wrap items-center gap-1.5">
                            <span class="font-medium" :class="isPreviousRound(entry.child, activeRun.work_items) ? 'text-zinc-400 line-through' : ''">{{ withRound(entry.planNode?.title || entry.child.title || entry.child.stage_name || '', entry.child.round) }}</span>
                            <span v-if="isPreviousRound(entry.child, activeRun.work_items)" class="rounded bg-zinc-200 px-1 text-[10px] text-zinc-500">{{ t('previous_round') }}</span>
                            <span v-if="entry.child.stage_name === 'synthesis'" class="rounded bg-zinc-100 px-1 text-[10px] text-zinc-500">{{ t('lead_synthesis') }}</span>
                            <span v-if="entry.child.agent_id || entry.planNode?.agent_id" class="font-mono text-[10px] text-zinc-400">{{ agentLabel(entry.child.agent_id || entry.planNode?.agent_id) }}</span>
                            <span :class="entry.child.status === 'failed' ? 'text-red-700' : 'text-emerald-700'">{{ workItemLabel[entry.child.status] || entry.child.status }}</span>
                            <button
                                v-if="entry.child.status === 'failed'"
                                type="button"
                                class="rounded border border-amber-300 bg-white px-1.5 py-0.5 text-[10px] text-amber-800 disabled:opacity-50"
                                :disabled="retryingWorkItemID === entry.child.id"
                                @click="retryFailedWorkItem(entry.child.id)"
                            >
                                {{ retryingWorkItemID === entry.child.id ? t('retrying') : t('retry') }}
                            </button>
                        </div>
                    </div>
                </div>
            </div>
        </div>

        <div v-if="activeRun.executions.length > 0 && latestExecutionView" class="mt-4 space-y-3">
            <template v-if="latestExecutionView.kind === 'protocol'">
                <div class="rounded-lg border border-zinc-200 bg-zinc-50 p-3 text-xs text-zinc-700">
                    <p class="font-medium text-zinc-800">
                        <template v-if="latestExecutionView.protocol?.kind === 'consults'">{{ t('protocol_consult_title') }}</template>
                        <template v-else-if="latestExecutionView.protocol?.kind === 'ruling'">{{ t('protocol_ruling_title') }}</template>
                        <template v-else-if="latestExecutionView.protocol?.kind === 'declined'">{{ t('protocol_declined_title') }}</template>
                        <template v-else>{{ t('protocol_plan_title') }}</template>
                    </p>
                    <ul class="mt-1.5 space-y-1">
                        <li v-for="(line, idx) in latestExecutionView.protocol?.lines || []" :key="idx" class="leading-relaxed text-zinc-600">
                            {{ line }}
                        </li>
                    </ul>
                    <details class="mt-2">
                        <summary class="cursor-pointer text-[11px] text-zinc-500">{{ t('view_raw_protocol_json') }}</summary>
                        <pre class="mt-1.5 max-h-40 overflow-auto whitespace-pre-wrap break-all rounded bg-zinc-100 p-2 text-[10px] text-zinc-600">{{ latestExecutionView.raw }}</pre>
                    </details>
                </div>
            </template>
            <template v-else-if="latestExecutionView.kind === 'markdown'">
                <MarkdownView v-if="latestExecutionView.body" :source="latestExecutionView.body" max-height="28rem" />
                <div
                    v-if="latestExecutionView.receipts.length"
                    class="rounded-lg border border-zinc-300 bg-zinc-100 p-3 text-[11px] text-zinc-700"
                >
                    <p class="font-medium text-zinc-800">{{ t('delivery_receipt') }}</p>
                    <ul class="mt-1.5 space-y-1.5">
                        <li
                            v-for="(item, idx) in latestExecutionView.receipts"
                            :key="idx"
                            class="rounded border border-zinc-200 bg-white/70 px-2.5 py-1.5 font-mono text-[10px] text-zinc-600"
                        >
                            <template v-if="item.fields.length">
                                <span v-for="field in item.fields" :key="field.key" class="mr-3 inline-block break-all">
                                    <span class="text-zinc-400">{{ field.key }}:</span> {{ field.value }}
                                </span>
                            </template>
                            <span v-else class="break-all">{{ item.raw }}</span>
                        </li>
                    </ul>
                </div>
            </template>
            <pre
                v-else
                class="overflow-x-auto whitespace-pre-wrap break-all rounded-lg bg-zinc-50 p-4 text-xs leading-relaxed text-zinc-800"
            >{{ latestExecutionView.error || t('waiting_for_background_execution') }}</pre>
            <details class="mt-2 text-[11px] text-zinc-500">
                <summary class="cursor-pointer select-none text-zinc-500">{{ t('technical_details_snapshot_ids') }}</summary>
                <div class="mt-1.5 flex flex-col gap-1 font-mono text-[11px] text-zinc-500">
                    <span>Workflow: {{ activeRun.snapshot?.workflow_version_id || activeRun.mission_run.workflow_version_id || '—' }}</span>
                    <span>Team: {{ snapshotTeamLabel || t('single_agent') }}</span>
                    <span>
                        Agents:
                        <template v-if="snapshotAgentIDs.length">
                            <span v-for="(id, idx) in snapshotAgentIDs" :key="id">
                                {{ idx > 0 ? '；' : '' }}{{ agentNames[id] ? `${agentNames[id]} (${id})` : id }}
                            </span>
                        </template>
                        <template v-else>{{ t('single_agent') }}</template>
                    </span>
                    <span v-if="activeRun.snapshot?.config_snapshot_hash">ConfigSnapshotHash: {{ activeRun.snapshot.config_snapshot_hash }}</span>
                    <span v-if="activeRun.context?.manifest_hash">ContextManifestHash: {{ activeRun.context.manifest_hash }}</span>
                    <span v-for="src in activeRun.context?.sources || []" :key="src.source_id">{{ src.source_type }}: {{ src.source_id }}</span>
                </div>
            </details>
        </div>

        <div v-if="activeRun.context?.sources?.length" class="mt-5 border-t border-zinc-100 pt-4">
            <p class="text-xs font-medium text-zinc-700">{{ t('context_used') }}</p>
            <p class="mt-1 text-[11px] text-zinc-400">{{ t('context_frozen_hint') }}</p>
            <ul class="mt-2 space-y-1.5">
                <li v-for="src in activeRun.context.sources" :key="src.source_id" class="flex items-center gap-2 text-xs text-zinc-700">
                    <span class="rounded px-1.5 py-0.5 text-[11px]" :class="src.source_type === 'document' ? 'bg-zinc-100 text-zinc-600' : 'bg-emerald-50 text-emerald-700'">
                        {{ src.source_type === 'document' ? t('documents') : t('artifact') }}
                    </span>
                    <span>{{ src.label || src.source_id }}</span>
                </li>
            </ul>
        </div>

        <div v-if="activeRun.artifacts?.length" class="mt-5 border-t border-zinc-100 pt-4">
            <p class="text-xs font-medium text-zinc-700">{{ t('deliverables') }}</p>
            <ul class="mt-2 space-y-2">
                <li
                    v-for="art in activeRun.artifacts"
                    :key="art.id"
                    class="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-zinc-200 bg-zinc-50 px-3 py-2 text-xs"
                >
                    <div>
                        <span class="font-medium">{{ art.name }}</span>
                        <span class="ml-2 font-mono text-[11px] text-zinc-500">
                            {{ art.content_sha256.slice(0, 16) }}… · {{ art.size_bytes }} B
                        </span>
                    </div>
                    <div class="flex gap-2">
                        <button
                            type="button"
                            class="rounded border border-zinc-300 bg-white px-2.5 py-1"
                            @click="openArtifact(art.id)"
                        >
                            {{ t('preview') }}
                        </button>
                        <button
                            type="button"
                            class="rounded border border-zinc-300 bg-white px-2.5 py-1 disabled:opacity-50"
                            :disabled="savingArtifactID === art.id"
                            @click="saveArtifact(art.id)"
                        >
                            {{ savedDocs[art.id] ? t('saved_as_document') : t('save_as_project_document') }}
                        </button>
                        <a
                            :href="`/api/v1/artifacts/${art.id}/download`"
                            class="rounded bg-zinc-900 px-2.5 py-1 text-white"
                        >
                            {{ t('download') }}
                        </a>
                    </div>
                </li>
            </ul>
        </div>

        <div v-if="previewArtifact && previewSplit" class="mt-4 rounded-lg border border-zinc-200 bg-zinc-50 p-4">
            <div class="mb-2 flex items-center justify-between">
                <span class="text-xs font-semibold">{{ previewArtifact.artifact.name }}</span>
                <button type="button" class="text-xs text-zinc-500 underline" @click="previewArtifact = null">{{ t('close') }}</button>
            </div>
            <MarkdownView :source="previewSplit.body" max-height="24rem" />
            <div
                v-if="previewSplit.receipts.length"
                class="mt-3 rounded-lg border border-zinc-300 bg-zinc-100 p-3 text-[11px] text-zinc-700"
            >
                <p class="font-medium text-zinc-800">{{ t('delivery_receipt') }}</p>
                <ul class="mt-1.5 space-y-1.5">
                    <li
                        v-for="(item, idx) in previewSplit.receipts"
                        :key="idx"
                        class="rounded border border-zinc-200 bg-white/70 px-2.5 py-1.5 font-mono text-[10px] text-zinc-600"
                    >
                        <template v-if="item.fields.length">
                            <span v-for="field in item.fields" :key="field.key" class="mr-3 inline-block break-all">
                                <span class="text-zinc-400">{{ field.key }}:</span> {{ field.value }}
                            </span>
                        </template>
                        <span v-else class="break-all">{{ item.raw }}</span>
                    </li>
                </ul>
            </div>
        </div>

        <div
            v-for="apr in (activeRun.approvals || []).filter((a) => a.status === 'pending')"
            :key="apr.id"
            class="mt-4 rounded-lg border border-amber-300 bg-amber-50 p-4"
        >
            <p class="text-xs font-semibold text-amber-900">{{ t('waiting_for_human_approval') }} {{ apr.stage_name }}</p>
            <p class="mt-1 text-xs text-amber-800">{{ apr.requested_reason }}</p>
            <p class="mt-1 text-[11px] text-amber-700">{{ t('run_approval_review_hint') }}</p>
            <input
                v-model="approvalNote"
                type="text"
                :placeholder="t('approval_note_optional')"
                class="mt-2.5 w-full rounded border border-amber-300 bg-white px-3 py-1.5 text-xs"
            />
            <div class="mt-3 flex flex-wrap gap-2">
                <button
                    type="button"
                    :disabled="decidingApproval"
                    class="rounded bg-emerald-700 px-3.5 py-1.5 text-xs font-medium text-white disabled:opacity-50"
                    @click="decideApproval(apr.id, 'approved')"
                >
                    {{ t('approve') }}
                </button>
                <button
                    type="button"
                    :disabled="decidingApproval"
                    class="rounded border border-red-300 bg-white px-3.5 py-1.5 text-xs font-medium text-red-700 disabled:opacity-50"
                    @click="decideApproval(apr.id, 'rejected')"
                >
                    {{ t('reject') }}
                </button>
            </div>
        </div>
        <ConfirmDialog
            :open="confirmCancelOpen"
            :title="t('cancel_run')"
            :message="t('run_cancel_confirm')"
            :confirm-label="t('cancel_run')"
            danger
            @cancel="confirmCancelOpen = false"
            @confirm="confirmCancelOpen = false; cancelActiveRun()"
        />
    </section>
    <p v-else class="text-xs text-zinc-400">{{ t('loading_mission_details') }}</p>
</template>
