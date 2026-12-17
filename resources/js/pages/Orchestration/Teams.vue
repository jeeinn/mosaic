<script setup lang="ts">
import { ref } from 'vue';
import { router } from '@inertiajs/vue3';
import AppShell from '@/layouts/AppShell.vue';
import ConfirmDialog from '@/components/ConfirmDialog.vue';
import ResourceCreateModal from '@/components/ResourceCreateModal.vue';
import { apiFetch } from '@/lib/api';
import { useToast } from '@/composables/useToast';
import type { AgentRow, AppPageProps, TeamRow, WorkspaceSummary } from '@/lib/types';
import { t } from '@/lib/i18n';

const props = defineProps<AppPageProps>();
const toast = useToast();

const teams = ref<TeamRow[]>([]);
const agents = ref<AgentRow[]>([]);
const workspaces = ref<WorkspaceSummary[]>([]);
const loaded = ref(false);
const showCreate = ref(false);
const archiveTargetID = ref('');

type MemberDraft = { agent_id: string; responsibility: string; enabled: boolean };
function agentName(id?: string): string {
    return agents.value.find((a) => a.id === id)?.name || id || '—';
}

const createForm = ref({
    workspace_id: '',
    name: '',
    description: '',
    lead_agent_id: '',
    members: [{ agent_id: '', responsibility: 'analyst', enabled: true }] as MemberDraft[],
});

function resetCreateForm() {
    createForm.value.name = '';
    createForm.value.description = '';
    createForm.value.workspace_id = workspaces.value[0]?.id || '';
    const first = agents.value[0]?.id || '';
    createForm.value.members = [{ agent_id: first, responsibility: 'analyst', enabled: true }];
    createForm.value.lead_agent_id = first;
}

function openCreate() {
    resetCreateForm();
    showCreate.value = true;
}

async function load() {
    try {
        const [tm, ag, ws] = await Promise.all([
            apiFetch<{ items: TeamRow[] }>('/api/v1/teams'),
            apiFetch<{ items: AgentRow[] }>('/api/v1/agents'),
            apiFetch<{ items: WorkspaceSummary[] }>('/api/v1/workspaces'),
        ]);
        if (tm.code === 0 && tm.data) teams.value = tm.data.items;
        if (ag.code === 0 && ag.data) agents.value = ag.data.items;
        if (ws.code === 0 && ws.data) workspaces.value = ws.data.items;
        if (!createForm.value.workspace_id && workspaces.value.length) {
            createForm.value.workspace_id = workspaces.value[0].id;
        }
        if (agents.value.length && !createForm.value.members[0].agent_id) {
            createForm.value.members[0].agent_id = agents.value[0].id;
        }
    } finally {
        loaded.value = true;
    }
}

function addMember() {
    createForm.value.members.push({
        agent_id: agents.value[0]?.id || '',
        responsibility: 'analyst',
        enabled: true,
    });
}

function removeMember(idx: number) {
    if (createForm.value.members.length <= 1) return;
    createForm.value.members.splice(idx, 1);
}

async function createTeam() {
    if (!createForm.value.workspace_id || !createForm.value.name.trim()) {
        toast.error(t('select_a_workspace_and_enter_a_name'));
        return;
    }
    if (createForm.value.members.some((m) => !m.agent_id || !m.responsibility.trim())) {
        toast.error(t('select_an_agent_and_responsibility_for_each_member'));
        return;
    }
    if (!createForm.value.lead_agent_id || !createForm.value.members.some((m) => m.agent_id === createForm.value.lead_agent_id)) {
        toast.error(t('team_lead_must_be_a_member'));
        return;
    }
    const json = await apiFetch('/api/v1/teams', {
        method: 'POST',
        body: JSON.stringify({
            workspace_id: createForm.value.workspace_id,
            name: createForm.value.name.trim(),
            description: createForm.value.description.trim(),
            lead_agent_id: createForm.value.lead_agent_id,
            members: createForm.value.members,
        }),
    });
    if (json.code === 0) {
        showCreate.value = false;
        resetCreateForm();
        toast.success(t('team_created'));
        await load();
        return;
    }
    toast.error(json.message || t('creation_failed'));
}

function requestArchive(teamID: string) {
    archiveTargetID.value = teamID;
}

async function confirmArchive() {
    const teamID = archiveTargetID.value;
    archiveTargetID.value = '';
    if (!teamID) return;
    const json = await apiFetch(`/api/v1/teams/${teamID}/archive`, { method: 'POST' });
    if (json.code === 0) toast.success(t('archived'));
    else toast.error(json.message || t('archive_failed'));
    if (json.code === 0) await load();
}
</script>

