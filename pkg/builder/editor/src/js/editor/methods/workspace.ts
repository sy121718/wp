import { cancelGeometry, refreshGeometry, installGeometry } from '../geometry-canvas.js';
import { meta, paletteItems } from '../core.js';
import { paletteUnavailableReason } from '../catalog.js';
import { layoutLabels } from '../grid-layout.js';
import { wbText } from '../i18n.js';
import { postToCanvas } from '../bridge-channel.js';
// 工作区交互只控制面板与画布状态，文档仍由既有节点方法维护。
import type { EditorInstance } from '../instance.ts';
import type { ComponentNode } from '../contracts.ts';

/** 画布状态上报的一条节点事实。 */
interface CanvasNodeState {
    id: string;
    name: string;
    type: string;
    hidden: boolean;
    locked: boolean;
    anchorId?: string;
    text?: string;
    bindingField?: string;
    bindingFallback?: string;
}

/**
 * 本模块的宽实现：实例接口里这几个方法声明得不带参数或收 string
 * （toggleNavigator() / setMobilePanel(open) / setPreviewMode(mode)），
 * 而调用方实际传布尔值 —— 运行时按真值使用，这里按实际参数声明。
 */
interface WorkspaceOverrides {
    initWorkspace(): void;
    setMobilePanel(open: boolean): void;
    toggleNavigator(open: boolean): void;
    setPreviewMode(preview: boolean): void;
    syncCanvasState(): void;
}

/** 方法体里的 this：实例 + 本模块的宽签名。 */
type WorkspaceThis = Omit<EditorInstance, keyof WorkspaceOverrides> & WorkspaceOverrides;

