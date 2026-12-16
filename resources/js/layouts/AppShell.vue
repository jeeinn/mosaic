<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue';
import { Link } from '@inertiajs/vue3';
import ToastHost from '@/components/ui/ToastHost.vue';
import { useTenant } from '@/composables/useTenant';
import type { AppPageProps } from '@/lib/types';
import { t, setTimezone } from '@/lib/i18n';

const props = defineProps<AppPageProps & { title?: string }>();
const emit = defineEmits<{ contextChanged: []; ready: [] }>();

watch(
    () => props.timezone,
    (tz) => setTimezone(tz),
    { immediate: true },
);

const {
    orgs,
    workspaces,
    ready,
    bootstrap,
    switchOrganization,
    switchWorkspace,
    currentOrgID,
    currentWorkspaceID,
} = useTenant();

const sidebarCollapsed = ref(false);
const mobileOpen = ref(false);
const contextError = ref('');
const selectedOrg = ref('');
const selectedWs = ref('');

const currentPath = computed(() => {
    if (typeof window === 'undefined') return '/';
    return window.location.pathname;
});

const orchOpen = ref(currentPath.value.startsWith('/orchestration'));

const navItems = [
    { href: '/', label: t('home'), match: (path: string) => path === '/' },
    { href: '/missions', label: t('missions'), match: (path: string) => path.startsWith('/missions') },
    { href: '/artifacts', label: t('artifacts'), match: (path: string) => path.startsWith('/artifacts') },
    { href: '/workspace', label: t('workspace'), match: (path: string) => path.startsWith('/workspace') },
    { href: '/settings', label: t('settings'), match: (path: string) => path.startsWith('/settings') },
];

const orchChildren = [
    { href: '/orchestration/agents', label: t('agents') },
    { href: '/orchestration/teams', label: t('teams') },
    { href: '/orchestration/workflows', label: t('workflows') },
    { href: '/orchestration/repos', label: t('repositories') },
];

async function logout() {
    await fetch('/api/v1/auth/logout', { method: 'POST' });
    window.location.href = '/login';
}

async function onOrgChange() {
    contextError.value = '';
    try {
        await switchOrganization(selectedOrg.value);
        selectedWs.value = currentWorkspaceID();
        emit('contextChanged');
    } catch (e) {
        contextError.value = e instanceof Error ? e.message : t('failed_to_switch_organization');
    }
}

async function onWsChange() {
    contextError.value = '';
    try {
        await switchWorkspace(selectedWs.value);
        emit('contextChanged');
    } catch (e) {
        contextError.value = e instanceof Error ? e.message : t('failed_to_switch_workspace');
    }
}

onMounted(async () => {
    if (!props.user) {
        emit('ready');
        return;
    }
    await bootstrap(props.active_organization_id, props.active_workspace_id);
    selectedOrg.value = currentOrgID();
    selectedWs.value = currentWorkspaceID();
    emit('ready');
});

watch(ready, (v) => {
    if (v) {
        selectedOrg.value = currentOrgID();
        selectedWs.value = currentWorkspaceID();
    }
});

watch(currentPath, (path) => {
    if (path.startsWith('/orchestration')) orchOpen.value = true;
});
</script>

