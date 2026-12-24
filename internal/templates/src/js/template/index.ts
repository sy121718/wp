// template/index.js — 邮件模板所见即所得编辑器入口（T69）。

import {
    BLOCK_SPEC, PALETTE_BLOCKS, DYNAMIC_FIELDS, DYNAMIC_GROUP_LABELS,
    normalizeTree, addChild, smartInsertBlock, insertBlockNear, relocateNode,
    removeNode, duplicateNode, moveNode, setAttr, setText,
    findNode, toJSON, clone, extractVariables, dynamicFieldLabel,
    type TemplateNode, type TemplateTree
} from './state.js';
import { renderTree, addableTypes } from './tree.js';
import { renderAttrs, insertAtCursor } from './attrs.js';

type TplEditorMeta = import('../ui/application-json.generated.d.ts').TemplateEditorMeta;
type SaveTemplateReq = import('../ui/application-json.generated.d.ts').SaveTemplateReq;
type SaveResponse = WPHTTP<import('../ui/browser-contracts.generated.d.ts').TemplateItem>;

function readJSON<T>(id: string, fallback: T): T {
    var el = document.getElementById(id);
    if (!el) { return fallback; }
    try { return JSON.parse(el.textContent || '') as T; } catch (e) { return fallback; }
}

var meta = readJSON<Partial<TplEditorMeta>>('tplEditorMeta', {});
var tree = normalizeTree(meta.tree);
var history: TemplateTree[] = [];
var future: TemplateTree[] = [];
var selected: string | null = null;
var dirty = false;
var zoom = 1;
var dragPayload: { kind: 'palette'; type: string } | { kind: 'node'; key: string } | null = null;
var statusTimer: number | null = null;
var rightPinnedCollapsed = false;

/* ---------- DOM 引用 ---------- */

var paletteBox = document.getElementById('tplPalette');
var treeBox = document.getElementById('tplTree');
var canvasBox = document.getElementById('tplCanvas');
var attrsBox = document.getElementById('tplAttrs');
var rightTitleEl = document.getElementById('tplRightTitle');
var previewFrame = document.getElementById('tplPreview');
var previewCard = document.getElementById('tplPreviewCard');
var previewTextEl = document.getElementById('tplPreviewText');
var editStage = document.getElementById('tplEditStage');
var previewStage = document.getElementById('tplPreviewStage');
var statusEl = document.getElementById('tplStatus');
var subjectEl = document.getElementById('tplSubject') as HTMLInputElement | null;
var varsEl = document.getElementById('tplVars') as HTMLInputElement | null;

var leftPane = document.getElementById('tplLeft');
var rightPane = document.getElementById('tplRight');
var settingsBar = document.getElementById('tplSettingsBar');
var toggleLeftBtn = document.getElementById('tplToggleLeft') as HTMLButtonElement | null;
var toggleRightBtn = document.getElementById('tplToggleRight') as HTMLButtonElement | null;
var toggleSettingsBtn = document.getElementById('tplToggleSettings') as HTMLButtonElement | null;
var closeLeftBtn = document.getElementById('tplCloseLeft') as HTMLButtonElement | null;
var closeRightBtn = document.getElementById('tplCloseRight') as HTMLButtonElement | null;
var expandLeftTab = document.getElementById('tplExpandLeftTab') as HTMLButtonElement | null;
var expandRightTab = document.getElementById('tplExpandRightTab') as HTMLButtonElement | null;

var tabBlocksBtn = document.getElementById('tplTabBlocks');
var tabTreeBtn = document.getElementById('tplTabTree');
var blocksPane = document.getElementById('tplBlocksPane');
var treePane = document.getElementById('tplTreePane');

var modeEditBtn = document.getElementById('tplModeEdit');
var modePreviewBtn = document.getElementById('tplModePreview');
var widthDesktopBtn = document.getElementById('tplWidthDesktop');
var widthMobileBtn = document.getElementById('tplWidthMobile');
var zoomInBtn = document.getElementById('tplZoomIn');
var zoomOutBtn = document.getElementById('tplZoomOut');
var zoomResetBtn = document.getElementById('tplZoomReset');
var workspaceEl = document.getElementById('tplWorkspace');
var subjectVarsBtn = document.getElementById('tplSubjectVarsBtn');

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

function syncAutoVariables(): void {
    if (!varsEl) { return; }
    var subj = subjectEl ? subjectEl.value : '';
    var autoVars = extractVariables(subj, tree);
    if (autoVars.length) { varsEl.value = autoVars.join(', '); }
}

function markDirty(): void {
    dirty = true;
    syncAutoVariables();
    setStatus('有未保存的改动（Ctrl+S 保存）', true);
}

/* ---------- 侧栏折叠与标签切换 ---------- */

function setLeftOpen(open: boolean): void {
    if (!leftPane) { return; }
    if (open) { leftPane.removeAttribute('data-collapsed'); }
    else { leftPane.setAttribute('data-collapsed', '1'); }
    if (toggleLeftBtn) { toggleLeftBtn.setAttribute('aria-pressed', open ? 'true' : 'false'); }
    if (expandLeftTab) { expandLeftTab.hidden = open; }
}

function setRightOpen(open: boolean): void {
    if (!rightPane) { return; }
    if (open) { rightPane.removeAttribute('data-collapsed'); }
    else { rightPane.setAttribute('data-collapsed', '1'); }
    if (toggleRightBtn) { toggleRightBtn.setAttribute('aria-pressed', open ? 'true' : 'false'); }
    if (expandRightTab) { expandRightTab.hidden = open; }
}

