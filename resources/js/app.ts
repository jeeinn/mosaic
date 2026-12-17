import '../css/app.css';
import { createInertiaApp } from '@inertiajs/vue3';
import { initTheme } from '@/composables/useTheme';

initTheme();

void createInertiaApp({
    serverHead: true,
    progress: {
        color: '#18181b',
    },
});
