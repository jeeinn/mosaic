<script setup lang="ts">
import { computed, ref } from 'vue';
import { Link } from '@inertiajs/vue3';
import AppShell from '@/layouts/AppShell.vue';
import ResourceCreateModal from '@/components/ResourceCreateModal.vue';
import ConfirmDialog from '@/components/ConfirmDialog.vue';
import { apiFetch } from '@/lib/api';
import { kindText } from '@/lib/labels';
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
const workspaceForm = ref({ name: '' });
const projectForm = ref({ workspace_id: '', name: '', kind: 'general', description: '' });
const workspaceError = ref('');
const projectError = ref('');
const showCreateWorkspace = ref(false);
const showCreateProject = ref(false);
const showArchived = ref(false);
const renameWs = ref<WorkspaceSummary | null>(null);
const renameWsName = ref('');
const renameError = ref('');
const deleteTarget = ref<ProjectSummary | null>(null);
const deleteBusy = ref(false);

const documentProjectID = ref('');
const documents = ref<ProjectDocument[]>([]);
const docTitle = ref('');
const docContent = ref('');
const docSaving = ref(false);

async function load() {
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
}

function openCreateWorkspace() {
    workspaceForm.value.name = '';
    workspaceError.value = '';
    showCreateWorkspace.value = true;
}

function openCreateProject() {
    projectForm.value = {
        workspace_id: workspaces.value[0]?.id || '',
        name: '',
        kind: 'general',
        description: '',
    };
    projectError.value = '';
    showCreateProject.value = true;
}

async function createWorkspace() {
    workspaceError.value = '';
    if (!workspaceForm.value.name.trim()) {
        workspaceError.value = t('请填写工作区名称');
        return;
    }
    const json = await apiFetch('/api/v1/workspaces', {
        method: 'POST',
        body: JSON.stringify({ name: workspaceForm.value.name.trim() }),
    });
    if (json.code === 0) {
        showCreateWorkspace.value = false;
        workspaceForm.value.name = '';
        toast.success(t('工作区已创建'));
        await load();
        return;
    }
    workspaceError.value = json.message || t('创建失败');
}

async function createProject() {
    projectError.value = '';
    if (!projectForm.value.workspace_id || !projectForm.value.name.trim()) {
        projectError.value = t('请选择工作区并填写项目名称');
        return;
    }
    const json = await apiFetch('/api/v1/projects', {
        method: 'POST',
        body: JSON.stringify({
            workspace_id: projectForm.value.workspace_id,
            kind: projectForm.value.kind,
            name: projectForm.value.name.trim(),
            description: projectForm.value.description,
        }),
    });
    if (json.code === 0) {
        showCreateProject.value = false;
        toast.success(t('项目已创建'));
        await load();
        return;
    }
    projectError.value = json.message || t('创建失败');
}

function openRenameWorkspace(ws: WorkspaceSummary) {
    renameWs.value = ws;
    renameWsName.value = ws.name;
    renameError.value = '';
}

async function renameWorkspace() {
    if (!renameWs.value) return;
    const name = renameWsName.value.trim();
    if (!name) {
        renameError.value = t('请填写工作区名称');
        return;
    }
    const json = await apiFetch(`/api/v1/workspaces/${renameWs.value.id}`, {
        method: 'PATCH',
        body: JSON.stringify({ name }),
    });
    if (json.code !== 0) {
        renameError.value = json.message || t('重命名失败');
        return;
    }
    renameWs.value = null;
    toast.success(t('工作区已更新'));
    await load();
}

async function toggleArchiveProject(p: ProjectSummary) {
    const archived = (p.status || 'active') === 'archived';
    const json = await apiFetch(`/api/v1/projects/${p.id}/${archived ? 'unarchive' : 'archive'}`, { method: 'POST' });
    if (json.code === 0) {
        toast.success(archived ? t('项目已恢复') : t('项目已归档'));
        await load();
    } else {
        toast.error(json.message || t('操作失败'));
    }
}

async function deleteProject() {
    if (!deleteTarget.value || deleteBusy.value) return;
    deleteBusy.value = true;
    try {
        const json = await apiFetch(`/api/v1/projects/${deleteTarget.value.id}`, { method: 'DELETE' });
        if (json.code === 0) {
            toast.success(t('项目已删除'));
            deleteTarget.value = null;
            await load();
        } else {
            toast.error(json.message || t('删除失败'));
        }
    } finally {
        deleteBusy.value = false;
    }
}

