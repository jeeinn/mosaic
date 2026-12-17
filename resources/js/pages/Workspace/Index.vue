<script setup lang="ts">
import { computed, ref } from 'vue';
import { Link } from '@inertiajs/vue3';
import AppShell from '@/layouts/AppShell.vue';
import ResourceCreateModal from '@/components/ResourceCreateModal.vue';
import ConfirmDialog from '@/components/ConfirmDialog.vue';
import { apiFetch } from '@/lib/api';
import { useToast } from '@/composables/useToast';
import type { AppPageProps, ProjectDocument, ProjectSummary, WorkspaceSummary } from '@/lib/types';
import { t } from '@/lib/i18n';

const props = defineProps<AppPageProps>();
const toast = useToast();

const visibleProjects = computed(() =>
    showArchived.value ? projects.value : projects.value.filter((p) => (p.status || 'active') !== 'archived'),
);

type Panel = 'resources' | 'documents';
const panel = ref<Panel>('resources');

const workspaces = ref<WorkspaceSummary[]>([]);
const projects = ref<ProjectSummary[]>([]);
const loaded = ref(false);
const workspaceForm = ref({ name: '' });
const projectForm = ref({ workspace_id: '', name: '', description: '' });
const showCreateWorkspace = ref(false);
const showCreateProject = ref(false);
const showArchived = ref(false);
const renameWs = ref<WorkspaceSummary | null>(null);
const renameWsName = ref('');
const renameProject = ref<ProjectSummary | null>(null);
const renameProjectName = ref('');
const renameProjectDescription = ref('');
const deleteTarget = ref<ProjectSummary | null>(null);
const deleteBusy = ref(false);

const documentProjectID = ref('');
const documents = ref<ProjectDocument[]>([]);
const showArchivedDocs = ref(false);
const docTitle = ref('');
const docContent = ref('');
const docSaving = ref(false);
async function load() {
    try {
        const [ws, proj] = await Promise.all([
            apiFetch<{ items: WorkspaceSummary[] }>('/api/v1/workspaces'),
            apiFetch<{ items: ProjectSummary[] }>('/api/v1/projects'),
        ]);
        if (ws.code === 0 && ws.data) workspaces.value = ws.data.items;
        if (proj.code === 0 && proj.data) projects.value = proj.data.items;
        if (!projectForm.value.workspace_id && workspaces.value.length) {
            projectForm.value.workspace_id = workspaces.value[0].id;
        }
        if (!documentProjectID.value && projects.value.length) {
            documentProjectID.value = projects.value[0].id;
            await loadDocuments();
        }
    } finally {
        loaded.value = true;
    }
}

function openCreateWorkspace() {
    workspaceForm.value.name = '';
    showCreateWorkspace.value = true;
}

function openCreateProject() {
    projectForm.value = {
        workspace_id: workspaces.value[0]?.id || '',
        name: '',
        description: '',
    };
    showCreateProject.value = true;
}

async function createWorkspace() {
    if (!workspaceForm.value.name.trim()) {
        toast.error(t('enter_a_workspace_name'));
        return;
    }
    const json = await apiFetch('/api/v1/workspaces', {
        method: 'POST',
        body: JSON.stringify({ name: workspaceForm.value.name.trim() }),
    });
    if (json.code === 0) {
        showCreateWorkspace.value = false;
        workspaceForm.value.name = '';
        toast.success(t('workspace_created'));
        await load();
        return;
    }
    toast.error(json.message || t('creation_failed'));
}

async function createProject() {
    if (!projectForm.value.workspace_id || !projectForm.value.name.trim()) {
        toast.error(t('select_a_workspace_and_enter_a_project_name'));
        return;
    }
    const json = await apiFetch('/api/v1/projects', {
        method: 'POST',
        body: JSON.stringify({
            workspace_id: projectForm.value.workspace_id,
            name: projectForm.value.name.trim(),
            description: projectForm.value.description,
        }),
    });
    if (json.code === 0) {
        showCreateProject.value = false;
        toast.success(t('project_created'));
        await load();
        return;
    }
    toast.error(json.message || t('creation_failed'));
}

function openRenameWorkspace(ws: WorkspaceSummary) {
    renameWs.value = ws;
    renameWsName.value = ws.name;
}