<template>
    <div class="min-h-screen bg-zinc-50 text-zinc-900">
        <div
            v-if="mobileOpen"
            class="fixed inset-0 z-40 bg-zinc-900/40 md:hidden"
            @click="mobileOpen = false"
        />

        <aside
            :class="[
                'fixed inset-y-0 left-0 z-50 flex flex-col border-r border-zinc-200 bg-white transition-all duration-200',
                sidebarCollapsed ? 'w-16' : 'w-56',
                mobileOpen ? 'translate-x-0' : '-translate-x-full md:translate-x-0',
            ]"
        >
            <div class="flex h-14 items-center justify-between gap-2 border-b border-zinc-200 px-3">
                <Link href="/" class="truncate text-sm font-semibold tracking-tight" @click="mobileOpen = false">
                    <span v-if="!sidebarCollapsed">{{ system.name }}</span>
                    <span v-else>M</span>
                </Link>
                <button
                    type="button"
                    class="hidden rounded p-1 text-zinc-500 hover:bg-zinc-100 md:inline-flex"
                    :title="sidebarCollapsed ? t('expand_sidebar') : t('collapse_sidebar')"
                    @click="sidebarCollapsed = !sidebarCollapsed"
                >
                    <span class="text-xs">{{ sidebarCollapsed ? '»' : '«' }}</span>
                </button>
            </div>

            <nav class="flex-1 space-y-0.5 overflow-y-auto p-2">
                <Link
                    v-for="item in navItems.slice(0, 4)"
                    :key="item.href"
                    :href="item.href"
                    class="flex items-center rounded-md px-2.5 py-2 text-sm"
                    :class="
                        item.match(currentPath)
                            ? 'bg-zinc-900 text-white'
                            : 'text-zinc-600 hover:bg-zinc-100'
                    "
                    @click="mobileOpen = false"
                >
                    <span :class="sidebarCollapsed ? 'mx-auto' : ''">{{ sidebarCollapsed ? item.label.slice(0, 1) : item.label }}</span>
                </Link>

                <div>
                    <Link
                        v-if="sidebarCollapsed"
                        href="/orchestration/agents"
                        class="flex items-center rounded-md px-2.5 py-2 text-sm"
                        :class="
                            currentPath.startsWith('/orchestration')
                                ? 'bg-zinc-900 text-white'
                                : 'text-zinc-600 hover:bg-zinc-100'
                        "
                        @click="mobileOpen = false"
                    >
                        <span class="mx-auto">{{ t('orchestration_short') }}</span>
                    </Link>
                    <button
                        v-else
                        type="button"
                        class="flex w-full items-center justify-between rounded-md px-2.5 py-2 text-sm"
                        :class="
                            currentPath.startsWith('/orchestration')
                                ? 'bg-zinc-900 text-white'
                                : 'text-zinc-600 hover:bg-zinc-100'
                        "
                        @click="orchOpen = !orchOpen"
                    >
                        <span>{{ t('orchestration') }}</span>
                        <span class="text-[10px] opacity-70">{{ orchOpen ? '▾' : '▸' }}</span>
                    </button>
                    <div v-if="orchOpen && !sidebarCollapsed" class="mt-0.5 space-y-0.5 border-l border-zinc-200 ml-3 pl-2">
                        <Link
                            v-for="child in orchChildren"
                            :key="child.href"
                            :href="child.href"
                            class="block rounded-md px-2 py-1.5 text-xs"
                            :class="
                                currentPath === child.href || currentPath.startsWith(child.href + '/')
                                    ? 'bg-zinc-100 font-medium text-zinc-900'
                                    : 'text-zinc-600 hover:bg-zinc-50'
                            "
                            @click="mobileOpen = false"
                        >
                            {{ child.label }}
                        </Link>
                    </div>
                </div>

                <Link
                    :href="navItems[4].href"
                    class="flex items-center rounded-md px-2.5 py-2 text-sm"
                    :class="
                        navItems[4].match(currentPath)
                            ? 'bg-zinc-900 text-white'
                            : 'text-zinc-600 hover:bg-zinc-100'
                    "
                    @click="mobileOpen = false"
                >
                    <span :class="sidebarCollapsed ? 'mx-auto' : ''">{{ sidebarCollapsed ? t('settings_short') : t('settings') }}</span>
                </Link>
            </nav>

            <div v-if="user && !sidebarCollapsed" class="border-t border-zinc-200 p-3 text-xs text-zinc-500">
                <p class="truncate font-medium text-zinc-700">{{ user.name }}</p>
                <p class="truncate">{{ user.email }}</p>
            </div>
        </aside>

        <div :class="['min-h-screen transition-all duration-200', sidebarCollapsed ? 'md:pl-16' : 'md:pl-56']">
            <header class="sticky top-0 z-30 flex h-14 items-center gap-3 border-b border-zinc-200 bg-white/95 px-4 backdrop-blur">
                <button
                    type="button"
                    class="rounded border border-zinc-300 px-2 py-1 text-xs md:hidden"
                    @click="mobileOpen = true"
                >
                    {{ t('menu') }}
                </button>
                <h1 class="min-w-0 flex-1 truncate text-sm font-semibold">{{ title || system.name }}</h1>

                <template v-if="user">
                    <select
                        v-if="orgs.length > 1"
                        v-model="selectedOrg"
                        class="max-w-[9rem] truncate rounded border border-zinc-300 bg-white px-2 py-1 text-xs sm:max-w-[12rem]"
                        @change="onOrgChange"
                    >
                        <option v-for="org in orgs" :key="org.id" :value="org.id">{{ org.name }}</option>
                    </select>
                    <span v-else class="hidden max-w-[12rem] truncate text-xs text-zinc-500 sm:inline">{{ orgs[0]?.name }}</span>
                    <select
                        v-if="workspaces.length > 1"
                        v-model="selectedWs"
                        class="max-w-[9rem] truncate rounded border border-zinc-300 bg-white px-2 py-1 text-xs sm:max-w-[12rem]"
                        @change="onWsChange"
                    >
                        <option v-for="ws in workspaces" :key="ws.id" :value="ws.id">{{ ws.name }}</option>
                    </select>
                    <span v-else class="hidden max-w-[12rem] truncate text-xs text-zinc-500 sm:inline">{{ workspaces[0]?.name }}</span>
                    <button type="button" class="text-xs text-zinc-500 underline" @click="logout">{{ t('log_out') }}</button>
                </template>
                <template v-else>
                    <a href="/login" class="text-xs font-medium underline">{{ t('log_in') }}</a>
                    <a href="/register" class="rounded bg-zinc-900 px-2.5 py-1 text-xs font-medium text-white">{{ t('register') }}</a>
                </template>
            </header>

            <p v-if="contextError" class="px-4 pt-2 text-xs text-red-600">{{ contextError }}</p>

            <main class="mx-auto w-full max-w-5xl px-4 py-6 sm:px-6">
                <slot />
            </main>
        </div>
        <ToastHost />
    </div>
</template>