if (toggleLeftBtn) {
    toggleLeftBtn.addEventListener('click', function () {
        var collapsed = leftPane ? leftPane.getAttribute('data-collapsed') === '1' : false;
        setLeftOpen(collapsed);
    });
}
if (closeLeftBtn) { closeLeftBtn.addEventListener('click', function () { setLeftOpen(false); }); }
if (expandLeftTab) { expandLeftTab.addEventListener('click', function () { setLeftOpen(true); }); }

if (toggleRightBtn) {
    toggleRightBtn.addEventListener('click', function () {
        var collapsed = rightPane ? rightPane.getAttribute('data-collapsed') === '1' : false;
        rightPinnedCollapsed = !collapsed;
        setRightOpen(collapsed);
    });
}
if (closeRightBtn) {
    closeRightBtn.addEventListener('click', function () {
        rightPinnedCollapsed = true;
        setRightOpen(false);
    });
}
if (expandRightTab) {
    expandRightTab.addEventListener('click', function () {
        rightPinnedCollapsed = false;
        setRightOpen(true);
    });
}

if (toggleSettingsBtn && settingsBar) {
    toggleSettingsBtn.addEventListener('click', function () {
        var nextHidden = !settingsBar!.hidden;
        settingsBar!.hidden = nextHidden;
        toggleSettingsBtn!.setAttribute('aria-pressed', nextHidden ? 'false' : 'true');
    });
}

function switchLeftTab(tab: 'blocks' | 'tree'): void {
    if (blocksPane) { blocksPane.hidden = tab !== 'blocks'; }
    if (treePane) { treePane.hidden = tab !== 'tree'; }
    if (tabBlocksBtn) {
        tabBlocksBtn.setAttribute('aria-selected', tab === 'blocks' ? 'true' : 'false');
        if (tab === 'blocks') { tabBlocksBtn.setAttribute('data-active', '1'); }
        else { tabBlocksBtn.removeAttribute('data-active'); }
    }
    if (tabTreeBtn) {
        tabTreeBtn.setAttribute('aria-selected', tab === 'tree' ? 'true' : 'false');
        if (tab === 'tree') { tabTreeBtn.setAttribute('data-active', '1'); }
        else { tabTreeBtn.removeAttribute('data-active'); }
    }
}
if (tabBlocksBtn) { tabBlocksBtn.addEventListener('click', function () { switchLeftTab('blocks'); }); }
if (tabTreeBtn) { tabTreeBtn.addEventListener('click', function () { switchLeftTab('tree'); }); }

function switchMode(mode: 'edit' | 'preview'): void {
    if (editStage) { editStage.hidden = mode !== 'edit'; }
    if (previewStage) { previewStage.hidden = mode !== 'preview'; }
    if (modeEditBtn) {
        if (mode === 'edit') { modeEditBtn.setAttribute('data-active', '1'); }
        else { modeEditBtn.removeAttribute('data-active'); }
    }
    if (modePreviewBtn) {
        if (mode === 'preview') { modePreviewBtn.setAttribute('data-active', '1'); }
        else { modePreviewBtn.removeAttribute('data-active'); }
    }
    if (mode === 'preview' && dirty) {
        setStatus('当前有未保存改动，点「保存」后发信预览将同步最新编译结果');
    }
}
if (modeEditBtn) { modeEditBtn.addEventListener('click', function () { switchMode('edit'); }); }
if (modePreviewBtn) { modePreviewBtn.addEventListener('click', function () { switchMode('preview'); }); }

function switchWidth(w: 'desktop' | 'mobile'): void {
    if (canvasBox) { canvasBox.setAttribute('data-width', w); }
    if (previewCard) { previewCard.setAttribute('data-width', w); }
    if (widthDesktopBtn) {
        if (w === 'desktop') { widthDesktopBtn.setAttribute('data-active', '1'); }
        else { widthDesktopBtn.removeAttribute('data-active'); }
    }
    if (widthMobileBtn) {
        if (w === 'mobile') { widthMobileBtn.setAttribute('data-active', '1'); }
        else { widthMobileBtn.removeAttribute('data-active'); }
    }
}
if (widthDesktopBtn) { widthDesktopBtn.addEventListener('click', function () { switchWidth('desktop'); }); }
if (widthMobileBtn) { widthMobileBtn.addEventListener('click', function () { switchWidth('mobile'); }); }

/* ---------- 画布缩放 ---------- */

function applyZoom(next: number): void {
    zoom = Math.max(0.5, Math.min(1.5, Math.round(next * 100) / 100));
    if (canvasBox) { canvasBox.style.transform = zoom === 1 ? '' : ('scale(' + zoom + ')'); }
    if (zoomResetBtn) { zoomResetBtn.textContent = Math.round(zoom * 100) + '%'; }
}
if (zoomInBtn) { zoomInBtn.addEventListener('click', function () { applyZoom(zoom + 0.1); }); }
if (zoomOutBtn) { zoomOutBtn.addEventListener('click', function () { applyZoom(zoom - 0.1); }); }
if (zoomResetBtn) { zoomResetBtn.addEventListener('click', function () { applyZoom(1); }); }
if (workspaceEl) {
    workspaceEl.addEventListener('wheel', function (ev) {
        if (!(ev.ctrlKey || ev.metaKey)) { return; }
        ev.preventDefault();
        applyZoom(zoom + (ev.deltaY < 0 ? 0.08 : -0.08));
    }, { passive: false });
}

