<script setup lang="ts">
import { DialogClose, DialogContent, DialogOverlay, DialogPortal, DialogRoot, DialogTitle } from 'reka-ui';
import { t } from '@/lib/i18n';

defineProps<{
    open: boolean;
    title: string;
    subtitle?: string;
}>();
defineEmits<{ close: [] }>();
</script>

<template>
    <DialogRoot :open="open" @update:open="(v: boolean) => { if (!v) $emit('close') }">
        <DialogPortal>
            <DialogOverlay class="fixed inset-0 z-[70] bg-zinc-900/40" />
            <DialogContent
                class="fixed left-1/2 top-1/2 z-[71] max-h-[85vh] w-[calc(100vw-2rem)] max-w-md -translate-x-1/2 -translate-y-1/2 overflow-y-auto rounded-xl border border-zinc-200 bg-white p-5 shadow-lg"
            >
                <div class="flex items-start justify-between gap-3">
                    <div>
                        <DialogTitle class="text-sm font-semibold text-zinc-900">{{ title }}</DialogTitle>
                        <p v-if="subtitle" class="mt-1 text-xs text-zinc-500">{{ subtitle }}</p>
                    </div>
                    <DialogClose as-child>
                        <button type="button" class="shrink-0 text-xs text-zinc-500 underline hover:text-zinc-800">{{ t('close') }}</button>
                    </DialogClose>
                </div>
                <div class="mt-4">
                    <slot />
                </div>
                <div v-if="$slots.footer" class="mt-4 flex justify-end gap-2 border-t border-zinc-100 pt-3">
                    <slot name="footer" />
                </div>
            </DialogContent>
        </DialogPortal>
    </DialogRoot>
</template>
