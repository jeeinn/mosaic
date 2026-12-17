import { t, type MessageKey } from '@/lib/i18n';

export const STAGE_PRESET_VALUES = [
    'planning',
    'research',
    'execution',
    'develop',
    'test',
    'review',
    'human_approval',
] as const;

export type StagePreset = (typeof STAGE_PRESET_VALUES)[number];

export const STAGE_NAME_PRESETS: readonly { value: StagePreset; labelKey: MessageKey }[] = [
    { value: 'planning', labelKey: 'planning' },
    { value: 'research', labelKey: 'research' },
    { value: 'execution', labelKey: 'stage_name_execution' },
    { value: 'develop', labelKey: 'stage_name_develop' },
    { value: 'test', labelKey: 'stage_name_test' },
    { value: 'review', labelKey: 'review' },
    { value: 'human_approval', labelKey: 'human_approval' },
];

export type StageEnvInput = {
    clone_repo?: boolean;
    sandbox?: boolean;
    push_after_approval?: boolean;
};

export type StageEnvDraft = {
    clone_repo: boolean;
    sandbox: boolean;
    push_after_approval: boolean;
    envTouched: boolean;
};

export function isStagePreset(name: string): name is StagePreset {
    return (STAGE_PRESET_VALUES as readonly string[]).includes(name);
}

export function stageNameLabel(name: string): string {
    const preset = STAGE_NAME_PRESETS.find((item) => item.value === name);
    if (preset) return t(preset.labelKey);
    const trimmed = name.trim();
    return trimmed || t('stage_name_unset');
}

export function envDraftFrom(stage: { stage_role?: string; env?: StageEnvInput | null }): StageEnvDraft {
    if (stage.env) {
        const sandbox = !!stage.env.sandbox;
        return {
            clone_repo: !!stage.env.clone_repo || sandbox,
            sandbox,
            push_after_approval: !!stage.env.push_after_approval,
            envTouched: true,
        };
    }
    const legacy = stage.stage_role === 'develop' || stage.stage_role === 'test';
    return {
        clone_repo: legacy,
        sandbox: legacy,
        push_after_approval: false,
        envTouched: false,
    };
}

export function envPayload(env: StageEnvDraft, approval: boolean): StageEnvInput | undefined {
    if (approval || !env.envTouched) return undefined;
    const sandbox = env.sandbox;
    return {
        clone_repo: env.clone_repo || sandbox,
        sandbox,
        push_after_approval: env.push_after_approval,
    };
}

export function envSummary(env: StageEnvDraft, approval: boolean): string {
    if (approval) return t('env_summary_approval');
    const parts: string[] = [];
    if (env.clone_repo || env.sandbox) parts.push(t('env_summary_clone'));
    if (env.sandbox) parts.push(t('env_summary_sandbox'));
    if (env.push_after_approval) parts.push(t('env_summary_push'));
    if (parts.length === 0) return t('env_summary_none');
    return parts.join('');
}
