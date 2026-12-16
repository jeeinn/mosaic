<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import AppShell from '@/layouts/AppShell.vue';
import { apiFetch } from '@/lib/api';
import { useToast } from '@/composables/useToast';
import { setThemeMode, themeMode, type ThemeMode } from '@/composables/useTheme';
import { t } from '@/lib/i18n';
import type {
    AppPageProps,
    AuditRow,
    IntegrityCheckSummary,
    MemberRow,
    ModelProviderSummary,
    QuotaRow,
    SecretSummary,
    WebhookRow,
} from '@/lib/types';

const props = defineProps<AppPageProps>();
const toast = useToast();

type Tab = 'model' | 'governance' | 'integrations' | 'integrity' | 'language' | 'appearance';
const tab = ref<Tab>('model');

const themeOptions = computed<{ value: ThemeMode; label: string }[]>(() => [
    { value: 'auto', label: t('theme_auto') },
    { value: 'light', label: t('theme_light') },
    { value: 'dark', label: t('theme_dark') },
]);

const secrets = ref<SecretSummary[]>([]);
const secretName = ref('');
const secretProvider = ref('openai');
const secretValue = ref('');
const providers = ref<ModelProviderSummary[]>([]);
const providerTestingID = ref('');
const providerName = ref('');
const providerType = ref('openai');
const providerBaseURL = ref('');
const providerModel = ref('gpt-4o-mini');
const providerSecretID = ref('');
const providerIsDefault = ref(true);
const switchingLocale = ref('');
const switchingTimezone = ref(false);
const timezoneInput = ref(props.timezone || 'UTC');
const timezoneOptions = [
    'UTC',
    'Asia/Shanghai',
    'Asia/Hong_Kong',
    'Asia/Tokyo',
    'Asia/Singapore',
    'Europe/London',
    'Europe/Berlin',
    'America/New_York',
    'America/Chicago',
    'America/Los_Angeles',
    'Australia/Sydney',
];

watch(
    () => props.timezone,
    (tz) => {
        timezoneInput.value = tz || 'UTC';
    },
);

async function switchLocale(next: string) {
    if (next === props.locale || switchingLocale.value) return;
    switchingLocale.value = next;
    const json = await apiFetch('/api/v1/auth/me/preferences', {
        method: 'PATCH',
        body: JSON.stringify({ locale: next }),
    });
    if (json.code === 0) {
        window.location.reload();
        return;
    }
    toast.error(json.message || t('failed_to_switch_language'));
    switchingLocale.value = '';
}

async function saveTimezone() {
    const next = timezoneInput.value.trim() || 'UTC';
    if (next === props.timezone || switchingTimezone.value) return;
    switchingTimezone.value = true;
    const json = await apiFetch('/api/v1/auth/me/preferences', {
        method: 'PATCH',
        body: JSON.stringify({ timezone: next }),
    });
    if (json.code === 0) {
        window.location.reload();
        return;
    }
    toast.error(json.message || t('failed_to_save_timezone'));
    switchingTimezone.value = false;
}

const members = ref<MemberRow[]>([]);
const quota = ref<QuotaRow | null>(null);
const auditLogs = ref<AuditRow[]>([]);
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

const integrityRuns = ref<IntegrityCheckSummary[]>([]);
const inspecting = ref(false);
const inspectionMsg = ref('');

/** LLM API keys only — ssh_deploy_key / webhook live elsewhere. */
const modelSecrets = computed(() =>
    secrets.value.filter((s) => s.provider_type === 'openai' || s.provider_type === 'anthropic'),
);

function parseIssues(raw?: string): Array<{ mission_run_id: string; issues: string[] }> {
    if (!raw) return [];
    try {
        const parsed = JSON.parse(raw) as Array<{ mission_run_id: string; issues: string[] }>;
        return Array.isArray(parsed) ? parsed : [];
    } catch {
        return [];
    }
}

function webhookSecrets() {
    return secrets.value.filter((s) => s.provider_type === 'webhook' && s.status === 'active');
}

