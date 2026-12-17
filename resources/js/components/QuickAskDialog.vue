<script setup lang="ts">
import { ref } from 'vue';
import { router } from '@inertiajs/vue3';
import { apiFetch } from '@/lib/api';
import { useToast } from '@/composables/useToast';
import { t } from '@/lib/i18n';

defineProps<{ open: boolean }>();
const emit = defineEmits<{ close: [] }>();
const toast = useToast();

const prompt = ref('');
const submitting = ref(false);

async function submit() {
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
        emit('close');
        router.visit(`/missions/${json.data.mission.id}`);
    } finally {
        submitting.value = false;
    }
}
</script>

<template>
    <div v-if="open" class="fixed inset-0 z-[60] flex items-end justify-center sm:items-center">
        <div class="absolute inset-0 bg-zinc-900/40" @click="emit('close')" />
        <div class="relative z-10 w-full max-w-lg overflow-hidden rounded-t-2xl border border-zinc-200 bg-white shadow-lg sm:rounded-xl">
            <div class="flex items-center justify-between border-b border-zinc-200 px-4 py-3">
                <div>
                    <h2 class="text-sm font-semibold">{{ t('quick_create') }}</h2>
                    <p class="text-[11px] text-zinc-500">{{ t('ask_directly_with_no_setup') }}</p>
                </div>
                <button type="button" class="text-xs text-zinc-500 underline" @click="emit('close')">{{ t('close') }}</button>
            </div>
            <form class="space-y-3 px-4 py-4" @submit.prevent="submit">
                <textarea
                    v-model="prompt"
                    rows="4"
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
        </div>
    </div>
</template>
