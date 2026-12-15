import { ref } from 'vue';
import { zhCNKeys, type MessageKey } from './zh-CN';
import { enUS } from './en-US';

export type Locale = 'zh-CN' | 'en-US';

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

export function setLocale(next: Locale): void {
    const normalized = normalizeLocale(next);
    locale.value = normalized;
    if (typeof document !== 'undefined') {
        document.documentElement.lang = normalized;
    }
}

function substitute(text: string, params?: Record<string, string | number>): string {
    if (!params) return text;
    let out = text;
    for (const [key, value] of Object.entries(params)) {
        out = out.replaceAll(`{${key}}`, String(value));
    }
    return out;
}

export function t(key: MessageKey, params?: Record<string, string | number>): string {
    const text = locale.value === 'en-US' ? (enUS[key] ?? key) : key;
    return substitute(text, params);
}

export function formatDateTime(
    value: string | number | Date,
    options?: Intl.DateTimeFormatOptions,
): string {
    const d = value instanceof Date ? value : new Date(value);
    if (Number.isNaN(d.getTime())) return typeof value === 'string' ? value : '';
    return d.toLocaleString(locale.value, options);
}

export function formatNumber(value: number, options?: Intl.NumberFormatOptions): string {
    return value.toLocaleString(locale.value, options);
}

export { zhCNKeys };
export type { MessageKey };
