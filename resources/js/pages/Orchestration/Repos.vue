<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import AppShell from '@/layouts/AppShell.vue';
import ConfirmDialog from '@/components/ConfirmDialog.vue';
import ResourceCreateModal from '@/components/ResourceCreateModal.vue';
import { apiFetch } from '@/lib/api';
import type { AppPageProps, ProjectRepoRow, ProjectSummary, SecretSummary } from '@/lib/types';

const props = defineProps<AppPageProps>();

const projects = ref<ProjectSummary[]>([]);
const repos = ref<ProjectRepoRow[]>([]);
const secrets = ref<SecretSummary[]>([]);
const selectedProjectID = ref('');
const createProjectID = ref('');
const cloneURL = ref('');
const secretID = ref('');
const msg = ref('');
const createError = ref('');
const showCreate = ref(false);
const deleteTargetID = ref('');

const activeSecrets = computed(() => secrets.value.filter((s) => s.status === 'active'));

function secretLabel(id?: string): string {
    if (!id) return '';
    const s = secrets.value.find((x) => x.secret_id === id);
    return s ? `${s.name}（${s.masked_preview}）` : '已绑定只读凭据';
}

async function loadProjects() {
    const [p, sec] = await Promise.all([
        apiFetch<{ items: ProjectSummary[] }>('/api/v1/projects'),
        apiFetch<{ items: SecretSummary[] }>('/api/v1/secrets'),
    ]);
    if (p.code === 0 && p.data) {
        projects.value = p.data.items;
        const params = new URLSearchParams(typeof window !== 'undefined' ? window.location.search : '');
        const fromQuery = params.get('project_id') || '';
        if (fromQuery && projects.value.some((x) => x.id === fromQuery)) {
            selectedProjectID.value = fromQuery;
        } else if (!selectedProjectID.value && projects.value.length) {
            selectedProjectID.value = projects.value[0].id;
        }
        await loadRepos();
    }
    if (sec.code === 0 && sec.data) secrets.value = sec.data.items;
}

async function loadRepos() {
    repos.value = [];
    if (!selectedProjectID.value) return;
    const json = await apiFetch<{ items: ProjectRepoRow[] }>(
        `/api/v1/project-repos?project_id=${encodeURIComponent(selectedProjectID.value)}`,
    );
    if (json.code === 0 && json.data) repos.value = json.data.items;
}

function openCreate() {
    createProjectID.value = selectedProjectID.value || projects.value[0]?.id || '';
    cloneURL.value = '';
    secretID.value = '';
    createError.value = '';
    showCreate.value = true;
}

async function addRepo() {
    createError.value = '';
    if (!createProjectID.value || !cloneURL.value.trim()) {
        createError.value = '请选择项目并填写 clone URL';
        return;
    }
    const json = await apiFetch('/api/v1/project-repos', {
        method: 'POST',
        body: JSON.stringify({
            project_id: createProjectID.value,
            clone_url: cloneURL.value.trim(),
            secret_id: secretID.value || undefined,
        }),
    });
    if (json.code === 0) {
        showCreate.value = false;
        cloneURL.value = '';
        secretID.value = '';
        msg.value = '仓库已登记';
        if (createProjectID.value !== selectedProjectID.value) {
            selectedProjectID.value = createProjectID.value;
        } else {
            await loadRepos();
        }
        return;
    }
    createError.value = json.message || '登记失败';
}

function requestDelete(repoID: string) {
    deleteTargetID.value = repoID;
}

async function confirmDelete() {
    const repoID = deleteTargetID.value;
    deleteTargetID.value = '';
    if (!repoID) return;
    msg.value = '';
    const json = await apiFetch(`/api/v1/project-repos/${repoID}`, { method: 'DELETE' });
    msg.value = json.code === 0 ? '已删除' : json.message || '删除失败';
    if (json.code === 0) await loadRepos();
}

watch(selectedProjectID, () => {
    void loadRepos();
});
</script>