async function loadDocuments() {
    if (!documentProjectID.value) return;
    const json = await apiFetch<{ items: ProjectDocument[] }>(
        `/api/v1/documents?project_id=${encodeURIComponent(documentProjectID.value)}&q=`,
    );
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
    <AppShell v-bind="props" :title="t('工作区')" @ready="load" @context-changed="load">
        <p class="mb-3 text-xs text-zinc-500">
            {{ t('智能体 / 团队 / 工作流 / 仓库请到') }}
            <a href="/orchestration/agents" class="underline">{{ t('编排') }}</a>
            {{ t('配置。') }}
        </p>
        <nav class="mb-4 flex flex-wrap gap-1.5">
            <button
                v-for="p in [
                    { key: 'resources', label: t('工作区与项目') },
                    { key: 'documents', label: t('项目资料') },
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
                    <h2 class="text-sm font-medium text-zinc-800">{{ t('工作区') }}</h2>
                    <button type="button" class="rounded bg-zinc-900 px-3 py-1.5 text-xs text-white" @click="openCreateWorkspace">{{ t('添加') }}</button>
                </div>
                <ul class="space-y-2">
                    <li
                        v-for="ws in workspaces"
                        :key="ws.id"
                        class="flex items-center justify-between gap-2 rounded-xl border border-zinc-200 bg-white px-4 py-3 text-xs"
                    >
                        {{ ws.name }}
                        <button type="button" class="shrink-0 text-[11px] text-zinc-500 underline decoration-dotted hover:text-zinc-800" @click="openRenameWorkspace(ws)">
                            {{ t('重命名') }}
                        </button>
                    </li>
                </ul>
                <p v-if="workspaces.length === 0" class="text-xs text-zinc-500">{{ t('暂无工作区。点击「添加」创建。') }}</p>
            </section>
            <section>
                <div class="mb-3 flex items-center justify-between gap-2">
                    <h2 class="text-sm font-medium text-zinc-800">{{ t('项目') }}</h2>
                    <button
                        type="button"
                        class="rounded bg-zinc-900 px-3 py-1.5 text-xs text-white disabled:opacity-40"
                        :disabled="!workspaces.length"
                        @click="openCreateProject"
                    >
                        {{ t('添加') }}
                    </button>
                </div>
                <ul class="space-y-2">
                    <li v-for="p in visibleProjects" :key="p.id" class="rounded-xl border border-zinc-200 bg-white px-4 py-3 text-xs">
                        <div class="flex items-center justify-between gap-2">
                            <Link :href="`/projects/${p.id}`" class="font-medium text-zinc-900 underline decoration-zinc-300 underline-offset-2 hover:text-zinc-700">
                                {{ p.name }}
                            </Link>
                            <div class="flex shrink-0 items-center gap-2">
                                <span v-if="(p.status || 'active') === 'archived'" class="rounded bg-zinc-100 px-1.5 py-0.5 text-[10px] text-zinc-500">{{ t('已归档') }}</span>
                                <span class="text-zinc-500">{{ kindText(p.kind) }}</span>
                            </div>
                        </div>
                        <div class="mt-1.5 flex gap-3 text-[11px] text-zinc-500">
                            <button type="button" class="underline decoration-dotted hover:text-zinc-800" @click="toggleArchiveProject(p)">
                                {{ (p.status || 'active') === 'archived' ? t('取消归档') : t('归档') }}
                            </button>
                            <button type="button" class="underline decoration-dotted hover:text-red-700" @click="deleteTarget = p">{{ t('删除') }}</button>
                        </div>
                    </li>
                </ul>
                <p v-if="projects.length === 0" class="text-xs text-zinc-500">{{ t('暂无项目。点击「添加」创建。') }}</p>
                <label v-else class="mt-2 flex items-center gap-2 text-[11px] text-zinc-500">
                    <input v-model="showArchived" type="checkbox" class="rounded border-zinc-300" />
                    {{ t('显示已归档') }}
                </label>
            </section>
        </div>

        <section v-else class="rounded-xl border border-zinc-200 bg-white p-5 shadow-xs">
            <h2 class="text-sm font-medium">{{ t('项目资料') }}</h2>
            <select
                v-model="documentProjectID"
                class="mt-3 w-full rounded border border-zinc-300 px-3 py-2 text-sm"
                @change="loadDocuments"
            >
                <option v-for="proj in projects" :key="proj.id" :value="proj.id">
                    {{ proj.name }}（{{ kindText(proj.kind) }}）
                </option>
            </select>
            <ul v-if="documents.length" class="mt-3 space-y-2">
                <li v-for="doc in documents" :key="doc.id" class="rounded-lg bg-zinc-50 px-3 py-2 text-xs">
                    <p class="font-medium">{{ doc.title }}</p>
                    <p class="mt-1 line-clamp-3 whitespace-pre-wrap text-zinc-600">{{ doc.content }}</p>
                </li>
            </ul>
            <form class="mt-3 space-y-2 border-t border-zinc-100 pt-3" @submit.prevent="saveDocument">
                <input v-model="docTitle" required :placeholder="t('资料标题')" class="w-full rounded border border-zinc-300 px-3 py-2 text-sm" />
                <textarea v-model="docContent" rows="3" :placeholder="t('正文')" class="w-full rounded border border-zinc-300 px-3 py-2 text-sm" />
                <button type="submit" :disabled="docSaving" class="rounded bg-zinc-900 px-4 py-1.5 text-xs text-white disabled:opacity-50">
                    {{ docSaving ? t('保存中…') : t('保存资料') }}
                </button>
            </form>
        </section>

        <ResourceCreateModal :open="showCreateWorkspace" :title="t('添加工作区')" @close="showCreateWorkspace = false">
            <form class="space-y-2" @submit.prevent="createWorkspace">
                <input
                    v-model="workspaceForm.name"
                    required
                    :placeholder="t('工作区名称')"
                    class="w-full rounded border border-zinc-300 px-2.5 py-1.5 text-xs"
                />
                <p v-if="workspaceError" class="text-xs text-red-600">{{ workspaceError }}</p>
                <button type="submit" class="rounded bg-zinc-900 px-3 py-1.5 text-xs text-white">{{ t('创建') }}</button>
            </form>
        </ResourceCreateModal>

        <ResourceCreateModal :open="showCreateProject" :title="t('添加项目')" :subtitle="t('归属工作区并选择类型')" @close="showCreateProject = false">
            <form class="space-y-2" @submit.prevent="createProject">
                <select v-model="projectForm.workspace_id" class="w-full rounded border border-zinc-300 px-2.5 py-1.5 text-xs">
                    <option value="" disabled>{{ t('选择工作区') }}</option>
                    <option v-for="ws in workspaces" :key="ws.id" :value="ws.id">{{ ws.name }}</option>
                </select>
                <div class="flex gap-2">
                    <input
                        v-model="projectForm.name"
                        required
                        :placeholder="t('项目名称')"
                        class="flex-1 rounded border border-zinc-300 px-2.5 py-1.5 text-xs"
                    />
                    <select v-model="projectForm.kind" class="rounded border border-zinc-300 px-2.5 py-1.5 text-xs">
                        <option value="general">{{ t('通用') }}</option>
                        <option value="research">{{ t('调研') }}</option>
                        <option value="content">{{ t('内容') }}</option>
                        <option value="development">{{ t('研发') }}</option>
                    </select>
                </div>
                <input
                    v-model="projectForm.description"
                    :placeholder="t('描述（可选）')"
                    class="w-full rounded border border-zinc-300 px-2.5 py-1.5 text-xs"
                />
                <p v-if="projectError" class="text-xs text-red-600">{{ projectError }}</p>
                <button type="submit" class="rounded bg-zinc-900 px-3 py-1.5 text-xs text-white">{{ t('创建项目') }}</button>
            </form>
        </ResourceCreateModal>
        <ResourceCreateModal :open="!!renameWs" :title="t('重命名工作区')" @close="renameWs = null">
            <form class="space-y-2" @submit.prevent="renameWorkspace">
                <input v-model="renameWsName" required :placeholder="t('工作区名称')" class="w-full rounded border border-zinc-300 px-2.5 py-1.5 text-xs" />
                <p v-if="renameError" class="text-xs text-red-600">{{ renameError }}</p>
                <button type="submit" class="rounded bg-zinc-900 px-3 py-1.5 text-xs text-white">{{ t('保存') }}</button>
            </form>
        </ResourceCreateModal>

        <ConfirmDialog
            :open="!!deleteTarget"
            :title="t('删除项目「{name}」？', { name: deleteTarget?.name || '' })"
            :message="t('仅当项目没有任何任务、资料、交付物与仓库时可删除。有历史请改用「归档」。')"
            :confirm-label="t('删除')"
            danger
            :loading="deleteBusy"
            @confirm="deleteProject"
            @cancel="deleteTarget = null"
        />
    </AppShell>
</template>
