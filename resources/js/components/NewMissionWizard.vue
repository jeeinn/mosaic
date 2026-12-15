<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue';
import { router } from '@inertiajs/vue3';
import { apiFetch } from '@/lib/api';
import { useToast } from '@/composables/useToast';
import type { ProjectRepoRow, ProjectSummary, WorkflowRow } from '@/lib/types';
import { t } from '@/lib/i18n';

const props = defineProps<{
    open: boolean;
    projectId?: string;
    derivedFromMissionId?: string;
    preselectArtifactIds?: string[];
}>();
const emit = defineEmits<{ close: []; submitted: [missionId: string] }>();
const toast = useToast();

const goal = ref('');
const projects = ref<ProjectSummary[]>([]);
const workflows = ref<WorkflowRow[]>([]);
const selectedProjectID = ref('');
const selectedWorkflowID = ref('');
const projectRepoCount = ref(0);
const executeNow = ref(false);
const submitting = ref(false);
const showContext = ref(false);
const docChoices = ref<{ id: string; title: string }[]>([]);
const artChoices = ref<{ id: string; name: string; mission_title?: string }[]>([]);
const picked = ref<string[]>([]);
const loadingOptions = ref(false);

const selectedProject = computed(() => projects.value.find((p) => p.id === selectedProjectID.value));
const selectedWorkflow = computed(() => workflows.value.find((w) => w.id === selectedWorkflowID.value));

const needsRepos = computed(() => {
    const kind = selectedProject.value?.kind || '';
    const wfName = (selectedWorkflow.value?.name || '').toLowerCase();
    return kind === 'development' || wfName.includes('development');
});

const canSubmit = computed(() => {
    if (loadingOptions.value || !goal.value.trim() || !selectedProjectID.value || !selectedWorkflowID.value) return false;
    if (needsRepos.value && projectRepoCount.value < 1) return false;
    return true;
});

async function loadOptions() {
    loadingOptions.value = true;
    try {
        const [p, wf] = await Promise.all([
            apiFetch<{ items: ProjectSummary[] }>('/api/v1/projects'),
            apiFetch<{ items: WorkflowRow[] }>('/api/v1/workflows'),
        ]);
        if (p.code === 0 && p.data) projects.value = p.data.items;
        if (wf.code === 0 && wf.data) workflows.value = wf.data.items;
        // V1.6-A: a preset project (workbench entry) wins over the auto-pick below.
        if (props.projectId && projects.value.some((x) => x.id === props.projectId)) {
            selectedProjectID.value = props.projectId;
        }
        if (!selectedProjectID.value && projects.value.length) {
            const preferDev = projects.value.find((x) => x.kind === 'development');
            selectedProjectID.value = preferDev?.id || projects.value[0].id;
        }
        if (!selectedWorkflowID.value && workflows.value.length) {
            selectedWorkflowID.value = workflows.value[0].id;
        }
        await refreshRepoCount();
        await loadContextChoices(true);
    } finally {
        loadingOptions.value = false;
    }
}

async function loadContextChoices(applyPreset = false) {
    docChoices.value = [];
    artChoices.value = [];
    if (!selectedProjectID.value) return;
    const [docs, arts] = await Promise.all([
        apiFetch<{ items: { id: string; title: string }[] }>(
            `/api/v1/documents?project_id=${encodeURIComponent(selectedProjectID.value)}`,
        ),
        apiFetch<{ items: { id: string; name: string }[] }>(
            `/api/v1/artifacts?project_id=${encodeURIComponent(selectedProjectID.value)}`,
        ),
    ]);
    if (docs.code === 0 && docs.data) docChoices.value = docs.data.items;
    if (arts.code === 0 && arts.data) artChoices.value = arts.data.items;
    if (applyPreset) {
        const want = new Set(props.preselectArtifactIds || []);
        picked.value = artChoices.value.filter((a) => want.has(a.id)).map((a) => `artifact:${a.id}`);
        if (picked.value.length) showContext.value = true;
    }
}

function togglePick(key: string) {
    picked.value = picked.value.includes(key) ? picked.value.filter((k) => k !== key) : [...picked.value, key];
}

