<script setup lang="ts">
import { ref } from 'vue';
import { router } from '@inertiajs/vue3';
import AppShell from '@/layouts/AppShell.vue';
import { apiFetch } from '@/lib/api';
import { useToast } from '@/composables/useToast';
import type { AgentRow, AppPageProps, TeamRow, WorkflowRow, WorkflowVersionRow } from '@/lib/types';
import { t } from '@/lib/i18n';

const props = defineProps<AppPageProps & { workflow_id: string }>();
const toast = useToast();

const STAGE_PRESETS = [
    'planning',
    'research',
    'execution',
    'develop',
    'test',
    'review',
    'human_approval',
] as const;

// stage_role is the source of execution semantics; renaming a stage must not change behaviour
// (ARCHITECTURE.md §4.3a / P2-2).
const STAGE_ROLES = [
    { value: 'planning', label: t('planning') },
    { value: 'research', label: t('research') },
    { value: 'report', label: t('report') },
    { value: 'writing', label: t('writing') },
    { value: 'develop', label: t('encoding_clone_repo') },
    { value: 'test', label: t('test_sandbox_run') },
    { value: 'review', label: t('review') },
    { value: 'other', label: t('other_no_special_behavior') },
] as const;

const ROLE_BY_STAGE_NAME: Record<string, string> = {
    planning: 'planning',
    research: 'research',
    report: 'report',
    writing: 'writing',
    develop: 'develop',
    test: 'test',
    review: 'review',
    human_approval: 'review',
};

function deriveRole(name: string, explicit?: string): string {
    if (explicit) return explicit;
    return ROLE_BY_STAGE_NAME[name] || 'other';
}

type StageDraft = {
    name: string;
    required: boolean;
    requires_approval: boolean;
    pause_after: boolean;
    executor_kind: 'agent' | 'team';
    agent_id: string;
    team_id: string;
    stage_role: string;
    depends_on: string[];
    nameMode: 'preset' | 'custom';
};

function toDraft(partial: Partial<StageDraft> & { name?: string }): StageDraft {
    const name = partial.name || '';
    const isPreset = STAGE_PRESETS.includes(name as (typeof STAGE_PRESETS)[number]);
    return {
        name,
        required: partial.required !== false,
        requires_approval: !!partial.requires_approval,
        pause_after: partial.pause_after === true,
        executor_kind: partial.team_id ? 'team' : partial.executor_kind || 'agent',
        agent_id: partial.agent_id || '',
        team_id: partial.team_id || '',
        stage_role: deriveRole(name, partial.stage_role),
        depends_on: [...(partial.depends_on || [])],
        nameMode: name && !isPreset ? 'custom' : 'preset',
    };
}

const workflow = ref<WorkflowRow | null>(null);
const agents = ref<AgentRow[]>([]);
const teams = ref<TeamRow[]>([]);
const versions = ref<WorkflowVersionRow[]>([]);
const editStages = ref<StageDraft[]>([]);

function stageSummary(stagesJSON: string): string {
    try {
        const stages = JSON.parse(stagesJSON) as StageDraft[];
        return stages
            .map((s) => {
                const who = s.team_id
                    ? teams.value.find((tm) => tm.id === s.team_id)?.name || s.team_id
                    : agents.value.find((a) => a.id === s.agent_id)?.name || s.agent_id || '';
                const gate = s.requires_approval ? t('approval_bracketed') : '';
                const role = s.stage_role ? `{${s.stage_role}}` : '';
                return `${s.name}${role}${who ? `(${who})` : ''}${gate}`;
            })
            .join(' → ');
    } catch {
        return '—';
    }
}

function emptyStage(): StageDraft {
    return toDraft({ pause_after: true });
}

function addStage() {
    editStages.value.push(emptyStage());
}

function removeStage(idx: number) {
    if (editStages.value.length <= 1) return;
    editStages.value.splice(idx, 1);
}

function moveStage(idx: number, dir: -1 | 1) {
    const next = idx + dir;
    if (next < 0 || next >= editStages.value.length) return;
    const tmp = editStages.value[idx];
    editStages.value[idx] = editStages.value[next];
    editStages.value[next] = tmp;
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
    if (value === 'human_approval') {
        st.requires_approval = true;
        st.agent_id = '';
        st.team_id = '';
    }
}

function onApprovalToggle(st: StageDraft) {
    if (st.requires_approval) {
        st.agent_id = '';
        st.team_id = '';
    }
    if (st.requires_approval && !st.name.trim()) {
        st.name = 'human_approval';
        st.stage_role = 'review';
        st.nameMode = 'preset';
    }
}

function otherStageNames(idx: number): string[] {
    const own = editStages.value[idx]?.name.trim();
    const names: string[] = [];
    editStages.value.forEach((s, i) => {
        const name = s.name.trim();
        if (i !== idx && name && name !== own && !names.includes(name)) names.push(name);
    });
    return names;
}

