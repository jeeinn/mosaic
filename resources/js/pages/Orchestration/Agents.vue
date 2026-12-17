<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import { router } from '@inertiajs/vue3';
import AppShell from '@/layouts/AppShell.vue';
import ConfirmDialog from '@/components/ConfirmDialog.vue';
import ResourceCreateModal from '@/components/ResourceCreateModal.vue';
import { apiFetch } from '@/lib/api';
import { useToast } from '@/composables/useToast';
import type { AgentRow, AppPageProps, ModelProviderSummary, ToolCatalogItem } from '@/lib/types';
import { t } from '@/lib/i18n';

const props = defineProps<AppPageProps>();
const toast = useToast();

type Panel = 'agents' | 'tools';
const panel = ref<Panel>('agents');

type ModelCatalogItem = { id: string; owned_by?: string };
const CUSTOM_MODEL = '__custom__';

const agents = ref<AgentRow[]>([]);
const catalog = ref<ToolCatalogItem[]>([]);
const providers = ref<ModelProviderSummary[]>([]);
const loaded = ref(false);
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
    try {
        const [ag, tl, mp] = await Promise.all([
            apiFetch<{ items: AgentRow[] }>('/api/v1/agents'),
            apiFetch<{ items: ToolCatalogItem[] }>('/api/v1/tools'),
            apiFetch<{ items: ModelProviderSummary[] }>('/api/v1/model-providers'),
        ]);
        if (ag.code === 0 && ag.data) agents.value = ag.data.items;
        if (tl.code === 0 && tl.data) catalog.value = tl.data.items;
        if (mp.code === 0 && mp.data) providers.value = mp.data.items;
    } finally {
        loaded.value = true;
    }
}

async function createAgent() {
    if (!createForm.value.model_provider_id || !createForm.value.model_name.trim()) {
        toast.error(t('select_a_provider_and_enter_a_model_id'));
        return;
    }
    if (!createForm.value.name.trim() || !createForm.value.instructions.trim()) {
        toast.error(t('enter_a_name_and_role_instructions'));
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
        toast.success(t('agent_created'));
        await load();
        return;
    }
    toast.error(json.message || t('creation_failed'));
}

function requestArchive(agentID: string) {
    archiveTargetID.value = agentID;
}

async function confirmArchive() {
    const agentID = archiveTargetID.value;
    archiveTargetID.value = '';
    if (!agentID) return;
    const json = await apiFetch(`/api/v1/agents/${agentID}/archive`, { method: 'POST' });
    if (json.code === 0) toast.success(t('archived'));
    else toast.error(json.message || t('archive_failed'));
    if (json.code === 0) await load();
}
</script>

