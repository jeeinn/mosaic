<script setup lang="ts">
import { computed, ref } from 'vue';
import { Link } from '@inertiajs/vue3';
import AppShell from '@/layouts/AppShell.vue';
import MissionRunDetail from '@/components/MissionRunDetail.vue';
import { apiFetch } from '@/lib/api';
import type { AppPageProps, MissionListItem } from '@/lib/types';

const props = defineProps<AppPageProps & { mission_id: string }>();

const runId = ref('');
const missionTitle = ref('');
const errorMsg = ref('');

const title = computed(() => missionTitle.value || '任务详情');

async function resolveRun() {
    errorMsg.value = '';
    runId.value = '';
    // Prefer list enrichment for latest run
    const list = await apiFetch<{ items: MissionListItem[] }>('/api/v1/missions?limit=100');
    const hit = list.data?.items.find((m) => m.id === props.mission_id);
    if (hit) {
        missionTitle.value = hit.title;
        if (hit.latest_run_id) {
            runId.value = hit.latest_run_id;
            return;
        }
    }
    // Fallback: treat path param as run id (deep links from older flows)
    const asRun = await apiFetch(`/api/v1/mission-runs/${props.mission_id}`);
    if (asRun.code === 0 && asRun.data) {
        const data = asRun.data as { mission?: { id: string; title: string }; mission_run?: { id: string } };
        missionTitle.value = data.mission?.title || '';
        runId.value = data.mission_run?.id || props.mission_id;
        return;
    }
    errorMsg.value = '未找到该任务或其执行记录';
}
</script>

<template>
    <AppShell v-bind="props" :title="title" @ready="resolveRun" @context-changed="resolveRun">
        <div class="mb-4">
            <Link href="/missions" class="text-xs text-zinc-500 underline">← 返回任务列表</Link>
        </div>
        <p v-if="errorMsg" class="text-xs text-red-600">{{ errorMsg }}</p>
        <MissionRunDetail v-if="runId" :run-id="runId" />
    </AppShell>
</template>
