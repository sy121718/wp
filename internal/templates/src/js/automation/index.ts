// automation/index.js — 营销自动化树状画布控制器：平移/缩放、可折叠侧栏、可视化条件树与统一保存。

import {
    readJSON, PARAM_HINT_FALLBACK, CONDITION_FIELDS, CONDITION_CATEGORY_LABELS,
    findConditionField, defaultLeafForField, normalizeConditionTree, splitList,
    type ConditionGroup, type ConditionLeaf, type ConditionTreeNode
} from './graph.js';
import type { AutoNode, AutoState, AutoFromOutlet } from './state.ts';
import {
    createState, nodeByKey, outletsOf, isTerminal, addNode, removeNode, moveNode,
    connect, disconnect, insertOnEdge, setParams, undo, redo, canUndo, canRedo,
    toDefinition, snapshot
} from './state.js';
import { layout, childSlotPosition, canvasBounds, NODE_W, NODE_H } from './layout.js';
import {
    renderNodes, renderPorts, renderEdges, renderMiniMap, nodeLabel, humanOutletLabel
} from './render.js';
import { openPalette, closePalette, openEdgeMenu } from './menu.js';

type BaseAutoMeta = import('../ui/application-json.generated.d.ts').AutomationCanvasMeta;
type AutoMeta = BaseAutoMeta & {
    templates?: Array<{ key: string; name: string }>;
    knownTags?: string[];
};
type AutoNodes = import('../ui/application-json.generated.d.ts').AutomationNodeItem;
type SaveAutomationReq = import('../ui/application-json.generated.d.ts').SaveAutomationReq;
type SaveAutomationLayoutReq = import('../ui/application-json.generated.d.ts').SaveAutomationLayoutReq;
type AutoSaveReceipt = import('../ui/browser-contracts.generated.d.ts').AutomationItem;
type AutoSaveBody = WPHTTP<AutoSaveReceipt>;

interface AutoDrag {
    key: string;
    el: HTMLElement;
    startX: number;
    startY: number;
    origX: number;
    origY: number;
    moved: boolean;
}

interface CanvasPan {
    startX: number;
    startY: number;
    origLeft: number;
    origTop: number;
    moved: boolean;
}

interface AutoEdgeRef {
    from: string;
    outlet: string;
}

var rawNodes = readJSON<AutoNodes[] | null>('autoNodes', []) || [];
var meta = readJSON<Partial<AutoMeta>>('autoMeta', {});

function targetOf(ev: Event): Element | null {
    return ev.target instanceof Element ? ev.target : null;
}

var canvasEl = document.getElementById('autoCanvas') as HTMLElement | null;
if (!canvasEl) {
    canvasEl = document.createElement('div');
    canvasEl.className = 'auto-canvas';
    canvasEl.id = 'autoCanvas';
    document.body.appendChild(canvasEl);
}
var stageEl = document.getElementById('autoStage') as HTMLElement | null;
if (!stageEl) {
    stageEl = document.createElement('div');
    stageEl.id = 'autoStage';
    stageEl.className = 'auto-stage';
    canvasEl.appendChild(stageEl);
}
var svgEl = document.getElementById('autoEdges') as SVGSVGElement | null;
if (!svgEl) {
    svgEl = document.createElementNS('http://www.w3.org/2000/svg', 'svg');
    svgEl.setAttribute('id', 'autoEdges');
    stageEl.insertBefore(svgEl, stageEl.firstChild);
}
var nodesLayer = document.getElementById('autoNodesLayer') as HTMLElement | null;
if (!nodesLayer) {
    nodesLayer = document.createElement('div');
    nodesLayer.id = 'autoNodesLayer';
    nodesLayer.className = 'auto-nodes-layer';
    stageEl.appendChild(nodesLayer);
}
var portsLayer = document.getElementById('autoPortsLayer') as HTMLElement | null;
if (!portsLayer) {
    portsLayer = document.createElement('div');
    portsLayer.id = 'autoPortsLayer';
    portsLayer.className = 'auto-ports-layer';
    stageEl.appendChild(portsLayer);
}

var emptyEl = document.getElementById('autoEmpty');
var miniMapEl = document.getElementById('autoMiniMap');
var paletteEl = document.getElementById('autoPalette');
var sideEl = document.getElementById('autoSide');
var sideTitleEl = document.getElementById('autoSideTitle');
var sideEmptyEl = document.getElementById('autoSideEmpty');
var propForm = document.getElementById('autoNodeForm') as HTMLFormElement | null;
var structuredBox = document.getElementById('autoStructuredParam');
var statusEl = document.getElementById('autoStatus');
var nameEl = document.getElementById('autoName') as HTMLInputElement | null;
var triggerEl = document.getElementById('autoTrigger') as HTMLSelectElement | null;
var freqEl = document.getElementById('autoFrequency') as HTMLSelectElement | null;
var undoBtn = document.getElementById('autoUndo') as HTMLButtonElement | null;
var redoBtn = document.getElementById('autoRedo') as HTMLButtonElement | null;
var fitBtn = document.getElementById('autoFit') as HTMLButtonElement | null;
var saveBarBtn = document.getElementById('autoSave') as HTMLButtonElement | null;
var togglePaletteBtn = document.getElementById('autoTogglePalette') as HTMLButtonElement | null;
var toggleSideBtn = document.getElementById('autoToggleSide') as HTMLButtonElement | null;
var closePaletteBtn = document.getElementById('autoClosePalette') as HTMLButtonElement | null;
var closeSideBtn = document.getElementById('autoCloseSide') as HTMLButtonElement | null;
var expandPaletteTab = document.getElementById('autoExpandPaletteTab') as HTMLButtonElement | null;
var expandSideTab = document.getElementById('autoExpandSideTab') as HTMLButtonElement | null;
var zoomInBtn = document.getElementById('autoZoomIn') as HTMLButtonElement | null;
var zoomOutBtn = document.getElementById('autoZoomOut') as HTMLButtonElement | null;
var zoomResetBtn = document.getElementById('autoZoomReset') as HTMLButtonElement | null;

// 面板、画布与边菜单复用 Jet 已按本次请求语言渲染的节点说明。
const paletteButtons = new Map<string, HTMLButtonElement>();
document.querySelectorAll<HTMLButtonElement>('#autoPalette [data-palette-type]').forEach(button => {
    paletteButtons.set(button.dataset.paletteType || '', button);
});
const nodeTypes = (meta.nodeTypes || []).map(node => {
    const button = paletteButtons.get(node.value);
    return {
        value: node.value,
        outlets: node.outlets || undefined,
        label: button?.querySelector('.auto-palette-name')?.textContent || node.value,
        hint: button?.dataset.hint || '',
        disabled: button?.disabled || false,
        disabledReason: button?.disabled ? button.title : ''
    };
});
var disabledTypes: Record<string, string | boolean> = {};
nodeTypes.forEach(function (t) {
    if (t.disabled) { disabledTypes[t.value] = t.disabledReason || true; }
});
var templateNames: Record<string, string> = {};
(meta.templates || []).forEach(function (t) { templateNames[t.key] = t.name || t.key; });

// 初始状态与坐标补齐
var state: AutoState = createState({
    entry: meta.entry || 'n1',
    nodes: rawNodes,
    nodeTypes
});
var existingPos: Record<string, { x: number; y: number }> = {};
state.nodes.forEach(function (n) {
    if (n.x || n.y) { existingPos[n.key] = { x: n.x, y: n.y }; }
});
var laid = layout(state.nodes, state.entry, existingPos);
state.nodes.forEach(function (n) {
    if (laid[n.key]) { n.x = laid[n.key].x; n.y = laid[n.key].y; }
});

var selected: string | null = null;
var sidePinnedCollapsed = false;
var zoom = 1;
var structureDirty = false;
var layoutDirty = false;
var statusTimer: number | null = null;
var savedDef = snapshot(state);
void savedDef;

function setStatus(msg: string, sticky?: boolean): void {
    if (!statusEl) { return; }
    statusEl.textContent = msg || '';
    if (statusTimer !== null) {
        window.clearTimeout(statusTimer);
        statusTimer = null;
    }
    if (msg && !sticky) {
        statusTimer = window.setTimeout(function () {
            if (statusEl && statusEl.textContent === msg) { statusEl.textContent = ''; }
        }, 3200);
    }
}

