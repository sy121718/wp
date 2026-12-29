import { arrangeProperties, bindPropertyTools, updatePropertyTools } from './controls/properties.js';
import { inputToStore } from './controls/datetime.js';
import { catalogError } from './controls/catalog-controls.js';
import { canEditInspectorFields, geometryField, commitGeometryEdit } from '../geometry-inspector.js';
// editor/methods/inspector.js — 检查器面板与事件接线（docs/09 §3 拆分）。
// 方法以 `this` 互调，由 index.js 用 Object.assign 合并为同一个 workbench 实例。
// 控件函数已按功能拆分到 methods/controls/*（base/color/corners/spacing/media/text/repeater/misc）。
import { showPanelMessage, meta, getHost, morphHTML, wbLinkedPatch, controlLabel } from '../core.js';
import { wbText } from '../i18n.js';
import { cardCollectionPatch } from './controls/field-source.js';
import { loadCollections, fillInspectorSlots, renderInspectorExtras, sectionFor, pruneInspectorSections, flattenSoleSection } from './controls/misc.js';
import { attachDynamicBindings } from './controls/dynamic-binding.js';
import { inspectorTabOf } from '../experience.js';
import { renderActionTargets, renderButtonTargets } from '../actions.js';
import type { InspectorContext } from '../actions.ts';
import { clearFieldError, fieldContract, fieldContractError, showFieldError } from './controls/base.js';
import { get, set, unbindBoundProp } from './controls/base.js';
import { bindColumnFields } from './controls/columns.js';
import type { ControlContext } from './controls/base.ts';
import { upgradeNativeSelects, renderFieldHints, refreshFieldHints } from './controls/selects.js';
import type { ComponentNode } from '../contracts.ts';
import type { EditorInstance } from '../instance.ts';

/** 宿主提供的检查器扩展：片段渲染与菜单项创建（EditorHost 索引签名下的实际形状）。 */
interface NavigationItem {
    id?: string;
    label?: string;
    title?: string;
}

interface InspectorHost {
    fetchInspector(wb: EditorInstance, node: ComponentNode, reason?: 'tab'): Promise<string> | string;
    createNavigation(
        wb: EditorInstance,
        item: { title: string; path: string; kind: string },
    ): Promise<NavigationItem | null> | NavigationItem | null;
}

/** 检查器面板根：除常规 HTMLElement 外，运行时还挂了 focusout / composition 处理器字段。 */
type InspectorPanel = HTMLElement & {
    onfocusout: ((this: GlobalEventHandlers, ev: FocusEvent) => void) | null;
    oncompositionstart: ((this: GlobalEventHandlers, ev: CompositionEvent) => void) | null;
    oncompositionend: ((this: GlobalEventHandlers, ev: CompositionEvent) => void) | null;
};

// 图片 error 不冒泡。复用同一捕获监听器，面板重绘后不重复注册，也能在失效时解绑。
function markInspectorImageError(e: Event): void {
    const img = e.target;
    if (img instanceof HTMLImageElement && img.isConnected) {
        img.classList.add('is-empty');
        img.title = wbText('wbSys186', '图片加载失败，请检查地址或稍后重试');
    }
}

/** 被提交的字段元素：表单控件成员与带 data-wb-path 的包裹元素共用的并集形状。 */
interface FieldElement extends HTMLElement {
    type: string;
    value: string;
    /** 仅 checkbox 有；读之前先判断 type。 */
    checked?: boolean;
    validity?: ValidityState | null;
}

/**
 * 本模块方法的实现签名（节点/面板形状与实例接口的窄声明不同）：
 * 片段端点实际收面板元素、编排入口收控件上下文、创建菜单项走宿主扩展。
 *
 * 必须列全本模块的方法：漏列的方法不会从 EditorInstance 的 Omit 里剔除，
 * 实例装配时会被认为「没人实现它」。
 */
interface InspectorOverrides {
    invalidateInspector(): void;
    fetchInspectorPanel(node: ComponentNode, panel: Element, done: () => void, reason?: 'tab'): void;
    arrangeInspector(ctx: ControlContext): void;
    bindInspector(): void;
    refreshFieldHints(): void;
    applyLinkedFields(changedPath: string): boolean;
    syncInspector(reason?: 'tab'): void;
}

/** 内部状态的实际形状：_inspectorNode 运行时是「上回渲染的节点对象或 null」，接口里声明为 string。 */
interface InspectorState {
    _inspectorNode: ComponentNode | null;
}

/** 方法体里的 this：实例 + 本模块的宽签名 + 宿主注入的工程上下文（无工程时返回空）。 */
type InspectorThis = Omit<EditorInstance, keyof InspectorOverrides | '_inspectorNode'> & InspectorOverrides & InspectorState & {
    contextProjectId?: () => string | null;
};

interface TextFocusRequest {
    doc: EditorInstance['doc'];
    node: ComponentNode;
    device: EditorInstance['device'];
}
const textFocusRequests = new WeakMap<object, TextFocusRequest>();

export function requestTextPanelFocus(self: Pick<EditorInstance, 'doc' | 'device'>, node: ComponentNode): void {
    textFocusRequests.set(self, {doc: self.doc, node: node, device: self.device});
}

function enhanceSyncGroupField(ctx: ControlContext): void {
    const input = ctx.panel.querySelector<HTMLInputElement>('input[data-wb-path="advanced.syncGroup"]');
    if (!input) return;
    const field = input.closest<HTMLElement>('.wb-field');
    if (!field) return;
    const groups = new Set<string>();
    const byGroup = new Map<string, string[]>();
    ctx.self.walk(ctx.self.doc.root, node => {
        const adv = node.props?.advanced as { syncGroup?: unknown } | undefined;
        const g = typeof adv?.syncGroup === 'string' ? adv.syncGroup.trim() : '';
        if (!g) return;
        groups.add(g);
        const list = byGroup.get(g) || [];
        const label = node.name || controlLabel(String(node.type).replace('core.', '')) || node.id;
        list.push(label + ' · ' + node.id);
        byGroup.set(g, list);
    });
    const listId = 'wb-sync-groups-' + ctx.node.id;
    let dl = field.querySelector<HTMLDataListElement>('datalist');
    if (!dl) {
        dl = document.createElement('datalist');
        dl.id = listId;
        field.appendChild(dl);
    }
    dl.replaceChildren();
    groups.forEach(g => {
        const opt = document.createElement('option');
        opt.value = g;
        dl!.appendChild(opt);
    });
    input.setAttribute('list', listId);
    let peers = field.querySelector<HTMLElement>('.wb-sync-peers');
    if (!peers) {
        peers = document.createElement('p');
        peers.className = 'wb-field-hint wb-sync-peers';
        field.appendChild(peers);
    }
    const updatePeers = () => {
        const g = input.value.trim();
        const members = g ? (byGroup.get(g) || []).filter(m => !m.endsWith(' · ' + ctx.node.id)) : [];
        if (members.length) {
            peers!.textContent = wbText('wbSyncPeers', '同组联动：') + members.join('、');
            peers!.hidden = false;
        } else if (groups.size > 0 && !g) {
            peers!.textContent = wbText('wbSyncSuggest', '可选已有组：') + Array.from(groups).join('、');
            peers!.hidden = false;
        } else {
            peers!.textContent = '';
            peers!.hidden = true;
        }
    };
    updatePeers();
    input.addEventListener('input', updatePeers);
}

