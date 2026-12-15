<script setup lang="ts">
import { computed, ref } from 'vue';
import { Link, router } from '@inertiajs/vue3';
import AppShell from '@/layouts/AppShell.vue';
import MissionRunDetail from '@/components/MissionRunDetail.vue';
import NewMissionWizard from '@/components/NewMissionWizard.vue';
import { apiFetch } from '@/lib/api';
import { useToast } from '@/composables/useToast';
import type { AppPageProps, MissionContextView, MissionListItem } from '@/lib/types';
import { t } from '@/lib/i18n';

const props = defineProps<AppPageProps & { mission_id: string }>();
const toast = useToast();

const runId = ref('');
const mission = ref<MissionListItem | null>(null);
const notFoundMsg = ref('');
const executing = ref(false);
const liveStatus = ref('');
const continueOpen = ref(false);
const continueArtifactIDs = ref<string[]>([]);
const missionContext = ref<MissionContextView | null>(null);
const ctxBusy = ref('');

const title = computed(() => mission.value?.title || t('mission_details'));
const headerStatus = computed(() => liveStatus.value || mission.value?.latest_run_status || mission.value?.status || '');
// Context is editable only while the mission has no run (DOMAIN-MODEL §6.1a).
const contextFrozen = computed(() => !!runId.value || !!mission.value?.latest_run_id);
const sourceTitle = computed(() => missionContext.value?.derived_from?.source_title || '');
const statusLabel: Record<string, string> = {
    draft: t('draft'),
    ready: t('ready'),
    queued: t('queued'),
    planning: t('planning_2'),
    running: t('running'),
    waiting_approval: t('waiting_approval'),
    paused: t('paused'),
    completed: t('completed'),
    failed: t('failed'),
    cancelled: t('cancelled'),
}

async function resolveRun() {
    notFoundMsg.value = '';
    runId.value = '';
    mission.value = null;
    const list = await apiFetch<{ items: MissionListItem[] }>('/api/v1/missions?limit=100');
    const hit = list.data?.items.find((m) => m.id === props.mission_id);
    if (hit) {
        mission.value = hit;
        if (hit.latest_run_id) {
            runId.value = hit.latest_run_id;
        }
        const ctx = await apiFetch<MissionContextView>(`/api/v1/missions/${hit.id}/context`);
        missionContext.value = ctx.code === 0 && ctx.data ? ctx.data : null;
        return;
    }
    const asRun = await apiFetch(`/api/v1/mission-runs/${props.mission_id}`);
    if (asRun.code === 0 && asRun.data) {
        const data = asRun.data as { mission?: { id: string; title: string }; mission_run?: { id: string } };
        mission.value = {
            id: data.mission?.id || props.mission_id,
            project_id: '',
            title: data.mission?.title || '',
            goal: '',
            status: '',
        };
        runId.value = data.mission_run?.id || props.mission_id;
        return;
    }
    notFoundMsg.value = t('mission_or_execution_record_not_found');
}

async function executeMission() {
    if (!mission.value?.can_execute || executing.value) return;
    executing.value = true;
    try {
        const json = await apiFetch(`/api/v1/missions/${mission.value.id}/execute`, { method: 'POST' });
        if (json.code !== 0) {
            toast.error(json.message || t('run_failed'));
            return;
        }
        await resolveRun();
        if (runId.value) router.visit(`/missions/${mission.value.id}`);
    } finally {
        executing.value = false;
    }
}

async function removeContextRef(refID: string) {
    if (!mission.value || contextFrozen.value || ctxBusy.value) return;
    ctxBusy.value = refID;
    try {
        const json = await apiFetch(`/api/v1/missions/${mission.value.id}/context-refs/${refID}`, { method: 'DELETE' });
        if (json.code !== 0) {
            toast.error(json.message || t('remove_failed'));
            return;
        }
        await resolveRun();
    } finally {
        ctxBusy.value = '';
    }
}

