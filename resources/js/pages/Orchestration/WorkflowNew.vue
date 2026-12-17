<script setup lang="ts">
import { ref } from 'vue';
import { router } from '@inertiajs/vue3';
import AppShell from '@/layouts/AppShell.vue';
import { apiFetch } from '@/lib/api';
import { useToast } from '@/composables/useToast';
import type { AgentRow, AppPageProps, TeamRow } from '@/lib/types';
import { t } from '@/lib/i18n';
import { STAGE_NAME_PRESETS, envDraftFrom, envPayload, envSummary, isStagePreset, stageNameLabel, type StageEnvInput } from '@/lib/workflowStages';

const props = defineProps<AppPageProps>();
const toast = useToast();

type StageDraft = {
    name: string;
    required: boolean;
    requires_approval: boolean;
    pause_after: boolean;
    executor_kind: 'agent' | 'team';
    agent_id: string;
    team_id: string;
    stage_role: string;
    clone_repo: boolean;
    sandbox: boolean;
    push_after_approval: boolean;
    envTouched: boolean;
    depends_on: string[];
    nameMode: 'preset' | 'custom';
};

function toDraft(partial: Partial<StageDraft> & { name?: string; env?: StageEnvInput | null }): StageDraft {
    const name = partial.name || '';
    const isPreset = isStagePreset(name);
    const env = envDraftFrom({ stage_role: partial.stage_role, env: partial.env });
    const stageRole = partial.stage_role || (name === 'human_approval' ? 'review' : 'other');
    return {
        name,
        required: partial.required !== false,
        requires_approval: !!partial.requires_approval,
        pause_after: partial.pause_after === true,
        executor_kind: partial.executor_kind || 'agent',
        agent_id: partial.agent_id || '',
        team_id: partial.team_id || '',
        stage_role: stageRole,
        clone_repo: env.clone_repo,
        sandbox: env.sandbox,
        push_after_approval: env.push_after_approval,
        envTouched: env.envTouched,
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
        if (!isStagePreset(st.name)) {
            st.name = 'planning';
        }
    }
}

function clearEnv(st: StageDraft) {
    st.clone_repo = false;
    st.sandbox = false;
    st.push_after_approval = false;
    st.envTouched = false;
}

function touchEnv(st: StageDraft) {
    st.envTouched = true;
    if (st.sandbox) st.clone_repo = true;
    if (!st.clone_repo) st.sandbox = false;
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
        st.stage_role = 'review';
        st.depends_on = [];
        clearEnv(st);
    }
}

function isApprovalDraft(st: StageDraft): boolean {
    const name = st.name.trim().toLowerCase();
    return !!st.requires_approval || name === 'human_approval' || name === 'approval';
}

