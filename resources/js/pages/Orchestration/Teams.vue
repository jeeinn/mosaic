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
const createError = ref('');
const showCreate = ref(false);
const archiveTargetID = ref('');

type MemberDraft = { agent_id: string; responsibility: string; enabled: boolean };
const createForm = ref({
    workspace_id: '',
    name: '',
    description: '',
    members: [{ agent_id: '', responsibility: 'analyst', enabled: true }] as MemberDraft[],
});

function resetCreateForm() {
    createForm.value.name = '';
    createForm.value.description = '';
    createForm.value.workspace_id = workspaces.value[0]?.id || '';
    createForm.value.members = [{ agent_id: agents.value[0]?.id || '', responsibility: 'analyst', enabled: true }];
}

function openCreate() {
    resetCreateForm();
    createError.value = '';
    showCreate.value = true;
}

async function load() {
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
    createError.value = '';
    if (!createForm.value.workspace_id || !createForm.value.name.trim()) {
        createError.value = t('请选择工作区并填写名称');
        return;
    }
    if (createForm.value.members.some((m) => !m.agent_id || !m.responsibility.trim())) {
        createError.value = t('请为每位成员选择智能体与职责');
        return;
    }
    const json = await apiFetch('/api/v1/teams', {
        method: 'POST',
        body: JSON.stringify({
            workspace_id: createForm.value.workspace_id,
            name: createForm.value.name.trim(),
            description: createForm.value.description.trim(),
            members: createForm.value.members,
        }),
    });
    if (json.code === 0) {
        showCreate.value = false;
        resetCreateForm();
        toast.success(t('团队已创建'));
        await load();
        return;
    }
    createError.value = json.message || t('创建失败');
}

function requestArchive(teamID: string) {
    archiveTargetID.value = teamID;
}

async function confirmArchive() {
    const teamID = archiveTargetID.value;
    archiveTargetID.value = '';
    if (!teamID) return;
    const json = await apiFetch(`/api/v1/teams/${teamID}/archive`, { method: 'POST' });
    if (json.code === 0) toast.success(t('已归档'));
    else toast.error(json.message || t('归档失败'));
    if (json.code === 0) await load();
}
</script>

<template>
    <AppShell v-bind="props" :title="t('编排 · 团队')" @ready="load" @context-changed="load">
        <p class="mb-4 text-xs text-zinc-500">{{ t('选择多个智能体并指定职责；删除即归档。发版在独立页面进行。') }}</p>
        <p v-if="agents.length === 0" class="mb-3 text-xs text-amber-700">
            {{ t('暂无智能体，请先到') }}
            <a href="/orchestration/agents" class="underline">{{ t('智能体') }}</a>
            {{ t('创建。') }}
        </p>

        <div class="mb-3 flex items-center justify-between gap-2">
            <h2 class="text-sm font-medium text-zinc-800">{{ t('已有团队') }}</h2>
            <button
                type="button"
                class="rounded bg-zinc-900 px-3 py-1.5 text-xs text-white disabled:opacity-40"
                :disabled="agents.length === 0"
                @click="openCreate"
            >
                {{ t('添加') }}
            </button>
        </div>

        <ul class="space-y-2">
            <li v-for="tm in teams" :key="tm.id" class="rounded-xl border border-zinc-200 bg-white px-4 py-3 text-xs">
                <div class="flex flex-wrap items-center justify-between gap-2">
                    <span class="font-medium">{{ tm.name }}</span>
                    <div class="flex gap-2">
                        <button type="button" class="underline" @click="router.visit(`/orchestration/teams/${tm.id}`)">{{ t('发版') }}</button>
                        <button type="button" class="text-zinc-500 underline" @click="requestArchive(tm.id)">{{ t('归档') }}</button>
                    </div>
                </div>
            </li>
        </ul>
        <p v-if="teams.length === 0" class="text-xs text-zinc-500">{{ t('暂无团队。点击「添加」创建。') }}</p>

        <ConfirmDialog
            :open="!!archiveTargetID"
            :title="t('归档团队')"
            :message="t('确认归档该团队？归档后向导与列表将不再显示。')"
            :confirm-label="t('归档')"
            danger
            @cancel="archiveTargetID = ''"
            @confirm="confirmArchive"
        />

        <ResourceCreateModal
            :open="showCreate"
            :title="t('添加团队')"
            :subtitle="t('选择智能体并指定职责')"
            @close="showCreate = false"
        >
            <form class="space-y-2" @submit.prevent="createTeam">
                <div class="grid gap-2 sm:grid-cols-2">
                    <select v-model="createForm.workspace_id" class="rounded border border-zinc-300 px-2.5 py-1.5 text-xs">
                        <option v-for="ws in workspaces" :key="ws.id" :value="ws.id">{{ ws.name }}</option>
                    </select>
                    <input v-model="createForm.name" required :placeholder="t('名称')" class="rounded border border-zinc-300 px-2.5 py-1.5 text-xs" />
                </div>
                <input v-model="createForm.description" :placeholder="t('描述')" class="w-full rounded border border-zinc-300 px-2.5 py-1.5 text-xs" />
                <div v-for="(m, idx) in createForm.members" :key="idx" class="flex flex-wrap gap-2">
                    <select v-model="m.agent_id" class="min-w-40 flex-1 rounded border border-zinc-300 px-2.5 py-1.5 text-xs">
                        <option v-for="agt in agents" :key="agt.id" :value="agt.id">{{ agt.name }}</option>
                    </select>
                    <input v-model="m.responsibility" :placeholder="t('职责')" class="w-36 rounded border border-zinc-300 px-2.5 py-1.5 text-xs" />
                    <button type="button" class="text-xs text-zinc-500 underline" @click="removeMember(idx)">{{ t('移除') }}</button>
                </div>
                <p v-if="createError" class="text-xs text-red-600">{{ createError }}</p>
                <div class="flex gap-2">
                    <button type="button" class="rounded border border-zinc-300 px-2.5 py-1 text-xs" @click="addMember">{{ t('加成员') }}</button>
                    <button type="submit" class="rounded bg-zinc-900 px-3 py-1.5 text-xs text-white">{{ t('创建') }}</button>
                </div>
            </form>
        </ResourceCreateModal>
    </AppShell>
</template>