async function continueFromHere() {
    continueArtifactIDs.value = [];
    if (runId.value) {
        const detail = await apiFetch<{ artifacts?: { id: string }[] }>(`/api/v1/mission-runs/${runId.value}`);
        if (detail.code === 0 && detail.data?.artifacts) {
            continueArtifactIDs.value = detail.data.artifacts.map((a) => a.id);
        }
    }
    continueOpen.value = true;
}

async function removeDerivedFrom() {
    if (!mission.value || contextFrozen.value || ctxBusy.value) return;
    ctxBusy.value = 'derived';
    try {
        const json = await apiFetch(`/api/v1/missions/${mission.value.id}/derived-from`, { method: 'DELETE' });
        if (json.code !== 0) {
            toast.error(json.message || t('remove_failed'));
            return;
        }
        await resolveRun();
    } finally {
        ctxBusy.value = '';
    }
}

// 补挂/改挂项目（V1.6 收官）：引用或 derived_from（任一方向）都会钉住项目，服务端拒绝、入口同步隐藏。
const moveOpen = ref(false);
const moveProjectID = ref('');
const moveBusy = ref(false);
const projectOptions = ref<{ id: string; name: string }[]>([]);
const projectPinned = computed(
    () => !!(missionContext.value?.refs?.length || missionContext.value?.derived_from || missionContext.value?.has_derived_children),
);
const canMoveProject = computed(() => !!mission.value && !projectPinned.value);

async function openMoveProject() {
    moveOpen.value = true;
    moveProjectID.value = mission.value?.project_id || '';
    const json = await apiFetch<{ items: { id: string; name: string }[] }>('/api/v1/projects');
    if (json.code === 0 && json.data) projectOptions.value = json.data.items;
}

async function moveProject() {
    if (!mission.value || !moveProjectID.value || moveBusy.value) return;
    moveBusy.value = true;
    try {
        const json = await apiFetch(`/api/v1/missions/${mission.value.id}`, {
            method: 'PATCH',
            body: JSON.stringify({ project_id: moveProjectID.value }),
        });
        if (json.code !== 0) {
            toast.error(json.message || t('reassign_failed'));
            return;
        }
        moveOpen.value = false;
        await resolveRun();
    } finally {
        moveBusy.value = false;
    }
}
</script>