async function refreshRepoCount() {
    projectRepoCount.value = 0;
    if (!selectedProjectID.value) return;
    const json = await apiFetch<{ items: ProjectRepoRow[] }>(
        `/api/v1/project-repos?project_id=${encodeURIComponent(selectedProjectID.value)}`,
    );
    if (json.code === 0 && json.data) projectRepoCount.value = json.data.items.length;
}

async function submit() {
    if (!canSubmit.value) {
        if (needsRepos.value && projectRepoCount.value < 1) {
            toast.error(t('projects_no_repos_go_hint'));
        } else {
            toast.error(t('enter_a_goal_and_select_a_project_and_workflow'));
        }
        return;
    }
    submitting.value = true;
    try {
        const json = await apiFetch<{ mission?: { id: string }; mission_run?: { id: string } }>(
            '/api/v1/team-missions',
            {
                method: 'POST',
                body: JSON.stringify({
                    project_id: selectedProjectID.value,
                    workflow_template_id: selectedWorkflowID.value,
                    goal: goal.value.trim(),
                    entry_source: 'wizard',
                    scene_type: 'custom',
                    execute_now: executeNow.value,
                    derived_from_mission_id: props.derivedFromMissionId || undefined,
                    context_refs: picked.value.map((key) => {
                        const [source_type, source_id] = key.split(':');
                        return { source_type, source_id };
                    }),
                }),
            },
        );
        if (json.code !== 0 || !json.data) throw new Error(json.message || t('submit_failed'));
        const missionID = json.data.mission?.id || '';
        const started = executeNow.value;
        emit('submitted', missionID);
        emit('close');
        goal.value = '';
        executeNow.value = false;
        if (started && missionID) router.visit(`/missions/${missionID}`);
        else router.visit('/missions');
    } catch (e) {
        toast.error(e instanceof Error ? e.message : t('submit_failed'));
    } finally {
        submitting.value = false;
    }
}

watch(
    () => props.open,
    (v) => {
        if (v) {
            executeNow.value = false;
            picked.value = [];
            showContext.value = !!props.derivedFromMissionId || (props.preselectArtifactIds?.length ?? 0) > 0;
            selectedProjectID.value = props.projectId || '';
            void loadOptions();
        }
    },
);

watch(selectedProjectID, () => {
    void refreshRepoCount();
    void loadContextChoices(false);
});

onMounted(() => {
    if (props.open) void loadOptions();
});
</script>

