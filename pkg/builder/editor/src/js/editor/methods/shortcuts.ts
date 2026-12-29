// editor/methods/shortcuts.js — 快捷键体系与初始化（docs/09 §3 拆分）。
// 方法以 `this` 互调，由 index.js 用 Object.assign 合并为同一个 workbench 实例。
import {
    meta, initialDoc, getCSRFToken, csrfHeaders, getHost, wbParseColor, wbHslToHsv, wbHsvToRgb, wbRgbToHsv, wbColorPicker, themePrimary, controlLabel, optionLabel, clone, componentSchemas, CONTROL_LABELS, OPTION_LABELS, paletteItems, paletteGroups, WB_CP_CHECKER,
} from '../core.js';
import { dropBeside, splitContainer } from '../layout-edit.js';
import { requestTextPanelFocus } from './inspector.js';
import { wbText } from '../i18n.js';
import { installGeometryRuler, installStageViewport } from '../geometry-viewport.js';
import { cancelGeometry } from '../geometry-canvas.js';
import { installBridgeChannel, onCanvasMessage, postToCanvas, sendBridgeInit } from '../bridge-channel.js';
import { unbindBoundProp } from './controls/base.js';
import type { EditorInstance, EditorMethods } from '../instance.ts';

/** 插入目标：接口里声明为 string | null，运行时实际是 { id, placement }。 */
interface PendingInsertTarget {
    id: string;
    placement: 'before' | 'after' | 'inside';
}

/** 方法体里的 this：pendingInsertTarget 按运行时对象形状收窄；
 *  setPreviewMode 在接口里声明为收 string，实际调用点传的是布尔值（运行时按真值使用）。 */
type ShortcutsThis = Omit<EditorInstance, 'pendingInsertTarget' | 'setPreviewMode' | 'toggleNavigator'> & {
    pendingInsertTarget: PendingInsertTarget | null;
    setPreviewMode(mode: string | boolean): void;
    // 接口声明为 0 参，实现接收 open:boolean（同 setPreviewMode 的情况）。
    toggleNavigator(open: boolean): void;
};

