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
const loaded = ref(false);
const archiveTargetID = ref('');

async function load() {
    try {
        const wf = await apiFetch<{ items: WorkflowRow[] }>('/api/v1/workflows');
        if (wf.code === 0 && wf.data) workflows.value = wf.data.items;
    } finally {
        loaded.value = true;
    }
}

function requestArchive(workflowID: string) {
    archiveTargetID.value = workflowID;
}

async function confirmArchive() {
    const workflowID = archiveTargetID.value;
    archiveTargetID.value = '';
    if (!workflowID) return;
    const json = await apiFetch(`/api/v1/workflows/${workflowID}/archive`, { method: 'POST' });
    if (json.code === 0) toast.success(t('archived'));
    else toast.error(json.message || t('archive_failed'));
    if (json.code === 0) await load();
}
</script>

<template>
    <AppShell v-bind="props" :title="t('orchestration_workflows')" @ready="load" @context-changed="load">
        <p class="mb-4 text-xs text-zinc-500">
            {{ t('workflows_create_help') }}
        </p>

        <div class="mb-3 flex items-center justify-between gap-2">
            <h2 class="text-sm font-medium text-zinc-800">{{ t('existing_workflows') }}</h2>
            <button
                type="button"
                class="rounded bg-zinc-900 px-3 py-1.5 text-xs text-white"
                @click="router.visit('/orchestration/workflows/new')"
            >
                {{ t('add') }}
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
                        <button type="button" class="underline" @click="router.visit(`/orchestration/workflows/${wf.id}`)">{{ t('publish') }}</button>
                        <button type="button" class="text-zinc-500 underline" @click="requestArchive(wf.id)">{{ t('archive') }}</button>
                    </div>
                </div>
            </li>
        </ul>
        <p v-if="!loaded" class="text-xs text-zinc-500">{{ t('loading') }}</p>
        <p v-else-if="workflows.length === 0" class="text-xs text-zinc-500">{{ t('no_workflows_yet_click_add_to_configure_stages') }}</p>

        <ConfirmDialog
            :open="!!archiveTargetID"
            :title="t('archive_workflow')"
            :message="t('workflows_archive_confirm')"
            :confirm-label="t('archive')"
            danger
            @cancel="archiveTargetID = ''"
            @confirm="confirmArchive"
        />
    </AppShell>
</template>