<template>
    <div v-if="open" class="fixed inset-0 z-[60] flex items-end justify-center sm:items-center">
        <div class="absolute inset-0 bg-zinc-900/40" @click="emit('close')" />
        <div
            class="relative z-10 flex max-h-[92vh] w-full max-w-lg flex-col overflow-hidden rounded-t-2xl border border-zinc-200 bg-white shadow-lg sm:rounded-xl"
        >
            <div class="flex items-center justify-between border-b border-zinc-200 px-4 py-3">
                <div>
                    <h2 class="text-sm font-semibold">{{ t('new_mission_2') }}</h2>
                    <p class="text-[11px] text-zinc-500">{{ t('fill_in_the_goal_and_select_a_project_and_workflow_to_create') }}</p>
                </div>
                <button type="button" class="text-xs text-zinc-500 underline" @click="emit('close')">{{ t('close') }}</button>
            </div>

            <div class="flex-1 space-y-3 overflow-y-auto px-4 py-4">
                <div>
                    <label class="mb-1 block text-xs font-medium text-zinc-700">{{ t('mission_goal') }}</label>
                    <textarea
                        v-model="goal"
                        rows="3"
                        class="w-full rounded-lg border border-zinc-300 px-3 py-2 text-sm"
                        :placeholder="t('describe_the_requirement_or_question')"
                    />
                </div>

                <div>
                    <label class="mb-1 block text-xs font-medium text-zinc-700">{{ t('projects') }}</label>
                    <p v-if="loadingOptions" class="text-xs text-zinc-400">{{ t('loading') }}</p>
                    <select
                        v-else-if="projects.length"
                        v-model="selectedProjectID"
                        class="w-full rounded border border-zinc-300 px-2.5 py-1.5 text-xs"
                    >
                        <option v-for="p in projects" :key="p.id" :value="p.id">{{ p.name }}（{{ p.kind }}）</option>
                    </select>
                    <p v-else class="text-xs text-amber-700">
                        {{ t('no_projects') }}
                        <a href="/workspace" class="underline">{{ t('create_a_project_in_workspace') }}</a>
                    </p>
                    <p v-if="selectedProjectID" class="mt-1 text-[11px] text-zinc-500">
                        {{ t('bound_repositories') }}{{ projectRepoCount }} {{ t('item_unit') }}
                    </p>
                </div>

                <div>
                    <label class="mb-1 block text-xs font-medium text-zinc-700">{{ t('workflows') }}</label>
                    <p v-if="loadingOptions" class="text-xs text-zinc-400">{{ t('loading') }}</p>
                    <select
                        v-else-if="workflows.length"
                        v-model="selectedWorkflowID"
                        class="w-full rounded border border-zinc-300 px-2.5 py-1.5 text-xs"
                    >
                        <option v-for="w in workflows" :key="w.id" :value="w.id">{{ w.name }}</option>
                    </select>
                    <p v-else class="text-xs text-amber-700">
                        {{ t('no_workflows') }}
                        <a href="/orchestration/workflows" class="underline">{{ t('configure_workflows_in_orchestration') }}</a>
                    </p>
                    <p v-if="needsRepos && projectRepoCount < 1" class="mt-1 text-xs text-amber-700">
                        {{ t('projects_repos_required_hint') }}
                        <a
                            :href="`/orchestration/repos?project_id=${encodeURIComponent(selectedProjectID)}`"
                            class="underline"
                        >{{ t('go_to_orchestration_repos') }}</a>
                    </p>
                </div>

                <div>
                    <button type="button" class="text-xs text-zinc-600 underline" @click="showContext = !showContext">
                        {{ showContext ? t('hide_existing_context') : t('use_existing_context_optional') }}
                    </button>
                    <p v-if="props.derivedFromMissionId" class="mt-1 text-[11px] text-zinc-500">{{ t('recorded_as_continuing_from_this_mission_you_can_change_the_context') }}</p>
                    <div v-if="showContext" class="mt-2 space-y-1 text-xs text-zinc-700">
                        <label v-for="doc in docChoices" :key="doc.id" class="flex items-center gap-2">
                            <input type="checkbox" :checked="picked.includes('document:' + doc.id)" @change="togglePick('document:' + doc.id)" />
                            <span class="shrink-0 rounded bg-zinc-100 px-1 text-[10px] text-zinc-500">{{ t('documents') }}</span>
                            <span class="truncate">{{ doc.title }}</span>
                        </label>
                        <label v-for="art in artChoices" :key="art.id" class="flex items-center gap-2">
                            <input type="checkbox" :checked="picked.includes('artifact:' + art.id)" @change="togglePick('artifact:' + art.id)" />
                            <span class="shrink-0 rounded bg-zinc-100 px-1 text-[10px] text-zinc-500">{{ t('artifact') }}</span>
                            <span class="truncate">{{ art.name }}</span>
                            <span v-if="art.mission_title" class="truncate text-[10px] text-zinc-400">· {{ art.mission_title }}</span>
                        </label>
                        <p v-if="docChoices.length + artChoices.length === 0" class="text-zinc-400">{{ t('this_project_has_no_documents_or_artifacts_yet') }}</p>
                    </div>
                </div>

                <label class="flex items-center gap-2 text-xs text-zinc-700">
                    <input v-model="executeNow" type="checkbox" class="rounded border-zinc-300" />
                    {{ t('execute_immediately_after_creation') }}
                </label>
                <p class="text-[11px] text-zinc-400">{{ t('unchecked_by_default_creates_the_mission_only_click_run_in_the_mission_list_later') }}</p>
            </div>

            <div class="flex items-center justify-end gap-2 border-t border-zinc-200 px-4 py-3">
                <button type="button" class="rounded border border-zinc-300 px-3 py-1.5 text-xs" @click="emit('close')">
                    {{ t('cancel') }}
                </button>
                <button
                    type="button"
                    class="rounded bg-zinc-900 px-4 py-1.5 text-xs font-medium text-white disabled:opacity-50"
                    :disabled="submitting || !canSubmit"
                    @click="submit"
                >
                    {{ submitting ? t('creating_2') : t('create') }}
                </button>
            </div>
        </div>
    </div>
</template>
