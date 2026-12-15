<script setup lang="ts">
import { computed, ref } from 'vue';
import AppShell from '@/layouts/AppShell.vue';
import { apiFetch } from '@/lib/api';
import { useToast } from '@/composables/useToast';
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

type Tab = 'model' | 'governance' | 'integrations' | 'integrity' | 'language';
const tab = ref<Tab>('model');

const secrets = ref<SecretSummary[]>([]);
const secretName = ref('');
const secretProvider = ref('openai');
const secretValue = ref('');
const providers = ref<ModelProviderSummary[]>([]);
const providerTestingID = ref('');
const providerTestResult = ref<Record<string, string>>({});
const providerName = ref('');
const providerType = ref('openai');
const providerBaseURL = ref('');
const providerModel = ref('gpt-4o-mini');
const providerSecretID = ref('');
const providerIsDefault = ref(true);
const errorMsg = ref('');
const switchingLocale = ref('');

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
    toast.error(json.message || t('切换语言失败'));
    switchingLocale.value = '';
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
    providerTestResult.value = { ...providerTestResult.value, [p.id]: '' };
    try {
        const json = await apiFetch<{ items: { id: string }[] }>(`/api/v1/model-providers/${p.id}/models`);
        if (json.code !== 0 || !json.data) {
            providerTestResult.value = { ...providerTestResult.value, [p.id]: t('连接失败：{msg}', { msg: json.message || t('未知错误') }) };
            return;
        }
        const n = json.data.items.length;
        providerTestResult.value = {
            ...providerTestResult.value,
            [p.id]: n > 0 ? t('连接正常 · 可用模型 {n} 个', { n }) : t('连接正常，但网关未返回模型列表'),
        };
    } catch {
        providerTestResult.value = { ...providerTestResult.value, [p.id]: t('连接失败：网络或凭据异常') };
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
        await load();
    } else {
        errorMsg.value = json.message || t('保存失败');
    }
}

async function createProvider() {
    if (!providerName.value.trim() || !providerModel.value.trim()) return;
    errorMsg.value = '';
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
        await load();
    } else {
        errorMsg.value = json.message || t('保存失败');
    }
}

async function inviteMember() {
    if (!memberInviteForm.value.email.trim()) return;
    const json = await apiFetch('/api/v1/members', {
        method: 'POST',
        body: JSON.stringify(memberInviteForm.value),
    });
    if (json.code === 0) toast.success(t('已添加成员'));
    else toast.error(json.message || t('添加失败'));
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
    if (json.code === 0) toast.success(t('角色已更新'));
    else toast.error(json.message || t('更新失败'));
    await load();
}

async function removeMember(memberID: string) {
    const json = await apiFetch(`/api/v1/members/${memberID}`, { method: 'DELETE' });
    if (json.code === 0) toast.success(t('成员已移除'));
    else toast.error(json.message || t('移除失败'));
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
        toast.error(json.message || t('创建签名密钥失败'));
        return;
    }
    webhookSecretName.value = '';
    webhookSecretValue.value = '';
    toast.success(t('Webhook 签名密钥已保存'));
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
    if (json.code === 0) toast.success(t('Webhook 已创建'));
    else toast.error(json.message || t('创建失败'));
    if (json.code === 0) {
        webhookForm.value.url = '';
        await load();
    }
}

async function deleteWebhook(id: string) {
    const json = await apiFetch(`/api/v1/webhooks/${id}`, { method: 'DELETE' });
    if (json.code === 0) toast.success(t('Webhook 已删除'));
    else toast.error(json.message || t('删除失败'));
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
            inspectionMsg.value = created.message || t('巡检提交失败');
            return;
        }
        const checkId = created.data.check_id;
        inspectionMsg.value = t('巡检已投递，正在后台执行…');
        for (let i = 0; i < 120; i++) {
            await new Promise((resolve) => setTimeout(resolve, 1000));
            const one = await apiFetch<IntegrityCheckSummary>(`/api/v1/integrity-checks/${checkId}`);
            if (one.code !== 0 || !one.data) break;
            const status = one.data.status;
            inspectionMsg.value = t('巡检 {status} · 已检查 {count} 条', { status: statusLabel(status), count: one.data.checked_runs });
            if (['completed', 'tampered', 'failed', 'aborted'].includes(status)) break;
        }
        await load();
    } finally {
        inspecting.value = false;
    }
}

function statusLabel(status: string): string {
    const map: Record<string, string> = {
        queued: t('排队中'),
        running: t('执行中'),
        completed: t('已完成'),
        tampered: t('发现篡改'),
        failed: t('失败'),
        aborted: t('已超时中止'),
    };
    return map[status] || status;
}
</script>

