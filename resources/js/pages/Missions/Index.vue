<script setup lang="ts">
import { ref } from 'vue';
import { Link } from '@inertiajs/vue3';
import AppShell from '@/layouts/AppShell.vue';
import NewMissionWizard from '@/components/NewMissionWizard.vue';
import { apiFetch } from '@/lib/api';
import type { AppPageProps, MissionListItem } from '@/lib/types';

const props = defineProps<AppPageProps>();

const items = ref<MissionListItem[]>([]);
const status = ref('');
const loading = ref(false);
const wizardOpen = ref(false);

async function load() {
    loading.value = true;
    try {
        const qs = status.value ? `?limit=50&status=${encodeURIComponent(status.value)}` : '?limit=50';
        const json = await apiFetch<{ items: MissionListItem[] }>(`/api/v1/missions${qs}`);
        if (json.code === 0 && json.data) items.value = json.data.items;
    } finally {
        loading.value = false;
    }
}
</script>

<template>
    <AppShell v-bind="props" title="任务" @ready="load" @context-changed="load">
        <div class="mb-4 flex flex-wrap items-center justify-between gap-2">
            <div class="flex items-center gap-2">
                <select
                    v-model="status"
                    class="rounded border border-zinc-300 bg-white px-2.5 py-1.5 text-xs"
                    @change="load"
                >
                    <option value="">全部状态</option>
                    <option value="draft">draft</option>
                    <option value="active">active</option>
                    <option value="completed">completed</option>
                    <option value="cancelled">cancelled</option>
                    <option value="failed">failed</option>
                </select>
                <span v-if="loading" class="text-[11px] text-zinc-400">加载中…</span>
            </div>
            <button
                type="button"
                class="rounded-md bg-zinc-900 px-3 py-1.5 text-xs font-medium text-white"
                @click="wizardOpen = true"
            >
                新建任务
            </button>
        </div>

        <ul v-if="items.length" class="divide-y divide-zinc-100 overflow-hidden rounded-xl border border-zinc-200 bg-white">
            <li v-for="m in items" :key="m.id">
                <Link :href="`/missions/${m.id}`" class="block px-4 py-3 hover:bg-zinc-50">
                    <div class="flex items-start justify-between gap-3">
                        <div class="min-w-0">
                            <p class="truncate text-sm font-medium">{{ m.title }}</p>
                            <p class="mt-0.5 line-clamp-2 text-xs text-zinc-500">{{ m.goal }}</p>
                        </div>
                        <div class="shrink-0 text-right font-mono text-[11px] text-zinc-500">
                            <p>{{ m.status }}</p>
                            <p v-if="m.latest_run_status" class="mt-0.5">run: {{ m.latest_run_status }}</p>
                        </div>
                    </div>
                </Link>
            </li>
        </ul>
        <p v-else class="rounded-xl border border-dashed border-zinc-200 bg-white px-4 py-8 text-center text-xs text-zinc-400">
            暂无任务
        </p>

        <NewMissionWizard :open="wizardOpen" @close="wizardOpen = false" />
    </AppShell>
</template>
