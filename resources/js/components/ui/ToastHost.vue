<script setup lang="ts">
import { useToast, type ToastKind } from '@/composables/useToast';

const { items, dismiss } = useToast();

const dotClass: Record<ToastKind, string> = {
    success: 'bg-emerald-500',
    error: 'bg-red-500',
    info: 'bg-zinc-400',
};
</script>

<template>
    <Teleport to="body">
        <div class="pointer-events-none fixed right-4 top-4 z-[100] flex w-72 flex-col gap-2" aria-live="polite">
            <TransitionGroup name="toast">
                <button
                    v-for="t in items"
                    :key="t.id"
                    type="button"
                    class="pointer-events-auto flex items-start gap-2 rounded-lg border border-zinc-200 bg-white px-3.5 py-2.5 text-left text-xs shadow-lg"
                    @click="dismiss(t.id)"
                >
                    <span class="mt-1 size-2 shrink-0 rounded-full" :class="dotClass[t.kind]" />
                    <span class="leading-relaxed text-zinc-700">{{ t.message }}</span>
                </button>
            </TransitionGroup>
        </div>
    </Teleport>
</template>

<style scoped>
.toast-enter-active,
.toast-leave-active {
    transition:
        opacity 0.18s ease,
        transform 0.18s ease;
}
.toast-enter-from,
.toast-leave-to {
    opacity: 0;
    transform: translateY(-6px);
}
</style>
