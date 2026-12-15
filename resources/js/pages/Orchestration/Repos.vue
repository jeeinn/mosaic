<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import AppShell from '@/layouts/AppShell.vue';
import ConfirmDialog from '@/components/ConfirmDialog.vue';
import ResourceCreateModal from '@/components/ResourceCreateModal.vue';
import { apiFetch, currentWorkspaceID } from '@/lib/api';
import { useToast } from '@/composables/useToast';
import { formatDateTime, t } from '@/lib/i18n';
import type {
    AppPageProps,
    DeployCredentialRow,
    ProjectRepoRow,
    ProjectSummary,
    SecretSummary,
} from '@/lib/types';

const props = defineProps<AppPageProps>();
const toast = useToast();

const projects = ref<ProjectSummary[]>([]);
const repos = ref<ProjectRepoRow[]>([]);
const secrets = ref<SecretSummary[]>([]);
const projectCreds = ref<DeployCredentialRow[]>([]);
const workspaceCreds = ref<DeployCredentialRow[]>([]);
const selectedProjectID = ref('');
const createProjectID = ref('');
const cloneURL = ref('');
const secretID = ref('');
const deployCredentialID = ref('');
const keyScope = ref<'project' | 'workspace'>('project');
const createError = ref('');
const showCreate = ref(false);
const deleteTargetID = ref('');
const revokeTargetID = ref('');
const showKeyModal = ref(false);
const createdKey = ref<DeployCredentialRow | null>(null);
const keyName = ref('');
const creatingKey = ref(false);
const probingID = ref('');
const loading = ref(true);

const activeSecrets = computed(() => secrets.value.filter((s) => s.status === 'active'));
const activeDeployCreds = computed(() =>
    [...projectCreds.value, ...workspaceCreds.value].filter((c) => c.status === 'active'),
);
const isSSHURL = computed(() => {
    const u = cloneURL.value.trim();
    return u.startsWith('git@') || u.toLowerCase().startsWith('ssh://');
});

function secretLabel(id?: string): string {
    if (!id) return '';
    const s = secrets.value.find((x) => x.secret_id === id);
    return s ? `${s.name}（${s.masked_preview}）` : t('已绑定只读凭据');
}

function deployLabel(id?: string): string {
    if (!id) return '';
    const c = activeDeployCreds.value.find((x) => x.id === id);
    return c ? `${c.scope_type}:${c.name}（${c.fingerprint}）` : id;
}

function formatCreatedAt(iso?: string): string {
    if (!iso) return '';
    const d = new Date(iso);
    if (Number.isNaN(d.getTime())) return iso;
    return formatDateTime(d, { hour12: false });
}

async function loadProjects() {
    loading.value = true;
    try {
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
                const preferDev = projects.value.find((x) => x.kind === 'development');
                selectedProjectID.value = preferDev?.id || projects.value[0].id;
            }
            await loadRepos();
            await loadDeployCreds();
        }
        if (sec.code === 0 && sec.data) secrets.value = sec.data.items;
    } finally {
        loading.value = false;
    }
}

async function loadRepos() {
    repos.value = [];
    if (!selectedProjectID.value) return;
    const json = await apiFetch<{ items: ProjectRepoRow[] }>(
        `/api/v1/project-repos?project_id=${encodeURIComponent(selectedProjectID.value)}`,
    );
    if (json.code === 0 && json.data) repos.value = json.data.items;
}

async function loadDeployCreds() {
    projectCreds.value = [];
    workspaceCreds.value = [];
    const wsID = currentWorkspaceID();
    const jobs: Promise<void>[] = [];
    if (selectedProjectID.value) {
        jobs.push(
            apiFetch<{ items: DeployCredentialRow[] }>(
                `/api/v1/deploy-credentials?scope_type=project&scope_id=${encodeURIComponent(selectedProjectID.value)}`,
            ).then((json) => {
                if (json.code === 0 && json.data) projectCreds.value = json.data.items;
            }),
        );
    }
    if (wsID) {
        jobs.push(
            apiFetch<{ items: DeployCredentialRow[] }>(
                `/api/v1/deploy-credentials?scope_type=workspace&scope_id=${encodeURIComponent(wsID)}`,
            ).then((json) => {
                if (json.code === 0 && json.data) workspaceCreds.value = json.data.items;
            }),
        );
    }
    await Promise.all(jobs);
}

