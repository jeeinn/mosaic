<script setup lang="ts">
import { ref } from 'vue';
import AppShell from '@/layouts/AppShell.vue';
import { apiFetch } from '@/lib/api';
import { formatDateTime, t } from '@/lib/i18n';
import type { AppPageProps, AuditRow, QuotaRow } from '@/lib/types';

const props = defineProps<AppPageProps>();

const logs = ref<AuditRow[]>([]);
const quota = ref<QuotaRow | null>(null);
const nextCursor = ref('');
const hasMore = ref(false);
const loading = ref(false);
const error = ref('');

function formatTime(value?: string): string {
    if (!value) return '';
    return formatDateTime(value, { hour12: false });
}

async function load(reset = true) {
    if (loading.value) return;
    loading.value = true;
    if (reset) error.value = '';
    const params = new URLSearchParams({ limit: '50' });
    if (!reset && nextCursor.value) params.set('cursor', nextCursor.value);
    try {
        const audit = await apiFetch<{ items: AuditRow[]; next_cursor?: string; has_more: boolean }>(
            `/api/v1/audit-logs?${params}`,
        );
        if (reset) {
            const q = await apiFetch<QuotaRow>('/api/v1/quotas');
            if (q.code === 0 && q.data) quota.value = q.data;
        }
        if (audit.code !== 0 || !audit.data) {
            if (reset) logs.value = [];
            error.value = audit.message || t('system_logs_empty');
            hasMore.value = false;
            return;
        }
        const items = audit.data.items ?? [];
        logs.value = reset ? items : logs.value.concat(items);
        nextCursor.value = audit.data.next_cursor || '';
        hasMore.value = !!audit.data.has_more;
        error.value = '';
    } finally {
        loading.value = false;
    }
}

function reload() {
    nextCursor.value = '';
    hasMore.value = false;
    void load(true);
}
</script>

<template>
    <AppShell v-bind="props" :title="t('system_logs')" @ready="reload" @context-changed="reload">
        <section class="rounded-xl border border-zinc-200 bg-white p-5 shadow-xs">
            <h2 class="text-sm font-semibold">{{ t('system_logs') }}</h2>
            <p class="mt-1 text-[11px] text-zinc-500">{{ t('system_logs_hint') }}</p>
            <p v-if="quota" class="mt-2 font-mono text-[11px] text-zinc-600">
                {{ t('per_mission_limit') }} {{ quota.max_mission_cost_micro_usd }} {{ t('daily') }} {{ quota.daily_model_calls }}
                {{ t('concurrent') }} {{ quota.max_concurrent_missions }}
            </p>
            <p v-if="error" class="mt-3 text-xs text-red-600">{{ error }}</p>
            <p v-else-if="!loading && logs.length === 0" class="mt-3 text-xs text-zinc-500">{{ t('system_logs_empty') }}</p>
            <ul v-else class="mt-3 space-y-1 text-[11px] text-zinc-600">
                <li v-for="log in logs" :key="log.id" class="rounded bg-zinc-50 px-3 py-1.5">
                    <span v-if="log.created_at" class="text-zinc-400">{{ formatTime(log.created_at) }} · </span>
                    <span class="font-mono text-zinc-800">{{ log.action }}</span>
                    · {{ log.target_type }}
                    <span v-if="log.target_id" class="font-mono"> {{ log.target_id }}</span>
                    · {{ log.result }}
                </li>
            </ul>
            <button
                v-if="hasMore"
                type="button"
                class="mt-3 rounded border border-zinc-300 bg-white px-2.5 py-1 text-xs text-zinc-700 disabled:opacity-50"
                :disabled="loading"
                @click="load(false)"
            >
                {{ t('system_logs_load_more') }}
            </button>
        </section>
    </AppShell>
</template>
