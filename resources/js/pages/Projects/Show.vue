<script setup lang="ts">
import { computed, ref } from 'vue';
import { Link } from '@inertiajs/vue3';
import AppShell from '@/layouts/AppShell.vue';
import NewMissionWizard from '@/components/NewMissionWizard.vue';
import { apiFetch } from '@/lib/api';
import { kindLabel } from '@/lib/labels';
import { useToast } from '@/composables/useToast';
import type { AppPageProps, ArtifactSummary, MissionListItem, ProjectDocument, ProjectSummary } from '@/lib/types';
import { t } from '@/lib/i18n';

const props = defineProps<AppPageProps & { project_id: string }>();
const toast = useToast();
const archived = computed(() => (project.value?.status || 'active') === 'archived');

// V1.6-A: overview / missions / documents tabs. Repos and settings stay links (ROADMAP §3.9).
type Tab = 'overview' | 'missions' | 'documents';
const tab = ref<Tab>('overview');

const project = ref<ProjectSummary | null>(null);
const projectMissing = ref(false);
const editing = ref(false);
const editName = ref('');
const editDesc = ref('');
const editError = ref('');

const missions = ref<MissionListItem[]>([]);
const missionTotal = ref(0);
const missionPage = ref(1);
const missionPageSize = ref(20);
const missionStatus = ref('');
const missionQuery = ref('');
const missionQueryInput = ref('');
const missionsLoading = ref(false);

const artifacts = ref<ArtifactSummary[]>([]);
const documents = ref<ProjectDocument[]>([]);
const savedArtifactDocs = ref<Record<string, boolean>>({});
const savingArtifactID = ref('');
const loaded = ref(false);
const docTitle = ref('');
const docContent = ref('');
const docBusy = ref(false);
const editingDocID = ref('');
const editDocTitle = ref('');
const editDocContent = ref('');

const wizardOpen = ref(false);

const statusLabel: Record<string, string> = {
    draft: t('草稿'),
    ready: t('待执行'),
    queued: t('排队中'),
    planning: t('规划中'),
    running: t('执行中'),
    waiting_approval: t('等待审批'),
    paused: t('已暂停'),
    completed: t('已完成'),
    failed: t('失败'),
    cancelled: t('已取消'),
};

const missionTotalPages = computed(() => Math.max(1, Math.ceil(missionTotal.value / missionPageSize.value)));
const recentMissions = computed(() => missions.value.slice(0, 5));
const recentArtifacts = computed(() => artifacts.value.slice(0, 5));
// Stats come from status-filtered totals, not the current page (paging would skew them).
const statRunning = ref(0);
const statDone = ref(0);

async function loadStats() {
    const [running, done] = await Promise.all([
        apiFetch<{ total: number }>(`/api/v1/missions?project_id=${encodeURIComponent(props.project_id)}&status=running&page_size=1`),
        apiFetch<{ total: number }>(`/api/v1/missions?project_id=${encodeURIComponent(props.project_id)}&status=completed&page_size=1`),
    ]);
    if (running.code === 0 && running.data) statRunning.value = running.data.total || 0;
    if (done.code === 0 && done.data) statDone.value = done.data.total || 0;
}

function statusRaw(m: MissionListItem): string {
    return m.latest_run_status || m.status || '—';
}
function statusText(m: MissionListItem): string {
    const raw = statusRaw(m);
    return statusLabel[raw] || raw;
}
function statusClass(m: MissionListItem): string {
    const raw = statusRaw(m);
    if (raw === 'waiting_approval') return 'bg-amber-100 text-amber-800';
    if (raw === 'failed' || raw === 'cancelled') return 'bg-red-50 text-red-700';
    if (raw === 'completed') return 'bg-emerald-50 text-emerald-700';
    return 'bg-zinc-100 text-zinc-600';
}
function formatTime(v?: string): string {
    return v ? String(v).replace('T', ' ').slice(0, 16) : '—';
}

