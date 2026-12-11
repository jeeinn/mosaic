<script setup lang="ts">
import { onMounted, ref } from 'vue';

interface SystemInfo {
    name: string;
    version: string;
    milestone: string;
    request_id: string;
    timestamp: string;
}

interface UserSummary {
    id: string;
    name: string;
    email: string;
}

interface Organization {
    id: string;
    name: string;
}

const props = defineProps<{
    system: SystemInfo;
    user?: UserSummary;
}>();

const orgs = ref<Organization[]>([]);
const healthStatus = ref<string | null>(null);

async function loadOrgs() {
    if (!props.user) return;
    const res = await fetch('/api/v1/organizations');
    const json = (await res.json()) as { code: number; data?: { items: Organization[] } };
    if (json.code === 0 && json.data) {
        orgs.value = json.data.items;
    }
}

async function logout() {
    await fetch('/api/v1/auth/logout', { method: 'POST' });
    window.location.href = '/login';
}

async function checkHealth() {
    const res = await fetch('/api/v1/health');
    const json = (await res.json()) as { code: number; data?: { status: string }; request_id: string };
    healthStatus.value = `${json.data?.status ?? 'unknown'} (${json.request_id})`;
}

onMounted(() => {
    void loadOrgs();
});
</script>

<template>
    <main class="mx-auto flex min-h-screen max-w-3xl flex-col justify-center px-6 py-12">
        <section class="rounded-xl border border-zinc-200 bg-white p-8 shadow-xs">
            <div class="flex items-center justify-between">
                <h1 class="text-2xl font-semibold tracking-tight text-zinc-900">{{ system.name }}</h1>
                <div class="flex items-center gap-3">
                    <span class="rounded-full bg-zinc-900 px-3 py-1 text-xs font-medium text-white">
                        M1 · Identity &amp; Tenancy
                    </span>
                    <template v-if="user">
                        <span class="text-xs text-zinc-600">{{ user.name }}</span>
                        <button type="button" class="text-xs text-zinc-500 underline" @click="logout">退出</button>
                    </template>
                    <template v-else>
                        <a href="/login" class="text-xs font-medium text-zinc-900 underline">登录</a>
                        <a href="/register" class="rounded bg-zinc-900 px-2.5 py-1 text-xs font-medium text-white">注册</a>
                    </template>
                </div>
            </div>

            <p class="mt-3 text-sm text-zinc-600">
                AI Collaboration Platform — M1 多租户隔离、首登幂等自动置备、Secret 白名单脱敏与 Append-Only 审计已就绪。
            </p>

            <div v-if="user && orgs.length > 0" class="mt-5 rounded-lg border border-zinc-200 bg-zinc-50 p-4">
                <p class="text-xs font-medium text-zinc-500">已加入组织（自动置备已生效）</p>
                <ul class="mt-2 space-y-1 text-sm text-zinc-900">
                    <li v-for="org in orgs" :key="org.id" class="flex items-center justify-between">
                        <span>{{ org.name }}</span>
                        <span class="font-mono text-xs text-zinc-500">{{ org.id }}</span>
                    </li>
                </ul>
            </div>

            <dl class="mt-6 grid grid-cols-1 gap-3 rounded-lg bg-zinc-50 p-4 text-xs text-zinc-700 sm:grid-cols-2">
                <div>
                    <dt class="font-medium text-zinc-500">Request ID</dt>
                    <dd class="mt-1 font-mono">{{ system.request_id }}</dd>
                </div>
                <div>
                    <dt class="font-medium text-zinc-500">Server UTC</dt>
                    <dd class="mt-1 font-mono">{{ system.timestamp }}</dd>
                </div>
            </dl>

            <div class="mt-6 flex items-center gap-4">
                <button
                    type="button"
                    class="rounded-md bg-zinc-900 px-4 py-2 text-sm font-medium text-white hover:bg-zinc-800"
                    @click="checkHealth"
                >
                    检查 /api/v1/health
                </button>
                <span v-if="healthStatus" class="font-mono text-xs text-emerald-700">
                    {{ healthStatus }}
                </span>
            </div>
        </section>
    </main>
</template>
