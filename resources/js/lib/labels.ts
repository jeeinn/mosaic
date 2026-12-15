
import { t } from '@/lib/i18n';
// UI 展示用的领域值中文映射。key 保持后端原始值，只用于界面文案。
export const kindLabel: Record<string, string> = {
    general: t('general'),
    research: t('research'),
    content: t('content'),
    development: t('development'),
};

export function kindText(kind?: string): string {
    return (kind && kindLabel[kind]) || kind || '—';
}
