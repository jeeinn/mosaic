<script setup lang="ts">
import { computed, ref } from 'vue';
import { router } from '@inertiajs/vue3';
import AppShell from '@/layouts/AppShell.vue';
import NewMissionWizard from '@/components/NewMissionWizard.vue';
import { apiFetch } from '@/lib/api';
import { kindText } from '@/lib/labels';
import { formatDateTime } from '@/lib/i18n';
import type { AppPageProps, MissionListItem } from '@/lib/types';
import { t } from '@/lib/i18n';

const props = defineProps<AppPageProps>();

const items = ref<MissionListItem[]>([]);
const total = ref(0);
const page = ref(1);
const pageSize = ref(20);
const status = ref('');
const query = ref('');
const queryInput = ref('');
const loading = ref(false);
const wizardOpen = ref(false);
const executingID = ref('');
const actionMsg = ref('');

const totalPages = computed(() => Math.max(1, Math.ceil(total.value / pageSize.value)));
const rangeLabel = computed(() => {
    if (total.value === 0) return t('0 条');
    const from = (page.value - 1) * pageSize.value + 1;
    const to = Math.min(page.value * pageSize.value, total.value);
    return `${from}-${to} / ${total.value}`;
});

async function load() {
    loading.value = true;
    actionMsg.value = '';
    try {
        const params = new URLSearchParams({
            page: String(page.value),
            page_size: String(pageSize.value),
        });
        if (status.value) params.set('status', status.value);
        if (query.value.trim()) params.set('q', query.value.trim());
        const json = await apiFetch<{
            items: MissionListItem[];
            total: number;
            page: number;
            page_size: number;
        }>(`/api/v1/missions?${params}`);
        if (json.code === 0 && json.data) {
            items.value = json.data.items || [];
            total.value = json.data.total || 0;
            page.value = json.data.page || page.value;
            pageSize.value = json.data.page_size || pageSize.value;
        }
    } finally {
        loading.value = false;
    }
}

function applySearch() {
    query.value = queryInput.value.trim();
    page.value = 1;
    void load();
}

function onStatusChange() {
    page.value = 1;
    void load();
}

function goPage(p: number) {
    if (p < 1 || p > totalPages.value || p === page.value) return;
    page.value = p;
    void load();
}

function formatTime(v?: string | unknown): string {
    if (!v || typeof v !== 'string') return '—';
    const d = new Date(v);
    if (Number.isNaN(d.getTime())) return String(v).slice(0, 19);
    return formatDateTime(d);
}

function runStatus(m: MissionListItem): string {
    return m.latest_run_status || m.status || '—';
}

// Audit U-11: one readable progress column instead of two machine-status columns.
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

function statusText(m: MissionListItem): string {
    const raw = runStatus(m);
    return statusLabel[raw] || raw;
}

function statusClass(m: MissionListItem): string {
    const raw = runStatus(m);
    if (raw === 'waiting_approval') return 'bg-amber-100 text-amber-800';
    if (raw === 'failed' || raw === 'cancelled') return 'bg-red-50 text-red-700';
    if (raw === 'completed') return 'bg-emerald-50 text-emerald-700';
    return 'bg-zinc-100 text-zinc-600';
}

async function executeMission(m: MissionListItem) {
    if (!m.can_execute || executingID.value) return;
    executingID.value = m.id;
    actionMsg.value = '';
    try {
        const json = await apiFetch<{ mission?: { id: string }; mission_run?: { id: string } }>(
            `/api/v1/missions/${m.id}/execute`,
            { method: 'POST' },
        );
        if (json.code !== 0) {
            actionMsg.value = json.message || t('执行失败');
            return;
        }
        router.visit(`/missions/${m.id}`);
    } finally {
        executingID.value = '';
    }
}

function openDetail(m: MissionListItem) {
    router.visit(`/missions/${m.id}`);
}
</script>

