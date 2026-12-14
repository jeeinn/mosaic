<script setup lang="ts">
import { computed, ref } from 'vue';
import AppShell from '@/layouts/AppShell.vue';
import ConfirmDialog from '@/components/ConfirmDialog.vue';
import ResourceCreateModal from '@/components/ResourceCreateModal.vue';
import { apiFetch } from '@/lib/api';
import type { AgentRow, AgentVersionRow, AppPageProps, ModelProviderSummary, ToolCatalogItem } from '@/lib/types';

const props = defineProps<AppPageProps>();

type Panel = 'agents' | 'tools';
const panel = ref<Panel>('agents');

const agents = ref<AgentRow[]>([]);
const catalog = ref<ToolCatalogItem[]>([]);
const providers = ref<ModelProviderSummary[]>([]);
const openID = ref('');
const versions = ref<AgentVersionRow[]>([]);
const msg = ref('');
const createError = ref('');
const showCreate = ref(false);
const archiveTargetID = ref('');

const DEFAULT_TOOLS = ['project.documents.search'];

const createForm = ref({
    name: '',
    description: '',
    instructions: '',
    model_name: '',
    allowed_tools: [...DEFAULT_TOOLS] as string[],
});
const editForm = ref({
    instructions: '',
    model_name: '',
    allowed_tools: [] as string[],
});

const activeProviders = computed(() => providers.value.filter((p) => p.status === 'active'));

const modelOptions = computed(() => {
    const seen = new Set<string>();
    const opts: { value: string; label: string }[] = [];
    for (const p of activeProviders.value) {
        const model = (p.default_model || '').trim();
        if (!model || seen.has(model)) continue;
        seen.add(model);
        opts.push({
            value: model,
            label: `${p.name} · ${model}${p.is_default ? '（默认）' : ''}`,
        });
    }
    return opts;
});

function defaultModelName(): string {
    const def = activeProviders.value.find((p) => p.is_default) || activeProviders.value[0];
    return def?.default_model?.trim() || '';
}

function parseAllowedTools(policiesJSON: string): string[] {
    try {
        const parsed = JSON.parse(policiesJSON) as { allowed_tools?: string[] };
        return parsed.allowed_tools ?? [];
    } catch {
        return [];
    }
}

function allowedToolsLabel(policiesJSON: string): string {
    const tools = parseAllowedTools(policiesJSON);
    return tools.length ? tools.join(', ') : '—';
}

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
    createForm.value = {
        name: '',
        description: '',
        instructions: '',
        model_name: defaultModelName(),
        allowed_tools: [...DEFAULT_TOOLS],
    };
}

function openCreate() {
    resetCreateForm();
    createError.value = '';
    showCreate.value = true;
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
    if (!createForm.value.name.trim() || !createForm.value.instructions.trim()) {
        createError.value = '请填写名称与智能体角色提示词';
        return;
    }
    if (!createForm.value.model_name.trim()) {
        createError.value = '请选择模型（先在设置中添加模型提供商）';
        return;
    }
    const json = await apiFetch('/api/v1/agents', {
        method: 'POST',
        body: JSON.stringify({
            name: createForm.value.name.trim(),
            description: createForm.value.description.trim(),
            instructions: createForm.value.instructions.trim(),
            model_name: createForm.value.model_name.trim(),
            policies: { allowed_tools: [...createForm.value.allowed_tools] },
        }),
    });
    if (json.code === 0) {
        showCreate.value = false;
        resetCreateForm();
        msg.value = 'Agent 已创建';
        await load();
        return;
    }
    createError.value = json.message || '创建失败';
}

async function toggle(agentID: string) {
    if (openID.value === agentID) {
        openID.value = '';
        return;
    }
    const json = await apiFetch<{ items: AgentVersionRow[] }>(`/api/v1/agents/${agentID}/versions`);
    versions.value = json.code === 0 && json.data ? json.data.items : [];
    const latest = versions.value[versions.value.length - 1];
    const model = latest?.model_name || defaultModelName();
    editForm.value = {
        instructions: latest?.instructions || '',
        model_name: model,
        allowed_tools: latest ? parseAllowedTools(latest.policies_json) : [],
    };
    openID.value = agentID;
}

