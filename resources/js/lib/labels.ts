// UI 展示用的领域值中文映射。key 保持后端原始值，只用于界面文案。
export const kindLabel: Record<string, string> = {
    general: '通用',
    research: '调研',
    content: '内容',
    development: '研发',
};

export function kindText(kind?: string): string {
    return (kind && kindLabel[kind]) || kind || '—';
}
