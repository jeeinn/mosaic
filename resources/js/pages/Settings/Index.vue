<script setup lang="ts">
import { computed, onUnmounted, ref, watch } from 'vue';
import AppShell from '@/layouts/AppShell.vue';
import ConfirmDialog from '@/components/ConfirmDialog.vue';
import { apiFetch } from '@/lib/api';
import { useToast } from '@/composables/useToast';
import { t } from '@/lib/i18n';
import type {
    AppPageProps,
    MemberRow,
    ModelProviderSummary,
    SecretSummary,
    WebhookRow,
} from '@/lib/types';

const props = defineProps<AppPageProps>();
const toast = useToast();

type Tab = 'model' | 'members' | 'integrations';
const tab = ref<Tab>('model');

const secrets = ref<SecretSummary[]>([]);
const secretName = ref('');
const secretProvider = ref('openai');
const secretValue = ref('');
const editingSecretID = ref('');
const editingSecretPreview = ref('');
const deleteTarget = ref<null | { kind: 'secret' | 'provider'; id: string; name: string }>(null);
const deleteBusy = ref(false);
const providers = ref<ModelProviderSummary[]>([]);
const providerTestingID = ref('');
const providerName = ref('');
const providerType = ref('openai');
const providerBaseURL = ref('');
const providerModel = ref('gpt-4o-mini');
const providerSecretID = ref('');
const providerIsDefault = ref(true);
const editingProviderID = ref('');
const probedModels = ref<{ id: string }[]>([]);
const probingModels = ref(false);
const modelListOpen = ref(false);
const modelListFiltering = ref(false);
const modelFieldEl = ref<HTMLElement | null>(null);
let probeSeq = 0;
let modelListCloseTimer = 0;

function onModelListPointerDown(event: Event) {
    const target = event.target;
    if (target instanceof Node && modelFieldEl.value?.contains(target)) return;
    modelListOpen.value = false;
}

watch(modelListOpen, (open) => {
    document.removeEventListener('pointerdown', onModelListPointerDown);
    if (open) document.addEventListener('pointerdown', onModelListPointerDown);
});

onUnmounted(() => {
    document.removeEventListener('pointerdown', onModelListPointerDown);
    window.clearTimeout(modelListCloseTimer);
});

const filteredProbedModels = computed(() => {
    if (!modelListFiltering.value) return probedModels.value;
    const query = providerModel.value.trim().toLowerCase();
    if (!query) return probedModels.value;
    return probedModels.value.filter((model) => model.id.toLowerCase().includes(query));
});

function openModelList() {
    window.clearTimeout(modelListCloseTimer);
    if (!probedModels.value.length) return;
    modelListFiltering.value = false;
    modelListOpen.value = true;
}

function onModelInput() {
    if (!probedModels.value.length) return;
    modelListFiltering.value = true;
    modelListOpen.value = true;
}

function pickModel(id: string) {
    providerModel.value = id;
    modelListOpen.value = false;
    modelListFiltering.value = false;
}

function closeModelList() {
    window.clearTimeout(modelListCloseTimer);
    modelListCloseTimer = window.setTimeout(() => {
        modelListOpen.value = false;
    }, 120);
}

watch([providerType, providerBaseURL, providerSecretID], () => {
    probeSeq += 1;
    probedModels.value = [];
    modelListOpen.value = false;
});

async function probeModels() {
    if (probingModels.value) return;
    if (providerType.value !== 'mock' && !providerSecretID.value) {
        toast.error(t('model_probe_need_secret'));
        return;
    }
    const seq = ++probeSeq;
    probingModels.value = true;
    window.clearTimeout(modelListCloseTimer);
    try {
        const json = await apiFetch<{ items: { id: string }[] }>('/api/v1/model-providers/probe', {
            method: 'POST',
            body: JSON.stringify({
                provider_type: providerType.value,
                base_url: providerBaseURL.value.trim(),
                secret_id: providerType.value === 'mock' ? '' : providerSecretID.value,
            }),
        });
        if (seq !== probeSeq) return;
        if (json.code !== 0 || !json.data) {
            probedModels.value = [];
            modelListOpen.value = false;
            toast.error(json.message || t('model_probe_failed'));
            return;
        }
        const items = (json.data.items ?? []).filter((item) => item.id);
        probedModels.value = items;
        if (!items.length) {
            modelListOpen.value = false;
            toast.info(t('models_probe_empty'));
        } else {
            window.clearTimeout(modelListCloseTimer);
            modelListFiltering.value = false;
            modelListOpen.value = true;
        }
    } finally {
        if (seq === probeSeq) probingModels.value = false;
    }
}

