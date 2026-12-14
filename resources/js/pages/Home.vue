<script setup lang="ts">
import { ref } from 'vue';
import { Link, router } from '@inertiajs/vue3';
import AppShell from '@/layouts/AppShell.vue';
import NewMissionWizard from '@/components/NewMissionWizard.vue';
import { apiFetch } from '@/lib/api';
import type { AppPageProps, MissionListItem } from '@/lib/types';

const props = defineProps<AppPageProps>();

const prompt = ref('');
const submitting = ref(false);
const errorMsg = ref('');
const wizardOpen = ref(false);
const recent = ref<MissionListItem[]>([]);
const hasRealProvider = ref(true);
const providerStateLoaded = ref(false);

async function loadRecent() {
    if (!props.user) return;
    const json = await apiFetch<{ items: MissionListItem[] }>('/api/v1/missions?limit=5');
    if (json.code === 0 && json.data) recent.value = json.data.items;
}

// Audit U-2: never let Quick Ask silently fall back to the Mock model — say it out loud and link to Settings.
async function loadProviderState() {
    if (!props.user) return;
    const json = await apiFetch<{ items: { provider_type: string }[] }>('/api/v1/model-providers');
    if (json.code === 0 && json.data) {
        hasRealProvider.value = json.data.items.some((p) => p.provider_type !== 'mock');
    }
    providerStateLoaded.value = true;
}

async function submitQuickAsk() {
    if (!prompt.value.trim()) return;
    errorMsg.value = '';
    submitting.value = true;
    try {
        const json = await apiFetch<{ mission: { id: string }; mission_run: { id: string } }>('/api/v1/quick-ask', {
            method: 'POST',
            body: JSON.stringify({ prompt: prompt.value, entry_source: 'quick_ask' }),
        });
        if (json.code !== 0 || !json.data) {
            errorMsg.value = json.message || '提交失败';
            return;
        }
        prompt.value = '';
        router.visit(`/missions/${json.data.mission.id}`);
    } finally {
        submitting.value = false;
    }
}
</script>

<template>
    <AppShell v-bind="props" title="首页" @ready="loadRecent(); loadProviderState()" @context-changed="loadRecent(); loadProviderState()">
        <section v-if="user && recent.length === 0" class="mb-4 rounded-xl border border-zinc-200 bg-white p-5">
            <h3 class="text-sm font-medium text-zinc-900">三步产出第一份可验证成果</h3>
            <ol class="mt-3 grid gap-3 text-xs text-zinc-600 sm:grid-cols-3">
                <li class="rounded-lg border border-zinc-200 bg-zinc-50 px-3 py-2.5">
                    <span class="font-mono text-[11px] text-zinc-400">01</span>
                    <p class="mt-1 font-medium text-zinc-800">描述目标</p>
                    <p class="mt-1 leading-5">在上方 Quick Ask 说清要解决的问题，或点「新建任务」走向导。</p>
                </li>
                <li class="rounded-lg border border-zinc-200 bg-zinc-50 px-3 py-2.5">
                    <span class="font-mono text-[11px] text-zinc-400">02</span>
                    <p class="mt-1 font-medium text-zinc-800">Agent 自动执行</p>
                    <p class="mt-1 leading-5">默认 Agent 按流程执行；需要人工确认时会停在「等待审批」。</p>
                </li>
                <li class="rounded-lg border border-zinc-200 bg-zinc-50 px-3 py-2.5">
                    <span class="font-mono text-[11px] text-zinc-400">03</span>
                    <p class="mt-1 font-medium text-zinc-800">下载并校验</p>
                    <p class="mt-1 leading-5">在任务页预览 Markdown 成果、下载文件，并核对完整性校验状态。</p>
                </li>
            </ol>
        </section>

        <section class="rounded-xl border border-zinc-200 bg-white p-5 shadow-xs sm:p-6">
            <div class="flex flex-wrap items-start justify-between gap-3">
                <div>
                    <h2 class="text-sm font-medium text-zinc-900">快速提问（Quick Ask）</h2>
                    <p class="mt-1 text-xs text-zinc-500">零前置配置，直连默认单 Agent。</p>
                </div>
                <button
                    v-if="user"
                    type="button"
                    class="rounded-md border border-zinc-300 px-3 py-1.5 text-xs font-medium hover:bg-zinc-50"
                    @click="wizardOpen = true"
                >
                    新建任务
                </button>
            </div>

            <div
                v-if="user && providerStateLoaded && !hasRealProvider"
                class="mt-3 flex flex-wrap items-center gap-x-2 gap-y-1 rounded-lg border border-amber-300 bg-amber-50 px-3 py-2 text-xs text-amber-900"
            >
                <span>当前未接入真实模型，回答将由<strong>内置 Mock 模型</strong>生成，仅用于验证流程。</span>
                <Link href="/settings" class="font-medium underline">去设置接入模型 →</Link>
            </div>

            <form v-if="user" class="mt-4 space-y-3" @submit.prevent="submitQuickAsk">
                <textarea
                    v-model="prompt"
                    rows="3"
                    placeholder="输入你想快速解决的问题或指令..."
                    class="w-full rounded-lg border border-zinc-300 px-3 py-2 text-sm focus:border-zinc-900 focus:outline-none"
                />
                <div class="flex flex-wrap items-center justify-between gap-2">
                    <span v-if="errorMsg" class="text-xs text-red-600">{{ errorMsg }}</span>
                    <span v-else class="text-xs text-zinc-400">执行结果会写入任务与证据链，可在「任务」页查看。</span>
                    <button
                        type="submit"
                        :disabled="submitting || !prompt.trim()"
                        class="rounded-md bg-zinc-900 px-4 py-2 text-sm font-medium text-white disabled:opacity-50"
                    >
                        {{ submitting ? '执行中…' : '立即执行' }}
                    </button>
                </div>
            </form>
            <div v-else class="mt-4 rounded-lg bg-zinc-50 p-4 text-xs text-zinc-600">
                请先
                <a href="/register" class="font-medium underline">注册</a>
                或
                <a href="/login" class="font-medium underline">登录</a>
                ，系统将自动置备默认工作空间与 Agent。
            </div>
        </section>

        <section v-if="user" class="mt-5">
            <div class="mb-2 flex items-center justify-between">
                <h2 class="text-xs font-medium tracking-wide text-zinc-500 uppercase">最近任务</h2>
                <Link href="/missions" class="text-xs text-zinc-600 underline">查看全部</Link>
            </div>
            <ul v-if="recent.length" class="divide-y divide-zinc-100 rounded-xl border border-zinc-200 bg-white">
                <li v-for="m in recent" :key="m.id">
                    <Link
                        :href="`/missions/${m.id}`"
                        class="flex items-center justify-between gap-3 px-4 py-3 text-sm hover:bg-zinc-50"
                    >
                        <span class="min-w-0 truncate font-medium">{{ m.title }}</span>
                        <span class="shrink-0 font-mono text-[11px] text-zinc-500">
                            {{ m.latest_run_status || m.status }}
                        </span>
                    </Link>
                </li>
            </ul>
            <p
                v-else
                class="rounded-xl border border-dashed border-zinc-200 bg-white px-4 py-6 text-center text-xs text-zinc-400"
            >
                还没有任务。用 Quick Ask 或「新建任务」开始。
            </p>
        </section>

        <NewMissionWizard :open="wizardOpen" @close="wizardOpen = false" />
    </AppShell>
</template>
