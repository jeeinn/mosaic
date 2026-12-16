<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import AppShell from '@/layouts/AppShell.vue';
import { apiFetch } from '@/lib/api';
import { useToast } from '@/composables/useToast';
import { setThemeMode, syncThemeMode, themeMode, type ThemeMode } from '@/composables/useTheme';
import { t } from '@/lib/i18n';
import type { AppPageProps } from '@/lib/types';

const props = defineProps<AppPageProps>();
const toast = useToast();

function normalizeAppearance(value: string | undefined): ThemeMode {
    return value === 'light' || value === 'dark' ? value : 'auto';
}

const appearance = ref<ThemeMode>(normalizeAppearance(props.appearance));
const appearanceOptions = computed<{ value: ThemeMode; label: string }[]>(() => [
    { value: 'auto', label: t('appearance_system') },
    { value: 'light', label: t('appearance_light') },
    { value: 'dark', label: t('appearance_dark') },
]);

watch(
    () => props.appearance,
    (value) => {
        const mode = normalizeAppearance(value);
        appearance.value = mode;
        syncThemeMode(mode);
    },
    { immediate: true },
);

const switchingAppearance = ref(false);

async function saveAppearance(next: ThemeMode) {
    if (next === appearance.value || switchingAppearance.value) return;
    const prev = appearance.value;
    appearance.value = next;
    setThemeMode(next);
    switchingAppearance.value = true;
    const json = await apiFetch('/api/v1/auth/me/preferences', {
        method: 'PATCH',
        body: JSON.stringify({ appearance: next }),
    });
    switchingAppearance.value = false;
    if (json.code === 0) return;
    appearance.value = prev;
    setThemeMode(prev);
    toast.error(json.message || t('failed_to_save_appearance'));
}

const switchingTimezone = ref(false);
const timezoneInput = ref(props.timezone || 'UTC');
const timezoneOptions = [
    'UTC',
    'Asia/Shanghai',
    'Asia/Hong_Kong',
    'Asia/Tokyo',
    'Asia/Singapore',
    'Europe/London',
    'Europe/Berlin',
    'America/New_York',
    'America/Chicago',
    'America/Los_Angeles',
    'Australia/Sydney',
];

watch(
    () => props.timezone,
    (tz) => {
        timezoneInput.value = tz || 'UTC';
    },
);

async function saveTimezone() {
    const next = timezoneInput.value.trim() || 'UTC';
    if (next === props.timezone || switchingTimezone.value) return;
    switchingTimezone.value = true;
    const json = await apiFetch('/api/v1/auth/me/preferences', {
        method: 'PATCH',
        body: JSON.stringify({ timezone: next }),
    });
    if (json.code === 0) {
        window.location.reload();
        return;
    }
    toast.error(json.message || t('failed_to_save_timezone'));
    switchingTimezone.value = false;
}
</script>

<template>
    <AppShell v-bind="props" :title="t('preferences')">
        <section class="mx-auto max-w-3xl space-y-5">
            <header>
                <h1 class="text-base font-semibold">{{ t('preferences') }}</h1>
                <p class="mt-1 text-xs text-zinc-500">{{ t('preferences_page_hint') }}</p>
            </header>

            <section class="rounded-xl border border-zinc-200 bg-white p-5 shadow-xs">
                <h2 class="text-sm font-semibold">{{ t('timezone') }}</h2>
                <p class="mt-1 text-[11px] text-zinc-500">{{ t('timezone_hint') }}</p>
                <div class="mt-3 flex flex-wrap items-center gap-2">
                    <input
                        v-model="timezoneInput"
                        list="preferences-timezone-options"
                        class="w-64 rounded border border-zinc-300 px-3 py-1.5 text-xs"
                        placeholder="UTC"
                    />
                    <datalist id="preferences-timezone-options">
                        <option v-for="tz in timezoneOptions" :key="tz" :value="tz" />
                    </datalist>
                    <button
                        type="button"
                        class="rounded bg-zinc-900 px-3 py-1.5 text-xs font-medium text-white disabled:opacity-50"
                        :disabled="!!switchingTimezone || timezoneInput.trim() === props.timezone"
                        @click="saveTimezone"
                    >
                        {{ switchingTimezone ? t('saving') : t('save') }}
                    </button>
                </div>
            </section>

            <section class="rounded-xl border border-zinc-200 bg-white p-5 shadow-xs">
                <h2 class="text-sm font-semibold">{{ t('appearance') }}</h2>
                <div class="mt-3 flex flex-wrap gap-2">
                    <button
                        v-for="opt in appearanceOptions"
                        :key="opt.value"
                        type="button"
                        :disabled="switchingAppearance"
                        class="rounded-md px-3 py-1.5 text-xs font-medium disabled:opacity-50"
                        :class="appearance === opt.value ? 'bg-zinc-900 text-white' : 'bg-white text-zinc-600 ring-1 ring-zinc-200'"
                        :aria-pressed="appearance === opt.value"
                        @click="saveAppearance(opt.value)"
                    >
                        {{ opt.label }}
                    </button>
                </div>
                <p class="mt-3 text-xs text-zinc-500">{{ t('appearance_hint') }}</p>
            </section>
        </section>
    </AppShell>
</template>