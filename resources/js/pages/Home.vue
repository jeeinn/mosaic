<script setup lang="ts">
import { ref } from 'vue';
import { Link, router } from '@inertiajs/vue3';
import AppShell from '@/layouts/AppShell.vue';
import NewMissionWizard from '@/components/NewMissionWizard.vue';
import { apiFetch } from '@/lib/api';
import { useToast } from '@/composables/useToast';
import type { AppPageProps, MissionListItem } from '@/lib/types';
import { t } from '@/lib/i18n';

const props = defineProps<AppPageProps>();
const toast = useToast();

const prompt = ref('');
const submitting = ref(false);
const wizardOpen = ref(false);
const recent = ref<MissionListItem[]>([]);
const hasRealProvider = ref(true);
const hasMockProvider = ref(false);
const providerStateLoaded = ref(false);

const statusLabel: Record<string, string> = {
    draft: t('draft'),
    ready: t('ready'),
    queued: t('queued'),
    planning: t('planning_2'),
    running: t('running'),
    waiting_approval: t('waiting_approval'),
    paused: t('paused'),
    completed: t('completed'),
    failed: t('failed'),
    cancelled: t('cancelled'),
};

async function loadRecent() {
    if (!props.user) return;
    const json = await apiFetch<{ items: MissionListItem[] }>('/api/v1/missions?limit=5');
    if (json.code === 0 && json.data) recent.value = json.data.items;
}

// Audit U-2: never let Quick Ask silently fall back to the Mock model — say it out loud and link to Settings.
async function loadProviderState() {
    if (!props.user) return;
    const json = await apiFetch<{ items: { provider_type: string }[] }>('/api/v1/model-providers');
    if (json.code === 0 && json.data) {
        hasRealProvider.value = json.data.items.some((p) => p.provider_type !== 'mock');
        hasMockProvider.value = json.data.items.some((p) => p.provider_type === 'mock');
    }
    providerStateLoaded.value = true;
}

async function submitQuickAsk() {
    if (!prompt.value.trim()) return;
    submitting.value = true;
    try {
        const json = await apiFetch<{ mission: { id: string }; mission_run: { id: string } }>('/api/v1/quick-ask', {
            method: 'POST',
            body: JSON.stringify({ prompt: prompt.value, entry_source: 'quick_ask' }),
        });
        if (json.code !== 0 || !json.data) {
            toast.error(json.message || t('submit_failed'));
            return;
        }
        prompt.value = '';
        router.visit(`/missions/${json.data.mission.id}`);
    } finally {
        submitting.value = false;
    }
}
</script>