function toggleDep(st: StageDraft, name: string) {
    const has = st.depends_on.includes(name);
    st.depends_on = has ? st.depends_on.filter((d) => d !== name) : [...st.depends_on, name];
}

function normalizeStages(stages: StageDraft[]) {
    return stages
        .filter((s) => s.name.trim())
        .map((s) => {
            const deps = (s.depends_on || []).map((d) => d.trim()).filter((d) => d && d !== s.name.trim());
            return {
                name: s.name.trim(),
                required: s.required !== false,
                requires_approval: !!s.requires_approval,
                pause_after: s.requires_approval ? false : !!s.pause_after,
                executor_kind: s.requires_approval ? undefined : s.executor_kind,
                agent_id: s.requires_approval || s.executor_kind !== 'agent' ? undefined : s.agent_id || undefined,
                team_id: s.requires_approval || s.executor_kind !== 'team' ? undefined : s.team_id || undefined,
                stage_role: s.stage_role || undefined,
                depends_on: deps.length ? deps : undefined,
            };
        });
}

async function load() {
    const [wf, ag, tm, ver] = await Promise.all([
        apiFetch<{ items: WorkflowRow[] }>('/api/v1/workflows'),
        apiFetch<{ items: AgentRow[] }>('/api/v1/agents'),
        apiFetch<{ items: TeamRow[] }>('/api/v1/teams'),
        apiFetch<{ items: WorkflowVersionRow[] }>(`/api/v1/workflows/${props.workflow_id}/versions`),
    ]);
    if (ag.code === 0 && ag.data) agents.value = ag.data.items;
    if (tm.code === 0 && tm.data) teams.value = tm.data.items;
    if (wf.code === 0 && wf.data) {
        workflow.value = wf.data.items.find((w) => w.id === props.workflow_id) || null;
    }
    versions.value = ver.code === 0 && ver.data ? ver.data.items : [];
    const latest = versions.value[versions.value.length - 1];
    try {
        const stages = JSON.parse(latest?.stages_json || '[]') as StageDraft[];
        editStages.value = stages.length
            ? stages.map((s) =>
                  toDraft({
                      name: s.name || '',
                      required: s.required !== false,
                      requires_approval: !!s.requires_approval,
                      pause_after: !!s.pause_after,
                      executor_kind: s.team_id ? 'team' : 'agent',
                      agent_id: s.agent_id || '',
                      team_id: s.team_id || '',
                      stage_role: s.stage_role || '',
                      depends_on: s.depends_on || [],
                  }),
              )
            : [emptyStage()];
    } catch {
        editStages.value = [emptyStage()];
    }
}

async function publish() {
    const filled = editStages.value.filter((s) => s.name.trim());
    if (filled.length === 0) {
        toast.error(t('at_least_one_stage_is_required'));
        return;
    }
    if (filled.some((s) => !s.requires_approval && s.executor_kind !== 'team' && !s.agent_id)) {
        toast.error(t('each_non_approval_stage_must_select_an_agent'));
        return;
    }
    if (filled.some((s) => !s.requires_approval && s.executor_kind === 'team' && !s.team_id)) {
        toast.error(t('each_team_stage_must_select_a_team'));
        return;
    }
    const stages = normalizeStages(editStages.value);
    const json = await apiFetch(`/api/v1/workflows/${props.workflow_id}`, {
        method: 'PUT',
        body: JSON.stringify({ stages }),
    });
    if (json.code === 0) {
        toast.success(t('new_version_published'));
        router.visit('/orchestration/workflows');
        return;
    }
    toast.error(json.message || t('publish_failed'));
}
</script>

