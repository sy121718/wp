// editor/methods/controls/imagecarousel.js — core.imagecarousel 的条目面板。
//
// 条目是数组（Items []Item），后端 parseControls 只展开结构体与 ct:"group"，
// 不递归切片元素，所以 schema 里没有 items 这个控件 —— 面板里必须有一条专用
// 通路，否则画布能看效果、面板里一条都改不了（与 core.gallery 的处境相同）。
//
// 骨架复用 core.gallery 的图集面板：3 列网格 + 序号徽标 + 拖拽排序 + 悬停删除 +
// 选中展开详情 + 空态。样式类全部沿用 .wb-gallery-*，不新造第二套。
// 本文件额外导出 carouselItemPanel，给 core.infoboxcarousel 复用同一副骨架 ——
// 两个轮播的差异只在「格子里画什么」和「详情里编辑哪些字段」。
import { commit, get, set, heading } from './base.js';
import type { ControlContext } from './base.ts';
import { normalizeAssetURL } from '../../core.js';
import { wbText, wbFormat } from '../../i18n.js';

/** 一个格子里要画的东西：主文字、可选次文字、可选缩略图、附加语义类。 */
export interface ItemCellFace {
    text: string;
    sub?: string;
    img?: string;
    /** 附加到 .wb-gallery-cell 上的语义类（如 is-bg / is-dim）。 */
    tone?: string;
}

/** 详情区可用的动作：save 落盘、redraw 重绘本面板（字段联动用）、reload 重取检查器。 */
export interface ItemDetailApi {
    save: () => void;
    redraw: () => void;
    reload: () => void;
    /** 删掉当前这一条（索引由面板自己记，详情区不必知道）。 */
    remove: () => void;
}

export interface CarouselItemOptions<T> {
    /** props 里的数组路径（两个组件都是 props.items）。 */
    itemsPath: string;
    gallery?: boolean;
    /** 格子里画什么。 */
    face: (item: T, idx: number) => ItemCellFace;
    /** 从媒体库选到一张图后新建的条目。 */
    blank: (url: string) => T;
    /** 选中某条后展开的字段区。 */
    detail: (item: T, idx: number, api: ItemDetailApi) => HTMLElement;
    /** 计数文案里的量词（默认「张」）。 */
    unit?: string;
    /** 空态按钮文案（默认「从媒体库选择图片」）。 */
    emptyLabel?: string;
    /** 网格下方的补充入口（如「新建空卡片」）；不传则不渲染。 */
    extra?: (api: ItemDetailApi & { append: (item: T) => void }) => HTMLElement;
}

/**
 * carouselItemPanel 渲染「数组条目」面板。
 *
 * 状态约定与 galleryItemsPanel 一致：selected 与 dragFrom 都是**本地 UI 状态**，
 * 不进 props、不参与 commit；数据变更一律 save() → commit(ctx, itemsPath, items)。
 */
