import { ref } from 'vue';
import { apiFetch, hydrateTenantFromStorage, setTenantContext, currentOrgID, currentWorkspaceID } from '@/lib/api';
import type { Organization, WorkspaceSummary } from '@/lib/types';
import { t } from '@/lib/i18n';

const orgs = ref<Organization[]>([]);
const workspaces = ref<WorkspaceSummary[]>([]);
const ready = ref(false);
const loading = ref(false);

export function useTenant() {
    async function bootstrap(activeOrgID?: string, activeWorkspaceID?: string) {
        loading.value = true;
        try {
            hydrateTenantFromStorage(activeOrgID || '', activeWorkspaceID || '');
            const json = await apiFetch<{ items: Organization[] }>('/api/v1/organizations');
            if (json.code === 0 && json.data) {
                orgs.value = json.data.items;
            }
            let orgID = currentOrgID();
            if (!orgID && orgs.value.length > 0) {
                orgID = orgs.value[0].id;
            }
            if (orgID) {
                setTenantContext(orgID, currentWorkspaceID());
                await loadWorkspaces();
                const wsOK = workspaces.value.some((w) => w.id === currentWorkspaceID());
                if (!wsOK) {
                    setTenantContext(orgID, workspaces.value[0]?.id || '');
                }
            }
            ready.value = true;
        } finally {
            loading.value = false;
        }
    }

    async function loadWorkspaces() {
        const json = await apiFetch<{ items: WorkspaceSummary[] }>('/api/v1/workspaces');
        if (json.code === 0 && json.data) {
            workspaces.value = json.data.items;
        } else {
            workspaces.value = [];
        }
    }

    async function switchOrganization(orgID: string) {
        setTenantContext(orgID, '');
        const json = await apiFetch('/api/v1/active-context', {
            method: 'PUT',
            body: JSON.stringify({ organization_id: orgID }),
        });
        if (json.code !== 0) {
            throw new Error(json.message || t('failed_to_switch_organization'));
        }
        await loadWorkspaces();
        if (workspaces.value.length > 0) {
            await switchWorkspace(workspaces.value[0].id);
        }
    }

    async function switchWorkspace(wsID: string) {
        const orgID = currentOrgID();
        setTenantContext(orgID, wsID);
        const json = await apiFetch('/api/v1/active-context', {
            method: 'PUT',
            body: JSON.stringify({ organization_id: orgID, workspace_id: wsID }),
        });
        if (json.code !== 0) {
            throw new Error(json.message || t('failed_to_switch_workspace'));
        }
    }

    return {
        orgs,
        workspaces,
        ready,
        loading,
        bootstrap,
        loadWorkspaces,
        switchOrganization,
        switchWorkspace,
        currentOrgID,
        currentWorkspaceID,
    };
}