<template>
    <AppShell v-bind="props" :title="t('home')" @ready="loadRecent(); loadProviderState()" @context-changed="loadRecent(); loadProviderState()">
        <section v-if="user && recent.length === 0" class="mb-4 rounded-xl border border-zinc-200 bg-white p-5">
            <h3 class="text-sm font-medium text-zinc-900">{{ t('produce_your_first_verifiable_result_in_three_steps') }}</h3>
            <ol class="mt-3 grid gap-3 text-xs text-zinc-600 sm:grid-cols-3">
                <li class="rounded-lg border border-zinc-200 bg-zinc-50 px-3 py-2.5">
                    <span class="font-mono text-[11px] text-zinc-400">01</span>
                    <p class="mt-1 font-medium text-zinc-800">{{ t('describe_the_goal') }}</p>
                    <p class="mt-1 leading-5">{{ t('describe_the_problem_above_or_click_new_mission_to_use_the_wizard') }}</p>
                </li>
                <li class="rounded-lg border border-zinc-200 bg-zinc-50 px-3 py-2.5">
                    <span class="font-mono text-[11px] text-zinc-400">02</span>
                    <p class="mt-1 font-medium text-zinc-800">{{ t('automatic_execution') }}</p>
                    <p class="mt-1 leading-5">{{ t('the_system_runs_the_workflow_automatically_and_pauses_at_waiting_approval_when_your_confirmation_is_needed') }}</p>
                </li>
                <li class="rounded-lg border border-zinc-200 bg-zinc-50 px-3 py-2.5">
                    <span class="font-mono text-[11px] text-zinc-400">03</span>
                    <p class="mt-1 font-medium text-zinc-800">{{ t('download_and_verify') }}</p>
                    <p class="mt-1 leading-5">{{ t('home_step_verify_help') }}</p>
                </li>
            </ol>
        </section>

        <section class="rounded-xl border border-zinc-200 bg-white p-5 shadow-xs sm:p-6">
            <div class="flex flex-wrap items-start justify-between gap-3">
                <div>
                    <h2 class="text-sm font-medium text-zinc-900">{{ t('quick_ask') }}</h2>
                    <p class="mt-1 text-xs text-zinc-500">{{ t('ask_directly_with_no_setup') }}</p>
                </div>
                <button
                    v-if="user"
                    type="button"
                    class="rounded-md border border-zinc-300 px-3 py-1.5 text-xs font-medium hover:bg-zinc-50"
                    @click="wizardOpen = true"
                >
                    {{ t('new_mission_2') }}
                </button>
            </div>

            <div
                v-if="user && providerStateLoaded && !hasRealProvider"
                class="mt-3 flex flex-wrap items-center gap-x-2 gap-y-1 rounded-lg border border-amber-300 bg-amber-50 px-3 py-2 text-xs text-amber-900"
            >
                <template v-if="hasMockProvider">
                    <span>{{ t('mock_provider_only_banner') }}</span>
                    <Link href="/settings" class="font-medium underline">{{ t('connect_real_model') }}</Link>
                </template>
                <template v-else>
                    <span>{{ t('no_real_model_is_connected_answers_will_be_generated_by') }}<strong>{{ t('built_in_test_model') }}</strong>{{ t('generated_for_trying_out_the_flow_only') }}</span>
                    <Link href="/settings" class="font-medium underline">{{ t('connect_a_model_in_settings') }}</Link>
                </template>
            </div>

            <form v-if="user" class="mt-4 space-y-3" @submit.prevent="submitQuickAsk">
                <textarea
                    v-model="prompt"
                    rows="3"
                    :placeholder="t('enter_a_question_or_instruction')"
                    class="w-full rounded-lg border border-zinc-300 px-3 py-2 text-sm focus:border-zinc-900 focus:outline-none"
                />
                <div class="flex flex-wrap items-center justify-between gap-2">
                    <span class="text-xs text-zinc-400">{{ t('results_are_saved_to_the_mission_and_can_be_viewed_on_the_missions_page') }}</span>
                    <button
                        type="submit"
                        :disabled="submitting || !prompt.trim()"
                        class="rounded-md bg-zinc-900 px-4 py-2 text-sm font-medium text-white disabled:opacity-50"
                    >
                        {{ submitting ? t('running_2') : t('run_now') }}
                    </button>
                </div>
            </form>
            <div v-else class="mt-4 rounded-lg bg-zinc-50 p-4 text-xs text-zinc-600">
                {{ t('please') }}
                <a href="/register" class="font-medium underline">{{ t('register') }}</a>
                {{ t('or') }}
                <a href="/login" class="font-medium underline">{{ t('log_in') }}</a>
                {{ t('auth_register_autoprovision_suffix') }}
            </div>
        </section>

        <section v-if="user" class="mt-5">
            <div class="mb-2 flex items-center justify-between">
                <h2 class="text-xs font-medium tracking-wide text-zinc-500 uppercase">{{ t('recent_missions') }}</h2>
                <Link href="/missions" class="text-xs text-zinc-600 underline">{{ t('view_all') }}</Link>
            </div>
            <ul v-if="recent.length" class="divide-y divide-zinc-100 rounded-xl border border-zinc-200 bg-white">
                <li v-for="m in recent" :key="m.id">
                    <Link
                        :href="`/missions/${m.id}`"
                        class="flex items-center justify-between gap-3 px-4 py-3 text-sm hover:bg-zinc-50"
                    >
                        <span class="min-w-0 truncate font-medium">{{ m.title }}</span>
                        <span class="shrink-0 text-[11px] text-zinc-500">
                            {{ statusLabel[m.latest_run_status || m.status] || m.latest_run_status || m.status }}
                        </span>
                    </Link>
                </li>
            </ul>
            <p
                v-else
                class="rounded-xl border border-dashed border-zinc-200 bg-white px-4 py-6 text-center text-xs text-zinc-400"
            >
                {{ t('no_missions_yet_start_with_quick_ask_or_new_mission') }}
            </p>
        </section>

        <NewMissionWizard :open="wizardOpen" @close="wizardOpen = false" />
    </AppShell>
</template>
