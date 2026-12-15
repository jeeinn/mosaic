<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import { apiFetch } from '@/lib/api';
import { useToast } from '@/composables/useToast';
import ConfirmDialog from '@/components/ConfirmDialog.vue';
import MarkdownView from '@/components/MarkdownView.vue';
import type { RunDetail } from '@/lib/types';
import { t } from '@/lib/i18n';

const props = defineProps<{ runId: string }>();
const emit = defineEmits<{ (e: 'status', status: string): void }>();

const activeRun = ref<RunDetail | null>(null);
const errorMsg = ref('');
const approvalNote = ref('');
const decidingApproval = ref(false);
const retryingWorkItemID = ref('');
const pushingBranch = ref(false);
const confirmCancelOpen = ref(false);
const toast = useToast();
const previewArtifact = ref<{ artifact: { id: string; name: string }; content: string } | null>(null);
const savedDocs = ref<Record<string, boolean>>({});
const savingArtifactID = ref('');
let pollToken = 0;

// Human-readable run states (audit U-8: no bare machine status in the UI).
const statusLabel: Record<string, string> = {
    queued: t('排队中'),
    planning: t('规划中'),
    running: t('执行中'),
    waiting_approval: t('等待审批'),
    paused: t('已暂停'),
    completed: t('已完成'),
    failed: t('失败'),
    cancelled: t('已取消'),
};
const workItemLabel: Record<string, string> = {
    pending: t('待就绪'),
    ready: t('待执行'),
    running: t('执行中'),
    succeeded: t('已完成'),
    failed: t('失败'),
    blocked: t('阻塞'),
    cancelled: t('已取消'),
};

// Snapshot agent ids arrive as a JSON array string; render them as a readable list (audit U-7).
const agentVersionIDs = computed(() => {
    const raw = activeRun.value?.snapshot?.agent_version_ids_json;
    if (!raw) return activeRun.value?.mission_run.agent_version_id || '—';
    try {
        const ids = JSON.parse(raw);
        return Array.isArray(ids) && ids.length ? ids.join(', ') : '—';
    } catch {
        return raw;
    }
});