<template>
    <AppShell v-bind="props" :title="t('任务')" @ready="load" @context-changed="load">
        <div class="mb-3 flex flex-wrap items-center justify-between gap-2">
            <form class="flex flex-wrap items-center gap-2" @submit.prevent="applySearch">
                <input
                    v-model="queryInput"
                    type="search"
                    :placeholder="t('搜索标题 / 目标…')"
                    class="w-52 rounded border border-zinc-300 bg-white px-2.5 py-1.5 text-xs"
                />
                <select
                    v-model="status"
                    class="rounded border border-zinc-300 bg-white px-2.5 py-1.5 text-xs"
                    @change="onStatusChange"
                >
                    <option value="">{{ t('全部状态') }}</option>
                    <option value="draft">{{ t('草稿') }}</option>
                    <option value="ready">{{ t('待执行') }}</option>
                    <option value="running">{{ t('执行中') }}</option>
                    <option value="waiting_approval">{{ t('等待审批') }}</option>
                    <option value="completed">{{ t('已完成') }}</option>
                    <option value="cancelled">{{ t('已取消') }}</option>
                    <option value="failed">{{ t('失败') }}</option>
                </select>
                <button type="submit" class="rounded border border-zinc-300 bg-white px-2.5 py-1.5 text-xs">{{ t('搜索') }}</button>
                <span v-if="loading" class="text-[11px] text-zinc-400">{{ t('加载中…') }}</span>
                <span v-if="actionMsg" class="text-[11px] text-red-600">{{ actionMsg }}</span>
            </form>
            <button
                type="button"
                class="rounded-md bg-zinc-900 px-3 py-1.5 text-xs font-medium text-white"
                @click="wizardOpen = true"
            >
                {{ t('新建任务') }}
            </button>
        </div>

        <div class="overflow-hidden rounded-xl border border-zinc-200 bg-white">
            <div class="overflow-x-auto">
                <table class="min-w-full text-left text-xs">
                    <thead class="border-b border-zinc-200 bg-zinc-50 text-[11px] font-medium text-zinc-600">
                        <tr>
                            <th class="px-3 py-2">{{ t('标题') }}</th>
                            <th class="px-3 py-2">{{ t('项目') }}</th>
                            <th class="px-3 py-2">{{ t('工作流') }}</th>
                            <th class="px-3 py-2">{{ t('进度') }}</th>
                            <th class="px-3 py-2">{{ t('更新时间') }}</th>
                            <th class="px-3 py-2 text-right">{{ t('操作') }}</th>
                        </tr>
                    </thead>
                    <tbody class="divide-y divide-zinc-100">
                        <tr v-for="m in items" :key="m.id" class="hover:bg-zinc-50/80">
                            <td class="max-w-[220px] px-3 py-2">
                                <p class="truncate font-medium text-zinc-900" :title="m.title">{{ m.title }}</p>
                                <p
                                    v-if="m.goal && m.goal !== m.title"
                                    class="mt-0.5 truncate text-[11px] text-zinc-500"
                                    :title="m.goal"
                                >
                                    {{ m.goal }}
                                </p>
                            </td>
                            <td class="whitespace-nowrap px-3 py-2 text-zinc-700">
                                {{ m.project_name || '—' }}
                                <span v-if="m.project_kind" class="text-zinc-400">（{{ kindText(m.project_kind) }}）</span>
                            </td>
                            <td class="max-w-[140px] truncate px-3 py-2 text-zinc-700" :title="m.workflow_name">
                                {{ m.workflow_name || '—' }}
                            </td>
                            <td class="whitespace-nowrap px-3 py-2">
                                <span class="rounded px-2 py-0.5 text-[11px]" :class="statusClass(m)">{{ statusText(m) }}</span>
                            </td>
                            <td class="whitespace-nowrap px-3 py-2 text-[11px] text-zinc-500">{{ formatTime(m.updated_at) }}</td>
                            <td class="whitespace-nowrap px-3 py-2 text-right">
                                <button
                                    v-if="m.can_execute"
                                    type="button"
                                    class="mr-2 rounded bg-zinc-900 px-2 py-1 text-[11px] text-white disabled:opacity-50"
                                    :disabled="executingID === m.id"
                                    @click="executeMission(m)"
                                >
                                    {{ executingID === m.id ? t('启动中…') : t('执行') }}
                                </button>
                                <button
                                    type="button"
                                    class="rounded border border-zinc-300 px-2 py-1 text-[11px] text-zinc-700"
                                    @click="openDetail(m)"
                                >
                                    {{ t('详情') }}
                                </button>
                            </td>
                        </tr>
                        <tr v-if="!loading && items.length === 0">
                            <td colspan="7" class="px-3 py-10 text-center text-zinc-400">{{ t('暂无任务') }}</td>
                        </tr>
                    </tbody>
                </table>
            </div>

            <div class="flex flex-wrap items-center justify-between gap-2 border-t border-zinc-200 px-3 py-2 text-[11px] text-zinc-600">
                <span>{{ rangeLabel }}</span>
                <div class="flex items-center gap-1">
                    <button
                        type="button"
                        class="rounded border border-zinc-300 px-2 py-1 disabled:opacity-40"
                        :disabled="page <= 1 || loading"
                        @click="goPage(page - 1)"
                    >
                        {{ t('上一页') }}
                    </button>
                    <span class="px-1 font-mono">{{ page }} / {{ totalPages }}</span>
                    <button
                        type="button"
                        class="rounded border border-zinc-300 px-2 py-1 disabled:opacity-40"
                        :disabled="page >= totalPages || loading"
                        @click="goPage(page + 1)"
                    >
                        {{ t('下一页') }}
                    </button>
                    <select
                        v-model.number="pageSize"
                        class="ml-2 rounded border border-zinc-300 px-1.5 py-1"
                        @change="page = 1; load()"
                    >
                        <option :value="10">{{ t('10 / 页') }}</option>
                        <option :value="20">{{ t('20 / 页') }}</option>
                        <option :value="50">{{ t('50 / 页') }}</option>
                    </select>
                </div>
            </div>
        </div>

        <NewMissionWizard :open="wizardOpen" @close="wizardOpen = false" @submitted="load" />
    </AppShell>
</template>
