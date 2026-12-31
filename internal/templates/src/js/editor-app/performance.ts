import { wbText, wbFormat } from '../editor/i18n.js';
import { paletteItems } from '../editor/core.js';
import { canvasFrame, requestCanvas } from '../editor/bridge-channel.js';
import type { EditorInstance } from '../editor/instance.ts';
import type { CanvasPerformance, CanvasRisk } from '../editor/canvas-performance.ts';
import { auditRunning, bindPageAudit } from './audit.js';
import type { EditorHostDeps } from './host.ts';
import type { EditorMeta } from '../editor/contracts.ts';

const publishing = new WeakSet<EditorInstance>();
const unavailable = () => wbText('wbPerfNoCheck', '画布尚未就绪，未完成性能检查。可稍后重新检查。');
const outdated = () => wbText('wbPerfStale', '画布已变化，请重新检查或再次点击发布。');

function message(risk: CanvasRisk): string {
    const value = risk.value;
    switch (risk.kind) {
        case 'overflow': return wbFormat(wbText('wbPerfOverflow', '内容超出画布宽度 {value} 像素。请检查组件宽度和左右间距。'), { value });
        case 'lazy': return wbText('wbPerfLazy', '首屏主图使用了懒加载，建议改为立即加载。');
        case 'size': return wbFormat(wbText('wbPerfSize', '首屏图片约 {value} KiB，建议压缩至 512 KiB 以内或改用响应式图片。'), { value });
        case 'pixels': return wbFormat(wbText('wbPerfPixels', '首屏图片原始宽度约 {value} 像素，远大于显示所需。建议提供小尺寸版本。'), { value });
        case 'shift': return wbText('wbPerfShift', '首屏图片未预留高度，加载时可能推动正文。请设置宽高或固定比例。');
        case 'script': return wbText('wbPerfScript', '同步脚本可能阻塞页面解析。请检查依赖后使用 defer 或 async。');
        case 'style': return wbText('wbPerfStyle', '首屏渲染需等待外部样式表。建议拆分并延后加载非首屏样式。');
        case 'total': return wbFormat(wbText('wbPerfTotal', '已知资源合计约 {value} KiB，超过 2 MiB。请精简图片、脚本和样式。'), { value });
    }
}

function validReport(value: unknown, rev: number): value is CanvasPerformance {
    if (!value || typeof value !== 'object') return false;
    const data = value as Partial<CanvasPerformance>;
    return data.revision === rev && typeof data.partial === 'boolean' &&
        typeof data.viewport === 'number' && Number.isSafeInteger(data.viewport) && data.viewport > 0 &&
        typeof data.images === 'number' && Number.isSafeInteger(data.images) && data.images >= 0 &&
        typeof data.bytes === 'number' && Number.isFinite(data.bytes) && data.bytes >= 0 &&
        Array.isArray(data.risks) && data.risks.length <= 40 && data.risks.every(risk =>
            risk && typeof risk.id === 'string' && typeof risk.name === 'string' &&
            risk.name.length <= 60 && Number.isFinite(risk.value) &&
            ['overflow', 'lazy', 'size', 'pixels', 'shift', 'script', 'style', 'total'].includes(risk.kind));
}

type CanvasEditor = EditorInstance & {
    _canvasBridgeAlive?: boolean;
    _bridgeDocRev?: number;
    _activePatchCount?: number;
    _pendingPatchIds?: Set<string> | null;
};

function ready(wb: CanvasEditor): boolean {
    const frame = canvasFrame();
    return !!frame && !frame.dataset.canvasLoading && !!wb._canvasBridgeAlive &&
        !wb._canvasTimer && !wb._canvasNeedsFull && !wb._activePatchCount &&
        !wb._pendingPatchIds?.size && !wb._gestureActive && !wb._geometryPendingPatch;
}

async function inspect(wb: CanvasEditor): Promise<CanvasPerformance | null> {
    const rev = wb._bridgeDocRev;
    if (!rev || !ready(wb)) return null;
    try {
        const result = await requestCanvas('performance', {}, 800);
        return ready(wb) && rev === wb._bridgeDocRev && validReport(result, rev) ? result : null;
    } catch {
        // 桥超时或画布切页时明确告知用户本次画布检查未完成。
        return null;
    }
}

