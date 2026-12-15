<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import { router } from '@inertiajs/vue3';
import AppShell from '@/layouts/AppShell.vue';
import ConfirmDialog from '@/components/ConfirmDialog.vue';
import ResourceCreateModal from '@/components/ResourceCreateModal.vue';
import { apiFetch } from '@/lib/api';
import { useToast } from '@/composables/useToast';
import type { AgentRow, AppPageProps, ModelProviderSummary, ToolCatalogItem } from '@/lib/types';

const props = defineProps<AppPageProps>();
const toast = useToast();

type Panel = 'agents' | 'tools';
const panel = ref<Panel>('agents');

type ModelCatalogItem = { id: string; owned_by?: string };
const CUSTOM_MODEL = '__custom__';

const agents = ref<AgentRow[]>([]);
const catalog = ref<ToolCatalogItem[]>([]);
const providers = ref<ModelProviderSummary[]>([]);
const createError = ref('');
const showCreate = ref(false);
const archiveTargetID = ref('');
const createModels = ref<ModelCatalogItem[]>([]);
const createModelMode = ref<'catalog' | 'custom'>('custom');

const DEFAULT_TOOLS = ['project.documents.search'];

const createForm = ref({
    name: '',
    description: '',
    instructions: '',
    model_provider_id: '',
    model_name: '',
    allowed_tools: [...DEFAULT_TOOLS] as string[],
});

const activeProviders = computed(() => providers.value.filter((p) => p.status === 'active'));

function providerByID(id: string) {
    return activeProviders.value.find((p) => p.id === id);
}

function defaultProviderID(): string {
    const def = activeProviders.value.find((p) => p.is_default) || activeProviders.value[0];
    return def?.id || '';
}

async function loadProviderModels(providerID: string): Promise<ModelCatalogItem[]> {
    if (!providerID) return [];
    const json = await apiFetch<{ id: string; items: ModelCatalogItem[] }>(
        `/api/v1/model-providers/${encodeURIComponent(providerID)}/models`,
    );
    if (json.code !== 0 || !json.data?.items) return [];
    return json.data.items;
}

function pickDefaultModel(list: ModelCatalogItem[], providerID: string, current?: string) {
    const p = providerByID(providerID);
    if (current && list.some((m) => m.id === current)) return current;
    if (p?.default_model && list.some((m) => m.id === p.default_model)) return p.default_model;
    if (list[0]?.id) return list[0].id;
    return p?.default_model || current || '';
}

watch(
    () => createForm.value.model_provider_id,
    async (id) => {
        const list = await loadProviderModels(id);
        createModels.value = list;
        if (list.length) {
            createModelMode.value = 'catalog';
            createForm.value.model_name = pickDefaultModel(list, id);
        } else {
            createModelMode.value = 'custom';
            const p = providerByID(id);
            if (p) createForm.value.model_name = p.default_model;
        }
    },
);

function toggleTool(list: string[], name: string, on: boolean) {
    const idx = list.indexOf(name);
    if (on && idx < 0) list.push(name);
    if (!on && idx >= 0) list.splice(idx, 1);
}

const unknownSelected = computed(() => {
    const known = new Set(catalog.value.map((t) => t.name));
    return createForm.value.allowed_tools.filter((n) => !known.has(n));
});

function resetCreateForm() {
    const pid = defaultProviderID();
    createForm.value = {
        name: '',
        description: '',
        instructions: '',
        model_provider_id: pid,
        model_name: providerByID(pid)?.default_model || '',
        allowed_tools: [...DEFAULT_TOOLS],
    };
}

function openCreate() {
    resetCreateForm();
    createError.value = '';
    showCreate.value = true;
}

function onCreateModelSelect(value: string) {
    if (value === CUSTOM_MODEL) {
        createModelMode.value = 'custom';
        return;
    }
    createModelMode.value = 'catalog';
    createForm.value.model_name = value;
}

async function load() {
    const [ag, tl, mp] = await Promise.all([
        apiFetch<{ items: AgentRow[] }>('/api/v1/agents'),
        apiFetch<{ items: ToolCatalogItem[] }>('/api/v1/tools'),
        apiFetch<{ items: ModelProviderSummary[] }>('/api/v1/model-providers'),
    ]);
    if (ag.code === 0 && ag.data) agents.value = ag.data.items;
    if (tl.code === 0 && tl.data) catalog.value = tl.data.items;
    if (mp.code === 0 && mp.data) providers.value = mp.data.items;
}

