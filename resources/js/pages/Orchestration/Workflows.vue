<script setup lang="ts">
import { ref } from 'vue';
import AppShell from '@/layouts/AppShell.vue';
import { apiFetch } from '@/lib/api';
import type { AgentRow, AppPageProps, WorkflowRow, WorkflowVersionRow } from '@/lib/types';

const props = defineProps<AppPageProps>();

const STAGE_PRESETS = [
    'planning',
    'research',
    'execution',
    'develop',
    'test',
    'review',
    'human_approval',
] as const;

type StageDraft = {
    name: string;
    required: boolean;
    requires_approval: boolean;
    agent_id: string;
    responsibility: string;
    nameMode: 'preset' | 'custom';
};

const workflows = ref<WorkflowRow[]>([]);
const agents = ref<AgentRow[]>([]);
const openID = ref('');
const versions = ref<WorkflowVersionRow[]>([]);
const msg = ref('');

function toDraft(partial: Partial<StageDraft> & { name?: string }): StageDraft {
    const name = partial.name || '';
    const isPreset = STAGE_PRESETS.includes(name as (typeof STAGE_PRESETS)[number]);
    return {
        name,
        required: partial.required !== false,
        requires_approval: !!partial.requires_approval,
        agent_id: partial.agent_id || '',
        responsibility: partial.responsibility || '',
        nameMode: name && !isPreset ? 'custom' : 'preset',
    };
}

const createForm = ref({
    name: '',
    description: '',
    stages: [
        toDraft({ name: 'planning', responsibility: 'planning' }),
        toDraft({ name: 'execution' }),
        toDraft({ name: 'human_approval', requires_approval: true }),
    ] as StageDraft[],
});
const editStages = ref<StageDraft[]>([]);

function stageSummary(stagesJSON: string): string {
    try {
        const stages = JSON.parse(stagesJSON) as StageDraft[];
        return stages
            .map((s) => {
                const who = s.agent_id || s.responsibility || '';
                const gate = s.requires_approval ? ' [审批]' : '';
                return `${s.name}${who ? `(${who})` : ''}${gate}`;
            })
            .join(' → ');
    } catch {
        return '—';
    }
}

function emptyStage(): StageDraft {
    return toDraft({});
}

async function load() {
    const [wf, ag] = await Promise.all([
        apiFetch<{ items: WorkflowRow[] }>('/api/v1/workflows'),
        apiFetch<{ items: AgentRow[] }>('/api/v1/agents'),
    ]);
    if (wf.code === 0 && wf.data) workflows.value = wf.data.items;
    if (ag.code === 0 && ag.data) agents.value = ag.data.items;
}

function addStage(target: 'create' | 'edit') {
    if (target === 'create') createForm.value.stages.push(emptyStage());
    else editStages.value.push(emptyStage());
}

function removeStage(target: 'create' | 'edit', idx: number) {
    const list = target === 'create' ? createForm.value.stages : editStages.value;
    if (list.length <= 1) return;
    list.splice(idx, 1);
}

function moveStage(target: 'create' | 'edit', idx: number, dir: -1 | 1) {
    const list = target === 'create' ? createForm.value.stages : editStages.value;
    const next = idx + dir;
    if (next < 0 || next >= list.length) return;
    const tmp = list[idx];
    list[idx] = list[next];
    list[next] = tmp;
}

function onNameModeChange(st: StageDraft) {
    if (st.nameMode === 'preset') {
        if (!STAGE_PRESETS.includes(st.name as (typeof STAGE_PRESETS)[number])) {
            st.name = 'planning';
        }
    }
}

function onPresetSelect(st: StageDraft, value: string) {
    if (value === '__custom__') {
        st.nameMode = 'custom';
        st.name = '';
        return;
    }
    st.nameMode = 'preset';
    st.name = value;
    if (value === 'human_approval') st.requires_approval = true;
}

function onApprovalToggle(st: StageDraft) {
    if (st.requires_approval && !st.name.trim()) {
        st.name = 'human_approval';
        st.nameMode = 'preset';
    }
}

function normalizeStages(stages: StageDraft[]) {
    return stages
        .filter((s) => s.name.trim())
        .map((s) => ({
            name: s.name.trim(),
            required: s.required !== false,
            requires_approval: !!s.requires_approval,
            agent_id: s.agent_id || undefined,
            responsibility: s.responsibility.trim() || undefined,
        }));
}

async function createWorkflow() {
    msg.value = '';
    if (!createForm.value.name.trim()) {
        msg.value = '请填写名称';
        return;
    }
    const stages = normalizeStages(createForm.value.stages);
    if (stages.length === 0) {
        msg.value = '至少需要一个阶段';
        return;
    }
    const json = await apiFetch('/api/v1/workflows', {
        method: 'POST',
        body: JSON.stringify({
            name: createForm.value.name.trim(),
            description: createForm.value.description.trim(),
            stages,
        }),
    });
    msg.value = json.code === 0 ? 'Workflow 已创建' : json.message || '创建失败';
    if (json.code === 0) {
        createForm.value.name = '';
        createForm.value.description = '';
        await load();
    }
}

