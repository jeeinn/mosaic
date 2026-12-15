<script setup lang="ts">
import { t } from '@/lib/i18n';
defineProps<{ open: boolean; title: string; subtitle?: string }>();
defineEmits<{ close: [] }>();
</script>

<template>
    <div v-if="open" class="fixed inset-0 z-[60] flex items-end justify-center sm:items-center">
        <div class="absolute inset-0 bg-zinc-900/40" @click="$emit('close')" />
        <div
            class="relative z-10 flex max-h-[92vh] w-full max-w-2xl flex-col overflow-hidden rounded-t-2xl border border-zinc-200 bg-white shadow-lg sm:rounded-xl"
        >
            <div class="flex items-center justify-between border-b border-zinc-200 px-4 py-3">
                <div>
                    <h2 class="text-sm font-semibold">{{ title }}</h2>
                    <p v-if="subtitle" class="text-[11px] text-zinc-500">{{ subtitle }}</p>
                </div>
                <button type="button" class="text-xs text-zinc-500 underline" @click="$emit('close')">{{ t('close') }}</button>
            </div>
            <div class="flex-1 overflow-y-auto px-4 py-4">
                <slot />
            </div>
        </div>
    </div>
</template>
