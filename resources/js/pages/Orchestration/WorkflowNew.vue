<script setup lang="ts">
import { ref } from 'vue';
import { router } from '@inertiajs/vue3';
import AppShell from '@/layouts/AppShell.vue';
import { apiFetch } from '@/lib/api';
import { useToast } from '@/composables/useToast';
import type { AgentRow, AppPageProps, TeamRow } from '@/lib/types';
import { t } from '@/lib/i18n';

const props = defineProps<AppPageProps>();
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
        executor_kind: partial.executor_kind || 'agent',
        agent_id: partial.agent_id || '',
        team_id: partial.team_id || '',
        stage_role: deriveRole(name, partial.stage_role),
        depends_on: [...(partial.depends_on || [])],
        nameMode: name && !isPreset ? 'custom' : 'preset',
    };
}

const agents = ref<AgentRow[]>([]);
const teams = ref<TeamRow[]>([]);
const form = ref({
    name: '',
    description: '',
    stages: [
        toDraft({ name: 'planning', pause_after: true }),
        toDraft({ name: 'execution', pause_after: true }),
        toDraft({ name: 'human_approval', requires_approval: true }),
    ] as StageDraft[],
});

async function load() {
    const [ag, tm] = await Promise.all([
        apiFetch<{ items: AgentRow[] }>('/api/v1/agents'),
        apiFetch<{ items: TeamRow[] }>('/api/v1/teams'),
    ]);
    if (ag.code === 0 && ag.data) agents.value = ag.data.items;
    if (tm.code === 0 && tm.data) teams.value = tm.data.items;
}

function addStage() {
    form.value.stages.push(toDraft({ pause_after: true }));
}

function removeStage(idx: number) {
    if (form.value.stages.length <= 1) return;
    form.value.stages.splice(idx, 1);
}

function moveStage(idx: number, dir: -1 | 1) {
    const next = idx + dir;
    if (next < 0 || next >= form.value.stages.length) return;
    const tmp = form.value.stages[idx];
    form.value.stages[idx] = form.value.stages[next];
    form.value.stages[next] = tmp;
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
        st.stage_role = 'other';
        return;
    }
    st.nameMode = 'preset';
    st.name = value;
    st.stage_role = deriveRole(value);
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
        st.stage_role = 'review';
    }
    if (st.requires_approval && !st.name.trim()) {
        st.name = 'human_approval';
        st.nameMode = 'preset';
    }
}

function otherStageNames(idx: number): string[] {
    const own = form.value.stages[idx]?.name.trim();
    const names: string[] = [];
    form.value.stages.forEach((s, i) => {
        const name = s.name.trim();
        if (i !== idx && name && name !== own && !names.includes(name)) names.push(name);
    });
    return names;
}

function toggleDep(st: StageDraft, name: string) {
    const has = st.depends_on.includes(name);
    st.depends_on = has ? st.depends_on.filter((d) => d !== name) : [...st.depends_on, name];
}

async function submit() {
    if (!form.value.name.trim()) {
        toast.error(t('enter_a_name'));
        return;
    }
    const filled = form.value.stages.filter((s) => s.name.trim());
    if (filled.length === 0) {
        toast.error(t('at_least_one_stage_is_required'));
        return;
    }
    if (filled.some((s) => !s.requires_approval && s.executor_kind === 'agent' && !s.agent_id)) {
        toast.error(t('each_non_approval_stage_must_select_an_agent'));
        return;
    }
    if (filled.some((s) => !s.requires_approval && s.executor_kind === 'team' && !s.team_id)) {
        toast.error(t('each_team_stage_must_select_a_team'));
        return;
    }
    const stages = filled.map((s) => {
        const name = s.name.trim();
        const deps = (s.depends_on || []).map((d) => d.trim()).filter((d) => d && d !== name);
        return {
            name,
            required: s.required !== false,
            requires_approval: !!s.requires_approval,
        pause_after: s.requires_approval ? false : !!s.pause_after,
            executor_kind: s.requires_approval ? undefined : s.executor_kind,
            agent_id: s.requires_approval || s.executor_kind !== 'agent' ? undefined : s.agent_id,
            team_id: s.requires_approval || s.executor_kind !== 'team' ? undefined : s.team_id,
            stage_role: s.stage_role || undefined,
            depends_on: deps.length ? deps : undefined,
        };
    });
    const json = await apiFetch('/api/v1/workflows', {
        method: 'POST',
        body: JSON.stringify({
            name: form.value.name.trim(),
            description: form.value.description.trim(),
            stages,
        }),
    });
    if (json.code === 0) {
        toast.success(t('workflow_created'));
        router.visit('/orchestration/workflows');
        return;
    }
    toast.error(json.message || t('creation_failed'));
}
</script>

<template>
    <AppShell v-bind="props" :title="t('orchestration_new_workflow')" @ready="load" @context-changed="load">
        <div class="mb-4 flex flex-wrap items-center justify-between gap-2">
            <p class="text-xs text-zinc-500">{{ t('workflows_stages_help') }}</p>
            <a href="/orchestration/workflows" class="text-xs text-zinc-500 underline">{{ t('back_to_list') }}</a>
        </div>

        <section class="rounded-xl border border-zinc-200 bg-white p-5">
            <form class="space-y-3" @submit.prevent="submit">
                <div class="grid gap-2 sm:grid-cols-2">
                    <input v-model="form.name" required :placeholder="t('name')" class="rounded border border-zinc-300 px-2.5 py-1.5 text-xs" />
                    <input v-model="form.description" :placeholder="t('description')" class="rounded border border-zinc-300 px-2.5 py-1.5 text-xs" />
                </div>
                <div
                    v-for="(st, idx) in form.stages"
                    :key="'c-' + idx"
                    class="grid gap-2 rounded border border-zinc-100 bg-zinc-50 p-2 lg:grid-cols-[minmax(7rem,1fr)_6rem_6rem_minmax(8rem,1fr)_auto]"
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
                    <div class="flex flex-wrap items-center gap-x-3 gap-y-1 text-[11px] text-zinc-600 lg:col-span-5">
                        <span>{{ t('dependencies') }}</span>
                        <span v-if="otherStageNames(idx).length === 0">{{ t('reuse_previous_stage_when_no_other_stages_exist') }}</span>
                        <label v-for="other in otherStageNames(idx)" :key="other" class="flex items-center gap-1">
                            <input type="checkbox" :checked="st.depends_on.includes(other)" @change="toggleDep(st, other)" />
                            {{ other }}
                        </label>
                    </div>
                    <div class="flex flex-wrap items-center gap-2 text-xs lg:col-span-5">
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
                            :disabled="idx === form.stages.length - 1"
                            @click="moveStage(idx, 1)"
                        >
                            ↓
                        </button>
                        <button type="button" class="underline text-zinc-500" @click="removeStage(idx)">{{ t('remove') }}</button>
                    </div>
                </div>
                <div class="flex gap-2">
                    <button type="button" class="rounded border border-zinc-300 px-2.5 py-1 text-xs" @click="addStage">{{ t('add_stage') }}</button>
                    <button type="submit" class="rounded bg-zinc-900 px-3 py-1.5 text-xs text-white">{{ t('create') }}</button>
                </div>
            </form>
        </section>
    </AppShell>
</template>
