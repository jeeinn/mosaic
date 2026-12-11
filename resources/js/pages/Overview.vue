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

interface ArtifactSummary {
    id: string;
    name: string;
    artifact_type: string;
    content_sha256: string;
    size_bytes: number;
}

interface IntegrityReport {
    verified: boolean;
    config_snapshot_hash: string;
    head_chain_hash: string;
    checked_entries: number;
    checked_artifacts: number;
    issues: string[];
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
    integrity?: IntegrityReport;
    executions: ExecutionDetail[];
    artifacts: ArtifactSummary[];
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

// V1.0 唯一场景卡：Research 状态
const showResearchModal = ref(false);
const researchTopic = ref('');
const researchSubmitting = ref(false);

// Artifact 预览
const previewArtifact = ref<{ artifact: ArtifactSummary; content: string } | null>(null);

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
    previewArtifact.value = null;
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

async function openResearchCard() {
    showResearchModal.value = true;
    if (props.user) {
        // 埋点 1：scene_card_click 写入 events（非 audit_logs，PRD.md §7）
        void fetch('/api/v1/events', {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({
                event_type: 'scene_card_click',
                payload: { scene_type: 'research' },
            }),
        });
    }
}

async function submitResearch() {
    if (!researchTopic.value.trim()) return;
    errorMsg.value = '';
    previewArtifact.value = null;
    researchSubmitting.value = true;
    try {
        const res = await fetch('/api/v1/research/missions', {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ topic: researchTopic.value }),
        });
        const json = (await res.json()) as {
            code: number;
            message: string;
            data?: { mission_run: { id: string } };
        };
        if (json.code !== 0 || !json.data) {
            errorMsg.value = json.message || '调研提交失败';
            return;
        }
        researchTopic.value = '';
        showResearchModal.value = false;
        await pollRun(json.data.mission_run.id);
    } finally {
        researchSubmitting.value = false;
    }
}