function markDirty(kind: 'structure' | 'layout' = 'structure'): void {
    if (kind === 'structure') { structureDirty = true; }
    else { layoutDirty = true; }
    setStatus('有未保存的改动（Ctrl+S 保存）', true);
}

function isDirty(): boolean { return structureDirty || layoutDirty; }

/* ---------- 可折叠侧栏（左侧节点库 & 右侧节点详情，均为主动收起/展开） ---------- */

function setPaletteOpen(open: boolean): void {
    if (!paletteEl) { return; }
    if (open) { paletteEl.removeAttribute('data-collapsed'); }
    else { paletteEl.setAttribute('data-collapsed', '1'); }
    if (togglePaletteBtn) { togglePaletteBtn.setAttribute('aria-pressed', open ? 'true' : 'false'); }
    if (expandPaletteTab) { expandPaletteTab.hidden = open; }
}

function setSideOpen(open: boolean): void {
    if (!sideEl) { return; }
    if (open) { sideEl.removeAttribute('data-collapsed'); }
    else { sideEl.setAttribute('data-collapsed', '1'); }
    if (toggleSideBtn) { toggleSideBtn.setAttribute('aria-pressed', open ? 'true' : 'false'); }
    if (expandSideTab) { expandSideTab.hidden = open; }
}

if (togglePaletteBtn) {
    togglePaletteBtn.addEventListener('click', function () {
        var collapsed = paletteEl ? paletteEl.getAttribute('data-collapsed') === '1' : false;
        setPaletteOpen(collapsed);
    });
}
if (closePaletteBtn) {
    closePaletteBtn.addEventListener('click', function () { setPaletteOpen(false); });
}
if (expandPaletteTab) {
    expandPaletteTab.addEventListener('click', function () { setPaletteOpen(true); });
}
if (toggleSideBtn) {
    toggleSideBtn.addEventListener('click', function () {
        var collapsed = sideEl ? sideEl.getAttribute('data-collapsed') === '1' : true;
        sidePinnedCollapsed = !collapsed;
        setSideOpen(collapsed);
    });
}
if (closeSideBtn) {
    closeSideBtn.addEventListener('click', function () {
        // 只主动收起面板，不关闭或取消当前选中节点
        sidePinnedCollapsed = true;
        setSideOpen(false);
    });
}
if (expandSideTab) {
    expandSideTab.addEventListener('click', function () {
        sidePinnedCollapsed = false;
        setSideOpen(true);
    });
}

/* ---------- 缩放 ---------- */

function applyZoom(next: number): void {
    zoom = Math.max(0.5, Math.min(1.5, Math.round(next * 100) / 100));
    stageEl!.style.transform = 'scale(' + zoom + ')';
    if (zoomResetBtn) { zoomResetBtn.textContent = Math.round(zoom * 100) + '%'; }
}

if (zoomInBtn) { zoomInBtn.addEventListener('click', function () { applyZoom(zoom + 0.1); }); }
if (zoomOutBtn) { zoomOutBtn.addEventListener('click', function () { applyZoom(zoom - 0.1); }); }
if (zoomResetBtn) { zoomResetBtn.addEventListener('click', function () { applyZoom(1); }); }

canvasEl.addEventListener('wheel', function (ev) {
    if (!(ev.ctrlKey || ev.metaKey)) { return; }
    ev.preventDefault();
    applyZoom(zoom + (ev.deltaY < 0 ? 0.08 : -0.08));
}, { passive: false });

/* ---------- 渲染 ---------- */

function syncStageSize(): void {
    var b = canvasBounds(state.nodes, canvasEl!.clientWidth || 960, canvasEl!.clientHeight || 600);
    stageEl!.style.width = b.width + 'px';
    stageEl!.style.height = b.height + 'px';
    svgEl!.setAttribute('width', String(b.width));
    svgEl!.setAttribute('height', String(b.height));
}

function draw(): void {
    syncStageSize();
    if (emptyEl) { emptyEl.hidden = state.nodes.length > 0; }
    svgEl!.innerHTML = renderEdges(state, {});

    nodesLayer!.innerHTML = '';
    var nodesFrag = renderNodes(state, {
        doc: document,
        selected: selected,
        disabledTypes: disabledTypes,
        templateNames: templateNames
    });
    if (nodesFrag) { nodesLayer!.appendChild(nodesFrag); }

    portsLayer!.innerHTML = '';
    var portsFrag = renderPorts(state, { doc: document, addLabel: '在此分支下添加节点' });
    if (portsFrag) { portsLayer!.appendChild(portsFrag); }

    if (miniMapEl) { miniMapEl.innerHTML = renderMiniMap(state, { selected: selected }); }
    if (undoBtn) { undoBtn.disabled = !canUndo(state); }
    if (redoBtn) { redoBtn.disabled = !canRedo(state); }
    fillSidePanel();
}

/** relayoutAll 对整棵树执行自上而下无重叠重排。 */
function relayoutAll(): void {
    var pos = layout(state.nodes, state.entry, {});
    state.nodes.forEach(function (n) {
        if (pos[n.key]) { n.x = pos[n.key].x; n.y = pos[n.key].y; }
    });
}

function hasOverlapNear(x: number, y: number, ignoreKey: string): boolean {
    for (var i = 0; i < state.nodes.length; i++) {
        var o = state.nodes[i];
        if (o.key === ignoreKey) { continue; }
        if (Math.abs((o.x || 0) - x) < NODE_W * 0.85 && Math.abs((o.y || 0) - y) < NODE_H * 0.9) {
            return true;
        }
    }
    return false;
}

/* ---------- 右侧属性抽屉 + 可视化条件树 ---------- */

function fillSidePanel(): void {
    if (!propForm) { return; }
    var locked = meta.structureEditable === false;
    if (!selected) {
        propForm.hidden = true;
        if (sideEmptyEl) { sideEmptyEl.hidden = false; }
        if (sideTitleEl) { sideTitleEl.textContent = '节点详情'; }
        return;
    }
    const n = nodeByKey(state, selected);
    if (!n) {
        selected = null;
        propForm.hidden = true;
        if (sideEmptyEl) { sideEmptyEl.hidden = false; }
        if (sideTitleEl) { sideTitleEl.textContent = '节点详情'; }
        return;
    }
    propForm.hidden = false;
    if (sideEmptyEl) { sideEmptyEl.hidden = true; }
    if (!sidePinnedCollapsed) { setSideOpen(true); }
    if (sideTitleEl) { sideTitleEl.textContent = nodeLabel(state, n.type); }

    var kEl = document.getElementById('fKey') as HTMLInputElement | null;
    var tEl = document.getElementById('fType') as HTMLInputElement | null;
    var pHint = document.getElementById('fParamHint');
    if (kEl) { kEl.value = n.key; }
    if (tEl) { tEl.value = nodeLabel(state, n.type); }
    if (pHint) { pHint.textContent = PARAM_HINT_FALLBACK[n.type] || ''; }

    if (structuredBox) {
        structuredBox.innerHTML = '';
        renderStructuredEditor(structuredBox, n, locked);
    }

    // 高级信息：手动出边下拉
    const outletBox = document.getElementById('fOutlets');
    if (outletBox) {
        outletBox.innerHTML = '';
        var names = outletsOf(state, n.type);
        names.forEach(function (name) {
            var row = document.createElement('p');
            row.className = 'auto-outlet-row';
            var label = document.createElement('label');
            label.textContent = humanOutletLabel(name, n);
            const sel = document.createElement('select');
            sel.className = 'form-select';
            sel.setAttribute('data-outlet', name);
            sel.disabled = locked;
            var none = document.createElement('option');
            none.value = '';
            none.textContent = '（未连接）';
            sel.appendChild(none);
            state.nodes.forEach(function (other) {
                if (other.key === n.key) { return; }
                var opt = document.createElement('option');
                opt.value = other.key;
                opt.textContent = nodeLabel(state, other.type) + '（' + other.key + '）';
                if (n.out[name] === other.key) { opt.selected = true; }
                sel.appendChild(opt);
            });
            sel.addEventListener('change', function () {
                if (sel.value) { apply(connect(state, n.key, name, sel.value)); }
                else { apply(disconnect(state, n.key, name)); }
            });
            label.appendChild(sel);
            row.appendChild(label);
            outletBox.appendChild(row);
        });
    }

    var delBtn = document.getElementById('autoDeleteNode') as HTMLButtonElement | null;
    if (delBtn) {
        var cantDelete = locked || (!isTerminal(n.type) && n.key === state.entry);
        delBtn.hidden = cantDelete;
        delBtn.disabled = cantDelete;
    }
}