async function loadProject() {
    const json = await apiFetch<{ items: ProjectSummary[] }>('/api/v1/projects');
    const found = (json.data?.items || []).find((p) => p.id === props.project_id);
    if (found) {
        project.value = found;
        editName.value = found.name;
        editDesc.value = found.description || '';
    } else {
        projectMissing.value = true;
    }
}

async function loadMissions() {
    missionsLoading.value = true;
    try {
        const params = new URLSearchParams({
            page: String(missionPage.value),
            page_size: String(missionPageSize.value),
            project_id: props.project_id,
        });
        if (missionStatus.value) params.set('status', missionStatus.value);
        if (missionQuery.value.trim()) params.set('q', missionQuery.value.trim());
        const json = await apiFetch<{ items: MissionListItem[]; total: number; page: number; page_size: number }>(
            `/api/v1/missions?${params}`,
        );
        if (json.code === 0 && json.data) {
            missions.value = json.data.items || [];
            missionTotal.value = json.data.total || 0;
        }
    } finally {
        missionsLoading.value = false;
    }
}

async function loadArtifacts() {
    const json = await apiFetch<{ items: ArtifactSummary[] }>(
        `/api/v1/artifacts?project_id=${encodeURIComponent(props.project_id)}&limit=20`,
    );
    if (json.code === 0 && json.data) artifacts.value = json.data.items || [];
}

async function loadDocuments() {
    const json = await apiFetch<{ items: ProjectDocument[] }>(
        `/api/v1/documents?project_id=${encodeURIComponent(props.project_id)}&q=`,
    );
    if (json.code === 0 && json.data) documents.value = json.data.items || [];
}

async function saveProject() {
    editError.value = '';
    if (!editName.value.trim()) {
        editError.value = t('名称不能为空');
        return;
    }
    const json = await apiFetch(`/api/v1/projects/${props.project_id}`, {
        method: 'PATCH',
        body: JSON.stringify({ name: editName.value.trim(), description: editDesc.value.trim() }),
    });
    if (json.code !== 0) {
        editError.value = json.message || t('保存失败');
        return;
    }
    toast.success(t('已保存'));
    editing.value = false;
    await loadProject();
}

async function saveArtifactDoc(artifactID: string) {
    if (savingArtifactID.value) return;
    savingArtifactID.value = artifactID;
    try {
        const json = await apiFetch(`/api/v1/artifacts/${artifactID}/save-as-document`, { method: 'POST' });
        if (json.code !== 0) {
            toast.error(json.message || t('存成资料失败'));
            return;
        }
        savedArtifactDocs.value = { ...savedArtifactDocs.value, [artifactID]: true };
        toast.success(t('已存成项目资料'));
        await init();
    } finally {
        savingArtifactID.value = '';
    }
}

async function saveDocument() {
    if (!docTitle.value.trim()) return;
    docBusy.value = true;
    try {
        const json = await apiFetch('/api/v1/documents', {
            method: 'POST',
            body: JSON.stringify({ project_id: props.project_id, title: docTitle.value.trim(), content: docContent.value }),
        });
        if (json.code !== 0) {
            toast.error(json.message || t('保存失败'));
            return;
        }
        docTitle.value = '';
        docContent.value = '';
        toast.success(t('已保存'));
        await loadDocuments();
    } finally {
        docBusy.value = false;
    }
}

function startEditDoc(doc: ProjectDocument) {
    editingDocID.value = doc.id;
    editDocTitle.value = doc.title;
    editDocContent.value = doc.content;
}

async function updateDoc() {
    if (!editingDocID.value || !editDocTitle.value.trim()) return;
    docBusy.value = true;
    try {
        const json = await apiFetch(`/api/v1/documents/${editingDocID.value}`, {
            method: 'PATCH',
            body: JSON.stringify({ title: editDocTitle.value.trim(), content: editDocContent.value }),
        });
        if (json.code !== 0) {
            toast.error(json.message || t('保存失败'));
            return;
        }
        editingDocID.value = '';
        toast.success(t('已更新'));
        await loadDocuments();
    } finally {
        docBusy.value = false;
    }
}