function onApprovalToggle(st: StageDraft) {
    if (st.requires_approval) {
        st.agent_id = '';
        st.team_id = '';
        st.stage_role = 'review';
        st.depends_on = [];
        clearEnv(st);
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
        // Human approval is a final gate, not a DAG node, so it cannot be a dependency target.
        if (i !== idx && name && name !== own && !isApprovalDraft(s) && !names.includes(name)) names.push(name);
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
    const seenNames = new Set<string>();
    for (const s of filled) {
        const name = s.name.trim();
        const key = name.toLowerCase();
        if (seenNames.has(key)) {
            toast.error(t('workflow_duplicate_stage_name', { name }));
            return;
        }
        seenNames.add(key);
    }
    const approvalStages = filled.filter(isApprovalDraft);
    if (approvalStages.length > 1) {
        toast.error(t('workflow_only_one_approval'));
        return;
    }
    if (approvalStages.length === 1 && !isApprovalDraft(filled[filled.length - 1])) {
        toast.error(t('workflow_approval_must_be_last'));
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
    const executableNames = new Set(
        filled.filter((s) => !isApprovalDraft(s)).map((s) => s.name.trim().toLowerCase()),
    );
    const stages = filled.map((s) => {
        const name = s.name.trim();
        const approval = isApprovalDraft(s);
        const deps = approval
            ? []
            : (s.depends_on || [])
                  .map((d) => d.trim())
                  .filter((d) => d && d.toLowerCase() !== name.toLowerCase() && executableNames.has(d.toLowerCase()));
        return {
            name,
            required: s.required !== false,
            requires_approval: !!s.requires_approval,
        pause_after: s.requires_approval ? false : !!s.pause_after,
            executor_kind: s.requires_approval ? undefined : s.executor_kind,
            agent_id: s.requires_approval || s.executor_kind !== 'agent' ? undefined : s.agent_id,
            team_id: s.requires_approval || s.executor_kind !== 'team' ? undefined : s.team_id,
            stage_role: s.stage_role || undefined,
            env: envPayload(s, !!s.requires_approval),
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
                    class="space-y-2 rounded border border-zinc-100 bg-zinc-50 p-3"
                >
                    <div class="grid gap-3 md:grid-cols-3">
                        <label class="block space-y-1">
                            <span class="block text-[11px] font-medium text-zinc-800">{{ t('stage_display_name') }}</span>
                            <span class="block text-[10px] leading-4 text-zinc-500">{{ t('stage_display_name_hint') }}</span>
                            <select
                                v-if="st.nameMode === 'preset'"
                                class="mt-1 w-full rounded border border-zinc-300 px-2 py-1 text-xs"
                                :value="isStagePreset(st.name) ? st.name : ''"
                                @change="onPresetSelect(st, ($event.target as HTMLSelectElement).value)"
                            >
                                <option value="" disabled>{{ t('select_stage_name') }}</option>
                                <option v-for="p in STAGE_NAME_PRESETS" :key="p.value" :value="p.value">{{ t(p.labelKey) }}</option>
                                <option value="__custom__">{{ t('custom') }}</option>
                            </select>
                            <template v-else>
                                <input v-model="st.name" :placeholder="t('custom_stage_name')" class="mt-1 w-full rounded border border-zinc-300 px-2 py-1 text-xs" />
                                <button type="button" class="text-[10px] text-zinc-500 underline" @click="st.nameMode = 'preset'; onNameModeChange(st)">
                                    {{ t('switch_back_to_preset') }}
                                </button>
                            </template>
                        </label>
                        <label class="block space-y-1">
                            <span class="block text-[11px] font-medium text-zinc-800">{{ t('stage_who') }}</span>
                            <span class="block text-[10px] leading-4 text-zinc-500">{{ t('stage_who_hint') }}</span>
                            <select v-model="st.executor_kind" :disabled="st.requires_approval" class="mt-1 w-full rounded border border-zinc-300 px-2 py-1 text-xs disabled:bg-zinc-100 disabled:text-zinc-400">
                                <option value="agent">{{ t('single_agent_node') }}</option>
                                <option value="team">{{ t('agent_team_node') }}</option>
                            </select>
                        </label>
                        <label class="block space-y-1">
                            <span class="block text-[11px] font-medium text-zinc-800">{{ st.executor_kind === 'team' ? t('agent_team_node') : t('single_agent_node') }}</span>
                            <span class="block text-[10px] leading-4 text-zinc-500">{{ t('stage_executor_hint') }}</span>
                            <select v-if="st.executor_kind === 'team'" v-model="st.team_id" :disabled="st.requires_approval" class="mt-1 w-full rounded border border-zinc-300 px-2 py-1 text-xs disabled:bg-zinc-100 disabled:text-zinc-400">
                                <option value="" disabled>{{ st.requires_approval ? t('human_gate_no_agent') : t('select_team') }}</option>
                                <option v-for="tm in teams" :key="tm.id" :value="tm.id">{{ tm.name }}</option>
                            </select>
                            <select v-else v-model="st.agent_id" :disabled="st.requires_approval" class="mt-1 w-full rounded border border-zinc-300 px-2 py-1 text-xs disabled:bg-zinc-100 disabled:text-zinc-400">
                                <option value="" disabled>{{ st.requires_approval ? t('human_gate_no_agent') : t('select_agent') }}</option>
                                <option v-for="agt in agents" :key="agt.id" :value="agt.id">{{ agt.name }}</option>
                            </select>
                        </label>
                    </div>
                    <fieldset class="space-y-2" :disabled="st.requires_approval">
                        <legend class="text-[11px] font-medium text-zinc-800">{{ t('env_prep') }}</legend>
                        <p class="text-[10px] leading-4 text-zinc-500">{{ t('env_prep_hint') }}</p>
                        <label class="flex items-start gap-2 text-[11px] text-zinc-700">
                            <input v-model="st.clone_repo" type="checkbox" class="mt-0.5" @change="touchEnv(st)" />
                            <span>
                                <span class="font-medium">{{ t('env_clone_repo') }}</span>
                                <span class="mt-0.5 block text-[10px] leading-4 text-zinc-500">{{ t('env_clone_repo_hint') }}</span>
                            </span>
                        </label>
                        <label class="flex items-start gap-2 text-[11px] text-zinc-700">
                            <input v-model="st.sandbox" type="checkbox" class="mt-0.5" @change="touchEnv(st)" />
                            <span>
                                <span class="font-medium">{{ t('env_sandbox') }}</span>
                                <span class="mt-0.5 block text-[10px] leading-4 text-zinc-500">{{ t('env_sandbox_hint') }}</span>
                            </span>
                        </label>
                        <label class="flex items-start gap-2 text-[11px] text-zinc-700">
                            <input v-model="st.push_after_approval" type="checkbox" class="mt-0.5" @change="touchEnv(st)" />
                            <span>
                                <span class="font-medium">{{ t('env_push') }}</span>
                                <span class="mt-0.5 block text-[10px] leading-4 text-zinc-500">{{ t('env_push_hint') }}</span>
                            </span>
                        </label>
                    </fieldset>
                    <p class="text-[11px] leading-5 text-zinc-600">{{ envSummary(st, st.requires_approval) }}</p>
                    <div class="flex flex-wrap items-center gap-x-3 gap-y-1 text-[11px] text-zinc-600">
                        <span>{{ t('dependencies') }}</span>
                        <span v-if="otherStageNames(idx).length === 0">{{ t('reuse_previous_stage_when_no_other_stages_exist') }}</span>
                        <label v-for="other in otherStageNames(idx)" :key="other" class="flex items-center gap-1">
                            <input type="checkbox" :checked="st.depends_on.includes(other)" @change="toggleDep(st, other)" />
                            {{ stageNameLabel(other) }}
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