async function load() {
    const [sec, prov, mem, q, audit, wh, chk] = await Promise.all([
        apiFetch<{ items: SecretSummary[] }>('/api/v1/secrets'),
        apiFetch<{ items: ModelProviderSummary[] }>('/api/v1/model-providers'),
        apiFetch<{ items: MemberRow[] }>('/api/v1/members'),
        apiFetch<QuotaRow>('/api/v1/quotas'),
        apiFetch<{ items: AuditRow[] }>('/api/v1/audit-logs'),
        apiFetch<{ items: WebhookRow[] }>('/api/v1/webhooks'),
        apiFetch<{ items: IntegrityCheckSummary[] }>('/api/v1/integrity-checks'),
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
    if (q.code === 0 && q.data) quota.value = q.data;
    if (audit.code === 0 && audit.data) auditLogs.value = audit.data.items;
    if (wh.code === 0 && wh.data) webhooks.value = wh.data.items;
    if (chk.code === 0 && chk.data) integrityRuns.value = chk.data.items;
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

async function createSecret() {
    if (!secretName.value.trim() || !secretValue.value.trim()) return;
    const json = await apiFetch('/api/v1/secrets', {
        method: 'POST',
        body: JSON.stringify({
            name: secretName.value,
            provider_type: secretProvider.value,
            value: secretValue.value,
        }),
    });
    if (json.code === 0) {
        secretName.value = '';
        secretValue.value = '';
        toast.success(t('secret_saved'));
        await load();
    } else {
        toast.error(json.message || t('save_failed'));
    }
}

async function createProvider() {
    if (!providerName.value.trim() || !providerModel.value.trim()) return;
    const json = await apiFetch('/api/v1/model-providers', {
        method: 'POST',
        body: JSON.stringify({
            name: providerName.value,
            provider_type: providerType.value,
            base_url: providerBaseURL.value,
            default_model: providerModel.value,
            secret_id: providerType.value === 'mock' ? '' : providerSecretID.value,
            is_default: providerIsDefault.value,
        }),
    });
    if (json.code === 0) {
        providerName.value = '';
        providerBaseURL.value = '';
        toast.success(t('model_provider_saved'));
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

// V1.5-S3: the API only enqueues (202 + check_id); poll until the sweep is terminal.
async function triggerInspection() {
    inspecting.value = true;
    inspectionMsg.value = '';
    try {
        const created = await apiFetch<{ check_id: string; status: string }>('/api/v1/integrity-checks', {
            method: 'POST',
            body: JSON.stringify({ batch_size: 25, sleep_ms: 200 }),
        });
        if (created.code !== 0 || !created.data) {
            inspectionMsg.value = created.message || t('failed_to_submit_inspection');
            return;
        }
        const checkId = created.data.check_id;
        inspectionMsg.value = t('inspection_queued_and_running_in_the_background');
        for (let i = 0; i < 120; i++) {
            await new Promise((resolve) => setTimeout(resolve, 1000));
            const one = await apiFetch<IntegrityCheckSummary>(`/api/v1/integrity-checks/${checkId}`);
            if (one.code !== 0 || !one.data) break;
            const status = one.data.status;
            inspectionMsg.value = t('inspection_status_count_checked', { status: statusLabel(status), count: one.data.checked_runs });
            if (['completed', 'tampered', 'failed', 'aborted'].includes(status)) break;
        }
        await load();
    } finally {
        inspecting.value = false;
    }
}

function statusLabel(status: string): string {
    const map: Record<string, string> = {
        queued: t('queued'),
        running: t('running'),
        completed: t('completed'),
        tampered: t('tampering_detected'),
        failed: t('failed'),
        aborted: t('aborted_after_timeout'),
    };
    return map[status] || status;
}
</script>

<template>
    <AppShell v-bind="props" :title="t('settings')" @ready="load" @context-changed="load">
        <nav class="mb-4 flex flex-wrap gap-1.5">
            <button
                v-for="tabItem in [
                    { key: 'model', label: t('model_and_credentials') },
                    { key: 'governance', label: t('members_and_governance') },
                    { key: 'integrations', label: t('notifications_and_external_tools') },
                    { key: 'integrity', label: t('integrity_checks') },
                    { key: 'language', label: t('language') },
                    { key: 'appearance', label: t('appearance') },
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
                <form class="mt-3 grid grid-cols-1 gap-2 sm:grid-cols-4" @submit.prevent="createSecret">
                    <input v-model="secretName" :placeholder="t('secret_name')" class="rounded border border-zinc-300 px-2.5 py-1.5 text-xs" />
                    <select v-model="secretProvider" class="rounded border border-zinc-300 px-2.5 py-1.5 text-xs">
                        <option value="openai">{{ t('openai_compatible') }}</option>
                        <option value="anthropic">Anthropic</option>
                    </select>
                    <input v-model="secretValue" type="password" placeholder="API Key" class="rounded border border-zinc-300 px-2.5 py-1.5 text-xs" />
                    <button type="submit" class="rounded bg-zinc-900 px-3 py-1.5 text-xs text-white">{{ t('save_encrypted') }}</button>
                </form>
                <ul class="mt-3 space-y-1.5 text-xs">
                    <li v-for="sec in modelSecrets" :key="sec.secret_id" class="flex justify-between rounded bg-zinc-50 px-3 py-2">
                        <span>{{ sec.name }} ({{ sec.provider_type }})</span>
                        <span class="font-mono text-zinc-500">{{ sec.masked_preview }}</span>
                    </li>
                    <li v-if="modelSecrets.length === 0" class="text-zinc-500">{{ t('no_model_api_key_yet_save_one_encrypted_above_first') }}</li>
                </ul>
            </section>
            <section class="mt-4 rounded-xl border border-zinc-200 bg-white p-5 shadow-xs">
                <h2 class="text-sm font-semibold">{{ t('model_providers') }}</h2>
                <form class="mt-3 grid grid-cols-1 gap-2 sm:grid-cols-2" @submit.prevent="createProvider">
                    <input v-model="providerName" :placeholder="t('provider_name')" class="rounded border border-zinc-300 px-2.5 py-1.5 text-xs" />
                    <select v-model="providerType" class="rounded border border-zinc-300 px-2.5 py-1.5 text-xs">
                        <option value="openai">{{ t('openai_compatible') }}</option>
                        <option value="anthropic">Anthropic</option>
                        <option value="mock">{{ t('test_model') }}</option>
                    </select>
                    <input v-model="providerBaseURL" :placeholder="t('base_url_optional')" class="rounded border border-zinc-300 px-2.5 py-1.5 text-xs" />
                    <input v-model="providerModel" :placeholder="t('default_model')" class="rounded border border-zinc-300 px-2.5 py-1.5 text-xs" />
                    <select v-if="providerType !== 'mock'" v-model="providerSecretID" class="rounded border border-zinc-300 px-2.5 py-1.5 text-xs">
                        <option v-for="sec in modelSecrets" :key="sec.secret_id" :value="sec.secret_id">{{ sec.name }}</option>
                    </select>
                    <label class="flex items-center gap-1.5 text-xs">
                        <input v-model="providerIsDefault" type="checkbox" />
                        {{ t('set_as_default') }}
                    </label>
                    <button type="submit" class="rounded bg-zinc-900 px-3 py-1.5 text-xs text-white sm:col-span-2">{{ t('save_provider') }}</button>
                </form>
                <ul class="mt-3 space-y-1.5 text-xs">
                    <li v-for="p in providers" :key="p.id" class="rounded bg-zinc-50 px-3 py-2">
                        <div class="flex flex-wrap items-center justify-between gap-2">
                            <span><strong>{{ p.name }}</strong> · {{ p.provider_type }} · {{ p.default_model }}</span>
                            <button
                                type="button"
                                class="rounded border border-zinc-300 bg-white px-2 py-0.5 text-[11px] text-zinc-700 disabled:opacity-50"
                                :disabled="providerTestingID === p.id"
                                @click="testProvider(p)"
                            >
                                {{ providerTestingID === p.id ? t('testing') : t('test_connection') }}
                            </button>
                        </div>
                    </li>
                </ul>
            </section>
        </template>

        <section v-else-if="tab === 'governance'" class="rounded-xl border border-zinc-200 bg-white p-5 shadow-xs">
            <h2 class="text-sm font-semibold">{{ t('members_and_governance') }}</h2>
            <p v-if="quota" class="mt-2 font-mono text-[11px] text-zinc-600">
                {{ t('per_mission_limit') }} {{ quota.max_mission_cost_micro_usd }} {{ t('daily') }} {{ quota.daily_model_calls }} {{ t('concurrent') }}
                {{ quota.max_concurrent_missions }}
            </p>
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
            <ul class="mt-3 space-y-1 text-[11px] text-zinc-600">
                <li v-for="log in auditLogs" :key="log.id">{{ log.action }} · {{ log.target_type }} · {{ log.result }}</li>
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

        <section v-else-if="tab === 'integrity'" class="rounded-xl border border-zinc-200 bg-white p-5 shadow-xs">
            <div class="flex items-center justify-between gap-2">
                <div>
                    <h2 class="text-sm font-semibold">{{ t('integrity_checks') }}</h2>
                    <p class="mt-0.5 text-xs text-zinc-500">{{ t('integrity_background_hint') }}</p>
                    <p v-if="inspectionMsg" class="mt-1 text-xs text-emerald-700">{{ inspectionMsg }}</p>
                </div>
                <button
                    type="button"
                    :disabled="inspecting"
                    class="rounded bg-emerald-700 px-3.5 py-1.5 text-xs font-medium text-white disabled:opacity-50"
                    @click="triggerInspection"
                >
                    {{ inspecting ? t('checking') : t('run_inspection') }}
                </button>
            </div>
            <ul class="mt-3 space-y-2 text-xs">
                <li v-for="chk in integrityRuns" :key="chk.id" class="rounded bg-zinc-50 px-3 py-2">
                    <div class="flex justify-between font-mono">
                        <span :class="chk.tampered_runs > 0 ? 'text-amber-700' : 'text-emerald-700'">
                            {{ statusLabel(chk.status) }} {{ t('check') }} {{ chk.checked_runs }} {{ t('passed') }} {{ chk.verified_runs }} {{ t('tampered') }} {{ chk.tampered_runs }}
                        </span>
                        <span class="text-zinc-400">{{ chk.id }}</span>
                    </div>
                    <ul v-if="parseIssues(chk.issues_json).length" class="mt-1.5 space-y-1 border-t border-zinc-200 pt-1.5 font-mono text-[11px] text-amber-800">
                        <li v-for="item in parseIssues(chk.issues_json)" :key="item.mission_run_id">
                            {{ item.mission_run_id }}: {{ item.issues.join('; ') }}
                        </li>
                    </ul>
                </li>
            </ul>
        </section>

        <section v-else-if="tab === 'language'" class="rounded-xl border border-zinc-200 bg-white p-5 shadow-xs">
            <h2 class="text-sm font-semibold">{{ t('interface_language') }}</h2>
            <div class="mt-3 flex flex-wrap gap-2">
                <button
                    v-for="opt in [
                        { value: 'zh-CN', label: '中文' },
                        { value: 'en-US', label: 'English' },
                    ]"
                    :key="opt.value"
                    type="button"
                    :disabled="!!switchingLocale"
                    class="rounded-md px-3 py-1.5 text-xs font-medium disabled:opacity-50"
                    :class="props.locale === opt.value ? 'bg-zinc-900 text-white' : 'bg-white text-zinc-600 ring-1 ring-zinc-200'"
                    @click="switchLocale(opt.value)"
                >
                    {{ opt.label }}
                </button>
                <span v-if="switchingLocale" class="self-center text-xs text-zinc-400">{{ t('switching') }}</span>
            </div>
            <div class="mt-6 border-t border-zinc-100 pt-4">
                <h2 class="text-sm font-semibold">{{ t('timezone') }}</h2>
                <p class="mt-1 text-[11px] text-zinc-500">{{ t('timezone_hint') }}</p>
                <div class="mt-3 flex flex-wrap items-center gap-2">
                    <input
                        v-model="timezoneInput"
                        list="timezone-options"
                        class="w-64 rounded border border-zinc-300 px-3 py-1.5 text-xs"
                        placeholder="UTC"
                    />
                    <datalist id="timezone-options">
                        <option v-for="tz in timezoneOptions" :key="tz" :value="tz" />
                    </datalist>
                    <button
                        type="button"
                        class="rounded bg-zinc-900 px-3 py-1.5 text-xs font-medium text-white disabled:opacity-50"
                        :disabled="!!switchingTimezone || timezoneInput.trim() === props.timezone"
                        @click="saveTimezone"
                    >
                        {{ switchingTimezone ? t('saving') : t('save') }}
                    </button>
                </div>
            </div>
        </section>

        <section v-else-if="tab === 'appearance'" class="rounded-xl border border-zinc-200 bg-white p-5 shadow-xs">
            <h2 class="text-sm font-semibold">{{ t('theme') }}</h2>
            <div class="mt-3 flex flex-wrap gap-2">
                <button
                    v-for="opt in themeOptions"
                    :key="opt.value"
                    type="button"
                    class="rounded-md px-3 py-1.5 text-xs font-medium"
                    :class="themeMode === opt.value ? 'bg-zinc-900 text-white' : 'bg-white text-zinc-600 ring-1 ring-zinc-200'"
                    @click="setThemeMode(opt.value)"
                >
                    {{ opt.label }}
                </button>
            </div>
            <p class="mt-3 text-xs text-zinc-500">{{ t('theme_hint') }}</p>
        </section>
    </AppShell>
</template>