/* ---------- 状态变更（支持局部刷新，避免打字丢焦点） ---------- */

function apply(next: TemplateTree, rebuildAttrs: boolean = true): void {
    if (next === tree) { return; }
    history.push(clone(tree));
    if (history.length > 50) { history.shift(); }
    future = [];
    tree = next;
    markDirty();
    render(rebuildAttrs);
}

function undo(): void {
    if (!history.length) { return; }
    future.push(clone(tree));
    tree = history.pop() as TemplateTree;
    markDirty();
    render(true);
}

function redo(): void {
    if (!future.length) { return; }
    history.push(clone(tree));
    tree = future.pop() as TemplateTree;
    markDirty();
    render(true);
}

/* ---------- 左侧组件库 ---------- */

function renderPalette(): void {
    if (!paletteBox) { return; }
    paletteBox.innerHTML = '';
    PALETTE_BLOCKS.forEach(function (type) {
        var spec = BLOCK_SPEC[type];
        if (!spec) { return; }
        var card = document.createElement('button');
        card.type = 'button';
        card.className = 'tpl-palette-card';
        card.draggable = true;
        card.addEventListener('dragstart', function (ev) {
            dragPayload = { kind: 'palette', type: type };
            if (ev.dataTransfer) {
                ev.dataTransfer.effectAllowed = 'copy';
                ev.dataTransfer.setData('text/plain', 'palette:' + type);
            }
        });
        card.addEventListener('dragend', function () { dragPayload = null; clearDropHints(); });
        var icon = document.createElement('span');
        icon.className = 'tpl-palette-icon';
        icon.textContent = spec.icon || '+';
        var name = document.createElement('span');
        name.className = 'tpl-palette-name';
        name.textContent = spec.label;
        card.appendChild(icon);
        card.appendChild(name);
        if (spec.desc) {
            var desc = document.createElement('span');
            desc.className = 'tpl-palette-desc';
            desc.textContent = spec.desc;
            card.appendChild(desc);
        }
        card.addEventListener('click', function () {
            var res = smartInsertBlock(tree, selected, type);
            selected = res.key;
            if (!rightPinnedCollapsed) { setRightOpen(true); }
            apply(res.tree, true);
        });
        paletteBox!.appendChild(card);
    });
}

/* ---------- 所见即所得真画布渲染 ---------- */

function render(rebuildAttrs: boolean = true): void {
    renderTreeInto();
    renderWYSIWYG();
    if (rebuildAttrs) { renderAttrsInto(); }
    renderUndoState();
}

function renderTreeInto(): void {
    if (!treeBox) { return; }
    treeBox.innerHTML = '';
    treeBox.appendChild(renderTree(tree, {
        selected: selected,
        onSelect: select,
        onAdd: openAddMenu,
        onMove: function (key, dir) { apply(moveNode(tree, key, dir), false); },
        onDelete: function (key) {
            if (selected === key) { selected = null; }
            apply(removeNode(tree, key), true);
        }
    }));
}

function renderWYSIWYG(): void {
    if (!canvasBox) { return; }
    canvasBox.innerHTML = '';
    if (!tree.root.children.length) {
        var empty = document.createElement('div');
        empty.className = 'tpl-sheet-empty';
        empty.textContent = '邮件内容为空，请点击左侧「组件库」添加文本、按钮、图片或商品卡片。';
        canvasBox.appendChild(empty);
        return;
    }
    tree.root.children.forEach(function (child) {
        canvasBox!.appendChild(renderVisualNode(child));
    });
}

