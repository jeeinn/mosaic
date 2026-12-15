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
    return s ? `${s.name}（${s.masked_preview}）` : t('read_only_credential_bound');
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
        createError.value = t('select_a_project_and_enter_a_clone_url');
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
        toast.success(t('repository_registered'));
        if (createProjectID.value !== selectedProjectID.value) {
            selectedProjectID.value = createProjectID.value;
        } else {
            await loadRepos();
        }
        return;
    }
    createError.value = json.message || t('registration_failed_2');
}

async function createDeployKey() {
    const wsID = currentWorkspaceID();
    const scopeID = keyScope.value === 'workspace' ? wsID : selectedProjectID.value;
    const note = keyName.value.trim();
    if (!scopeID) {
        toast.error(keyScope.value === 'workspace' ? t('select_a_workspace_first') : t('select_a_project_first'));
        return;
    }
    if (!note) {
        toast.error(t('enter_a_secret_note_purpose'));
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
            toast.error(json.message || t('generation_failed'));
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
    if (json.code === 0) toast.success(t('deploy_key_revoked'));
    else toast.error(json.message || t('revoke_failed'));
    if (json.code === 0) await loadDeployCreds();
}

async function copyPublicKey() {
    if (!createdKey.value?.public_key) return;
    try {
        await navigator.clipboard.writeText(createdKey.value.public_key);
        toast.success(t('public_key_copied'));
    } catch {
        toast.error(t('copy_failed_please_select_the_public_key_manually'));
    }
}

async function probeRepo(repoID: string) {
    probingID.value = repoID;
    try {
        const json = await apiFetch(`/api/v1/project-repos/${repoID}/probe`, { method: 'POST' });
        if (json.code === 0) toast.success(t('ssh_probe_succeeded'));
        else toast.error(json.message || t('probe_failed'));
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
    if (json.code === 0) toast.success(t('deleted'));
    else toast.error(json.message || t('delete_failed'));
    if (json.code === 0) await loadRepos();
}

watch(selectedProjectID, () => {
    void loadRepos();
    void loadDeployCreds();
});
</script>

<template>
    <AppShell v-bind="props" :title="t('orchestration_repos')" @ready="loadProjects" @context-changed="loadProjects">
        <p class="mb-4 text-xs text-zinc-500">
            {{ t('repos_ssh_recommended_hint') }}
        </p>
        <p v-if="loading" class="mb-3 text-xs text-zinc-500">{{ t('loading') }}</p>
        <p v-else-if="projects.length === 0" class="mb-3 text-xs text-amber-700">
            {{ t('no_projects_yet_go_to') }}
            <a href="/workspace" class="underline">{{ t('workspace') }}</a>
            {{ t('create_2') }}
        </p>

        <div class="mb-3 flex flex-wrap items-center justify-between gap-2">
            <div class="flex flex-wrap items-center gap-2">
                <h2 class="text-sm font-medium text-zinc-800">{{ t('registered_repositories') }}</h2>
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
                    <option value="project">{{ t('project_key') }}</option>
                    <option value="workspace">{{ t('workspace_key') }}</option>
                </select>
                <input
                    v-model="keyName"
                    type="text"
                    maxlength="80"
                    :placeholder="t('secret_note_required_e_g_gitea_write')"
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
                    {{ creatingKey ? t('generating') : t('generate_deploy_key') }}
                </button>
                <button
                    type="button"
                    class="rounded bg-zinc-900 px-3 py-1.5 text-xs text-white disabled:opacity-40"
                    :disabled="projects.length === 0"
                    @click="openCreate"
                >
                    {{ t('add') }}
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
                <button type="button" class="text-red-600 underline" @click="requestRevoke(c.id)">{{ t('revoke') }}</button>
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
                        {{ t('read_only_credential') }}{{ secretLabel(repo.secret_id) }}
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
                        {{ probingID === repo.id ? t('probing') : t('probe') }}
                    </button>
                    <button type="button" class="text-zinc-500 underline" @click="requestDelete(repo.id)">{{ t('delete') }}</button>
                </div>
            </li>
        </ul>
        <p v-if="selectedProjectID && repos.length === 0" class="text-xs text-zinc-500">{{ t('no_repositories_registered_for_this_project_yet_click_add_to_register_one') }}</p>

        <ConfirmDialog
            :open="!!deleteTargetID"
            :title="t('remove_repository_registration')"
            :message="t('repos_remove_confirm')"
            :confirm-label="t('delete')"
            danger
            @cancel="deleteTargetID = ''"
            @confirm="confirmDelete"
        />

        <ConfirmDialog
            :open="!!revokeTargetID"
            :title="t('revoke_deploy_key')"
            :message="t('repos_revoke_confirm')"
            :confirm-label="t('revoke')"
            danger
            @cancel="revokeTargetID = ''"
            @confirm="confirmRevoke"
        />

        <ResourceCreateModal
            :open="showCreate"
            :title="t('register_repository')"
            :subtitle="t('ssh_git_host_path_or_https_public_read_only_token')"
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
                    <p class="mb-1 text-xs font-medium text-zinc-700">{{ t('deploy_key_optional_defaults_to_project_key') }}</p>
                    <select v-model="deployCredentialID" class="w-full rounded border border-zinc-300 px-2.5 py-1.5 text-xs">
                        <option value="">{{ t('project_workspace_default_bind_later') }}</option>
                        <option v-for="c in activeDeployCreds" :key="c.id" :value="c.id">
                            [{{ c.scope_type }}] {{ c.name }} · {{ c.fingerprint }}
                        </option>
                    </select>
                </div>
                <div v-else>
                    <p class="mb-1 text-xs font-medium text-zinc-700">{{ t('read_only_credential_optional') }}</p>
                    <select v-model="secretID" class="w-full rounded border border-zinc-300 px-2.5 py-1.5 text-xs">
                        <option value="">{{ t('public_repo_none') }}</option>
                        <option v-for="s in activeSecrets" :key="s.secret_id" :value="s.secret_id">
                            {{ s.name }} · {{ s.masked_preview }}
                        </option>
                    </select>
                </div>
                <p v-if="createError" class="text-xs text-red-600">{{ createError }}</p>
                <button type="submit" class="rounded bg-zinc-900 px-3 py-1.5 text-xs text-white">{{ t('register_2') }}</button>
            </form>
        </ResourceCreateModal>

        <ResourceCreateModal
            :open="showKeyModal"
            :title="t('deploy_key_generated')"
            :subtitle="t('repos_deploy_key_paste_hint')"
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
                    {{ t('copy_public_key') }}
                </button>
            </div>
        </ResourceCreateModal>
    </AppShell>
</template>
