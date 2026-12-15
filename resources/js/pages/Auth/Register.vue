<script setup lang="ts">
import { ref } from 'vue';
import { locale, setLocale, t } from '@/lib/i18n';

const name = ref('');
const email = ref('');
const password = ref('');
const errorMsg = ref('');
const loading = ref(false);

function onLocaleChange(value: string) {
    setLocale(value === 'en-US' ? 'en-US' : 'zh-CN');
}

async function submit() {
    errorMsg.value = '';
    loading.value = true;
    try {
        const res = await fetch('/api/v1/auth/register', {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ name: name.value, email: email.value, password: password.value, locale: locale.value }),
        });
        const json = (await res.json()) as { code: number; message: string };
        if (json.code !== 0) {
            errorMsg.value = json.message || t('注册失败');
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
            <h1 class="text-xl font-semibold text-zinc-900">{{ t('注册 Mosaic') }}</h1>
            <p class="mt-1 text-xs text-zinc-500">{{ t('首次登录会自动为你准备好组织、工作区、示例项目与智能体，无需任何配置') }}</p>

            <form class="mt-6 space-y-4" @submit.prevent="submit">
                <div>
                    <label class="block text-xs font-medium text-zinc-700">{{ t('语言') }}</label>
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
                    <label class="block text-xs font-medium text-zinc-700">{{ t('昵称') }}</label>
                    <input
                        v-model="name"
                        type="text"
                        required
                        class="mt-1 w-full rounded-md border border-zinc-300 px-3 py-2 text-sm"
                    />
                </div>
                <div>
                    <label class="block text-xs font-medium text-zinc-700">{{ t('邮箱') }}</label>
                    <input
                        v-model="email"
                        type="email"
                        required
                        class="mt-1 w-full rounded-md border border-zinc-300 px-3 py-2 text-sm"
                    />
                </div>
                <div>
                    <label class="block text-xs font-medium text-zinc-700">{{ t('密码（至少 8 位）') }}</label>
                    <input
                        v-model="password"
                        type="password"
                        minlength="8"
                        required
                        class="mt-1 w-full rounded-md border border-zinc-300 px-3 py-2 text-sm"
                    />
                </div>
                <p v-if="errorMsg" class="text-xs text-red-600">{{ errorMsg }}</p>
                <button
                    type="submit"
                    :disabled="loading"
                    class="w-full rounded-md bg-zinc-900 px-4 py-2 text-sm font-medium text-white hover:bg-zinc-800 disabled:opacity-50"
                >
                    {{ loading ? t('创建中...') : t('创建账号并进入') }}
                </button>
            </form>

            <p class="mt-4 text-center text-xs text-zinc-500">
                {{ t('已有账号？') }}
                <a href="/login" class="font-medium text-zinc-900 underline">{{ t('直接登录') }}</a>
            </p>
        </section>
    </main>
</template>