function updateNodeParams(key: string, params: Record<string, unknown>, rerenderDrawer: boolean): void {
    state = setParams(state, key, params);
    markDirty('structure');
    if (rerenderDrawer) {
        draw();
    } else {
        // 轻量刷新节点卡片摘要，避免打字时失去输入框焦点。
        nodesLayer!.innerHTML = '';
        var frag = renderNodes(state, {
            doc: document, selected: selected, disabledTypes: disabledTypes, templateNames: templateNames
        });
        if (frag) { nodesLayer!.appendChild(frag); }
    }
}

function renderStructuredEditor(container: HTMLElement, n: AutoNode, locked: boolean): void {
    var p = n.params || {};

    if (n.type === 'delay') {
        var mins = Number(p.minutes || 60);
        var unit = 1;
        var val = mins;
        if (mins >= 1440 && mins % 1440 === 0) { unit = 1440; val = mins / 1440; }
        else if (mins >= 60 && mins % 60 === 0) { unit = 60; val = mins / 60; }

        var lbl = document.createElement('label');
        lbl.className = 'auto-prop-label';
        lbl.textContent = '等待时长';
        var row = document.createElement('div');
        row.className = 'auto-inline-row';
        var numIn = document.createElement('input');
        numIn.type = 'number';
        numIn.min = '1';
        numIn.className = 'form-input';
        numIn.value = String(val);
        numIn.disabled = locked;
        var unitSel = document.createElement('select');
        unitSel.className = 'form-select';
        unitSel.disabled = locked;
        [{ v: '1', t: '分钟' }, { v: '60', t: '小时' }, { v: '1440', t: '天' }].forEach(function (u) {
            var opt = document.createElement('option');
            opt.value = u.v;
            opt.textContent = u.t;
            if (Number(u.v) === unit) { opt.selected = true; }
            unitSel.appendChild(opt);
        });
        function syncDelay(): void {
            var v = Math.max(1, parseInt(numIn.value || '1', 10) || 1);
            var u = parseInt(unitSel.value || '1', 10) || 1;
            updateNodeParams(n.key, { minutes: v * u }, false);
        }
        numIn.addEventListener('input', syncDelay);
        unitSel.addEventListener('change', syncDelay);
        row.appendChild(numIn);
        row.appendChild(unitSel);
        lbl.appendChild(row);
        container.appendChild(lbl);
        return;
    }

    if (n.type === 'email') {
        var tplLbl = document.createElement('label');
        tplLbl.className = 'auto-prop-label';
        tplLbl.textContent = '选择邮件模板';
        var tpls = meta.templates || [];
        if (tpls.length) {
            var sel = document.createElement('select');
            sel.className = 'form-select';
            sel.disabled = locked;
            var emptyOpt = document.createElement('option');
            emptyOpt.value = '';
            emptyOpt.textContent = '请选择模板…';
            sel.appendChild(emptyOpt);
            var cur = String(p.template_key || '');
            var found = false;
            tpls.forEach(function (t) {
                var opt = document.createElement('option');
                opt.value = t.key;
                opt.textContent = t.name + '（' + t.key + '）';
                if (t.key === cur) { opt.selected = true; found = true; }
                sel.appendChild(opt);
            });
            if (cur && !found) {
                var customOpt = document.createElement('option');
                customOpt.value = cur;
                customOpt.textContent = cur;
                customOpt.selected = true;
                sel.appendChild(customOpt);
            }
            sel.addEventListener('change', function () {
                updateNodeParams(n.key, { template_key: sel.value }, false);
            });
            tplLbl.appendChild(sel);
        } else {
            var inp = document.createElement('input');
            inp.type = 'text';
            inp.className = 'form-input';
            inp.placeholder = '输入邮件模板 key';
            inp.value = String(p.template_key || '');
            inp.disabled = locked;
            inp.addEventListener('input', function () {
                updateNodeParams(n.key, { template_key: inp.value.trim() }, false);
            });
            tplLbl.appendChild(inp);
        }
        container.appendChild(tplLbl);
        return;
    }

    if (n.type === 'tag') {
        var addList = Array.isArray(p.add) ? p.add.slice() : [];
        var remList = Array.isArray(p.remove) ? p.remove.slice() : [];

        var addLbl = document.createElement('label');
        addLbl.className = 'auto-prop-label';
        addLbl.textContent = '添加自定义标签（逗号分隔）';
        var addIn = document.createElement('input');
        addIn.type = 'text';
        addIn.className = 'form-input';
        addIn.placeholder = '例如：VIP, 高意向客户';
        addIn.value = addList.join(', ');
        addIn.disabled = locked;
        addLbl.appendChild(addIn);
        container.appendChild(addLbl);

        var remLbl = document.createElement('label');
        remLbl.className = 'auto-prop-label';
        remLbl.textContent = '移除自定义标签（可选，逗号分隔）';
        var remIn = document.createElement('input');
        remIn.type = 'text';
        remIn.className = 'form-input';
        remIn.placeholder = '例如：新客待跟进';
        remIn.value = remList.join(', ');
        remIn.disabled = locked;
        remLbl.appendChild(remIn);
        container.appendChild(remLbl);

        function syncTags(): void {
            var nextParams: Record<string, unknown> = {};
            var a = splitList(addIn.value);
            var r = splitList(remIn.value);
            if (a.length) { nextParams.add = a; }
            if (r.length) { nextParams.remove = r; }
            updateNodeParams(n.key, nextParams, false);
        }
        addIn.addEventListener('input', syncTags);
        remIn.addEventListener('input', syncTags);

        var known = meta.knownTags || [];
        if (known.length && !locked) {
            var chipWrap = document.createElement('div');
            chipWrap.className = 'auto-prop-label';
            chipWrap.textContent = '点击已有自定义标签快速添加';
            var chips = document.createElement('div');
            chips.className = 'auto-tag-chips';
            known.slice(0, 24).forEach(function (tg) {
                var b = document.createElement('button');
                b.type = 'button';
                b.className = 'auto-tag-chip';
                b.textContent = '+ ' + tg;
                b.addEventListener('click', function () {
                    var cur = splitList(addIn.value);
                    if (cur.indexOf(tg) < 0) {
                        cur.push(tg);
                        addIn.value = cur.join(', ');
                        syncTags();
                    }
                });
                chips.appendChild(b);
            });
            chipWrap.appendChild(chips);
            container.appendChild(chipWrap);
        }
        return;
    }

    if (n.type === 'filter') {
        var tree = normalizeConditionTree(p.tree);
        if (!tree.children.length) {
            tree.children.push(defaultLeafForField('tags'));
        }
        var commitTree = function (rerender: boolean): void {
            updateNodeParams(n.key, { tree: cloneTree(tree) }, rerender);
        };
        container.appendChild(buildConditionGroupDOM(tree, 0, locked, commitTree));
        return;
    }

    if (n.type === 'webhook') {
        var whLbl = document.createElement('label');
        whLbl.className = 'auto-prop-label';
        whLbl.textContent = '回调地址（HTTPS）';
        var whIn = document.createElement('input');
        whIn.type = 'url';
        whIn.className = 'form-input';
        whIn.placeholder = 'https://example.com/webhook';
        whIn.value = String(p.url || '');
        whIn.disabled = locked;
        whIn.addEventListener('input', function () {
            updateNodeParams(n.key, { url: whIn.value.trim() }, false);
        });
        whLbl.appendChild(whIn);
        container.appendChild(whLbl);
        return;
    }

    if (n.type === 'ab_test') {
        var variants = Array.isArray(p.variants) && p.variants.length
            ? p.variants.map(function (v) { return { id: v.id, name: v.name || v.id, weight: Number(v.weight || 0) }; })
            : [{ id: 'v1', name: 'A', weight: 50 }, { id: 'v2', name: 'B', weight: 50 }];
        variants.forEach(function (v, idx) {
            var row = document.createElement('div');
            row.className = 'auto-inline-row';
            var nameIn = document.createElement('input');
            nameIn.type = 'text';
            nameIn.className = 'form-input';
            nameIn.value = v.name;
            nameIn.disabled = locked;
            var wIn = document.createElement('input');
            wIn.type = 'number';
            wIn.min = '1';
            wIn.max = '99';
            wIn.className = 'form-input';
            wIn.style.maxWidth = '80px';
            wIn.value = String(v.weight);
            wIn.disabled = locked;
            var unit = document.createElement('span');
            unit.className = 'auto-cond-unit';
            unit.textContent = '%';
            function syncAB(): void {
                variants[idx].name = nameIn.value.trim() || variants[idx].id;
                variants[idx].weight = parseInt(wIn.value || '0', 10) || 0;
                updateNodeParams(n.key, { variants: variants.slice() }, false);
            }
            nameIn.addEventListener('input', syncAB);
            wIn.addEventListener('input', syncAB);
            row.appendChild(nameIn);
            row.appendChild(wIn);
            row.appendChild(unit);
            container.appendChild(row);
        });
    }
}

