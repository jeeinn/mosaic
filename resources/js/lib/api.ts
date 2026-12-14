import type { ApiEnvelope } from './types';

const ORG_KEY = 'mosaic.active_organization_id';
const WS_KEY = 'mosaic.active_workspace_id';

let organizationID = '';
let workspaceID = '';

export function getTenantHeaders(): Record<string, string> {
    const headers: Record<string, string> = {};
    if (organizationID) headers['X-Organization-ID'] = organizationID;
    if (workspaceID) headers['X-Workspace-ID'] = workspaceID;
    return headers;
}

export function setTenantContext(orgID: string, wsID = '') {
    organizationID = orgID.trim();
    workspaceID = wsID.trim();
    if (typeof localStorage !== 'undefined') {
        if (organizationID) localStorage.setItem(ORG_KEY, organizationID);
        else localStorage.removeItem(ORG_KEY);
        if (workspaceID) localStorage.setItem(WS_KEY, workspaceID);
        else localStorage.removeItem(WS_KEY);
    }
}

export function hydrateTenantFromStorage(fallbackOrg = '', fallbackWs = '') {
    // Session/Inertia props win over localStorage so a new login never keeps a stale tenant.
    if (typeof localStorage !== 'undefined') {
        organizationID = fallbackOrg || localStorage.getItem(ORG_KEY) || '';
        workspaceID = fallbackWs || localStorage.getItem(WS_KEY) || '';
    } else {
        organizationID = fallbackOrg;
        workspaceID = fallbackWs;
    }
}

export function currentOrgID() {
    return organizationID;
}

export function currentWorkspaceID() {
    return workspaceID;
}

export async function apiFetch<T = unknown>(
    input: string,
    init: RequestInit = {},
): Promise<ApiEnvelope<T>> {
    const headers = new Headers(init.headers || {});
    if (!headers.has('Content-Type') && init.body) {
        headers.set('Content-Type', 'application/json');
    }
    const tenant = getTenantHeaders();
    for (const [k, v] of Object.entries(tenant)) {
        if (!headers.has(k)) headers.set(k, v);
    }
    const res = await fetch(input, { ...init, headers });
    return (await res.json()) as ApiEnvelope<T>;
}
