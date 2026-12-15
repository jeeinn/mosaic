<script setup lang="ts">
import { computed, ref } from 'vue';
import { router } from '@inertiajs/vue3';
import AppShell from '@/layouts/AppShell.vue';
import { apiFetch } from '@/lib/api';
import type { AgentRow, AgentVersionRow, AppPageProps, ModelProviderSummary, ToolCatalogItem } from '@/lib/types';
import { t } from '@/lib/i18n';

const props = defineProps<AppPageProps & { agent_id: string }>();

type ModelCatalogItem = { id: string; owned_by?: string };
const CUSTOM_MODEL = '__custom__';

const agent = ref<AgentRow | null>(null);
const versions = ref<AgentVersionRow[]>([]);
const catalog = ref<ToolCatalogItem[]>([]);
const providers = ref<ModelProviderSummary[]>([]);
const models = ref<ModelCatalogItem[]>([]);
const modelMode = ref<'catalog' | 'custom'>('custom');
const msg = ref('');
const form = ref({
    instructions: '',
    model_provider_id: '',
    model_name: '',
    allowed_tools: [] as string[],
});

const activeProviders = computed(() => providers.value.filter((p) => p.status === 'active'));

function providerByID(id: string) {
    return activeProviders.value.find((p) => p.id === id);
}

function parseAllowedTools(policiesJSON: string): string[] {
    try {
        const parsed = JSON.parse(policiesJSON) as { allowed_tools?: string[] };
        return parsed.allowed_tools ?? [];
    } catch {
        return [];
    }
}