<template>
    <AppShell v-bind="props" title="编排 · 仓库" @ready="loadProjects" @context-changed="loadProjects">
        <p class="mb-4 text-xs text-zinc-500">
            仓库归属 Project（HTTPS clone URL）。私仓可绑定组织只读 Secret；不做远端 push/PR，不做 Agent↔Repo ACL。
        </p>
        <p v-if="msg" class="mb-3 text-xs text-emerald-700">{{ msg }}</p>
        <p v-if="projects.length === 0" class="mb-3 text-xs text-amber-700">
            暂无项目，请先到
            <a href="/workspace" class="underline">工作区</a>
            创建。
        </p>

        <div class="mb-3 flex flex-wrap items-center justify-between gap-2">
            <div class="flex flex-wrap items-center gap-2">
                <h2 class="text-sm font-medium text-zinc-800">已登记仓库</h2>
                <select
                    v-if="projects.length"
                    v-model="selectedProjectID"
                    class="rounded border border-zinc-300 px-2 py-1 text-xs"
                >
                    <option v-for="p in projects" :key="p.id" :value="p.id">{{ p.name }}（{{ p.kind }}）</option>
                </select>
            </div>
            <button
                type="button"
                class="rounded bg-zinc-900 px-3 py-1.5 text-xs text-white disabled:opacity-40"
                :disabled="projects.length === 0"
                @click="openCreate"
            >
                添加
            </button>
        </div>

        <ul class="space-y-2">
            <li
                v-for="repo in repos"
                :key="repo.id"
                class="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-zinc-200 bg-white px-4 py-3 text-xs"
            >
                <div class="min-w-0">
                    <span class="break-all font-mono">{{ repo.clone_url }}</span>
                    <p v-if="repo.secret_id" class="mt-0.5 text-[11px] text-zinc-500">只读凭据：{{ secretLabel(repo.secret_id) }}</p>
                </div>
                <button type="button" class="text-zinc-500 underline" @click="requestDelete(repo.id)">删除</button>
            </li>
        </ul>
        <p v-if="selectedProjectID && repos.length === 0" class="text-xs text-zinc-500">该项目尚未登记仓库。点击「添加」登记。</p>

        <ConfirmDialog
            :open="!!deleteTargetID"
            title="删除仓库登记"
            message="确认删除该仓库登记？不会删除远端仓库，仅移除本项目中的登记。"
            confirm-label="删除"
            danger
            @cancel="deleteTargetID = ''"
            @confirm="confirmDelete"
        />

        <ResourceCreateModal
            :open="showCreate"
            title="登记仓库"
            subtitle="HTTPS clone URL；私仓请绑定只读 Token Secret"
            @close="showCreate = false"
        >
            <form class="space-y-2" @submit.prevent="addRepo">
                <select v-model="createProjectID" class="w-full rounded border border-zinc-300 px-2.5 py-1.5 text-xs">
                    <option v-for="p in projects" :key="p.id" :value="p.id">{{ p.name }}（{{ p.kind }}）</option>
                </select>
                <input
                    v-model="cloneURL"
                    type="url"
                    required
                    placeholder="https://github.com/org/repo.git"
                    class="w-full rounded border border-zinc-300 px-2.5 py-1.5 text-xs"
                />
                <div>
                    <p class="mb-1 text-xs font-medium text-zinc-700">只读凭据（可选）</p>
                    <select v-model="secretID" class="w-full rounded border border-zinc-300 px-2.5 py-1.5 text-xs">
                        <option value="">公开仓 / 不绑定</option>
                        <option v-for="s in activeSecrets" :key="s.secret_id" :value="s.secret_id">
                            {{ s.name }} · {{ s.masked_preview }}
                        </option>
                    </select>
                    <p v-if="!activeSecrets.length" class="mt-1 text-[11px] text-amber-700">
                        无私仓 Token 时请先到
                        <a href="/settings" class="underline">设置</a>
                        添加 Secret。
                    </p>
                </div>
                <p v-if="createError" class="text-xs text-red-600">{{ createError }}</p>
                <button type="submit" class="rounded bg-zinc-900 px-3 py-1.5 text-xs text-white">登记</button>
            </form>
        </ResourceCreateModal>
    </AppShell>
</template>