export const shortcutsMethods: EditorMethods<'onKeydown' | 'init' | 'toggleImmersive'> &
    ThisType<ShortcutsThis> = {
            // ---------------- 快捷键体系（§5.2） ----------------
            onKeydown(e: KeyboardEvent) {
                var mod = e.ctrlKey || e.metaKey;
                // 自定义下拉展开时 Escape 先收起下拉（与原生 select 一致），不触发组件快捷键。
                if (e.key === 'Escape' && document.querySelector('.wbs.is-open')) {
                    // 下拉控件按需加载：出现 .wbs.is-open 即说明 select 基座已就绪；
                    // 编辑器侧只声明了 create，closeAll 由本处按运行时形状断言。
                    (window.WBUI.select as unknown as { closeAll(): void }).closeAll();
                    e.preventDefault();
                    return;
                }
                if (e.key === 'Escape') {
                    var openDocMenus = document.querySelectorAll<HTMLDetailsElement>('.wb-document-menu[open]');
                    if (openDocMenus.length) {
                        openDocMenus.forEach(function (m) { m.open = false; });
                        e.preventDefault();
                        return;
                    }
                    var popover = document.querySelector('.wb-dyn-pop, .wb-context-menu, #wb-context-menu, .wb-ctx-menu');
                    if (popover) {
                        popover.remove();
                        e.preventDefault();
                        return;
                    }
                    if (this._gestureActive) {
                        this._gestureActive = false;
                        cancelGeometry(this);
                        e.preventDefault();
                        return;
                    }
                }
                // 焦点在输入控件内时不触发任何组件快捷键（否则输入框里按退格会误删组件）。
                // 自定义下拉（.wbs）由 button 组成，不在这三类里，必须单独排除：
                // 选中选项后焦点停在按钮上，此时按 Delete 会误删整个组件。
                // activeElement 的静态类型是 Element；isContentEditable 定义在 HTMLElement 上。
                var ae = document.activeElement as HTMLElement | null;
                var fromCanvas = !!(e as KeyboardEvent & { fromCanvas?: boolean }).fromCanvas;
                var inField = !fromCanvas && !!(ae && (ae.tagName === 'INPUT' || ae.tagName === 'TEXTAREA' || ae.tagName === 'SELECT'
                    || ae.tagName === 'TRIX-EDITOR' || ae.isContentEditable
                    || (ae.closest && ae.closest('.wbs, trix-editor'))));
                var isTextInput = function (el: HTMLElement | null): boolean {
                    if (!el) return false;
                    if (el.tagName === 'TEXTAREA' || el.tagName === 'TRIX-EDITOR' || el.isContentEditable) return true;
                    if (el.closest && el.closest('trix-editor')) return true;
                    if (el.tagName === 'INPUT') {
                        var tp = String((el as HTMLInputElement).type || 'text').toLowerCase();
                        return !['checkbox', 'radio', 'range', 'color', 'button', 'submit', 'reset', 'file'].includes(tp);
                    }
                    return false;
                };
                var lowerKey = (e.key || '').toLowerCase();
                if (mod) {
                    if (lowerKey === 's') {
                        this.saveDraft();
                        e.preventDefault();
                        return;
                    }
                    if (lowerKey === 'z' || lowerKey === 'y') {
                        if (!fromCanvas && isTextInput(ae)) return;
                        if (lowerKey === 'z') {
                            e.shiftKey ? this.redo() : this.undo();
                        } else {
                            this.redo();
                        }
                        e.preventDefault();
                        return;
                    }
                    if (inField) return;
                    switch (lowerKey) {
                        case 'p': this.toggleImmersive(); e.preventDefault(); break;  // 聚焦模式
                        case 'd': this.duplicate(); e.preventDefault(); break;
                        case 'c': this.copyNode(); break;
                        case 'x': this.cutNode(); break;
                        case 'v':
                            if (e.shiftKey) this.pasteStyle(); else this.pasteInto('');
                            break;
                    }
                    return;
                }
                if (inField) return;
                if (e.key === 'Delete' || e.key === 'Backspace') {
                    // 防误删保护：删除键只在画布转发或声明了 data-wb-keyscope 的区域持有焦点时响应；
                    // 焦点在 body、按钮、输入控件或检查器/弹层内一律不删节点。
                    var inKeyscope = fromCanvas || !!(ae && ae.closest && ae.closest('[data-wb-keyscope]'));
                    var inNonCanvas = !fromCanvas && !!(ae && (
                        ae.tagName === 'BUTTON' || ae.tagName === 'TRIX-EDITOR' ||
                        ae.tagName === 'SUMMARY' || ae.tagName === 'A' ||
                        (ae.closest && ae.closest('#wb-inspector, .wb-modal, #wb-media-modal, dialog[open], [role="dialog"]'))
                    ));
                    if (inKeyscope && !inNonCanvas) { this.deleteSelected(); e.preventDefault(); }
                } else if (e.key === 'Escape') {
                    if (typeof this.exitMultiSelection === 'function' && this.exitMultiSelection()) {
                        e.preventDefault();
                        return;
                    }
                    var parent = this.findParent(this.selectedId);
                    if (parent) this.select(parent.id);
                } else if (e.key === 'ArrowUp' || e.key === 'ArrowDown') {
                    if (!this.selectedId) return;
                    var direction = e.key === 'ArrowUp' ? -1 : 1;
                    if (e.altKey) {
                        this.moveNodeOrder(this.selectedId, direction);
                        e.preventDefault();
                        return;
                    }
                    var current = this.findLocation(this.selectedId);
                    if (current) {
                        var nextIndex = current.index + direction;
                        var siblings = (current.parent ? current.parent.children : this.doc.root) || [];
                        if (nextIndex >= 0 && nextIndex < siblings.length) {
                            this.select(siblings[nextIndex].id, { scroll: false });
                            e.preventDefault();
                        }
                    }
                }
            },

            init() {
                var self = this;
                installBridgeChannel();
                installGeometryRuler();
                // 不再强制包裹「页面主体」容器：骨架由 settings 层稳定
                //（structure/版心/主题），正文顶级 Section 平铺是一等形态，
                // 容器按需添加；空文档/多根文档打开即干净（不再误标 dirty）。
                // 实例的 pendingInsertTarget 在运行时是对象（见 ShortcutsThis），
                // 与接口的窄声明不同，这里是同一对象的再挂载，按接口形状断言。
                window.__wb = this as unknown as EditorInstance;
                this.registerPluginPalette();
                this.initWorkspace();
                installStageViewport(this as unknown as EditorInstance);
                this.setDevice(this.device);
                this.initPreviewControls();
                this.renderPalette();
                this.renderTree();
                this.bindStateControls();
                this.renderUI();
                // 崩溃恢复：检测未保存的本地备份（在预载媒体库之前弹出，避免遮挡）。
                this.maybeOfferBackup();
                // 宿主媒体能力（媒体库列表/选择器/缩略图解析）由应用提供；工具不内置端点。
                if (this.loadMediaList) this.loadMediaList();
                document.addEventListener('keydown', function (e) { self.onKeydown(e); });
                // 画布消息只经 bridge-channel 校验（event.source === 画布窗口、信封、令牌）。
                onCanvasMessage(function (d) {
                    if (d.type === 'wb-scroll') {
                        var scrollBox = self as unknown as { _restoringCanvasScroll?: boolean; _canvasScroll?: { x: number; y: number } };
                        var sFrame = document.getElementById('wb-canvas') as HTMLIFrameElement | null;
                        if (scrollBox._restoringCanvasScroll || (sFrame && sFrame.dataset.canvasLoading === 'true')) return;
                        scrollBox._canvasScroll = { x: Number(d.x) || 0, y: Number(d.y) || 0 };
                        return;
                    }
                    if (d.type === 'wb-bridge-ready') {
                        // 桥脚本已就绪：清 loading 并同步当前状态（首次加载与重载都走这里）。
                        var readyBox = self as unknown as {
                            _canvasBridgeAlive?: boolean;
                            _restoringCanvasScroll?: boolean;
                            _canvasScroll?: { x: number; y: number } | null;
                            _pendingScrollNodeId?: string;
                        };
                        readyBox._canvasBridgeAlive = true;
                        self.feedback?.clear('preview');
                        var bridgeFrame = document.getElementById('wb-canvas') as HTMLIFrameElement | null;
                        if (bridgeFrame) delete bridgeFrame.dataset.canvasLoading;
                        self.bindCanvasDrop();
                        self.syncPreviewControls();
                        self.markTreeSelection();
                        self.syncCanvasState();
                        var savedScroll = readyBox._canvasScroll;
                        var pendingId = readyBox._pendingScrollNodeId || '';
                        readyBox._pendingScrollNodeId = '';
                        if (savedScroll && (savedScroll.x > 0 || savedScroll.y > 0)) {
                            postToCanvas('wb-restore-scroll', { x: savedScroll.x, y: savedScroll.y });
                        }
                        if (pendingId && typeof self.scrollCanvasToNode === 'function') {
                            self.scrollCanvasToNode(pendingId);
                        }
                        var releaseScroll = function () { readyBox._restoringCanvasScroll = false; };
                        if (typeof requestAnimationFrame === 'function') {
                            requestAnimationFrame(function () { requestAnimationFrame(releaseScroll); });
                        } else {
                            setTimeout(releaseScroll, 0);
                        }
                        return;
                    }
                    if (self.immersive) return;
                    if (d.type === 'wb-select' && d.id) { self.select(String(d.id), { scroll: false, additive: !!(d.shiftKey || d.ctrlKey || d.metaKey) }); return; }
                    // 结构槽位（页眉 / 页脚）：桥接层把「点到了槽位区域」单独上报，
                    // 它没有对应的 AST 节点，走 select() 只会得到一次查不到的静默失败。
                    if (d.type === 'wb-slot-select') { self.selectSlotFrame(d); return; }
                    if (d.type === 'wb-slot-edit') {
                        var host = getHost() as { slotFacts?: (wb: unknown, slot: unknown) => { editURL?: string } | null };
                        var facts = host.slotFacts ? host.slotFacts(self, d) : null;
                        if (facts && facts.editURL) {
                            var targetURL = facts.editURL;
                            if (self.saveState === 'dirty' && window.WBUI && typeof window.WBUI.confirm === 'function') {
                                window.WBUI.confirm(wbText('wbSys225', '当前页面有未保存修改，确定离开并编辑该结构模板？'), function () {
                                    window.location.href = targetURL;
                                }, { title: wbText('wbSys226', '编辑结构模板'), ok: wbText('wbSys227', '前往编辑') });
                            } else {
                                window.location.href = targetURL;
                            }
                        }
                        return;
                    }
                    if (d.type === 'wb-slot-configure') {
                        (window as unknown as { __wbPendingSlotFocus?: string }).__wbPendingSlotFocus = String(d.slot || '');
                        (self as unknown as { showPanel(v: string): void }).showPanel('settings');
                        return;
                    }
                    if (d.type === 'wb-insert-here' && d.id) {
                        // 画布「+ 插入组件」浮标：目标是容器则插入其内部，否则插到其后。
                        var node = self.findNode(String(d.id));
                        self.pendingInsertTarget = {
                            id: String(d.id),
                            placement: node && self.isInsideTarget(node) ? 'inside' : 'after'
                        };
                        self.showLibrary();
                        return;
                    }
                    if (d.type === 'wb-set-tracks' && typeof d.id === 'string' && typeof d.tracks === 'string') {
                        if (self.device !== d.device || d.docRev !== (self as unknown as {_bridgeDocRev?:number})._bridgeDocRev) return;
                        splitContainer(self as unknown as EditorInstance,d.id,'tracks',d.tracks);
                        return;
                    }
                    if (d.type === 'wb-canvas-drop' && d.nodeID) {
                        if ((d.placement === 'left' || d.placement === 'right') && d.targetID) {
                            dropBeside(self as unknown as EditorInstance, String(d.targetID), d.placement, String(d.nodeID));
                            return;
                        }
                        // 画布内元素拖动重排：桥接已算好落点，容器中带按内部插入。
                        var t = d.targetID ? self.findNode(String(d.targetID)) : null;
                        var placement = String(d.placement || 'after') as 'before' | 'after' | 'inside';
                        if (t && self.isInsideTarget(t) && d.inMiddle) placement = 'inside';
                        if (!t) return;
                        self.moveNode(String(d.nodeID), String(d.targetID || ''), placement);
                        return;
                    }
                    if (d.type === 'wb-drop-component') {
                        // 组件库 / 预设拖入画布（sandbox 后由桥脚本在 iframe 内算出落点）。
                        var presetID = typeof d.presetID === 'string' ? d.presetID : '';
                        if (presetID) {
                            var preset = self.presetList().filter(function (x) { return self.presetIdentity(x) === presetID; })[0];
                            if (preset) self.insertPreset(preset);
                            return;
                        }
                        var itemType = typeof d.itemType === 'string' ? d.itemType : '';
                        if (!itemType) return;
                        var transfer = { getData: function (k: string) { return k === 'application/x-wb-block' ? String(d.blockID || '') : ''; } } as unknown as DataTransfer;
                        var item = self.resolveDropItem(itemType, transfer);
                        if (!item) return;
                        var targetID = typeof d.targetID === 'string' ? d.targetID : '';
                        if (targetID) {
                            var targetNode = self.findNode(targetID);
                            var isContainer = !!targetNode && self.isInsideTarget(targetNode);
                            var dropPlacement: 'before' | 'after' | 'inside' = isContainer && d.inMiddle ? 'inside' : (d.placement === 'before' ? 'before' : 'after');
                            self.insertComponent(item, targetID, d.placement === 'left' || d.placement === 'right' ? d.placement : dropPlacement);
                        } else {
                            self.insertComponent(item);
                        }
                        return;
                    }
                    if (d.type === 'wb-patch-miss' && d.id) {
                        // 局部回写目标已不在画布文档中：整页刷新收敛。
                        self.refreshCanvas();
                        return;
                    }
                    // 正文只定位内容面板，禁止把富 HTML 压成画布纯文本。
                    if (d.type === 'wb-open-text-panel' && typeof d.id === 'string') {
                        var textNode = self.findNode(d.id);
                        if (!textNode || textNode.type !== 'core.text' || textNode.locked || self.selectedSlot) return;
                        self.tab = 'content';
                        requestTextPanelFocus(self, textNode);
                        self.select(textNode.id, { scroll: false });
                        return;
                    }
                    // ===== 画布直改：双击编辑文本回写 =====
                    if (d.type === 'wb-edit-text' && d.id) {
                        var textTarget = self.findNode(String(d.id));
                        if (!textTarget || textTarget.type === 'core.text' || typeof d.text !== 'string') return;
                        // 文本字段映射：按组件类型回写对应文本 prop。
                        var textField = self.textFieldOf(textTarget.type);
                        if (textField) {
                            self.snapshot();
                            textTarget.props = textTarget.props || {};
                            textTarget.props[textField] = d.text.slice(0, 2000);
                            unbindBoundProp(textTarget, textField);
                            self.saveState = 'dirty';
                            self.backupDoc();
                            self.invalidateInspector();
                            self.showEditPanel();
                            self.renderTree(); self.refreshCanvas(); self.renderUI();
                        }
                        return;
                    }
                    // ===== 画布直改：表格字段回写（标题 / 表头 / 单元格） =====
                    // 字段路径由组件模板的 data-wb-field 给出，桥接层只负责手势，
                    // 落属性的判据（空表头/越界/长度上限）在 applyCanvasField 一处。
                    if (d.type === 'wb-edit-field' && d.id && typeof d.field === 'string') {
                        if (typeof d.value !== 'string') return;
                        self.applyCanvasField(String(d.id), d.field, d.value);
                        return;
                    }
                    // ===== 画布直改：右键菜单/快捷条操作 =====
                    if (d.type === 'wb-ctx' && d.id) {
                        self.handleCanvasCtx(String(d.id), String(d.op || ''), String(d.value || ''));
                        return;
                    }
                    // 几何控制器在画布桥内运行，模型操作/提交/批量命令经消息回父页。
                    if (d.type === 'wb-context-menu') {
                        document.getElementById('wb-alert')?.classList.toggle('is-menu-open', d.open === true);
                        return;
                    }
                    if (d.type === 'wb-editor-op') { self.applyBridgeEditorOp(d); return; }
                    if (d.type === 'wb-geometry-commit') { self.applyBridgeGeometryCommit(d); return; }
                    if (d.type === 'wb-batch-op') { self.applyBridgeBatchOp(d); return; }
                });
                var search = document.querySelector<HTMLInputElement>('#wb-navigator .wb-search');
                if (search) search.addEventListener('input', function () {
                    // 回调里 TS 不保留外层收窄，断言不改变运行的取值路径。
                    self.filter = search!.value;
                    self.renderTree();
                });
                // 结构树搜索的展开/收起（语料 #1-034）：收起态只留放大镜按钮，
                // 点它或按 / 展开并聚焦；Esc 收起，失焦且无输入时也收起。
                var treeSearch = document.querySelector<HTMLElement>('[data-wb-tree-search]');
                var treeToggle = treeSearch ? treeSearch.querySelector<HTMLButtonElement>('.wb-tree-search-toggle') : null;
                if (treeSearch && treeToggle && search) {
                    var setTreeSearchOpen = function (open: boolean) {
                        treeSearch!.classList.toggle('is-open', open);
                        treeToggle!.setAttribute('aria-expanded', open ? 'true' : 'false');
                        if (open) { search!.focus(); }
                    };
                    treeToggle.addEventListener('click', function () {
                        setTreeSearchOpen(!treeSearch!.classList.contains('is-open'));
                    });
                    search.addEventListener('keydown', function (e) {
                        if (e.key === 'Escape') {
                            // 有内容时先清空并保持展开，避免一次按键丢掉搜索词。
                            if (search!.value) { search!.value = ''; self.filter = ''; self.renderTree(); }
                            else { setTreeSearchOpen(false); }
                            e.stopPropagation();
                        }
                    });
                    search.addEventListener('blur', function () {
                        if (!search!.value) { setTreeSearchOpen(false); }
                    });
                    // 斜杠快捷键：不在输入控件内时按下即展开并聚焦（与常见编辑器一致）。
                    document.addEventListener('keydown', function (e) {
                        if (e.key !== '/' || e.ctrlKey || e.metaKey || e.altKey) return;
                        var ae = document.activeElement as HTMLElement | null;
                        var inField = ae && (ae.tagName === 'INPUT' || ae.tagName === 'TEXTAREA' || ae.tagName === 'SELECT'
                            || ae.tagName === 'TRIX-EDITOR' || ae.isContentEditable
                            || (ae.closest && ae.closest('.wbs, trix-editor')));
                        if (inField) return;
                        // 结构树收起时先把它露出来，再展开搜索。
                        if (treeSearch!.closest('.is-hidden')) { self.toggleNavigator(true); }
                        setTreeSearchOpen(true);
                        e.preventDefault();
                    });
                }
                // 页签名称与 DOM 同源，避免新增页签落回内容面板。
                var tabButtons = document.querySelectorAll<HTMLElement>('.wb-tabs [data-tab]');
                tabButtons.forEach(function (button) {
                    button.addEventListener('click', function () {
                        const nextTab = button.dataset.tab as string;
                        const retry = document.querySelector('#inspector-panel > .wb-empty[role=status]');
                        if (self.tab !== nextTab || retry) {
                            self.tab = nextTab;
                            self.syncInspector(retry ? undefined : 'tab');
                        }
                        // 切到动效页签就把选中元素的动效重播一遍，否则作者只能看到 view() 的末帧。
                        if (self.tab === 'motion') self.replayCanvasMotion();
                    });
                });
                // 标尺与网格步长控件在父页工具栏，几何控制器在画布桥内：经消息转发命令。
                var rulerToggleBtn = document.getElementById('wb-ruler-toggle');
                if (rulerToggleBtn) rulerToggleBtn.addEventListener('click', function () { postToCanvas('wb-geometry-command', { op: 'ruler-toggle' }); });
                var rulerStepEl = document.getElementById('wb-ruler-step') as HTMLInputElement | null;
                if (rulerStepEl) {
                    const stepInput = rulerStepEl;
                    stepInput.addEventListener('change', function () { postToCanvas('wb-geometry-command', { op: 'ruler-step', value: stepInput.value }); });
                }
                var back = document.getElementById('wb-back-library');
                if (back) back.addEventListener('click', function () { self.showLibrary(); });
                var libSearch = document.getElementById('wb-library-search') as HTMLInputElement | null;
                if (libSearch) libSearch.addEventListener('input', function () {
                    self.libraryFilter = libSearch!.value;
                    self.renderPalette();
                });
                const library = document.getElementById('wb-panel-library');
                library?.addEventListener('wbui:tabs-change', event => {
                    if ((event as CustomEvent).detail.root === library) self.renderPalette();
                });
                if (this.initMediaPicker) this.initMediaPicker();
                // 按钮 id → 动作表：下面按 Object.keys 遍历，键按字符串消费。
                var controls: Record<string, () => void> = {
                    'wb-device-desktop': function () { self.setDevice('desktop'); },
                    'wb-device-tablet': function () { self.setDevice('tablet'); },
                    'wb-device-mobile': function () { self.setDevice('mobile'); },
                    'wb-save-draft': function () { self.saveDraft(); },
                    'wb-publish': function () { self.buildAndPublish(); },
                    'wb-undo': function () { self.undo(); },
                    'wb-redo': function () { self.redo(); }
                };
                Object.keys(controls).forEach(function (id) {
                    var button = document.getElementById(id);
                    if (button) button.addEventListener('click', controls[id]);
                });
                document.querySelectorAll<HTMLElement>('[data-wb-set-device]').forEach(function (pill) {
                    pill.addEventListener('click', function () {
                        var dev = pill.dataset.wbSetDevice;
                        if (dev === 'desktop' || dev === 'tablet' || dev === 'mobile') {
                            self.setDevice(dev);
                        }
                    });
                });
                // 画布加载后下发新令牌并同步状态（sandbox 后不读取 contentDocument）。
                var frame = document.getElementById('wb-canvas');
                if (frame instanceof HTMLIFrameElement) {
                    const loaded = () => {
                        document.getElementById('wb-alert')?.classList.remove('is-menu-open');
                        // 只在文档加载完且当前握手重试耗尽时报警。局部预览降级期间不报错。
                        sendBridgeInit(() => {
                            if (!self._canvasTimer && !frame?.dataset.canvasLoading) {
                                self.feedback?.fail('preview', wbText('wbPreviewRetry', '画布未响应，请检查网络和页面内容后重试。'));
                            }
                        });
                        delete (frame as HTMLIFrameElement).dataset.canvasLoading;
                        self.bindCanvasDrop();
                        self.syncPreviewControls();
                        self.markTreeSelection();
                        self.syncCanvasState();
                    };
                    frame.addEventListener('load', loaded);
                }
                sendBridgeInit();
                this.syncCanvasState();
            },
            toggleImmersive() { this.setPreviewMode(!this.immersive); }
};
