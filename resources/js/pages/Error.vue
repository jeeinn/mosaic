<script setup lang="ts">
defineProps<{
    error: {
        status: number;
        message: string;
    };
}>();
</script>

<template>
    <div class="flex min-h-screen items-center justify-center bg-zinc-50 px-6">
        <main class="flex items-center gap-4 text-zinc-700">
            <span class="border-r border-zinc-300 pr-4 text-lg font-semibold text-zinc-900">{{ error.status }}</span>
            <p class="text-sm">{{ error.message }}</p>
        </main>
    </div>
</template>