const members = ref<MemberRow[]>([]);
const memberInviteForm = ref({ email: '', role: 'member' });

const webhooks = ref<WebhookRow[]>([]);
const webhookForm = ref({
    url: '',
    secret_id: '',
    events: 'mission_run.failed,mission_run.completed',
    allow_private: false,
});
const webhookSecretName = ref('');
const webhookSecretValue = ref('');

/** LLM API keys only — ssh_deploy_key / webhook live elsewhere. */
const modelSecrets = computed(() =>
    secrets.value.filter(
        (s) => (s.provider_type === 'openai' || s.provider_type === 'anthropic') && s.status === 'active',
    ),
);

function webhookSecrets() {
    return secrets.value.filter((s) => s.provider_type === 'webhook' && s.status === 'active');
}

async function load() {
    const [sec, prov, mem, wh] = await Promise.all([
        apiFetch<{ items: SecretSummary[] }>('/api/v1/secrets'),
        apiFetch<{ items: ModelProviderSummary[] }>('/api/v1/model-providers'),
        apiFetch<{ items: MemberRow[] }>('/api/v1/members'),
        apiFetch<{ items: WebhookRow[] }>('/api/v1/webhooks'),
    ]);
    if (sec.code === 0 && sec.data) {
        secrets.value = sec.data.items;
        const model = modelSecrets.value;
        if (!providerSecretID.value && model.length) providerSecretID.value = model[0].secret_id;
        const whSec = webhookSecrets();
        if (!webhookForm.value.secret_id && whSec.length) webhookForm.value.secret_id = whSec[0].secret_id;
    }
    if (prov.code === 0 && prov.data) providers.value = prov.data.items;
    if (mem.code === 0 && mem.data) members.value = mem.data.items;
    if (wh.code === 0 && wh.data) webhooks.value = wh.data.items;
}

// U-13: a provider you cannot reach is worse than no provider — surface it before saving agents.
async function testProvider(p: ModelProviderSummary) {
    providerTestingID.value = p.id;
    try {
        const json = await apiFetch<{ items: { id: string }[] }>(`/api/v1/model-providers/${p.id}/models`);
        if (json.code !== 0 || !json.data) {
            toast.error(`${p.name} · ${t('connection_failed_msg', { msg: json.message || t('unknown_error') })}`);
            return;
        }
        const n = json.data.items.length;
        if (n > 0) toast.success(`${p.name} · ${t('connection_ok_n_models_available', { n })}`);
        else toast.info(`${p.name} · ${t('connection_ok_but_the_gateway_returned_no_model_list')}`);
    } catch {
        toast.error(`${p.name} · ${t('connection_failed_network_or_credential_error')}`);
    } finally {
        providerTestingID.value = '';
    }
}

function resetSecretForm() {
    editingSecretID.value = '';
    editingSecretPreview.value = '';
    secretName.value = '';
    secretProvider.value = 'openai';
    secretValue.value = '';
}

function editSecret(secret: SecretSummary) {
    editingSecretID.value = secret.secret_id;
    editingSecretPreview.value = secret.masked_preview;
    secretName.value = secret.name;
    secretProvider.value = secret.provider_type === 'anthropic' ? 'anthropic' : 'openai';
    secretValue.value = '';
}

async function saveSecret() {
    const editing = editingSecretID.value;
    if (!secretName.value.trim() || (!editing && !secretValue.value.trim())) return;
    const json = await apiFetch(editing ? `/api/v1/secrets/${editing}` : '/api/v1/secrets', {
        method: editing ? 'PATCH' : 'POST',
        body: JSON.stringify({
            name: secretName.value.trim(),
            provider_type: secretProvider.value,
            value: secretValue.value,
        }),
    });
    if (json.code === 0) {
        resetSecretForm();
        toast.success(editing ? t('secret_updated') : t('secret_saved'));
        await load();
    } else {
        toast.error(json.message || t('save_failed'));
    }
}

