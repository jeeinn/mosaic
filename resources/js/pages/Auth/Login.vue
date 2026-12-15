<script setup lang="ts">
import { ref } from 'vue';
import ToastHost from '@/components/ui/ToastHost.vue';
import { useToast } from '@/composables/useToast';
import { t } from '@/lib/i18n';

const toast = useToast();
const email = ref('');
const password = ref('');
const loading = ref(false);

async function submit() {
    loading.value = true;
    try {
        const res = await fetch('/api/v1/auth/login', {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ email: email.value, password: password.value }),
        });
        const json = (await res.json()) as { code: number; message: string };
        if (json.code !== 0) {
            toast.error(json.message || t('login_failed'));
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
            <h1 class="text-xl font-semibold text-zinc-900">{{ t('log_in_to_mosaic') }}</h1>
            <p class="mt-1 text-xs text-zinc-500">{{ t('you_will_enter_your_default_workspace_after_login') }}</p>

            <form class="mt-6 space-y-4" @submit.prevent="submit">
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
                    <label class="block text-xs font-medium text-zinc-700">{{ t('password') }}</label>
                    <input
                        v-model="password"
                        type="password"
                        required
                        class="mt-1 w-full rounded-md border border-zinc-300 px-3 py-2 text-sm"
                    />
                </div>
                <button
                    type="submit"
                    :disabled="loading"
                    class="w-full rounded-md bg-zinc-900 px-4 py-2 text-sm font-medium text-white hover:bg-zinc-800 disabled:opacity-50"
                >
                    {{ loading ? t('logging_in') : t('log_in') }}
                </button>
            </form>

            <p class="mt-4 text-center text-xs text-zinc-500">
                {{ t('don_t_have_an_account') }}
                <a href="/register" class="font-medium text-zinc-900 underline">{{ t('register_now') }}</a>
            </p>
        </section>
        <ToastHost />
    </main>
</template>