async function loadFullRun(runID: string) {
    const json = await apiFetch<RunDetail>(`/api/v1/mission-runs/${runID}`);
    if (json.code === 0 && json.data) {
        activeRun.value = json.data;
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

async function cancelActiveRun() {
    if (!activeRun.value) return;
    const runID = activeRun.value.mission_run.id;
    const json = await apiFetch(`/api/v1/mission-runs/${runID}/cancel`, {
        method: 'POST',
        body: JSON.stringify({ reason: 'cancelled by user' }),
    });
    if (json.code !== 0) {
        errorMsg.value = json.message || t('取消失败');
        return;
    }
    await loadFullRun(runID);
}

async function pushMissionBranch() {
    if (!activeRun.value) return;
    errorMsg.value = '';
    pushingBranch.value = true;
    try {
        const runID = activeRun.value.mission_run.id;
        const json = await apiFetch<{ branch: string }>(`/api/v1/mission-runs/${runID}/vcs-push`, {
            method: 'POST',
        });
        if (json.code !== 0) {
            errorMsg.value = json.message || t('推送失败');
            return;
        }
        toast.success(json.data?.branch ? t('已推送 {branch}', { branch: json.data.branch }) : t('已推送'));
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
            errorMsg.value = json.message || t('审批提交失败');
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
    errorMsg.value = '';
    retryingWorkItemID.value = workItemID;
    try {
        const json = await apiFetch(`/api/v1/work-items/${workItemID}/retry`, { method: 'POST' });
        if (json.code !== 0) {
            errorMsg.value = json.message || t('重试失败');
            return;
        }
        await pollRun(activeRun.value.mission_run.id);
    } finally {
        retryingWorkItemID.value = '';
    }
}

async function saveArtifact(artifactID: string) {
    if (savingArtifactID.value) return;
    errorMsg.value = '';
    savingArtifactID.value = artifactID;
    try {
        const json = await apiFetch(`/api/v1/artifacts/${artifactID}/save-as-document`, { method: 'POST' });
        if (json.code !== 0) {
            toast.error(json.message || t('存成资料失败'));
            return;
        }
        savedDocs.value = { ...savedDocs.value, [artifactID]: true };
        toast.success(t('已存成项目资料'));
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
                            ? t('✓ 完整性校验通过 · {count} 条证据', { count: activeRun.integrity.checked_entries })
                            : t('✕ 完整性异常')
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
                    v-if="['queued', 'running', 'waiting_approval'].includes(activeRun.mission_run.status)"
                    type="button"
                    class="text-xs text-zinc-500 underline decoration-dotted hover:text-red-700"
                    @click="confirmCancelOpen = true"
                >
                    {{ t('取消执行') }}
                </button>
                <button
                    v-if="activeRun.mission_run.status === 'completed' && (activeRun.artifacts || []).some((a) => a.artifact_type === 'code_patch')"
                    type="button"
                    class="rounded border border-zinc-300 bg-white px-2 py-0.5 text-xs text-zinc-700 disabled:opacity-50"
                    :disabled="pushingBranch"
                    @click="pushMissionBranch"
                >
                    {{ pushingBranch ? t('推送中…') : t('推送 ai/task 分支') }}
                </button>
            </div>
        </div>

        <p v-if="errorMsg" class="mt-2 text-xs text-red-600">{{ errorMsg }}</p>
        <p
            v-if="activeRun.mission_run.error_message"
            class="mt-3 rounded-lg border border-red-200 bg-red-50 px-3 py-2 text-xs text-red-700"
        >
            {{ activeRun.mission_run.error_message }}
        </p>

        <div v-if="activeRun.work_items?.length" class="mt-4">
            <p class="text-xs font-medium text-zinc-600">{{ t('执行步骤（') }}{{ activeRun.work_items.length }} {{ t('步）') }}</p>
            <div class="mt-2 flex flex-wrap gap-2">
                <span
                    v-for="wi in activeRun.work_items"
                    :key="wi.id"
                    class="inline-flex items-center gap-1.5 rounded border border-zinc-200 bg-zinc-50 px-2.5 py-1 text-[11px]"
                >
                    <span class="font-medium">{{ wi.stage_name || wi.title }}</span>
                    <span
                        class=""
                        :class="wi.status === 'failed' ? 'text-red-700' : 'text-emerald-700'"
                    >{{ workItemLabel[wi.status] || wi.status }}</span>
                    <button
                        v-if="wi.status === 'failed'"
                        type="button"
                        class="rounded border border-amber-300 bg-white px-1.5 py-0.5 text-[10px] text-amber-800 disabled:opacity-50"
                        :disabled="retryingWorkItemID === wi.id"
                        @click="retryFailedWorkItem(wi.id)"
                    >
                        {{ retryingWorkItemID === wi.id ? t('重试中…') : t('重试') }}
                    </button>
                </span>
            </div>
        </div>

        <div v-if="activeRun.executions.length > 0" class="mt-4 space-y-3">
            <MarkdownView
                v-if="activeRun.executions[activeRun.executions.length - 1].output_text"
                :source="activeRun.executions[activeRun.executions.length - 1].output_text || ''"
                max-height="28rem"
            />
            <pre
                v-else
                class="overflow-x-auto whitespace-pre-wrap break-all rounded-lg bg-zinc-50 p-4 text-xs leading-relaxed text-zinc-800"
            >{{ activeRun.executions[activeRun.executions.length - 1].error_message || t('等待后台执行…') }}</pre>
            <details class="mt-2 text-[11px] text-zinc-500">
                <summary class="cursor-pointer select-none text-zinc-500">{{ t('技术详情（快照标识）') }}</summary>
                <div class="mt-1.5 flex flex-col gap-1 font-mono text-[11px] text-zinc-500">
                    <span>WorkflowVersion: {{ activeRun.snapshot?.workflow_version_id || activeRun.mission_run.workflow_version_id || '—' }}</span>
                    <span>TeamVersion: {{ activeRun.snapshot?.team_version_id || activeRun.mission_run.team_version_id || t('—（单 Agent）') }}</span>
                    <span>AgentVersions: {{ agentVersionIDs }}</span>
                    <span v-if="activeRun.snapshot?.config_snapshot_hash">ConfigSnapshotHash: {{ activeRun.snapshot.config_snapshot_hash }}</span>
                    <span v-if="activeRun.context?.manifest_hash">ContextManifestHash: {{ activeRun.context.manifest_hash }}</span>
                    <span v-for="src in activeRun.context?.sources || []" :key="src.source_id">{{ src.source_type }}: {{ src.source_id }}</span>
                </div>
            </details>
        </div>

        <div v-if="activeRun.context?.sources?.length" class="mt-5 border-t border-zinc-100 pt-4">
            <p class="text-xs font-medium text-zinc-700">{{ t('使用的上下文') }}</p>
            <p class="mt-1 text-[11px] text-zinc-400">{{ t('本次执行启动时冻结的资料与交付物，之后的修改不影响已执行内容。') }}</p>
            <ul class="mt-2 space-y-1.5">
                <li v-for="src in activeRun.context.sources" :key="src.source_id" class="flex items-center gap-2 text-xs text-zinc-700">
                    <span class="rounded px-1.5 py-0.5 text-[11px]" :class="src.source_type === 'document' ? 'bg-zinc-100 text-zinc-600' : 'bg-emerald-50 text-emerald-700'">
                        {{ src.source_type === 'document' ? t('资料') : t('交付物') }}
                    </span>
                    <span>{{ src.label || src.source_id }}</span>
                </li>
            </ul>
        </div>

        <div v-if="activeRun.artifacts?.length" class="mt-5 border-t border-zinc-100 pt-4">
            <p class="text-xs font-medium text-zinc-700">{{ t('交付成果') }}</p>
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
                            {{ t('预览') }}
                        </button>
                        <button
                            type="button"
                            class="rounded border border-zinc-300 bg-white px-2.5 py-1 disabled:opacity-50"
                            :disabled="savingArtifactID === art.id"
                            @click="saveArtifact(art.id)"
                        >
                            {{ savedDocs[art.id] ? t('已存成资料') : t('存成项目资料') }}
                        </button>
                        <a
                            :href="`/api/v1/artifacts/${art.id}/download`"
                            class="rounded bg-zinc-900 px-2.5 py-1 text-white"
                        >
                            {{ t('下载') }}
                        </a>
                    </div>
                </li>
            </ul>
        </div>

        <div v-if="previewArtifact" class="mt-4 rounded-lg border border-zinc-200 bg-zinc-50 p-4">
            <div class="mb-2 flex items-center justify-between">
                <span class="text-xs font-semibold">{{ previewArtifact.artifact.name }}</span>
                <button type="button" class="text-xs text-zinc-500 underline" @click="previewArtifact = null">{{ t('关闭') }}</button>
            </div>
            <MarkdownView :source="previewArtifact.content" max-height="24rem" />
        </div>

        <div
            v-for="apr in (activeRun.approvals || []).filter((a) => a.status === 'pending')"
            :key="apr.id"
            class="mt-4 rounded-lg border border-amber-300 bg-amber-50 p-4"
        >
            <p class="text-xs font-semibold text-amber-900">{{ t('等待人工审批 ·') }} {{ apr.stage_name }}</p>
            <p class="mt-1 text-xs text-amber-800">{{ apr.requested_reason }}</p>
            <p class="mt-1 text-[11px] text-amber-700">{{ t('请先核对上方阶段产出与交付成果，再决定批准或驳回。') }}</p>
            <input
                v-model="approvalNote"
                type="text"
                :placeholder="t('审批备注（可选）')"
                class="mt-2.5 w-full rounded border border-amber-300 bg-white px-3 py-1.5 text-xs"
            />
            <div class="mt-3 flex flex-wrap gap-2">
                <button
                    type="button"
                    :disabled="decidingApproval"
                    class="rounded bg-emerald-700 px-3.5 py-1.5 text-xs font-medium text-white disabled:opacity-50"
                    @click="decideApproval(apr.id, 'approved')"
                >
                    {{ t('批准') }}
                </button>
                <button
                    type="button"
                    :disabled="decidingApproval"
                    class="rounded border border-red-300 bg-white px-3.5 py-1.5 text-xs font-medium text-red-700 disabled:opacity-50"
                    @click="decideApproval(apr.id, 'rejected')"
                >
                    {{ t('驳回') }}
                </button>
            </div>
        </div>
        <ConfirmDialog
            :open="confirmCancelOpen"
            :title="t('取消执行')"
            :message="t('取消后本次执行将终止，已完成阶段与产物保留，可在任务列表重新发起。')"
            :confirm-label="t('取消执行')"
            danger
            @cancel="confirmCancelOpen = false"
            @confirm="confirmCancelOpen = false; cancelActiveRun()"
        />
    </section>
    <p v-else class="text-xs text-zinc-400">{{ t('加载任务详情…') }}</p>
</template>