function renderVisualNode(node: TemplateNode): HTMLElement {
    var a = node.attrs || {};

    if (node.type === 'section' || node.type === 'wrapper') {
        var sec = document.createElement('div');
        sec.className = 'tpl-w-section';
        sec.setAttribute('data-key', node.key);
        if (selected === node.key) { sec.setAttribute('data-selected', '1'); }
        if (a['background-color']) { sec.style.backgroundColor = a['background-color']; }
        sec.style.padding = a.padding || '12px';
        sec.appendChild(makeToolsBar(node));

        var row = document.createElement('div');
        row.className = 'tpl-w-row';
        node.children.forEach(function (ch) { row.appendChild(renderVisualNode(ch)); });
        sec.appendChild(row);
        sec.addEventListener('click', function (ev) {
            ev.stopPropagation();
            select(node.key);
        });
        return sec;
    }

    if (node.type === 'column' || node.type === 'group') {
        var col = document.createElement('div');
        col.className = 'tpl-w-col';
        col.setAttribute('data-key', node.key);
        if (selected === node.key) { col.setAttribute('data-selected', '1'); }
        if (a['background-color']) { col.style.backgroundColor = a['background-color']; }
        if (a.padding) { col.style.padding = a.padding; }
        node.children.forEach(function (ch) { col.appendChild(renderVisualNode(ch)); });
        col.addEventListener('click', function (ev) {
            ev.stopPropagation();
            select(node.key);
        });
        return col;
    }

    var box = document.createElement('div');
    box.className = 'tpl-w-block';
    box.setAttribute('data-key', node.key);
    box.draggable = true;
    if (selected === node.key) { box.setAttribute('data-selected', '1'); }
    if (a.padding) { box.style.padding = a.padding; }
    else { box.style.padding = '6px 8px'; }
    box.appendChild(makeToolsBar(node));
    wireBlockDragAndContext(box, node);

    if (node.type === 'text' || node.type === 'social') {
        var txt = document.createElement('div');
        txt.className = 'tpl-w-text';
        if (a.color) { txt.style.color = a.color; }
        if (a['font-size']) { txt.style.fontSize = a['font-size']; }
        if (a['line-height']) { txt.style.lineHeight = a['line-height']; }
        if (a['text-align']) { txt.style.textAlign = a['text-align']; }
        // 把文本安全渲染并把 {{.var}} 高亮为中文动态字段徽标
        renderRichTextPreview(txt, node.text || '（空文本块）');
        box.appendChild(txt);
    } else if (node.type === 'button') {
        var bw = document.createElement('div');
        bw.className = 'tpl-w-btn-wrap';
        if (a['text-align']) { bw.style.textAlign = a['text-align']; }
        var btn = document.createElement('span');
        btn.className = 'tpl-w-btn';
        if (a['background-color']) { btn.style.backgroundColor = a['background-color']; }
        if (a.color) { btn.style.color = a.color; }
        btn.textContent = node.text || '按钮';
        bw.appendChild(btn);
        box.appendChild(bw);
    } else if (node.type === 'image') {
        if (a.src) {
            var img = document.createElement('img');
            img.className = 'tpl-w-img';
            img.src = a.src;
            img.alt = a.alt || '';
            if (a.width) { img.style.width = a.width; }
            box.appendChild(img);
        } else {
            var ph = document.createElement('div');
            ph.className = 'tpl-w-img-ph';
            ph.textContent = '图片占位：在右侧属性栏填写图片地址';
            box.appendChild(ph);
        }
    } else if (node.type === 'divider') {
        var hr = document.createElement('hr');
        hr.className = 'tpl-w-divider';
        box.appendChild(hr);
    } else if (node.type === 'spacer') {
        var sp = document.createElement('div');
        sp.className = 'tpl-w-spacer';
        var h = Math.max(12, parseInt(a.height || '24', 10) || 24);
        sp.style.height = h + 'px';
        sp.textContent = '留白 ' + h + 'px';
        box.appendChild(sp);
    } else if (node.type === 'product_card') {
        var pc = document.createElement('div');
        pc.className = 'tpl-w-product';
        var th = document.createElement('div');
        th.className = 'tpl-w-product-thumb';
        th.textContent = '◈';
        var info = document.createElement('div');
        info.className = 'tpl-w-product-info';
        info.innerHTML = '<strong>动态商品卡片</strong>';
        var pid = document.createElement('div');
        pid.className = 'tpl-w-product-id';
        pid.textContent = a.product_id ? ('已绑定商品 ID：' + a.product_id + '（发信时自动填充商品图与价格）') : '点击在右侧填写商品 ID';
        info.appendChild(pid);
        pc.appendChild(th);
        pc.appendChild(info);
        box.appendChild(pc);
    } else {
        var raw = document.createElement('div');
        raw.className = 'tpl-w-raw';
        raw.textContent = node.text || '（空片段）';
        box.appendChild(raw);
    }

    box.addEventListener('click', function (ev) {
        ev.stopPropagation();
        select(node.key);
    });
    return box;
}

/** renderRichTextPreview 在画布上安全渲染纯文本/简单标题，并将 {{.key}} 显示为直观中文徽标。 */
function renderRichTextPreview(container: HTMLElement, raw: string): void {
    // 去掉可能存在的旧模板简单标签，按块分段展示，防止 XSS 且保持可读性
    var clean = raw
        .replace(/<\/?(p|div|h1|h2|h3|br)\b[^>]*>/gi, '\n')
        .replace(/<[^>]+>/g, '')
        .replace(/\n{3,}/g, '\n\n')
        .trim();
    var lines = clean.split('\n');
    lines.forEach(function (line, li) {
        if (li > 0) { container.appendChild(document.createElement('br')); }
        var re = /\{\{\s*\.([a-zA-Z0-9_]+)\s*\}\}/g;
        var last = 0;
        var m: RegExpExecArray | null;
        while ((m = re.exec(line)) !== null) {
            if (m.index > last) {
                container.appendChild(document.createTextNode(line.slice(last, m.index)));
            }
            var pill = document.createElement('span');
            pill.className = 'tpl-var-pill';
            pill.textContent = dynamicFieldLabel(m[1]);
            pill.title = '{{.' + m[1] + '}}';
            container.appendChild(pill);
            last = re.lastIndex;
        }
        if (last < line.length) {
            container.appendChild(document.createTextNode(line.slice(last)));
        }
    });
}

function makeToolsBar(node: TemplateNode): HTMLElement {
    var spec = BLOCK_SPEC[node.type] || { label: node.type };
    var bar = document.createElement('div');
    bar.className = 'tpl-w-tools';
    var tag = document.createElement('span');
    tag.className = 'tpl-w-tool-tag';
    tag.textContent = spec.label;
    bar.appendChild(tag);

    [
        { t: '↑', tip: '上移', fn: function () { apply(moveNode(tree, node.key, -1), false); } },
        { t: '↓', tip: '下移', fn: function () { apply(moveNode(tree, node.key, 1), false); } },
        { t: '⧉', tip: '复制', fn: function () {
            var res = duplicateNode(tree, node.key);
            if (res.key) { selected = res.key; apply(res.tree, true); }
        } },
        { t: '×', tip: '删除', fn: function () {
            if (selected === node.key) { selected = null; }
            apply(removeNode(tree, node.key), true);
        } }
    ].forEach(function (it) {
        var b = document.createElement('button');
        b.type = 'button';
        b.className = 'tpl-w-tool-btn';
        b.textContent = it.t;
        b.title = it.tip;
        b.addEventListener('click', function (ev) {
            ev.stopPropagation();
            it.fn();
        });
        bar.appendChild(b);
    });
    return bar;
}