export const workspaceMethods = {
    initWorkspace() {
        var self = this;
        document.querySelectorAll<HTMLElement>('[data-wb-icon]').forEach(function (el) {
            // 模板已服务端内联 SVG 时不再为它触发整包图标库下载。
            if (el.querySelector('svg')) { return; }
            function drawIcon() {
                if (!el.isConnected || !window.WPIcons) { return; }
                el.innerHTML = window.WPIcons.svg(el.dataset.wbIcon as string);
            }
            if (window.WPIcons) { drawIcon(); }
            else if (window.WBUI && window.WBUI.ensureIcons) {
                // 编辑器侧只把 ensureIcons 声明为索引签名成员，这里按运行时形状断言。
                (window.WBUI.ensureIcons as () => Promise<unknown>)().then(drawIcon, function () { /* 失败保留文本占位 */ });
            }
        });
        document.querySelectorAll<HTMLElement>('[data-wb-view]').forEach(function (button) {
            button.addEventListener('click', function () { self.showPanel(button.dataset.wbView as string); });
        });
        // 空画布只展示目录中当前上下文可插入的组件，默认值、校验及撤销均沿用组件库。
        document.querySelectorAll<HTMLButtonElement>('[data-wb-quick-type]').forEach(button => {
            const item = paletteItems.find(entry => entry.type === button.dataset.wbQuickType);
            if (!item || paletteUnavailableReason(item, meta)) return;
            button.querySelector('span')!.textContent = item.label;
            button.hidden = false;
            button.addEventListener('click', event => {
                if (self.doc.root.length || self.busy || self.immersive) return;
                self.insertComponent(item);
                if (!event.detail && self.selectedId) document.querySelector<HTMLElement>('.wb-tabs [aria-selected=true]')?.focus();
            });
        });
        // 工作区骨架元素由布局模板保证存在；这里沿用直接取元素的写法，
        // 静态类型用非空断言对齐运行时前提（缺元素时同样会抛出）。
        document.getElementById('wb-library-close')!.addEventListener('click', function () {
            if (window.matchMedia('(max-width: 760px)').matches) {
                self.setMobilePanel(false);
                (document.querySelector('.wb-mobile-library') as HTMLElement).focus({preventScroll:true});
            } else self.setPreviewMode(true);
        });
        document.getElementById('wb-sidebar-restore')!.addEventListener('click', function () { self.setPreviewMode(false); });
        document.getElementById('wb-navigator-toggle')!.addEventListener('click', function () { self.toggleNavigator(!self.navigatorOpen); });
        document.getElementById('wb-navigator-close')!.addEventListener('click', function () { self.toggleNavigator(false); });
        var navigator = document.getElementById('wb-navigator')!;
        var fold = document.getElementById('wb-navigator-collapse')!;
        fold.addEventListener('click', function () {
            var folded = navigator.classList.toggle('is-folded');
            fold.textContent = folded ? '+' : '−';
            fold.setAttribute('aria-label', folded ? wbText('wbExpandTree', '展开结构树') : wbText('wbFoldTree', '折叠结构树'));
        });
        // 标题栏可拖动；按钮及搜索不参与拖动，触控也使用相同路径。
        var head = navigator.querySelector('.wb-navigator-head') as HTMLElement;
        head.addEventListener('pointerdown', function (event) {
            if ((event.target as Element).closest('button') || event.button !== 0) return;
            var rect = navigator.getBoundingClientRect();
            var parent = navigator.parentElement!.getBoundingClientRect();
            var start = { x: event.clientX, y: event.clientY, left: rect.left - parent.left, top: rect.top - parent.top };
            head.setPointerCapture(event.pointerId);
            head.onpointermove = function (move) {
                navigator.style.left = Math.max(0, Math.min(parent.width - rect.width, start.left + move.clientX - start.x)) + 'px';
                navigator.style.top = Math.max(0, Math.min(parent.height - 44, start.top + move.clientY - start.y)) + 'px';
                navigator.style.right = 'auto';
            };
            head.onpointerup = head.onpointercancel = function () { head.onpointermove = null; };
        });
    },
    setMobilePanel(open: boolean) {
        if (!window.matchMedia('(max-width: 760px)').matches) return;
        document.getElementById('wb-main')!.classList.toggle('is-panel-open', open);
        document.querySelector('.wb-mobile-library')!.setAttribute('aria-expanded', String(open));
        if (open) this.toggleNavigator(false);
    },
    toggleNavigator(open: boolean) {
        if (open) this.setMobilePanel(false);
        this.navigatorOpen = open;
        document.getElementById('wb-navigator')!.classList.toggle('is-hidden', !open);
        document.getElementById('wb-navigator-toggle')!.setAttribute('aria-pressed', String(open));
    },
    setPreviewMode(preview: boolean) {
 cancelGeometry(this);
        this.immersive = preview;
 refreshGeometry(this);
        document.getElementById('wb-main')!.classList.toggle('is-immersive', preview);
        document.getElementById('wb-sidebar-restore')!.hidden = !preview;
        this.syncCanvasState();
    },
    syncCanvasState() {
        // 画布是 sandbox 不透明源 iframe：父页不能读它的文档，状态统一走消息。
        var nodes: CanvasNodeState[] = [];
        // 顶层调用 collect(this.doc.root) 不传 hidden/locked，缺省按假值处理。
        function collect(list: ComponentNode[] | null | undefined, hidden?: boolean, locked?: boolean) {
            (list || []).forEach(function (node) {
                var hide = hidden || !!node.hidden;
                var lock = locked || !!node.locked;
                var entry: CanvasNodeState = { id: node.id, name: node.name || node.type.replace('core.', ''), type: node.type, hidden: hide, locked: lock };
                if (node.type === 'core.heading') {
                    var p = (node.props || {}) as Record<string, any>;
                    if (p.anchorId) entry.anchorId = String(p.anchorId);
                    if (p.text != null) entry.text = String(p.text);
                    if (p.binding && p.binding.field) {
                        entry.bindingField = String(p.binding.field);
                        if (p.binding.fallback != null) entry.bindingFallback = String(p.binding.fallback);
                    }
                }
                nodes.push(entry);
                collect(node.children, hide, lock);
            });
        }
        collect(this.doc.root);
        var box = this as unknown as { _bridgeDocRev?: number };
        box._bridgeDocRev = (box._bridgeDocRev || 0) + 1;
        postToCanvas('wb-editor-state', {
            nodes: nodes,
            layoutLabels: layoutLabels(),
            canPasteStyle: !!this.styleClipboard,
            selectedId: this.selectedId,
            selectedIds: this.selectedIds || [],
            preview: this.immersive,
            immersive: this.immersive,
            busy: !!this.busy,
            device: this.device,
            doc: this.doc,
            docRev: box._bridgeDocRev
        });
    }
} as Pick<EditorInstance, never> & WorkspaceOverrides & ThisType<WorkspaceThis>;