function openCreate() {
    createProjectID.value = selectedProjectID.value || projects.value[0]?.id || '';
    cloneURL.value = '';
    secretID.value = '';
    deployCredentialID.value = '';
    createError.value = '';
    showCreate.value = true;
}

async function addRepo() {
    createError.value = '';
    if (!createProjectID.value || !cloneURL.value.trim()) {
        createError.value = t('请选择项目并填写 clone URL');
        return;
    }
    const body: Record<string, string> = {
        project_id: createProjectID.value,
        clone_url: cloneURL.value.trim(),
    };
    if (isSSHURL.value) {
        if (deployCredentialID.value) body.deploy_credential_id = deployCredentialID.value;
    } else if (secretID.value) {
        body.secret_id = secretID.value;
    }
    const json = await apiFetch('/api/v1/project-repos', {
        method: 'POST',
        body: JSON.stringify(body),
    });
    if (json.code === 0) {
        showCreate.value = false;
        cloneURL.value = '';
        secretID.value = '';
        deployCredentialID.value = '';
        toast.success(t('仓库已登记'));
        if (createProjectID.value !== selectedProjectID.value) {
            selectedProjectID.value = createProjectID.value;
        } else {
            await loadRepos();
        }
        return;
    }
    createError.value = json.message || t('登记失败');
}

async function createDeployKey() {
    const wsID = currentWorkspaceID();
    const scopeID = keyScope.value === 'workspace' ? wsID : selectedProjectID.value;
    const note = keyName.value.trim();
    if (!scopeID) {
        toast.error(keyScope.value === 'workspace' ? t('请先选择工作区') : t('请先选择项目'));
        return;
    }
    if (!note) {
        toast.error(t('请填写密钥备注（用途）'));
        return;
    }
    creatingKey.value = true;
    try {
        const json = await apiFetch<DeployCredentialRow>('/api/v1/deploy-credentials', {
            method: 'POST',
            body: JSON.stringify({
                scope_type: keyScope.value,
                scope_id: scopeID,
                name: note,
            }),
        });
        if (json.code !== 0 || !json.data) {
            toast.error(json.message || t('生成失败'));
            return;
        }
        createdKey.value = json.data;
        showKeyModal.value = true;
        keyName.value = '';
        await loadDeployCreds();
    } finally {
        creatingKey.value = false;
    }
}

function requestRevoke(id: string) {
    revokeTargetID.value = id;
}

async function confirmRevoke() {
    const id = revokeTargetID.value;
    revokeTargetID.value = '';
    if (!id) return;
    const json = await apiFetch(`/api/v1/deploy-credentials/${id}/revoke`, { method: 'POST' });
    if (json.code === 0) toast.success(t('Deploy Key 已吊销'));
    else toast.error(json.message || t('吊销失败'));
    if (json.code === 0) await loadDeployCreds();
}

async function copyPublicKey() {
    if (!createdKey.value?.public_key) return;
    try {
        await navigator.clipboard.writeText(createdKey.value.public_key);
        toast.success(t('公钥已复制'));
    } catch {
        toast.error(t('复制失败，请手动选中公钥'));
    }
}

async function probeRepo(repoID: string) {
    probingID.value = repoID;
    try {
        const json = await apiFetch(`/api/v1/project-repos/${repoID}/probe`, { method: 'POST' });
        if (json.code === 0) toast.success(t('SSH 探测成功'));
        else toast.error(json.message || t('探测失败'));
    } finally {
        probingID.value = '';
    }
}

function requestDelete(repoID: string) {
    deleteTargetID.value = repoID;
}

async function confirmDelete() {
    const repoID = deleteTargetID.value;
    deleteTargetID.value = '';
    if (!repoID) return;
    const json = await apiFetch(`/api/v1/project-repos/${repoID}`, { method: 'DELETE' });
    if (json.code === 0) toast.success(t('已删除'));
    else toast.error(json.message || t('删除失败'));
    if (json.code === 0) await loadRepos();
}

watch(selectedProjectID, () => {
    void loadRepos();
    void loadDeployCreds();
});
</script>

