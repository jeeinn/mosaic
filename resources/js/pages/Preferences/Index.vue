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

const switchingLocale = ref('');

async function switchLocale(next: string) {
    if (next === props.locale || switchingLocale.value) return;
    switchingLocale.value = next;
    const json = await apiFetch('/api/v1/auth/me/preferences', {
        method: 'PATCH',
        body: JSON.stringify({ locale: next }),
    });
    if (json.code === 0) {
        window.location.reload();
        return;
    }
    toast.error(json.message || t('failed_to_switch_language'));
    switchingLocale.value = '';
}

const switchingTimezone = ref(false);
const timezoneInput = ref(props.timezone || 'UTC');
const timezoneOpen = ref(false);
const timezoneFiltering = ref(false);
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

const filteredTimezones = computed(() => {
    if (!timezoneFiltering.value) return timezoneOptions;
    const query = timezoneInput.value.trim().toLowerCase();
    if (!query) return timezoneOptions;
    return timezoneOptions.filter((tz) => tz.toLowerCase().includes(query));
});

function openTimezoneList() {
    timezoneFiltering.value = false;
    timezoneOpen.value = true;
}

function onTimezoneInput() {
    timezoneFiltering.value = true;
    timezoneOpen.value = true;
}

function pickTimezone(tz: string) {
    timezoneInput.value = tz;
    timezoneOpen.value = false;
    timezoneFiltering.value = false;
}

function closeTimezoneList() {
    window.setTimeout(() => {
        timezoneOpen.value = false;
    }, 120);
}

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
                <h2 class="text-sm font-semibold">{{ t('interface_language') }}</h2>
                <p class="mt-1 text-[11px] text-zinc-500">{{ t('language_account_hint') }}</p>
                <div class="mt-3 flex flex-wrap gap-2">
                    <button
                        v-for="opt in [
                            { value: 'zh-CN', label: '中文' },
                            { value: 'en-US', label: 'English' },
                        ]"
                        :key="opt.value"
                        type="button"
                        :disabled="!!switchingLocale"
                        class="rounded-md px-3 py-1.5 text-xs font-medium disabled:opacity-50"
                        :class="props.locale === opt.value ? 'bg-zinc-900 text-white' : 'bg-white text-zinc-600 ring-1 ring-zinc-200'"
                        :aria-pressed="props.locale === opt.value"
                        @click="switchLocale(opt.value)"
                    >
                        {{ opt.label }}
                    </button>
                    <span v-if="switchingLocale" class="self-center text-xs text-zinc-400">{{ t('switching') }}</span>
                </div>
            </section>

            <section class="relative z-10 rounded-xl border border-zinc-200 bg-white p-5 shadow-xs">
                <h2 class="text-sm font-semibold">{{ t('timezone') }}</h2>
                <p class="mt-1 text-[11px] text-zinc-500">{{ t('timezone_hint') }}</p>
                <div class="mt-3 flex flex-wrap items-start gap-2">
                    <div class="relative w-64">
                        <input
                            v-model="timezoneInput"
                            class="w-full rounded border border-zinc-300 px-3 py-1.5 text-xs"
                            placeholder="UTC"
                            role="combobox"
                            aria-autocomplete="list"
                            :aria-expanded="timezoneOpen"
                            @focus="openTimezoneList"
                            @input="onTimezoneInput"
                            @blur="closeTimezoneList"
                        />
                        <ul
                            v-if="timezoneOpen && filteredTimezones.length"
                            class="absolute left-0 right-0 top-full z-20 mt-1 max-h-48 overflow-auto rounded-md border border-zinc-200 bg-white py-1 shadow-lg"
                            role="listbox"
                        >
                            <li v-for="tz in filteredTimezones" :key="tz">
                                <button
                                    type="button"
                                    class="block w-full px-3 py-1.5 text-left text-xs text-zinc-700 hover:bg-zinc-100"
                                    :class="tz === timezoneInput ? 'bg-zinc-100 font-medium text-zinc-900' : ''"
                                    role="option"
                                    :aria-selected="tz === timezoneInput"
                                    @mousedown.prevent="pickTimezone(tz)"
                                >
                                    {{ tz }}
                                </button>
                            </li>
                        </ul>
                    </div>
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