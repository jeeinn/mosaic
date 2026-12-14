<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue';
import { router } from '@inertiajs/vue3';
import { apiFetch } from '@/lib/api';
import type { ProjectRepoRow, ProjectSummary, WorkflowRow } from '@/lib/types';

const props = defineProps<{ open: boolean }>();
const emit = defineEmits<{ close: []; submitted: [missionId: string] }>();

const step = ref(1);
const goal = ref('');
const projects = ref<ProjectSummary[]>([]);
const workflows = ref<WorkflowRow[]>([]);
const selectedProjectID = ref('');
const selectedWorkflowID = ref('');
const projectRepoCount = ref(0);
const submitting = ref(false);
const errorMsg = ref('');

const maxStep = 4;

const selectedProject = computed(() => projects.value.find((p) => p.id === selectedProjectID.value));
const selectedWorkflow = computed(() => workflows.value.find((w) => w.id === selectedWorkflowID.value));

const needsRepos = computed(() => {
    const kind = selectedProject.value?.kind || '';
    const wfName = (selectedWorkflow.value?.name || '').toLowerCase();
    return kind === 'development' || wfName.includes('development');
});

const canStart = computed(() => {
    if (!goal.value.trim() || !selectedProjectID.value || !selectedWorkflowID.value) return false;
    if (needsRepos.value && projectRepoCount.value < 1) return false;
    return true;
});

async function loadOptions() {
    const [p, wf] = await Promise.all([
        apiFetch<{ items: ProjectSummary[] }>('/api/v1/projects'),
        apiFetch<{ items: WorkflowRow[] }>('/api/v1/workflows'),
    ]);
    if (p.code === 0 && p.data) projects.value = p.data.items;
    if (wf.code === 0 && wf.data) workflows.value = wf.data.items;
    if (!selectedProjectID.value && projects.value.length) {
        selectedProjectID.value = projects.value[0].id;
    }
    if (!selectedWorkflowID.value && workflows.value.length) {
        selectedWorkflowID.value = workflows.value[0].id;
    }
    await refreshRepoCount();
}

async function refreshRepoCount() {
    projectRepoCount.value = 0;
    if (!selectedProjectID.value) return;
    const json = await apiFetch<{ items: ProjectRepoRow[] }>(
        `/api/v1/project-repos?project_id=${encodeURIComponent(selectedProjectID.value)}`,
    );
    if (json.code === 0 && json.data) projectRepoCount.value = json.data.items.length;
}

function next() {
    errorMsg.value = '';
    if (step.value === 1 && !goal.value.trim()) {
        errorMsg.value = '请填写任务目标';
        return;
    }
    if (step.value === 2 && !selectedProjectID.value) {
        errorMsg.value = '请选择项目，或先去工作区创建';
        return;
    }
    if (step.value === 3 && !selectedWorkflowID.value) {
        errorMsg.value = '请选择工作流，或先去编排配置';
        return;
    }
    if (step.value < maxStep) step.value += 1;
}

function back() {
    errorMsg.value = '';
    if (step.value > 1) step.value -= 1;
}

async function submit() {
    errorMsg.value = '';
    if (!canStart.value) {
        if (needsRepos.value && projectRepoCount.value < 1) {
            errorMsg.value = '该项目尚未登记仓库，请先到编排 · 仓库登记';
        } else {
            errorMsg.value = '请完成项目与工作流选择';
        }
        return;
    }
    submitting.value = true;
    try {
        const json = await apiFetch<{ mission?: { id: string }; mission_run: { id: string } }>(
            '/api/v1/team-missions',
            {
                method: 'POST',
                body: JSON.stringify({
                    project_id: selectedProjectID.value,
                    workflow_template_id: selectedWorkflowID.value,
                    goal: goal.value.trim(),
                    entry_source: 'wizard',
                    scene_type: 'custom',
                }),
            },
        );
        if (json.code !== 0 || !json.data) throw new Error(json.message || '提交失败');
        let missionID = json.data.mission?.id || '';
        const runID = json.data.mission_run.id;
        if (!missionID && runID) {
            const detail = await apiFetch<{ mission: { id: string } }>(`/api/v1/mission-runs/${runID}`);
            missionID = detail.data?.mission.id || '';
        }
        emit('submitted', missionID || runID);
        emit('close');
        if (missionID) router.visit(`/missions/${missionID}`);
        else router.visit('/missions');
    } catch (e) {
        errorMsg.value = e instanceof Error ? e.message : '提交失败';
    } finally {
        submitting.value = false;
    }
}

watch(
    () => props.open,
    (v) => {
        if (v) {
            step.value = 1;
            errorMsg.value = '';
            void loadOptions();
        }
    },
);

watch(selectedProjectID, () => {
    void refreshRepoCount();
});

onMounted(() => {
    if (props.open) void loadOptions();
});
</script>