async function renameWorkspace() {
    if (!renameWs.value) return;
    const name = renameWsName.value.trim();
    if (!name) {
        toast.error(t('enter_a_workspace_name'));
        return;
    }
    const json = await apiFetch(`/api/v1/workspaces/${renameWs.value.id}`, {
        method: 'PATCH',
        body: JSON.stringify({ name }),
    });
    if (json.code !== 0) {
        toast.error(json.message || t('rename_failed'));
        return;
    }
    renameWs.value = null;
    toast.success(t('workspace_updated'));
    await load();
}

function openRenameProject(project: ProjectSummary) {
    renameProject.value = project;
    renameProjectName.value = project.name;
    renameProjectDescription.value = project.description || '';
}

async function renameProjectSave() {
    if (!renameProject.value) return;
    const name = renameProjectName.value.trim();
    if (!name) return;
    const json = await apiFetch(`/api/v1/projects/${renameProject.value.id}`, {
        method: 'PATCH',
        body: JSON.stringify({ name, description: renameProjectDescription.value.trim() }),
    });
    if (json.code !== 0) {
        toast.error(json.message || t('rename_failed'));
        return;
    }
    renameProject.value = null;
    toast.success(t('project_updated'));
    await load();
}

async function toggleArchiveProject(p: ProjectSummary) {
    const archived = (p.status || 'active') === 'archived';
    const json = await apiFetch(`/api/v1/projects/${p.id}/${archived ? 'unarchive' : 'archive'}`, { method: 'POST' });
    if (json.code === 0) {
        toast.success(archived ? t('project_restored') : t('project_archived'));
        await load();
    } else {
        toast.error(json.message || t('operation_failed'));
    }
}

async function deleteProject() {
    if (!deleteTarget.value || deleteBusy.value) return;
    deleteBusy.value = true;
    try {
        const json = await apiFetch(`/api/v1/projects/${deleteTarget.value.id}`, { method: 'DELETE' });
        if (json.code === 0) {
            toast.success(t('project_deleted'));
            deleteTarget.value = null;
            await load();
        } else {
            toast.error(json.message || t('delete_failed'));
        }
    } finally {
        deleteBusy.value = false;
    }
}

async function loadDocuments() {
    if (!documentProjectID.value) return;
    let url = `/api/v1/documents?project_id=${encodeURIComponent(documentProjectID.value)}&q=`;
    if (showArchivedDocs.value) url += '&include_archived=1';
    const json = await apiFetch<{ items: ProjectDocument[] }>(url);
    if (json.code === 0 && json.data) documents.value = json.data.items;
}

async function saveDocument() {
    if (!documentProjectID.value || !docTitle.value.trim()) return;
    docSaving.value = true;
    try {
        const json = await apiFetch('/api/v1/documents', {
            method: 'POST',
            body: JSON.stringify({
                project_id: documentProjectID.value,
                title: docTitle.value,
                content: docContent.value,
            }),
        });
        if (json.code === 0) {
            docTitle.value = '';
            docContent.value = '';
            await loadDocuments();
        }
    } finally {
        docSaving.value = false;
    }
}
</script>

