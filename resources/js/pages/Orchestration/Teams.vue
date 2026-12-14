<script setup lang="ts">
import { ref } from 'vue';
import AppShell from '@/layouts/AppShell.vue';
import ConfirmDialog from '@/components/ConfirmDialog.vue';
import ResourceCreateModal from '@/components/ResourceCreateModal.vue';
import { apiFetch } from '@/lib/api';
import type { AgentRow, AppPageProps, TeamRow, TeamVersionRow, WorkspaceSummary } from '@/lib/types';

const props = defineProps<AppPageProps>();

const teams = ref<TeamRow[]>([]);
const agents = ref<AgentRow[]>([]);
const workspaces = ref<WorkspaceSummary[]>([]);
const openID = ref('');
const versions = ref<TeamVersionRow[]>([]);
const msg = ref('');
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
const editMembers = ref<MemberDraft[]>([]);

function memberLines(membersJSON: string): string[] {
    try {
        const members = JSON.parse(membersJSON) as { responsibility?: string; agent_id?: string }[];
        return members.map((m) => `${m.responsibility || '—'} · ${m.agent_id || '—'}`);
    } catch {
        return [];
    }
}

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

function addMember(target: 'create' | 'edit') {
    const row: MemberDraft = {
        agent_id: agents.value[0]?.id || '',
        responsibility: 'analyst',
        enabled: true,
    };
    if (target === 'create') createForm.value.members.push(row);
    else editMembers.value.push(row);
}

function removeMember(target: 'create' | 'edit', idx: number) {
    if (target === 'create') {
        if (createForm.value.members.length <= 1) return;
        createForm.value.members.splice(idx, 1);
    } else {
        if (editMembers.value.length <= 1) return;
        editMembers.value.splice(idx, 1);
    }
}

async function createTeam() {
    createError.value = '';
    if (!createForm.value.workspace_id || !createForm.value.name.trim()) {
        createError.value = '请选择工作区并填写名称';
        return;
    }
    if (createForm.value.members.some((m) => !m.agent_id || !m.responsibility.trim())) {
        createError.value = '请为每位成员选择 Agent 与职责';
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
        msg.value = 'Team 已创建';
        await load();
        return;
    }
    createError.value = json.message || '创建失败';
}

async function toggle(teamID: string) {
    if (openID.value === teamID) {
        openID.value = '';
        return;
    }
    const json = await apiFetch<{ items: TeamVersionRow[] }>(`/api/v1/teams/${teamID}/versions`);
    versions.value = json.code === 0 && json.data ? json.data.items : [];
    const latest = versions.value[versions.value.length - 1];
    try {
        const members = JSON.parse(latest?.members_json || '[]') as MemberDraft[];
        editMembers.value = members.length
            ? members.map((m) => ({
                  agent_id: m.agent_id,
                  responsibility: m.responsibility || 'analyst',
                  enabled: m.enabled !== false,
              }))
            : [{ agent_id: agents.value[0]?.id || '', responsibility: 'analyst', enabled: true }];
    } catch {
        editMembers.value = [{ agent_id: agents.value[0]?.id || '', responsibility: 'analyst', enabled: true }];
    }
    openID.value = teamID;
}

async function publish(teamID: string) {
    msg.value = '';
    if (editMembers.value.some((m) => !m.agent_id || !m.responsibility.trim())) {
        msg.value = '请完善成员配置';
        return;
    }
    const json = await apiFetch(`/api/v1/teams/${teamID}`, {
        method: 'PUT',
        body: JSON.stringify({ members: editMembers.value }),
    });
    msg.value = json.code === 0 ? '已发布 Team 新版本' : json.message || '发布失败';
    if (json.code === 0) {
        openID.value = '';
        await toggle(teamID);
    }
}

function requestArchive(teamID: string) {
    archiveTargetID.value = teamID;
}

async function confirmArchive() {
    const teamID = archiveTargetID.value;
    archiveTargetID.value = '';
    if (!teamID) return;
    msg.value = '';
    const json = await apiFetch(`/api/v1/teams/${teamID}/archive`, { method: 'POST' });
    msg.value = json.code === 0 ? '已归档' : json.message || '归档失败';
    if (json.code === 0) {
        openID.value = '';
        await load();
    }
}
</script>

