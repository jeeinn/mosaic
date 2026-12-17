export type ReceiptItem = {
    raw: string;
    fields: { key: string; value: string }[];
};

export type SplitReceiptResult = {
    body: string;
    receipts: ReceiptItem[];
};

const RECEIPT_HEADING = /^#{2,4}\s*(交付产物回执|测试输出回执|交付回执|delivery receipt|test output receipt)\s*$/im;

/**
 * Splits a legacy mock/tool "delivery receipt" section out of Markdown so it never renders as
 * report body text. New mock outputs no longer append it, but stored runs and copied documents
 * may still contain the section.
 */
export function splitReceipt(source: string): SplitReceiptResult {
    const text = source || '';
    const match = RECEIPT_HEADING.exec(text);
    if (!match || match.index === undefined) {
        return { body: text, receipts: [] };
    }
    const body = text.slice(0, match.index).trimEnd();
    const tail = text.slice(match.index + match[0].length);
    const receipts: ReceiptItem[] = [];
    for (const rawLine of tail.split(/\r?\n/)) {
        const line = rawLine.trim();
        if (!line.startsWith('- ')) continue;
        let content = line.slice(2).trim();
        if (content.startsWith('`') && content.endsWith('`')) {
            content = content.slice(1, -1);
        }
        let fields: { key: string; value: string }[] = [];
        try {
            const parsed = JSON.parse(content) as Record<string, unknown>;
            if (parsed && typeof parsed === 'object' && !Array.isArray(parsed)) {
                fields = Object.entries(parsed).map(([key, value]) => ({
                    key,
                    value: typeof value === 'string' ? value : JSON.stringify(value),
                }));
            }
        } catch {
            fields = [];
        }
        receipts.push({ raw: content, fields });
    }
    return { body, receipts };
}