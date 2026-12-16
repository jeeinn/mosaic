<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import ResourceCreateModal from '@/components/ResourceCreateModal.vue';
import { apiFetch } from '@/lib/api';
import { formatDateTime, t } from '@/lib/i18n';
import type { DocumentVersion } from '@/lib/types';

const props = defineProps<{ open: boolean; documentId: string; documentTitle: string }>();
const emit = defineEmits<{ close: [] }>();

const versions = ref<DocumentVersion[]>([]);
const selectedID = ref('');
const loading = ref(false);
const error = ref('');

const selected = computed(() => {
    if (!versions.value.length) return null;
    return versions.value.find((v) => v.id === selectedID.value) || versions.value[0];
});
const currentVersionNumber = computed(() =>
    versions.value.reduce((max, v) => Math.max(max, v.version_number), 0),
);

async function load() {
    versions.value = [];
    selectedID.value = '';
    error.value = '';
    if (!props.documentId) return;
    loading.value = true;
    try {
        const json = await apiFetch<{ items: DocumentVersion[] }>(
            `/api/v1/documents/${encodeURIComponent(props.documentId)}/versions`,
        );
        if (json.code !== 0 || !json.data) {
            throw new Error(json.message || t('failed_to_load_versions'));
        }
        versions.value = json.data.items || [];
        if (versions.value.length) selectedID.value = versions.value[0].id;
    } catch (e) {
        error.value = e instanceof Error ? e.message : t('failed_to_load_versions');
    } finally {
        loading.value = false;
    }
}

watch(
    () => [props.open, props.documentId],
    ([open]) => {
        if (open) void load();
    },
);
</script>

<template>
    <ResourceCreateModal
        :open="open"
        :title="t('version_history')"
        :subtitle="documentTitle"
        @close="emit('close')"
    >
        <div v-if="loading" class="text-xs text-zinc-500">{{ t('loading') }}</div>
        <div v-else-if="error" class="text-xs text-red-600">{{ error }}</div>
        <div v-else-if="versions.length === 0" class="text-xs text-zinc-500">{{ t('no_versions') }}</div>
        <div v-else class="grid grid-cols-1 gap-3 sm:grid-cols-[180px_1fr]">
            <ul class="space-y-1">
                <li v-for="version in versions" :key="version.id">
                    <button
                        type="button"
                        class="w-full rounded-md px-2 py-1.5 text-left text-xs"
                        :class="selected?.id === version.id ? 'bg-zinc-900 text-white' : 'bg-zinc-50 text-zinc-700 hover:bg-zinc-100'"
                        @click="selectedID = version.id"
                    >
                        <span class="flex items-center justify-between gap-2">
                            <span class="font-medium">{{ t('version_number_short', { n: version.version_number }) }}</span>
                            <span v-if="version.version_number === currentVersionNumber" class="text-[10px] opacity-75">
                                {{ t('current_version') }}
                            </span>
                        </span>
                        <span class="mt-0.5 block truncate text-[11px] opacity-80">{{ version.title }}</span>
                        <span class="mt-0.5 block text-[10px] opacity-70">{{ formatDateTime(version.created_at) }}</span>
                    </button>
                </li>
            </ul>
            <div v-if="selected" class="rounded-lg border border-zinc-200 bg-white p-3">
                <p class="text-xs font-medium text-zinc-900">{{ selected.title }}</p>
                <p class="mt-1 text-[11px] text-zinc-500">
                    {{ t('content_sha256') }}: <span class="break-all font-mono">{{ selected.content_sha256 }}</span>
                </p>
                <pre class="mt-2 max-h-72 overflow-auto whitespace-pre-wrap break-words rounded bg-zinc-50 p-2 text-xs text-zinc-700">{{ selected.content }}</pre>
            </div>
        </div>
    </ResourceCreateModal>
</template>
