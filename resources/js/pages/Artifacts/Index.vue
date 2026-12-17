<script setup lang="ts">
import { computed, ref } from 'vue';
import AppShell from '@/layouts/AppShell.vue';
import MarkdownView from '@/components/MarkdownView.vue';
import { splitReceipt } from '@/lib/artifactReceipt';
import { apiFetch } from '@/lib/api';
import { formatDateTime, t } from '@/lib/i18n';
import type { AppPageProps, ArtifactSummary } from '@/lib/types';

const props = defineProps<AppPageProps>();

const items = ref<ArtifactSummary[]>([]);
const loaded = ref(false);
const preview = ref<{ artifact: ArtifactSummary; content: string } | null>(null);
const previewSplit = computed(() => (preview.value ? splitReceipt(preview.value.content || '') : null));

async function load() {
    try {
        const json = await apiFetch<{ items: ArtifactSummary[] }>('/api/v1/artifacts');
        if (json.code === 0 && json.data) items.value = json.data.items;
    } finally {
        loaded.value = true;
    }
}

async function openArtifact(id: string) {
    const json = await apiFetch<{ artifact: ArtifactSummary; content: string }>(`/api/v1/artifacts/${id}`);
    if (json.code === 0 && json.data) preview.value = json.data;
}

function isMarkdown(art: ArtifactSummary): boolean {
    return art.artifact_type === 'markdown' || /\.md$/i.test(art.name);
}

function formatTime(v?: string): string {
    if (!v) return '';
    const d = new Date(v);
    if (Number.isNaN(d.getTime())) return String(v).slice(0, 19);
    return formatDateTime(d);
}
</script>

<template>
    <AppShell v-bind="props" :title="t('artifacts')" @ready="load" @context-changed="load">
        <section class="rounded-xl border border-zinc-200 bg-white p-5 shadow-xs sm:p-6">
            <h2 class="text-sm font-semibold">{{ t('organization_artifacts') }}</h2>
            <p class="mt-1 text-xs text-zinc-500">{{ t('artifacts_are_visible_only_to_this_team_and_carry_content_checksums') }}</p>
            <ul v-if="items.length" class="mt-4 space-y-2">
                <li
                    v-for="art in items"
                    :key="art.id"
                    class="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-zinc-200 bg-zinc-50 px-3 py-2 text-xs"
                >
                    <div class="min-w-0">
                        <div class="flex flex-wrap items-center gap-2">
                            <span class="font-medium">{{ art.name }}</span>
                            <span class="font-mono text-[11px] text-zinc-500">{{ art.content_sha256.slice(0, 16) }}…</span>
                        </div>
                        <p v-if="art.mission_title || art.project_name" class="mt-0.5 truncate text-[11px] text-zinc-400">
                            <span v-if="art.mission_title">{{ t('mission') }}{{ art.mission_title }}</span>
                            <span v-if="art.project_name" class="ml-2">{{ t('project') }}{{ art.project_name }}</span>
                            <span v-if="art.created_at" class="ml-2">{{ formatTime(art.created_at) }}</span>
                        </p>
                    </div>
                    <div class="flex gap-2">
                        <button
                            type="button"
                            class="rounded border border-zinc-300 bg-white px-2.5 py-1"
                            @click="openArtifact(art.id)"
                        >
                            {{ t('preview') }}
                        </button>
                        <a :href="`/api/v1/artifacts/${art.id}/download`" class="rounded bg-zinc-900 px-2.5 py-1 text-white">
                            {{ t('download') }}
                        </a>
                    </div>
                </li>
            </ul>
            <p v-else-if="!loaded" class="mt-4 text-xs text-zinc-400">{{ t('loading') }}</p>
            <p v-else class="mt-4 text-xs text-zinc-400">{{ t('no_artifacts') }}</p>

            <div v-if="preview && previewSplit" class="mt-4 rounded-lg border border-zinc-200 bg-zinc-50 p-4">
                <div class="mb-2 flex items-center justify-between">
                    <span class="text-xs font-semibold">{{ preview.artifact.name }}</span>
                    <button type="button" class="text-xs text-zinc-500 underline" @click="preview = null">{{ t('close') }}</button>
                </div>
                <MarkdownView v-if="isMarkdown(preview.artifact)" :source="previewSplit.body" max-height="24rem" />
                <pre v-else class="max-h-96 overflow-auto whitespace-pre-wrap break-words text-xs leading-relaxed">{{
                    previewSplit.body
                }}</pre>
                <div
                    v-if="previewSplit.receipts.length"
                    class="mt-3 rounded-lg border border-zinc-300 bg-zinc-100 p-3 text-[11px] text-zinc-700"
                >
                    <p class="font-medium text-zinc-800">{{ t('delivery_receipt') }}</p>
                    <ul class="mt-1.5 space-y-1.5">
                        <li
                            v-for="(item, idx) in previewSplit.receipts"
                            :key="idx"
                            class="rounded border border-zinc-200 bg-white/70 px-2.5 py-1.5 font-mono text-[10px] text-zinc-600"
                        >
                            <template v-if="item.fields.length">
                                <span v-for="field in item.fields" :key="field.key" class="mr-3 inline-block break-all">
                                    <span class="text-zinc-400">{{ field.key }}:</span> {{ field.value }}
                                </span>
                            </template>
                            <span v-else class="break-all">{{ item.raw }}</span>
                        </li>
                    </ul>
                </div>
            </div>
        </section>
    </AppShell>
</template>
