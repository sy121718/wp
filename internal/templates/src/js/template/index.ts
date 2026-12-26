import { mailText, bindCanvasPanel, bindCanvasZoom, createCanvasStatus, readCanvasData, createCanvasSaver } from '../ui/mail-canvas.js';
import { mountContextMenu, addCtxItem, addCtxSep } from '../ui/context-menu.js';
// template/index.js — 邮件模板所见即所得编辑器入口（T69）。

import {
    BLOCK_SPEC, PALETTE_BLOCKS, DYNAMIC_FIELDS, DYNAMIC_GROUP_LABELS,
    accepts, normalizeTree, addChild, smartInsertBlock, insertBlockNear, relocateNode,
    removeNode, duplicateNode, moveNode, setAttr, setText,
    findNode, toJSON, clone, extractVariables, dynamicFieldLabel,
    type TemplateNode, type TemplateTree
} from './state.js';
import { renderAttrs, insertAtCursor } from './attrs.js';

type TplEditorMeta = import('../ui/application-json.generated.d.ts').TemplateEditorMeta;
type SaveTemplateReq = import('../ui/application-json.generated.d.ts').SaveTemplateReq;

var meta = readCanvasData<Partial<TplEditorMeta>>('tplEditorMeta', {});
var tree = normalizeTree(meta.tree);
var history: TemplateTree[] = [];
var future: TemplateTree[] = [];
var selected: string | null = null;
var saveBtn = document.getElementById('tplSave') as HTMLButtonElement | null;
const saveCanvasData = createCanvasSaver(saveBtn);
var dirty = 0;
var dragPayload: { kind: 'palette'; type: string } | { kind: 'node'; key: string } | null = null;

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
const setStatus = createCanvasStatus(document.getElementById('tplStatus'));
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

let inferredVars = new Set(extractVariables(subjectEl?.value || '', tree));

function syncAutoVariables(): string[] {
    const manual = (varsEl?.value || '').split(',').map(v => v.trim()).filter(v => v && !inferredVars.has(v));
    inferredVars = new Set(extractVariables(subjectEl?.value || '', tree));
    const variables = [...new Set([...manual, ...inferredVars])];
    if (varsEl) varsEl.value = variables.join(', ');
    return variables;
}

function markDirty(): void {
    syncAutoVariables();
    markSettingsDirty();
}

function markSettingsDirty(): void {
    dirty++;
    setStatus(mailText('mcUnsaved', '有未保存的改动（Ctrl+S 保存）'), true);
}

/* ---------- 侧栏折叠与标签切换 ---------- */

const libraryPanel = bindCanvasPanel(leftPane, toggleLeftBtn, closeLeftBtn, expandLeftTab);
const attributesPanel = bindCanvasPanel(rightPane, toggleRightBtn, closeRightBtn, expandRightTab);

if (toggleSettingsBtn && settingsBar) {
    toggleSettingsBtn.addEventListener('click', function () {
        var nextHidden = !settingsBar!.hidden;
        settingsBar!.hidden = nextHidden;
        toggleSettingsBtn!.setAttribute('aria-pressed', nextHidden ? 'false' : 'true');
    });
}

leftPane?.addEventListener('wbui:tabs-change', event => {
    if ((event as CustomEvent).detail.root === leftPane && !treePane?.hidden) renderTreeInto();
});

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
        setStatus(mailText('mcPreviewDirty', '当前有未保存改动，点「保存」后发信预览将同步最新编译结果'));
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

const { applyZoom } = bindCanvasZoom(workspaceEl, zoomInBtn, zoomOutBtn, zoomResetBtn, scale => {
    if (canvasBox) canvasBox.style.transform = scale === 1 ? '' : 'scale(' + scale + ')';
});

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
            attributesPanel.reveal();
            apply(res.tree, true);
        });
        paletteBox!.appendChild(card);
    });
}

/* ---------- 所见即所得真画布渲染 ---------- */

