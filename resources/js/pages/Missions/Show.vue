<script setup lang="ts">
import { computed, ref } from 'vue';
import { Link, router } from '@inertiajs/vue3';
import AppShell from '@/layouts/AppShell.vue';
import MissionRunDetail from '@/components/MissionRunDetail.vue';
import NewMissionWizard from '@/components/NewMissionWizard.vue';
import { apiFetch } from '@/lib/api';
import type { AppPageProps, MissionListItem } from '@/lib/types';

const props = defineProps<AppPageProps & { mission_id: string }>();

const runId = ref('');
const mission = ref<MissionListItem | null>(null);
const errorMsg = ref('');
const executing = ref(false);
const liveStatus = ref('');
const continueOpen = ref(false);
const sourceTitle = ref('');

const title = computed(() => mission.value?.title || '任务详情');
const headerStatus = computed(() => liveStatus.value || mission.value?.latest_run_status || mission.value?.status || '');
const statusLabel: Record<string, string> = {
    draft: '草稿',
    ready: '待执行',
    queued: '排队中',
    planning: '规划中',
    running: '执行中',
    waiting_approval: '等待审批',
    paused: '已暂停',
    completed: '已完成',
    failed: '失败',
    cancelled: '已取消',
}

async function resolveRun() {
    errorMsg.value = '';
    runId.value = '';
    mission.value = null;
    const list = await apiFetch<{ items: MissionListItem[] }>('/api/v1/missions?limit=100');
    const hit = list.data?.items.find((m) => m.id === props.mission_id);
    if (hit) {
        mission.value = hit;
        if (hit.latest_run_id) {
            runId.value = hit.latest_run_id;
        }
        const ctx = await apiFetch<{ derived_from?: { source_title?: string } }>(`/api/v1/missions/${hit.id}/context`);
        sourceTitle.value = ctx.data?.derived_from?.source_title || '';
        return;
    }
    const asRun = await apiFetch(`/api/v1/mission-runs/${props.mission_id}`);
    if (asRun.code === 0 && asRun.data) {
        const data = asRun.data as { mission?: { id: string; title: string }; mission_run?: { id: string } };
        mission.value = {
            id: data.mission?.id || props.mission_id,
            project_id: '',
            title: data.mission?.title || '',
            goal: '',
            status: '',
        };
        runId.value = data.mission_run?.id || props.mission_id;
        return;
    }
    errorMsg.value = '未找到该任务或其执行记录';
}

async function executeMission() {
    if (!mission.value?.can_execute || executing.value) return;
    executing.value = true;
    errorMsg.value = '';
    try {
        const json = await apiFetch(`/api/v1/missions/${mission.value.id}/execute`, { method: 'POST' });
        if (json.code !== 0) {
            errorMsg.value = json.message || '执行失败';
            return;
        }
        await resolveRun();
        if (runId.value) router.visit(`/missions/${mission.value.id}`);
    } finally {
        executing.value = false;
    }
}
</script>

<template>
    <AppShell v-bind="props" :title="title" @ready="resolveRun" @context-changed="resolveRun">
        <div class="mb-4">
            <Link href="/missions" class="text-xs text-zinc-500 underline">← 返回任务列表</Link>
        </div>

        <div v-if="mission" class="mb-4 rounded-xl border border-zinc-200 bg-white px-4 py-3 text-xs text-zinc-700">
            <p><span class="text-zinc-500">目标：</span>{{ mission.goal || mission.title }}</p>
            <p v-if="mission.project_name" class="mt-1">
                <span class="text-zinc-500">项目：</span>{{ mission.project_name }}
                <span v-if="mission.project_kind" class="text-zinc-400">（{{ mission.project_kind }}）</span>
            </p>
            <p v-if="sourceTitle" class="mt-1"><span class="text-zinc-500">来源任务：</span>{{ sourceTitle }}</p>
            <p v-if="mission.workflow_name" class="mt-1">
                <span class="text-zinc-500">工作流：</span>{{ mission.workflow_name }}
            </p>
            <p class="mt-1 text-xs text-zinc-600">
                状态：<span class="font-medium">{{ statusLabel[headerStatus] || headerStatus }}</span>
                <span class="ml-1 font-mono text-[11px] text-zinc-400">{{ headerStatus }}</span>
            </p>
            <button
                v-if="mission.can_execute"
                type="button"
                class="mt-3 rounded bg-zinc-900 px-3 py-1.5 text-xs text-white disabled:opacity-50"
                :disabled="executing"
                @click="executeMission"
            >
                {{ executing ? '启动中…' : '执行' }}
            </button>
            <button
                v-if="mission.project_id"
                type="button"
                class="mt-3 ml-2 rounded border border-zinc-300 px-3 py-1.5 text-xs"
                @click="continueOpen = true"
            >
                基于此任务继续
            </button>
        </div>
        <NewMissionWizard
            :open="continueOpen"
            :project-id="mission?.project_id"
            :derived-from-mission-id="mission?.id"
            @close="continueOpen = false"
            @submitted="continueOpen = false"
        />

        <p v-if="errorMsg" class="text-xs text-red-600">{{ errorMsg }}</p>
        <MissionRunDetail v-if="runId" :run-id="runId" @status="liveStatus = $event" />
        <p v-else-if="mission && !mission.can_execute" class="text-xs text-zinc-400">暂无执行记录</p>
    </AppShell>
</template>
