import { copySelection, pasteSelection, duplicateSelection } from '../selection-edit.js';
import { cancelGeometry, refreshGeometry, installGeometry } from '../geometry-canvas.js';
import { commitGeometryEdit, submitGeometryCommit } from '../geometry-inspector.js';
import { postToCanvas, requestCanvas, waitCanvasNode } from '../bridge-channel.js';
// editor/methods/canvas.js — 画布直改 / 画布联动 / 剪贴板（docs/09 §3 拆分）。
// 方法以 `this` 互调，由 index.js 用 Object.assign 合并为同一个 workbench 实例。
import { showPanelMessage, meta, getHost, getCSRFToken, csrfHeaders, controlLabel, optionLabel, clone, paletteItems, buildInsertNode } from '../core.js';
import { arrangeSelection, changeColumn, dropBeside, splitContainer } from '../layout-edit.js';
import { applyStyle, captureStyle } from '../style-clipboard.js';
import { locate } from '../geometry-transaction.js';
import { playMotion } from './controls/motion-player.js';
import { editCardTemplate } from './controls/card-template.js';
import { MAX_NEST_DEPTH } from '../geometry.js';
import { batchAlignSelection, batchDistributeSelection, batchToggleSelectionHidden, batchToggleSelectionLocked, groupSelection } from '../geometry-batch.js';
import { previewRequestURL } from '../preview.js';
import { wbText, wbFormat } from '../i18n.js';
import type { WorkflowRule } from '../contracts.generated.d.ts';
import type { LocalPreset } from '../contracts.ts';
import { paletteUnavailableReason } from '../catalog.js';

import { libraryCategories, categoryOf, elementAppearance, initialInspectorTabOf } from '../experience.js';
import { applyCanvasField as applyFieldWrite } from '../canvas-field.js';
import { applyNestedContainerDefaults } from './controls/sticky-guard.js';
import { unbindBoundProp } from './controls/base.js';

export { applyNestedContainerDefaults };

import type { PaletteItem } from '../catalog.ts';
import type { LibraryCategory } from '../experience.ts';
import type { EditorInstance, DropPlacement, BatchAlign } from '../instance.ts';
import type { BlockSummary, BusinessPreset, ComponentNode, EditorPreset } from '../contracts.ts';

/** 可插入条目：组件库条目与全局引用条目共用。 */
interface CanvasInsertItem {
    type: string;
    label?: string;
    hint?: string;
    props: Record<string, unknown>;
}

/** 插入目标：接口里声明为 string | null，运行时实际是 { id, placement }。 */
interface PendingInsertTarget {
    id: string;
    placement: DropPlacement;
}

// paletteIconSvg 组件库调色板图标：服务端内联的 sprite（#wb-icon-sprite）优先，
// 其次用已加载的图标库；两者都没有时留空，不在首屏为装饰图标拉取整包 icons.js。
function paletteIconSvg(name: string): string {
    if (window.WPIcons && typeof window.WPIcons.svg === 'function') {
        var fromLib = window.WPIcons.svg(name);
        if (fromLib) { return fromLib; }
    }
    var node = document.querySelector<HTMLElement>('#wb-icon-sprite [data-wb-icon-sprite="' + name + '"]');
    return node ? node.innerHTML : '';
}

/** 节点位置的运行态形状：比实例接口多带 node / siblings（插入与粘贴要用）。 */
interface CanvasLocated {
    node: ComponentNode;
    parent: ComponentNode | null;
    parentId: string;
    siblings: ComponentNode[];
    index: number;
}

/** 样式剪贴板：节点类型 + props 快照。 */
interface CanvasStyleClipboard {
    type: string;
    props: Record<string, unknown>;
}

/** 画布 iframe 文档：一次性拖放绑定的标记挂在文档对象上。 */
type CanvasFrameDocument = Document & { __wbDropBound?: boolean };

/** 宿主端口：本模块用到的那些操作（比 EditorHost 的索引签名更窄）。 */
interface CanvasHost {
    submitPreview(wb: EditorInstance, frame: HTMLIFrameElement): void;
    fetchPreview(wb: EditorInstance): Promise<string>;
    fetchNodePreview?: (wb: EditorInstance, nodeId: string) => Promise<{ html: string; css: string }>;
    presets?: () => BusinessPreset[] | null | undefined;
    openBusinessPreset(wb: EditorInstance, preset: BusinessPreset): void;
    cloneBlock(block: BlockSummary): unknown;
}

/**
 * 本模块对实例方法的宽实现：实例接口里的签名更窄（剪贴板形状、位置返回值等），
 * 这里按运行态声明，构造成员后再与实例接口对上。必须列全本模块的每个方法。
 */
type CanvasOverrides = Pick<EditorInstance,
    'textFieldOf' | 'bumpCanvasRevision' | 'latestCanvasRevision' | 'applyCanvasField'
    | 'handleCanvasCtx' | 'presetList' | 'presetIdentity' | 'openBusinessPreset'
    | 'cloneBlock' | 'renderPalette' | 'renderPaletteComponents' | 'renderPaletteBlocks'
    | 'slotRoleOf' | 'insertBlockClone' | 'makeIdAllocator' | 'insertPreset'
    | 'refreshCanvas' | 'flushCanvas' | 'submitCanvas' | 'fetchCanvasHTML'
    | 'patchCanvas' | 'bindCanvasDrop' | 'highlightInCanvas' | 'scrollCanvasToNode'
    | 'replayCanvasMotion' | 'newId' | 'deepCopyStripMeta' | 'copyNode'
    | 'cutNode' | 'pasteInto' | 'pasteAfter' | 'copyStyle'
    | 'pasteStyle' | 'duplicate' | 'deleteSelected' | 'batchAlignSelection'
    | 'batchDistributeSelection' | 'batchToggleSelectionHidden' | 'batchToggleSelectionLocked' | 'groupSelection'
    | 'applyBridgeEditorOp' | 'applyBridgeGeometryCommit' | 'applyBridgeBatchOp'
> & {
    globalRefItem(b: BlockSummary): CanvasInsertItem;
    resolveDropItem(type: string, dataTransfer: DataTransfer | null): CanvasInsertItem | undefined;
    insertComponent(item: CanvasInsertItem, targetID?: string | null, placement?: DropPlacement | 'left' | 'right'): void;
    prepareInsertedNodes(nodes: ComponentNode[]): void;
};

/** 本模块调用的节点/选择方法：按运行态放宽（接受 null、结构化对齐动作）。 */
interface CanvasNodeHelpers {
    findLocation(id: string): CanvasLocated | null;
    isInsideTarget(node: ComponentNode | null | undefined): boolean;
    maxDepth(node: ComponentNode | null | undefined): number;
    syncAlignFromChildren(parent: ComponentNode, action: { op: string; index: number; to?: number }): boolean;
}

/** 方法体里的 this：实例 + 本模块宽签名 + 运行态字段。 */
type CanvasThis = Omit<EditorInstance, keyof CanvasOverrides | keyof CanvasNodeHelpers | 'pendingInsertTarget' | 'styleClipboard' | '_canvasTimer'> & CanvasOverrides & CanvasNodeHelpers & {
    pendingInsertTarget: PendingInsertTarget | null;
    styleClipboard: CanvasStyleClipboard | null;
    _canvasTimer: ReturnType<typeof setTimeout> | null | undefined;
    _pendingPatchIds?: Set<string> | null;
    _canvasNeedsFull?: boolean;
    _canvasScroll?: { x: number; y: number } | null;
    _restoringCanvasScroll?: boolean;
    _pendingScrollNodeId?: string;
    insertPlacement: 'root' | 'inside' | 'before' | 'after';
};

// nodeStyleCSS 取该节点自己的样式块（预览产物里的 <style data-node-style="<id>">）。
// 找不到时回退 null：桥接会保留现有样式，而不是把节点样式清空。
function nodeStyleCSS(doc: Document, nodeId: string): string | null {
    var el = doc.querySelector('style[data-node-style="' + nodeId + '"]');
    return el ? el.textContent : null;
}

// 本地预设包含整套节点树，仅在组合区块、全部或搜索入口读取。
let starterPresets: LocalPreset[] | undefined;
let pendingPresets: Promise<void> | undefined;
function loadPresets(): Promise<void> {
    if (!pendingPresets) {
        const url = window.WBUI.assetURL('/static/js/editor/starter-presets.js');
        pendingPresets = import(url).then((module: typeof import('../starter-presets.js')) => {
            starterPresets = module.starterPresets;
        }).finally(() => { pendingPresets = undefined; });
    }
    return pendingPresets;
}

function canvasHost(): CanvasHost {
    return getHost() as unknown as CanvasHost;
}