async function createAgent() {
    createError.value = '';
    if (!createForm.value.model_provider_id || !createForm.value.model_name.trim()) {
        createError.value = '请选择提供商并填写模型 ID';
        return;
    }
    if (!createForm.value.name.trim() || !createForm.value.instructions.trim()) {
        createError.value = '请填写名称与角色提示词';
        return;
    }
    const json = await apiFetch('/api/v1/agents', {
        method: 'POST',
        body: JSON.stringify({
            name: createForm.value.name.trim(),
            description: createForm.value.description.trim(),
            instructions: createForm.value.instructions.trim(),
            model_provider_id: createForm.value.model_provider_id,
            model_name: createForm.value.model_name.trim(),
            policies: { allowed_tools: [...createForm.value.allowed_tools] },
        }),
    });
    if (json.code === 0) {
        showCreate.value = false;
        resetCreateForm();
        toast.success('智能体已创建');
        await load();
        return;
    }
    createError.value = json.message || '创建失败';
}

function requestArchive(agentID: string) {
    archiveTargetID.value = agentID;
}

async function confirmArchive() {
    const agentID = archiveTargetID.value;
    archiveTargetID.value = '';
    if (!agentID) return;
    const json = await apiFetch(`/api/v1/agents/${agentID}/archive`, { method: 'POST' });
    if (json.code === 0) toast.success('已归档');
    else toast.error(json.message || '归档失败');
    if (json.code === 0) await load();
}
</script>