async function openArtifact(artifactID: string) {
    const res = await fetch(`/api/v1/artifacts/${artifactID}`);
    const json = (await res.json()) as {
        code: number;
        data?: { artifact: ArtifactSummary; content: string };
    };
    if (json.code === 0 && json.data) {
        previewArtifact.value = json.data;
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
    <main class="mx-auto flex min-h-screen max-w-3xl flex-col justify-center px-6 py-10">
        <header class="mb-6 flex items-center justify-between">
            <div class="flex items-center gap-3">
                <h1 class="text-xl font-semibold tracking-tight text-zinc-900">{{ system.name }}</h1>
                <span class="rounded-full bg-zinc-900 px-2.5 py-0.5 text-xs font-medium text-white">
                    M2.5 · Research Slice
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

        <!-- 1. 首页默认态：Quick Ask 零门槛输入框（零卡，PRD.md §4.1） -->
        <section class="rounded-xl border border-zinc-200 bg-white p-6 shadow-xs">
            <h2 class="text-sm font-medium text-zinc-900">快速提问（Quick Ask）</h2>
            <p class="mt-1 text-xs text-zinc-500">
                零前置配置直连内置默认 Agent（单 Agent NativeRuntime + 策略校验 + 不可变双快照）。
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

        <!-- 2. V1.0 唯一场景入口卡：Research（PRD.md §4.2） -->
        <section v-if="user" class="mt-5">
            <div class="mb-2 flex items-center justify-between">
                <h2 class="text-xs font-medium tracking-wide text-zinc-500 uppercase">V1.0 场景入口</h2>
                <span class="text-[11px] text-zinc-400">0 前置配置 · ≤3 步产出首份可验证 Markdown 报告</span>
            </div>

            <div class="rounded-xl border border-zinc-200 bg-white p-5 shadow-xs">
                <div class="flex items-start justify-between gap-4">
                    <div>
                        <span class="inline-block rounded bg-emerald-50 px-2 py-0.5 text-[11px] font-medium text-emerald-700">
                            Research · 深度调研
                        </span>
                        <h3 class="mt-2 text-base font-semibold text-zinc-900">研究与技术选型调研</h3>
                        <p class="mt-1 text-xs leading-relaxed text-zinc-600">
                            输入任意调研主题，自动生成结构化 Markdown 报告 Artifact，并附带配置+执行双快照与 SHA-256 防篡改证据链。
                        </p>
                    </div>
                    <button
                        type="button"
                        class="shrink-0 rounded-md border border-zinc-900 bg-zinc-900 px-3.5 py-2 text-xs font-medium text-white hover:bg-zinc-800"
                        @click="openResearchCard"
                    >
                        发起调研
                    </button>
                </div>

                <!-- 展开的 Research 表单（第 2 步） -->
                <form v-if="showResearchModal" class="mt-4 border-t border-zinc-100 pt-4" @submit.prevent="submitResearch">
                    <label class="block text-xs font-medium text-zinc-700">调研主题</label>
                    <input
                        v-model="researchTopic"
                        type="text"
                        required
                        placeholder="例如：调研目前主流的开源 AI Agent 记忆系统，比较架构、特点与适用场景"
                        class="mt-1.5 w-full rounded-lg border border-zinc-300 px-3 py-2 text-sm focus:border-zinc-900 focus:outline-none"
                    />
                    <div class="mt-3 flex justify-end gap-2">
                        <button
                            type="button"
                            class="rounded-md border border-zinc-300 px-3 py-1.5 text-xs text-zinc-600 hover:bg-zinc-50"
                            @click="showResearchModal = false"
                        >
                            取消
                        </button>
                        <button
                            type="submit"
                            :disabled="researchSubmitting || !researchTopic.trim()"
                            class="rounded-md bg-emerald-700 px-4 py-1.5 text-xs font-medium text-white hover:bg-emerald-800 disabled:opacity-50"
                        >
                            {{ researchSubmitting ? '生成报告中...' : '生成调研报告' }}
                        </button>
                    </div>
                </form>
            </div>
        </section>

        <!-- 3. Mission 执行结果、完整性校验徽章与 Artifact 查看/下载（第 3 步） -->
        <section v-if="activeRun" class="mt-6 rounded-xl border border-zinc-200 bg-white p-6 shadow-xs">
            <div class="flex flex-wrap items-center justify-between gap-2">
                <h3 class="text-sm font-semibold text-zinc-900">{{ activeRun.mission.title }}</h3>
                <div class="flex items-center gap-2">
                    <span
                        v-if="activeRun.integrity"
                        :class="
                            activeRun.integrity.verified
                                ? 'bg-emerald-50 text-emerald-700 border-emerald-200'
                                : 'bg-red-50 text-red-700 border-red-200'
                        "
                        class="rounded-full border px-2.5 py-0.5 text-[11px] font-medium"
                    >
                        {{
                            activeRun.integrity.verified
                                ? `✓ SHA-256 证据链校验通过 (${activeRun.integrity.checked_entries} 节点)`
                                : '✕ 完整性校验异常'
                        }}
                    </span>
                    <span class="rounded bg-zinc-100 px-2 py-0.5 font-mono text-xs text-zinc-700">
                        {{ activeRun.mission_run.status }}
                    </span>
                </div>
            </div>

            <div v-for="exe in activeRun.executions" :key="exe.id" class="mt-4 space-y-3">
                <pre class="overflow-x-auto whitespace-pre-wrap break-all rounded-lg bg-zinc-50 p-4 text-xs leading-relaxed text-zinc-800">{{
                    exe.output_text || exe.error_message || '等待 Worker 调度...'
                }}</pre>
                <div class="flex flex-wrap gap-4 font-mono text-[11px] text-zinc-500">
                    <span>AgentVer: {{ activeRun.mission_run.agent_version_id }}</span>
                    <span>Model: {{ exe.model_provider }}/{{ exe.model_name }}</span>
                    <span>Tokens: {{ exe.input_tokens }} in / {{ exe.output_tokens }} out</span>
                    <span v-if="activeRun.integrity?.head_chain_hash">
                        ChainHead: {{ activeRun.integrity.head_chain_hash.slice(0, 16) }}…
                    </span>
                </div>
            </div>

            <!-- 交付 Artifact 列表 -->
            <div v-if="activeRun.artifacts && activeRun.artifacts.length > 0" class="mt-5 border-t border-zinc-100 pt-4">
                <p class="text-xs font-medium text-zinc-700">交付成果（Artifacts）</p>
                <ul class="mt-2 space-y-2">
                    <li
                        v-for="art in activeRun.artifacts"
                        :key="art.id"
                        class="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-zinc-200 bg-zinc-50 px-3 py-2 text-xs"
                    >
                        <div>
                            <span class="font-medium text-zinc-900">{{ art.name }}</span>
                            <span class="ml-2 font-mono text-[11px] text-zinc-500">
                                SHA256: {{ art.content_sha256.slice(0, 16) }}… · {{ art.size_bytes }} B
                            </span>
                        </div>
                        <div class="flex items-center gap-2">
                            <button
                                type="button"
                                class="rounded border border-zinc-300 bg-white px-2.5 py-1 text-xs font-medium text-zinc-700 hover:bg-zinc-100"
                                @click="openArtifact(art.id)"
                            >
                                预览报告
                            </button>
                            <a
                                :href="`/api/v1/artifacts/${art.id}/download`"
                                class="rounded bg-zinc-900 px-2.5 py-1 text-xs font-medium text-white hover:bg-zinc-800"
                            >
                                下载 .md
                            </a>
                        </div>
                    </li>
                </ul>
            </div>

            <!-- Artifact 内容预览 -->
            <div v-if="previewArtifact" class="mt-4 rounded-lg border border-zinc-200 bg-zinc-50 p-4">
                <div class="mb-2 flex items-center justify-between">
                    <span class="text-xs font-semibold text-zinc-800">{{ previewArtifact.artifact.name }}</span>
                    <button type="button" class="text-xs text-zinc-500 underline" @click="previewArtifact = null">
                        关闭预览
                    </button>
                </div>
                <pre class="max-h-96 overflow-auto whitespace-pre-wrap text-xs leading-relaxed text-zinc-800">{{
                    previewArtifact.content
                }}</pre>
            </div>
        </section>
    </main>
</template>