// 点击与拖入共用成功路径。首个可见组件立即预览，后续连续插入仍合并刷新。
function finishInsertion(self: CanvasThis, node: ComponentNode, first: boolean): void {
    self.selectedSlot = null;
    self.pendingInsertTarget = null;
    self.feedback?.clear('insert');
    self.selectedId = node.id;
    self.selectedIds = [node.id];
    self._pendingScrollNodeId = node.id;
    self.tab = initialInspectorTabOf(node.type);
    self.renderTree();
    self.showEdit();
    if (first) self.flushCanvas();
    else self.refreshCanvas();
    self.renderUI();
}

/** flushCanvasChanges 把历史提交记录的脏节点走局部回写；结构性变化或不可定位时整页重载。 */
function flushCanvasChanges(self: EditorInstance): void {
    // 先落定尚未提交的编辑快照，局部回写才能知道哪些节点是脏的。
    if (self.commitPendingHistory) self.commitPendingHistory();
    var box = self as unknown as { _pendingPatchIds?: Set<string> | null; _canvasNeedsFull?: boolean };
    var ids = box._pendingPatchIds ? Array.from(box._pendingPatchIds) : [];
    box._pendingPatchIds = null;
    var needsFull = !!box._canvasNeedsFull;
    box._canvasNeedsFull = false;
    var frame = document.getElementById('wb-canvas') as HTMLIFrameElement | null;
    if (!needsFull && ids.length && frame && frame.contentWindow) {
        ids.forEach(function (id) { self.patchCanvas(id); });
        return;
    }
    self.submitCanvas();
}

