<script setup lang="ts">
import { computed } from 'vue';
import MarkdownIt from 'markdown-it';

// Render Markdown artifacts/reports as HTML (audit U-5). html:false keeps raw HTML inert,
// linkify for URLs; we open links in a new tab and never allow javascript: URLs.
const md = new MarkdownIt({
    html: false,
    linkify: true,
    breaks: false,
    typographer: false,
});

md.renderer.rules.link_open = (tokens, idx, options, _env, self) => {
    const href = tokens[idx].attrGet('href') || '';
    if (/^javascript:/i.test(href)) {
        tokens[idx].attrSet('href', '#');
    }
    tokens[idx].attrSet('target', '_blank');
    tokens[idx].attrSet('rel', 'noopener noreferrer');
    return self.renderToken(tokens, idx, options);
};

const props = withDefaults(defineProps<{ source: string; maxHeight?: string }>(), {
    maxHeight: '32rem',
});

const html = computed(() => md.render(props.source || ''));
</script>

<template>
    <div
        class="markdown-body overflow-auto rounded-lg border border-zinc-200 bg-zinc-50 px-4 py-3 text-sm leading-6 text-zinc-800"
        :style="{ maxHeight }"
        v-html="html"
    />
</template>

<style scoped>
.markdown-body :deep(h1) {
    font-size: 1.15rem;
    font-weight: 600;
    margin: 0.75rem 0 0.5rem;
}
.markdown-body :deep(h2) {
    font-size: 1rem;
    font-weight: 600;
    margin: 0.75rem 0 0.4rem;
}
.markdown-body :deep(h3) {
    font-size: 0.9rem;
    font-weight: 600;
    margin: 0.6rem 0 0.3rem;
}
.markdown-body :deep(p) {
    margin: 0.4rem 0;
}
.markdown-body :deep(ul),
.markdown-body :deep(ol) {
    margin: 0.4rem 0 0.4rem 1.2rem;
    list-style: disc;
}
.markdown-body :deep(ol) {
    list-style: decimal;
}
.markdown-body :deep(code) {
    background: #f4f4f5;
    border-radius: 0.25rem;
    padding: 0.1rem 0.3rem;
    font-size: 0.8rem;
}
.markdown-body :deep(pre) {
    background: #f4f4f5;
    border-radius: 0.5rem;
    padding: 0.6rem 0.75rem;
    overflow-x: auto;
    margin: 0.5rem 0;
}
.markdown-body :deep(pre code) {
    background: transparent;
    padding: 0;
}
.markdown-body :deep(table) {
    border-collapse: collapse;
    width: 100%;
    margin: 0.6rem 0;
    font-size: 0.8rem;
}
.markdown-body :deep(th),
.markdown-body :deep(td) {
    border: 1px solid #e4e4e7;
    padding: 0.35rem 0.5rem;
    text-align: left;
    vertical-align: top;
}
.markdown-body :deep(th) {
    background: #fafafa;
    font-weight: 600;
}
.markdown-body :deep(blockquote) {
    border-left: 3px solid #d4d4d8;
    padding-left: 0.75rem;
    color: #52525b;
    margin: 0.5rem 0;
}
.markdown-body :deep(a) {
    color: #1d4ed8;
    text-decoration: underline;
}
</style>