export function carouselItemPanel<T>(ctx: ControlContext, opts: CarouselItemOptions<T>): void {
    if (!Array.isArray(get(ctx, opts.itemsPath))) set(ctx, opts.itemsPath, []);
    const items = structuredClone(get(ctx, opts.itemsPath) as T[]);
    var unit = opts.unit || wbText('wbWid227', '张');
    var emptyLabel = opts.emptyLabel || wbText('wbWid228', '从媒体库选择图片');
    var selected = -1;
    var dragFrom = -1;

    function save(): void {
        if (root.isConnected && ctx.self.selectedId === ctx.node.id) {
            commit(ctx, opts.itemsPath, structuredClone(items));
        }
    }
    function reload(): void { ctx.self.syncInspector(); }

    function append(urls: string[]): void {
        var added = 0;
        urls.forEach(function (url) {
            if (!url) { return; }
            items.push(opts.blank(url));
            added += 1;
        });
        if (!added) { return; }
        save();
        reload();
    }

    function removeAt(idx: number): void {
        items.splice(idx, 1);
        if (selected === idx) { selected = -1; } else if (selected > idx) { selected -= 1; }
        save();
        reload();
    }

    function move(from: number, to: number): void {
        if (from === to || from < 0 || to < 0 || from >= items.length || to >= items.length) { return; }
        var moved = items.splice(from, 1)[0];
        items.splice(to, 0, moved);
        if (selected === from) { selected = to; }
        else if (from < selected && to >= selected) { selected -= 1; }
        else if (from > selected && to <= selected) { selected += 1; }
        save();
        reload();
    }

    function clearDragMarks(): void {
        root.querySelectorAll('.wb-gallery-cell').forEach(function (el) {
            el.classList.remove('is-dragging', 'is-droptarget');
        });
    }

    // ---------------- 顶部：计数 + 清空（二次确认，3 秒未确认复原） ----------------
    function head(): HTMLElement {
        var box = document.createElement('div'); box.className = 'wb-gallery-head';
        var count = document.createElement('span'); count.className = 'wb-gallery-count';
        count.textContent = items.length ? wbFormat(wbText('wbWid229', '{count} {unit}'), { count: items.length, unit: unit }) : wbText('wbWid230', '还没有内容');
        box.appendChild(count);
        if (!items.length) { return box; }
        var trashIcon = '<svg viewBox="0 0 24 24" width="13" height="13" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M3 6h18"/><path d="M8 6V4h8v2"/><path d="M19 6v14a2 2 0 0 1-2 2H7a2 2 0 0 1-2-2V6"/></svg>';
        var clear = document.createElement('button');
        clear.type = 'button'; clear.className = 'wb-btn wb-btn-sm wb-btn-ghost wb-gallery-clear';
        clear.title = wbText('wbWid231', '清空全部'); clear.setAttribute('aria-label', wbText('wbWid232', '清空全部条目'));
        clear.innerHTML = trashIcon;
        var armed = false;
        var timer = 0;
        clear.addEventListener('click', function () {
            if (!armed) {
                armed = true;
                clear.classList.add('is-armed');
                clear.textContent = wbText('wbWid233', '确认清空');
                timer = window.setTimeout(function () {
                    armed = false;
                    clear.classList.remove('is-armed');
                    clear.innerHTML = trashIcon;
                }, 3000);
                return;
            }
            window.clearTimeout(timer);
            items.length = 0;
            selected = -1;
            save();
            reload();
        });
        box.appendChild(clear);
        return box;
    }

    // ---------------- 网格：3 列 + 末格「＋」 ----------------
    function cell(item: T, idx: number): HTMLElement {
        var face = opts.face(item, idx);
        var box = document.createElement('div');
        box.className = 'wb-gallery-cell';
        if (face.tone) {
            face.tone.split(' ').forEach(function (cls) { if (cls) { box.classList.add(cls); } });
        }
        box.setAttribute(opts.gallery ? 'data-wb-gallery-idx' : 'data-wb-carousel-idx', String(idx));
        box.setAttribute('role', 'button');
        box.setAttribute('tabindex', '0');
        box.setAttribute('aria-label', opts.gallery
            ? wbFormat(wbText('wbCtl069', '第 {index} 张{suffix}'), {index: idx + 1, suffix: face.img ? '' : wbText('wbCtl070', '（未选择）')})
            : wbFormat(wbText('wbWid234', '第 {idx} 项：{text}'), { idx: idx + 1, text: face.text }));
        if (idx === selected) { box.classList.add('is-selected'); }

        var url = face.img ? normalizeAssetURL(face.img) : '';
        if (url) {
            var img = document.createElement('img');
            img.src = url; img.alt = ''; img.loading = 'lazy'; img.draggable = false;
            box.appendChild(img);
        } else {
            // 没有真图可画时用文字示意（信息框轮播的四档图标区靠这一层表达）。
            var body = document.createElement('span');
            body.className = 'wb-gallery-ph';
            body.textContent = face.text || wbText('wbWid235', '未命名');
            box.appendChild(body);
            if (face.sub) {
                var sub = document.createElement('span');
                sub.className = 'wb-gallery-ph wb-carousel-cell-sub';
                sub.textContent = face.sub;
                box.appendChild(sub);
            }
        }

        var badge = document.createElement('span');
        badge.className = 'wb-gallery-idx'; badge.textContent = String(idx + 1);
        box.appendChild(badge);

        var del = document.createElement('button');
        del.type = 'button'; del.className = 'wb-gallery-del'; del.textContent = '✕'; del.title = wbText('wbWid082', '删除这一项');
        del.setAttribute('aria-label', wbFormat(wbText('wbWid236', '删除第 {idx} 项'), { idx: idx + 1 }));
        del.addEventListener('click', function (ev) { ev.stopPropagation(); removeAt(idx); });
        box.appendChild(del);

        box.addEventListener('click', function () {
            selected = selected === idx ? -1 : idx;
            render();
        });
        box.addEventListener('keydown', function (ev) {
            if (ev.target !== box) return;
            if (ev.key === 'Enter' || ev.key === ' ') {
                ev.preventDefault();
                selected = selected === idx ? -1 : idx;
                render();
            }
        });
        box.draggable = !opts.gallery || !!url;
        box.addEventListener('dragstart', function (ev) {
            dragFrom = idx;
            box.classList.add('is-dragging');
            if (ev.dataTransfer) {
                ev.dataTransfer.effectAllowed = 'move';
                ev.dataTransfer.setData('text/plain', String(idx));   // Firefox 必须写数据才会开始拖拽
            }
        });
        box.addEventListener('dragend', function () {
            dragFrom = -1;
            clearDragMarks();
        });
        box.addEventListener('dragover', function (ev) {
            if (dragFrom < 0 || dragFrom === idx) { return; }
            ev.preventDefault();
            box.classList.add('is-droptarget');
            if (ev.dataTransfer) { ev.dataTransfer.dropEffect = 'move'; }
        });
        box.addEventListener('dragleave', function () { box.classList.remove('is-droptarget'); });
        box.addEventListener('drop', function (ev) {
            ev.preventDefault();
            var from = dragFrom;
            clearDragMarks();
            dragFrom = -1;
            if (from >= 0) { move(from, idx); }
        });
        return box;
    }

    function addCell(): HTMLElement {
        var btn = document.createElement('button');
        btn.type = 'button'; btn.className = 'wb-gallery-addcell'; btn.title = emptyLabel;
        btn.setAttribute('aria-label', emptyLabel);
        btn.textContent = '＋';
        btn.addEventListener('click', function () { pickImages(ctx, true, append); });
        return btn;
    }

    function grid(): HTMLElement {
        var box = document.createElement('div'); box.className = 'wb-gallery-grid';
        items.forEach(function (item, idx) { box.appendChild(cell(item, idx)); });
        box.appendChild(addCell());
        return box;
    }

    function empty(): HTMLElement {
        var btn = document.createElement('button');
        btn.type = 'button'; btn.className = 'wb-gallery-empty';
        btn.textContent = emptyLabel;
        btn.addEventListener('click', function () { pickImages(ctx, true, append); });
        return btn;
    }

    var root = document.createElement('div');
    root.className = 'wb-gallery-panel';
    ctx.panel.appendChild(root);

    function redraw(): void { render(); }

    // 选中切换只重绘本地面板：不重取清单、不发提交，滚动位置与展开态不受影响。
    function render(): void {
        root.textContent = '';
        root.appendChild(head());
        root.appendChild(items.length ? grid() : empty());
        if (opts.extra) {
            root.appendChild(opts.extra({
                save: save,
                redraw: redraw,
                reload: reload,
                remove: function () { removeAt(selected); },
                append: function (item: T) { items.push(item); save(); reload(); },
            }));
        }
        var pickIdx = selected;
        var item = selected >= 0 ? items[selected] : undefined;
        if (item) {
            root.appendChild(opts.detail(item, pickIdx, {
                save: save,
                redraw: redraw,
                reload: reload,
                remove: function () { removeAt(pickIdx); },
            }));
        }
    }
    render();
}