export const inspectorMethods = {
            // 撤销替换了节点对象：先废止请求与旧控件，再读取新快照。
            invalidateInspector(): void {
                this._inspectorReq = (this._inspectorReq || 0) + 1;
                var panel = document.getElementById('inspector-panel') as InspectorPanel | null;
                if (!panel) return;
                panel.removeAttribute('aria-busy');
                panel.onchange = null;
                panel.oninput = null;
                panel.onfocusout = null;
                panel.oncompositionstart = null;
                panel.oncompositionend = null;
                panel.onclick = null;
                panel.removeEventListener('error', markInspectorImageError, true);
                const tools=panel.parentElement?.querySelector<HTMLElement>('.wb-prop-tools');
                if(tools) tools.hidden=true;
                panel.replaceChildren();
                this._inspectorNode = null;
            },
            // 说明：面板/结构树/设置的 HTML 全部由服务端渲染（fragments/*），客户端只做
            // 「值回写 + 事件委托」。
            // fetchInspectorPanel 拉取服务端渲染的面板片段并填入面板（done 回调在片段就绪后执行）。
            fetchInspectorPanel(node: ComponentNode, panel: Element, done: () => void, reason?: 'tab'): void {
                var self = this;
                // 请求序号：快速切换页签/节点时丢弃过期响应（否则后发先至会显示错页签内容）。
                var seq = (this._inspectorReq = (this._inspectorReq || 0) + 1);
                // 检查器片段由宿主端点渲染（组件 schema、工程实体选项与文案都属于应用）。
                // 局部变量仍是同一个宿主对象：方法调用保持原接收者，不改运行时语义。
                var host = getHost() as unknown as InspectorHost;
                panel.setAttribute('aria-busy', 'true');
                Promise.resolve(host.fetchInspector(self as unknown as EditorInstance, node, reason)).then(function (html) {
                    if (seq !== self._inspectorReq) return;   // 过期响应：丢弃
                    panel.removeAttribute('aria-busy');
                    // morph 前记录分组开合态与正在聚焦的同路径输入控件：
                    // arrangeInspector / hoistContentPanels 移动 DOM 子树会导致浏览器自动失焦，
                    // 且客户端增强可能改写分组 open，需在 morph + done 编排完成后精确恢复。
                    var prevSections = new Map<string, boolean>();
                    if (panel.querySelectorAll) {
                        Array.prototype.forEach.call(panel.querySelectorAll('details.wb-inspector-group[data-wb-section]'), function (d: HTMLDetailsElement) {
                            var key = d.getAttribute('data-wb-section');
                            if (key) prevSections.set(key, d.dataset.beforeSearch === undefined ? !!d.open : d.dataset.beforeSearch === 'true');
                        });
                    }
                    var activeEl = (typeof document !== 'undefined' ? document.activeElement : null) as HTMLElement | null;
                    var activePath = '';
                    let columnDraft: {value:string; saved:string} | undefined;
                    var selStart: number | null = null;
                    var selEnd: number | null = null;
                    var selDir: 'forward' | 'backward' | 'none' | null = null;
                    if (activeEl && panel.contains && panel.contains(activeEl) && activeEl.getAttribute) {
                        activePath = activeEl.getAttribute('data-wb-path') || '';
                        // 列数输入框与保存路径分离。上一端返回的检查器不能中断正在输入的下一端。
                        if (activeEl.dataset?.wbColumnNode === node.id) {
                            const carrier = activeEl.closest('.wb-column-field')?.querySelector<HTMLInputElement>('input[data-wb-path]');
                            if (carrier?.dataset.wbPath) {
                                activePath = carrier.dataset.wbPath;
                                columnDraft = {value:(activeEl as HTMLInputElement).value, saved:carrier.value};
                                // DOM 搬移也会产生 change / blur，不能把它当作用户确认。新控件由 bindColumnFields 重绑。
                                activeEl.onchange = null;
                                activeEl.onblur = null;
                            }
                        }
                        if (activePath) {
                            try {
                                var textEl = activeEl as HTMLInputElement | HTMLTextAreaElement;
                                if (typeof textEl.selectionStart === 'number' && typeof textEl.selectionEnd === 'number') {
                                    selStart = textEl.selectionStart;
                                    selEnd = textEl.selectionEnd;
                                    selDir = textEl.selectionDirection;
                                }
                            } catch (e) { /* type=number 等不支持选区读取 */ }
                        }
                    }
                    // morph 替换：未变节点（输入框/展开的分组）原地保留，滚动位置与焦点不复位。
                    morphHTML(panel, html);
                    if (done) {
                        // done 里的增强渲染（slot 填充/手写面板/事件绑定）异常必须单独兜底：
                        // 否则会被下方 catch 捕获并把面板覆盖成「加载失败」，掩盖真实原因。
                        try { done(); } catch (e) {
                            console.error('[workbench] 检查器增强渲染失败', e);
                            var notice = document.createElement('p');
                            notice.className = 'wb-empty';
                            notice.setAttribute('role', 'alert');
                            notice.textContent = wbText('wbSys187', '部分编辑控件加载失败，请刷新页面后重试。');
                            panel.prepend(notice);
                        }
                    }
                    if (prevSections.size > 0 && panel.querySelectorAll) {
                        Array.prototype.forEach.call(panel.querySelectorAll('details.wb-inspector-group[data-wb-section]'), function (d: HTMLDetailsElement) {
                            if (d.classList && d.classList.contains('is-static')) return;
                            var key = d.getAttribute('data-wb-section');
                            if (!key || !prevSections.has(key)) return;
                            // 搜索期间只保存用户的开合选择，让匹配的分组保持展开。
                            if (d.dataset.beforeSearch !== undefined) d.dataset.beforeSearch = String(prevSections.get(key));
                            else d.open = prevSections.get(key)!;
                        });
                    }
                    if (activePath && !textFocusRequests.has(self) && panel.querySelector) {
                        var nextActive = panel.querySelector<HTMLElement>('[data-wb-path="' + activePath.replace(/"/g, '') + '"]');
                        if (columnDraft && nextActive) {
                            const count = nextActive.closest('.wb-column-field')?.querySelector<HTMLInputElement>('[data-wb-column-device]');
                            if (!count || count.disabled || count.closest('[hidden]') ||
                                (nextActive as HTMLInputElement).value !== columnDraft.saved) return;
                            count.value = columnDraft.value;
                            nextActive = count;
                        }
                        if (nextActive && !(nextActive as HTMLInputElement).disabled) {
                            if (document.activeElement !== nextActive && typeof nextActive.focus === 'function') {
                                try { nextActive.focus({ preventScroll: true }); } catch (e) { nextActive.focus(); }
                            }
                            if (selStart !== null && selEnd !== null) {
                                try {
                                    var nextText = nextActive as HTMLInputElement | HTMLTextAreaElement;
                                    if (typeof nextText.setSelectionRange === 'function') {
                                        nextText.setSelectionRange(selStart, selEnd, selDir || undefined);
                                    }
                                } catch (e) { /* 非文本选区控件安全跳过 */ }
                            }
                        }
                    }
                }).catch(function () {
                    if (seq !== self._inspectorReq) return;
                    panel.removeAttribute('aria-busy');
                    const tools = panel.parentElement?.querySelector<HTMLElement>('.wb-prop-tools');
                    if (tools) tools.hidden = true;
                    showPanelMessage(panel, wbText('wbSys188', '面板加载失败'), () => {
                        if (panel.isConnected && seq === self._inspectorReq && node.id === self.selectedId) {
                            self.syncInspector(reason);
                        }
                    });
                });
            },
            arrangeInspector(ctx: ControlContext): void {
                var panel = ctx.panel;
                var tab = this.tab;
                Array.from(panel.querySelectorAll<HTMLElement>('[data-wb-section]')).forEach(function (group) {
                    var section = group.dataset.wbSection;
                    if (section === 'collection' || section === 'data') {
                        var summary = group.querySelector('summary');
                        if (summary) summary.textContent = wbText('wbSys189', '数据源');
                    }
                    Array.from(group.children as HTMLCollectionOf<HTMLElement>).forEach(function (field) {
                        if (field.tagName === 'SUMMARY') return;
                        var input = field.matches('[data-wb-path]') ? field : field.querySelector<HTMLElement>('[data-wb-path]');
                        var path = field.dataset.wbSlot || (input && input.dataset.wbPath) || '';
                        // 商品列表内容页直接复用布局页的列数控件，始终只有一个可提交的值载体。
                        const productCount = tab === 'content' && ctx.node.type === 'core.productList' &&
                            section === 'layout' && ctx.node.props?.layout !== 'list' && field.querySelector('.wb-column-field');
                        var destination = productCount ? 'content' : inspectorTabOf(section || '', path);
                        if (destination === inspectorTabOf(section || '')) return;
                        var labels: Record<string, string> = { logic: wbText('wbOptTrigger', '触发器'), layout: wbText('wbSys190', '尺寸与布局'), motion: wbText('wbSys191', '动效与交互'), style: wbText('wbSys192', '基础样式'), content: wbText('wbSys193', '内容') };
                        var target = sectionFor(ctx, destination, labels[destination]);
                        target.open = true;
                        target.appendChild(field);
                    });
                });
                panel.querySelectorAll<HTMLElement>('[data-wb-section]').forEach(function (group) {
                    if (inspectorTabOf(group.dataset.wbSection || '') !== tab || group.children.length < 2) group.remove();
                });
            },
            bindInspector(): void {
                var panel = document.getElementById('inspector-panel') as InspectorPanel | null;
                if (!panel) return;
                var self = this;
                var boundNode = self.findNode(self.selectedId);
                var composing = new WeakSet<Element>();
                function setPath(path: string, value: unknown): void {
                    var node = self.findNode(self.selectedId) as unknown as Record<string, unknown> | null;
                    if (!node) return;
                    var parts = ('props.' + path).split('.');
                    var target: Record<string, unknown> = node;
                    for (var i = 0; i < parts.length - 1; i++) {
                        if (!target[parts[i]]) target[parts[i]] = {};
                        target = target[parts[i]] as Record<string, unknown>;
                    }
                    target[parts[parts.length - 1]] = value;
                }
                // 数值字段的上下界取服务端渲染的 min/max 属性（与组件 ct tag 同源）。
                // 用户手打 "10" 会先产生 "1"，越界中间态若立即落盘，预览编译就整页 422；
                // 所以输入的中间态只留在输入框里，失焦（或 change）时夹到边界再提交。
                function numberBounds(el: FieldElement): { min: number; max: number } {
                    var min = parseFloat(el.getAttribute('min') || '');
                    var max = parseFloat(el.getAttribute('max') || '');
                    return {
                        min: Number.isFinite(min) ? min : -Infinity,
                        max: Number.isFinite(max) ? max : Infinity,
                    };
                }
                function clampNumber(el: FieldElement, value: number): number {
                    var b = numberBounds(el);
                    return value < b.min ? b.min : (value > b.max ? b.max : value);
                }
                let collectionRevision = 0;
                function commit(el: FieldElement, numericInput?: boolean, patch?: NonNullable<ReturnType<typeof cardCollectionPatch>>): void {
                    if (!boundNode || self.selectedId !== boundNode.id || !panel!.contains(el)) return;
                    if (composing.has(el)) return;
                    // 锁定节点只读：字段已 disabled，这里再兜一层（程序化派发的 change 也要拦住）。
                    if ((el as HTMLInputElement).disabled) return;
                    // 原生 select 的程序化更改与直接点击分段共用同一个选中态。
                    if (el.tagName === 'SELECT') {
                        el.closest('.wb-field-seg')?.querySelectorAll<HTMLElement>('[data-wb-seg-value]').forEach(button => {
                            const on = button.dataset.wbSegValue === el.value;
                            button.classList.toggle('is-active', on);
                            button.setAttribute('aria-checked', String(on));
                        });
                    }
                    const path = el.getAttribute('data-wb-path');
                    if (!path) return;
                    const liveNode = self.findNode(boundNode.id);
                    if (!liveNode || !canEditInspectorFields(self as unknown as EditorInstance, liveNode, ['props.' + path])) return;
                    var kind = el.getAttribute('data-wb-kind') || 'text';
                    var value: unknown;
                    if (el.type === 'checkbox') { value = el.checked; }
                    else if (kind === 'number') {
                        // 不改写正在输入的空值、负号、小数或 IME 中间态。
                        // 清空在结束编辑时仍沿用原有空字符串语义，由现有校验决定是否合法。
                        if (el.validity && el.validity.badInput) return;
                        if (numericInput && el.value === '') return;
                        value = el.value === '' ? '' : Number(el.value);
                        if (value !== '' && !Number.isFinite(value)) return;
                        if (typeof value === 'number') {
                            var clamped = clampNumber(el, value);
                            if (clamped !== value) {
                                // 还在打字：别把越界值写进文档，等结束编辑再夹。
                                if (numericInput) return;
                                value = clamped;
                                el.value = String(clamped);
                            }
                        }
                        // input 已同步的值不再因 change / focusout 重复入历史。
                        if (get({ node: self.findNode(boundNode.id)! } as ControlContext, 'props.' + path) === value) return;
                    }
                    else if (kind === 'datetime') {
                        if (el.validity && el.validity.badInput) return;
                        value = inputToStore(el.value);
                    }
                    else if (kind === 'mediaList') { value = (el.value as string).split('\n').map(function (s) { return s.trim(); }).filter(Boolean); }
                    else if (kind === 'multientityref') {
                        // 勾选项拼成逗号分隔 id 串（EDT-007）：与手写格式一致，
                        // 存储格式与构建期解析都不动，换的只是编辑方式。
                        var picked: Array<string | null> = [];
                        Array.prototype.slice.call(el.querySelectorAll<HTMLInputElement>('input[data-wb-ref]')).forEach(function (box) {
                            if (box.checked) picked.push(box.getAttribute('data-wb-ref'));
                        });
                        value = picked.join(',');
                    }
                    else if (kind === 'rangelist') {
                        // 逐行拼回 `a-b,c-d,N+`：上限留空即「以上」。
                        // 起值为空的行直接跳过 —— 那是作者正在输入的中间态，不该被写成档位。
                        var ranges: string[] = [];
                        var rangeRows = Array.prototype.slice.call(el.querySelectorAll<HTMLElement>('.wb-range-row')) as HTMLElement[];
                        rangeRows.forEach(function (row) {
                            var lo = row.querySelector<HTMLInputElement>('[data-wb-range="min"]');
                            var hi = row.querySelector<HTMLInputElement>('[data-wb-range="max"]');
                            var min = lo ? lo.value.trim() : '';
                            var max = hi ? hi.value.trim() : '';
                            if (!min) return;
                            ranges.push(max ? (min + '-' + max) : (min + '+'));
                        });
                        value = ranges.join(',');
                    }
                    else if (el.hasAttribute && el.hasAttribute('data-wb-numeric')) {
                        value = el.value === '' ? 0 : Number(el.value);
                        if (!Number.isFinite(value as number)) return;
                    }
                    else { value = el.value; }
                    // P2-1：字段契约前置校验。非法组合就地提示并阻止写入，
                    // 不让它进入草稿后在存草稿时才由服务端 422 打回。
                    var contract = fieldContract(boundNode, 'props.' + path, value);
                    var errorCtx: ControlContext = { panel: panel!, node: boundNode, self: self as unknown as EditorInstance };
                    const invalid = contract.error || (boundNode.type === 'core.productList' ? catalogError(path,String(value)) : '');
                    if (invalid) {
                        showFieldError(errorCtx, 'props.' + path, invalid);
                        return;
                    }
                    clearFieldError(errorCtx, 'props.' + path);
                    if (contract.normalized !== undefined) {
                        value = contract.normalized;
                        el.value = String(value);
                    }
                    if(geometryField("props."+path)){void commitGeometryEdit(self as unknown as EditorInstance,boundNode,{["props."+path]:value},(_target,proxy)=>{proxy.applyLinkedFields("props."+path);});return;}
                    // 值没变就不写历史：点别的控件会让当前输入框先失焦并补发一次
                    // change，同一个值被提交两遍就把一次动作记成两条历史，
                    // 用户要按两次撤销才回到原状。数字字段在上面已判等，
                    // 这里覆盖文本、选择、日期、列表等其余形态。
                    const sourceChange = (boundNode.type === 'core.cardstack' || boundNode.type === 'core.deckstage') && path === 'collectionSource'
                        || boundNode.type === 'core.collectionLoop' && path === 'source';
                    if (sourceChange) collectionRevision++;
                    if (liveNode) {
                        var prevValue = get({ node: liveNode } as ControlContext, 'props.' + path);
                        if (!(path === 'filterOptions' && liveNode.props?.filterOptionKey) && JSON.stringify(prevValue) === JSON.stringify(value)) return;
                    }
                    if (sourceChange && value && !patch && liveNode) {
                        const doc = self.doc, request = self._inspectorReq, rev = collectionRevision, node = liveNode;
                        const current = () => rev === collectionRevision && request === self._inspectorReq &&
                            self.doc === doc && self.selectedId === node.id && self.findNode(node.id) === node &&
                            panel!.contains(el) && el.value === value && !node.locked;
                        const reject = (message: string) => {
                            if (!current()) return;
                            el.value = String(node.props?.[path] || '');
                            window.WBUI.select?.sync(el);
                            showFieldError(errorCtx, 'props.' + path, message);
                        };
                        const failed = () => reject(wbText('wbCollection', '内容集合读取失败，请稍后重试。'));
                        void loadCollections().then(list => {
                            if (!current()) return;
                            const schema = list.find(item => item.Source === value);
                            if (!schema) { failed(); return; }
                            const plan = cardCollectionPatch(node, schema);
                            if (!plan) {
                                reject(wbText('wbFldConflict', '子组件绑定的字段在新集合中不可用，请先修改绑定。'));
                                return;
                            }
                            commit(el, false, plan);
                        }, failed);
                        return;
                    }
                    self.snapshot();
                    setPath(path, value);
                    if (boundNode.type === 'core.productList') {
                        if (path === 'filterOptions' && liveNode?.props) {
                            delete liveNode.props.filterOptionKey;
                            delete liveNode.props.filterOptionValue;
                        }
                        // 访客控件决定按需脚本和预览状态，只有局部替换会漏掉第一次启用的脚本。
                        if (['filters','toolbar','priceBounds','priceSlider','priceRanges','ratingOptions'].includes(path)) self._canvasNeedsFull = true;
                    }
                    if (patch) {
                        for (const [key, next] of Object.entries(patch.props)) setPath(key, next);
                        for (const {binding, field} of patch.edits) {
                            binding.field = field;
                            delete binding.entityType;
                        }
                        if (Object.values(patch.props).includes('')) self.setNotice(wbText('wbFldReset', '新集合缺少部分字段，已隐藏对应内容。可撤销。'));
                    }
                    var unbound = unbindBoundProp(self.findNode(boundNode.id) || boundNode, path);
                    // 字段联动（core.js WB_FIELD_LINKS）：如 button 的 action 切换后把
                    // value 归一为新动作的合法形态，避免「切动作 → 预览编译失败」。
                    var linked = self.applyLinkedFields('props.' + path);
                    self.renderTree(); self.refreshCanvas(); self.renderUI();
                    // 联动改写了其它字段或剥离了动态绑定：值输入框与绑定提示必须重渲染才能看到新状态。
                    // 形状分隔线决定「位置/颜色」两个字段是否出现，切换后必须重建面板。
                    if (unbound || linked || path === 'dataMode' || sourceChange || (boundNode.type === 'core.articleList' && path.startsWith('perView')) || path === 'layout' || path === 'displayMode' || path === 'styleEx.shapeDivider' || (boundNode.type === 'core.button' && path === 'action')) self.syncInspector(); else self.refreshFieldHints();
                }
                // 自定义宽高比：两个数字框合写同一个字符串键（"w / h"），值载体是隐藏 input，
                // 提交仍走上面那条 commit（撤销、联动、提示语义与其它字段完全一致）。
                function ratioPart(e: Event): HTMLInputElement | null {
                    var el = e.target;
                    return el instanceof HTMLInputElement && el.hasAttribute('data-wb-ratio-part') ? el : null;
                }
                function commitRatio(el: HTMLInputElement): void {
                    var group = el.closest<HTMLElement>('.wb-field-ratio');
                    var carrier = group ? group.querySelector<HTMLInputElement>('input[data-wb-path][data-wb-kind="ratio"]') : null;
                    if (!group || !carrier || carrier.disabled) return;
                    var w = group.querySelector<HTMLInputElement>('[data-wb-ratio-part="w"]');
                    var h = group.querySelector<HTMLInputElement>('[data-wb-ratio-part="h"]');
                    var wv = w ? w.value.trim() : '';
                    var hv = h ? h.value.trim() : '';
                    // 只填了一半是输入中间态：写成半截值会让编译期判非法，宁可先清空。
                    var next = (wv !== '' && hv !== '') ? (wv + ' / ' + hv) : '';
                    if (next === carrier.value) return;
                    carrier.value = next;
                    commit(carrier as unknown as FieldElement);
                }
                // 覆盖式绑定：面板 DOM 每次整块替换，避免监听器累积。
                function rangeSlider(e: Event): HTMLInputElement | null {
                    var el = e.target as HTMLInputElement | null;
                    return el && el.type === 'range' && el.classList && el.classList.contains('wb-range') ? el : null;
                }
                function pairedNumber(slider: HTMLInputElement): FieldElement | null {
                    var row = slider.closest ? slider.closest('.wb-range-row') : null;
                    return row ? row.querySelector<FieldElement>('input[data-wb-path][data-wb-kind="number"]') : null;
                }
                function syncPairedSlider(numEl: FieldElement): void {
                    var row = numEl.closest ? numEl.closest('.wb-range-row') : null;
                    var slider = row ? row.querySelector<HTMLInputElement>('input.wb-range') : null;
                    if (!slider || numEl.value === '') return;
                    var n = Number(numEl.value);
                    if (Number.isFinite(n)) slider.value = String(clampNumber(numEl, n));
                }
                panel.onchange = function (e) {
                    var part = ratioPart(e);
                    if (part) { commitRatio(part); return; }
                    var slider = rangeSlider(e);
                    if (slider) {
                        var paired = pairedNumber(slider);
                        if (paired && !slider.disabled) { paired.value = slider.value; commit(paired); }
                        return;
                    }
                    var el = e.target && (e.target as Element).closest ? (e.target as Element).closest<FieldElement>('[data-wb-path]') : null;
                    if (el && panel!.contains(el)) {
                        commit(el);
                        if (el.getAttribute('data-wb-kind') === 'number') syncPairedSlider(el);
                    }
                };
                // 数值字段不能只等 change：有效输入立即进入草稿，结束编辑只补交未同步的值。
                // 原生字段共用此入口，不在商品列表等组件内另绑一份事件。
                function numberField(e: Event): FieldElement | null {
                    var el = e.target as FieldElement | null;
                    return el && el.getAttribute && el.getAttribute('data-wb-kind') === 'number'
                        && el.hasAttribute('data-wb-path') ? el : null;
                }
                panel.oninput = function (e) {
                    // 面板更新会复用输入框，校验跟随当前选中节点，不给复用的节点叠加监听。
                    const media = e.target as HTMLInputElement | null;
                    const key = media?.getAttribute?.('data-wb-media-url');
                    if (media && key && boundNode && self.selectedId === boundNode.id) {
                        const ctx = { panel: panel!, node: boundNode, self: self as unknown as EditorInstance };
                        const path = 'props.' + key;
                        const err = fieldContractError(boundNode, path, media.value);
                        if (err) { media.setAttribute('aria-invalid', 'true'); showFieldError(ctx, path, err); }
                        else { media.removeAttribute('aria-invalid'); clearFieldError(ctx, path); }
                        return;
                    }
                    var part = ratioPart(e);
                    if (part) { commitRatio(part); return; }
                    var slider = rangeSlider(e);
                    if (slider) {
                        var paired = pairedNumber(slider);
                        if (paired && !slider.disabled) { paired.value = slider.value; commit(paired, true); }
                        return;
                    }
                    var el = numberField(e);
                    if (el && !(e as InputEvent).isComposing) {
                        syncPairedSlider(el);
                        commit(el, true);
                    }
                };
                panel.onfocusout = function (e) {
                    var part = ratioPart(e);
                    if (part) { commitRatio(part); return; }
                    var el = numberField(e);
                    if (el) {
                        commit(el);
                        syncPairedSlider(el);
                    }
                };
                panel.oncompositionstart = function (e) {
                    var el = numberField(e);
                    if (el) composing.add(el);
                };
                panel.oncompositionend = function (e) {
                    var el = numberField(e);
                    if (el) { composing.delete(el); commit(el, true); }
                };
                // createNav 检查器内就地新建菜单项（nav 组件的「具体菜单项」字段）。
                //
                // 写回走服务端端点（/editor/navigation/create → navigation 模块的 Create
                // 契约，权限点沿用 navigation:create）：客户端只负责把返回的新项塞进当前字段。
                // 为什么不在本地先占位、保存时再建 —— 那样一次保存会带上两处写，失败时
                // 「菜单项建了、页面没存」这种半截状态没人能收拾。
                function createNav(btn: HTMLButtonElement): void {
                    var box = btn.closest<HTMLElement>('[data-wb-nav-new]');
                    if (!box) return;
                    var fieldKey = box.getAttribute('data-wb-nav-new');
                    var titleEl = box.querySelector<HTMLInputElement>('[data-wb-nav-field="title"]');
                    var pathEl = box.querySelector<HTMLInputElement>('[data-wb-nav-field="path"]');
                    var kindEl = box.querySelector<HTMLInputElement>('[data-wb-nav-field="kind"]');
                    var msg = box.querySelector<HTMLElement>('[data-wb-nav-msg]');
                    var title = titleEl ? titleEl.value.trim() : '';
                    var path = pathEl ? pathEl.value.trim() : '';
                    var kind = kindEl ? kindEl.value : 'header';
                    function say(text: string): void { if (msg) msg.textContent = text || ''; }
                    if (!self.contextProjectId || !self.contextProjectId()) { say(wbText('wbSys194', '当前文档没有站点工程上下文，无法新建菜单项。')); return; }
                    if (!title || !path) { say(wbText('wbSys195', '标题与链接都要填。')); return; }
                    btn.disabled = true;
                    say('');
                    // 菜单项创建是宿主业务写操作（权限与实体校验在应用）；工具只接返回的实体事实。
                    var host = getHost() as unknown as InspectorHost;
                    Promise.resolve(host.createNavigation(self as unknown as EditorInstance, { title: title, path: path, kind: kind })).then(function (item) {
                        btn.disabled = false;
                        if (!item || !item.id) { say(wbText('wbSys196', '新建失败，请稍后重试。')); return; }
                        var sel = panel!.querySelector<HTMLSelectElement>('select[data-wb-path="' + fieldKey + '"]');
                        if (!sel) return;
                        var opt = document.createElement('option');
                        opt.value = item.id;
                        opt.textContent = item.label || item.title || item.id;
                        sel.appendChild(opt);
                        sel.value = item.id;
                        if (titleEl) titleEl.value = '';
                        if (pathEl) pathEl.value = '';
                        commit(sel);
                    }).catch(function (error: { message?: string } | null) {
                        btn.disabled = false;
                        say((error && error.message) || wbText('wbSys196', '新建失败，请稍后重试。'));
                    });
                }
                panel.addEventListener('error', markInspectorImageError, true);
                panel.onclick = function (e) {
                    var target = e.target as Element | null;
                    // 分段单选（短枚举平铺）：按钮自己不是 data-wb-path 元素，
                    // 点中后把值写回同组的隐藏 <select> 再走同一条提交路径 ——
                    // 不另开一条写入，撤销/联动/提示的语义与下拉完全一致。
                    var segBtn = target && target.closest ? target.closest<HTMLElement>('[data-wb-seg-value]') : null;
                    if (segBtn) {
                        var segGroup = segBtn.closest<HTMLElement>('.wb-field-seg');
                        var carrier = segGroup ? segGroup.querySelector<HTMLSelectElement>('select[data-wb-path]') : null;
                        // 锁定节点：值载体已 disabled，连按钮高亮都不要动，
                        // 否则界面上看起来「改成功了」而模型没变。
                        if (carrier && !carrier.disabled) {
                            if (segBtn.getAttribute('aria-checked') === 'true') return;
                            carrier.value = segBtn.getAttribute('data-wb-seg-value') || '';
                            commit(carrier as unknown as FieldElement);
                            // 内容模式切换要重建面板：富文本用 Trix、纯文本用多行输入，
                            // 编辑区形态必须跟着换。不清空的话 idiomorph 会保留旧的 Trix。
                            if (carrier.getAttribute('data-wb-path') === 'mode') {
                                self.invalidateInspector();
                                self.syncInspector();
                            }
                        }
                        return;
                    }
                    // 九宫格位置：点格把值写回隐藏 input，再走同一条提交路径。
                    var gridCell = target && target.closest ? target.closest<HTMLElement>('[data-wb-grid-value]') : null;
                    if (gridCell) {
                        var gridField = gridCell.closest<HTMLElement>('.wb-field-gridpos');
                        var gridInput = gridField ? gridField.querySelector<HTMLInputElement>('input[data-wb-path]') : null;
                        if (gridInput && !gridInput.disabled) {
                            gridInput.value = gridCell.getAttribute('data-wb-grid-value') || '';
                            gridField!.querySelectorAll<HTMLElement>('[data-wb-grid-value]').forEach(function (c) {
                                var on = c === gridCell;
                                c.classList.toggle('is-active', on);
                                c.setAttribute('aria-checked', on ? 'true' : 'false');
                            });
                            commit(gridInput as unknown as FieldElement);
                        }
                        return;
                    }
                    // 主题覆盖恢复：清空节点级硬覆盖，回到跟随全局主题令牌。
                    var themeReset = target && target.closest ? target.closest<HTMLElement>('[data-wb-theme-reset]') : null;
                    if (themeReset) {
                        var resetKey = themeReset.getAttribute('data-wb-theme-reset') || '';
                        if (!resetKey || !boundNode || self.selectedId !== boundNode.id || !self.findNode(boundNode.id) || panel!.contains(themeReset) === false) return;
                        if (boundNode.locked) return;
                        self.snapshot();
                        setPath(resetKey, '');
                        self.saveState = 'dirty';
                        self.renderTree(); self.refreshCanvas(); self.syncInspector(); self.renderUI();
                        return;
                    }
                    // 按设备隐藏：三个按钮各自是独立的布尔开关，点一次翻转一个。
                    var hideBtn = target && target.closest ? target.closest<HTMLElement>('[data-wb-hideon-path]') : null;
                    if (hideBtn) {
                        var hidePath = hideBtn.getAttribute('data-wb-hideon-path') as string;
                        var hideNode = self.findNode(self.selectedId) as unknown as Record<string, any> | null;
                        if (!hideNode) { return; }
                        var current = false;
                        var cursor: any = hideNode;
                        var segs = ('props.' + hidePath).split('.');
                        for (var i = 0; i < segs.length && cursor != null; i++) { cursor = cursor[segs[i]]; }
                        if (typeof cursor === 'boolean') { current = cursor; }
                        if (!boundNode || self.selectedId !== boundNode.id || !self.findNode(boundNode.id) || !panel!.contains(hideBtn)) { return; }
                        if (boundNode.locked) { return; }
                        // 先压快照再改文档：反过来的话压进去的是「已经隐藏」的状态，
                        // 撤销一次看起来毫无反应（要按两次才回去）。
                        self.snapshot();
                        setPath(hidePath, !current);
                        self.renderTree(); self.refreshCanvas(); self.renderUI();
                        hideBtn.classList.toggle('is-on', !current);
                        hideBtn.setAttribute('aria-checked', !current ? 'true' : 'false');
                        return;
                    }
                    var pick = target && target.closest ? target.closest<HTMLElement>('[data-wb-media-pick]') : null;
                    if (pick) {
                        const mediaKey = pick.getAttribute('data-wb-media-pick') as string;
                        const mediaInput = panel!.querySelector<HTMLInputElement>('[data-wb-path="' + mediaKey.replace(/"/g, '') + '"]');
                        self.openMediaPicker!(function (url) {
                            if (!boundNode || self.selectedId !== boundNode.id || !self.findNode(boundNode.id) || !mediaInput || !panel!.contains(mediaInput)) return;
                            mediaInput.value = url;
                            commit(mediaInput as unknown as FieldElement);
                        });
                        return;
                    }
                    // P1-3：批量地址粘贴入口（每行一个 URL）。媒体库选图与外链直填已由
                    // 字段本身承担；这里补「一次粘 20 张真图」的路径，按数组项写回。
                    var paste = target && target.closest ? target.closest<HTMLElement>('[data-wb-media-batch]') : null;
                    if (paste) {
                        var batchPath = paste.getAttribute('data-wb-media-batch') as string;
                        var area = panel!.querySelector<HTMLTextAreaElement>('[data-wb-media-batch-input="' + batchPath + '"]');
                        var urls = (area ? area.value : '').split('\n').map(function (s) { return s.trim(); }).filter(Boolean);
                        if (!urls.length) { paste.setAttribute('aria-label', wbText('wbSys197', '请先粘贴每行一个图片地址')); return; }
                        var batchCurrent = get({ node: boundNode } as ControlContext, 'props.' + batchPath);
                        // 图集/轮播的 items 是对象数组（url 为图片字段），
                        // mediaList 才是裸字符串数组 —— 按当前项形状写入，避免污染契约。
                        var first = Array.isArray(batchCurrent) && batchCurrent.length ? batchCurrent[0] : null;
                        var additions: unknown[] = first && typeof first === 'object'
                            ? urls.map(function (url) { return { url: url }; })
                            : urls.slice();
                        var next = (Array.isArray(batchCurrent) ? batchCurrent as unknown[] : []).concat(additions);
                        self.snapshot();
                        setPath(batchPath, next);
                        self.renderTree(); self.refreshCanvas(); self.renderUI(); self.syncInspector();
                        return;
                    }
                    var rangeOp = target && target.closest ? target.closest<HTMLElement>('[data-wb-range-op]') : null;
                    if (rangeOp) {
                        e.preventDefault();
                        var rangeField = rangeOp.closest<HTMLElement>('[data-wb-kind="rangelist"]');
                        var rangeRows = rangeField ? rangeField.querySelector<HTMLElement>('.wb-range-rows') : null;
                        if (!rangeField || !rangeRows) return;
                        var op = rangeOp.getAttribute('data-wb-range-op');
                        if (op === 'add') {
                            const template = rangeField.querySelector<HTMLTemplateElement>('[data-wb-range-template]');
                            if (!template) return;
                            const row = template.content.cloneNode(true) as DocumentFragment;
                            const firstInput = row.querySelector<HTMLInputElement>('[data-wb-range="min"]');
                            rangeRows.append(row);
                            firstInput?.focus();
                            return;
                        }
                        if (op === 'del') {
                            var oldRow = rangeOp.closest<HTMLElement>('.wb-range-row');
                            if (oldRow) oldRow.remove();
                        }
                        if (!boundNode || boundNode.locked) return;
                        commit(rangeField as FieldElement);
                        return;
                    }
                    var create = target && target.closest ? target.closest<HTMLButtonElement>('[data-wb-nav-create]') : null;
                    if (create) { e.preventDefault(); createNav(create); }
                };
            },
            // refreshFieldHints 提交后按模型刷新联动提示（值补全 → 提示立刻消失）。
            refreshFieldHints(): void {
                var panel = document.getElementById('inspector-panel');
                var node = this.findNode(this.selectedId);
                if (!panel || !node) return;
                refreshFieldHints({ panel: panel, node: node, self: this as unknown as EditorInstance });
                updatePropertyTools(panel);
            },

            // applyLinkedFields 字段联动落地：声明在 core.js 的 WB_FIELD_LINKS（唯一实现），
            // 两条提交路径（本文件 bindInspector.commit 与 controls/base.js commit）
            // 都在写入源字段后调用它，避免各写一份联动逻辑。返回 true 表示有改写。
            applyLinkedFields(changedPath: string): boolean {
                var node = this.findNode(this.selectedId);
                if (!node) return false;
                var patch = wbLinkedPatch(node, changedPath);
                if (!patch) return false;
                // 列表来源切换会增删访客脚本和可模拟状态，局部节点替换无法更新这些文档级依赖。
                if (changedPath === 'props.dataMode') this._canvasNeedsFull = true;
                var touched = false;
                patch.forEach(function (l) {
                    if (!l.changed) return;
                    set({ node: node } as ControlContext, l.path, l.value);
                    touched = true;
                });
                return touched;
            },

            // ---------------- 可视化属性检查器（docs/02-C3 schema 驱动） ----------------
            syncInspector(reason?: 'tab'): void {
                var activeTab = this.tab;
                document.querySelectorAll<HTMLElement>('.wb-tabs [data-tab]').forEach(function (button) {
                    var selected = button.dataset.tab === activeTab;
                    button.classList.toggle('is-active', selected);
                    button.setAttribute('aria-selected', selected ? 'true' : 'false');
                });
                // 触发器与联动组不分三端设备：切到触发器页签时隐藏设备断点切换器避免误导。
                var inspectorDevice = document.querySelector<HTMLElement>('.wb-inspector-device');
                if (inspectorDevice) inspectorDevice.hidden = (activeTab === 'logic');
                // 注意：服务端片段就绪后的填充依赖下方闭包控件函数（函数声明会提升）——
                // 片段更新要用同一批闭包控件函数填充 slot，提前 return 会导致面板控件为空。
                // 说明：控件函数已按功能拆分到 methods/controls/*，统一通过 ctx 传递面板/节点/实例。
                var panel = document.getElementById('inspector-panel') as InspectorPanel | null;
                if (!panel) return;
                var node = this.findNode(this.selectedId);
                var self = this;
                var prevNode = this._inspectorNode;
                var sameNode = !!(prevNode && node && prevNode.id === node.id && prevNode.type === node.type);
                if (!sameNode && (prevNode || node)) this.invalidateInspector();
                this._inspectorNode = node;
                if (!node) {
                    // 未选中节点：没有可 morph 的旧内容，保持整块清空 + 占位。
                    panel.innerHTML = '';
                    var empty = document.createElement('p');
                    empty.className = 'wb-empty';
                    empty.textContent = wbText('wbSys199', '在画布或大纲树中选择组件');
                    panel.appendChild(empty);
                    return;
                }
                // 选中节点时不再预清空面板：片段返回后由 fetchInspectorPanel 走 idiomorph
                // morphing，保留滚动位置 / 输入焦点 / 展开的分组。旧控件（含 Trix 编辑器）
                // 由 morph 移除节点触发 disconnectedCallback，实例仍随 DOM 回收。
                node.props = node.props || {};

                // ---- 服务端渲染路径（docs/09 §3）：片段 + 闭包内增强填充 ----
                // 简单字段由服务端渲染（fragments/inspector_panel）；增强字段（取色器/
                // 联动锁/媒体选择等）由服务端输出 slot，这里用既有控件函数就地填充。
                // 旧「schema → DOM」渲染路径已删除，此处是唯一入口。
                var ctx: ControlContext = { panel: panel, node: node, self: self as unknown as EditorInstance };
                // 展开态搬运：morph 会整体替换客户端创建的下拉子树（服务端片段里没有它），
                // 不在这里记录，重渲染就等于把用户刚点开的下拉强行收起。
                var openSelectKeys = window.WBUI && window.WBUI.select ? window.WBUI.select.openKeys(panel) : [];
                var focusRequest = textFocusRequests.get(self);
                self.fetchInspectorPanel(node, panel, function () {
                    self.arrangeInspector(ctx);
                    fillInspectorSlots(ctx);
                    attachDynamicBindings(ctx);
                    renderInspectorExtras(ctx);
                    renderButtonTargets(ctx as unknown as InspectorContext);
                    enhanceSyncGroupField(ctx);
                    renderActionTargets(ctx as unknown as InspectorContext, meta);
                    // 剪掉空分组后再判「只剩一个分组」：顺序不能反，否则会先静默化再删掉。
                    arrangeProperties(ctx);
                    pruneInspectorSections(panel!);
                    flattenSoleSection(panel!);
                    // 闭包里沿用 ctx.panel：与闭包外收窄过的 panel 是同一个元素。
                    ctx.panel.querySelectorAll<HTMLElement>('.wb-field').forEach(function (field, index) {
                        if (field.classList.contains('wb-field-repeater') || field.hasAttribute('data-catalog-key')) return;
                        var label = field.querySelector<HTMLLabelElement>('label:not(.wb-check-field)');
                        // 单位下拉与滑块是尺寸控件的辅助件：标签应指向可输入的数值框，
                        // 否则 aria-label 会把「宽度」盖到「单位」上。
                        var input = field.querySelector<HTMLInputElement | HTMLTextAreaElement | HTMLSelectElement>(
                            'input:not([type=hidden]):not(.wb-unit-select):not(.wb-range), textarea, select:not(.wb-unit-select):not([hidden])',
                        );
                        if (!label || !input || input.type === 'checkbox') return;
                        var path = input.dataset.wbPath || field.dataset.wbSlot || '';
                        if ((label.textContent || '').trim() === path) label.textContent = controlLabel(path);
                        input.id = 'wb-field-' + node!.id + '-' + index;
                        label.htmlFor = input.id;
                        input.setAttribute('aria-label', (label.textContent || '').trim());
                    });
                    // P1-3：服务端渲染的媒体输入补一个稳定的可定位 data-wb-path
                    // （字段 key 可能在子路径里，原控件只有 aria-label），
                    // 并给外链输入加校验状态；不替换面板 DOM，保留输入焦点与滚动位置。
                    ctx.panel.querySelectorAll<HTMLElement>('[data-wb-path][data-wb-kind="media"]').forEach(function (input) {
                        var key = input.getAttribute('data-wb-path') || '';
                        input.setAttribute('data-wb-media-url', key);
                    });
                    // P1-3：图集/轮播数组项批量粘贴入口：一次填入多行 URL，追加为图项。
                    // 挂在已有的图集面板前面，不动服务端片段也不重建面板 DOM。
                    if (node!.type === 'core.gallery' || node!.type === 'core.arcgallery' ||
                        node!.type === 'core.imagecarousel' || node!.type === 'core.infoboxcarousel') {
                        var host = ctx.panel.querySelector<HTMLElement>('.wb-gallery-panel');
                        if (host && !ctx.panel.querySelector('[data-wb-media-batch-input="items"]')) {
                            var batch = document.createElement('div');
                            batch.className = 'wb-field wb-media-batch';
                            var batchLabel = document.createElement('label');
                            batchLabel.textContent = wbText('wbSys200', '批量粘贴图片地址（每行一个）');
                            var batchArea = document.createElement('textarea');
                            batchArea.className = 'form-textarea';
                            batchArea.rows = 3;
                            batchArea.placeholder = wbText('wbSys201', 'https://… 或 /storage/…（每行一个）');
                            batchArea.setAttribute('data-wb-media-batch-input', 'items');
                            batchArea.setAttribute('aria-label', wbText('wbSys202', '批量粘贴图片地址或采集包本地路径，每行一个'));
                            var batchBtn = document.createElement('button');
                            batchBtn.type = 'button';
                            batchBtn.className = 'wb-btn wb-btn-secondary wb-btn-sm';
                            batchBtn.textContent = wbText('wbSys203', '导入图片地址');
                            batchBtn.setAttribute('data-wb-media-batch', 'items');
                            batch.appendChild(batchLabel); batch.appendChild(batchArea); batch.appendChild(batchBtn);
                            host.parentNode && host.parentNode.insertBefore(batch, host);
                        }
                    }
                    // 联动后仍非法的字段给出就地提示（如 native 动作缺号码）。
                    renderFieldHints(ctx);
                    // 所有字段和标签就绪后统一增强，再恢复已展开的下拉。
                    upgradeNativeSelects(ctx);
                    window.WBUI.select.restoreOpen(ctx.panel, openSelectKeys);
                    self.bindInspector();
                    bindColumnFields(ctx);
                    bindPropertyTools(ctx);
                    if (focusRequest && textFocusRequests.get(self) === focusRequest) {
                        textFocusRequests.delete(self);
                        if (self.doc === focusRequest.doc && self.findNode(node!.id) === focusRequest.node &&
                            self.selectedId === node!.id && self.device === focusRequest.device &&
                            self.tab === 'content' && !self.immersive && !node!.locked) {
                            var textControl = panel!.querySelector<HTMLElement>('[data-wb-slot="text"] trix-editor, [data-wb-slot="text"] textarea');
                            const request = focusRequest;
                            var focusSeq = self._inspectorReq;
                            var focusControl = function () {
                                textControl = panel!.querySelector<HTMLElement>('[data-wb-slot="text"] trix-editor, [data-wb-slot="text"] textarea');
                                if (self._inspectorReq !== focusSeq || self.doc !== request.doc ||
                                    self.selectedId !== node!.id || self.findNode(node!.id) !== request.node ||
                                    self.device !== request.device || self.tab !== 'content' ||
                                    self.immersive || node!.locked || !textControl?.isConnected) return;
                                textControl.focus();
                            };
                            if (!textControl) panel!.addEventListener('wb-richtext-ready', focusControl, {once: true});
                            else if (textControl.tagName === 'TRIX-EDITOR' && !(textControl as HTMLElement & {editor?: unknown}).editor) {
                                textControl.addEventListener('trix-initialize', focusControl, {once: true});
                            } else focusControl();
                        }
                    }
                    // 锁定节点的面板只读：字段照常展示（看的见值），但不接受修改，
                    // 解锁入口（操作条里的「解锁元素」）仍然可点。
                    if (node!.locked) {
                        ctx.panel.querySelectorAll<HTMLElement>('input, select, textarea').forEach(function (el) {
                            // 播放器只操作预览副本，不写入被锁定的节点。
                            if (el.closest('[data-motion-player]') || el.matches('.wb-inspector-actions input, .wb-inspector-actions select')) return;
                            (el as HTMLInputElement).disabled = true;
                        });
                        // 分段单选的按钮不是表单控件，disabled 盖不到它们：
                        // 这里一并置灰，否则锁定后点按钮仍会高亮，看起来像改成功了。
                        ctx.panel.querySelectorAll<HTMLButtonElement>('button:not(.wb-inspector-actions button, .wb-device-btn, [data-motion-player] button)').forEach(function (btn) {
                            btn.disabled = true;
                        });
                        ctx.panel.querySelectorAll<HTMLElement>('.wb-inspector-actions button').forEach(function (btn) {
                            if ((btn.textContent || '').trim() !== wbText('wbSys204', '解锁元素')) (btn as HTMLButtonElement).disabled = true;
                        });
                    }
                }, sameNode ? reason : undefined);
            },

} as Pick<EditorInstance, never> & InspectorOverrides & ThisType<InspectorThis>;