async function confirmDelete() {
    const target = deleteTarget.value;
    if (!target || deleteBusy.value) return;
    deleteBusy.value = true;
    try {
        const path = target.kind === 'secret' ? `/api/v1/secrets/${target.id}` : `/api/v1/model-providers/${target.id}`;
        const json = await apiFetch(path, { method: 'DELETE' });
        if (json.code !== 0) {
            toast.error(json.message || t('delete_failed'));
            return;
        }
        if (target.kind === 'secret' && editingSecretID.value === target.id) resetSecretForm();
        if (target.kind === 'provider' && editingProviderID.value === target.id) resetProviderForm();
        toast.success(target.kind === 'secret' ? t('secret_deleted') : t('provider_deleted'));
        deleteTarget.value = null;
        await load();
    } finally {
        deleteBusy.value = false;
    }
}

function resetProviderForm() {
    editingProviderID.value = '';
    providerName.value = '';
    providerType.value = 'openai';
    providerBaseURL.value = '';
    providerModel.value = 'gpt-4o-mini';
    providerIsDefault.value = true;
    probedModels.value = [];
    modelListOpen.value = false;
}

function editProvider(provider: ModelProviderSummary) {
    editingProviderID.value = provider.id;
    providerName.value = provider.name;
    providerType.value = provider.provider_type;
    providerBaseURL.value = provider.base_url || '';
    providerModel.value = provider.default_model;
    providerSecretID.value = provider.secret_id || '';
    providerIsDefault.value = provider.is_default;
    probedModels.value = [];
    modelListOpen.value = false;
}

async function saveProvider() {
    if (!providerName.value.trim() || !providerModel.value.trim()) return;
    const editing = editingProviderID.value;
    const json = await apiFetch(editing ? `/api/v1/model-providers/${editing}` : '/api/v1/model-providers', {
        method: editing ? 'PATCH' : 'POST',
        body: JSON.stringify({
            name: providerName.value.trim(),
            provider_type: providerType.value,
            base_url: providerBaseURL.value.trim(),
            default_model: providerModel.value.trim(),
            secret_id: providerType.value === 'mock' ? '' : providerSecretID.value,
            is_default: providerIsDefault.value,
        }),
    });
    if (json.code === 0) {
        resetProviderForm();
        toast.success(editing ? t('provider_updated') : t('model_provider_saved'));
        await load();
    } else {
        toast.error(json.message || t('save_failed'));
    }
}

async function inviteMember() {
    if (!memberInviteForm.value.email.trim()) return;
    const json = await apiFetch('/api/v1/members', {
        method: 'POST',
        body: JSON.stringify(memberInviteForm.value),
    });
    if (json.code === 0) toast.success(t('member_added'));
    else toast.error(json.message || t('add_failed'));
    if (json.code === 0) {
        memberInviteForm.value.email = '';
        await load();
    }
}

async function changeMemberRole(memberID: string, role: string) {
    const json = await apiFetch(`/api/v1/members/${memberID}`, {
        method: 'PUT',
        body: JSON.stringify({ role }),
    });
    if (json.code === 0) toast.success(t('role_updated'));
    else toast.error(json.message || t('update_failed'));
    await load();
}

async function removeMember(memberID: string) {
    const json = await apiFetch(`/api/v1/members/${memberID}`, { method: 'DELETE' });
    if (json.code === 0) toast.success(t('member_removed'));
    else toast.error(json.message || t('remove_failed'));
    await load();
}

async function createWebhookSecret() {
    if (!webhookSecretName.value.trim() || !webhookSecretValue.value.trim()) return;
    const json = await apiFetch<{ secret_id?: string }>('/api/v1/secrets', {
        method: 'POST',
        body: JSON.stringify({
            name: webhookSecretName.value,
            provider_type: 'webhook',
            value: webhookSecretValue.value,
        }),
    });
    if (json.code !== 0) {
        toast.error(json.message || t('failed_to_create_signing_secret'));
        return;
    }
    webhookSecretName.value = '';
    webhookSecretValue.value = '';
    toast.success(t('webhook_signing_secret_saved'));
    await load();
    if (json.data?.secret_id) webhookForm.value.secret_id = json.data.secret_id;
}

async function createWebhook() {
    if (!webhookForm.value.url.trim() || !webhookForm.value.secret_id) return;
    const events = webhookForm.value.events.split(',').map((e) => e.trim()).filter(Boolean);
    const json = await apiFetch('/api/v1/webhooks', {
        method: 'POST',
        body: JSON.stringify({
            url: webhookForm.value.url.trim(),
            secret_id: webhookForm.value.secret_id,
            events,
            allow_private: webhookForm.value.allow_private,
        }),
    });
    if (json.code === 0) toast.success(t('webhook_created'));
    else toast.error(json.message || t('creation_failed'));
    if (json.code === 0) {
        webhookForm.value.url = '';
        await load();
    }
}