<template>
    <AppShell v-bind="props" title="编排 · 智能体" @ready="load" @context-changed="load">
        <p class="mb-3 text-xs text-zinc-500">配置可复用的智能体；删除即归档，历史版本会保留。工具为系统内置，暂不支持自建。</p>
        <nav class="mb-4 flex flex-wrap gap-1.5">
            <button
                v-for="p in [
                    { key: 'agents', label: '智能体' },
                    { key: 'tools', label: '工具' },
                ]"
                :key="p.key"
                type="button"
                class="rounded-md px-3 py-1.5 text-xs font-medium"
                :class="panel === p.key ? 'bg-zinc-900 text-white' : 'bg-white text-zinc-600 ring-1 ring-zinc-200'"
                @click="panel = p.key as Panel"
            >
                {{ p.label }}
            </button>
        </nav>

        <template v-if="panel === 'tools'">
            <section class="rounded-xl border border-zinc-200 bg-white p-5">
                <h2 class="text-sm font-medium">内建工具目录（只读）</h2>
                <p class="mt-1 text-[11px] text-zinc-500">在智能体表单里勾选授权；外部工具需运行时接入，此处不展示。</p>
                <ul class="mt-3 divide-y divide-zinc-100 text-xs">
                    <li v-for="t in catalog" :key="t.name" class="py-2.5">
                        <p class="font-mono font-medium">{{ t.name }}</p>
                        <p class="mt-0.5 text-zinc-600">{{ t.description }}</p>
                        <p class="mt-0.5 text-[11px] text-zinc-400">
                            所需权限：{{ t.required_permission || '—' }}
                            <span v-if="t.has_side_effect"> · 有副作用</span>
                            <span v-if="t.requires_approval"> · 需审批</span>
                        </p>
                    </li>
                </ul>
                <p v-if="catalog.length === 0" class="mt-2 text-xs text-zinc-500">暂无工具目录。</p>
            </section>
        </template>

        <template v-else>
            <div class="mb-3 flex items-center justify-between gap-2">
                <h2 class="text-sm font-medium text-zinc-800">已有智能体</h2>
                <button type="button" class="rounded bg-zinc-900 px-3 py-1.5 text-xs text-white" @click="openCreate">添加</button>
            </div>

            <ul class="space-y-2">
                <li v-for="agt in agents" :key="agt.id" class="rounded-xl border border-zinc-200 bg-white px-4 py-3 text-xs">
                    <div class="flex flex-wrap items-center justify-between gap-2">
                        <div>
                            <span class="font-medium">{{ agt.name }}</span>
                            <span class="ml-2 text-zinc-500">{{ agt.description }}</span>
                        </div>
                        <div class="flex gap-2">
                            <button type="button" class="underline" @click="router.visit(`/orchestration/agents/${agt.id}`)">发版</button>
                            <button type="button" class="text-zinc-500 underline" @click="requestArchive(agt.id)">归档</button>
                        </div>
                    </div>
                </li>
            </ul>
            <p v-if="agents.length === 0" class="text-xs text-zinc-500">暂无智能体。点击「添加」创建。</p>
        </template>

        <ResourceCreateModal
            :open="showCreate"
            title="添加智能体"
            subtitle="选择模型服务商与模型"
            @close="showCreate = false"
        >
            <form class="grid gap-2 sm:grid-cols-2" @submit.prevent="createAgent">
                <input v-model="createForm.name" required placeholder="名称（列表展示用）" class="rounded border border-zinc-300 px-2.5 py-1.5 text-xs sm:col-span-2" />
                <div>
                    <p class="mb-1 text-xs font-medium text-zinc-700">模型提供商</p>
                    <select v-model="createForm.model_provider_id" required class="w-full rounded border border-zinc-300 px-2.5 py-1.5 text-xs">
                        <option value="" disabled>选择提供商</option>
                        <option v-for="p in activeProviders" :key="p.id" :value="p.id">
                            {{ p.name }}（{{ p.provider_type }}）{{ p.is_default ? ' · 默认' : '' }}
                        </option>
                    </select>
                </div>
                <div>
                    <p class="mb-1 text-xs font-medium text-zinc-700">模型 ID</p>
                    <select
                        v-if="createModels.length && createModelMode === 'catalog'"
                        required
                        class="w-full rounded border border-zinc-300 px-2.5 py-1.5 text-xs"
                        :value="createForm.model_name"
                        @change="onCreateModelSelect(($event.target as HTMLSelectElement).value)"
                    >
                        <option v-for="m in createModels" :key="m.id" :value="m.id">{{ m.id }}</option>
                        <option :value="CUSTOM_MODEL">自定义…</option>
                    </select>
                    <template v-else>
                        <input
                            v-model="createForm.model_name"
                            required
                            placeholder="如 deepseek-v4-flash"
                            class="w-full rounded border border-zinc-300 px-2.5 py-1.5 text-xs"
                        />
                        <button
                            v-if="createModels.length"
                            type="button"
                            class="mt-1 text-[10px] text-zinc-500 underline"
                            @click="createModelMode = 'catalog'; createForm.model_name = pickDefaultModel(createModels, createForm.model_provider_id, createForm.model_name)"
                        >
                            改回目录
                        </button>
                    </template>
                </div>
                <p v-if="!activeProviders.length" class="text-[11px] text-amber-700 sm:col-span-2">
                    暂无可用提供商。请先到
                    <a href="/settings" class="underline">设置</a>
                    添加模型提供商。
                </p>
                <input
                    v-model="createForm.description"
                    placeholder="描述（给人看的简介，不进模型提示词）"
                    class="rounded border border-zinc-300 px-2.5 py-1.5 text-xs sm:col-span-2"
                />
                <div class="sm:col-span-2">
                    <p class="mb-1.5 text-xs font-medium text-zinc-700">允许的工具</p>
                    <div class="grid gap-1.5 sm:grid-cols-2">
                        <label
                            v-for="t in catalog"
                            :key="t.name"
                            class="flex items-start gap-2 rounded border border-zinc-200 bg-zinc-50 px-2 py-1.5 text-[11px]"
                        >
                            <input
                                type="checkbox"
                                class="mt-0.5"
                                :checked="createForm.allowed_tools.includes(t.name)"
                                @change="toggleTool(createForm.allowed_tools, t.name, ($event.target as HTMLInputElement).checked)"
                            />
                            <span>
                                <span class="font-mono">{{ t.name }}</span>
                                <span class="mt-0.5 block text-zinc-500">{{ t.description }}</span>
                            </span>
                        </label>
                    </div>
                    <p v-if="unknownSelected.length" class="mt-1 text-[11px] text-amber-700">
                        另有未在目录中的项：{{ unknownSelected.join(', ') }}
                    </p>
                </div>
                <div class="sm:col-span-2">
                    <p class="mb-1 text-xs font-medium text-zinc-700">智能体角色提示词</p>
                    <textarea
                        v-model="createForm.instructions"
                        required
                        rows="3"
                        placeholder="描述这个智能体的职责、目标与行为要求（会作为指令发给模型）"
                        class="w-full rounded border border-zinc-300 px-2.5 py-1.5 text-xs"
                    />
                </div>
                <p v-if="createError" class="text-xs text-red-600 sm:col-span-2">{{ createError }}</p>
                <button
                    type="submit"
                    class="w-fit rounded bg-zinc-900 px-3 py-1.5 text-xs text-white disabled:opacity-40"
                    :disabled="!activeProviders.length"
                >
                    创建
                </button>
            </form>
        </ResourceCreateModal>

        <ConfirmDialog
            :open="!!archiveTargetID"
            title="归档智能体"
            message="确认归档该智能体？归档后向导与列表将不再显示，历史版本仍保留。"
            confirm-label="归档"
            danger
            @cancel="archiveTargetID = ''"
            @confirm="confirmArchive"
        />
    </AppShell>
</template>
