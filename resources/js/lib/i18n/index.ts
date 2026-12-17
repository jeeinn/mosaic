import { ref } from 'vue';
import { enUS, type MessageKey } from './en-US';
import { zhCN } from './zh-CN';

export type Locale = 'zh-CN' | 'en-US';
export type { MessageKey };

function normalizeLocale(value?: string): Locale {
    return value === 'en-US' ? 'en-US' : 'zh-CN';
}

function initialLocale(): Locale {
    if (typeof document !== 'undefined') {
        return normalizeLocale(document.documentElement.lang);
    }
    return 'zh-CN';
}

export const locale = ref<Locale>(initialLocale());
export const timezone = ref<string>('UTC');

export function setLocale(next: Locale): void {
    const normalized = normalizeLocale(next);
    locale.value = normalized;
    if (typeof document !== 'undefined') {
        document.documentElement.lang = normalized;
    }
}

export function setTimezone(next?: string): void {
    timezone.value = typeof next === 'string' && next.trim() ? next.trim() : 'UTC';
}

function substitute(text: string, params?: Record<string, string | number>): string {
    if (!params) return text;
    let out = text;
    for (const [key, value] of Object.entries(params)) {
        out = out.replaceAll(`{${key}}`, String(value));
    }
    return out;
}

function lookup(key: MessageKey): string {
    // en-US is the base/default catalog; peripheral locales extend it and fall back to English.
    if (locale.value === 'zh-CN') {
        return zhCN[key] ?? enUS[key] ?? key;
    }
    return enUS[key] ?? key;
}

export function t(key: MessageKey, params?: Record<string, string | number>): string {
    return substitute(lookup(key), params);
}

export function formatDateTime(
    value: string | number | Date,
    options?: Intl.DateTimeFormatOptions,
): string {
    const d = value instanceof Date ? value : new Date(value);
    if (Number.isNaN(d.getTime())) return typeof value === 'string' ? value : '';
    const zone = options?.timeZone || timezone.value || 'UTC';
    // UTC is the unset/default zone: show an explicit ISO-8601 `...Z` timestamp so it is
    // unambiguous. Once a user timezone is configured, render local time without a suffix.
    if (zone.toUpperCase() === 'UTC') {
        return d.toISOString().replace(/\.\d{3}Z$/, 'Z');
    }
    const resolved: Intl.DateTimeFormatOptions = {
        ...options,
        timeZone: zone,
    };
    try {
        return d.toLocaleString(locale.value, resolved);
    } catch {
        try {
            return d.toLocaleString(locale.value, options);
        } catch {
            return d.toISOString();
        }
    }
}

export function formatNumber(value: number, options?: Intl.NumberFormatOptions): string {
    return value.toLocaleString(locale.value, options);
}
