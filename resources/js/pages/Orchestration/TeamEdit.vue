<script setup lang="ts">
import { ref } from 'vue';
import { router } from '@inertiajs/vue3';
import AppShell from '@/layouts/AppShell.vue';
import { apiFetch } from '@/lib/api';
import type { AgentRow, AppPageProps, TeamRow, TeamVersionRow } from '@/lib/types';
import { t } from '@/lib/i18n';

const props = defineProps<AppPageProps & { team_id: string }>();

type MemberDraft = { agent_id: string; responsibility: string; enabled: boolean };

const team = ref<TeamRow | null>(null);
const agents = ref<AgentRow[]>([]);
const versions = ref<TeamVersionRow[]>([]);
const editMembers = ref<MemberDraft[]>([]);
const msg = ref('');

function memberLines(membersJSON: string): string[] {
    try {
        const members = JSON.parse(membersJSON) as { responsibility?: string; agent_id?: string }[];
        return members.map((m) => `${m.responsibility || '—'} · ${m.agent_id || '—'}`);
    } catch {
        return [];
    }
}

function addMember() {
    editMembers.value.push({
        agent_id: agents.value[0]?.id || '',
        responsibility: 'analyst',
        enabled: true,
    });
}

function removeMember(idx: number) {
    if (editMembers.value.length <= 1) return;
    editMembers.value.splice(idx, 1);
}

async function load() {
    msg.value = '';
    const [tm, ag, ver] = await Promise.all([
        apiFetch<{ items: TeamRow[] }>('/api/v1/teams'),
        apiFetch<{ items: AgentRow[] }>('/api/v1/agents'),
        apiFetch<{ items: TeamVersionRow[] }>(`/api/v1/teams/${props.team_id}/versions`),
    ]);
    if (ag.code === 0 && ag.data) agents.value = ag.data.items;
    if (tm.code === 0 && tm.data) {
        team.value = tm.data.items.find((t) => t.id === props.team_id) || null;
    }
    versions.value = ver.code === 0 && ver.data ? ver.data.items : [];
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
}

async function publish() {
    msg.value = '';
    if (editMembers.value.some((m) => !m.agent_id || !m.responsibility.trim())) {
        msg.value = t('complete_the_member_configuration');
        return;
    }
    const json = await apiFetch(`/api/v1/teams/${props.team_id}`, {
        method: 'PUT',
        body: JSON.stringify({ members: editMembers.value }),
    });
    if (json.code === 0) {
        router.visit('/orchestration/teams');
        return;
    }
    msg.value = json.message || t('publish_failed');
}
</script>

<template>
    <AppShell v-bind="props" :title="t('orchestration_publish_team')" @ready="load" @context-changed="load">
        <div class="mb-4 flex flex-wrap items-center justify-between gap-2">
            <p class="text-xs text-zinc-500">{{ team?.name || props.team_id }} {{ t('append_only_publish_a_new_version') }}</p>
            <a href="/orchestration/teams" class="text-xs text-zinc-500 underline">{{ t('back_to_list') }}</a>
        </div>
        <p v-if="msg" class="mb-3 text-xs text-red-600">{{ msg }}</p>

        <section class="mb-4 rounded-xl border border-zinc-200 bg-white p-5">
            <h2 class="text-sm font-medium">{{ t('version_history') }}</h2>
            <div class="mt-2 space-y-2 font-mono text-[11px] text-zinc-600">
                <p v-for="ver in versions" :key="ver.id">
                    v{{ ver.version_number }}
                    <span v-for="line in memberLines(ver.members_json)" :key="line" class="block">{{ line }}</span>
                </p>
            </div>
        </section>

        <section class="rounded-xl border border-zinc-200 bg-white p-5">
            <form class="space-y-2" @submit.prevent="publish">
                <div v-for="(m, idx) in editMembers" :key="idx" class="flex flex-wrap gap-2">
                    <select v-model="m.agent_id" class="min-w-40 flex-1 rounded border border-zinc-300 px-2.5 py-1.5 text-xs">
                        <option v-for="agt in agents" :key="agt.id" :value="agt.id">{{ agt.name }}</option>
                    </select>
                    <input v-model="m.responsibility" class="w-36 rounded border border-zinc-300 px-2.5 py-1.5 text-xs" />
                    <button type="button" class="text-xs text-zinc-500 underline" @click="removeMember(idx)">{{ t('remove') }}</button>
                </div>
                <div class="flex gap-2">
                    <button type="button" class="rounded border border-zinc-300 px-2.5 py-1 text-xs" @click="addMember">{{ t('add_member') }}</button>
                    <button type="submit" class="rounded bg-zinc-900 px-3 py-1.5 text-xs text-white">{{ t('publish_new_version') }}</button>
                </div>
            </form>
        </section>
    </AppShell>
</template>