async function deleteWebhook(id: string) {
    const json = await apiFetch(`/api/v1/webhooks/${id}`, { method: 'DELETE' });
    if (json.code === 0) toast.success(t('webhook_deleted'));
    else toast.error(json.message || t('delete_failed'));
    if (json.code === 0) await load();
}

</script>

<template>
    <AppShell v-bind="props" :title="t('settings')" @ready="load" @context-changed="load">
        <nav class="mb-4 flex flex-wrap gap-1.5">
            <button
                v-for="tabItem in [
                    { key: 'model', label: t('model_and_credentials') },
                    { key: 'members', label: t('members') },
                    { key: 'integrations', label: t('notifications_and_external_tools') },
                ]"
                :key="tabItem.key"
                type="button"
                class="rounded-md px-3 py-1.5 text-xs font-medium"
                :class="tab === tabItem.key ? 'bg-zinc-900 text-white' : 'bg-white text-zinc-600 ring-1 ring-zinc-200'"
                @click="tab = tabItem.key as Tab"
            >
                {{ tabItem.label }}
            </button>
        </nav>

        <template v-if="tab === 'model'">
            <section class="rounded-xl border border-zinc-200 bg-white p-5 shadow-xs">
                <h2 class="text-sm font-semibold">{{ t('model_credentials') }}</h2>
                <p v-if="editingSecretID" class="mt-2 text-[11px] text-zinc-500">{{ t('editing_secret', { name: secretName }) }}</p>
                <form class="mt-3 grid grid-cols-1 items-start gap-2 sm:grid-cols-4" @submit.prevent="saveSecret">
                    <div>
                        <label for="secret-name" class="mb-1 block text-[11px] font-medium text-zinc-500">{{ t('secret_name') }}</label>
                        <input id="secret-name" v-model="secretName" class="w-full rounded border border-zinc-300 px-2.5 py-1.5 text-xs" />
                    </div>
                    <div>
                        <label for="secret-provider" class="mb-1 block text-[11px] font-medium text-zinc-500">{{ t('field_type') }}</label>
                        <select id="secret-provider" v-model="secretProvider" class="w-full rounded border border-zinc-300 px-2.5 py-1.5 text-xs">
                            <option value="openai">{{ t('openai_compatible') }}</option>
                            <option value="anthropic">Anthropic</option>
                        </select>
                    </div>
                    <div>
                        <label for="secret-value" class="mb-1 block text-[11px] font-medium text-zinc-500">{{ t('api_key') }}</label>
                        <input
                            id="secret-value"
                            v-model="secretValue"
                            type="password"
                            autocomplete="new-password"
                            :placeholder="editingSecretID ? t('secret_value_keep') : ''"
                            class="w-full rounded border border-zinc-300 px-2.5 py-1.5 text-xs"
                        />
                        <p v-if="editingSecretID" class="mt-1 font-mono text-[11px] text-zinc-400">{{ editingSecretPreview }}</p>
                    </div>
                    <div>
                        <span class="mb-1 block text-[11px] font-medium invisible" aria-hidden="true">&nbsp;</span>
                        <div class="flex gap-2">
                            <button type="submit" class="rounded border border-transparent bg-zinc-900 px-3 py-1.5 text-xs text-white">{{ editingSecretID ? t('save') : t('save_encrypted') }}</button>
                            <button v-if="editingSecretID" type="button" class="rounded border border-zinc-300 bg-white px-3 py-1.5 text-xs text-zinc-700" @click="resetSecretForm">
                                {{ t('cancel') }}
                            </button>
                        </div>
                    </div>
                </form>
                <ul class="mt-3 space-y-1.5 text-xs">
                    <li v-for="sec in modelSecrets" :key="sec.secret_id" class="flex flex-wrap items-center justify-between gap-2 rounded bg-zinc-50 px-3 py-2">
                        <span>{{ sec.name }} ({{ sec.provider_type }}) <span class="font-mono text-zinc-500">{{ sec.masked_preview }}</span></span>
                        <span class="flex items-center gap-1.5">
                            <button type="button" class="rounded border border-zinc-300 bg-white px-2 py-0.5 text-[11px] text-zinc-700" @click="editSecret(sec)">
                                {{ t('edit') }}
                            </button>
                            <button type="button" class="rounded border border-zinc-300 bg-white px-2 py-0.5 text-[11px] text-red-700" @click="deleteTarget = { kind: 'secret', id: sec.secret_id, name: sec.name }">
                                {{ t('delete') }}
                            </button>
                        </span>
                    </li>
                    <li v-if="modelSecrets.length === 0" class="text-zinc-500">{{ t('no_model_api_key_yet_save_one_encrypted_above_first') }}</li>
                </ul>
            </section>
            <section class="relative z-10 mt-4 rounded-xl border border-zinc-200 bg-white p-5 shadow-xs">
                <h2 class="text-sm font-semibold">{{ t('model_providers') }}</h2>
                <p v-if="editingProviderID" class="mt-2 text-[11px] text-zinc-500">{{ t('editing_provider', { name: providerName }) }}</p>
                <form class="mt-3 grid grid-cols-1 items-start gap-2 sm:grid-cols-2" @submit.prevent="saveProvider">
                    <div>
                        <label for="provider-name" class="mb-1 block text-[11px] font-medium text-zinc-500">{{ t('provider_name') }}</label>
                        <input id="provider-name" v-model="providerName" class="w-full rounded border border-zinc-300 px-2.5 py-1.5 text-xs" />
                    </div>
                    <div>
                        <label for="provider-type" class="mb-1 block text-[11px] font-medium text-zinc-500">{{ t('field_type') }}</label>
                        <select id="provider-type" v-model="providerType" class="w-full rounded border border-zinc-300 px-2.5 py-1.5 text-xs">
                            <option value="openai">{{ t('openai_compatible') }}</option>
                            <option value="anthropic">Anthropic</option>
                            <option value="mock">{{ t('test_model') }}</option>
                        </select>
                    </div>
                    <div>
                        <label for="provider-base-url" class="mb-1 block text-[11px] font-medium text-zinc-500">{{ t('base_url_optional') }}</label>
                        <input id="provider-base-url" v-model="providerBaseURL" class="w-full rounded border border-zinc-300 px-2.5 py-1.5 text-xs" />
                    </div>
                    <div ref="modelFieldEl" class="relative z-10">
                        <label for="provider-model" class="mb-1 block text-[11px] font-medium text-zinc-500">{{ t('default_model') }}</label>
                        <div class="flex items-start gap-1">
                            <div class="relative min-w-0 flex-1">
                                <input
                                    id="provider-model"
                                    v-model="providerModel"
                                    class="w-full rounded border border-zinc-300 px-2.5 py-1.5 text-xs"
                                    role="combobox"
                                    aria-autocomplete="list"
                                    aria-controls="provider-model-listbox"
                                    :aria-expanded="modelListOpen"
                                    @focus="openModelList"
                                    @input="onModelInput"
                                    @blur="closeModelList"
                                />
                                <ul
                                    v-if="modelListOpen && filteredProbedModels.length"
                                    id="provider-model-listbox"
                                    class="absolute left-0 right-0 top-full z-20 mt-1 max-h-48 overflow-auto rounded-md border border-zinc-200 bg-white py-1 shadow-lg"
                                    role="listbox"
                                >
                                    <li v-for="model in filteredProbedModels" :key="model.id">
                                        <button
                                            type="button"
                                            class="block w-full px-2.5 py-1.5 text-left text-xs text-zinc-700 hover:bg-zinc-100"
                                            :class="model.id === providerModel ? 'bg-zinc-100 font-medium text-zinc-900' : ''"
                                            role="option"
                                            :aria-selected="model.id === providerModel"
                                            @mousedown.prevent="pickModel(model.id)"
                                        >
                                            {{ model.id }}
                                        </button>
                                    </li>
                                </ul>
                            </div>
                            <button
                                type="button"
                                class="inline-flex shrink-0 items-center justify-center rounded border border-zinc-300 bg-white px-2 py-1.5 text-zinc-600 hover:bg-zinc-50 disabled:opacity-50"
                                :disabled="probingModels"
                                :title="t('refresh_models')"
                                :aria-label="t('refresh_models')"
                                @click="probeModels"
                            >
                                <svg class="h-3.5 w-3.5" :class="probingModels ? 'animate-spin' : ''" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
                                    <path d="M21 12a9 9 0 0 1-15.5 6.3L3 16" />
                                    <path d="M3 21v-5h5" />
                                    <path d="M3 12a9 9 0 0 1 15.5-6.3L21 8" />
                                    <path d="M21 3v5h-5" />
                                </svg>
                            </button>
                        </div>
                        <p v-if="probedModels.length" class="mt-1 text-[11px] text-zinc-500">{{ t('models_listed', { n: probedModels.length }) }}</p>
                    </div>
                    <div v-if="providerType !== 'mock'">
                        <label for="provider-secret" class="mb-1 block text-[11px] font-medium text-zinc-500">{{ t('use_credential') }}</label>
                        <select id="provider-secret" v-model="providerSecretID" class="w-full rounded border border-zinc-300 px-2.5 py-1.5 text-xs">
                            <option v-for="sec in modelSecrets" :key="sec.secret_id" :value="sec.secret_id">{{ sec.name }}</option>
                        </select>
                    </div>
                    <div>
                        <span v-if="providerType !== 'mock'" class="mb-1 block text-[11px] font-medium invisible" aria-hidden="true">&nbsp;</span>
                        <label class="flex items-center gap-1.5 border border-transparent py-1.5 text-xs">
                            <input v-model="providerIsDefault" type="checkbox" />
                            {{ t('set_as_default') }}
                        </label>
                    </div>
                    <div class="flex gap-2 sm:col-span-2">
                        <button type="submit" class="rounded bg-zinc-900 px-3 py-1.5 text-xs text-white">{{ editingProviderID ? t('save') : t('save_provider') }}</button>
                        <button v-if="editingProviderID" type="button" class="rounded border border-zinc-300 bg-white px-3 py-1.5 text-xs text-zinc-700" @click="resetProviderForm">
                            {{ t('cancel') }}
                        </button>
                    </div>
                </form>
                <ul class="mt-3 space-y-1.5 text-xs">
                    <li v-for="p in providers" :key="p.id" class="rounded bg-zinc-50 px-3 py-2">
                        <div class="flex flex-wrap items-center justify-between gap-2">
                            <span><strong>{{ p.name }}</strong> · {{ p.provider_type }} · {{ p.default_model }}</span>
                            <span class="flex items-center gap-1.5">
                                <button type="button" class="rounded border border-zinc-300 bg-white px-2 py-0.5 text-[11px] text-zinc-700" @click="editProvider(p)">
                                    {{ t('edit') }}
                                </button>
                                <button type="button" class="rounded border border-zinc-300 bg-white px-2 py-0.5 text-[11px] text-red-700" @click="deleteTarget = { kind: 'provider', id: p.id, name: p.name }">
                                    {{ t('delete') }}
                                </button>
                                <button
                                    type="button"
                                    class="rounded border border-zinc-300 bg-white px-2 py-0.5 text-[11px] text-zinc-700 disabled:opacity-50"
                                    :disabled="providerTestingID === p.id"
                                    @click="testProvider(p)"
                                >
                                    {{ providerTestingID === p.id ? t('testing') : t('test_connection') }}
                                </button>
                            </span>
                        </div>
                    </li>
                </ul>
            </section>
        </template>

        <section v-else-if="tab === 'members'" class="rounded-xl border border-zinc-200 bg-white p-5 shadow-xs">
            <h2 class="text-sm font-semibold">{{ t('members') }}</h2>
            <div class="mt-3 flex flex-wrap gap-1.5 text-xs">
                <input
                    v-model="memberInviteForm.email"
                    type="email"
                    :placeholder="t('member_email_registered')"
                    class="min-w-48 flex-1 rounded border border-zinc-300 px-2.5 py-1"
                />
                <select v-model="memberInviteForm.role" class="rounded border border-zinc-300 px-2 py-1">
                    <option value="viewer">{{ t('read_only') }}</option>
                    <option value="member">{{ t('members') }}</option>
                    <option value="admin">{{ t('admin') }}</option>
                    <option value="owner">{{ t('owner') }}</option>
                </select>
                <button type="button" class="rounded bg-zinc-900 px-2.5 py-1 text-white" @click="inviteMember">{{ t('invite_member') }}</button>
            </div>
            <ul class="mt-3 space-y-1 text-xs">
                <li v-for="mem in members" :key="mem.id" class="flex items-center justify-between gap-2 rounded bg-zinc-50 px-3 py-1.5">
                    <span class="font-mono">{{ mem.user_id }}</span>
                    <span class="flex items-center gap-1.5">
                        <select
                            :value="mem.role"
                            class="rounded border border-zinc-300 px-1.5 py-0.5 text-[11px]"
                            @change="changeMemberRole(mem.id, ($event.target as HTMLSelectElement).value)"
                        >
                            <option value="viewer">{{ t('read_only') }}</option>
                            <option value="member">{{ t('members') }}</option>
                            <option value="admin">{{ t('admin') }}</option>
                            <option value="owner">{{ t('owner') }}</option>
                        </select>
                        <button type="button" class="text-[11px] text-red-600 underline" @click="removeMember(mem.id)">{{ t('remove') }}</button>
                    </span>
                </li>
            </ul>
        </section>

        <template v-else-if="tab === 'integrations'">
            <section class="rounded-xl border border-zinc-200 bg-white p-5 shadow-xs">
                <h2 class="text-sm font-semibold">Webhook</h2>
                <div class="mt-3 grid grid-cols-1 gap-2 sm:grid-cols-3">
                    <input v-model="webhookSecretName" :placeholder="t('signing_secret_name')" class="rounded border border-zinc-300 px-2.5 py-1 text-xs" />
                    <input v-model="webhookSecretValue" type="password" :placeholder="t('secret_value')" class="rounded border border-zinc-300 px-2.5 py-1 text-xs" />
                    <button type="button" class="rounded bg-zinc-900 px-2.5 py-1 text-xs text-white" @click="createWebhookSecret">
                        {{ t('save_secret') }}
                    </button>
                </div>
                <div class="mt-3 grid grid-cols-1 gap-2 sm:grid-cols-2">
                    <input v-model="webhookForm.url" type="url" placeholder="https://…" class="rounded border border-zinc-300 px-2.5 py-1 text-xs" />
                    <select v-model="webhookForm.secret_id" class="rounded border border-zinc-300 px-2.5 py-1 text-xs">
                        <option v-for="sec in webhookSecrets()" :key="sec.secret_id" :value="sec.secret_id">{{ sec.name }}</option>
                    </select>
                    <input v-model="webhookForm.events" class="rounded border border-zinc-300 px-2.5 py-1 text-xs sm:col-span-2" />
                    <label class="flex items-center gap-1.5 text-xs">
                        <input v-model="webhookForm.allow_private" type="checkbox" />
                        {{ t('allow_private_urls') }}
                    </label>
                    <button type="button" class="rounded bg-zinc-900 px-2.5 py-1 text-xs text-white" @click="createWebhook">{{ t('create') }}</button>
                </div>
                <ul class="mt-3 space-y-1 text-xs">
                    <li v-for="wh in webhooks" :key="wh.id" class="flex justify-between gap-2 rounded bg-zinc-50 px-3 py-1.5">
                        <span class="truncate font-mono text-[11px]">{{ wh.url }}</span>
                        <button type="button" class="text-red-600 underline" @click="deleteWebhook(wh.id)">{{ t('delete') }}</button>
                    </li>
                </ul>
            </section>
            <section class="mt-4 rounded-xl border border-zinc-200 bg-white p-5 shadow-xs">
                <h2 class="text-sm font-semibold">{{ t('external_tools_mcp') }}</h2>
                <p class="mt-1 text-xs leading-relaxed text-zinc-600">
                    {{ t('settings_mcp_help') }}
                    <code class="font-mono">mcp.SERVER.TOOL</code>{{ t('must_be_written_into_agent_version_allowed_tools') }}
                    <code class="font-mono">allowed_tools</code>{{ t('publish_a_new_version_on_the_orchestration_page') }}
                </p>
            </section>
        </template>
        <ConfirmDialog
            :open="!!deleteTarget"
            :title="deleteTarget?.kind === 'secret' ? t('delete_secret_title', { name: deleteTarget?.name || '' }) : t('delete_provider_title', { name: deleteTarget?.name || '' })"
            :message="deleteTarget?.kind === 'secret' ? t('delete_secret_message') : t('delete_provider_message')"
            :confirm-label="t('delete')"
            danger
            :loading="deleteBusy"
            @confirm="confirmDelete"
            @cancel="deleteTarget = null"
        />
    </AppShell>
</template>