function render(rebuildAttrs: boolean = true): void {
    libraryPanel.render(renderTreeInto);
    renderWYSIWYG();
    if (rebuildAttrs) attributesPanel.render(renderAttrsInto);
    renderUndoState();
}

let treeRenderer: typeof import('./tree.js').renderTree | undefined;
let loadingTree = false;
function renderTreeInto(): void {
    if (!treeBox?.isConnected || treePane?.hidden || loadingTree) return;
    if (!treeRenderer) {
        loadingTree = true;
        const url = (window.WBUI as WBUIRuntime).assetURL('/static/js/template/tree.js');
        void import(url).then((module: typeof import('./tree.js')) => {
            treeRenderer = module.renderTree;
            loadingTree = false;
            libraryPanel.render(renderTreeInto);
        }, () => {
            loadingTree = false;
            if (!treePane?.hidden && treeBox?.isConnected && leftPane?.dataset.collapsed !== '1') setStatus(treeBox.dataset.loadError || '');
        });
        return;
    }
    treeBox.replaceChildren(treeRenderer(tree, {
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
        empty.textContent = mailText('mcEmptyMail', '邮件内容为空，请点击左侧「组件库」添加文本、按钮、图片或商品卡片。');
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
        renderRichTextPreview(txt, node.text || mailText('mcEmptyText', '（空文本块）'));
        box.appendChild(txt);
    } else if (node.type === 'button') {
        var bw = document.createElement('div');
        bw.className = 'tpl-w-btn-wrap';
        if (a['text-align']) { bw.style.textAlign = a['text-align']; }
        var btn = document.createElement('span');
        btn.className = 'tpl-w-btn';
        if (a['background-color']) { btn.style.backgroundColor = a['background-color']; }
        if (a.color) { btn.style.color = a.color; }
        btn.textContent = node.text || mailText('mcButton', '按钮');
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
            ph.textContent = mailText('mcImageHint', '图片占位：在右侧属性栏填写图片地址');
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
        sp.textContent = mailText('mcSpacerSize', '留白 {size}px', { size: h });
        box.appendChild(sp);
    } else if (node.type === 'product_card') {
        var pc = document.createElement('div');
        pc.className = 'tpl-w-product';
        var th = document.createElement('div');
        th.className = 'tpl-w-product-thumb';
        th.textContent = '◈';
        var info = document.createElement('div');
        info.className = 'tpl-w-product-info';
        const title = document.createElement('strong');
        title.textContent = mailText('mcLiveCard', '动态商品卡片');
        info.appendChild(title);
        var pid = document.createElement('div');
        pid.className = 'tpl-w-product-id';
        pid.textContent = a.product_id ? (mailText('mcLinkedItem', '已绑定商品 ID：{id}（发信时自动填充商品图与价格）', { id: a.product_id })) : mailText('mcEnterProduct', '点击在右侧填写商品 ID');
        info.appendChild(pid);
        pc.appendChild(th);
        pc.appendChild(info);
        box.appendChild(pc);
    } else {
        var raw = document.createElement('div');
        raw.className = 'tpl-w-raw';
        raw.textContent = node.text || mailText('mcEmptySnippet', '（空片段）');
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
        { t: '↑', tip: mailText('mcMoveUp', '上移'), fn: function () { apply(moveNode(tree, node.key, -1), false); } },
        { t: '↓', tip: mailText('mcMoveDown', '下移'), fn: function () { apply(moveNode(tree, node.key, 1), false); } },
        { t: '⧉', tip: mailText('mcDuplicate', '复制'), fn: function () {
            var res = duplicateNode(tree, node.key);
            if (res.key) { selected = res.key; apply(res.tree, true); }
        } },
        { t: '×', tip: mailText('mlActionDelete', '删除'), fn: function () {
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
        if (rightTitleEl) { rightTitleEl.textContent = mailText('mcProperties', '属性设置'); }
        var hint = document.createElement('p');
        hint.className = 'tpl-attr-hint';
        hint.textContent = mailText('mcPropertyHelp', '在画布中点击任意组件（文字、按钮、图片、商品卡片等），即可在此编辑它的内容、样式与动态字段绑定。');
        attrsBox.appendChild(hint);
        return;
    }
    var spec = BLOCK_SPEC[hit.node.type] || { label: hit.node.type };
    if (rightTitleEl) { rightTitleEl.textContent = mailText('mcBlockProps', '{name}属性', { name: spec.label }); }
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
    attributesPanel.reveal();
    render(true);
}

/* ---------- 拖拽插入/排序 + 右键快捷菜单 ---------- */

function clearDropHints(): void {
    document.querySelectorAll('[data-drop-pos]').forEach(function (el) { el.removeAttribute('data-drop-pos'); });
    if (canvasBox) { canvasBox.removeAttribute('data-drop-empty'); }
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
            attributesPanel.reveal();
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
        attributesPanel.reveal();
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

function addInsertChoices(menu: HTMLElement, close: () => void, afterKey?: string): void {
    var insChips = document.createElement('div');
    insChips.className = 'mail-ctx-chips';
    ['text', 'button', 'image', 'product_card', 'divider', 'spacer'].forEach(function (tp) {
        var sp = BLOCK_SPEC[tp];
        if (!sp) { return; }
        var c = document.createElement('button');
        c.type = 'button';
        c.className = 'tpl-var-chip';
        c.textContent = '+ ' + sp.label;
        c.addEventListener('click', function () {
            close();
            const res = afterKey ? insertBlockNear(tree, afterKey, 'after', tp) : smartInsertBlock(tree, selected, tp);
            selected = res.key;
            attributesPanel.reveal();
            apply(res.tree, true);
        });
        insChips.appendChild(c);
    });
    menu.appendChild(insChips);
}

function openBlockContextMenu(x: number, y: number, node: TemplateNode): void {
    var spec = BLOCK_SPEC[node.type] || { label: node.type };
    mountContextMenu(x, y, function (menu, close) {
        var head = document.createElement('div');
        head.className = 'mail-ctx-title';
        head.textContent = mailText('mcActions', '{name} · 快捷操作', { name: spec.label });
        menu.appendChild(head);

        addCtxItem(menu, mailText('mcCopyBlock', '复制此组件'), 'Ctrl+D', false, function () {
            close();
            var res = duplicateNode(tree, node.key);
            if (res.key) { selected = res.key; apply(res.tree, true); }
        });
        addCtxItem(menu, mailText('mcUpOne', '上移一位'), '↑', false, function () { close(); apply(moveNode(tree, node.key, -1), false); });
        addCtxItem(menu, mailText('mcDownOne', '下移一位'), '↓', false, function () { close(); apply(moveNode(tree, node.key, 1), false); });

        if (node.type === 'text' || node.type === 'button') {
            addCtxSep(menu);
            var alTitle = document.createElement('div');
            alTitle.className = 'mail-ctx-title';
            alTitle.textContent = mailText('mcAlignQuick', '快捷对齐');
            menu.appendChild(alTitle);
            var alChips = document.createElement('div');
            alChips.className = 'mail-ctx-chips';
            [{ v: 'left', t: mailText('mcAlignLeft', '左对齐') }, { v: 'center', t: mailText('mcAlignCenter', '居中') }, { v: 'right', t: mailText('mcAlignRight', '右对齐') }].forEach(function (al) {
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
            vfTitle.className = 'mail-ctx-title';
            vfTitle.textContent = mailText('mcAppendField', '追加动态字段');
            menu.appendChild(vfTitle);
            var vfChips = document.createElement('div');
            vfChips.className = 'mail-ctx-chips';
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
        insTitle.className = 'mail-ctx-title';
        insTitle.textContent = mailText('mcInsertBelow', '在下方插入组件');
        menu.appendChild(insTitle);
        addInsertChoices(menu, close, node.key);

        addCtxSep(menu);
        addCtxItem(menu, mailText('mcDeleteBlock', '删除此组件'), 'Del', true, function () {
            close();
            selected = null;
            apply(removeNode(tree, node.key), true);
        });
    });
}

function openCanvasContextMenu(x: number, y: number): void {
    mountContextMenu(x, y, function (menu, close) {
        var head = document.createElement('div');
        head.className = 'mail-ctx-title';
        head.textContent = mailText('mcAddBlock', '画布快捷操作 · 添加组件');
        menu.appendChild(head);
        addInsertChoices(menu, close);
        addCtxSep(menu);
        addCtxItem(menu, mailText('mcZoomReset', '重置缩放（100%）'), '', false, function () { close(); applyZoom(1); });
        addCtxItem(menu, mailText('mcSaveTemplate', '保存模板'), 'Ctrl+S', false, function () { close(); saveTemplate(); });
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
    var types = accepts(hit.node.type);
    if (!types.length) { setStatus(mailText('mcNoChildren', '这个块不能再放子块。')); return; }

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

for (const id of ['tplKey', 'tplName', 'tplLocale', 'tplVars']) {
    document.getElementById(id)?.addEventListener('input', markSettingsDirty);
}

function saveTemplate(): void {
    if (saveBtn?.disabled) return;
    const dirtyAtSave = dirty;
    var keyEl = document.getElementById('tplKey') as HTMLInputElement | null;
    var nameEl = document.getElementById('tplName') as HTMLInputElement | null;
    var localeEl = document.getElementById('tplLocale') as HTMLInputElement | null;
    var key = keyEl ? String(keyEl.value || '').trim() : '';
    var subject = subjectEl ? String(subjectEl.value || '').trim() : '';
    if (!key) {
        if (settingsBar) { settingsBar.hidden = false; }
        setStatus(mailText('mcKeyRequired', '请先在「设置」中填写模板标识'), true);
        if (keyEl) { keyEl.focus(); }
        return;
    }
    if (!subject) {
        setStatus(mailText('mcSubjectNeeded', '请先填写邮件主题'), true);
        if (subjectEl) { subjectEl.focus(); }
        return;
    }

    const variables = syncAutoVariables();
    setStatus(mailText('mcSaving', '保存中…'), true);
    saveCanvasData('/api/mail/template/save', {
        templateKey: key,
        locale: localeEl ? String(localeEl.value || '').trim() : '',
        name: nameEl ? String(nameEl.value || '').trim() : '',
        subject: subject,
        variables: variables,
        bodyJson: toJSON(tree),
        baseVersion: Number(meta.version || 0)
    } satisfies Pick<SaveTemplateReq, 'templateKey' | 'locale' | 'name' | 'subject' | 'variables' | 'bodyJson' | 'baseVersion'>).then(function (result) {
        if (!result) return;
        const { status, body } = result;
        if (status === 409) {
            setStatus(mailText('mcEditConflict', '模板已被他人修改，请刷新页面后再保存'), true);
            return;
        }
        var data = body && body.data && typeof body.data === 'object' && !Array.isArray(body.data)
            ? (body.data as Record<string, unknown>)
            : null;
        if (status === 200 && body && body.code === 200 && data && typeof data['version'] === 'number' && Number.isSafeInteger(data['version']) && data['version'] > 0) {
            meta.version = data['version'];
            if (dirty !== dirtyAtSave) return;
            dirty = 0;
            paintPreview(typeof data['bodyCompiledHtml'] === 'string' ? data['bodyCompiledHtml'] : '');
            paintText(typeof data['bodyCompiledText'] === 'string' ? data['bodyCompiledText'] : '');
            setStatus(mailText('mcPreviewSaved', '已保存，发信预览已更新'));
        } else {
            var msg = body && body.message ? body.message : mailText('mcUnknownError', '未知错误');
            setStatus(mailText('mcSaveFailed', '保存失败：{reason}', { reason: msg }), true);
        }
    })['catch'](function () {
        setStatus(mailText('mcSaveNetwork', '保存失败：网络错误'), true);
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
