<script setup lang="ts">
import { ref } from 'vue';
import ToastHost from '@/components/ui/ToastHost.vue';
import { useToast } from '@/composables/useToast';
import { locale, setLocale, t } from '@/lib/i18n';

const toast = useToast();
const name = ref('');
const email = ref('');
const password = ref('');
const loading = ref(false);

function onLocaleChange(value: string) {
    setLocale(value === 'en-US' ? 'en-US' : 'zh-CN');
}

async function submit() {
    loading.value = true;
    try {
        const timezone = Intl.DateTimeFormat().resolvedOptions().timeZone || 'UTC';
        const res = await fetch('/api/v1/auth/register', {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ name: name.value, email: email.value, password: password.value, locale: locale.value, timezone }),
        });
        const json = (await res.json()) as { code: number; message: string };
        if (json.code !== 0) {
            toast.error(json.message || t('registration_failed'));
            return;
        }
        window.location.href = '/';
    } finally {
        loading.value = false;
    }
}
</script>

<template>
    <main class="mx-auto flex min-h-screen max-w-md flex-col justify-center px-6">
        <section class="rounded-xl border border-zinc-200 bg-white p-8 shadow-xs">
            <h1 class="text-xl font-semibold text-zinc-900">{{ t('register_for_mosaic') }}</h1>
            <p class="mt-1 text-xs text-zinc-500">{{ t('auth_register_autoprovision_hint') }}</p>

            <form class="mt-6 space-y-4" @submit.prevent="submit">
                <div>
                    <label class="block text-xs font-medium text-zinc-700">{{ t('language') }}</label>
                    <select
                        :value="locale"
                        class="mt-1 w-full rounded-md border border-zinc-300 px-3 py-2 text-sm"
                        @change="onLocaleChange(($event.target as HTMLSelectElement).value)"
                    >
                        <option value="zh-CN">中文</option>
                        <option value="en-US">English</option>
                    </select>
                </div>
                <div>
                    <label class="block text-xs font-medium text-zinc-700">{{ t('name_2') }}</label>
                    <input
                        v-model="name"
                        type="text"
                        required
                        class="mt-1 w-full rounded-md border border-zinc-300 px-3 py-2 text-sm"
                    />
                </div>
                <div>
                    <label class="block text-xs font-medium text-zinc-700">{{ t('email') }}</label>
                    <input
                        v-model="email"
                        type="email"
                        required
                        class="mt-1 w-full rounded-md border border-zinc-300 px-3 py-2 text-sm"
                    />
                </div>
                <div>
                    <label class="block text-xs font-medium text-zinc-700">{{ t('password_min_8_characters') }}</label>
                    <input
                        v-model="password"
                        type="password"
                        minlength="8"
                        required
                        class="mt-1 w-full rounded-md border border-zinc-300 px-3 py-2 text-sm"
                    />
                </div>
                <button
                    type="submit"
                    :disabled="loading"
                    class="w-full rounded-md bg-zinc-900 px-4 py-2 text-sm font-medium text-white hover:bg-zinc-800 disabled:opacity-50"
                >
                    {{ loading ? t('creating') : t('create_account_and_continue') }}
                </button>
            </form>

            <p class="mt-4 text-center text-xs text-zinc-500">
                {{ t('already_have_an_account') }}
                <a href="/login" class="font-medium text-zinc-900 underline">{{ t('log_in_2') }}</a>
            </p>
        </section>
        <ToastHost />
    </main>
</template>