<template>
    <AppShell v-bind="props" :title="t('orchestration_publish_workflow')" @ready="load" @context-changed="load">
        <div class="mb-4 flex flex-wrap items-center justify-between gap-2">
            <p class="text-xs text-zinc-500">{{ workflow?.name || props.workflow_id }} {{ t('append_only_publish_a_new_version') }}</p>
            <a href="/orchestration/workflows" class="text-xs text-zinc-500 underline">{{ t('back_to_list') }}</a>
        </div>

        <section class="mb-4 rounded-xl border border-zinc-200 bg-white p-5">
            <h2 class="text-sm font-medium">{{ t('version_history') }}</h2>
            <p v-for="ver in versions" :key="ver.id" class="mt-2 text-[11px] text-zinc-600">
                v{{ ver.version_number }} · {{ stageSummary(ver.stages_json) }}
            </p>
        </section>

        <section class="rounded-xl border border-zinc-200 bg-white p-5">
            <form class="space-y-2" @submit.prevent="publish">
                <div
                    v-for="(st, idx) in editStages"
                    :key="'e-' + idx"
                    class="grid gap-2 rounded border border-zinc-100 bg-zinc-50 p-2 lg:grid-cols-[minmax(8rem,1fr)_minmax(8rem,1fr)_7rem_minmax(8rem,1fr)_auto]"
                >
                    <div class="space-y-1">
                        <select
                            v-if="st.nameMode === 'preset'"
                            class="w-full rounded border border-zinc-300 px-2 py-1 text-xs"
                            :value="STAGE_PRESETS.includes(st.name as (typeof STAGE_PRESETS)[number]) ? st.name : ''"
                            @change="onPresetSelect(st, ($event.target as HTMLSelectElement).value)"
                        >
                            <option value="" disabled>{{ t('select_stage_name') }}</option>
                            <option v-for="p in STAGE_PRESETS" :key="p" :value="p">{{ p }}</option>
                            <option value="__custom__">{{ t('custom') }}</option>
                        </select>
                        <template v-else>
                            <input v-model="st.name" :placeholder="t('custom_stage_name')" class="w-full rounded border border-zinc-300 px-2 py-1 text-xs" />
                            <button type="button" class="text-[10px] text-zinc-500 underline" @click="st.nameMode = 'preset'; onNameModeChange(st)">
                                {{ t('switch_back_to_preset') }}
                            </button>
                        </template>
                    </div>
                    <select v-model="st.stage_role" class="rounded border border-zinc-300 px-2 py-1 text-xs" :title="t('execution_role_renaming_does_not_affect_behavior')">
                        <option v-for="r in STAGE_ROLES" :key="r.value" :value="r.value">{{ r.label }}</option>
                    </select>
                    <select v-model="st.executor_kind" :disabled="st.requires_approval" class="rounded border border-zinc-300 px-2 py-1 text-xs disabled:bg-zinc-100 disabled:text-zinc-400">
                        <option value="agent">{{ t('single_agent_node') }}</option>
                        <option value="team">{{ t('agent_team_node') }}</option>
                    </select>
                    <select v-if="st.executor_kind === 'team'" v-model="st.team_id" :disabled="st.requires_approval" class="rounded border border-zinc-300 px-2 py-1 text-xs disabled:bg-zinc-100 disabled:text-zinc-400">
                        <option value="" disabled>{{ st.requires_approval ? t('human_gate_no_agent') : t('select_team') }}</option>
                        <option v-for="tm in teams" :key="tm.id" :value="tm.id">{{ tm.name }}</option>
                    </select>
                    <select v-else v-model="st.agent_id" :disabled="st.requires_approval" class="rounded border border-zinc-300 px-2 py-1 text-xs disabled:bg-zinc-100 disabled:text-zinc-400">
                        <option value="" disabled>{{ st.requires_approval ? t('human_gate_no_agent') : t('select_agent') }}</option>
                        <option v-for="agt in agents" :key="agt.id" :value="agt.id">{{ agt.name }}</option>
                    </select>
                    <div class="flex flex-wrap items-center gap-x-3 gap-y-1 text-[11px] text-zinc-600 lg:col-span-4">
                        <span>{{ t('dependencies') }}</span>
                        <span v-if="otherStageNames(idx).length === 0">{{ t('reuse_previous_stage_when_no_other_stages_exist') }}</span>
                        <label v-for="other in otherStageNames(idx)" :key="other" class="flex items-center gap-1">
                            <input type="checkbox" :checked="st.depends_on.includes(other)" @change="toggleDep(st, other)" />
                            {{ other }}
                        </label>
                    </div>
                    <div class="flex flex-wrap items-center gap-2 text-xs">
                        <label class="flex items-center gap-1">
                            <input v-model="st.requires_approval" type="checkbox" @change="onApprovalToggle(st)" />
                            {{ t('human_approval') }}
                        </label>
                        <label v-if="!st.requires_approval" class="flex items-center gap-1">
                            <input v-model="st.pause_after" type="checkbox" />
                            {{ t('pause_after_stage') }}
                        </label>
                        <button type="button" class="rounded border border-zinc-300 px-1.5 py-0.5 disabled:opacity-30" :disabled="idx === 0" @click="moveStage(idx, -1)">
                            ↑
                        </button>
                        <button
                            type="button"
                            class="rounded border border-zinc-300 px-1.5 py-0.5 disabled:opacity-30"
                            :disabled="idx === editStages.length - 1"
                            @click="moveStage(idx, 1)"
                        >
                            ↓
                        </button>
                        <button type="button" class="underline text-zinc-500" @click="removeStage(idx)">{{ t('remove') }}</button>
                    </div>
                </div>
                <div class="flex gap-2">
                    <button type="button" class="rounded border border-zinc-300 px-2.5 py-1 text-xs" @click="addStage">{{ t('add_stage') }}</button>
                    <button type="submit" class="rounded bg-zinc-900 px-3 py-1.5 text-xs text-white">{{ t('publish_new_version') }}</button>
                </div>
            </form>
        </section>
    </AppShell>
</template>