<template>
    <AppShell v-bind="props" :title="t('编排 · 仓库')" @ready="loadProjects" @context-changed="loadProjects">
        <p class="mb-4 text-xs text-zinc-500">
            {{ t('推荐 SSH（git@host:path）+ Deploy Key 写回；HTTPS 只读 Token 仍可用于公网仓。私钥不回传前端。') }}
        </p>
        <p v-if="loading" class="mb-3 text-xs text-zinc-500">{{ t('加载中…') }}</p>
        <p v-else-if="projects.length === 0" class="mb-3 text-xs text-amber-700">
            {{ t('暂无项目，请先到') }}
            <a href="/workspace" class="underline">{{ t('工作区') }}</a>
            {{ t('创建。') }}
        </p>

        <div class="mb-3 flex flex-wrap items-center justify-between gap-2">
            <div class="flex flex-wrap items-center gap-2">
                <h2 class="text-sm font-medium text-zinc-800">{{ t('已登记仓库') }}</h2>
                <select
                    v-if="projects.length"
                    v-model="selectedProjectID"
                    class="rounded border border-zinc-300 px-2 py-1 text-xs"
                >
                    <option v-for="p in projects" :key="p.id" :value="p.id">{{ p.name }}（{{ p.kind }}）</option>
                </select>
            </div>
            <div class="flex flex-wrap items-center gap-2">
                <select v-model="keyScope" class="rounded border border-zinc-300 px-2 py-1 text-xs">
                    <option value="project">{{ t('项目钥') }}</option>
                    <option value="workspace">{{ t('工作区钥') }}</option>
                </select>
                <input
                    v-model="keyName"
                    type="text"
                    maxlength="80"
                    :placeholder="t('密钥备注（必填，如 gitea-write）')"
                    class="w-44 rounded border border-zinc-300 px-2 py-1 text-xs"
                />
                <button
                    type="button"
                    class="rounded border border-zinc-300 bg-white px-3 py-1.5 text-xs disabled:opacity-40"
                    :disabled="
                        creatingKey ||
                        !keyName.trim() ||
                        (keyScope === 'project' ? !selectedProjectID : !currentWorkspaceID())
                    "
                    @click="createDeployKey"
                >
                    {{ creatingKey ? t('生成中…') : t('生成 Deploy Key') }}
                </button>
                <button
                    type="button"
                    class="rounded bg-zinc-900 px-3 py-1.5 text-xs text-white disabled:opacity-40"
                    :disabled="projects.length === 0"
                    @click="openCreate"
                >
                    {{ t('添加') }}
                </button>
            </div>
        </div>

        <ul v-if="activeDeployCreds.length" class="mb-4 space-y-1">
            <li
                v-for="c in activeDeployCreds"
                :key="c.id"
                class="flex flex-wrap items-center justify-between gap-2 rounded border border-zinc-200 bg-zinc-50 px-3 py-2 text-[11px] text-zinc-600"
            >
                <div>
                    <span class="rounded bg-zinc-200 px-1.5 py-0.5 text-[10px] text-zinc-700">{{ c.scope_type }}</span>
                    <span class="ml-1 font-medium text-zinc-800">{{ c.name }}</span>
                    <span class="ml-1 text-zinc-500">{{ formatCreatedAt(c.created_at) }}</span>
                    <span class="ml-1 text-zinc-400">· {{ c.fingerprint }}</span>
                </div>
                <button type="button" class="text-red-600 underline" @click="requestRevoke(c.id)">{{ t('吊销') }}</button>
            </li>
        </ul>

        <ul class="space-y-2">
            <li
                v-for="repo in repos"
                :key="repo.id"
                class="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-zinc-200 bg-white px-4 py-3 text-xs"
            >
                <div class="min-w-0">
                    <span class="break-all font-mono">{{ repo.clone_url }}</span>
                    <p v-if="repo.deploy_credential_id" class="mt-0.5 text-[11px] text-zinc-500">
                        Deploy Key：{{ deployLabel(repo.deploy_credential_id) }}
                    </p>
                    <p v-else-if="repo.secret_id" class="mt-0.5 text-[11px] text-zinc-500">
                        {{ t('只读凭据：') }}{{ secretLabel(repo.secret_id) }}
                    </p>
                </div>
                <div class="flex gap-2">
                    <button
                        v-if="repo.clone_url.startsWith('git@') || repo.clone_url.toLowerCase().startsWith('ssh://')"
                        type="button"
                        class="text-zinc-500 underline disabled:opacity-40"
                        :disabled="probingID === repo.id"
                        @click="probeRepo(repo.id)"
                    >
                        {{ probingID === repo.id ? t('探测中…') : t('探测') }}
                    </button>
                    <button type="button" class="text-zinc-500 underline" @click="requestDelete(repo.id)">{{ t('删除') }}</button>
                </div>
            </li>
        </ul>
        <p v-if="selectedProjectID && repos.length === 0" class="text-xs text-zinc-500">{{ t('该项目尚未登记仓库。点击「添加」登记。') }}</p>

        <ConfirmDialog
            :open="!!deleteTargetID"
            :title="t('删除仓库登记')"
            :message="t('确认删除该仓库登记？不会删除远端仓库，仅移除本项目中的登记。')"
            :confirm-label="t('删除')"
            danger
            @cancel="deleteTargetID = ''"
            @confirm="confirmDelete"
        />

        <ConfirmDialog
            :open="!!revokeTargetID"
            :title="t('吊销 Deploy Key')"
            :message="t('确认吊销？私钥 Secret 一并吊销，已绑定仓库需重新生成密钥。')"
            :confirm-label="t('吊销')"
            danger
            @cancel="revokeTargetID = ''"
            @confirm="confirmRevoke"
        />

        <ResourceCreateModal
            :open="showCreate"
            :title="t('登记仓库')"
            :subtitle="t('SSH：git@host:path；或 HTTPS 公网/只读 Token')"
            @close="showCreate = false"
        >
            <form class="space-y-2" @submit.prevent="addRepo">
                <select v-model="createProjectID" class="w-full rounded border border-zinc-300 px-2.5 py-1.5 text-xs">
                    <option v-for="p in projects" :key="p.id" :value="p.id">{{ p.name }}（{{ p.kind }}）</option>
                </select>
                <input
                    v-model="cloneURL"
                    type="text"
                    required
                    placeholder="git@140.10.3.6:owner/repo.git"
                    class="w-full rounded border border-zinc-300 px-2.5 py-1.5 text-xs"
                />
                <div v-if="isSSHURL">
                    <p class="mb-1 text-xs font-medium text-zinc-700">{{ t('Deploy Key（可选，未选则用项目默认）') }}</p>
                    <select v-model="deployCredentialID" class="w-full rounded border border-zinc-300 px-2.5 py-1.5 text-xs">
                        <option value="">{{ t('项目/工作区默认 / 稍后绑定') }}</option>
                        <option v-for="c in activeDeployCreds" :key="c.id" :value="c.id">
                            [{{ c.scope_type }}] {{ c.name }} · {{ c.fingerprint }}
                        </option>
                    </select>
                </div>
                <div v-else>
                    <p class="mb-1 text-xs font-medium text-zinc-700">{{ t('只读凭据（可选）') }}</p>
                    <select v-model="secretID" class="w-full rounded border border-zinc-300 px-2.5 py-1.5 text-xs">
                        <option value="">{{ t('公开仓 / 不绑定') }}</option>
                        <option v-for="s in activeSecrets" :key="s.secret_id" :value="s.secret_id">
                            {{ s.name }} · {{ s.masked_preview }}
                        </option>
                    </select>
                </div>
                <p v-if="createError" class="text-xs text-red-600">{{ createError }}</p>
                <button type="submit" class="rounded bg-zinc-900 px-3 py-1.5 text-xs text-white">{{ t('登记') }}</button>
            </form>
        </ResourceCreateModal>

        <ResourceCreateModal
            :open="showKeyModal"
            :title="t('Deploy Key 已生成')"
            :subtitle="t('请把公钥贴到远端仓库 Deploy Keys（勾选写权限），私钥已加密存档且不会再次展示。')"
            @close="showKeyModal = false"
        >
            <div v-if="createdKey" class="space-y-2">
                <p class="text-[11px] text-zinc-600">
                    <span class="font-medium">{{ createdKey.name }}</span>
                    · {{ formatCreatedAt(createdKey.created_at) }}
                </p>
                <p class="text-[11px] text-zinc-500">{{ createdKey.fingerprint }}</p>
                <textarea
                    readonly
                    rows="4"
                    class="w-full rounded border border-zinc-300 bg-zinc-50 px-2.5 py-1.5 font-mono text-[11px]"
                    :value="createdKey.public_key"
                />
                <button type="button" class="rounded bg-zinc-900 px-3 py-1.5 text-xs text-white" @click="copyPublicKey">
                    {{ t('复制公钥') }}
                </button>
            </div>
        </ResourceCreateModal>
    </AppShell>
</template>