function cloneTree(g: ConditionGroup): ConditionGroup {
    return JSON.parse(JSON.stringify(g)) as ConditionGroup;
}

/** buildConditionGroupDOM 递归渲染可视化条件树分组（支持自定义标签 + 系统行为标签）。 */
function buildConditionGroupDOM(
    group: ConditionGroup,
    depth: number,
    locked: boolean,
    commit: (rerender: boolean) => void,
    onRemoveSelf?: () => void
): HTMLElement {
    var box = document.createElement('div');
    box.className = 'auto-cond-group' + (depth > 0 ? ' auto-cond-group--nested' : '');

    var head = document.createElement('div');
    head.className = 'auto-cond-head';

    var opSeg = document.createElement('div');
    opSeg.className = 'auto-cond-op';
    [{ op: 'and', label: '满足全部（且）' }, { op: 'or', label: '满足任一（或）' }].forEach(function (item) {
        var b = document.createElement('button');
        b.type = 'button';
        b.textContent = item.label;
        b.disabled = locked;
        if (group.op === item.op) { b.setAttribute('data-active', '1'); }
        b.addEventListener('click', function () {
            group.op = item.op as 'and' | 'or';
            commit(true);
        });
        opSeg.appendChild(b);
    });
    head.appendChild(opSeg);

    if (onRemoveSelf && !locked) {
        var delG = document.createElement('button');
        delG.type = 'button';
        delG.className = 'auto-cond-del';
        delG.textContent = '×';
        delG.title = '移除此条件组';
        delG.addEventListener('click', onRemoveSelf);
        head.appendChild(delG);
    }
    box.appendChild(head);

    group.children.forEach(function (child, idx) {
        if ('op' in child) {
            var nested = buildConditionGroupDOM(child, depth + 1, locked, commit, function () {
                group.children.splice(idx, 1);
                commit(true);
            });
            box.appendChild(nested);
            return;
        }
        box.appendChild(buildConditionLeafDOM(child, locked, commit, function () {
            if (group.children.length <= 1 && depth === 0) {
                setStatus('条件分支至少保留一条条件');
                return;
            }
            group.children.splice(idx, 1);
            commit(true);
        }));
    });

    if (!locked) {
        var acts = document.createElement('div');
        acts.className = 'auto-cond-actions';

        var addLeaf = document.createElement('button');
        addLeaf.type = 'button';
        addLeaf.className = 'btn btn-sm';
        addLeaf.textContent = '+ 添加条件';
        addLeaf.addEventListener('click', function () {
            group.children.push(defaultLeafForField('event.open'));
            commit(true);
        });
        acts.appendChild(addLeaf);

        if (depth < 2) {
            var addGroup = document.createElement('button');
            addGroup.type = 'button';
            addGroup.className = 'btn btn-sm';
            addGroup.textContent = '+ 添加嵌套条件组';
            addGroup.addEventListener('click', function () {
                group.children.push({
                    op: group.op === 'and' ? 'or' : 'and',
                    children: [defaultLeafForField('tags')]
                });
                commit(true);
            });
            acts.appendChild(addGroup);
        }
        box.appendChild(acts);
    }
    return box;
}