<template>
    <AppShell v-bind="props" :title="t('workspace')" @ready="load" @context-changed="load">
        <p class="mb-3 text-xs text-zinc-500">
            {{ t('manage_agents_teams_workflows_repos_in') }}
            <a href="/orchestration/agents" class="underline">{{ t('orchestration') }}</a>
            {{ t('to_configure') }}
        </p>
        <nav class="mb-4 flex flex-wrap gap-1.5">
            <button
                v-for="p in [
                    { key: 'resources', label: t('workspaces_and_projects') },
                    { key: 'documents', label: t('project_documents') },
                ]"
                :key="p.key"
                type="button"
                class="rounded-md px-3 py-1.5 text-xs font-medium"
                :class="panel === p.key ? 'bg-zinc-900 text-white' : 'bg-white text-zinc-600 ring-1 ring-zinc-200'"
                @click="panel = p.key as Panel"
            >
                {{ p.label }}
            </button>
        </nav>

        <div v-if="panel === 'resources'" class="grid grid-cols-1 gap-4 lg:grid-cols-2">
            <section>
                <div class="mb-3 flex items-center justify-between gap-2">
                    <h2 class="text-sm font-medium text-zinc-800">{{ t('workspace') }}</h2>
                    <button type="button" class="rounded bg-zinc-900 px-3 py-1.5 text-xs text-white" @click="openCreateWorkspace">{{ t('add') }}</button>
                </div>
                <ul class="space-y-2">
                    <li
                        v-for="ws in workspaces"
                        :key="ws.id"
                        class="flex items-center justify-between gap-2 rounded-xl border border-zinc-200 bg-white px-4 py-3 text-xs"
                    >
                        {{ ws.name }}
                        <button type="button" class="shrink-0 text-[11px] text-zinc-500 underline decoration-dotted hover:text-zinc-800" @click="openRenameWorkspace(ws)">
                            {{ t('rename') }}
                        </button>
                    </li>
                </ul>
                <p v-if="!loaded" class="text-xs text-zinc-500">{{ t('loading') }}</p>
                <p v-else-if="workspaces.length === 0" class="text-xs text-zinc-500">{{ t('no_workspaces_yet_click_add_to_create_one') }}</p>
            </section>
            <section>
                <div class="mb-3 flex items-center justify-between gap-2">
                    <h2 class="text-sm font-medium text-zinc-800">{{ t('projects') }}</h2>
                    <button
                        type="button"
                        class="rounded bg-zinc-900 px-3 py-1.5 text-xs text-white disabled:opacity-40"
                        :disabled="!loaded || !workspaces.length"
                        @click="openCreateProject"
                    >
                        {{ t('add') }}
                    </button>
                </div>
                <ul class="space-y-2">
                    <li v-for="p in visibleProjects" :key="p.id" class="flex items-start justify-between gap-3 rounded-xl border border-zinc-200 bg-white px-4 py-3 text-xs">
                        <div class="min-w-0">
                            <Link :href="`/projects/${p.id}`" class="block truncate font-medium text-zinc-900 underline decoration-zinc-300 underline-offset-2 hover:text-zinc-700">
                                {{ p.name }}
                            </Link>
                            <p v-if="p.description" class="mt-0.5 line-clamp-2 text-[11px] leading-relaxed text-zinc-400">{{ p.description }}</p>
                        </div>
                        <div class="flex shrink-0 items-center gap-2 pt-0.5 text-[11px] text-zinc-500">
                            <span v-if="(p.status || 'active') === 'archived'" class="rounded bg-zinc-100 px-1.5 py-0.5 text-[10px]">{{ t('archived') }}</span>
                            <button type="button" class="underline decoration-dotted hover:text-zinc-800" @click="openRenameProject(p)">{{ t('edit') }}</button>
                            <button type="button" class="underline decoration-dotted hover:text-zinc-800" @click="toggleArchiveProject(p)">
                                {{ (p.status || 'active') === 'archived' ? t('unarchive') : t('archive') }}
                            </button>
                            <button type="button" class="underline decoration-dotted hover:text-red-700" @click="deleteTarget = p">{{ t('delete') }}</button>
                        </div>
                    </li>
                </ul>
                <p v-if="!loaded" class="text-xs text-zinc-500">{{ t('loading') }}</p>
                <template v-else-if="projects.length === 0"><p class="text-xs text-zinc-500">{{ t('no_projects_yet_click_add_to_create_one') }}</p></template>
                <label v-else class="mt-2 flex items-center gap-2 text-[11px] text-zinc-500">
                    <input v-model="showArchived" type="checkbox" class="rounded border-zinc-300" />
                    {{ t('show_archived') }}
                </label>
            </section>
        </div>

        <section v-else class="rounded-xl border border-zinc-200 bg-white p-5 shadow-xs">
            <h2 class="text-sm font-medium">{{ t('project_documents') }}</h2>
            <select
                v-model="documentProjectID"
                class="mt-3 w-full rounded border border-zinc-300 px-3 py-2 text-sm"
                @change="loadDocuments"
            >
                <option v-for="proj in projects" :key="proj.id" :value="proj.id">
                    {{ proj.name }}
                </option>
            </select>
            <label class="mt-2 flex items-center gap-2 text-[11px] text-zinc-500">
                <input v-model="showArchivedDocs" type="checkbox" class="rounded border-zinc-300" @change="loadDocuments" />
                {{ t('show_archived') }}
            </label>
            <ul v-if="documents.length" class="mt-3 space-y-2">
                <li v-for="doc in documents" :key="doc.id" class="rounded-lg bg-zinc-50 px-3 py-2 text-xs" :class="{ 'opacity-70': doc.archived_at }">
                    <div class="flex items-start justify-between gap-2">
                        <p class="font-medium">
                            {{ doc.title }}
                            <span v-if="doc.archived_at" class="ml-1 rounded bg-amber-100 px-1.5 py-0.5 text-[10px] font-normal text-amber-800">{{ t('archived') }}</span>
                        </p>
                    </div>
                    <p class="mt-1 line-clamp-3 whitespace-pre-wrap text-zinc-600">{{ doc.content }}</p>
                </li>
            </ul>
            <form class="mt-3 space-y-2 border-t border-zinc-100 pt-3" @submit.prevent="saveDocument">
                <input v-model="docTitle" required :placeholder="t('document_title')" class="w-full rounded border border-zinc-300 px-3 py-2 text-sm" />
                <textarea v-model="docContent" rows="3" :placeholder="t('content_2')" class="w-full rounded border border-zinc-300 px-3 py-2 text-sm" />
                <button type="submit" :disabled="docSaving" class="rounded bg-zinc-900 px-4 py-1.5 text-xs text-white disabled:opacity-50">
                    {{ docSaving ? t('saving') : t('save_document') }}
                </button>
            </form>
        </section>

        <ResourceCreateModal :open="showCreateWorkspace" :title="t('add_workspace')" @close="showCreateWorkspace = false">
            <form class="space-y-2" @submit.prevent="createWorkspace">
                <input
                    v-model="workspaceForm.name"
                    required
                    :placeholder="t('workspace_name')"
                    class="w-full rounded border border-zinc-300 px-2.5 py-1.5 text-xs"
                />
                <button type="submit" class="rounded bg-zinc-900 px-3 py-1.5 text-xs text-white">{{ t('create') }}</button>
            </form>
        </ResourceCreateModal>

        <ResourceCreateModal :open="showCreateProject" :title="t('add_project')" :subtitle="t('choose_workspace_and_type')" @close="showCreateProject = false">
            <form class="space-y-2" @submit.prevent="createProject">
                <select v-model="projectForm.workspace_id" class="w-full rounded border border-zinc-300 px-2.5 py-1.5 text-xs">
                    <option value="" disabled>{{ t('select_workspace') }}</option>
                    <option v-for="ws in workspaces" :key="ws.id" :value="ws.id">{{ ws.name }}</option>
                </select>
                <input
                    v-model="projectForm.name"
                    required
                    :placeholder="t('project_name')"
                    class="w-full rounded border border-zinc-300 px-2.5 py-1.5 text-xs"
                />
                <input
                    v-model="projectForm.description"
                    :placeholder="t('description_optional')"
                    class="w-full rounded border border-zinc-300 px-2.5 py-1.5 text-xs"
                />
                <button type="submit" class="rounded bg-zinc-900 px-3 py-1.5 text-xs text-white">{{ t('create_project') }}</button>
            </form>
        </ResourceCreateModal>
        <ResourceCreateModal :open="!!renameProject" :title="t('edit_project')" @close="renameProject = null">
            <form class="space-y-2" @submit.prevent="renameProjectSave">
                <input v-model="renameProjectName" required :placeholder="t('project_name')" class="w-full rounded border border-zinc-300 px-2.5 py-1.5 text-xs" />
                <input v-model="renameProjectDescription" :placeholder="t('description_optional')" class="w-full rounded border border-zinc-300 px-2.5 py-1.5 text-xs" />
                <button type="submit" class="rounded bg-zinc-900 px-3 py-1.5 text-xs text-white">{{ t('save') }}</button>
            </form>
        </ResourceCreateModal>
        <ResourceCreateModal :open="!!renameWs" :title="t('rename_workspace')" @close="renameWs = null">
            <form class="space-y-2" @submit.prevent="renameWorkspace">
                <input v-model="renameWsName" required :placeholder="t('workspace_name')" class="w-full rounded border border-zinc-300 px-2.5 py-1.5 text-xs" />
                <button type="submit" class="rounded bg-zinc-900 px-3 py-1.5 text-xs text-white">{{ t('save') }}</button>
            </form>
        </ResourceCreateModal>

        <ConfirmDialog
            :open="!!deleteTarget"
            :title="t('delete_project_name', { name: deleteTarget?.name || '' })"
            :message="t('projects_delete_hint')"
            :confirm-label="t('delete')"
            danger
            :loading="deleteBusy"
            @confirm="deleteProject"
            @cancel="deleteTarget = null"
        />
    </AppShell>
</template>