async function toggle(workflowID: string) {
    if (openID.value === workflowID) {
        openID.value = '';
        return;
    }
    const json = await apiFetch<{ items: WorkflowVersionRow[] }>(`/api/v1/workflows/${workflowID}/versions`);
    versions.value = json.code === 0 && json.data ? json.data.items : [];
    const latest = versions.value[versions.value.length - 1];
    try {
        const stages = JSON.parse(latest?.stages_json || '[]') as StageDraft[];
        editStages.value = stages.length
            ? stages.map((s) =>
                  toDraft({
                      name: s.name || '',
                      required: s.required !== false,
                      requires_approval: !!s.requires_approval,
                      agent_id: s.agent_id || '',
                      responsibility: s.responsibility || '',
                  }),
              )
            : [emptyStage()];
    } catch {
        editStages.value = [emptyStage()];
    }
    openID.value = workflowID;
}

async function publish(workflowID: string) {
    msg.value = '';
    const stages = normalizeStages(editStages.value);
    if (stages.length === 0) {
        msg.value = '至少需要一个阶段';
        return;
    }
    const json = await apiFetch(`/api/v1/workflows/${workflowID}`, {
        method: 'PUT',
        body: JSON.stringify({ stages }),
    });
    msg.value = json.code === 0 ? '已发布 Workflow 新版本' : json.message || '发布失败';
    if (json.code === 0) {
        openID.value = '';
        await toggle(workflowID);
    }
}

async function archive(workflowID: string) {
    msg.value = '';
    if (!confirm('确认归档该 Workflow？归档后向导与列表将不再显示，历史版本仍保留（Append-Only）。')) return;
    const json = await apiFetch(`/api/v1/workflows/${workflowID}/archive`, { method: 'POST' });
    msg.value = json.code === 0 ? '已归档' : json.message || '归档失败';
    if (json.code === 0) {
        openID.value = '';
        await load();
    }
}
</script>