<template>
    <AppShell v-bind="props" :title="t('orchestration_agents')" @ready="load" @context-changed="load">
        <p class="mb-3 text-xs text-zinc-500">{{ t('agents_create_help') }}</p>
        <nav class="mb-4 flex flex-wrap gap-1.5">
            <button
                v-for="p in [
                    { key: 'agents', label: t('agents') },
                    { key: 'tools', label: t('tools') },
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
                <h2 class="text-sm font-medium">{{ t('built_in_tool_catalog_read_only') }}</h2>
                <p class="mt-1 text-[11px] text-zinc-500">{{ t('agents_tools_help') }}</p>
                <ul class="mt-3 divide-y divide-zinc-100 text-xs">
                    <li v-for="tool in catalog" :key="tool.name" class="py-2.5">
                        <p class="font-mono font-medium">{{ tool.name }}</p>
                        <p class="mt-0.5 text-zinc-600">{{ tool.description }}</p>
                        <p class="mt-0.5 text-[11px] text-zinc-400">
                            {{ t('required_permissions') }}{{ tool.required_permission || '—' }}
                            <span v-if="tool.has_side_effect"> {{ t('has_side_effects') }}</span>
                            <span v-if="tool.requires_approval"> {{ t('needs_approval') }}</span>
                        </p>
                    </li>
                </ul>
                <p v-if="!loaded" class="mt-2 text-xs text-zinc-500">{{ t('loading') }}</p>
                <p v-else-if="catalog.length === 0" class="mt-2 text-xs text-zinc-500">{{ t('no_tool_catalog') }}</p>
            </section>
        </template>

        <template v-else>
            <div class="mb-3 flex items-center justify-between gap-2">
                <h2 class="text-sm font-medium text-zinc-800">{{ t('existing_agents') }}</h2>
                <button type="button" class="rounded bg-zinc-900 px-3 py-1.5 text-xs text-white" @click="openCreate">{{ t('add') }}</button>
            </div>

            <ul class="space-y-2">
                <li v-for="agt in agents" :key="agt.id" class="rounded-xl border border-zinc-200 bg-white px-4 py-3 text-xs">
                    <div class="flex flex-wrap items-center justify-between gap-2">
                        <div>
                            <span class="font-medium">{{ agt.name }}</span>
                            <span class="ml-2 text-zinc-500">{{ agt.description }}</span>
                        </div>
                        <div class="flex gap-2">
                            <button type="button" class="underline" @click="router.visit(`/orchestration/agents/${agt.id}`)">{{ t('publish') }}</button>
                            <button type="button" class="text-zinc-500 underline" @click="requestArchive(agt.id)">{{ t('archive') }}</button>
                        </div>
                    </div>
                </li>
            </ul>
            <p v-if="!loaded" class="text-xs text-zinc-500">{{ t('loading') }}</p>
            <p v-else-if="agents.length === 0" class="text-xs text-zinc-500">{{ t('no_agents_yet_click_add_to_create_one') }}</p>
        </template>

        <ResourceCreateModal
            :open="showCreate"
            :title="t('add_agent')"
            :subtitle="t('select_model_provider_and_model')"
            @close="showCreate = false"
        >
            <form class="grid gap-2 sm:grid-cols-2" @submit.prevent="createAgent">
                <input v-model="createForm.name" required :placeholder="t('name_shown_in_lists')" class="rounded border border-zinc-300 px-2.5 py-1.5 text-xs sm:col-span-2" />
                <div>
                    <p class="mb-1 text-xs font-medium text-zinc-700">{{ t('model_providers') }}</p>
                    <select v-model="createForm.model_provider_id" required class="w-full rounded border border-zinc-300 px-2.5 py-1.5 text-xs">
                        <option value="" disabled>{{ t('select_provider') }}</option>
                        <option v-for="p in activeProviders" :key="p.id" :value="p.id">
                            {{ p.name }}（{{ p.provider_type }}）{{ p.is_default ? t('default_dot') : '' }}
                        </option>
                    </select>
                </div>
                <div>
                    <p class="mb-1 text-xs font-medium text-zinc-700">{{ t('model_id') }}</p>
                    <select
                        v-if="createModels.length && createModelMode === 'catalog'"
                        required
                        class="w-full rounded border border-zinc-300 px-2.5 py-1.5 text-xs"
                        :value="createForm.model_name"
                        @change="onCreateModelSelect(($event.target as HTMLSelectElement).value)"
                    >
                        <option v-for="m in createModels" :key="m.id" :value="m.id">{{ m.id }}</option>
                        <option :value="CUSTOM_MODEL">{{ t('custom') }}</option>
                    </select>
                    <template v-else>
                        <input
                            v-model="createForm.model_name"
                            required
                            :placeholder="t('e_g_deepseek_v4_flash')"
                            class="w-full rounded border border-zinc-300 px-2.5 py-1.5 text-xs"
                        />
                        <button
                            v-if="createModels.length"
                            type="button"
                            class="mt-1 text-[10px] text-zinc-500 underline"
                            @click="createModelMode = 'catalog'; createForm.model_name = pickDefaultModel(createModels, createForm.model_provider_id, createForm.model_name)"
                        >
                            {{ t('switch_back_to_catalog') }}
                        </button>
                    </template>
                </div>
                <p v-if="!activeProviders.length" class="text-[11px] text-amber-700 sm:col-span-2">
                    {{ t('no_available_providers_go_to') }}
                    <a href="/settings" class="underline">{{ t('settings') }}</a>
                    {{ t('add_a_model_provider') }}
                </p>
                <input
                    v-model="createForm.description"
                    :placeholder="t('description_shown_in_ui_not_sent_in_model_prompts')"
                    class="rounded border border-zinc-300 px-2.5 py-1.5 text-xs sm:col-span-2"
                />
                <div class="sm:col-span-2">
                    <p class="mb-1.5 text-xs font-medium text-zinc-700">{{ t('allowed_tools') }}</p>
                    <div class="grid gap-1.5 sm:grid-cols-2">
                        <label
                            v-for="tool in catalog"
                            :key="tool.name"
                            class="flex items-start gap-2 rounded border border-zinc-200 bg-zinc-50 px-2 py-1.5 text-[11px]"
                        >
                            <input
                                type="checkbox"
                                class="mt-0.5"
                                :checked="createForm.allowed_tools.includes(tool.name)"
                                @change="toggleTool(createForm.allowed_tools, tool.name, ($event.target as HTMLInputElement).checked)"
                            />
                            <span>
                                <span class="font-mono">{{ tool.name }}</span>
                                <span class="mt-0.5 block text-zinc-500">{{ tool.description }}</span>
                            </span>
                        </label>
                    </div>
                    <p v-if="unknownSelected.length" class="mt-1 text-[11px] text-amber-700">
                        {{ t('other_tools_not_in_catalog') }}{{ unknownSelected.join(', ') }}
                    </p>
                </div>
                <div class="sm:col-span-2">
                    <p class="mb-1 text-xs font-medium text-zinc-700">{{ t('agent_role_instructions') }}</p>
                    <textarea
                        v-model="createForm.instructions"
                        required
                        rows="3"
                        :placeholder="t('agents_description_help')"
                        class="w-full rounded border border-zinc-300 px-2.5 py-1.5 text-xs"
                    />
                </div>
                <button
                    type="submit"
                    class="w-fit rounded bg-zinc-900 px-3 py-1.5 text-xs text-white disabled:opacity-40"
                    :disabled="!activeProviders.length"
                >
                    {{ t('create') }}
                </button>
            </form>
        </ResourceCreateModal>

        <ConfirmDialog
            :open="!!archiveTargetID"
            :title="t('archive_agent')"
            :message="t('agents_archive_confirm')"
            :confirm-label="t('archive')"
            danger
            @cancel="archiveTargetID = ''"
            @confirm="confirmArchive"
        />
    </AppShell>
</template>
