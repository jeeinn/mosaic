import { ref } from 'vue';

export type ToastKind = 'success' | 'error' | 'info';

export interface ToastItem {
    id: number;
    kind: ToastKind;
    message: string;
}

const items = ref<ToastItem[]>([]);
let seq = 0;

// Singleton toast store: pages call useToast().success(...) and the <ToastHost />
// mounted in AppShell renders the stack. Deliberately tiny — no queue config,
// no action buttons (AGENTS.md: no premature abstraction).
export function useToast() {
    function show(kind: ToastKind, message: string, ms: number) {
        const id = ++seq;
        items.value = [...items.value, { id, kind, message }];
        if (ms > 0) window.setTimeout(() => dismiss(id), ms);
    }
    function dismiss(id: number) {
        items.value = items.value.filter((t) => t.id !== id);
    }
    return {
        items,
        success: (message: string) => show('success', message, 2500),
        error: (message: string) => show('error', message, 4500),
        info: (message: string) => show('info', message, 3000),
        dismiss,
    };
}