// ---------------- 详情区的小部件（两个面板共用） ----------------

export function detailRow(labelText: string): HTMLElement {
    var row = document.createElement('label'); row.className = 'wb-gallery-drow';
    var cap = document.createElement('span'); cap.className = 'wb-gallery-dlabel'; cap.textContent = labelText;
    row.appendChild(cap);
    return row;
}

export function detailInput(labelText: string, type: string, value: string, placeholder: string, onEdit: (v: string) => void, maxLength?: number): HTMLElement {
    var row = detailRow(labelText);
    var input = document.createElement('input');
    input.className = 'form-input form-input--sm';
    input.type = type; input.value = value; input.placeholder = placeholder;
    if (maxLength !== undefined) input.maxLength = maxLength;
    input.addEventListener('change', function () { onEdit(input.value); });
    row.appendChild(input);
    return row;
}

export function detailTextarea(labelText: string, value: string, placeholder: string, rows: number, onEdit: (v: string) => void): HTMLElement {
    var row = detailRow(labelText);
    var area = document.createElement('textarea');
    area.value = value; area.placeholder = placeholder; area.rows = rows;
    area.className = 'wb-carousel-textarea form-textarea';
    area.addEventListener('change', function () { onEdit(area.value); });
    row.appendChild(area);
    return row;
}