function renderAttrsInto(): void {
    if (!attrsBox) { return; }
    attrsBox.innerHTML = '';
    var hit = selected ? findNode(tree, selected) : null;
    if (!hit) {
        if (rightTitleEl) { rightTitleEl.textContent = '属性设置'; }
        var hint = document.createElement('p');
        hint.className = 'tpl-attr-hint';
        hint.textContent = '在画布中点击任意组件（文字、按钮、图片、商品卡片等），即可在此编辑它的内容、样式与动态字段绑定。';
        attrsBox.appendChild(hint);
        return;
    }
    var spec = BLOCK_SPEC[hit.node.type] || { label: hit.node.type };
    if (rightTitleEl) { rightTitleEl.textContent = spec.label + '属性'; }
    attrsBox.appendChild(renderAttrs(hit.node, {
        // 输入时 rebuildAttrs=false，只刷新中间画布与大纲，彻底不丢焦点！
        onText: function (key: string, v: string) { apply(setText(tree, key, v), false); },
        onAttr: function (key: string, attr: string, v: string) { apply(setAttr(tree, key, attr, v), false); }
    }));
}

function renderUndoState(): void {
    var undoBtn = document.getElementById('tplUndo') as HTMLButtonElement | null;
    var redoBtn = document.getElementById('tplRedo') as HTMLButtonElement | null;
    if (undoBtn) { undoBtn.disabled = history.length === 0; }
    if (redoBtn) { redoBtn.disabled = future.length === 0; }
}

function select(key: string): void {
    selected = key;
    if (!rightPinnedCollapsed) { setRightOpen(true); }
    render(true);
}

/* ---------- 拖拽插入/排序 + 右键快捷菜单 ---------- */

function clearDropHints(): void {
    document.querySelectorAll('[data-drop-pos]').forEach(function (el) { el.removeAttribute('data-drop-pos'); });
    if (canvasBox) { canvasBox.removeAttribute('data-drop-empty'); }
}

function closeContextMenu(): void {
    document.querySelectorAll('[data-tpl-ctx="1"]').forEach(function (el) {
        if (el.parentNode) { el.parentNode.removeChild(el); }
    });
}

function wireBlockDragAndContext(box: HTMLElement, node: TemplateNode): void {
    box.addEventListener('dragstart', function (ev) {
        ev.stopPropagation();
        dragPayload = { kind: 'node', key: node.key };
        box.setAttribute('data-dragging', '1');
        if (ev.dataTransfer) {
            ev.dataTransfer.effectAllowed = 'move';
            ev.dataTransfer.setData('text/plain', 'node:' + node.key);
        }
    });
    box.addEventListener('dragend', function () {
        box.removeAttribute('data-dragging');
        dragPayload = null;
        clearDropHints();
    });
    box.addEventListener('dragover', function (ev) {
        if (!dragPayload) { return; }
        if (dragPayload.kind === 'node' && dragPayload.key === node.key) { return; }
        ev.preventDefault();
        ev.stopPropagation();
        var rect = box.getBoundingClientRect();
        var pos = (ev.clientY - rect.top) < rect.height / 2 ? 'before' : 'after';
        clearDropHints();
        box.setAttribute('data-drop-pos', pos);
    });
    box.addEventListener('drop', function (ev) {
        if (!dragPayload) { return; }
        ev.preventDefault();
        ev.stopPropagation();
        var rect = box.getBoundingClientRect();
        var pos: 'before' | 'after' = (ev.clientY - rect.top) < rect.height / 2 ? 'before' : 'after';
        var payload = dragPayload;
        dragPayload = null;
        clearDropHints();
        if (payload.kind === 'palette') {
            var res = insertBlockNear(tree, node.key, pos, payload.type);
            selected = res.key;
            if (!rightPinnedCollapsed) { setRightOpen(true); }
            apply(res.tree, true);
        } else if (payload.key !== node.key) {
            apply(relocateNode(tree, payload.key, node.key, pos), true);
        }
    });
    box.addEventListener('contextmenu', function (ev) {
        ev.preventDefault();
        ev.stopPropagation();
        selected = node.key;
        render(true);
        openBlockContextMenu(ev.clientX, ev.clientY, node);
    });
}

if (canvasBox) {
    canvasBox.addEventListener('dragover', function (ev) {
        if (!dragPayload || dragPayload.kind !== 'palette') { return; }
        ev.preventDefault();
        canvasBox!.setAttribute('data-drop-empty', '1');
    });
    canvasBox.addEventListener('drop', function (ev) {
        if (!dragPayload || dragPayload.kind !== 'palette') { return; }
        ev.preventDefault();
        var type = dragPayload.type;
        dragPayload = null;
        clearDropHints();
        var res = smartInsertBlock(tree, selected, type);
        selected = res.key;
        if (!rightPinnedCollapsed) { setRightOpen(true); }
        apply(res.tree, true);
    });
}
if (workspaceEl) {
    workspaceEl.addEventListener('contextmenu', function (ev) {
        var target = ev.target instanceof Element ? ev.target : null;
        if (target && target.closest && target.closest('.tpl-w-block')) { return; }
        ev.preventDefault();
        openCanvasContextMenu(ev.clientX, ev.clientY);
    });
}

