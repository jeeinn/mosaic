<script setup lang="ts">
import { ref } from 'vue';

interface SystemInfo {
    name: string;
    version: string;
    milestone: string;
    request_id: string;
    timestamp: string;
}

defineProps<{
    system: SystemInfo;
}>();

const healthStatus = ref<string | null>(null);

async function checkHealth() {
    const res = await fetch('/api/v1/health');
    const json = (await res.json()) as { code: number; data?: { status: string }; request_id: string };
    healthStatus.value = `${json.data?.status ?? 'unknown'} (${json.request_id})`;
}
</script>

<template>
    <main class="mx-auto flex min-h-screen max-w-3xl flex-col justify-center px-6 py-12">
        <section class="rounded-xl border border-zinc-200 bg-white p-8 shadow-xs">
            <div class="flex items-center justify-between">
                <h1 class="text-2xl font-semibold tracking-tight text-zinc-900">{{ system.name }}</h1>
                <span class="rounded-full bg-zinc-900 px-3 py-1 text-xs font-medium text-white">
                    {{ system.milestone }} · {{ system.version }}
                </span>
            </div>

            <p class="mt-3 text-sm text-zinc-600">
                AI Collaboration Platform — M0 工程底座已就绪（Laravel Go v0.3.0 · SQLite WAL · Vue 3 + Inertia · Port+Adapter 隔离）。
            </p>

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