function buildConditionLeafDOM(
    leaf: ConditionLeaf,
    locked: boolean,
    commit: (rerender: boolean) => void,
    onRemove: () => void
): HTMLElement {
    var row = document.createElement('div');
    row.className = 'auto-cond-row';

    var top = document.createElement('div');
    top.className = 'auto-cond-row-top';

    // 字段下拉：按「自定义标签与客户属性」「系统行为标签·营销邮件」「系统行为标签·订单与复购」三组清晰呈现
    var fieldSel = document.createElement('select');
    fieldSel.className = 'form-select';
    fieldSel.disabled = locked;
    (['custom', 'system_mail', 'system_order'] as const).forEach(function (cat) {
        var og = document.createElement('optgroup');
        og.label = CONDITION_CATEGORY_LABELS[cat];
        CONDITION_FIELDS.filter(function (f) { return f.category === cat; }).forEach(function (f) {
            var opt = document.createElement('option');
            opt.value = f.field;
            opt.textContent = f.label;
            if (f.field === leaf.field) { opt.selected = true; }
            og.appendChild(opt);
        });
        fieldSel.appendChild(og);
    });
    if (!findConditionField(leaf.field) && leaf.field) {
        var extra = document.createElement('option');
        extra.value = leaf.field;
        extra.textContent = leaf.field;
        extra.selected = true;
        fieldSel.appendChild(extra);
    }
    fieldSel.addEventListener('change', function () {
        var next = defaultLeafForField(fieldSel.value);
        leaf.field = next.field;
        leaf.cmp = next.cmp;
        leaf.value = next.value;
        commit(true);
    });
    top.appendChild(fieldSel);

    if (!locked) {
        var del = document.createElement('button');
        del.type = 'button';
        del.className = 'auto-cond-del';
        del.textContent = '×';
        del.title = '删除此条件';
        del.addEventListener('click', onRemove);
        top.appendChild(del);
    }
    row.appendChild(top);

    var valRow = document.createElement('div');
    valRow.className = 'auto-cond-row-val';
    var def = findConditionField(leaf.field);

    if (def && def.kind === 'event') {
        var m = (leaf.value && typeof leaf.value === 'object')
            ? (leaf.value as Record<string, unknown>) : { days: 30, min: 1 };
        leaf.cmp = 'within_days_count';
        leaf.value = { days: Number(m.days || 30), min: Number(m.min || 1) };

        var u1 = document.createElement('span');
        u1.className = 'auto-cond-unit';
        u1.textContent = '近';
        var daysIn = document.createElement('input');
        daysIn.type = 'number';
        daysIn.min = '1';
        daysIn.max = '3650';
        daysIn.className = 'form-input';
        daysIn.value = String((leaf.value as Record<string, unknown>).days);
        daysIn.disabled = locked;
        var u2 = document.createElement('span');
        u2.className = 'auto-cond-unit';
        u2.textContent = '天 次数 ≥';
        var minIn = document.createElement('input');
        minIn.type = 'number';
        minIn.min = '1';
        minIn.max = '10000';
        minIn.className = 'form-input';
        minIn.value = String((leaf.value as Record<string, unknown>).min);
        minIn.disabled = locked;
        function syncEv(): void {
            leaf.value = {
                days: Math.max(1, parseInt(daysIn.value || '30', 10) || 30),
                min: Math.max(1, parseInt(minIn.value || '1', 10) || 1)
            };
            commit(false);
        }
        daysIn.addEventListener('input', syncEv);
        minIn.addEventListener('input', syncEv);
        valRow.appendChild(u1);
        valRow.appendChild(daysIn);
        valRow.appendChild(u2);
        valRow.appendChild(minIn);
    } else if (def && def.kind === 'tag') {
        var cmpSel = makeCmpSelect([
            { v: 'contains', t: '包含标签' },
            { v: 'not_contains', t: '不包含标签' }
        ], leaf.cmp, locked, function (v) { leaf.cmp = v; commit(false); });
        var tagIn = document.createElement('input');
        tagIn.type = 'text';
        tagIn.className = 'form-input';
        tagIn.placeholder = def.placeholder || '标签名';
        tagIn.value = String(leaf.value == null ? '' : leaf.value);
        tagIn.disabled = locked;
        if ((meta.knownTags || []).length) {
            var dlId = 'autoKnownTagsList';
            if (!document.getElementById(dlId)) {
                var dl = document.createElement('datalist');
                dl.id = dlId;
                (meta.knownTags || []).forEach(function (tg) {
                    var o = document.createElement('option');
                    o.value = tg;
                    dl.appendChild(o);
                });
                document.body.appendChild(dl);
            }
            tagIn.setAttribute('list', dlId);
        }
        tagIn.addEventListener('input', function () { leaf.value = tagIn.value.trim(); commit(false); });
        valRow.appendChild(cmpSel);
        valRow.appendChild(tagIn);
    } else if (def && def.kind === 'enum') {
        // 枚举字段统一支持多选胶囊（兼容历史 eq/ne 自动归一化为 in/not_in 数组）
        var mode = (leaf.cmp === 'ne' || leaf.cmp === 'not_in') ? 'not_in' : 'in';
        var selectedVals: string[] = Array.isArray(leaf.value)
            ? leaf.value.map(function (v) { return String(v); }).filter(Boolean)
            : (leaf.value ? [String(leaf.value)] : []);
        if (!selectedVals.length && def.options && def.options[0]) {
            selectedVals = [def.options[0].value];
        }
        leaf.cmp = mode;
        leaf.value = selectedVals;

        var eCmp = makeCmpSelect([
            { v: 'in', t: '属于（可多选）' },
            { v: 'not_in', t: '不属于（排除）' }
        ], mode, locked, function (v) { leaf.cmp = v; commit(false); });
        valRow.appendChild(eCmp);

        var pillWrap = document.createElement('div');
        pillWrap.className = 'auto-multi-pills';
        (def.options || []).forEach(function (o) {
            var pill = document.createElement('button');
            pill.type = 'button';
            pill.className = 'auto-multi-pill';
            pill.textContent = o.label;
            pill.disabled = locked;
            var active = selectedVals.indexOf(o.value) >= 0;
            if (active) { pill.setAttribute('data-active', '1'); }
            pill.setAttribute('aria-pressed', active ? 'true' : 'false');
            pill.addEventListener('click', function () {
                var idx = selectedVals.indexOf(o.value);
                if (idx >= 0) {
                    if (selectedVals.length <= 1) {
                        setStatus('至少保留一个选项');
                        return;
                    }
                    selectedVals.splice(idx, 1);
                } else {
                    selectedVals.push(o.value);
                }
                leaf.value = selectedVals.slice();
                var nowActive = selectedVals.indexOf(o.value) >= 0;
                if (nowActive) { pill.setAttribute('data-active', '1'); }
                else { pill.removeAttribute('data-active'); }
                pill.setAttribute('aria-pressed', nowActive ? 'true' : 'false');
                commit(false);
            });
            pillWrap.appendChild(pill);
        });
        valRow.appendChild(pillWrap);
    } else if (def && def.kind === 'number') {
        var nCmp = makeCmpSelect([
            { v: 'gte', t: '大于等于 (≥)' },
            { v: 'gt', t: '大于 (>)' },
            { v: 'eq', t: '等于 (=)' },
            { v: 'lte', t: '小于等于 (≤)' },
            { v: 'lt', t: '小于 (<)' }
        ], leaf.cmp, locked, function (v) { leaf.cmp = v; commit(false); });
        var numIn = document.createElement('input');
        numIn.type = 'number';
        numIn.step = 'any';
        numIn.className = 'form-input';
        numIn.placeholder = def.placeholder || '数字';
        numIn.value = String(leaf.value == null ? '' : leaf.value);
        numIn.disabled = locked;
        numIn.addEventListener('input', function () {
            var num = Number(numIn.value);
            leaf.value = isFinite(num) ? num : numIn.value.trim();
            commit(false);
        });
        valRow.appendChild(nCmp);
        valRow.appendChild(numIn);
    } else if (def && def.kind === 'days') {
        var dCmp = makeCmpSelect([
            { v: 'within_days', t: '最近 N 天内' },
            { v: 'before_days', t: '超过 N 天前' },
            { v: 'is_set', t: '有记录' },
            { v: 'is_not_set', t: '无记录' }
        ], leaf.cmp, locked, function (v) { leaf.cmp = v; commit(true); });
        valRow.appendChild(dCmp);
        if (leaf.cmp !== 'is_set' && leaf.cmp !== 'is_not_set') {
            var dIn = document.createElement('input');
            dIn.type = 'number';
            dIn.min = '0';
            dIn.max = '3650';
            dIn.className = 'form-input';
            dIn.value = String(leaf.value == null ? 30 : leaf.value);
            dIn.disabled = locked;
            dIn.addEventListener('input', function () {
                leaf.value = Math.max(0, parseInt(dIn.value || '0', 10) || 0);
                commit(false);
            });
            var du = document.createElement('span');
            du.className = 'auto-cond-unit';
            du.textContent = '天';
            valRow.appendChild(dIn);
            valRow.appendChild(du);
        }
    } else {
        var tCmp = makeCmpSelect([
            { v: 'eq', t: '等于' },
            { v: 'ne', t: '不等于' },
            { v: 'contains', t: '包含' }
        ], leaf.cmp, locked, function (v) { leaf.cmp = v; commit(false); });
        var txtIn = document.createElement('input');
        txtIn.type = 'text';
        txtIn.className = 'form-input';
        txtIn.placeholder = (def && def.placeholder) || '输入值';
        txtIn.value = String(leaf.value == null ? '' : leaf.value);
        txtIn.disabled = locked;
        txtIn.addEventListener('input', function () { leaf.value = txtIn.value.trim(); commit(false); });
        valRow.appendChild(tCmp);
        valRow.appendChild(txtIn);
    }

    row.appendChild(valRow);
    return row;
}

function makeCmpSelect(
    opts: Array<{ v: string; t: string }>,
    current: string,
    disabled: boolean,
    onChange: (val: string) => void
): HTMLSelectElement {
    var sel = document.createElement('select');
    sel.className = 'form-select';
    sel.disabled = disabled;
    opts.forEach(function (o) {
        var opt = document.createElement('option');
        opt.value = o.v;
        opt.textContent = o.t;
        if (o.v === current) { opt.selected = true; }
        sel.appendChild(opt);
    });
    sel.addEventListener('change', function () { onChange(sel.value); });
    return sel;
}

function apply(next: AutoState, kind: 'structure' | 'layout' = 'structure'): void {
    if (next === state) { return; }
    state = next;
    markDirty(kind);
    draw();
}

function select(key: string | null): void {
    selected = key;
    draw();
}

/* ---------- 建节点 / 出口圆钮 / 边菜单 ---------- */

function paletteTypes(): Array<{ value: string; label?: string; hint?: string; disabled: boolean; disabledReason: string }> {
    return nodeTypes.map(function (t) {
        return {
            value: t.value,
            label: t.label,
            hint: t.hint,
            disabled: !!disabledTypes[t.value],
            disabledReason: typeof disabledTypes[t.value] === 'string' ? disabledTypes[t.value] as string : ''
        };
    });
}

function viewportCenter(): { x: number; y: number } {
    var rect = canvasEl!.getBoundingClientRect();
    return {
        x: Math.round((canvasEl!.scrollLeft + rect.width / 2) / zoom - NODE_W / 2),
        y: Math.round((canvasEl!.scrollTop + rect.height / 2) / zoom - NODE_H / 2)
    };
}

function addAt(type: string, at: { x?: number; y?: number } | null, fromOutlet: AutoFromOutlet | null): void {
    if (meta.structureEditable === false) {
        setStatus('流程启用中，结构不可改。先暂停流程再编辑。');
        return;
    }
    if (disabledTypes[type]) {
        setStatus('该节点类型当前不可用：' + (typeof disabledTypes[type] === 'string' ? disabledTypes[type] as string : '未配置'));
        return;
    }
    var pos = at || viewportCenter();
    var res = addNode(state, type, pos, fromOutlet);
    state = res.state;
    // 若新节点与已有节点重叠，自动执行一次树状整理，彻底避免叠在一起。
    var addedNode = nodeByKey(state, res.key);
    if (addedNode && hasOverlapNear(addedNode.x, addedNode.y, res.key)) {
        relayoutAll();
    }
    selected = res.key;
    markDirty('structure');
    draw();
}