export const canvasMethods = {
            // ---------------- 画布直改支持 ----------------
            // textFieldOf 组件类型 → 就地编辑的文本 prop 键（双击编辑回写目标）。
            textFieldOf(type: string): string | null {
                var map: Record<string, string> = {
                    'core.heading': 'text', 'core.text': 'text', 'core.button': 'text',
                    'core.card': 'title', 'core.quote': 'text', 'core.badge': 'text',
                    'core.infobox': 'title', 'core.counter': 'suffix', 'core.progress': 'label'
                };
                return map[type] || null;
            },
            // applyCanvasField 画布就地编辑的字段回写（caption / header:i / cell:r:c）。
            // 返回是否真的改了文档：清空表头、越界下标都按「没有改动」处理 —— 表头空值
            // 会被组件校验拒绝，画布不能先放行再让整页编译失败。
            applyCanvasField(id: string, field: string, value: string): boolean {
                var node = this.findNode(id);
                if (!node) return false;
                var candidate = clone(node);
                var result = applyFieldWrite(candidate, field, value);
                if (!result.ok || JSON.stringify(candidate.props) === JSON.stringify(node.props)) return false;
                // 先保留旧文档，再提交已校验的候选属性，首次撤销才能恢复原值。
                this.snapshot();
                node.props = candidate.props;
                var canvasBindKey = field.indexOf('header:') === 0 ? 'headers' : (field.indexOf('cell:') === 0 ? 'rows' : field.split(':')[0]);
                unbindBoundProp(node, canvasBindKey);
                this.saveState = 'dirty';
                this.backupDoc();
                this.invalidateInspector();
                this.showEditPanel();
                this.renderTree(); this.refreshCanvas(); this.renderUI();
                return true;
            },
            // handleCanvasCtx 画布右键/快捷条操作分发（复用既有方法）。
            handleCanvasCtx(id: string, op: string, value: string): void {
                const editor = this as unknown as EditorInstance;
                if (op === 'arrange-selection') { arrangeSelection(editor, value); return; }
                if (op === 'split') { splitContainer(editor,id,value); return; }
                if (op === 'column-left' || op === 'column-right' || op === 'merge-column') { changeColumn(editor,id,op); return; }
                if (op === 'edit-card') { editCardTemplate(editor,id); return; }
                if (op === 'paste-style' && this.selectedIds.includes(id)) { this.pasteStyle(); return; }
                if (!this.selectedIds?.includes(id) || !['copy','cut','duplicate','move-up','move-down','delete'].includes(op)) {
                    this.selectedId = id;
                    this.selectedIds = [id];
                }
                switch (op) {
                    case 'copy': this.copyNode(); break;
                    case 'duplicate': this.duplicate(); break;
                    case 'cut': this.cutNode(); break;
                    case 'paste-inside': this.pasteInto(id); break;
                    case 'copy-motion': this.copyStyle('motion'); break;
                    case 'copy-style': this.copyStyle('style'); break;
                    case 'paste-style': this.pasteStyle(); break;
                    case 'style':
                    case 'motion':
                    case 'layout':
                        this.tab = op;
                        this.select(id, { scroll: false });
                        break;
                    case 'sort-visual': {
                        var sortLocation = this.findLocation(id);
                        if (!sortLocation) break;
                        if (sortLocation.parent && sortLocation.parent.type !== 'core.container') {
                            this.feedback?.fail('layout', wbText('wbDelNote', '结构型容器的顺序请用排序模式拖动调整。'));
                            break;
                        }
                        var sortSiblings = sortLocation.siblings;
                        var sortIds = sortSiblings.map(function (node) { return node.id; });
                        var self = this;
                        requestCanvas<string[]>('visual-order', { ids: sortIds }).then(function (ordered) {
                            if (!Array.isArray(ordered) || ordered.length !== sortSiblings.length) return;
                            var byId: Record<string, ComponentNode> = {};
                            sortSiblings.forEach(function (node) { byId[node.id] = node; });
                            var sortItems = ordered.map(function (nid) { return byId[nid]; }).filter(function (n) { return !!n; });
                            if (sortItems.length !== sortSiblings.length) return;
                            var sortChanged = sortItems.some(function (node, index) { return node !== sortSiblings[index]; });
                            if (!sortChanged) {
                                self.setNotice(wbText('wbSys149', '当前已经是视觉顺序，无需整理。'));
                                return;
                            }
                            self.snapshot();
                            sortSiblings.splice(0, sortSiblings.length, ...sortItems);
                            self.saveState = 'dirty';
                            self.renderTree();
                            self.refreshCanvas();
                            self.renderUI();
                            self.feedback?.clear('layout');
                            self.setNotice(wbFormat(wbText('wbSys150', '已按当前端视觉顺序整理 {count} 个组件，可撤销。'), { count: sortItems.length }));
                        }).catch(function () { /* 画布未就绪 / 已重载：放弃本次排序 */ });
                        break;
                    }
                    case 'wrap-container': {
                        var wrapLocation = this.findLocation(id);
                        if (!wrapLocation) break;
                        if (wrapLocation.parent && wrapLocation.parent.type !== 'core.container') {
                            this.feedback?.fail('layout', wbText('wbSys151', '结构型容器内不能再包裹；请用排序模式调整。'));
                            break;
                        }
                        var wrapSource = wrapLocation.node;
                        if (wrapSource.locked) { this.feedback?.reject('locked'); break; }
                        var wrapContainer = buildInsertNode({
                            type: 'core.container',
                            label: wbText('wbSys012', '容器'),
                            hint: '',
                            requiredEntityTypes: [],
                            props: {},
                        }, this.makeIdAllocator());
                        if (!wrapContainer) break;
                        this.snapshot();
                        var sourceAdvanced = wrapSource.props && wrapSource.props.advanced;
                        if (sourceAdvanced && typeof sourceAdvanced === 'object') {
                            wrapContainer.props = wrapContainer.props || {};
                            wrapContainer.props.advanced = clone(sourceAdvanced as Record<string, unknown>);
                            var sourceMaps = sourceAdvanced as Record<string, unknown>;
                            var wrapDevice = this.device;
                            ['position', 'offsetXDir', 'offsetX', 'offsetYDir', 'offsetY'].forEach(function (key) {
                                var value = sourceMaps[key];
                                if (typeof value === 'string') {
                                    if (value) sourceMaps[key] = '';
                                } else if (value && typeof value === 'object') {
                                    var map = value as Record<string, string>;
                                    if (map[wrapDevice] !== undefined) map[wrapDevice] = '';
                                }
                            });
                        }
                        wrapContainer.children = [wrapSource];
                        wrapLocation.siblings.splice(wrapLocation.index, 1, wrapContainer);
                        this.selectedId = wrapContainer.id;
                        this.selectedIds = [wrapContainer.id];
                        this.saveState = 'dirty';
                        this.renderTree();
                        this.syncInspector();
                        this.refreshCanvas();
                        this.renderUI();
                        this.feedback?.clear('layout');
                        this.setNotice(wbText('wbSys152', '已包裹为容器；可以把其他组件拖进容器内部。'));
                        break;
                    }
                    case 'select-parent':
                        var parent = this.findParent(id);
                        if (parent) this.select(parent.id);
                        break;
                    case 'select-inside':
                        var inside = this.findNode(id);
                        var child = inside && (inside.children || []).filter(function (c) { return !c.locked; })[0];
                        if (child) this.select(child.id);
                        break;
                    case 'reset-geometry':
                    case 'geometry-mode':
                    case 'geometry-unit':
                    case 'geometry-ratio':
                    case 'fit-full-width':
                    case 'align-left':
                    case 'align-center':
                    case 'align-right':
                        // 几何控制器在沙箱画布桥内运行：命令经消息转发，由桥侧派发 CustomEvent。
                        postToCanvas('wb-geometry-command', { op: op, id: id, value: value });
                        break;
                    case 'delete': this.deleteSelected(); break;
                    case 'move-up': this.moveNodeOrder(id, -1); break;
                    case 'move-down': this.moveNodeOrder(id, 1); break;
                    case 'entrance':
                        // 入场动画快捷项：全组件统一写 props.advanced.interaction.entrance。
                        var n = this.findNode(id);
                        if (n) {
                            this.snapshot();
                            n.props = n.props || {};
                            var owner = (n.props.advanced = n.props.advanced || {}) as Record<string, unknown>;
                            owner.interaction = owner.interaction || {};
                            // 切换：同值再点取消。
                            var interaction = owner.interaction as Record<string, unknown>;
                            interaction.entrance = interaction.entrance === value ? '' : value;
                            this.saveState = 'dirty';
                            this.renderTree(); this.refreshCanvas(); this.renderUI();
                        }
                        break;
                    case 'hover':
                        var n2 = this.findNode(id);
                        if (n2) {
                            this.snapshot();
                            n2.props = n2.props || {};
                            var owner2 = (n2.props.advanced = n2.props.advanced || {}) as Record<string, unknown>;
                            owner2.interaction = owner2.interaction || {};
                            var interaction2 = owner2.interaction as Record<string, unknown>;
                            interaction2.hoverEffect = interaction2.hoverEffect === value ? '' : value;
                            this.saveState = 'dirty';
                            this.renderTree(); this.refreshCanvas(); this.renderUI();
                        }
                        break;
                }
            },
            // 起始模板直接插入 AST，业务预设由宿主按来源创建或引用。
            presetList(): EditorPreset[] { return [...(starterPresets || []), ...(canvasHost().presets?.() || [])]; },
            presetIdentity(preset: EditorPreset): string {
                return 'presetKey' in preset ? 'business:' + preset.presetKey + '@' + preset.presetVersion : (preset.id || '');
            },
            openBusinessPreset(preset: BusinessPreset): void { canvasHost().openBusinessPreset(this as unknown as EditorInstance, preset); },
            cloneBlock(block: BlockSummary): Promise<unknown> { return Promise.resolve(canvasHost().cloneBlock(block)); },
            renderPalette(): void {
                const blocks = document.getElementById('wb-palette-blocks');
                const categories = document.getElementById('wb-library-categories');
                const showBlocks = !!blocks && !blocks.hidden;
                if (categories) categories.hidden = showBlocks;
                if (showBlocks) this.renderPaletteBlocks();
                else this.renderPaletteComponents();
            },
            // 组件页签：按类型手风琴分组（布局/文本/媒体/元素/区块），点击标题展开收起。
            renderPaletteComponents(): void {
                var root = document.getElementById('wb-palette');
                if (!root) return;
                var paletteRoot = root;
                paletteRoot.innerHTML = '';
                var self = this;
                var categories = document.getElementById('wb-library-categories');
                if (categories) {
                    categories.replaceChildren();
                    libraryCategories.filter(function (category) {
                        return category.key !== 'plugins' || paletteItems.some(function (item) { return categoryOf(item.type) === 'plugins'; });
                    }).forEach(function (category) {
                        var button = document.createElement('button');
                        button.type = 'button';
                        button.textContent = category.title;
                        button.className = self.libraryCategory === category.key ? 'is-active' : '';
                        button.setAttribute('aria-pressed', String(self.libraryCategory === category.key));
                        button.addEventListener('click', function () { self.libraryCategory = category.key; self.renderPaletteComponents(); });
                        categories!.appendChild(button);
                    });
                }
                var f = (this.libraryFilter || '').toLowerCase();
                function match(text: string): boolean { return !f || text.toLowerCase().indexOf(f) >= 0; }
                function makeGroup(title: string, key: string, fill: () => HTMLElement[]): void {
                    var hits = fill();
                    if (!hits.length) return;
                    var open = !!f || self.paletteOpen[key] !== false;
                    var head = document.createElement('button');
                    head.type = 'button';
                    head.className = 'wb-palette-group' + (open ? ' is-open' : '');
                    head.innerHTML = '<span class="wb-palette-caret"></span>';
                    head.setAttribute('aria-expanded', String(open));
                    head.appendChild(document.createTextNode(title));
                    var body = document.createElement('div');
                    body.className = 'wb-palette-group-body' + (key === 'basic' ? ' wb-palette-icons' : '');
                    if (!open) body.style.display = 'none';
                    head.addEventListener('click', function () {
                        self.paletteOpen[key] = body.style.display === 'none';
                        head.classList.toggle('is-open', self.paletteOpen[key]);
                        head.setAttribute('aria-expanded', String(self.paletteOpen[key]));
                        body.style.display = self.paletteOpen[key] ? '' : 'none';
                    });
                    hits.forEach(function (el) { body.appendChild(el); });
                    paletteRoot.appendChild(head);
                    paletteRoot.appendChild(body);
                }
                function makeItem(item: PaletteItem): HTMLElement {
                    var button = document.createElement('button');
                    button.type = 'button';
                    button.className = 'wb-palette-item';
                    button.draggable = true;
                    button.dataset.type = item.type;
                    var unavailable = paletteUnavailableReason(item, meta);
                    if (unavailable) {
                        button.draggable = false;
                        button.setAttribute('aria-disabled', 'true');
                        button.title = unavailable;
                    }
                    var appearance = elementAppearance(item.type);
                    var compact = categoryOf(item.type) === 'basic';
                    button.innerHTML = '<span class="wb-palette-icon" aria-hidden="true"></span>';
                    var paletteIcon = button.querySelector('.wb-palette-icon') as HTMLElement;
                    var paletteSvg = paletteIconSvg(appearance[0]);
                    if (paletteSvg) {
                        paletteIcon.innerHTML = paletteSvg;
                    } else if (!window.WPIcons && window.WBUI && window.WBUI.ensureIcons) {
                        // 服务端 sprite 未覆盖的图标名：用户指向该项时才加载整包。
                        var loadPaletteIcon = function () {
                            button.removeEventListener('pointerenter', loadPaletteIcon);
                            button.removeEventListener('focus', loadPaletteIcon);
                            window.WBUI!.ensureIcons!().then(function () {
                                if (!button.isConnected || !paletteIcon.isConnected) { return; }
                                paletteIcon.innerHTML = window.WPIcons ? window.WPIcons.svg(appearance[0]) : '';
                            }, function () { /* 图标库不可用时保留空占位 */ });
                        };
                        button.addEventListener('pointerenter', loadPaletteIcon);
                        button.addEventListener('focus', loadPaletteIcon);
                    }
                    var host: HTMLElement = button;
                    var name = document.createElement('strong');
                    name.textContent = item.label;
                    if (compact) {
                        button.classList.add('wb-palette-icon-button');
                        button.setAttribute('aria-label', wbFormat(wbText('wbSys153', '{label}（{type}）'), { label: item.label, type: appearance[1] }));
                        button.title = unavailable || (item.hint ? item.label + ' — ' + item.hint : item.label);
                        var shortLabel = document.createElement('span');
                        shortLabel.className = 'wb-palette-label';
                        shortLabel.textContent = item.label;
                        button.appendChild(shortLabel);
                    } else {
                        button.appendChild(name);
                        button.title = unavailable || item.hint;
                    }
                    button.addEventListener('click', function () {
                        if (unavailable) { self.feedback?.fail('insert', unavailable); return; }
                        var pending = self.pendingInsertTarget;
                        if (pending && self.findNode(pending.id)) {
                            self.insertComponent(item, pending.id, pending.placement);
                            self.pendingInsertTarget = null;
                        } else {
                            self.insertComponent(item);
                        }
                    });
                    button.addEventListener('dragstart', function (event: DragEvent) {
                        if (unavailable) { event.preventDefault(); return; }
                        event.dataTransfer!.effectAllowed = 'copy';
                        event.dataTransfer!.setData('application/x-wb-component', item.type);
                    });
                    return host;
                }
                // 区块预设项：整段 AST 片段（对比 makeItem 的单组件 type+props）。
                function makePresetItem(p: EditorPreset): HTMLElement {
                    var button = document.createElement('button');
                    button.type = 'button';
                    button.className = 'wb-palette-item wb-preset-item';
                    // 业务预设需要宿主创建/选择后插入；普通预设直接拖放。
                    const business = 'presetKey' in p;
                    button.draggable = !business;
                    var label = p.label || (!business && p.id) || '';
                    // 有缩略图显示图，无则仅文字（label 恒显示）。
                    if (!business && p.thumbnail) {
                        var img = document.createElement('img');
                        img.className = 'wb-preset-thumb';
                        img.src = p.thumbnail;
                        img.alt = label;
                        // 内联尺寸约束（不改 CSS 文件）：缩略图固定高度封面，文字紧随其后。
                        img.style.cssText = 'width:100%;height:52px;object-fit:cover;border-radius:4px;margin-bottom:6px;display:block;background:#f1f5f9;';
                        // 缩略图路径失效（如包内相对路径无静态服务）→ 移除退化为纯文字。
                        img.addEventListener('error', function () { img.remove(); });
                        button.appendChild(img);
                    }
                    var strong = document.createElement('strong');
                    strong.textContent = label;
                    button.appendChild(strong);
                    var span = document.createElement('span');
                    span.textContent = business ? wbText('wbSys154', '业务预设 · 创建后可复用') : (p.category || wbText('wbSys155', '区块预设'));
                    button.appendChild(span);
                    button.addEventListener('click', function () {
                        self.insertPreset(p);
                    });
                    if (!business) button.addEventListener('dragstart', function (event: DragEvent) {
                        // 拖放只传本地预设 id，不把整段 AST 序列化进 DataTransfer。
                        event.dataTransfer!.effectAllowed = 'copy';
                        event.dataTransfer!.setData('application/x-wb-preset', self.presetIdentity(p));
                    });
                    return button;
                }
                libraryCategories.filter(function (category: LibraryCategory) { return !['all', 'presets'].includes(category.key); }).forEach(function (category: LibraryCategory) {
                    if (!f && self.libraryCategory !== 'all' && self.libraryCategory !== category.key) return;
                    makeGroup(category.title, category.key, function () {
                        return paletteItems.filter(function (item) {
                            return categoryOf(item.type) === category.key && match(item.label + item.hint + item.type + elementAppearance(item.type)[1]);
                        }).map(makeItem);
                    });
                });
                // 区块预设分组：插件 manifest 声明的预组合 AST 片段（docs/06 §5.2），
                // 作为独立分组挂在组件页签末尾，一键插入整段结构。
                function finishPalette() {
                    if (!paletteRoot.children.length) {
                        const empty = document.createElement('p');
                        empty.className = 'wb-empty';
                        empty.textContent = wbText('wbSys156', '没有匹配的组件');
                        paletteRoot.appendChild(empty);
                    }
                }
                function showPresets() {
                    makeGroup(wbText('wbSys155', '区块预设'), 'presets', () => self.presetList()
                        .filter(p => match((p.label || '') + ' ' + (p.category || '')))
                        .map(makePresetItem));
                    finishPalette();
                }
                if (!f && this.libraryCategory !== 'presets' && this.libraryCategory !== 'all') {
                    finishPalette();
                } else if (starterPresets) {
                    showPresets();
                } else {
                    const pending = document.createElement('div');
                    pending.className = 'wb-empty';
                    pending.setAttribute('aria-busy', 'true');
                    pending.textContent = '…';
                    paletteRoot.appendChild(pending);
                    // 搜索或切换分类会替换占位节点，旧响应不能覆盖新结果。
                    void loadPresets().then(() => {
                        if (!pending.isConnected || paletteRoot.hidden) return;
                        pending.remove();
                        showPresets();
                    }, () => {
                        if (!pending.isConnected || paletteRoot.hidden) return;
                        pending.removeAttribute('aria-busy');
                        pending.textContent = wbText('wbSys187', '部分编辑控件加载失败，请刷新页面后重试。');
                    });
                }
            },
            // 全局块页签：页眉/页脚/区块分组（拖拽或点击插入 globalref 引用）。
            renderPaletteBlocks(): void {
                var root = document.getElementById('wb-palette-blocks');
                if (!root) return;
                var blocksRoot = root;
                blocksRoot.innerHTML = '';
                var self = this;
                var f = (this.libraryFilter || '').toLowerCase();
                function match(text: string): boolean { return !f || text.toLowerCase().indexOf(f) >= 0; }
                var kindLabels: Record<string, string> = { header: wbText('wbSys157', '页眉'), footer: wbText('wbSys094', '页脚'), block: wbText('wbSys091', '区块'),
                    announcement: wbText('wbSys158', '公告栏'), sidebar: wbText('wbSys159', '侧边栏'), breadcrumb: wbText('wbSys160', '面包屑'), drawer: wbText('wbSys161', '抽屉导航'), search: wbText('wbSys162', '搜索框'),
                    cta: wbText('wbSys163', 'CTA 段'), trust: wbText('wbSys164', '信任徽章'), brands: wbText('wbSys165', '品牌墙'), contact: wbText('wbSys166', '联系方式'), about: wbText('wbSys167', '关于我们'),
                    banner: wbText('wbSys168', '横幅'), grid: wbText('wbSys169', '多栏布局'), snippet: wbText('wbSys170', '片段模板') };
                // isTemplate：一次性复制语义 —— 点击即由宿主复制独立 AST。
                // 复制独立 AST 插入；不允许以引用方式插入（构建期会拒绝 template 引用）。
                function isTemplate(b: BlockSummary): boolean { return b.reuseMode === 'template'; }
                function makeBlockButton(b: BlockSummary): HTMLButtonElement {
                    var button = document.createElement('button');
                    button.type = 'button';
                    button.className = 'wb-palette-item';
                    var tpl = isTemplate(b);
                    button.draggable = !tpl;
                    button.dataset.type = 'core.globalref';
                    // 已被站点结构占用为页眉 / 页脚的块：在页面里再插一份就是「两个页眉」
                    //（编译期去重只认 core.layoutSlot 节点，手插的是 core.globalref，两者互不识别）。
                    // 这里直接禁用而不是插入后提示 —— 页眉页脚的唯一入口是站点结构，
                    // 要改内容请点画布上的页眉区域（选中槽位 → 编辑全局块）。
                    var slotRole = self.slotRoleOf(b.id);
                    if (slotRole) {
                        button.disabled = true;
                        button.draggable = false;
                        button.classList.add('is-slot-locked');
                        button.title = wbFormat(wbText('wbSys171', '该块已是本站{role}：在画布上点页眉 / 页脚区域即可进入它的编辑。'), { role: slotRole === 'header' ? wbText('wbSys157', '页眉') : wbText('wbSys094', '页脚') });
                    }
                    button.innerHTML = '<strong></strong><span></span>';
                    button.querySelector('strong')!.textContent = b.name;
                    button.querySelector('span')!.textContent = slotRole
                        ? wbFormat(wbText('wbSys172', '已是本站{role} · 点画布上的页眉 / 页脚进入编辑'), { role: slotRole === 'header' ? wbText('wbSys157', '页眉') : wbText('wbSys094', '页脚') })
                        : (kindLabels[b.kind as string] || wbText('wbSys091', '区块')) +
                          ' · ' + (tpl ? wbText('wbSys173', '复制（点击插入独立副本）') : wbText('wbSys174', '引用（点击/拖拽；Shift+点击改为复制）'));
                    button.addEventListener('click', function (ev) {
                        if (tpl) { self.insertBlockClone(b); return; }
                        // Shift+点击＝强制复制插入（global 块也可一次性复制，docs/02-D §5.3 显式选择）。
                        if (ev.shiftKey) { self.insertBlockClone(b); return; }
                        self.insertComponent(self.globalRefItem(b));
                    });
                    if (!tpl) button.addEventListener('dragstart', function (event: DragEvent) {
                        event.dataTransfer!.effectAllowed = 'copy';
                        event.dataTransfer!.setData('application/x-wb-component', 'core.globalref');
                        event.dataTransfer!.setData('application/x-wb-block', b.id);
                    });
                    return button;
                }
                var any = false;
                // 分组策略：页眉/页脚按 kind 分组；区块（block）按 category 细分
                // （对接后续商品区块/文章区块/营销区块等自定义分类）。
                var categoryLabels: Record<string, string> = { general: wbText('wbSys175', '通用区块'), product: wbText('wbSys176', '商品区块'), article: wbText('wbSys177', '文章区块'), marketing: wbText('wbSys178', '营销区块') };
                function appendGroup(title: string, items: BlockSummary[]): void {
                    if (!items.length) return;
                    any = true;
                    var h = document.createElement('div');
                    h.className = 'wb-palette-group';
                    h.textContent = title;
                    blocksRoot.appendChild(h);
                    items.forEach(function (b) { blocksRoot.appendChild(makeBlockButton(b)); });
                }
                [['header', wbText('wbSys157', '页眉')], ['footer', wbText('wbSys094', '页脚')]].forEach(function (g) {
                    appendGroup(g[1], self.blocks().filter(function (b: BlockSummary) { return b.kind === g[0] && match(b.name); }));
                });
                // 其余全部类型（block/骨架/内容段/布局/snippet，docs/02-D §4）：按 category 分组。
                var blockHits = this.blocks().filter(function (b: BlockSummary) {
                    return b.kind !== 'header' && b.kind !== 'footer' && match(b.name);
                });
                var byCat: Record<string, BlockSummary[]> = {};
                blockHits.forEach(function (b) {
                    var cat = b.category || 'general';
                    (byCat[cat] = byCat[cat] || []).push(b);
                });
                Object.keys(byCat).sort().forEach(function (cat) {
                    appendGroup(categoryLabels[cat] || wbFormat(wbText('wbSys179', '{cat} 区块'), { cat: cat }), byCat[cat]);
                });
                if (!any) showPanelMessage(blocksRoot, wbText('wbSys180', '还没有全局块。到后台「全局块」创建页眉/页脚/区块后，这里可一键引用。'));
            },
            // slotRoleOf 该块是否已被站点结构占用为页眉 / 页脚（'header' | 'footer' | ''）。
            //
            // 判据取**本页文档的 settings.structure**：编译期展开页眉页脚用的就是这一份绑定
            //（主题绑定在保存时合入本字段）。不按块的 kind 判 ——「kind=header 的块」完全可以
            // 没挂在站点结构上，那时把它插进页面是合法的。
            slotRoleOf(blockID: string): string {
                if (!blockID) return '';
                var st = this.doc.settings.structure || {};
                var slots = st.slotTemplates || {};
                if (st.headerTemplateId === blockID || slots.header === blockID) return 'header';
                if (st.footerTemplateId === blockID || slots.footer === blockID) return 'footer';
                return '';
            },

            // globalRefItem 全局块的插入描述（引用节点只带 blockId）。
            globalRefItem(b: BlockSummary): CanvasInsertItem {
                return { type: 'core.globalref', label: b.name, hint: wbText('wbSys020', '全局块'), props: { blockId: b.id } };
            },
            // insertBlockClone 「插入-复制」动作：由宿主取独立 AST（全部节点已重生成 ID），
            // 复用 insertPreset 顶级平铺插入。
            // 之后与源块互不影响；源块修改不传播（template 语义）。
            insertBlockClone(b: BlockSummary): void {
                var self = this;
                // 复制独立 AST 是宿主的业务操作（应用端点、权限）；工具只接返回的节点树。
                this.cloneBlock(b).then(function (nodes) {
                    if (!Array.isArray(nodes) || !nodes.length) return;
                    self.insertPreset({ document: nodes as ComponentNode[] });
                }).catch(function () { self.feedback?.fail('insert', wbText('wbCopyRetry', '无法复制区块，请刷新区块列表后重试。')); });
            },
            // resolveDropItem 拖入落点解析：全局块按 DataTransfer 里的块 ID 匹配。
            resolveDropItem(type: string, dataTransfer: DataTransfer | null): CanvasInsertItem | undefined {
                var self = this;
                if (type === 'core.globalref') {
                    var bid = (dataTransfer as DataTransfer).getData('application/x-wb-block');
                    return this.blocks().filter(function (b) { return b.id === bid; })
                        .map(function (b) { return self.globalRefItem(b); })[0];
                }
                return paletteItems.filter(function (entry) { return entry.type === type; })[0];
            },
            // makeIdAllocator 生成一批插入节点的 ID 分配器：本批内不重复，
            // 也不与当前文档已有 ID 冲突。newId 只查文档，批量生成（父节点 +
            // 默认子节点）时同 base 会撞车，故由分配器统一记账。
            makeIdAllocator(): (base: string) => string {
                var used: Record<string, boolean> = {};
                var self = this;
                return function (base: string): string {
                    var prefix = String(base || 'node').split('-')[0] || 'node';
                    var n = 1;
                    while (used[prefix + '-' + n] || self.findNode(prefix + '-' + n)) n++;
                    used[prefix + '-' + n] = true;
                    return prefix + '-' + n;
                };
            },
            // insertComponent 插入单个组件库条目。
            // 节点构造统一走 palette.js 的 buildInsertNode（插入时不留空壳）：
            //   A 类结构型（tabs/accordion/slider/marquee）自动带默认子节点；
            //   B 类数组型（faq/form/gallery）自动补一条默认项；
            //   C 类必需标量（标题文本 / 图片地址 / 容器语义标签…）缺失时兜底。
            // 于是「从组件库拖入或点击插入」的节点天然满足 Go 侧最小校验。
            insertComponent(item: CanvasInsertItem, targetID?: string | null, placement?: DropPlacement | 'left' | 'right'): void {
                if (!item) return;
                var unavailable = paletteUnavailableReason(item as PaletteItem, meta);
                if (unavailable) { this.feedback?.fail('insert', unavailable); return; }
                // 槽位块禁止插进文档：块面板已置灰，但拖拽、粘贴等路径都要拦住 ——
                // 拦漏一处就会得到「文档里一份 + 站点结构一份」的两个页眉。
                var slotRole = this.slotRoleOf((item.props && item.props.blockId) as string);
                if (slotRole) {
                    this.feedback?.fail('insert', wbFormat(wbText('wbSys181', '「{name}」已是本站{role}：点画布上的页眉 / 页脚区域即可进入编辑，不要再往页面里插一份。'), { name: String(item.label), role: slotRole === 'header' ? wbText('wbSys157', '页眉') : wbText('wbSys094', '页脚') }));
                    return;
                }
                var node = buildInsertNode(item as unknown as PaletteItem, this.makeIdAllocator());
                if (!node) return;
                if (placement === 'left' || placement === 'right') {
                    if (!targetID) return;
                    applyNestedContainerDefaults(node, true);
                    dropBeside(this as unknown as EditorInstance, targetID, placement, node);
                    return;
                }
                var inserted = node;
                // 未显式指定落点时取组件库选择器的值（默认根级），
                // 不再隐式跟随选中容器 —— 选中轮播 Slide 后点组件默认落根级。
                if (placement === undefined) {
                    var chosen = this.insertPlacement || 'root';
                    if (chosen === 'root') {
                        targetID = null;
                        placement = 'after';
                    } else {
                        targetID = this.selectedId;
                        placement = chosen;
                    }
                }
                var targetLocation = targetID ? this.findLocation(targetID) : null;
                var target = targetLocation && targetLocation.node;
                // 落点是否为「插入到内部」：容器与结构型组件（tabs/accordion）都算。
                var insideTarget = placement === 'inside' && this.isInsideTarget(target);
                var isNested = insideTarget || !!(targetLocation && targetLocation.parent);
                applyNestedContainerDefaults(node, isNested);
                var prevSibling: ComponentNode | null = null;
                // 嵌套深度守卫：按「目标深度 + 新节点子树深度」判断（与 moveNode 一致）。
                // 新节点可能自带默认子节点（如页签面板），不能再按叶子估算。
                const destination = insideTarget ? target : targetLocation?.parent;
                const parentDepth = destination ? locate(this.doc.root, destination.id)?.depth : 0;
                if ((parentDepth || 0) + this.maxDepth(node) > MAX_NEST_DEPTH) {
                    this.feedback?.fail('insert', wbText('wbNestLimit', '嵌套层级过多，请将组件移到外层容器。'));
                    return;
                }
                this.snapshot();
                if (insideTarget) {
                    target!.children = target!.children || [];
                    var insideAt = target!.children.length; // 追加到末尾：新位置即 children.length
                    target!.children.push(node);
                    // 结构型组件（tabs/accordion）：拖入内部即新增面板 / 折叠项，内容数组同步补一条。
                    this.syncAlignFromChildren(target!, { op: 'insert', index: insideAt });
                } else if (targetLocation) {
                    var sibAt = targetLocation.index + (placement === 'before' ? 0 : 1);
                    targetLocation.siblings.splice(sibAt, 0, node);
                    // 目标父节点是结构型组件时，插入到某个面板前后 = 新增一个页签 / 折叠项，
                    // 内容数组必须在同一下标补条目，否则「标签数 ≠ 面板数」编译失败。
                    if (targetLocation.parent) this.syncAlignFromChildren(targetLocation.parent, { op: 'insert', index: sibAt });
                } else {
                    // 无插入目标：顶级平铺（root 是森林，Section 直接作为
                    // 顶级节点；容器是按需添加的可选项，无任何包裹兜底）。
                    prevSibling = this.doc.root.length ? this.doc.root[this.doc.root.length - 1] : null;
                    this.doc.root.push(node);
                }
                finishInsertion(this, node, this.doc.root.length === 1 && this.doc.root[0] === node);
                // 顶级追加时，如果前一个兄弟已经脱流（绝对/固定定位），
                // 新组件的正常流会从页面顶部开始；这里把它也落到前一个兄弟
                // 的视觉底部，保持“结构顺序 = 画布顺序”。
                if (prevSibling) {
                    var previous = prevSibling as ComponentNode;
                    var previousAdvanced = ((previous.props && previous.props.advanced) || {}) as Record<string, unknown>;
                    var rawPosition = previousAdvanced.position;
                    var previousPosition = typeof rawPosition === 'string'
                        ? rawPosition
                        : ((rawPosition as Record<string, string> | undefined)?.[this.device] || (rawPosition as Record<string, string> | undefined)?.desktop || '');
                    if (previousPosition === 'absolute' || previousPosition === 'fixed') {
                        var self = this;
                        var previousId = previous.id;
                        var align = function () {
                            Promise.all([
                                requestCanvas<Record<string, unknown>>('node-rect', { id: inserted.id }),
                                requestCanvas<Record<string, unknown>>('node-rect', { id: previousId }),
                            ]).then(function (res) {
                                var el = res[0] && res[0].exists ? res[0] : null;
                                var prev = res[1] && res[1].exists ? res[1] : null;
                                if (!el || !prev) return;
                                var elRect = el.rect as Record<string, number>;
                                var prevRect = prev.rect as Record<string, number>;
                                var scroll = (el.scroll || {}) as Record<string, number>;
                                if (elRect.top >= prevRect.bottom - 1) return;
                                var top = prevRect.bottom + (scroll.y || 0) + 16;
                                inserted.props = inserted.props || {};
                                var advanced = ((inserted.props.advanced || {}) as Record<string, unknown>);
                                inserted.props.advanced = advanced;
                                var position = (typeof advanced.position === 'object' && advanced.position ? advanced.position : {}) as Record<string, string>;
                                position[self.device] = 'absolute';
                                advanced.position = position;
                                var offsetYDir = (typeof advanced.offsetYDir === 'object' && advanced.offsetYDir ? advanced.offsetYDir : {}) as Record<string, string>;
                                offsetYDir[self.device] = 'top';
                                advanced.offsetYDir = offsetYDir;
                                var offsetY = (typeof advanced.offsetY === 'object' && advanced.offsetY ? advanced.offsetY : {}) as Record<string, string>;
                                offsetY[self.device] = Math.round(top) + 'px';
                                advanced.offsetY = offsetY;
                                self.saveState = 'dirty';
                                self.refreshCanvas();
                                self.renderUI();
                            }).catch(function () { /* 画布未就绪：不做对齐 */ });
                        };
                        // 等新预览文档落进 iframe：用画布查询轮询节点存在，不直接观察 iframe 文档。
                        waitCanvasNode(inserted.id, 2000).then(function (exists) {
                            if (exists) align();
                        });
                    }
                }
            },
            // insertPreset 一键插入区块预设（docs/06 §5.2）：
            // 预设是整段 AST 数组（非单组件 type+props），深拷贝后递归重写所有
            // 节点 ID（保留 props/结构，仅重写 ID 保证唯一），再顶级平铺进 root。
            // 与 insertComponent 互补：insertComponent 插入单个 paletteItem，本方法插入整段。
            insertPreset(preset) {
                if (!preset) return;
                if ('presetKey' in preset) { this.openBusinessPreset(preset); return; }
                var nodes = preset.document;
                if (!Array.isArray(nodes) || !nodes.length) return;
                this.snapshot();
                // 深拷贝预设 AST，避免污染可重复插入的本地模板。
                nodes = clone(nodes);
                // 递归重写 ID：与 pasteInto 同源，但保留 document 里的 props/结构。
                // 必须用批内记账的分配器：newId 只查「已入档」节点，而本批节点要等
                // 全部重写完成后才 push 进 root，用 newId 会让同批同前缀节点撞成同一个 ID
                // （删除命中错误节点 + 构建期 ValidateNodeID 拒绝发布）。
                this.prepareInsertedNodes(nodes);
                // 顶级平铺：本项目无强制根容器，预组合区块（Section）顶级平铺是一等形态。
                for (var i = 0; i < nodes.length; i++) this.doc.root.push(nodes[i]);
                finishInsertion(this, nodes[0], this.doc.root.length === nodes.length);
            },

            // ---------------- 画布联动 ----------------
            // refreshCanvas 调度版：250ms 防抖合并。连续 AST 变更（拖拽/滑块/连续
            // 字段提交）只触发一次 iframe 提交，最后一次以最新 doc 为准；
            // 结构性/需要立即反馈的场景（保存成功、历史回放）用 flushCanvas 强制提交。
            refreshCanvas(): void {
                var self = this;
                if (!document.getElementById('wb-canvas')) return;
                // 撤销/结构变更已切换文档，等待中的局部结果从此失效。
                this._patchSeq = (this._patchSeq || 0) + 1;
                if (this._canvasTimer) return; // 已排程：等待合并，提交时使用最新 doc
                this._canvasTimer = setTimeout(function () {
                    self._canvasTimer = null;
                    flushCanvasChanges(self as unknown as EditorInstance);
                }, 250);
            },
            // flushCanvas 立即提交当前画布（清掉未决的防抖定时器）。
            flushCanvas(): void {
                if (this._canvasTimer) {
                    clearTimeout(this._canvasTimer);
                    this._canvasTimer = null;
                }
                flushCanvasChanges(this as unknown as EditorInstance);
            },
            // submitCanvas 实际提交：整文档 JSON → /editor/preview 重载 iframe。
            submitCanvas(): void {
 cancelGeometry(this);
                // 运行期不校验元素种类（同原实现），只是宿主端口要求 iframe 类型。
                var frame = document.getElementById('wb-canvas') as HTMLIFrameElement | null;
                if (!frame) return;
                frame.dataset.canvasLoading = "true";
                (this as unknown as { _canvasBridgeAlive?: boolean })._canvasBridgeAlive = false;
                this._restoringCanvasScroll = true;
                delete frame.dataset.geometryDocument;
                this._geometryPendingPatch=undefined;
                this._gestureHadPending = false;
                this._gestureActive = false;
                (this as unknown as { _activePatchCount?: number })._activePatchCount = 0;
                // flushCanvas 和直接提交也必须终止上一轮局部回写。
                this._patchSeq = (this._patchSeq || 0) + 1;
                (this as unknown as { _pendingPatchIds?: Set<string> | null; _canvasNeedsFull?: boolean })._pendingPatchIds = null;
                (this as unknown as { _canvasNeedsFull?: boolean })._canvasNeedsFull = false;
                // 预览端点、字段与目标属于宿主；工具只交当前文档、版本与模拟状态。
                try {
                    canvasHost().submitPreview(this as unknown as EditorInstance, frame);
                } catch {
                    delete frame.dataset.canvasLoading;
                    this._restoringCanvasScroll = false;
                    this.feedback?.fail('preview', wbText('wbPreviewRetry', '画布未响应，请检查网络和页面内容后重试。'));
                }
            },
            // fetchCanvasHTML 拉取整页预览 HTML（不重载 iframe），供局部刷新提取节点片段。
            fetchCanvasHTML(): Promise<string> {
                return canvasHost().fetchPreview(this as unknown as EditorInstance);
            },
            // canvasRevision 取该节点的下一个单调序号：迟到的旧响应拿不到相等值就被丢弃。
            bumpCanvasRevision(nodeId: string): number {
                var store = (this as unknown as { _nodeRevisions?: Record<string, number> })._nodeRevisions;
                if (!store) { store = {}; (this as unknown as { _nodeRevisions?: Record<string, number> })._nodeRevisions = store; }
                store[nodeId] = (store[nodeId] || 0) + 1;
                return store[nodeId];
            },
            latestCanvasRevision(nodeId: string): number {
                var store = (this as unknown as { _nodeRevisions?: Record<string, number> })._nodeRevisions;
                return store && store[nodeId] ? store[nodeId] : 0;
            },
            // patchCanvas 局部刷新：把目标节点的新 DOM 与它的节点样式送进 iframe 替换，
            // 不重载 iframe（滚动位置/输入焦点保持）；失败或无节点上下文回退整页刷新。
            //
            // 三层保护：revision 丢掉乱序迟到的响应；节点已不存在时顺手清掉它的样式块；
            // 样式按 data-node-style 逐节点同步，节点删除后不会留下继续命中的残留规则。
            patchCanvas(nodeId: string): void {
                var self = this;
                var frameEl = document.getElementById('wb-canvas') as HTMLIFrameElement | null;
                if (!nodeId || !frameEl || !frameEl.contentWindow) { this.refreshCanvas(); return; }
                // 桥接未就绪（例如刚因 422 预览错误进入错误页）时禁止盲发 postMessage，改为整页重载恢复。
                if ((this as unknown as { _canvasBridgeAlive?: boolean })._canvasBridgeAlive === false) {
                    this.refreshCanvas();
                    return;
                }
                // 列表的子组件按条目重复渲染。单独取第一个同 ID 节点会给其他卡片套上错误的数据。
                for (let parent = this.findParent(nodeId); parent; parent = this.findParent(parent.id)) {
                    if (['core.productList','core.articleList','core.collectionLoop'].includes(parent.type)) {
                        this.refreshCanvas();
                        return;
                    }
                }
                var revision = this.bumpCanvasRevision(nodeId);
                self._geometryPendingPatch = revision;
                var patchBox = self as unknown as { _activePatchCount?: number };
                patchBox._activePatchCount = (patchBox._activePatchCount || 0) + 1;
                var counted = true;
                var finishPatch = function (): number {
                    if (!counted) return patchBox._activePatchCount || 0;
                    counted = false;
                    patchBox._activePatchCount = Math.max(0, (patchBox._activePatchCount || 1) - 1);
                    return patchBox._activePatchCount;
                };
                var host = canvasHost();
                var applyPreview = function (piece: { html: string; css: string }): void {
                    var remaining = finishPatch();
                    if (self.latestCanvasRevision(nodeId) !== revision) return;
                    if (self._geometryPendingPatch === revision) self._geometryPendingPatch = undefined;
                    var payload: Record<string, unknown> = {
                        id: nodeId,
                        html: piece.html,
                        css: piece.css,
                        styles: [{ id: nodeId, css: piece.css }],
                        revision: revision,
                    };
                    if (remaining === 0) payload.model = self.doc;
                    postToCanvas('wb-patch', payload);
                };
                var fallbackToFull = function (): void {
                    self.fetchCanvasHTML().then(function (html) {
                        var remaining = finishPatch();
                        if (self.latestCanvasRevision(nodeId) !== revision) return;
                        if (self._geometryPendingPatch === revision) self._geometryPendingPatch = undefined;
                        var doc = new DOMParser().parseFromString(html, 'text/html');
                        var styles: { id: string; css: string }[] = [];
                        doc.querySelectorAll('style[data-node-style]').forEach(function (el) {
                            var styleId = el.getAttribute('data-node-style') || '';
                            if (styleId) styles.push({ id: styleId, css: el.textContent || '' });
                        });
                        var fresh = doc.querySelector('.sky-c-' + nodeId);
                        if (!fresh) {
                            postToCanvas('wb-patch', { id: nodeId, removed: true, styles: styles, revision: revision });
                            return;
                        }
                        var cssText = nodeStyleCSS(doc, nodeId);
                        if (cssText === null) {
                            var pageStyle = doc.querySelector('style');
                            if (pageStyle) cssText = pageStyle.textContent || '';
                        }
                        var payload: Record<string, unknown> = {
                            id: nodeId,
                            html: fresh.outerHTML,
                            css: cssText,
                            styles: styles,
                            fullStyles: true,
                            revision: revision,
                        };
                        if (remaining === 0) payload.model = self.doc;
                        postToCanvas('wb-patch', payload);
                    }).catch(function () {
                        finishPatch();
                        if (self._geometryPendingPatch === revision) self._geometryPendingPatch = undefined;
                        if (self.latestCanvasRevision(nodeId) === revision) self.refreshCanvas();
                    });
                };
                if (typeof host.fetchNodePreview === 'function') {
                    host.fetchNodePreview(self as unknown as EditorInstance, nodeId).then(function (piece) {
                        if (piece && piece.html) { applyPreview(piece); return; }
                        fallbackToFull();
                    }).catch(function () {
                        if (self.latestCanvasRevision(nodeId) !== revision) { finishPatch(); return; }
                        fallbackToFull();
                    });
                    return;
                }
                fallbackToFull();
            },
            bindCanvasDrop(): void {
                // 落点事件与几何控制器都在画布桥脚本内安装（sandbox 后父页不可访问画布文档）；
                // 组件库/预设拖入经 wb-drop-component 回父页，几何控制器随 wb-editor-state 安装。
            },
            highlightInCanvas(id: string, firstInstance = false): void {
                // 选择只标记，不滚动作者画布；显式导航由调用入口决定。
                // 通知画布桥接层更新选中描边与「+ 插入组件」浮标位置（sandbox 后只走消息）。
                var ids = typeof this.normalizeSelection === 'function' ? this.normalizeSelection() : [id];
                postToCanvas('wb-mark-selected', { id: id, selectedIds: ids, firstInstance });
            },
            // scrollCanvasToNode 把不在当前画布视口内的目标节点滚入可见区域。
            //
            // 画布真实纵向/横向滚动容器是 iframe#wb-canvas 的 contentWindow（外层 .wb-canvas-frame
            // 高度恒为 100%）。直接在 iframe 内元素上调 scrollIntoView 会按 CSSOM 规范递归滚动
            // 宿主窗口与外层舞台；这里只在 iframe 视口内计算并调用 win.scrollTo：
            //   1. 已完整处于视口内（或超高容器已占据当前视口）→ 不滚动，保持画面稳定；
            //   2. 普通高度节点越出视口 → 滚至视口居中，留足选中框与底部「+ 插入组件」浮标空间；
            //   3. 超高容器完全/几乎在屏外 → 对齐容器顶部并留呼吸边距。
            scrollCanvasToNode(id: string): void {
                if (!id) return;
                // 视口与元素 rect 只存在于画布文档内：交给桥脚本计算并调用 win.scrollTo。
                requestCanvas('scroll-to-node', { id: id }).catch(function () { /* 画布重载瞬间静默跳过 */ });
            },
            // 让画布把选中元素的动效重播一遍。
            // 入场动画绑了 animation-timeline: view() 之后进度只由滚动位置决定：元素在画布里
            // 一进视口就落在末帧，作者切换「动效」页签时看到的永远是播完的静态结果。
            replayCanvasMotion(): void {
                playMotion('node');
            },

            // ---------------- 画布桥回传的模型操作（几何层在画布 iframe 内运行） ----------------
            applyBridgeEditorOp(msg: Record<string, unknown>): void {
                var op = String(msg.op || '');
                switch (op) {
                    case 'snapshot': this.snapshot(); break;
                    case 'backup-doc': {
                        if (msg.editor && typeof msg.editor === 'object') {
                            this.doc = Object.assign({}, this.doc, { editor: msg.editor as Record<string, unknown> });
                        }
                        this.backupDoc();
                        this.renderUI();
                        break;
                    }
                    case 'render-ui': this.renderUI(); break;
                    case 'render-tree': this.renderTree(); break;
                    case 'sync-inspector': this.syncInspector(); break;
                    case 'select': this.select(String(msg.id || ''), { scroll: !!msg.scroll }); break;
                    case 'select-many': {
                        var ids = Array.isArray(msg.ids) ? (msg.ids as unknown[]).map(String) : [];
                        if (typeof this.selectMany === 'function') this.selectMany(ids, String(msg.primary || ''));
                        break;
                    }
                    case 'duplicate': this.duplicate(); break;
                    case 'delete-selected': this.deleteSelected(); break;
                    case 'show-edit-panel': this.showEditPanel(); break;
                    case 'show-edit': this.showEdit(); break;
                    case 'refresh-canvas': this.refreshCanvas(); break;
                    case 'patch-canvas': this.patchCanvas(String(msg.id || '')); break;
                    case 'flush-canvas': this.flushCanvas(); break;
                    case 'geometry-gesture-begin': {
                        this._gestureActive = true;
                        this._gestureHadPending = !!this._canvasTimer || !!this._geometryPendingPatch;
                        if (this._canvasTimer) {
                            clearTimeout(this._canvasTimer);
                            this._canvasTimer = null;
                        }
                        this._geometryPendingPatch = undefined;
                        this._patchSeq = (this._patchSeq || 0) + 1;
                        break;
                    }
                    case 'geometry-gesture-cancel': {
                        this._gestureActive = false;
                        var hadPending = !!this._gestureHadPending;
                        this._gestureHadPending = false;
                        if (!msg.keep && hadPending) this.refreshCanvas();
                        break;
                    }
                    case 'invalidate-inspector': this.invalidateInspector(); break;
                    case 'rejected':
                        if (msg.cause === 'overflow' || msg.cause === 'locked' || msg.cause === 'measuring' || msg.cause === 'constraints') this.feedback?.reject(msg.cause);
                        break;
                    case 'notice': this.setNotice(String(msg.text || '')); break;
                    case 'canvas-dataset': {
                        var dsFrame = document.getElementById('wb-canvas') as HTMLIFrameElement | null;
                        if (dsFrame && msg.key) dsFrame.dataset[String(msg.key)] = String(msg.value == null ? '' : msg.value);
                        break;
                    }
                    case 'canvas-dataset-delete': {
                        var dsFrameDel = document.getElementById('wb-canvas') as HTMLIFrameElement | null;
                        if (dsFrameDel && msg.key) delete dsFrameDel.dataset[String(msg.key)];
                        break;
                    }
                    case 'tab': this.tab = String(msg.tab || 'style'); break;
                    case 'save-state': {
                        var sv = String(msg.value || 'dirty');
                        this.saveState = (sv === 'saved' || sv === 'dirty' || sv === 'error' || sv === '') ? sv : 'dirty';
                        break;
                    }
                    case 'keydown': {
                        var keyEvent = {
                            key: String(msg.key || ''),
                            shiftKey: !!msg.shiftKey, ctrlKey: !!msg.ctrlKey,
                            metaKey: !!msg.metaKey, altKey: !!msg.altKey,
                            fromCanvas: !!msg.fromCanvas,
                            preventDefault: function () {}, stopPropagation: function () {},
                        } as unknown as KeyboardEvent;
                        this.onKeydown(keyEvent);
                        break;
                    }
                }
            },
            applyBridgeGeometryCommit(msg: Record<string, unknown>): void {
                this._gestureActive = false;
                var kind = String(msg.kind || '');
                if (kind === 'commit-edit') {
                    var node = this.findNode(String(msg.id || ''));
                    if (!node) return;
                    var changes = (msg.changes && typeof msg.changes === 'object') ? msg.changes as Record<string, unknown> : {};
                    void commitGeometryEdit(this as unknown as EditorInstance, node, changes);
                    return;
                }
                if (kind === 'commit-geometry') {
                    var commit = msg.commit as Parameters<typeof submitGeometryCommit>[1];
                    var frame = document.getElementById('wb-canvas') as HTMLIFrameElement | null;
                    if (!commit || !frame) return;
                    submitGeometryCommit(this as unknown as EditorInstance, commit, this.doc, frame);
                }
            },
            applyBridgeBatchOp(msg: Record<string, unknown>): void {
                var op = String(msg.op || '');
                if (op === 'align') this.batchAlignSelection(String(msg.mode || 'left') as BatchAlign);
                else if (op === 'distribute') this.batchDistributeSelection(msg.axis === 'y' ? 'y' : 'x');
                else if (op === 'toggle-hidden') this.batchToggleSelectionHidden();
                else if (op === 'toggle-locked') this.batchToggleSelectionLocked();
                else if (op === 'group') this.groupSelection();
            },
            // ---------------- 剪贴板 ----------------
            newId(base: string): string {
                var prefix = (base.split('-')[0] || 'node');
                var n = 1; while (this.findNode(prefix + '-' + n)) n++;
                return prefix + '-' + n;
            },
            prepareInsertedNodes(nodes: ComponentNode[]): void {
                var allocate = this.makeIdAllocator();
                const anchors: Record<string, string> = Object.create(null);
                const modals: Record<string, string> = Object.create(null);
                var used = new Set<string>();
                const reserve = (list: ComponentNode[]) => list.forEach(node => {
                    used.add(node.id);
                    if (node.type === 'core.heading' && node.props?.anchorId) used.add(String(node.props.anchorId));
                    if (node.type === 'core.dialog' && node.props?.modalId) used.add(String(node.props.modalId));
                    reserve(node.children || []);
                });
                reserve(this.doc.root);
                const instanceIds: Record<string, string> = Object.create(null);
                (function assign(list: ComponentNode[]) {
                    list.forEach(function (node: ComponentNode) {
                        var previousId = node.id;
                        do { node.id = allocate(previousId || 'node'); } while (used.has(node.id));
                        if (previousId) instanceIds[previousId] = node.id;
                        used.add(node.id);
                        assign(node.children || []);
                    });
                })(nodes);
                (function reanchor(list: ComponentNode[]) {
                    list.forEach(function (node: ComponentNode) {
                        const modal = node.type === 'core.dialog';
                        const key = modal ? 'modalId' : 'anchorId';
                        if ((modal || node.type === 'core.heading') && node.props?.[key]) {
                            const previous = String(node.props[key]);
                            const base = ((modal ? 'dialog-' : 'heading-') + node.id).slice(0, 64);
                            let anchor = base, suffix = 2;
                            while (used.has(anchor)) {
                                const end = '-' + suffix++;
                                anchor = base.slice(0, 64 - end.length) + end;
                            }
                            node.props[key] = anchor;
                            used.add(anchor);
                            (modal ? modals : anchors)[previous] = anchor;
                        }
                        reanchor(node.children || []);
                    });
                })(nodes);
                (function link(list: ComponentNode[]) {
                    list.forEach(function (node: ComponentNode) {
                        if (node.type === 'core.button' && node.props && node.props.action === 'anchor' && anchors[node.props.value as string]) node.props.value = anchors[node.props.value as string];
                        if (node.type === 'core.button' && node.props?.action === 'modal' && modals[node.props.value as string]) node.props.value = modals[node.props.value as string];
                        const advanced = node.props?.advanced as { workflow?: { rules?: WorkflowRule[] } } | undefined;
                        for (const rule of advanced?.workflow?.rules || []) {
                            // 停用规则也随副本迁移，外部引用原样保留。
                            for (const ref of [rule.trigger, ...(rule.actions || []), ...(rule.otherwise || [])]) {
                                if (ref?.target && instanceIds[ref.target]) ref.target = instanceIds[ref.target];
                            }
                        }
                        Object.keys(node.actions || {}).forEach(function (key: string) {
                            var target = node.actions![key];
                            if (target.kind === 'instance' && target.nodeId && instanceIds[target.nodeId]) target.nodeId = instanceIds[target.nodeId];
                        });
                        link(node.children || []);
                    });
                })(nodes);
            },
            deepCopyStripMeta(node: ComponentNode): ComponentNode {
                var copy = clone(node);
                copy.locked = false; copy.hidden = false;
                (function strip(list: ComponentNode[] | null | undefined) { (list || []).forEach(function (c: ComponentNode) { c.locked = false; c.hidden = false; strip(c.children); }); })(copy.children);
                return copy;
            },
            copyNode(): void { copySelection(this as unknown as EditorInstance,'copy'); },
            cutNode(): void { copySelection(this as unknown as EditorInstance,'cut'); },
            pasteInto(parentId: string): void { pasteSelection(this as unknown as EditorInstance,parentId,false); },
            pasteAfter(nodeId: string): void { pasteSelection(this as unknown as EditorInstance,nodeId,true); },
            copyStyle(part = 'all'): void {
                const node = this.findNode(this.selectedId);
                if (!node) return;
                this.styleClipboard = captureStyle(node, part);
                this.syncCanvasState?.();
                this.setNotice(part==='motion' ? wbText('wbLayMotionDone','动效已复制') : wbText('wbSys182', '样式已复制'));
            },
            pasteStyle(): void {
                const sample=this.styleClipboard;
                if (!sample) { this.feedback?.fail('paste', wbText('wbSys183', '请先复制一个元素的样式')); return; }
                const targets = this.selectedIds?.includes(this.selectedId) ? this.selectedIds : [this.selectedId];
                const changed: [ComponentNode, ComponentNode][]=[];
                for (const id of targets) {
                    const node=this.findNode(id);
                    if (!node) return;
                    if (node.locked || (this.doc && locate(this.doc.root,id)?.locked)) {
                        this.feedback?.fail('paste', wbText('wbSys184', '元素已锁定，先解锁再套用样式'));
                        return;
                    }
                    const candidate={...node,props:clone(node.props||{})};
                    if (applyStyle(candidate,sample)) changed.push([node,candidate]);
                }
                if (!changed.length) return;
                this.feedback?.clear('paste');
                this.snapshot();
                for (const [node, candidate] of changed) node.props=candidate.props;
                this.saveState='dirty';
                this.backupDoc?.();
                this.invalidateInspector?.();
                this.renderTree(); this.refreshCanvas(); this.syncInspector(); this.renderUI();
            },
            duplicate(): void {
                duplicateSelection(this as unknown as EditorInstance);
            },
            deleteSelected(): void {
                var ids = typeof this.normalizeSelection === 'function'
                    ? this.normalizeSelection()
                    : (this.selectedId ? [this.selectedId] : []);
                if (!ids.length) return;
                // 锁定节点不接受删除：批量与单选同一规则，先整批拒绝再提示，避免半删。
                var self = this;
                var locked = ids.filter(id => locate(self.doc.root,id)?.locked);
                if (locked.length) { this.feedback?.fail('delete', wbText('wbSys185', '元素已锁定，先解锁再删除')); return; }
                this.snapshot();
                ids.forEach(function (id) { self.removeById(id); });
                this.feedback?.clear('delete');
                this.selectedId = '';
                this.selectedIds = [];
                this.invalidateInspector();
                this.renderTree(); this.refreshCanvas(); this.syncInspector(); this.renderUI();
                this.showLibrary();
            },
            batchAlignSelection(mode: BatchAlign): void { batchAlignSelection(this as unknown as EditorInstance, mode); },
            batchDistributeSelection(axis: 'x' | 'y'): void { batchDistributeSelection(this as unknown as EditorInstance, axis); },
            batchToggleSelectionHidden(): void { batchToggleSelectionHidden(this as unknown as EditorInstance); },
            batchToggleSelectionLocked(): void { batchToggleSelectionLocked(this as unknown as EditorInstance); },
            groupSelection(): void { groupSelection(this as unknown as EditorInstance); },

} as CanvasOverrides & ThisType<CanvasThis>;
