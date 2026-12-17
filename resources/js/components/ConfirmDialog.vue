<script setup lang="ts">
import { DialogClose, DialogContent, DialogDescription, DialogOverlay, DialogPortal, DialogRoot, DialogTitle } from 'reka-ui';
import { t } from '@/lib/i18n';

defineProps<{
    open: boolean;
    title: string;
    message: string;
    confirmLabel?: string;
    danger?: boolean;
    loading?: boolean;
}>();
defineEmits<{ confirm: []; cancel: [] }>();
</script>

<template>
    <DialogRoot :open="open" @update:open="(v: boolean) => { if (!v) $emit('cancel') }">
        <DialogPortal>
            <DialogOverlay class="fixed inset-0 z-[70] bg-zinc-900/40 data-[state=open]:animate-in data-[state=open]:fade-in-0" />
            <DialogContent
                class="fixed left-1/2 top-1/2 z-[71] w-[calc(100vw-2rem)] max-w-sm -translate-x-1/2 -translate-y-1/2 rounded-xl border border-zinc-200 bg-white p-4 shadow-lg"
                role="alertdialog"
                :aria-label="title"
            >
                <DialogTitle class="text-sm font-semibold text-zinc-900">{{ title }}</DialogTitle>
                <DialogDescription class="mt-2 text-xs leading-relaxed text-zinc-600">{{ message }}</DialogDescription>
                <div class="mt-4 flex justify-end gap-2">
                    <DialogClose as-child>
                        <button
                            type="button"
                            class="rounded border border-zinc-300 px-3 py-1.5 text-xs disabled:opacity-50"
                            :disabled="loading"
                            @click="$emit('cancel')"
                        >
                            {{ t('cancel') }}
                        </button>
                    </DialogClose>
                    <button
                        type="button"
                        class="rounded px-3 py-1.5 text-xs text-white disabled:opacity-50"
                        :class="danger ? 'bg-red-700 hover:bg-red-800' : 'bg-zinc-900'"
                        :disabled="loading"
                        @click="$emit('confirm')"
                    >
                        {{ loading ? t('processing') : confirmLabel || t('confirm') }}
                    </button>
                </div>
            </DialogContent>
        </DialogPortal>
    </DialogRoot>
</template>