function openPaletteAt(x: number, y: number, fromOutlet: AutoFromOutlet | null, anchor: Element | null): void {
    var src = fromOutlet ? nodeByKey(state, fromOutlet.from) : null;
    openPalette({
        types: paletteTypes(),
        x: x, y: y, anchor: anchor,
        title: fromOutlet ? ('分支「' + humanOutletLabel(fromOutlet.outlet, src) + '」下一步') : '添加节点',
        onPick: function (type) {
            var at = viewportCenter();
            if (fromOutlet && src) {
                var outs = outletsOf(state, src.type);
                var idx = Math.max(0, outs.indexOf(fromOutlet.outlet));
                at = childSlotPosition({ x: src.x || 0, y: src.y || 0 }, idx, outs.length);
            }
            addAt(type, at, fromOutlet);
        }
    });
}

document.addEventListener('click', function (ev) {
    var target = targetOf(ev);
    var btn = target && target.closest ? target.closest('[data-palette-type]') : null;
    if (!btn) { return; }
    ev.preventDefault();
    var type = btn.getAttribute('data-palette-type') || '';
    // 若当前选中了某个单出口且未连线的节点，点击左栏直接顺手接在它下方，省去手动连线！
    var autoFrom: AutoFromOutlet | null = null;
    var at = viewportCenter();
    if (selected) {
        var cur = nodeByKey(state, selected);
        if (cur) {
            var outs = outletsOf(state, cur.type);
            var freeOutlet = outs.find(function (o) { return !cur!.out[o]; });
            if (freeOutlet) {
                autoFrom = { from: cur.key, outlet: freeOutlet };
                at = childSlotPosition({ x: cur.x || 0, y: cur.y || 0 }, outs.indexOf(freeOutlet), outs.length);
            }
        }
    }
    addAt(type, at, autoFrom);
});

portsLayer.addEventListener('click', function (ev) {
    var target = targetOf(ev);
    var btn = target && target.closest ? target.closest('.auto-port') : null;
    if (!btn) { return; }
    ev.preventDefault();
    ev.stopPropagation();
    var rect = btn.getBoundingClientRect();
    openPaletteAt(rect.left, rect.bottom + 6, {
        from: btn.getAttribute('data-from') || '',
        outlet: btn.getAttribute('data-outlet') || ''
    }, btn);
});

// 连线点击打开 [+] 插入 / [×] 断开菜单（点击比悬停更稳，不误触）。
var edgeMenuOpen: (() => void) | null = null;
svgEl.addEventListener('click', function (ev) {
    var target = targetOf(ev);
    var g = target && target.closest ? target.closest('.auto-edge') : null;
    if (!g) { return; }
    ev.stopPropagation();
    var edge: AutoEdgeRef = { from: g.getAttribute('data-from') || '', outlet: g.getAttribute('data-outlet') || '' };
    var rect = canvasEl!.getBoundingClientRect();
    showEdgeMenu(edge, {
        x: Math.min(ev.clientX + 8, rect.right - 72),
        y: Math.min(ev.clientY + 8, rect.bottom - 48)
    });
});

function showEdgeMenu(edge: AutoEdgeRef, at: { x: number; y: number }): void {
    var from = nodeByKey(state, edge.from);
    if (!from) { return; }
    edgeMenuOpen = openEdgeMenu({
        x: at.x, y: at.y,
        insertTitle: '在这条连线中间插入节点',
        deleteTitle: '断开这条连线',
        onInsert: function () {
            edgeMenuOpen = null;
            openPalette({
                types: paletteTypes(),
                x: at.x, y: at.y, title: '插入节点',
                onPick: function (type) {
                    var res = insertOnEdge(state, edge.from, edge.outlet, type);
                    if (res.state === state) { return; }
                    state = res.state;
                    relayoutAll();
                    selected = res.key || null;
                    markDirty('structure');
                    draw();
                }
            });
        },
        onDelete: function () {
            edgeMenuOpen = null;
            apply(disconnect(state, edge.from, edge.outlet), 'structure');
        }
    });
}
void edgeMenuOpen;

/* ---------- 拖拽节点 + 空白处平滑平移画布 ---------- */

var drag: AutoDrag | null = null;
var pan: CanvasPan | null = null;

nodesLayer.addEventListener('pointerdown', function (ev) {
    var target = targetOf(ev);
    var el = target && target.closest ? target.closest('.auto-node') : null;
    if (!el) { return; }
    ev.stopPropagation();
    closePalette();
    var n = nodeByKey(state, el.getAttribute('data-key'));
    if (!n) { return; }
    drag = { key: n.key, el: el as HTMLElement, startX: ev.clientX, startY: ev.clientY, origX: n.x, origY: n.y, moved: false };
    el.setAttribute('data-dragging', '1');
    if ((el as HTMLElement).setPointerCapture) { try { (el as HTMLElement).setPointerCapture(ev.pointerId); } catch (e) { /* ignore */ } }
    select(n.key);
});

nodesLayer.addEventListener('pointermove', function (ev) {
    if (!drag) { return; }
    var dx = (ev.clientX - drag.startX) / zoom;
    var dy = (ev.clientY - drag.startY) / zoom;
    if (!drag.moved && Math.abs(dx) < 3 && Math.abs(dy) < 3) { return; }
    drag.moved = true;
    state = moveNode(state, drag.key, drag.origX + dx, drag.origY + dy);
    var n = nodeByKey(state, drag.key);
    if (n) {
        drag.el.style.left = n.x + 'px';
        drag.el.style.top = n.y + 'px';
    }
    svgEl!.innerHTML = renderEdges(state, {});
    var ports = renderPorts(state, { doc: document, addLabel: '在此分支下添加节点' });
    if (ports) { portsLayer!.innerHTML = ''; portsLayer!.appendChild(ports); }
    ev.preventDefault();
});

function endDrag(): void {
    if (!drag) { return; }
    drag.el.removeAttribute('data-dragging');
    var moved = drag.moved;
    drag = null;
    if (moved) { markDirty('layout'); }
    draw();
}
nodesLayer.addEventListener('pointerup', endDrag);
nodesLayer.addEventListener('pointercancel', endDrag);

// 空白处拖拽平移（Pan）+ 点击空白收起右侧属性抽屉
canvasEl.addEventListener('pointerdown', function (ev) {
    if (ev.button !== 0) { return; }
    var target = targetOf(ev);
    if (target && target.closest && (target.closest('.auto-node') || target.closest('.auto-port') || target.closest('.auto-mini') || target.closest('.auto-edge'))) {
        return;
    }
    closePalette();
    pan = {
        startX: ev.clientX,
        startY: ev.clientY,
        origLeft: canvasEl!.scrollLeft,
        origTop: canvasEl!.scrollTop,
        moved: false
    };
    canvasEl!.setAttribute('data-panning', '1');
});

window.addEventListener('pointermove', function (ev) {
    if (!pan) { return; }
    var dx = ev.clientX - pan.startX;
    var dy = ev.clientY - pan.startY;
    if (!pan.moved && Math.abs(dx) < 4 && Math.abs(dy) < 4) { return; }
    pan.moved = true;
    canvasEl!.scrollLeft = pan.origLeft - dx;
    canvasEl!.scrollTop = pan.origTop - dy;
});

window.addEventListener('pointerup', function () {
    if (!pan) { return; }
    var wasMoved = pan.moved;
    pan = null;
    canvasEl!.removeAttribute('data-panning');
    if (!wasMoved && selected) {
        selected = null;
        draw();
    }
});

/* ---------- 画布右键快捷菜单（节点右键 + 空白处右键） ---------- */

function closeAutoCtx(): void {
    document.querySelectorAll('[data-auto-ctx="1"]').forEach(function (el) {
        if (el.parentNode) { el.parentNode.removeChild(el); }
    });
}