<template>
    <AppShell v-bind="props" :title="t('orchestration_teams')" @ready="load" @context-changed="load">
        <p class="mb-4 text-xs text-zinc-500">{{ t('teams_create_help') }}</p>
        <p v-if="loaded && agents.length === 0" class="mb-3 text-xs text-amber-700">
            {{ t('no_agents_yet_go_to') }}
            <a href="/orchestration/agents" class="underline">{{ t('agents') }}</a>
            {{ t('create_2') }}
        </p>

        <div class="mb-3 flex items-center justify-between gap-2">
            <h2 class="text-sm font-medium text-zinc-800">{{ t('existing_teams') }}</h2>
            <button
                type="button"
                class="rounded bg-zinc-900 px-3 py-1.5 text-xs text-white disabled:opacity-40"
                :disabled="!loaded || agents.length === 0"
                @click="openCreate"
            >
                {{ t('add') }}
            </button>
        </div>

        <ul class="space-y-2">
            <li v-for="tm in teams" :key="tm.id" class="rounded-xl border border-zinc-200 bg-white px-4 py-3 text-xs">
                <div class="flex flex-wrap items-center justify-between gap-2">
                    <span class="font-medium">{{ tm.name }}</span>
                    <div class="flex gap-2">
                        <button type="button" class="underline" @click="router.visit(`/orchestration/teams/${tm.id}`)">{{ t('publish') }}</button>
                        <button type="button" class="text-zinc-500 underline" @click="requestArchive(tm.id)">{{ t('archive') }}</button>
                    </div>
                </div>
            </li>
        </ul>
        <p v-if="!loaded" class="text-xs text-zinc-500">{{ t('loading') }}</p>
        <p v-else-if="teams.length === 0" class="text-xs text-zinc-500">{{ t('no_teams_yet_click_add_to_create_one') }}</p>

        <ConfirmDialog
            :open="!!archiveTargetID"
            :title="t('archive_team')"
            :message="t('archive_this_team_it_will_no_longer_appear_in_the_wizard_or_lists')"
            :confirm-label="t('archive')"
            danger
            @cancel="archiveTargetID = ''"
            @confirm="confirmArchive"
        />

        <ResourceCreateModal
            :open="showCreate"
            :title="t('add_team')"
            :subtitle="t('select_agents_and_assign_responsibilities')"
            @close="showCreate = false"
        >
            <form class="space-y-2" @submit.prevent="createTeam">
                <div class="grid gap-2 sm:grid-cols-2">
                    <select v-model="createForm.workspace_id" class="rounded border border-zinc-300 px-2.5 py-1.5 text-xs">
                        <option v-for="ws in workspaces" :key="ws.id" :value="ws.id">{{ ws.name }}</option>
                    </select>
                    <input v-model="createForm.name" required :placeholder="t('name')" class="rounded border border-zinc-300 px-2.5 py-1.5 text-xs" />
                </div>
                <input v-model="createForm.description" :placeholder="t('description')" class="w-full rounded border border-zinc-300 px-2.5 py-1.5 text-xs" />
                <label class="block text-[11px] text-zinc-500">
                    {{ t('team_lead') }}
                    <select v-model="createForm.lead_agent_id" class="mt-1 w-full rounded border border-zinc-300 px-2.5 py-1.5 text-xs">
                        <option v-for="agt in agents" :key="agt.id" :value="agt.id">{{ agt.name }}</option>
                    </select>
                </label>
                <div v-for="(m, idx) in createForm.members" :key="idx" class="flex flex-wrap gap-2">
                    <select v-model="m.agent_id" class="min-w-40 flex-1 rounded border border-zinc-300 px-2.5 py-1.5 text-xs">
                        <option v-for="agt in agents" :key="agt.id" :value="agt.id">{{ agt.name }}</option>
                    </select>
                    <input v-model="m.responsibility" :placeholder="t('responsibility')" class="w-36 rounded border border-zinc-300 px-2.5 py-1.5 text-xs" />
                    <button type="button" class="text-xs text-zinc-500 underline" @click="removeMember(idx)">{{ t('remove') }}</button>
                </div>
                <div class="flex gap-2">
                    <button type="button" class="rounded border border-zinc-300 px-2.5 py-1 text-xs" @click="addMember">{{ t('add_member') }}</button>
                    <button type="submit" class="rounded bg-zinc-900 px-3 py-1.5 text-xs text-white">{{ t('create') }}</button>
                </div>
            </form>
        </ResourceCreateModal>
    </AppShell>
</template>