function mountContextMenu(x: number, y: number, build: (menu: HTMLElement, close: () => void) => void): void {
    closeContextMenu();
    var menu = document.createElement('div');
    menu.className = 'tpl-ctx-menu';
    menu.setAttribute('role', 'menu');
    menu.setAttribute('data-tpl-ctx', '1');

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

function addCtxItem(menu: HTMLElement, label: string, kbd: string, danger: boolean, fn: () => void): void {
    var b = document.createElement('button');
    b.type = 'button';
    b.className = 'tpl-ctx-item' + (danger ? ' tpl-ctx-item--danger' : '');
    var t = document.createElement('span');
    t.textContent = label;
    b.appendChild(t);
    if (kbd) {
        var k = document.createElement('span');
        k.className = 'tpl-ctx-kbd';
        k.textContent = kbd;
        b.appendChild(k);
    }
    b.addEventListener('click', fn);
    menu.appendChild(b);
}

function addCtxSep(menu: HTMLElement): void {
    var sep = document.createElement('div');
    sep.className = 'tpl-ctx-sep';
    menu.appendChild(sep);
}

function openBlockContextMenu(x: number, y: number, node: TemplateNode): void {
    var spec = BLOCK_SPEC[node.type] || { label: node.type };
    mountContextMenu(x, y, function (menu, close) {
        var head = document.createElement('div');
        head.className = 'tpl-ctx-title';
        head.textContent = spec.label + ' · 快捷操作';
        menu.appendChild(head);

        addCtxItem(menu, '复制此组件', 'Ctrl+D', false, function () {
            close();
            var res = duplicateNode(tree, node.key);
            if (res.key) { selected = res.key; apply(res.tree, true); }
        });
        addCtxItem(menu, '上移一位', '↑', false, function () { close(); apply(moveNode(tree, node.key, -1), false); });
        addCtxItem(menu, '下移一位', '↓', false, function () { close(); apply(moveNode(tree, node.key, 1), false); });

        if (node.type === 'text' || node.type === 'button') {
            addCtxSep(menu);
            var alTitle = document.createElement('div');
            alTitle.className = 'tpl-ctx-title';
            alTitle.textContent = '快捷对齐';
            menu.appendChild(alTitle);
            var alChips = document.createElement('div');
            alChips.className = 'tpl-ctx-chips';
            [{ v: 'left', t: '左对齐' }, { v: 'center', t: '居中' }, { v: 'right', t: '右对齐' }].forEach(function (al) {
                var c = document.createElement('button');
                c.type = 'button';
                c.className = 'tpl-var-chip';
                c.textContent = al.t;
                c.addEventListener('click', function () {
                    close();
                    apply(setAttr(tree, node.key, 'text-align', al.v), true);
                });
                alChips.appendChild(c);
            });
            menu.appendChild(alChips);
        }

        if (node.type === 'text') {
            var vfTitle = document.createElement('div');
            vfTitle.className = 'tpl-ctx-title';
            vfTitle.textContent = '追加动态字段';
            menu.appendChild(vfTitle);
            var vfChips = document.createElement('div');
            vfChips.className = 'tpl-ctx-chips';
            ['name', 'site_name', 'order_no', 'item_summary'].forEach(function (fk) {
                var c = document.createElement('button');
                c.type = 'button';
                c.className = 'tpl-var-chip';
                c.textContent = '+ ' + dynamicFieldLabel(fk);
                c.addEventListener('click', function () {
                    close();
                    var hit = findNode(tree, node.key);
                    var cur = hit ? hit.node.text : '';
                    apply(setText(tree, node.key, cur + ' {{.' + fk + '}}'), true);
                });
                vfChips.appendChild(c);
            });
            menu.appendChild(vfChips);
        }

        addCtxSep(menu);
        var insTitle = document.createElement('div');
        insTitle.className = 'tpl-ctx-title';
        insTitle.textContent = '在下方插入组件';
        menu.appendChild(insTitle);
        var insChips = document.createElement('div');
        insChips.className = 'tpl-ctx-chips';
        ['text', 'button', 'image', 'product_card', 'divider', 'spacer'].forEach(function (tp) {
            var sp = BLOCK_SPEC[tp];
            if (!sp) { return; }
            var c = document.createElement('button');
            c.type = 'button';
            c.className = 'tpl-var-chip';
            c.textContent = '+ ' + sp.label;
            c.addEventListener('click', function () {
                close();
                var res = insertBlockNear(tree, node.key, 'after', tp);
                selected = res.key;
                if (!rightPinnedCollapsed) { setRightOpen(true); }
                apply(res.tree, true);
            });
            insChips.appendChild(c);
        });
        menu.appendChild(insChips);

        addCtxSep(menu);
        addCtxItem(menu, '删除此组件', 'Del', true, function () {
            close();
            selected = null;
            apply(removeNode(tree, node.key), true);
        });
    });
}

function openCanvasContextMenu(x: number, y: number): void {
    mountContextMenu(x, y, function (menu, close) {
        var head = document.createElement('div');
        head.className = 'tpl-ctx-title';
        head.textContent = '画布快捷操作 · 添加组件';
        menu.appendChild(head);
        var insChips = document.createElement('div');
        insChips.className = 'tpl-ctx-chips';
        ['text', 'button', 'image', 'product_card', 'divider', 'spacer'].forEach(function (tp) {
            var sp = BLOCK_SPEC[tp];
            if (!sp) { return; }
            var c = document.createElement('button');
            c.type = 'button';
            c.className = 'tpl-var-chip';
            c.textContent = '+ ' + sp.label;
            c.addEventListener('click', function () {
                close();
                var res = smartInsertBlock(tree, selected, tp);
                selected = res.key;
                if (!rightPinnedCollapsed) { setRightOpen(true); }
                apply(res.tree, true);
            });
            insChips.appendChild(c);
        });
        menu.appendChild(insChips);
        addCtxSep(menu);
        addCtxItem(menu, '重置缩放（100%）', '', false, function () { close(); applyZoom(1); });
        addCtxItem(menu, '保存模板', 'Ctrl+S', false, function () { close(); saveTemplate(); });
    });
}

/* ---------- 邮件主题「+ 动态字段」弹层 ---------- */

if (subjectVarsBtn && subjectEl) {
    subjectVarsBtn.addEventListener('click', function (ev) {
        ev.stopPropagation();
        var old = document.querySelector('[data-tpl-var-pop="1"]');
        if (old && old.parentNode) { old.parentNode.removeChild(old); return; }

        var pop = document.createElement('div');
        pop.className = 'tpl-var-pop';
        pop.setAttribute('data-tpl-var-pop', '1');
        var rect = subjectVarsBtn!.getBoundingClientRect();
        pop.style.left = Math.max(12, Math.min(rect.left, window.innerWidth - 300)) + 'px';
        pop.style.top = (rect.bottom + 6) + 'px';

        (['customer', 'site', 'order'] as const).forEach(function (grp) {
            var sec = document.createElement('div');
            var t = document.createElement('div');
            t.className = 'tpl-var-group-title';
            t.textContent = DYNAMIC_GROUP_LABELS[grp];
            sec.appendChild(t);
            var chips = document.createElement('div');
            chips.className = 'tpl-vars-chips';
            DYNAMIC_FIELDS.filter(function (f) { return f.group === grp && !f.isUrl; }).forEach(function (f) {
                var b = document.createElement('button');
                b.type = 'button';
                b.className = 'tpl-var-chip';
                b.textContent = '+ ' + f.label;
                b.addEventListener('click', function () {
                    insertAtCursor(subjectEl!, '{{.' + f.key + '}}', function () { markDirty(); });
                    if (pop.parentNode) { pop.parentNode.removeChild(pop); }
                });
                chips.appendChild(b);
            });
            sec.appendChild(chips);
            pop.appendChild(sec);
        });
        document.body.appendChild(pop);
        var closePop = function (e: Event): void {
            if (e.target instanceof Node && pop.contains(e.target)) { return; }
            if (pop.parentNode) { pop.parentNode.removeChild(pop); }
            document.removeEventListener('pointerdown', closePop, true);
        };
        document.addEventListener('pointerdown', closePop, true);
    });
}
if (subjectEl) { subjectEl.addEventListener('input', function () { markDirty(); }); }

/* ---------- 结构大纲加块菜单 ---------- */

function openAddMenu(parentKey: string): void {
    var hit = findNode(tree, parentKey);
    if (!hit) { return; }
    var types = addableTypes(hit.node.type);
    if (!types.length) { setStatus('这个块不能再放子块。'); return; }

    var layer = document.createElement('div');
    layer.className = 'tpl-var-pop';
    layer.setAttribute('role', 'menu');
    var chips = document.createElement('div');
    chips.className = 'tpl-vars-chips';
    types.forEach(function (t: string) {
        var b = document.createElement('button');
        b.type = 'button';
        b.className = 'tpl-var-chip';
        b.textContent = '+ ' + ((BLOCK_SPEC[t] && BLOCK_SPEC[t].label) || t);
        b.addEventListener('click', function () {
            close();
            apply(addChild(tree, parentKey, t), true);
        });
        chips.appendChild(b);
    });
    layer.appendChild(chips);
    document.body.appendChild(layer);
    var rect = (leftPane || document.body).getBoundingClientRect();
    layer.style.left = (rect.left + 20) + 'px';
    layer.style.top = (rect.top + 80) + 'px';

    function onDoc(ev: PointerEvent) { if (!layer.contains(ev.target as Node | null)) { close(); } }
    function onKey(ev: KeyboardEvent) { if (ev.key === 'Escape') { close(); } }
    document.addEventListener('pointerdown', onDoc, true);
    document.addEventListener('keydown', onKey);
    var closed = false;
    function close() {
        if (closed) { return; }
        closed = true;
        document.removeEventListener('pointerdown', onDoc, true);
        document.removeEventListener('keydown', onKey);
        if (layer.parentNode) { layer.parentNode.removeChild(layer); }
    }
}

/* ---------- 预览与保存 ---------- */

function paintPreview(html: string): void {
    if (previewFrame && typeof html === 'string') {
        previewFrame.setAttribute('srcdoc', html);
    }
}

function paintText(text: string): void {
    if (previewTextEl) { previewTextEl.textContent = text || ''; }
}

function csrf(): string {
    var m = document.querySelector('meta[name="csrf-token"]');
    return m ? (m.getAttribute('content') || '') : '';
}

function saveTemplate(): void {
    var keyEl = document.getElementById('tplKey') as HTMLInputElement | null;
    var nameEl = document.getElementById('tplName') as HTMLInputElement | null;
    var localeEl = document.getElementById('tplLocale') as HTMLInputElement | null;
    var key = keyEl ? String(keyEl.value || '').trim() : '';
    var subject = subjectEl ? String(subjectEl.value || '').trim() : '';
    if (!key) {
        if (settingsBar) { settingsBar.hidden = false; }
        setStatus('请先在「设置」中填写模板标识', true);
        if (keyEl) { keyEl.focus(); }
        return;
    }
    if (!subject) {
        setStatus('请先填写邮件主题', true);
        if (subjectEl) { subjectEl.focus(); }
        return;
    }

    syncAutoVariables();
    var manualVars = varsEl ? String(varsEl.value || '').split(',').map(function (s) { return s.trim(); }).filter(Boolean) : [];
    var mergedMap: Record<string, boolean> = {};
    manualVars.concat(extractVariables(subject, tree)).forEach(function (v) { mergedMap[v] = true; });
    var variables = Object.keys(mergedMap);

    setStatus('保存中…', true);
    var status = 0;
    fetch('/api/mail/template/save', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json', Accept: 'application/json', 'X-CSRF-Token': csrf() },
        credentials: 'same-origin',
        redirect: 'error',
        body: JSON.stringify({
            templateKey: key,
            locale: localeEl ? String(localeEl.value || '').trim() : '',
            name: nameEl ? String(nameEl.value || '').trim() : '',
            subject: subject,
            variables: variables,
            bodyJson: toJSON(tree),
            baseVersion: Number(meta.version || 0)
        } satisfies Pick<SaveTemplateReq, 'templateKey' | 'locale' | 'name' | 'subject' | 'variables' | 'bodyJson' | 'baseVersion'>)
    }).then(function (r): Promise<unknown> {
        status = r.status;
        var ct = (r.headers && typeof r.headers.get === 'function' ? r.headers.get('content-type') : '') || '';
        if (ct !== '' && ct.toLowerCase().indexOf('application/json') === -1) return Promise.resolve(null);
        return r.json().catch(function () { return null; });
    }).then(function (raw: unknown) {
        if (status === 409) {
            setStatus('模板已被他人修改，请刷新页面后再保存', true);
            return;
        }
        var body = raw && typeof raw === 'object' && !Array.isArray(raw) ? (raw as Record<string, unknown>) : null;
        var data = body && body['data'] && typeof body['data'] === 'object' && !Array.isArray(body['data'])
            ? (body['data'] as Record<string, unknown>)
            : null;
        if (status >= 200 && status < 300 && body && body['code'] === 200 && data && typeof data['version'] === 'number') {
            dirty = false;
            meta.version = data['version'];
            paintPreview(typeof data['bodyCompiledHtml'] === 'string' ? data['bodyCompiledHtml'] : '');
            paintText(typeof data['bodyCompiledText'] === 'string' ? data['bodyCompiledText'] : '');
            setStatus('已保存，发信预览已更新');
        } else {
            var msg = body && typeof body['message'] === 'string' && body['message'] ? body['message'] : '未知错误';
            setStatus('保存失败：' + msg, true);
        }
    })['catch'](function () {
        setStatus('保存失败：网络错误', true);
    });
}

