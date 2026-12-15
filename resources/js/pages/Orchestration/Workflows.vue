<script setup lang="ts">
import { ref } from 'vue';
import { router } from '@inertiajs/vue3';
import AppShell from '@/layouts/AppShell.vue';
import ConfirmDialog from '@/components/ConfirmDialog.vue';
import { apiFetch } from '@/lib/api';
import { useToast } from '@/composables/useToast';
import type { AppPageProps, WorkflowRow } from '@/lib/types';
import { t } from '@/lib/i18n';

const props = defineProps<AppPageProps>();
const toast = useToast();

const workflows = ref<WorkflowRow[]>([]);
const archiveTargetID = ref('');

async function load() {
    const wf = await apiFetch<{ items: WorkflowRow[] }>('/api/v1/workflows');
    if (wf.code === 0 && wf.data) workflows.value = wf.data.items;
}

function requestArchive(workflowID: string) {
    archiveTargetID.value = workflowID;
}

async function confirmArchive() {
    const workflowID = archiveTargetID.value;
    archiveTargetID.value = '';
    if (!workflowID) return;
    const json = await apiFetch(`/api/v1/workflows/${workflowID}/archive`, { method: 'POST' });
    if (json.code === 0) toast.success(t('已归档'));
    else toast.error(json.message || t('归档失败'));
    if (json.code === 0) await load();
}
</script>

<template>
    <AppShell v-bind="props" :title="t('编排 · 工作流')" @ready="load" @context-changed="load">
        <p class="mb-4 text-xs text-zinc-500">
            {{ t('用有序阶段列表配置工作流。创建与发版均为独立页；不做可视化拖拽编辑器。') }}
        </p>

        <div class="mb-3 flex items-center justify-between gap-2">
            <h2 class="text-sm font-medium text-zinc-800">{{ t('已有工作流') }}</h2>
            <button
                type="button"
                class="rounded bg-zinc-900 px-3 py-1.5 text-xs text-white"
                @click="router.visit('/orchestration/workflows/new')"
            >
                {{ t('添加') }}
            </button>
        </div>

        <ul class="space-y-2">
            <li v-for="wf in workflows" :key="wf.id" class="rounded-xl border border-zinc-200 bg-white px-4 py-3 text-xs">
                <div class="flex flex-wrap items-center justify-between gap-2">
                    <div>
                        <span class="font-medium">{{ wf.name }}</span>
                        <span class="ml-2 text-zinc-500">{{ wf.description }}</span>
                    </div>
                    <div class="flex gap-2">
                        <button type="button" class="underline" @click="router.visit(`/orchestration/workflows/${wf.id}`)">{{ t('发版') }}</button>
                        <button type="button" class="text-zinc-500 underline" @click="requestArchive(wf.id)">{{ t('归档') }}</button>
                    </div>
                </div>
            </li>
        </ul>
        <p v-if="workflows.length === 0" class="text-xs text-zinc-500">{{ t('暂无工作流。点击「添加」配置阶段。') }}</p>

        <ConfirmDialog
            :open="!!archiveTargetID"
            :title="t('归档工作流')"
            :message="t('确认归档该工作流？归档后向导与列表将不再显示，历史版本仍保留。')"
            :confirm-label="t('归档')"
            danger
            @cancel="archiveTargetID = ''"
            @confirm="confirmArchive"
        />
    </AppShell>
</template>