function providerLabel(id?: string): string {
    if (!id) return t('organization_default');
    const p = providers.value.find((x) => x.id === id);
    return p ? p.name : id;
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

async function onProviderChange() {
    const id = form.value.model_provider_id;
    const list = await loadProviderModels(id);
    models.value = list;
    if (list.length) {
        modelMode.value = 'catalog';
        form.value.model_name = pickDefaultModel(list, id, form.value.model_name);
    } else {
        modelMode.value = 'custom';
        const p = providerByID(id);
        if (p) form.value.model_name = p.default_model;
    }
}

function onModelSelect(value: string) {
    if (value === CUSTOM_MODEL) {
        modelMode.value = 'custom';
        return;
    }
    modelMode.value = 'catalog';
    form.value.model_name = value;
}

async function load() {
    msg.value = '';
    const [ag, tl, mp, ver] = await Promise.all([
        apiFetch<{ items: AgentRow[] }>('/api/v1/agents'),
        apiFetch<{ items: ToolCatalogItem[] }>('/api/v1/tools'),
        apiFetch<{ items: ModelProviderSummary[] }>('/api/v1/model-providers'),
        apiFetch<{ items: AgentVersionRow[] }>(`/api/v1/agents/${props.agent_id}/versions`),
    ]);
    if (tl.code === 0 && tl.data) catalog.value = tl.data.items;
    if (mp.code === 0 && mp.data) providers.value = mp.data.items;
    if (ag.code === 0 && ag.data) {
        agent.value = ag.data.items.find((a) => a.id === props.agent_id) || null;
    }
    versions.value = ver.code === 0 && ver.data ? ver.data.items : [];
    const latest = versions.value[versions.value.length - 1];
    const pid = latest?.model_provider_id || activeProviders.value.find((p) => p.is_default)?.id || activeProviders.value[0]?.id || '';
    const modelName = latest?.model_name || providerByID(pid)?.default_model || '';
    form.value = {
        instructions: latest?.instructions || '',
        model_provider_id: pid,
        model_name: modelName,
        allowed_tools: latest ? parseAllowedTools(latest.policies_json) : [],
    };
    const list = await loadProviderModels(pid);
    models.value = list;
    if (list.length && list.some((m) => m.id === modelName)) modelMode.value = 'catalog';
    else if (list.length) {
        modelMode.value = modelName ? 'custom' : 'catalog';
        if (!modelName) form.value.model_name = pickDefaultModel(list, pid);
    } else modelMode.value = 'custom';
}

async function publish() {
    msg.value = '';
    if (!form.value.model_provider_id || !form.value.model_name.trim()) {
        msg.value = t('select_a_provider_and_enter_a_model_id');
        return;
    }
    const json = await apiFetch(`/api/v1/agents/${props.agent_id}`, {
        method: 'PUT',
        body: JSON.stringify({
            instructions: form.value.instructions,
            model_provider_id: form.value.model_provider_id,
            model_name: form.value.model_name.trim(),
            policies: { allowed_tools: [...form.value.allowed_tools] },
        }),
    });
    if (json.code === 0) {
        router.visit('/orchestration/agents');
        return;
    }
    msg.value = json.message || t('publish_failed');
}
</script>

<template>
    <AppShell v-bind="props" :title="t('orchestration_publish_agent')" @ready="load" @context-changed="load">
        <div class="mb-4 flex flex-wrap items-center justify-between gap-2">
            <p class="text-xs text-zinc-500">
                {{ agent?.name || props.agent_id }} {{ t('append_only_publish_a_new_version') }}
            </p>
            <a href="/orchestration/agents" class="text-xs text-zinc-500 underline">{{ t('back_to_list') }}</a>
        </div>
        <p v-if="msg" class="mb-3 text-xs text-red-600">{{ msg }}</p>

        <section class="mb-4 rounded-xl border border-zinc-200 bg-white p-5">
            <h2 class="text-sm font-medium">{{ t('version_history') }}</h2>
            <ul class="mt-2 space-y-1 text-[11px] text-zinc-600">
                <li v-for="ver in versions" :key="ver.id">
                    v{{ ver.version_number }} · {{ providerLabel(ver.model_provider_id) }} · {{ ver.model_name }} ·
                    {{ allowedToolsLabel(ver.policies_json) }}
                </li>
            </ul>
            <p v-if="!versions.length" class="mt-2 text-xs text-zinc-500">{{ t('no_versions') }}</p>
        </section>

        <section class="rounded-xl border border-zinc-200 bg-white p-5">
            <form class="space-y-3" @submit.prevent="publish">
                <div class="grid gap-2 sm:grid-cols-2">
                    <div>
                        <p class="mb-1 text-xs font-medium text-zinc-700">{{ t('model_providers') }}</p>
                        <select
                            v-model="form.model_provider_id"
                            class="w-full rounded border border-zinc-300 px-2.5 py-1.5 text-xs"
                            @change="onProviderChange"
                        >
                            <option v-if="!activeProviders.length" value="" disabled>{{ t('add_a_provider_in_settings_first') }}</option>
                            <option v-for="p in activeProviders" :key="p.id" :value="p.id">
                                {{ p.name }}（{{ p.provider_type }}）{{ p.is_default ? t('default_dot') : '' }}
                            </option>
                        </select>
                    </div>
                    <div>
                        <p class="mb-1 text-xs font-medium text-zinc-700">{{ t('model_id') }}</p>
                        <select
                            v-if="models.length && modelMode === 'catalog'"
                            class="w-full rounded border border-zinc-300 px-2.5 py-1.5 text-xs"
                            :value="form.model_name"
                            @change="onModelSelect(($event.target as HTMLSelectElement).value)"
                        >
                            <option v-for="m in models" :key="m.id" :value="m.id">{{ m.id }}</option>
                            <option :value="CUSTOM_MODEL">{{ t('custom') }}</option>
                        </select>
                        <template v-else>
                            <input
                                v-model="form.model_name"
                                class="w-full rounded border border-zinc-300 px-2.5 py-1.5 text-xs"
                                :placeholder="t('e_g_deepseek_v4_flash')"
                            />
                            <button
                                v-if="models.length"
                                type="button"
                                class="mt-1 text-[10px] text-zinc-500 underline"
                                @click="modelMode = 'catalog'; form.model_name = pickDefaultModel(models, form.model_provider_id, form.model_name)"
                            >
                                {{ t('switch_back_to_catalog') }}
                            </button>
                        </template>
                    </div>
                </div>
                <div>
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
                                :checked="form.allowed_tools.includes(tool.name)"
                                @change="toggleTool(form.allowed_tools, tool.name, ($event.target as HTMLInputElement).checked)"
                            />
                            <span class="font-mono">{{ tool.name }}</span>
                        </label>
                    </div>
                </div>
                <div>
                    <p class="mb-1 text-xs font-medium text-zinc-700">{{ t('agent_role_instructions') }}</p>
                    <textarea
                        v-model="form.instructions"
                        rows="4"
                        class="w-full rounded border border-zinc-300 px-2.5 py-1.5 text-xs"
                        :placeholder="t('define_the_agent_s_role_goals_and_behavioral_constraints')"
                    />
                </div>
                <button type="submit" class="rounded bg-zinc-900 px-3 py-1.5 text-xs text-white">{{ t('publish_new_version') }}</button>
            </form>
        </section>
    </AppShell>
</template>