<template>
    <AppShell v-bind="props" :title="title" @ready="resolveRun" @context-changed="resolveRun">
        <div class="mb-4">
            <Link href="/missions" class="text-xs text-zinc-500 underline">{{ t('back_to_missions') }}</Link>
        </div>

        <div v-if="mission" class="mb-4 rounded-xl border border-zinc-200 bg-white px-4 py-3 text-xs text-zinc-700">
            <p><span class="text-zinc-500">{{ t('goal') }}</span>{{ mission.goal || mission.title }}</p>
            <p v-if="mission.project_name || canMoveProject" class="mt-1 flex flex-wrap items-center gap-2">
                <span class="text-zinc-500">{{ t('project') }}</span>
                <span v-if="mission.project_name">{{ mission.project_name }}</span>
                <span v-else class="text-zinc-400">{{ t('unassigned') }}</span>
                <span v-if="mission.project_kind" class="text-zinc-400">（{{ mission.project_kind }}）</span>
                <span v-if="projectPinned" class="text-[11px] text-zinc-400">{{ t('project_locked_has_context_refs_or_derived_from_links_cannot_be_reassigned') }}</span>
                <button
                    v-if="canMoveProject && !moveOpen"
                    type="button"
                    class="text-[11px] text-zinc-500 underline decoration-dotted hover:text-zinc-800"
                    @click="openMoveProject"
                >
                    {{ mission.project_id ? t('change_project') : t('assign_to_project') }}
                </button>
            </p>
            <div v-if="moveOpen" class="mt-2 flex flex-wrap items-center gap-2">
                <select v-model="moveProjectID" class="rounded border border-zinc-300 bg-white px-2 py-1 text-xs">
                    <option v-for="p in projectOptions" :key="p.id" :value="p.id">{{ p.name }}</option>
                </select>
                <button
                    type="button"
                    class="rounded bg-zinc-900 px-2.5 py-1 text-xs text-white disabled:opacity-50"
                    :disabled="moveBusy || !moveProjectID || moveProjectID === mission.project_id"
                    @click="moveProject"
                >
                    {{ moveBusy ? t('saving') : t('save') }}
                </button>
                <button type="button" class="text-[11px] text-zinc-500 underline" @click="moveOpen = false">{{ t('cancel') }}</button>
                <span class="text-[11px] text-zinc-400">{{ t('missions_with_context_refs_or_derived_from_links_cannot_be_reassigned') }}</span>
            </div>
            <div v-if="sourceTitle || missionContext?.refs?.length" class="mt-2 border-t border-zinc-100 pt-2">
                <p class="text-[11px] text-zinc-400">{{ contextFrozen ? t('context_frozen_with_this_run') : t('context_editable_before_execution') }}</p>
                <p v-if="sourceTitle" class="mt-1 flex items-center gap-2">
                    <span class="text-zinc-500">{{ t('source_mission') }}</span>{{ sourceTitle }}
                    <button
                        v-if="!contextFrozen"
                        type="button"
                        class="text-[11px] text-zinc-400 underline decoration-dotted hover:text-red-600"
                        :disabled="ctxBusy === 'derived'"
                        @click="removeDerivedFrom"
                    >
                        {{ t('remove') }}
                    </button>
                </p>
                <ul v-if="missionContext?.refs?.length" class="mt-1 space-y-1">
                    <li v-for="ref in missionContext.refs" :key="ref.id" class="flex items-center gap-2">
                        <span class="rounded bg-zinc-100 px-1.5 py-0.5 text-[11px] text-zinc-600">
                            {{ ref.source_type === 'document' ? t('documents') : t('artifact') }}
                        </span>
                        <span>{{ ref.label || ref.source_id }}</span>
                        <button
                            v-if="!contextFrozen"
                            type="button"
                            class="text-[11px] text-zinc-400 underline decoration-dotted hover:text-red-600"
                            :disabled="ctxBusy === ref.id"
                            @click="removeContextRef(ref.id)"
                        >
                            {{ t('remove') }}
                        </button>
                    </li>
                </ul>
            </div>
            <p v-if="mission.workflow_name" class="mt-1">
                <span class="text-zinc-500">{{ t('workflow') }}</span>{{ mission.workflow_name }}
            </p>
            <p class="mt-1 text-xs text-zinc-600">
                {{ t('status') }}<span class="font-medium">{{ statusLabel[headerStatus] || headerStatus }}</span>
            </p>
            <button
                v-if="mission.can_execute"
                type="button"
                class="mt-3 rounded bg-zinc-900 px-3 py-1.5 text-xs text-white disabled:opacity-50"
                :disabled="executing"
                @click="executeMission"
            >
                {{ executing ? t('starting') : t('run') }}
            </button>
            <button
                v-if="mission.project_id"
                type="button"
                class="mt-3 ml-2 rounded border border-zinc-300 px-3 py-1.5 text-xs"
                @click="continueFromHere"
            >
                {{ t('continue_from_this_mission') }}
            </button>
        </div>
        <NewMissionWizard
            :open="continueOpen"
            :project-id="mission?.project_id"
            :derived-from-mission-id="mission?.id"
            :preselect-artifact-ids="continueArtifactIDs"
            @close="continueOpen = false"
            @submitted="continueOpen = false"
        />

        <p v-if="notFoundMsg" class="text-xs text-red-600">{{ notFoundMsg }}</p>
        <MissionRunDetail
            v-if="runId"
            :run-id="runId"
            :workflow-template-id="mission?.workflow_template_id || ''"
            @status="liveStatus = $event"
        />
        <p v-else-if="mission && !mission.can_execute" class="text-xs text-zinc-400">{{ t('no_execution_records') }}</p>
    </AppShell>
</template>