<template>
    <AppShell v-bind="props" title="编排 · Workflows" @ready="load" @context-changed="load">
        <p class="mb-4 text-xs text-zinc-500">
            用有序阶段列表配置工作流（名称 · 执行者 · 人工审批）。用上下箭头调整顺序；不做可视化拖拽编辑器。
        </p>
        <p v-if="msg" class="mb-3 text-xs text-emerald-700">{{ msg }}</p>

        <section class="mb-6 rounded-xl border border-zinc-200 bg-white p-5">
            <h2 class="text-sm font-medium">新建 Workflow</h2>
            <form class="mt-3 space-y-3" @submit.prevent="createWorkflow">
                <div class="grid gap-2 sm:grid-cols-2">
                    <input v-model="createForm.name" required placeholder="名称" class="rounded border border-zinc-300 px-2.5 py-1.5 text-xs" />
                    <input v-model="createForm.description" placeholder="描述" class="rounded border border-zinc-300 px-2.5 py-1.5 text-xs" />
                </div>
                <div
                    v-for="(st, idx) in createForm.stages"
                    :key="'c-' + idx"
                    class="grid gap-2 rounded border border-zinc-100 bg-zinc-50 p-2 lg:grid-cols-[minmax(8rem,1fr)_minmax(8rem,1fr)_minmax(6rem,1fr)_auto]"
                >
                    <div class="space-y-1">
                        <select
                            v-if="st.nameMode === 'preset'"
                            class="w-full rounded border border-zinc-300 px-2 py-1 text-xs"
                            :value="STAGE_PRESETS.includes(st.name as (typeof STAGE_PRESETS)[number]) ? st.name : ''"
                            @change="onPresetSelect(st, ($event.target as HTMLSelectElement).value)"
                        >
                            <option value="" disabled>选择阶段名</option>
                            <option v-for="p in STAGE_PRESETS" :key="p" :value="p">{{ p }}</option>
                            <option value="__custom__">自定义…</option>
                        </select>
                        <template v-else>
                            <input v-model="st.name" placeholder="自定义阶段名" class="w-full rounded border border-zinc-300 px-2 py-1 text-xs" />
                            <button type="button" class="text-[10px] text-zinc-500 underline" @click="st.nameMode = 'preset'; onNameModeChange(st)">
                                改回预设
                            </button>
                        </template>
                    </div>
                    <select v-model="st.agent_id" class="rounded border border-zinc-300 px-2 py-1 text-xs">
                        <option value="">（按职责匹配）</option>
                        <option v-for="agt in agents" :key="agt.id" :value="agt.id">{{ agt.name }}</option>
                    </select>
                    <input v-model="st.responsibility" placeholder="职责（可选）" class="rounded border border-zinc-300 px-2 py-1 text-xs" />
                    <div class="flex flex-wrap items-center gap-2 text-xs">
                        <label class="flex items-center gap-1">
                            <input v-model="st.requires_approval" type="checkbox" @change="onApprovalToggle(st)" />
                            人工审批
                        </label>
                        <button type="button" class="rounded border border-zinc-300 px-1.5 py-0.5 disabled:opacity-30" :disabled="idx === 0" @click="moveStage('create', idx, -1)">
                            ↑
                        </button>
                        <button
                            type="button"
                            class="rounded border border-zinc-300 px-1.5 py-0.5 disabled:opacity-30"
                            :disabled="idx === createForm.stages.length - 1"
                            @click="moveStage('create', idx, 1)"
                        >
                            ↓
                        </button>
                        <button type="button" class="underline text-zinc-500" @click="removeStage('create', idx)">移除</button>
                    </div>
                </div>
                <div class="flex gap-2">
                    <button type="button" class="rounded border border-zinc-300 px-2.5 py-1 text-xs" @click="addStage('create')">加阶段</button>
                    <button type="submit" class="rounded bg-zinc-900 px-3 py-1.5 text-xs text-white">创建</button>
                </div>
            </form>
        </section>

        <ul class="space-y-2">
            <li v-for="wf in workflows" :key="wf.id" class="rounded-xl border border-zinc-200 bg-white px-4 py-3 text-xs">
                <div class="flex flex-wrap items-center justify-between gap-2">
                    <div>
                        <span class="font-medium">{{ wf.name }}</span>
                        <span class="ml-2 text-zinc-500">{{ wf.description }}</span>
                    </div>
                    <div class="flex gap-2">
                        <button type="button" class="underline" @click="toggle(wf.id)">阶段与版本</button>
                        <button type="button" class="text-zinc-500 underline" @click="archive(wf.id)">归档</button>
                    </div>
                </div>
                <div v-if="openID === wf.id" class="mt-3 space-y-2 border-t border-zinc-100 pt-3">
                    <p v-for="ver in versions" :key="ver.id" class="text-[11px] text-zinc-600">
                        v{{ ver.version_number }} · {{ stageSummary(ver.stages_json) }}
                    </p>
                    <div
                        v-for="(st, idx) in editStages"
                        :key="'e-' + idx"
                        class="grid gap-2 rounded border border-zinc-100 bg-zinc-50 p-2 lg:grid-cols-[minmax(8rem,1fr)_minmax(8rem,1fr)_minmax(6rem,1fr)_auto]"
                    >
                        <div class="space-y-1">
                            <select
                                v-if="st.nameMode === 'preset'"
                                class="w-full rounded border border-zinc-300 px-2 py-1 text-xs"
                                :value="STAGE_PRESETS.includes(st.name as (typeof STAGE_PRESETS)[number]) ? st.name : ''"
                                @change="onPresetSelect(st, ($event.target as HTMLSelectElement).value)"
                            >
                                <option value="" disabled>选择阶段名</option>
                                <option v-for="p in STAGE_PRESETS" :key="p" :value="p">{{ p }}</option>
                                <option value="__custom__">自定义…</option>
                            </select>
                            <template v-else>
                                <input v-model="st.name" placeholder="自定义阶段名" class="w-full rounded border border-zinc-300 px-2 py-1 text-xs" />
                                <button type="button" class="text-[10px] text-zinc-500 underline" @click="st.nameMode = 'preset'; onNameModeChange(st)">
                                    改回预设
                                </button>
                            </template>
                        </div>
                        <select v-model="st.agent_id" class="rounded border border-zinc-300 px-2 py-1 text-xs">
                            <option value="">（按职责匹配）</option>
                            <option v-for="agt in agents" :key="agt.id" :value="agt.id">{{ agt.name }}</option>
                        </select>
                        <input v-model="st.responsibility" placeholder="职责（可选）" class="rounded border border-zinc-300 px-2 py-1 text-xs" />
                        <div class="flex flex-wrap items-center gap-2 text-xs">
                            <label class="flex items-center gap-1">
                                <input v-model="st.requires_approval" type="checkbox" @change="onApprovalToggle(st)" />
                                人工审批
                            </label>
                            <button type="button" class="rounded border border-zinc-300 px-1.5 py-0.5 disabled:opacity-30" :disabled="idx === 0" @click="moveStage('edit', idx, -1)">
                                ↑
                            </button>
                            <button
                                type="button"
                                class="rounded border border-zinc-300 px-1.5 py-0.5 disabled:opacity-30"
                                :disabled="idx === editStages.length - 1"
                                @click="moveStage('edit', idx, 1)"
                            >
                                ↓
                            </button>
                            <button type="button" class="underline text-zinc-500" @click="removeStage('edit', idx)">移除</button>
                        </div>
                    </div>
                    <div class="flex gap-2">
                        <button type="button" class="rounded border border-zinc-300 px-2.5 py-1" @click="addStage('edit')">加阶段</button>
                        <button type="button" class="rounded bg-zinc-900 px-2.5 py-1 text-white" @click="publish(wf.id)">发布新版本</button>
                    </div>
                </div>
            </li>
        </ul>
    </AppShell>
</template>