/* ---------- 键盘与启动 ---------- */

document.addEventListener('keydown', function (ev: KeyboardEvent) {
    if ((ev.ctrlKey || ev.metaKey) && (ev.key === 's' || ev.key === 'S')) {
        ev.preventDefault();
        saveTemplate();
        return;
    }
    if ((ev.ctrlKey || ev.metaKey) && (ev.key === 'z' || ev.key === 'Z')) {
        ev.preventDefault();
        if (ev.shiftKey) { redo(); } else { undo(); }
        return;
    }
    if ((ev.ctrlKey || ev.metaKey) && (ev.key === 'd' || ev.key === 'D') && selected) {
        var dTarget = ev.target as Element | null;
        var dTag = (dTarget && dTarget.tagName) || '';
        if (dTag === 'INPUT' || dTag === 'TEXTAREA' || dTag === 'SELECT') { return; }
        ev.preventDefault();
        var dup = duplicateNode(tree, selected);
        if (dup.key) { selected = dup.key; apply(dup.tree, true); }
        return;
    }
    if ((ev.key === 'Delete' || ev.key === 'Backspace') && selected) {
        var target = ev.target as Element | null;
        var tag = (target && target.tagName) || '';
        if (tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT') { return; }
        ev.preventDefault();
        var delKey = selected;
        selected = null;
        apply(removeNode(tree, delKey), true);
    }
});

var undoBtn = document.getElementById('tplUndo') as HTMLButtonElement | null;
if (undoBtn) { undoBtn.addEventListener('click', undo); }
var redoBtn = document.getElementById('tplRedo') as HTMLButtonElement | null;
if (redoBtn) { redoBtn.addEventListener('click', redo); }
var saveBtn = document.getElementById('tplSave') as HTMLButtonElement | null;
if (saveBtn) { saveBtn.addEventListener('click', saveTemplate); }

window.addEventListener('beforeunload', function (ev: BeforeUnloadEvent) {
    if (!dirty) { return; }
    ev.preventDefault();
    ev.returnValue = '';
});

renderPalette();
render(true);
paintPreview(meta.compiledHtml || '');
paintText(meta.compiledText || '');