<template>
    <AppShell v-bind="props" title="编排 · Teams" @ready="load" @context-changed="load">
        <p class="mb-4 text-xs text-zinc-500">勾选多个 Agent 并指定职责；删除即归档。</p>
        <p v-if="msg" class="mb-3 text-xs text-emerald-700">{{ msg }}</p>
        <p v-if="agents.length === 0" class="mb-3 text-xs text-amber-700">
            暂无 Agent，请先到
            <a href="/orchestration/agents" class="underline">Agents</a>
            创建。
        </p>

        <div class="mb-3 flex items-center justify-between gap-2">
            <h2 class="text-sm font-medium text-zinc-800">已有 Teams</h2>
            <button
                type="button"
                class="rounded bg-zinc-900 px-3 py-1.5 text-xs text-white disabled:opacity-40"
                :disabled="agents.length === 0"
                @click="openCreate"
            >
                添加
            </button>
        </div>

        <ul class="space-y-2">
            <li v-for="tm in teams" :key="tm.id" class="rounded-xl border border-zinc-200 bg-white px-4 py-3 text-xs">
                <div class="flex flex-wrap items-center justify-between gap-2">
                    <span class="font-medium">{{ tm.name }}</span>
                    <div class="flex gap-2">
                        <button type="button" class="underline" @click="toggle(tm.id)">职责与版本</button>
                        <button type="button" class="text-zinc-500 underline" @click="requestArchive(tm.id)">归档</button>
                    </div>
                </div>
                <div v-if="openID === tm.id" class="mt-3 space-y-2 border-t border-zinc-100 pt-3 font-mono text-[11px]">
                    <p v-for="ver in versions" :key="ver.id">
                        v{{ ver.version_number }}
                        <span v-for="line in memberLines(ver.members_json)" :key="line" class="block">{{ line }}</span>
                    </p>
                    <div v-for="(m, idx) in editMembers" :key="idx" class="flex flex-wrap gap-2 font-sans">
                        <select v-model="m.agent_id" class="min-w-40 flex-1 rounded border border-zinc-300 px-2 py-1">
                            <option v-for="agt in agents" :key="agt.id" :value="agt.id">{{ agt.name }}</option>
                        </select>
                        <input v-model="m.responsibility" class="w-36 rounded border border-zinc-300 px-2 py-1" />
                        <button type="button" class="underline" @click="removeMember('edit', idx)">移除</button>
                    </div>
                    <div class="flex gap-2 font-sans">
                        <button type="button" class="rounded border border-zinc-300 px-2 py-1" @click="addMember('edit')">加成员</button>
                        <button type="button" class="rounded bg-zinc-900 px-2.5 py-1 text-white" @click="publish(tm.id)">发布新版本</button>
                    </div>
                </div>
            </li>
        </ul>
        <p v-if="teams.length === 0" class="text-xs text-zinc-500">暂无 Team。点击「添加」创建。</p>

        <ConfirmDialog
            :open="!!archiveTargetID"
            title="归档 Team"
            message="确认归档该 Team？归档后向导与列表将不再显示。"
            confirm-label="归档"
            danger
            @cancel="archiveTargetID = ''"
            @confirm="confirmArchive"
        />

        <ResourceCreateModal
            :open="showCreate"
            title="添加 Team"
            subtitle="勾选 Agent 并指定职责"
            @close="showCreate = false"
        >
            <form class="space-y-2" @submit.prevent="createTeam">
                <div class="grid gap-2 sm:grid-cols-2">
                    <select v-model="createForm.workspace_id" class="rounded border border-zinc-300 px-2.5 py-1.5 text-xs">
                        <option v-for="ws in workspaces" :key="ws.id" :value="ws.id">{{ ws.name }}</option>
                    </select>
                    <input v-model="createForm.name" required placeholder="名称" class="rounded border border-zinc-300 px-2.5 py-1.5 text-xs" />
                </div>
                <input v-model="createForm.description" placeholder="描述" class="w-full rounded border border-zinc-300 px-2.5 py-1.5 text-xs" />
                <div v-for="(m, idx) in createForm.members" :key="idx" class="flex flex-wrap gap-2">
                    <select v-model="m.agent_id" class="min-w-40 flex-1 rounded border border-zinc-300 px-2.5 py-1.5 text-xs">
                        <option v-for="agt in agents" :key="agt.id" :value="agt.id">{{ agt.name }}</option>
                    </select>
                    <input v-model="m.responsibility" placeholder="职责" class="w-36 rounded border border-zinc-300 px-2.5 py-1.5 text-xs" />
                    <button type="button" class="text-xs text-zinc-500 underline" @click="removeMember('create', idx)">移除</button>
                </div>
                <p v-if="createError" class="text-xs text-red-600">{{ createError }}</p>
                <div class="flex gap-2">
                    <button type="button" class="rounded border border-zinc-300 px-2.5 py-1 text-xs" @click="addMember('create')">加成员</button>
                    <button type="submit" class="rounded bg-zinc-900 px-3 py-1.5 text-xs text-white">创建</button>
                </div>
            </form>
        </ResourceCreateModal>
    </AppShell>
</template>