<template>
    <AppShell v-bind="props" :title="t('设置')" @ready="load" @context-changed="load">
        <nav class="mb-4 flex flex-wrap gap-1.5">
            <button
                v-for="tabItem in [
                    { key: 'model', label: t('模型与凭据') },
                    { key: 'governance', label: t('成员与治理') },
                    { key: 'integrations', label: t('通知与外部工具') },
                    { key: 'integrity', label: t('完整性巡检') },
                    { key: 'language', label: t('语言') },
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
                <h2 class="text-sm font-semibold">{{ t('模型凭据') }}</h2>
                <form class="mt-3 grid grid-cols-1 gap-2 sm:grid-cols-4" @submit.prevent="createSecret">
                    <input v-model="secretName" :placeholder="t('凭据名称')" class="rounded border border-zinc-300 px-2.5 py-1.5 text-xs" />
                    <select v-model="secretProvider" class="rounded border border-zinc-300 px-2.5 py-1.5 text-xs">
                        <option value="openai">{{ t('OpenAI 兼容') }}</option>
                        <option value="anthropic">Anthropic</option>
                    </select>
                    <input v-model="secretValue" type="password" placeholder="API Key" class="rounded border border-zinc-300 px-2.5 py-1.5 text-xs" />
                    <button type="submit" class="rounded bg-zinc-900 px-3 py-1.5 text-xs text-white">{{ t('加密保存') }}</button>
                </form>
                <ul class="mt-3 space-y-1.5 text-xs">
                    <li v-for="sec in modelSecrets" :key="sec.secret_id" class="flex justify-between rounded bg-zinc-50 px-3 py-2">
                        <span>{{ sec.name }} ({{ sec.provider_type }})</span>
                        <span class="font-mono text-zinc-500">{{ sec.masked_preview }}</span>
                    </li>
                    <li v-if="modelSecrets.length === 0" class="text-zinc-500">{{ t('暂无模型 API Key，先上方加密保存。') }}</li>
                </ul>
            </section>
            <section class="mt-4 rounded-xl border border-zinc-200 bg-white p-5 shadow-xs">
                <h2 class="text-sm font-semibold">{{ t('模型提供商') }}</h2>
                <form class="mt-3 grid grid-cols-1 gap-2 sm:grid-cols-2" @submit.prevent="createProvider">
                    <input v-model="providerName" :placeholder="t('提供商名称')" class="rounded border border-zinc-300 px-2.5 py-1.5 text-xs" />
                    <select v-model="providerType" class="rounded border border-zinc-300 px-2.5 py-1.5 text-xs">
                        <option value="openai">{{ t('OpenAI 兼容') }}</option>
                        <option value="anthropic">Anthropic</option>
                        <option value="mock">{{ t('测试模型') }}</option>
                    </select>
                    <input v-model="providerBaseURL" :placeholder="t('Base URL（可选）')" class="rounded border border-zinc-300 px-2.5 py-1.5 text-xs" />
                    <input v-model="providerModel" :placeholder="t('默认模型')" class="rounded border border-zinc-300 px-2.5 py-1.5 text-xs" />
                    <select v-if="providerType !== 'mock'" v-model="providerSecretID" class="rounded border border-zinc-300 px-2.5 py-1.5 text-xs">
                        <option v-for="sec in modelSecrets" :key="sec.secret_id" :value="sec.secret_id">{{ sec.name }}</option>
                    </select>
                    <label class="flex items-center gap-1.5 text-xs">
                        <input v-model="providerIsDefault" type="checkbox" />
                        {{ t('设为默认') }}
                    </label>
                    <button type="submit" class="rounded bg-zinc-900 px-3 py-1.5 text-xs text-white sm:col-span-2">{{ t('保存提供商') }}</button>
                </form>
                <p v-if="errorMsg" class="mt-2 text-xs text-red-600">{{ errorMsg }}</p>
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
                                {{ providerTestingID === p.id ? t('测试中…') : t('测试连接') }}
                            </button>
                        </div>
                        <p v-if="providerTestResult[p.id]" class="mt-1 text-[11px]" :class="providerTestResult[p.id].startsWith(t('连接正常')) ? 'text-emerald-700' : 'text-red-600'">
                            {{ providerTestResult[p.id] }}
                        </p>
                    </li>
                </ul>
            </section>
        </template>

        <section v-else-if="tab === 'governance'" class="rounded-xl border border-zinc-200 bg-white p-5 shadow-xs">
            <h2 class="text-sm font-semibold">{{ t('成员与治理') }}</h2>
            <p v-if="quota" class="mt-2 font-mono text-[11px] text-zinc-600">
                {{ t('单任务上限') }} {{ quota.max_mission_cost_micro_usd }} {{ t('· 每日') }} {{ quota.daily_model_calls }} {{ t('· 并发') }}
                {{ quota.max_concurrent_missions }}
            </p>
            <div class="mt-3 flex flex-wrap gap-1.5 text-xs">
                <input
                    v-model="memberInviteForm.email"
                    type="email"
                    :placeholder="t('成员邮箱（已注册）')"
                    class="min-w-48 flex-1 rounded border border-zinc-300 px-2.5 py-1"
                />
                <select v-model="memberInviteForm.role" class="rounded border border-zinc-300 px-2 py-1">
                    <option value="viewer">{{ t('只读') }}</option>
                    <option value="member">{{ t('成员') }}</option>
                    <option value="admin">{{ t('管理员') }}</option>
                    <option value="owner">{{ t('所有者') }}</option>
                </select>
                <button type="button" class="rounded bg-zinc-900 px-2.5 py-1 text-white" @click="inviteMember">{{ t('邀请成员') }}</button>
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
                            <option value="viewer">{{ t('只读') }}</option>
                            <option value="member">{{ t('成员') }}</option>
                            <option value="admin">{{ t('管理员') }}</option>
                            <option value="owner">{{ t('所有者') }}</option>
                        </select>
                        <button type="button" class="text-[11px] text-red-600 underline" @click="removeMember(mem.id)">{{ t('移除') }}</button>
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
                    <input v-model="webhookSecretName" :placeholder="t('签名密钥名称')" class="rounded border border-zinc-300 px-2.5 py-1 text-xs" />
                    <input v-model="webhookSecretValue" type="password" :placeholder="t('密钥明文')" class="rounded border border-zinc-300 px-2.5 py-1 text-xs" />
                    <button type="button" class="rounded bg-zinc-900 px-2.5 py-1 text-xs text-white" @click="createWebhookSecret">
                        {{ t('保存密钥') }}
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
                        {{ t('允许私网 URL') }}
                    </label>
                    <button type="button" class="rounded bg-zinc-900 px-2.5 py-1 text-xs text-white" @click="createWebhook">{{ t('创建') }}</button>
                </div>
                <ul class="mt-3 space-y-1 text-xs">
                    <li v-for="wh in webhooks" :key="wh.id" class="flex justify-between gap-2 rounded bg-zinc-50 px-3 py-1.5">
                        <span class="truncate font-mono text-[11px]">{{ wh.url }}</span>
                        <button type="button" class="text-red-600 underline" @click="deleteWebhook(wh.id)">{{ t('删除') }}</button>
                    </li>
                </ul>
            </section>
            <section class="mt-4 rounded-xl border border-zinc-200 bg-white p-5 shadow-xs">
                <h2 class="text-sm font-semibold">{{ t('外部工具（MCP）') }}</h2>
                <p class="mt-1 text-xs leading-relaxed text-zinc-600">
                    {{ t('可通过标准接口接入外部工具，工具名形如') }}
                    <code class="font-mono">mcp.SERVER.TOOL</code>{{ t('，需写入智能体版本的') }}
                    <code class="font-mono">allowed_tools</code>{{ t('（在编排页发布新版本）。') }}
                </p>
            </section>
        </template>

        <section v-else-if="tab === 'integrity'" class="rounded-xl border border-zinc-200 bg-white p-5 shadow-xs">
            <div class="flex items-center justify-between gap-2">
                <div>
                    <h2 class="text-sm font-semibold">{{ t('完整性巡检') }}</h2>
                    <p class="mt-0.5 text-xs text-zinc-500">{{ t('后台会分批重新校验成果的完整性；达到时长上限会自动停止，并保留已检查的结果。') }}</p>
                    <p v-if="inspectionMsg" class="mt-1 text-xs text-emerald-700">{{ inspectionMsg }}</p>
                </div>
                <button
                    type="button"
                    :disabled="inspecting"
                    class="rounded bg-emerald-700 px-3.5 py-1.5 text-xs font-medium text-white disabled:opacity-50"
                    @click="triggerInspection"
                >
                    {{ inspecting ? t('巡检中…') : t('立即巡检') }}
                </button>
            </div>
            <ul class="mt-3 space-y-2 text-xs">
                <li v-for="chk in integrityRuns" :key="chk.id" class="rounded bg-zinc-50 px-3 py-2">
                    <div class="flex justify-between font-mono">
                        <span :class="chk.tampered_runs > 0 ? 'text-amber-700' : 'text-emerald-700'">
                            {{ statusLabel(chk.status) }} {{ t('· 检查') }} {{ chk.checked_runs }} {{ t('/ 通过') }} {{ chk.verified_runs }} {{ t('/ 篡改') }} {{ chk.tampered_runs }}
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
            <h2 class="text-sm font-semibold">{{ t('界面语言') }}</h2>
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
                <span v-if="switchingLocale" class="self-center text-xs text-zinc-400">{{ t('正在切换…') }}</span>
            </div>
        </section>
    </AppShell>
</template>