export function detailSelect(labelText: string, options: Array<[string, string]>, current: string, onEdit: (v: string) => void): HTMLElement {
    var row = detailRow(labelText);
    var sel = document.createElement('select');
    sel.className = 'wb-unit-select form-select form-select--compact';
    sel.setAttribute('data-wb-native', '');   // 与图集原有行内下拉一致：保留原生控件行为
    options.forEach(function (o) {
        var opt = document.createElement('option');
        opt.value = o[0]; opt.textContent = o[1];
        if (current === o[0]) { opt.selected = true; }
        sel.appendChild(opt);
    });
    sel.addEventListener('change', function () { onEdit(sel.value); });
    row.appendChild(sel);
    return row;
}

/** 0~100 的滑块 + 数值：遮罩浓度这类「拖动即见效果」的字段用它。 */
export function detailRange(labelText: string, value: number, onEdit: (v: number) => void): HTMLElement {
    var row = detailRow(labelText);
    var wrap = document.createElement('div'); wrap.className = 'wb-carousel-range';
    var input = document.createElement('input');
    input.type = 'range'; input.min = '0'; input.max = '100'; input.step = '5';
    input.value = String(value);
    var out = document.createElement('span'); out.className = 'wb-carousel-range-value'; out.textContent = String(value);
    input.addEventListener('input', function () { out.textContent = input.value; });
    input.addEventListener('change', function () { onEdit(parseInt(input.value, 10) || 0); });
    wrap.appendChild(input); wrap.appendChild(out);
    row.appendChild(wrap);
    return row;
}

/**
 * 地址输入 + 行内「选图」按钮：媒体地址与媒体库入口占同一行。
 * 分成两行时面板窄，作者要滚两屏才改完一条。
 */
export function detailInputWithButton(
    labelText: string, type: string, value: string, placeholder: string,
    buttonText: string, onEdit: (v: string) => void, onClick: () => void,
): HTMLElement {
    var row = detailRow(labelText);
    var input = document.createElement('input');
    input.className = 'form-input form-input--sm';
    input.type = type; input.value = value; input.placeholder = placeholder;
    input.addEventListener('change', function () { onEdit(input.value); });
    row.appendChild(input);
    var btn = document.createElement('button');
    btn.type = 'button'; btn.className = 'wb-btn wb-btn-secondary wb-btn-sm wb-carousel-pick';
    btn.textContent = buttonText;
    btn.addEventListener('click', onClick);
    row.appendChild(btn);
    return row;
}

/** 面板里「给这一条配一张图」的按钮：走媒体库，替换当前条目的图。 */
// 选择器异步返回时，原文档、节点和面板必须仍然有效。
function pickImages(ctx: ControlContext, multi: boolean, onPick: (urls: string[]) => void) {
    const doc = ctx.self.doc;
    const node = ctx.self.findNode(ctx.node.id);
    function accept(urls: string[]) {
        if (!ctx.panel.isConnected || ctx.self.selectedId !== ctx.node.id ||
            ctx.self.doc !== doc || ctx.self.findNode(ctx.node.id) !== node) return;
        if (Array.isArray(urls) && urls.length) onPick(urls);
    }
    if (ctx.self.openMediaPickerMulti && (multi || !ctx.self.openMediaPicker)) {
        ctx.self.openMediaPickerMulti(accept);
    } else {
        ctx.self.openMediaPicker?.(url => { if (url) accept([url]); });
    }
}

export function pickOneImage(ctx: ControlContext, onPick: (url: string) => void): void {
    pickImages(ctx, false, urls => { if (urls[0]) onPick(urls[0]); });
}

