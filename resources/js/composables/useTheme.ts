import { ref } from 'vue';

export type ThemeMode = 'auto' | 'light' | 'dark';
export type ResolvedTheme = 'light' | 'dark';

// Guest fallback cache; logged-in users use the account's appearance preference
// from the server. Keep the key and 'auto' fallback in sync with
// resources/views/app.html (first-paint inline script).
const STORAGE_KEY = 'mosaic-theme';

function readStoredMode(): ThemeMode {
    if (typeof localStorage === 'undefined') return 'auto';
    const raw = localStorage.getItem(STORAGE_KEY);
    return raw === 'light' || raw === 'dark' || raw === 'auto' ? raw : 'auto';
}

export const themeMode = ref<ThemeMode>(readStoredMode());

const media = typeof window !== 'undefined' ? window.matchMedia('(prefers-color-scheme: dark)') : null;

export function resolveTheme(mode: ThemeMode = themeMode.value): ResolvedTheme {
    if (mode === 'auto') return media?.matches ? 'dark' : 'light';
    return mode;
}

export function applyTheme(): void {
    if (typeof document === 'undefined') return;
    const resolved = resolveTheme();
    document.documentElement.classList.toggle('dark', resolved === 'dark');
    document.documentElement.style.colorScheme = resolved;
}

function cacheMode(next: ThemeMode): void {
    try {
        localStorage.setItem(STORAGE_KEY, next);
    } catch {
        // Private mode / quota: the theme still applies for this page view.
    }
}

// Applies a mode chosen by the user (optimistic local update; caller persists to the account API).
export function setThemeMode(next: ThemeMode): void {
    themeMode.value = next;
    cacheMode(next);
    applyTheme();
}

// Syncs the reactive mode with the account preference delivered in Inertia shared props.
export function syncThemeMode(next: ThemeMode): void {
    if (themeMode.value === next) {
        applyTheme();
        return;
    }
    themeMode.value = next;
    cacheMode(next);
    applyTheme();
}

// Called once from app.ts. The class is already on <html> thanks to the inline
// script, so this only syncs the reactive mode with what is painted.
export function initTheme(): void {
    applyTheme();
    media?.addEventListener('change', () => {
        if (themeMode.value === 'auto') applyTheme();
    });
}