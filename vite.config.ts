import inertia from '@inertiajs/vite';
import tailwindcss from '@tailwindcss/vite';
import vue from '@vitejs/plugin-vue';
import laravel from 'laravel-vite-plugin';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { defineConfig, lazyPlugins } from 'vite-plus';

const rootDir = path.dirname(fileURLToPath(import.meta.url));

export default defineConfig(({ isSsrBuild }) => ({
    plugins: lazyPlugins(() => [
        laravel({
            input: ['resources/css/app.css', 'resources/js/app.ts'],
            refresh: false,
            detectTls: false,
        }),
        inertia(),
        vue(),
        tailwindcss(),
    ]),
    resolve: {
        alias: {
            '@': path.resolve(rootDir, 'resources/js'),
        },
    },
    ssr: isSsrBuild ? { noExternal: true } : undefined,
    server: {
        host: 'localhost',
        watch: { ignored: ['**/storage/**'] },
    },
}));