function mountAutoCtx(x: number, y: number, build: (menu: HTMLElement, close: () => void) => void): void {
    closePalette();
    closeAutoCtx();
    var menu = document.createElement('div');
    menu.className = 'auto-ctx-menu';
    menu.setAttribute('role', 'menu');
    menu.setAttribute('data-auto-ctx', '1');

    var closed = false;
    function close(): void {
        if (closed) { return; }
        closed = true;
        document.removeEventListener('pointerdown', onDoc, true);
        document.removeEventListener('keydown', onKey);
        if (menu.parentNode) { menu.parentNode.removeChild(menu); }
    }
    function onDoc(ev: PointerEvent): void {
        if (ev.target instanceof Node && menu.contains(ev.target)) { return; }
        close();
    }
    function onKey(ev: KeyboardEvent): void {
        if (ev.key === 'Escape') { close(); }
    }
    build(menu, close);
    menu.style.left = Math.max(8, x) + 'px';
    menu.style.top = Math.max(8, y) + 'px';
    document.body.appendChild(menu);
    var rect = menu.getBoundingClientRect();
    if (rect.right > window.innerWidth - 8) { menu.style.left = Math.max(8, window.innerWidth - rect.width - 8) + 'px'; }
    if (rect.bottom > window.innerHeight - 8) { menu.style.top = Math.max(8, window.innerHeight - rect.height - 8) + 'px'; }
    document.addEventListener('pointerdown', onDoc, true);
    document.addEventListener('keydown', onKey);
}

function addAutoCtxItem(menu: HTMLElement, label: string, danger: boolean, fn: () => void): void {
    var b = document.createElement('button');
    b.type = 'button';
    b.className = 'auto-ctx-item' + (danger ? ' auto-ctx-item--danger' : '');
    b.textContent = label;
    b.addEventListener('click', fn);
    menu.appendChild(b);
}

function addAutoCtxSep(menu: HTMLElement): void {
    var s = document.createElement('div');
    s.className = 'auto-ctx-sep';
    menu.appendChild(s);
}

canvasEl.addEventListener('contextmenu', function (ev) {
    ev.preventDefault();
    var target = targetOf(ev);
    var nodeEl = target && target.closest ? target.closest('.auto-node') : null;
    if (nodeEl) {
        var key = nodeEl.getAttribute('data-key');
        var n = nodeByKey(state, key);
        if (!n) { return; }
        select(n.key);
        var locked = meta.structureEditable === false;
        mountAutoCtx(ev.clientX, ev.clientY, function (menu, close) {
            var head = document.createElement('div');
            head.className = 'auto-ctx-title';
            head.textContent = nodeLabel(state, n!.type) + ' · 快捷操作';
            menu.appendChild(head);

            addAutoCtxItem(menu, '展开节点详情面板', false, function () {
                close();
                sidePinnedCollapsed = false;
                setSideOpen(true);
            });

            if (!locked) {
                var outs = outletsOf(state, n!.type);
                var freeOuts = outs.filter(function (o) { return !n!.out[o]; });
                if (freeOuts.length) {
                    addAutoCtxSep(menu);
                    var sub = document.createElement('div');
                    sub.className = 'auto-ctx-title';
                    sub.textContent = '从出口快速添加下一步';
                    menu.appendChild(sub);
                    freeOuts.forEach(function (outlet) {
                        addAutoCtxItem(menu, '+ ' + humanOutletLabel(outlet, n), false, function () {
                            close();
                            openPaletteAt(ev.clientX + 8, ev.clientY + 8, { from: n!.key, outlet: outlet }, null);
                        });
                    });
                }
                var connectedOuts = outs.filter(function (o) { return !!n!.out[o]; });
                if (connectedOuts.length) {
                    addAutoCtxSep(menu);
                    addAutoCtxItem(menu, '断开此节点的全部下游连线', false, function () {
                        close();
                        var next = state;
                        connectedOuts.forEach(function (o) { next = disconnect(next, n!.key, o); });
                        apply(next, 'structure');
                    });
                }
                if (n!.key !== state.entry) {
                    addAutoCtxSep(menu);
                    addAutoCtxItem(menu, '删除此节点', true, function () {
                        close();
                        deleteSelected();
                    });
                }
            }
        });
        return;
    }

    // 空白处右键：直接在此位置添加常用节点 / 自动整理 / 重置缩放 / 保存
    var rect = canvasEl!.getBoundingClientRect();
    var dropPos = {
        x: Math.max(24, Math.round((ev.clientX - rect.left + canvasEl!.scrollLeft) / zoom - NODE_W / 2)),
        y: Math.max(24, Math.round((ev.clientY - rect.top + canvasEl!.scrollTop) / zoom - NODE_H / 2))
    };
    mountAutoCtx(ev.clientX, ev.clientY, function (menu, close) {
        var head = document.createElement('div');
        head.className = 'auto-ctx-title';
        head.textContent = '画布快捷操作 · 添加节点';
        menu.appendChild(head);
        var chips = document.createElement('div');
        chips.className = 'auto-ctx-chips';
        paletteTypes().forEach(function (t) {
            if (t.disabled) { return; }
            var c = document.createElement('button');
            c.type = 'button';
            c.className = 'auto-tag-chip';
            c.textContent = '+ ' + (t.label || t.value);
            c.addEventListener('click', function () {
                close();
                addAt(t.value, dropPos, null);
            });
            chips.appendChild(c);
        });
        menu.appendChild(chips);
        addAutoCtxSep(menu);
        addAutoCtxItem(menu, '自动整理树状布局', false, function () {
            close();
            relayoutAll();
            applyZoom(1);
            markDirty('layout');
            draw();
        });
        addAutoCtxItem(menu, '重置缩放（100%）', false, function () { close(); applyZoom(1); });
        addAutoCtxItem(menu, '保存流程', false, function () { close(); saveSmart(); });
    });
});

/* ---------- 键盘 ---------- */

document.addEventListener('keydown', function (ev) {
    if ((ev.ctrlKey || ev.metaKey) && (ev.key === 's' || ev.key === 'S')) {
        ev.preventDefault();
        saveSmart();
        return;
    }
    if ((ev.ctrlKey || ev.metaKey) && (ev.key === 'z' || ev.key === 'Z')) {
        ev.preventDefault();
        if (ev.shiftKey) { doRedo(); } else { doUndo(); }
        return;
    }
    if ((ev.ctrlKey || ev.metaKey) && (ev.key === 'y' || ev.key === 'Y')) {
        ev.preventDefault();
        doRedo();
        return;
    }
    var target = targetOf(ev);
    var tag = (target && target.tagName) || '';
    if (tag === 'INPUT' || tag === 'SELECT' || tag === 'TEXTAREA') { return; }

    if (ev.key === 'Escape' && selected) {
        selected = null;
        draw();
        return;
    }
    if ((ev.key === 'Delete' || ev.key === 'Backspace') && selected) {
        ev.preventDefault();
        deleteSelected();
        return;
    }
    if (!selected) { return; }
    var step = ev.shiftKey ? 40 : 8;
    var dx = 0, dy = 0;
    if (ev.key === 'ArrowLeft') { dx = -step; }
    else if (ev.key === 'ArrowRight') { dx = step; }
    else if (ev.key === 'ArrowUp') { dy = -step; }
    else if (ev.key === 'ArrowDown') { dy = step; }
    else { return; }
    ev.preventDefault();
    var n = nodeByKey(state, selected);
    if (!n) { return; }
    state = moveNode(state, n.key, n.x + dx, n.y + dy);
    markDirty('layout');
    draw();
});

var deleteBtn = document.getElementById('autoDeleteNode');
if (deleteBtn) { deleteBtn.addEventListener('click', deleteSelected); }

function deleteSelected(): void {
    if (!selected) { return; }
    if (meta.structureEditable === false) { setStatus('流程启用中，结构不可改。先暂停流程再改。'); return; }
    var n = nodeByKey(state, selected);
    if (!n) { return; }
    if (n.key === state.entry) { setStatus('起点节点不能删除。'); return; }
    state = removeNode(state, selected);
    selected = null;
    markDirty('structure');
    draw();
}

/* ---------- 撤销 / 重做 / 自动整理 / 缩略图 ---------- */

function doUndo(): void {
    var next = undo(state);
    if (next === state) { return; }
    state = next;
    if (selected && !nodeByKey(state, selected)) { selected = null; }
    markDirty('structure');
    draw();
}