async function publish(agentID: string) {
    msg.value = '';
    if (!editForm.value.model_name.trim()) {
        msg.value = '请选择模型';
        return;
    }
    const json = await apiFetch(`/api/v1/agents/${agentID}`, {
        method: 'PUT',
        body: JSON.stringify({
            instructions: editForm.value.instructions,
            model_name: editForm.value.model_name,
            policies: { allowed_tools: [...editForm.value.allowed_tools] },
        }),
    });
    msg.value = json.code === 0 ? '已发布新版本' : json.message || '发布失败';
    if (json.code === 0) {
        openID.value = '';
        await toggle(agentID);
    }
}

function requestArchive(agentID: string) {
    archiveTargetID.value = agentID;
}

async function confirmArchive() {
    const agentID = archiveTargetID.value;
    archiveTargetID.value = '';
    if (!agentID) return;
    msg.value = '';
    const json = await apiFetch(`/api/v1/agents/${agentID}/archive`, { method: 'POST' });
    msg.value = json.code === 0 ? '已归档' : json.message || '归档失败';
    if (json.code === 0) {
        openID.value = '';
        await load();
    }
}
</script>

<template>
    <AppShell v-bind="props" title="编排 · Agents" @ready="load" @context-changed="load">
        <p class="mb-3 text-xs text-zinc-500">配置可复用的 Agent；删除即归档，版本表仍为 Append-Only。工具为进程内建目录，不可用户自建。</p>
        <nav class="mb-4 flex flex-wrap gap-1.5">
            <button
                v-for="p in [
                    { key: 'agents', label: 'Agents' },
                    { key: 'tools', label: 'Tools' },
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
        <p v-if="msg" class="mb-3 text-xs text-emerald-700">{{ msg }}</p>

        <template v-if="panel === 'tools'">
            <section class="rounded-xl border border-zinc-200 bg-white p-5">
                <h2 class="text-sm font-medium">内建工具目录（只读）</h2>
                <p class="mt-1 text-[11px] text-zinc-500">勾选授权在 Agents 表单完成；MCP 工具仅在运行时挂载后可用，此处不列出。</p>
                <ul class="mt-3 divide-y divide-zinc-100 text-xs">
                    <li v-for="t in catalog" :key="t.name" class="py-2.5">
                        <p class="font-mono font-medium">{{ t.name }}</p>
                        <p class="mt-0.5 text-zinc-600">{{ t.description }}</p>
                        <p class="mt-0.5 text-[11px] text-zinc-400">
                            permission: {{ t.required_permission || '—' }}
                            <span v-if="t.has_side_effect"> · side-effect</span>
                            <span v-if="t.requires_approval"> · needs approval</span>
                        </p>
                    </li>
                </ul>
                <p v-if="catalog.length === 0" class="mt-2 text-xs text-zinc-500">暂无工具目录。</p>
            </section>
        </template>

        <template v-else>
            <div class="mb-3 flex items-center justify-between gap-2">
                <h2 class="text-sm font-medium text-zinc-800">已有 Agents</h2>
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
                            <button type="button" class="underline" @click="toggle(agt.id)">版本</button>
                            <button type="button" class="text-zinc-500 underline" @click="requestArchive(agt.id)">归档</button>
                        </div>
                    </div>
                    <div v-if="openID === agt.id" class="mt-3 space-y-2 border-t border-zinc-100 pt-3">
                        <ul class="space-y-1 text-[11px] text-zinc-600">
                            <li v-for="ver in versions" :key="ver.id">
                                v{{ ver.version_number }} · {{ ver.model_name }} · {{ allowedToolsLabel(ver.policies_json) }}
                            </li>
                        </ul>
                        <div>
                            <p class="mb-1 text-[11px] font-medium text-zinc-700">模型</p>
                            <select v-model="editForm.model_name" class="w-full rounded border border-zinc-300 px-2 py-1">
                                <option v-if="!modelOptions.length" value="" disabled>请先在设置添加模型提供商</option>
                                <option
                                    v-if="editForm.model_name && !modelOptions.some((o) => o.value === editForm.model_name)"
                                    :value="editForm.model_name"
                                >
                                    {{ editForm.model_name }}（当前版本，未在提供商列表）
                                </option>
                                <option v-for="o in modelOptions" :key="o.value" :value="o.value">{{ o.label }}</option>
                            </select>
                        </div>
                        <div>
                            <p class="mb-1 text-[11px] font-medium text-zinc-700">允许的工具</p>
                            <div class="grid gap-1 sm:grid-cols-2">
                                <label
                                    v-for="t in catalog"
                                    :key="'e-' + t.name"
                                    class="flex items-start gap-2 rounded border border-zinc-200 bg-zinc-50 px-2 py-1 text-[11px]"
                                >
                                    <input
                                        type="checkbox"
                                        class="mt-0.5"
                                        :checked="editForm.allowed_tools.includes(t.name)"
                                        @change="toggleTool(editForm.allowed_tools, t.name, ($event.target as HTMLInputElement).checked)"
                                    />
                                    <span class="font-mono">{{ t.name }}</span>
                                </label>
                            </div>
                        </div>
                        <div>
                            <p class="mb-1 text-[11px] font-medium text-zinc-700">智能体角色提示词</p>
                            <textarea
                                v-model="editForm.instructions"
                                rows="2"
                                class="w-full rounded border border-zinc-300 px-2 py-1"
                                placeholder="定义该 Agent 的角色、目标与行为约束…"
                            />
                        </div>
                        <button type="button" class="rounded bg-zinc-900 px-2.5 py-1 text-white" @click="publish(agt.id)">发布新版本</button>
                    </div>
                </li>
            </ul>
            <p v-if="agents.length === 0" class="text-xs text-zinc-500">暂无 Agent。点击「添加」创建。</p>
        </template>

        <ResourceCreateModal
            :open="showCreate"
            title="添加 Agent"
            subtitle="创建后可在列表中发版与归档"
            @close="showCreate = false"
        >
            <form class="grid gap-2 sm:grid-cols-2" @submit.prevent="createAgent">
                <input v-model="createForm.name" required placeholder="名称（列表展示用）" class="rounded border border-zinc-300 px-2.5 py-1.5 text-xs" />
                <select v-model="createForm.model_name" required class="rounded border border-zinc-300 px-2.5 py-1.5 text-xs">
                    <option value="" disabled>选择模型</option>
                    <option v-for="o in modelOptions" :key="o.value" :value="o.value">{{ o.label }}</option>
                </select>
                <p v-if="!modelOptions.length" class="text-[11px] text-amber-700 sm:col-span-2">
                    暂无可用模型。请先到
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
                        placeholder="定义该 Agent 的角色、目标与行为约束（会作为系统提示词发给模型）"
                        class="w-full rounded border border-zinc-300 px-2.5 py-1.5 text-xs"
                    />
                </div>
                <p v-if="createError" class="text-xs text-red-600 sm:col-span-2">{{ createError }}</p>
                <button
                    type="submit"
                    class="w-fit rounded bg-zinc-900 px-3 py-1.5 text-xs text-white disabled:opacity-40"
                    :disabled="!modelOptions.length"
                >
                    创建
                </button>
            </form>
        </ResourceCreateModal>

        <ConfirmDialog
            :open="!!archiveTargetID"
            title="归档 Agent"
            message="确认归档该 Agent？归档后向导与列表将不再显示，历史版本仍保留。"
            confirm-label="归档"
            danger
            @cancel="archiveTargetID = ''"
            @confirm="confirmArchive"
        />
    </AppShell>
</template>
