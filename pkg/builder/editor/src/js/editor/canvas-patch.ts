import { canvasFrame, postToCanvas } from './bridge-channel.js';
import { getHost } from './core.js';
import { beginNodePatch, finishNodePatch } from './geometry-epoch.js';
import type { EditorInstance } from './instance.ts';

interface NodeStyle { id: string; css: string }
type Patch = { styles: NodeStyle[]; fullStyles?: boolean } & (
    { removed: true } | { html: string; css: string | null }
);

// 旧整页响应仍可给当前节点提供片段，但不能回滚随后请求的其他节点样式。
function fromPage(html: string, id: string, latest: boolean): Patch {
    const doc = new DOMParser().parseFromString(html, 'text/html');
    const styles: NodeStyle[] = [];
    for (const el of doc.querySelectorAll('style[data-node-style]')) {
        const key = el.getAttribute('data-node-style');
        if (key && (latest || key === id)) styles.push({ id: key, css: el.textContent || '' });
    }
    const node = doc.getElementsByClassName('sky-c-' + id)[0];
    if (!node) return { removed: true, styles };
    const css = styles.find(style => style.id === id)?.css ??
        (latest ? doc.querySelector('style:not([data-node-style])')?.textContent ?? null : null);
    return { html: node.outerHTML, css, styles, fullStyles: latest };
}

export async function patchCanvasNode(self: EditorInstance, id: string): Promise<void> {
    const frame = canvasFrame();
    const reload = () => {
        self._canvasNeedsFull = true;
        self.refreshCanvas();
    };
    // 列表会按数据重复渲染子树，不能把第一张卡片的结果写到全部实例。
    if (!id || !frame?.contentWindow || self._canvasBridgeAlive === false ||
        (self._geometryPendingPatch && !self._canvasPatches?.size)) {
        reload();
        return;
    }
    for (let parent = self.findParent(id); parent; parent = self.findParent(parent.id)) {
        if (['core.productList', 'core.articleList', 'core.collectionLoop'].includes(parent.type)) {
            reload();
            return;
        }
    }

    const doc = self.doc, device = self.device;
    const epoch = beginNodePatch(self, id);
    const current = () => self._canvasPatches?.get(id) === epoch && self.doc === doc &&
        self.device === device && frame === canvasFrame() && self._canvasBridgeAlive !== false;
    let nodeError: unknown;
    try {
        let patch: Patch | undefined;
        const host = getHost();
        if (host.fetchNodePreview) {
            try {
                const piece = await host.fetchNodePreview(self, id);
                if (piece?.html) patch = { ...piece, styles: [{ id, css: piece.css }] };
            } catch (error) {
                nodeError = error;
                // 节点编译失败仍可从整页编译提取片段，失效请求不再发起回退。
            }
        }
        if (!current()) return;
        if (!patch) {
            const html = await self.fetchCanvasHTML();
            if (!current()) return;
            patch = fromPage(html, id, self._patchSeq === epoch);
        }
        const payload: Record<string, unknown> = { ...patch, id, revision: epoch };
        if (self._canvasPatches?.size === 1) payload.model = doc;
        if (!postToCanvas('wb-patch', payload)) reload();
    } catch (error) {
        if (current()) {
            console.error('[workbench] 画布补丁失败，重新提交预览', { id, epoch, nodeError, error });
            reload();
        }
    } finally {
        finishNodePatch(self, id, epoch);
    }
}