function doRedo(): void {
    var next = redo(state);
    if (next === state) { return; }
    state = next;
    if (selected && !nodeByKey(state, selected)) { selected = null; }
    markDirty('structure');
    draw();
}

if (undoBtn) { undoBtn.addEventListener('click', doUndo); }
if (redoBtn) { redoBtn.addEventListener('click', doRedo); }
if (fitBtn) {
    fitBtn.addEventListener('click', function () {
        relayoutAll();
        applyZoom(1);
        canvasEl!.scrollTo({ left: 0, top: 0, behavior: 'smooth' });
        markDirty('layout');
        draw();
        setStatus('已按树状结构自动整理');
    });
}
if (miniMapEl) {
    miniMapEl.addEventListener('click', function (ev) {
        var rect = miniMapEl!.getBoundingClientRect();
        var fx = Math.max(0, Math.min(1, (ev.clientX - rect.left) / rect.width));
        var fy = Math.max(0, Math.min(1, (ev.clientY - rect.top) / rect.height));
        var maxX = 0, maxY = 0;
        state.nodes.forEach(function (n) {
            maxX = Math.max(maxX, (n.x || 0) + NODE_W);
            maxY = Math.max(maxY, (n.y || 0) + NODE_H);
        });
        canvasEl!.scrollTo(
            Math.max(0, fx * maxX * zoom - canvasEl!.clientWidth / 2),
            Math.max(0, fy * maxY * zoom - canvasEl!.clientHeight / 2)
        );
    });
}

if (nameEl) { nameEl.addEventListener('input', function () { markDirty('structure'); }); }
if (triggerEl) { triggerEl.addEventListener('change', function () { markDirty('structure'); }); }
if (freqEl) { freqEl.addEventListener('change', function () { markDirty('structure'); }); }

/* ---------- 统一保存（结构变更走 /save，仅坐标变更或运行中走 /layout） ---------- */

function csrf(): string {
    var m = document.querySelector('meta[name="csrf-token"]');
    return m ? (m.getAttribute('content') || '') : '';
}

function saveSmart(): void {
    var id = meta.automationId || 0;
    if (id > 0 && (meta.structureEditable === false || (!structureDirty && layoutDirty))) {
        savePositionsOnly(id);
        return;
    }
    saveStructure();
}

function saveStructure(): void {
    if (meta.structureEditable === false) {
        setStatus('流程启用中，结构不可改；仅拖动位置可直接保存。');
        return;
    }
    var name = nameEl ? String(nameEl.value || '').trim() : (meta.name || '');
    if (!name) {
        setStatus('请先填写流程名称');
        if (nameEl) { nameEl.focus(); }
        return;
    }
    var triggerType = (triggerEl && triggerEl.value) || meta.triggerType || 'manual';
    var triggerFrequency = (freqEl && freqEl.value) || meta.triggerFrequency || 'every_time';
    if (saveBarBtn) { saveBarBtn.disabled = true; }
    setStatus('保存中…', true);
    var saveStatus = 0;
    fetch('/api/mail/automation/save', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json', Accept: 'application/json', 'X-CSRF-Token': csrf() },
        credentials: 'same-origin',
        redirect: 'error',
        body: JSON.stringify({
            id: meta.automationId || 0,
            name: name,
            description: meta.description || '',
            triggerType: triggerType,
            triggerParams: triggerType === (meta.triggerType || 'manual') ? (meta.triggerParams || {}) : {},
            triggerFrequency: triggerFrequency,
            definition: toDefinition(state)
        } satisfies Pick<SaveAutomationReq, 'id' | 'name' | 'description' | 'triggerType' | 'triggerParams' | 'triggerFrequency' | 'definition'>)
    }).then(function (r): Promise<unknown> {
        saveStatus = r.status;
        var ct = (r.headers && typeof r.headers.get === 'function' ? r.headers.get('content-type') : '') || '';
        if (ct !== '' && ct.toLowerCase().indexOf('application/json') === -1) return Promise.resolve(null);
        return r.json().catch(function () { return null; });
    }).then(function (raw: unknown) {
        if (saveBarBtn) { saveBarBtn.disabled = false; }
        var body = raw && typeof raw === 'object' && !Array.isArray(raw) ? (raw as Record<string, unknown>) : null;
        var data = body && body['data'] && typeof body['data'] === 'object' && !Array.isArray(body['data'])
            ? (body['data'] as Partial<AutoSaveReceipt>)
            : null;
        if (saveStatus >= 200 && saveStatus < 300 && body && body['code'] === 200 && data) {
            adoptSaved(data);
            structureDirty = false;
            layoutDirty = false;
            setStatus('已保存' + (data.version ? '（v' + data.version + '）' : ''));
        } else {
            var msg = body && typeof body['message'] === 'string' && body['message'] ? body['message'] : '未知错误';
            setStatus('保存失败：' + msg, true);
        }
    })['catch'](function () {
        if (saveBarBtn) { saveBarBtn.disabled = false; }
        setStatus('保存失败：网络错误', true);
    });
}

function savePositionsOnly(id: number): void {
    if (saveBarBtn) { saveBarBtn.disabled = true; }
    setStatus('正在保存布局位置…', true);
    var positions: NonNullable<SaveAutomationLayoutReq['positions']> = {};
    state.nodes.forEach(function (n) { positions[n.key] = { x: n.x, y: n.y }; });
    var layoutStatus = 0;
    fetch('/api/mail/automation/layout', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json', Accept: 'application/json', 'X-CSRF-Token': csrf() },
        credentials: 'same-origin',
        redirect: 'error',
        body: JSON.stringify({ id: id, positions: positions } satisfies SaveAutomationLayoutReq)
    }).then(function (r): Promise<unknown> {
        layoutStatus = r.status;
        var ct = (r.headers && typeof r.headers.get === 'function' ? r.headers.get('content-type') : '') || '';
        if (ct !== '' && ct.toLowerCase().indexOf('application/json') === -1) return Promise.resolve(null);
        return r.json().catch(function () { return null; });
    }).then(function (raw: unknown) {
        if (saveBarBtn) { saveBarBtn.disabled = false; }
        var body = raw && typeof raw === 'object' && !Array.isArray(raw) ? (raw as Record<string, unknown>) : null;
        if (layoutStatus >= 200 && layoutStatus < 300 && body && body['code'] === 200) {
            layoutDirty = false;
            setStatus('布局位置已保存（版本号不变）');
        } else {
            var msg = body && typeof body['message'] === 'string' && body['message'] ? body['message'] : '未知错误';
            setStatus('保存失败：' + msg, true);
        }
    })['catch'](function () {
        if (saveBarBtn) { saveBarBtn.disabled = false; }
        setStatus('保存失败：网络错误', true);
    });
}

function adoptSaved(item: Partial<AutoSaveReceipt>): void {
    if (item.id) {
        meta.automationId = item.id;
        if (typeof window.history !== 'undefined' && window.history.replaceState) {
            var url = new URL(window.location.href);
            url.searchParams.set('id', String(item.id));
            window.history.replaceState({}, '', url.toString());
        }
    }
    if (item.version) { meta.version = item.version; }
    if (item.status) { meta.status = item.status; }
    if (item.name) { meta.name = item.name; }
    if (item.triggerType) { meta.triggerType = item.triggerType; }
    if (item.triggerFrequency) { meta.triggerFrequency = item.triggerFrequency; }
    var badge = document.getElementById('autoVersionBadge');
    if (badge) { badge.textContent = 'v' + (item.version || 1) + ' · ' + (item.status || 'draft'); }
    savedDef = snapshot(state);
}

if (saveBarBtn) { saveBarBtn.addEventListener('click', saveSmart); }
if (propForm) {
    propForm.addEventListener('submit', function (ev) {
        ev.preventDefault();
        saveSmart();
    });
}

window.addEventListener('beforeunload', function (ev) {
    if (!isDirty()) { return; }
    ev.preventDefault();
    ev.returnValue = '';
});

/* ---------- 启动 ---------- */

draw();
if (meta.isNew || !state.nodes.length) {
    setStatus('点节点底部 + 号向下搭建分支，拖动空白处可平移画布');
}