<template>
    <div v-if="open" class="fixed inset-0 z-[60] flex items-end justify-center sm:items-center">
        <div class="absolute inset-0 bg-zinc-900/40" @click="emit('close')" />
        <div
            class="relative z-10 flex max-h-[92vh] w-full max-w-lg flex-col overflow-hidden rounded-t-2xl border border-zinc-200 bg-white shadow-lg sm:rounded-xl"
        >
            <div class="flex items-center justify-between border-b border-zinc-200 px-4 py-3">
                <div>
                    <h2 class="text-sm font-semibold">新建任务</h2>
                    <p class="text-[11px] text-zinc-500">步骤 {{ step }} / {{ maxStep }} · 目标 → 项目 → 工作流 → 开始</p>
                </div>
                <button type="button" class="text-xs text-zinc-500 underline" @click="emit('close')">关闭</button>
            </div>

            <div class="flex-1 overflow-y-auto px-4 py-4">
                <div v-if="step === 1" class="space-y-3">
                    <label class="block text-xs font-medium text-zinc-700">任务目标</label>
                    <textarea
                        v-model="goal"
                        rows="4"
                        class="w-full rounded-lg border border-zinc-300 px-3 py-2 text-sm"
                        placeholder="描述你要完成的需求或问题…"
                    />
                </div>

                <div v-else-if="step === 2" class="space-y-3">
                    <label class="block text-xs font-medium text-zinc-700">选择项目</label>
                    <select
                        v-if="projects.length"
                        v-model="selectedProjectID"
                        class="w-full rounded border border-zinc-300 px-2.5 py-1.5 text-xs"
                    >
                        <option v-for="p in projects" :key="p.id" :value="p.id">{{ p.name }}（{{ p.kind }}）</option>
                    </select>
                    <p v-else class="text-xs text-amber-700">
                        暂无项目。
                        <a href="/workspace" class="underline">去工作区创建项目</a>
                    </p>
                    <p v-if="selectedProjectID" class="text-[11px] text-zinc-500">
                        已绑定仓库：{{ projectRepoCount }} 个（只读摘要；在编排 · 仓库管理）
                    </p>
                </div>

                <div v-else-if="step === 3" class="space-y-3">
                    <label class="block text-xs font-medium text-zinc-700">选择工作流</label>
                    <select
                        v-if="workflows.length"
                        v-model="selectedWorkflowID"
                        class="w-full rounded border border-zinc-300 px-2.5 py-1.5 text-xs"
                    >
                        <option v-for="w in workflows" :key="w.id" :value="w.id">{{ w.name }}</option>
                    </select>
                    <p v-else class="text-xs text-amber-700">
                        暂无工作流。
                        <a href="/orchestration/workflows" class="underline">去编排配置工作流</a>
                    </p>
                    <p v-if="needsRepos && projectRepoCount < 1" class="text-xs text-amber-700">
                        该研发流需要至少 1 个已登记仓库。
                        <a
                            :href="`/orchestration/repos?project_id=${encodeURIComponent(selectedProjectID)}`"
                            class="underline"
                        >去编排 · 仓库登记</a>
                    </p>
                </div>

                <div v-else class="space-y-2 text-xs text-zinc-700">
                    <p><span class="text-zinc-500">目标：</span>{{ goal }}</p>
                    <p><span class="text-zinc-500">项目：</span>{{ selectedProject?.name }}（{{ selectedProject?.kind }}）</p>
                    <p><span class="text-zinc-500">工作流：</span>{{ selectedWorkflow?.name }}</p>
                    <p v-if="needsRepos" class="text-[11px] text-zinc-500">仓库数：{{ projectRepoCount }}</p>
                    <p class="text-[11px] text-zinc-400">Agent / Team / 仓库请在编排页配置；向导仅发起。</p>
                </div>

                <p v-if="errorMsg" class="mt-3 text-xs text-red-600">{{ errorMsg }}</p>
            </div>

            <div class="flex items-center justify-between gap-2 border-t border-zinc-200 px-4 py-3">
                <button
                    type="button"
                    class="rounded border border-zinc-300 px-3 py-1.5 text-xs disabled:opacity-40"
                    :disabled="step === 1 || submitting"
                    @click="back"
                >
                    上一步
                </button>
                <button
                    v-if="step < maxStep"
                    type="button"
                    class="rounded bg-zinc-900 px-4 py-1.5 text-xs font-medium text-white"
                    @click="next"
                >
                    下一步
                </button>
                <button
                    v-else
                    type="button"
                    class="rounded bg-zinc-900 px-4 py-1.5 text-xs font-medium text-white disabled:opacity-50"
                    :disabled="submitting || !canStart"
                    @click="submit"
                >
                    {{ submitting ? '提交中…' : '开始' }}
                </button>
            </div>
        </div>
    </div>
</template>
