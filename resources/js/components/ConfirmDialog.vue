<script setup lang="ts">
defineProps<{
    open: boolean;
    title: string;
    message: string;
    confirmLabel?: string;
    danger?: boolean;
}>();
defineEmits<{ confirm: []; cancel: [] }>();
</script>

<template>
    <div v-if="open" class="fixed inset-0 z-[70] flex items-end justify-center sm:items-center">
        <div class="absolute inset-0 bg-zinc-900/40" @click="$emit('cancel')" />
        <div
            class="relative z-10 w-full max-w-sm rounded-t-2xl border border-zinc-200 bg-white p-4 shadow-lg sm:rounded-xl"
            role="alertdialog"
            :aria-label="title"
        >
            <h2 class="text-sm font-semibold text-zinc-900">{{ title }}</h2>
            <p class="mt-2 text-xs leading-relaxed text-zinc-600">{{ message }}</p>
            <div class="mt-4 flex justify-end gap-2">
                <button type="button" class="rounded border border-zinc-300 px-3 py-1.5 text-xs" @click="$emit('cancel')">
                    取消
                </button>
                <button
                    type="button"
                    class="rounded px-3 py-1.5 text-xs text-white"
                    :class="danger ? 'bg-red-700 hover:bg-red-800' : 'bg-zinc-900'"
                    @click="$emit('confirm')"
                >
                    {{ confirmLabel || '确认' }}
                </button>
            </div>
        </div>
    </div>
</template>