export function pickImageButton(ctx: ControlContext, labelText: string, onPick: (url: string) => void): HTMLElement {
    var row = detailRow(labelText);
    var btn = document.createElement('button');
    btn.type = 'button'; btn.className = 'wb-btn wb-btn-secondary wb-btn-sm';
    btn.textContent = wbText('wbWid237', '选择图片');
    btn.addEventListener('click', function () { pickOneImage(ctx, onPick); });
    row.appendChild(btn);
    return row;
}

// ---------------- core.imagecarousel 的字段 ----------------

interface ImageCarouselItem {
    url?: string;
    mobileUrl?: string;
    alt?: string;
    title?: string;
    subtitle?: string;
    link?: string;
    linkTarget?: string;
    buttonText?: string;
}

function blankImageItem(url: string): ImageCarouselItem {
    return { url: url, alt: '', title: '', subtitle: '', link: '', linkTarget: '', buttonText: '' };
}

/** imagecarouselPanel 图片轮播条目：缩略图网格和单项详情。 */
export function imagecarouselPanel(ctx: ControlContext): void {
    heading(ctx, wbText('wbWid238', '图片列表'));
    carouselItemPanel<ImageCarouselItem>(ctx, {
        itemsPath: 'props.items',
        unit: wbText('wbWid227', '张'),
        emptyLabel: wbText('wbWid228', '从媒体库选择图片'),
        blank: blankImageItem,
        face: function (item) {
            return {
                text: item.title || item.alt || (item.url ? wbText('wbWid239', '已选图片') : wbText('wbWid240', '未选择')),
                img: item.url || '',
                tone: item.url ? '' : 'is-empty',
            };
        },
        detail: function (item, idx, api) {
            var box = document.createElement('div'); box.className = 'wb-gallery-detail';
            box.appendChild(detailInputWithButton(wbText('wbWid241', '图片地址'), 'url', item.url || '', 'https://', wbText('wbWid242', '选图'),
                function (v) { item.url = v; api.save(); api.reload(); },
                function () { pickOneImage(ctx, function (url) { item.url = url; api.save(); api.reload(); }); }));
            box.appendChild(detailInputWithButton(wbText('wbMobImage', '手机图片'), 'url', item.mobileUrl || '', wbText('wbMobFallback', '留空沿用主图'), wbText('wbWid242', '选图'),
                function (v) { item.mobileUrl = v; api.save(); },
                function () { pickOneImage(ctx, function (url) {
                    if (!box.isConnected) return;
                    item.mobileUrl = url;
                    api.save();
                    api.redraw();
                }); }));
            box.appendChild(detailInput(wbText('wbWid243', '替代文字'), 'text', item.alt || '', wbText('wbWid244', '给读屏与搜索用的一句话'), function (v) { item.alt = v; api.save(); }));
            box.appendChild(detailInput(wbText('wbWid245', '标题'), 'text', item.title || '', wbText('wbWid246', '图上的主标题'), function (v) { item.title = v; api.save(); }));
            box.appendChild(detailInput(wbText('wbWid247', '副标题'), 'text', item.subtitle || '', wbText('wbWid248', '标题下方的一行小字'), function (v) { item.subtitle = v; api.save(); }));
            box.appendChild(detailInput(wbText('wbWid249', '链接'), 'url', item.link || '', 'https://', function (v) { item.link = v; api.save(); }));
            box.appendChild(detailSelect(wbText('wbWid250', '打开方式'), [['', wbText('wbWid251', '当前窗口')], ['_blank', wbText('wbWid088', '新窗口')]], item.linkTarget || '', function (v) { item.linkTarget = v; api.save(); }));
            box.appendChild(detailInput(wbText('wbWid252', '按钮文字'), 'text', item.buttonText || '', wbText('wbWid253', '留空则不显示按钮'), function (v) { item.buttonText = v; api.save(); }));
            var rm = document.createElement('button');
            rm.type = 'button'; rm.className = 'wb-btn wb-btn-ghost wb-btn-sm wb-gallery-remove';
            rm.textContent = wbText('wbWid254', '移除这一项');
            rm.addEventListener('click', function () { api.remove(); });
            box.appendChild(rm);
            return box;
        },
    });
}