async function removeDoc(doc: ProjectDocument) {
    if (docBusy.value) return;
    docBusy.value = true;
    try {
        const json = await apiFetch(`/api/v1/documents/${doc.id}`, { method: 'DELETE' });
        if (json.code !== 0) {
            toast.error(json.message || t('删除失败'));
            return;
        }
        if (editingDocID.value === doc.id) editingDocID.value = '';
        toast.success(t('已删除'));
        await loadDocuments();
    } finally {
        docBusy.value = false;
    }
}

function applyMissionSearch() {
    missionQuery.value = missionQueryInput.value.trim();
    missionPage.value = 1;
    void loadMissions();
}
function onMissionStatusChange() {
    missionPage.value = 1;
    void loadMissions();
}
function goMissionPage(p: number) {
    if (p < 1 || p > missionTotalPages.value || p === missionPage.value) return;
    missionPage.value = p;
    void loadMissions();
}

async function init() {
    projectMissing.value = false;
    loaded.value = false;
    await loadProject();
    await Promise.all([loadMissions(), loadArtifacts(), loadDocuments(), loadStats()]);
    loaded.value = true;
}
</script>

<template>
    <AppShell v-bind="props" :title="t('项目工作台')" @ready="init" @context-changed="init">
        <section class="mx-auto max-w-5xl space-y-5">
            <p v-if="projectMissing" class="rounded-xl border border-red-200 bg-red-50 px-4 py-3 text-xs text-red-700">
                {{ t('项目不存在或无权访问。') }}<Link href="/workspace" class="underline">{{ t('返回工作区') }}</Link>
            </p>

            <template v-else>
                <p v-if="archived" class="rounded-xl border border-amber-200 bg-amber-50 px-4 py-3 text-xs text-amber-800">
                    {{ t('该项目已归档：历史任务、资料与交付物保持可查，但不能新建任务。可在「工作区」页取消归档。') }}
                </p>
                <!-- Header -->
                <header class="rounded-xl border border-zinc-200 bg-white p-5 shadow-xs">
                    <div class="flex flex-wrap items-start justify-between gap-3">
                        <div class="min-w-0">
                            <div class="flex flex-wrap items-center gap-2">
                                <h1 class="text-base font-semibold text-zinc-900">{{ project?.name || t('项目') }}</h1>
                                <span class="rounded bg-zinc-100 px-1.5 py-0.5 font-mono text-[11px] text-zinc-600">{{ project?.kind }}</span>
                                <span class="text-xs text-zinc-400">{{ kindLabel[project?.kind || ''] || '' }}</span>
                            </div>
                            <p class="mt-1 max-w-2xl text-xs leading-relaxed text-zinc-500">
                                {{ project?.description || t('暂无描述。点「编辑」补充项目背景，方便后续任务引用。') }}
                            </p>
                        </div>
                        <div class="flex shrink-0 items-center gap-3 text-xs">
                            <button type="button" class="text-zinc-500 underline decoration-dotted underline-offset-2 hover:text-zinc-800" @click="editing = !editing">
                                {{ editing ? t('收起编辑') : t('编辑') }}
                            </button>
                            <Link href="/orchestration/repos" class="text-zinc-500 underline decoration-dotted underline-offset-2 hover:text-zinc-800">{{ t('仓库') }}</Link>
                            <Link href="/settings" class="text-zinc-500 underline decoration-dotted underline-offset-2 hover:text-zinc-800">{{ t('设置') }}</Link>
                        </div>
                    </div>

                    <form v-if="editing" class="mt-4 space-y-2 border-t border-zinc-100 pt-4" @submit.prevent="saveProject">
                        <input v-model="editName" :placeholder="t('项目名称')" class="w-full rounded border border-zinc-300 px-2 py-1.5 text-xs" />
                        <textarea
                            v-model="editDesc"
                            :placeholder="t('项目描述（背景、目标、约定）')"
                            rows="3"
                            class="w-full rounded border border-zinc-300 px-2 py-1.5 text-xs"
                        ></textarea>
                        <div class="flex items-center gap-3">
                            <button type="submit" class="rounded bg-zinc-900 px-3 py-1.5 text-xs text-white">{{ t('保存') }}</button>
                            <span v-if="editError" class="text-xs text-red-600">{{ editError }}</span>
                            <span class="text-[11px] text-zinc-400">{{ t('类型创建后不可改') }}</span>
                        </div>
                    </form>
                </header>

                <!-- Tabs -->
                <nav class="flex items-center gap-1 border-b border-zinc-200">
                    <button
                        v-for="tabItem in [
                            { key: 'overview', label: t('概览') },
                            { key: 'missions', label: t('任务') },
                            { key: 'documents', label: t('资料') },
                        ]"
                        :key="tabItem.key"
                        type="button"
                        class="px-3 py-2 text-xs"
                        :class="tab === tabItem.key ? 'border-b-2 border-zinc-900 font-medium text-zinc-900' : 'text-zinc-500 hover:text-zinc-800'"
                        @click="tab = tabItem.key as Tab"
                    >
                        {{ tabItem.label }}
                    </button>
                </nav>

                <!-- Overview -->
                <template v-if="tab === 'overview'">
                    <p v-if="loaded && missionTotal === 0 && documents.length === 0" class="rounded-xl border border-zinc-200 bg-white px-4 py-3 text-xs text-zinc-600">
                        {{ t('先写一条项目说明，或等一份报告完成后，把它存成资料，再基于那次任务继续。') }}
                    </p>
                    <div class="grid grid-cols-2 gap-3 sm:grid-cols-4">
                        <div class="rounded-xl border border-zinc-200 bg-white px-4 py-3">
                            <p class="text-[11px] text-zinc-500">{{ t('任务') }}</p>
                            <p class="text-lg font-semibold text-zinc-900">{{ missionTotal }}</p>
                        </div>
                        <div class="rounded-xl border border-zinc-200 bg-white px-4 py-3">
                            <p class="text-[11px] text-zinc-500">{{ t('进行中') }}</p>
                            <p class="text-lg font-semibold text-zinc-900">{{ statRunning }}</p>
                        </div>
                        <div class="rounded-xl border border-zinc-200 bg-white px-4 py-3">
                            <p class="text-[11px] text-zinc-500">{{ t('资料') }}</p>
                            <p class="text-lg font-semibold text-zinc-900">{{ documents.length }}</p>
                        </div>
                        <div class="rounded-xl border border-zinc-200 bg-white px-4 py-3">
                            <p class="text-[11px] text-zinc-500">{{ t('交付物') }}</p>
                            <p class="text-lg font-semibold text-zinc-900">{{ artifacts.length }}</p>
                        </div>
                    </div>

                    <section class="rounded-xl border border-zinc-200 bg-white p-5 shadow-xs">
                        <div class="flex items-center justify-between">
                            <h2 class="text-sm font-medium">{{ t('最近任务') }}</h2>
                            <button
                                v-if="!archived"
                                type="button"
                                class="rounded bg-zinc-900 px-2.5 py-1 text-xs text-white hover:bg-zinc-700"
                                @click="wizardOpen = true"
                            >
                                {{ t('+ 新建任务') }}
                            </button>
                        </div>
                        <ul v-if="recentMissions.length" class="mt-3 space-y-2">
                            <li v-for="m in recentMissions" :key="m.id" class="flex items-center justify-between gap-3 rounded-lg bg-zinc-50 px-3 py-2 text-xs">
                                <Link :href="`/missions/${m.id}`" class="min-w-0 flex-1 truncate text-zinc-900 hover:underline">{{ m.title }}</Link>
                                <span class="shrink-0 rounded px-1.5 py-0.5 text-[11px]" :class="statusClass(m)">{{ statusText(m) }}</span>
                                <span class="shrink-0 text-[11px] text-zinc-400">{{ formatTime(m.created_at) }}</span>
                            </li>
                        </ul>
                        <p v-else class="mt-3 text-xs text-zinc-500">{{ t('还没有任务。') }}<button type="button" class="underline" @click="wizardOpen = true">{{ t('从这里新建第一个任务') }}</button></p>
                    </section>

                    <section class="rounded-xl border border-zinc-200 bg-white p-5 shadow-xs">
                        <h2 class="text-sm font-medium">{{ t('最近交付') }}</h2>
                        <ul v-if="recentArtifacts.length" class="mt-3 space-y-2">
                            <li v-for="a in recentArtifacts" :key="a.id" class="flex items-center justify-between gap-3 rounded-lg bg-zinc-50 px-3 py-2 text-xs">
                                <Link href="/artifacts" class="min-w-0 flex-1 truncate text-zinc-900 hover:underline">{{ a.name }}</Link>
                                <span class="shrink-0 font-mono text-[11px] text-zinc-500">{{ a.artifact_type }}</span>
                                <span class="shrink-0 text-[11px] text-zinc-400">{{ formatTime(a.created_at) }}</span>
                                <button type="button" class="shrink-0 text-[11px] text-zinc-500 underline decoration-dotted hover:text-zinc-800 disabled:opacity-50 disabled:no-underline" :disabled="savingArtifactID === a.id" @click="saveArtifactDoc(a.id)">
                                    {{ savedArtifactDocs[a.id] ? t('已存成资料') : t('存成项目资料') }}
                                </button>
                                <a :href="`/api/v1/artifacts/${a.id}/download`" class="shrink-0 text-[11px] text-zinc-500 underline decoration-dotted hover:text-zinc-800">{{ t('下载') }}</a>
                            </li>
                        </ul>
                        <p v-else class="mt-3 text-xs text-zinc-500">{{ t('暂无交付物。任务完成后产物会出现在这里。') }}</p>
                    </section>
                </template>

                <!-- Missions -->
                <section v-else-if="tab === 'missions'" class="rounded-xl border border-zinc-200 bg-white p-5 shadow-xs">
                    <div class="flex flex-wrap items-center gap-2">
                        <select v-model="missionStatus" class="rounded border border-zinc-300 bg-white px-2 py-1.5 text-xs" @change="onMissionStatusChange">
                            <option value="">{{ t('全部状态') }}</option>
                            <option v-for="(label, key) in statusLabel" :key="key" :value="key">{{ label }}</option>
                        </select>
                        <input
                            v-model="missionQueryInput"
                            :placeholder="t('搜索任务标题或目标')"
                            class="w-56 rounded border border-zinc-300 px-2 py-1.5 text-xs"
                            @keyup.enter="applyMissionSearch"
                        />
                        <button type="button" class="rounded border border-zinc-300 bg-white px-2.5 py-1.5 text-xs hover:bg-zinc-50" @click="applyMissionSearch">{{ t('搜索') }}</button>
                        <button type="button" class="ml-auto rounded bg-zinc-900 px-2.5 py-1.5 text-xs text-white hover:bg-zinc-700" @click="wizardOpen = true">{{ t('+ 新建任务') }}</button>
                    </div>

                    <ul v-if="missions.length" class="mt-4 space-y-2">
                        <li v-for="m in missions" :key="m.id" class="flex items-center justify-between gap-3 rounded-lg bg-zinc-50 px-3 py-2 text-xs">
                            <Link :href="`/missions/${m.id}`" class="min-w-0 flex-1 truncate text-zinc-900 hover:underline">{{ m.title }}</Link>
                            <span class="shrink-0 rounded px-1.5 py-0.5 text-[11px]" :class="statusClass(m)">{{ statusText(m) }}</span>
                            <span class="shrink-0 text-[11px] text-zinc-400">{{ formatTime(m.created_at) }}</span>
                        </li>
                    </ul>
                    <p v-else class="mt-4 text-xs text-zinc-500">{{ missionsLoading ? t('加载中…') : t('该项目下暂无任务。') }}</p>

                    <div v-if="missionTotal > missionPageSize" class="mt-4 flex items-center justify-between text-xs text-zinc-500">
                        <span>{{ t('第') }} {{ missionPage }} / {{ missionTotalPages }} {{ t('页 · 共') }} {{ missionTotal }} {{ t('条') }}</span>
                        <span class="flex gap-2">
                            <button type="button" class="rounded border border-zinc-300 px-2 py-1 hover:bg-zinc-50" :disabled="missionPage <= 1" @click="goMissionPage(missionPage - 1)">{{ t('上一页') }}</button>
                            <button type="button" class="rounded border border-zinc-300 px-2 py-1 hover:bg-zinc-50" :disabled="missionPage >= missionTotalPages" @click="goMissionPage(missionPage + 1)">{{ t('下一页') }}</button>
                        </span>
                    </div>
                </section>

                <!-- Documents -->
                <section v-else class="rounded-xl border border-zinc-200 bg-white p-5 shadow-xs">
                    <h2 class="text-sm font-medium">{{ t('项目资料') }}</h2>
                    <p class="mt-1 text-[11px] text-zinc-400">{{ t('资料是当前知识；历史执行使用的是启动时冻结的快照。') }}</p>
                    <ul v-if="documents.length" class="mt-3 space-y-2">
                        <li v-for="doc in documents" :key="doc.id" class="rounded-lg bg-zinc-50 px-3 py-2 text-xs">
                            <div class="flex items-start justify-between gap-2">
                                <p class="font-medium text-zinc-900">{{ doc.title }}</p>
                                <span class="flex shrink-0 gap-2 text-[11px]">
                                    <button type="button" class="text-zinc-500 underline decoration-dotted hover:text-zinc-800" @click="startEditDoc(doc)">{{ t('编辑') }}</button>
                                    <button type="button" class="text-zinc-400 underline decoration-dotted hover:text-red-600" :disabled="docBusy" @click="removeDoc(doc)">{{ t('删除') }}</button>
                                </span>
                            </div>
                            <p v-if="editingDocID !== doc.id" class="mt-1 line-clamp-3 whitespace-pre-wrap text-zinc-600">{{ doc.content }}</p>
                            <form v-else class="mt-2 space-y-2" @submit.prevent="updateDoc">
                                <input v-model="editDocTitle" class="w-full rounded border border-zinc-300 px-2 py-1.5 text-xs" />
                                <textarea v-model="editDocContent" rows="4" class="w-full rounded border border-zinc-300 px-2 py-1.5 text-xs"></textarea>
                                <div class="flex items-center gap-3">
                                    <button type="submit" :disabled="docBusy" class="rounded bg-zinc-900 px-2.5 py-1 text-xs text-white disabled:opacity-50">{{ t('保存') }}</button>
                                    <button type="button" class="text-[11px] text-zinc-500 underline" @click="editingDocID = ''">{{ t('取消') }}</button>
                                </div>
                            </form>
                        </li>
                    </ul>
                    <p v-else class="mt-3 text-xs text-zinc-500">{{ t('暂无资料。把项目背景、规范贴进来，后续任务可作上下文引用。') }}</p>

                    <form class="mt-4 space-y-2 border-t border-zinc-100 pt-4" @submit.prevent="saveDocument">
                        <input v-model="docTitle" :placeholder="t('资料标题')" class="w-full rounded border border-zinc-300 px-2 py-1.5 text-xs" />
                        <textarea v-model="docContent" :placeholder="t('内容（Markdown 文本）')" rows="4" class="w-full rounded border border-zinc-300 px-2 py-1.5 text-xs"></textarea>
                        <div class="flex items-center gap-3">
                            <button type="submit" :disabled="docBusy" class="rounded bg-zinc-900 px-3 py-1.5 text-xs text-white disabled:opacity-50">
                                {{ docBusy ? t('保存中…') : t('保存资料') }}
                            </button>
                        </div>
                    </form>
                </section>
            </template>

            <NewMissionWizard :open="wizardOpen" :project-id="project_id" @close="wizardOpen = false" @submitted="wizardOpen = false; init()" />
        </section>
    </AppShell>
</template>
