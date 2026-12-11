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

interface ExecutionDetail {
    id: string;
    status: string;
    model_provider: string;
    model_name: string;
    output_text: string;
    input_tokens: number;
    output_tokens: number;
    payload_hash?: string;
    error_message?: string;
}

interface RunDetail {
    mission: { id: string; title: string; status: string };
    mission_run: { id: string; status: string; agent_version_id: string };
    executions: ExecutionDetail[];
}

const props = defineProps<{
    system: SystemInfo;
    user?: UserSummary;
}>();

const orgs = ref<Organization[]>([]);
const prompt = ref('');
const submitting = ref(false);
const errorMsg = ref('');
const activeRun = ref<RunDetail | null>(null);

async function loadOrgs() {
    if (!props.user) return;
    const res = await fetch('/api/v1/organizations');
    const json = (await res.json()) as { code: number; data?: { items: Organization[] } };
    if (json.code === 0 && json.data) {
        orgs.value = json.data.items;
    }
}

async function pollRun(runID: string) {
    for (let i = 0; i < 30; i++) {
        const res = await fetch(`/api/v1/mission-runs/${runID}`);
        const json = (await res.json()) as { code: number; data?: RunDetail };
        if (json.code === 0 && json.data) {
            activeRun.value = json.data;
            const st = json.data.mission_run.status;
            if (st === 'completed' || st === 'failed' || st === 'cancelled') {
                return;
            }
        }
        await new Promise((resolve) => setTimeout(resolve, 400));
    }
}

async function submitQuickAsk() {
    if (!prompt.value.trim()) return;
    errorMsg.value = '';
    submitting.value = true;
    try {
        const res = await fetch('/api/v1/quick-ask', {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ prompt: prompt.value, entry_source: 'quick_ask' }),
        });
        const json = (await res.json()) as {
            code: number;
            message: string;
            data?: { mission_run: { id: string } };
        };
        if (json.code !== 0 || !json.data) {
            errorMsg.value = json.message || '提交失败';
            return;
        }
        prompt.value = '';
        await pollRun(json.data.mission_run.id);
    } finally {
        submitting.value = false;
    }
}

async function logout() {
    await fetch('/api/v1/auth/logout', { method: 'POST' });
    window.location.href = '/login';
}

onMounted(() => {
    void loadOrgs();
});
</script>

<template>
    <main class="mx-auto flex min-h-screen max-w-3xl flex-col justify-center px-6 py-12">
        <header class="mb-6 flex items-center justify-between">
            <div class="flex items-center gap-3">
                <h1 class="text-xl font-semibold tracking-tight text-zinc-900">{{ system.name }}</h1>
                <span class="rounded-full bg-zinc-900 px-2.5 py-0.5 text-xs font-medium text-white">
                    M2 · Quick Ask
                </span>
            </div>
            <div class="flex items-center gap-3 text-xs">
                <template v-if="user">
                    <span class="text-zinc-600">{{ user.name }}</span>
                    <span v-if="orgs.length > 0" class="rounded bg-zinc-100 px-2 py-0.5 text-zinc-700">
                        {{ orgs[0].name }}
                    </span>
                    <button type="button" class="text-zinc-500 underline" @click="logout">退出</button>
                </template>
                <template v-else>
                    <a href="/login" class="font-medium text-zinc-900 underline">登录</a>
                    <a href="/register" class="rounded bg-zinc-900 px-2.5 py-1 font-medium text-white">注册</a>
                </template>
            </div>
        </header>

        <!-- 首页默认态：Quick Ask 零门槛输入框（零卡，PRD.md §4.1） -->
        <section class="rounded-xl border border-zinc-200 bg-white p-6 shadow-xs">
            <h2 class="text-sm font-medium text-zinc-900">快速提问（Quick Ask）</h2>
            <p class="mt-1 text-xs text-zinc-500">
                零前置配置直连内置默认 Agent（单 Agent NativeRuntime + 策略校验 + 不可变执行快照）。
            </p>

            <form v-if="user" class="mt-4 space-y-3" @submit.prevent="submitQuickAsk">
                <textarea
                    v-model="prompt"
                    rows="3"
                    placeholder="输入你想快速解决的问题或指令..."
                    class="w-full rounded-lg border border-zinc-300 px-3 py-2 text-sm focus:border-zinc-900 focus:outline-none"
                />
                <div class="flex items-center justify-between">
                    <span v-if="errorMsg" class="text-xs text-red-600">{{ errorMsg }}</span>
                    <span v-else class="font-mono text-xs text-zinc-400">Request: {{ system.request_id }}</span>
                    <button
                        type="submit"
                        :disabled="submitting || !prompt.trim()"
                        class="rounded-md bg-zinc-900 px-4 py-2 text-sm font-medium text-white hover:bg-zinc-800 disabled:opacity-50"
                    >
                        {{ submitting ? '执行中...' : '立即执行' }}
                    </button>
                </div>
            </form>

            <div v-else class="mt-4 rounded-lg bg-zinc-50 p-4 text-xs text-zinc-600">
                请先 <a href="/register" class="font-medium text-zinc-900 underline">注册</a> 或
                <a href="/login" class="font-medium text-zinc-900 underline">登录</a>，系统将自动置备默认工作空间与 Agent，0 配置直接开始。
            </div>
        </section>

        <!-- Quick Ask 执行结果与快照回显 -->
        <section v-if="activeRun" class="mt-6 rounded-xl border border-zinc-200 bg-white p-6 shadow-xs">
            <div class="flex items-center justify-between">
                <h3 class="text-sm font-semibold text-zinc-900">{{ activeRun.mission.title }}</h3>
                <span class="rounded bg-zinc-100 px-2 py-0.5 font-mono text-xs text-zinc-700">
                    {{ activeRun.mission_run.status }}
                </span>
            </div>

            <div v-for="exe in activeRun.executions" :key="exe.id" class="mt-4 space-y-3">
                <pre class="whitespace-pre-wrap rounded-lg bg-zinc-50 p-4 text-xs leading-relaxed text-zinc-800">{{
                    exe.output_text || exe.error_message || '等待 Worker 调度...'
                }}</pre>
                <div class="flex flex-wrap gap-4 font-mono text-[11px] text-zinc-500">
                    <span>AgentVer: {{ activeRun.mission_run.agent_version_id }}</span>
                    <span>Model: {{ exe.model_provider }}/{{ exe.model_name }}</span>
                    <span>Tokens: {{ exe.input_tokens }} in / {{ exe.output_tokens }} out</span>
                    <span v-if="exe.payload_hash">SHA256: {{ exe.payload_hash.slice(0, 16) }}…</span>
                </div>
            </div>
        </section>
    </main>
</template>
