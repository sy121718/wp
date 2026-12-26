// 两个对话入口共用 SSE 分帧。字段校验和界面更新由各自的消费者负责。
export async function readEvents(body: ReadableStream<Uint8Array>, signal: AbortSignal,
    consume: (value: Record<string, unknown>) => void): Promise<void> {
    const reader = body.getReader();
    const decoder = new TextDecoder();
    let buffer = '';
    const cancel = () => { void reader.cancel().catch(() => {}); };
    signal.addEventListener('abort', cancel, { once: true });
    try {
        if (signal.aborted) { cancel(); return; }
        while (!signal.aborted) {
            const next = await reader.read();
            if (next.done || signal.aborted) break;
            buffer += decoder.decode(next.value, { stream: true });
            const frames = buffer.split(/\r?\n\r?\n/);
            buffer = frames.pop() || '';
            for (const frame of frames) {
                if (signal.aborted) return;
                const data = frame.split(/\r?\n/).filter(line => line.startsWith('data:'))
                    .map(line => line.slice(5).replace(/^ /, '')).join('\n');
                if (!data) continue;
                let value: unknown;
                try { value = JSON.parse(data); } catch { continue; }
                if (value && typeof value === 'object' && !Array.isArray(value)) {
                    consume(value as Record<string, unknown>);
                }
            }
        }
    } finally {
        signal.removeEventListener('abort', cancel);
        reader.releaseLock();
    }
}