function snapshot(wb: EditorInstance): () => boolean {
    const draft = JSON.stringify(wb.doc), device = wb.device, seq = wb._patchSeq, preview = wb.previewState;
    return () => device === wb.device && seq === wb._patchSeq && preview === wb.previewState && draft === JSON.stringify(wb.doc);
}

function summary(data: CanvasPerformance): string {
    const hints = wbFormat(wbText('wbPerfCount', '预览宽度 {width} 像素，检查了 {images} 张首屏图片，有 {count} 条提醒。'), {
        width: data.viewport, images: data.images, count: data.risks.length,
    });
    return data.partial ? hints + ' ' + wbText('wbPerfPartial', '部分资源信息不可读，结果仅供参考。') : hints;
}

export async function confirmPagePublish(wb: EditorInstance, run: () => Promise<boolean>): Promise<void> {
    if (publishing.has(wb) || auditRunning(wb) || wb.busy) return;
    publishing.add(wb);
    try {
        const current = snapshot(wb);
        const accepted = await new Promise<boolean>(resolve => {
            window.WBUI.confirm(wbText('wbPublishAsk', '将保存草稿并检查正式构建的页面。存在阻断问题时不会发布。确认继续？'), () => resolve(true), {
                title: wbText('wbPublishPage', '发布页面'),
                ok: wbText('wbSavePublish', '保存并发布'),
                onCancel: () => resolve(false),
            });
        });
        if (!accepted || wb._exitPending || auditRunning(wb)) return;
        if (!current()) { wb.setNotice(outdated()); return; }
        await run();
    } finally {
        publishing.delete(wb);
    }
}

// 与原结构诊断共享检查及重查入口，结果独立于服务端片段替换。
export function bindPerformancePanel(wb: EditorInstance, meta: EditorMeta, requestBuild: EditorHostDeps['request'], ask?: (question: string) => void): void {
    const syncAudit = bindPageAudit(wb, meta, requestBuild, ask);
    let syncCanvas: (() => void) | undefined;
    wb.syncDiagnostics = () => { syncAudit?.(); syncCanvas?.(); };
    const form = document.getElementById('wb-diagnostics-form');
    const status = document.getElementById('wb-perf-status');
    const list = document.getElementById('wb-perf-list');
    const item = document.querySelector<HTMLTemplateElement>('#wb-perf-item');
    if (!form || !status || !list || !item) return;
    let revision = 0;
    const panel = document.getElementById('wb-panel-diagnostics');
    // 已显示的结果也会过期。只在检查面板可见且存在结果时对照快照。
    function expire() {
        ++revision;
        syncCanvas = undefined;
        list?.replaceChildren();
        if (status) status.textContent = outdated();
    }
    canvasFrame()?.addEventListener('load', () => { if (syncCanvas) expire(); });
    form.addEventListener('submit', async () => {
        const request = ++revision, current = snapshot(wb);
        syncCanvas = () => {
            if (panel?.hidden) syncCanvas = undefined;
            else if (!current()) expire();
        };
        status.textContent = wbText('wbCommonLoading', '加载中…');
        list.replaceChildren();
        const data = await inspect(wb);
        if (request !== revision) return;
        if (!current()) { status.textContent = outdated(); return; }
        if (!data) { status.textContent = unavailable(); return; }
        const size = wbFormat(wbText('wbPerfKnown', '可读资源约 {size} KiB。'), { size: Math.ceil(data.bytes / 1024) });
        status.textContent = summary(data) + (data.bytes ? ' ' + size : '');
        for (const risk of data.risks) {
            const row = item.content.cloneNode(true) as DocumentFragment;
            const button = row.querySelector('button')!;
            const node = risk.id && wb.findNode(risk.id);
            if (node) {
                button.dataset.wbNode = node.id;
                const type = paletteItems.find(item => item.type === node.type)?.label;
                const name = node.name || [type, node.id].filter(Boolean).join(' · ');
                button.textContent = wbFormat(wbText('wbPerfJump', '定位到 {name}'), { name });
                button.addEventListener('click', () => {
                    if (current() && wb.findNode(node.id)) wb.select(node.id);
                    else expire();
                });
            } else button.remove();
            row.querySelector('.wb-diag-msg')!.textContent = [risk.name, message(risk)].filter(Boolean).join(' · ');
            list.append(row);
        }
    });
}
