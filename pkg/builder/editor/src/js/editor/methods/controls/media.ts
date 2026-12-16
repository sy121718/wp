// editor/methods/controls/media.js — 媒体选择与图片列表控件（从 methods/inspector.js 提取）。

import { commit, get, set } from './base.js';
import type { ControlContext } from './base.ts';
import { normalizeAssetURL } from '../../core.js';
import { wbText, wbFormat } from '../../i18n.js';
import type { Control } from '../../contracts.ts';
import { createMediaField } from './media-field.js';
import { currentDevice, readResponsive, responsiveMediaField } from './responsive.js';

/** 图库条目：字段按后端 []item 的形状读写。 */
interface GalleryItem {
    url?: string;
    alt?: string;
    caption?: string;
    link?: string;
    loading?: string;
    fetchPriority?: string;
}

export function mediaControl(ctx: ControlContext, label: string, path: string, _ctl: Control): void {
    var val = get(ctx, path);
    // 三端响应式媒体对象（如 core.image 的 props.src = { desktop, tablet, mobile }）
    // 走带设备切换器与非桌面端「继承」重置的三端媒体控件，避免把对象当字符串产生 "[object Object]"。
    if ((ctx.node.type === 'core.image' && path === 'props.src') ||
        (val !== null && typeof val === 'object' && !Array.isArray(val))) {
        var isImageSrc = ctx.node.type === 'core.image' && path === 'props.src';
        if (isImageSrc) {
            ctx.panel.setAttribute('data-wb-image-src', '');
        }
        responsiveMediaField(ctx, label, path);
        if (isImageSrc) {
            var device = currentDevice(ctx);
            var hintText = '';
            if (device !== 'desktop' && readResponsive(ctx, path, device) === '') {
                hintText = wbText('wbCtl062', '本端未设置时使用桌面图片。');
            } else if (device === 'desktop' && readResponsive(ctx, path, 'desktop') === '' &&
                (readResponsive(ctx, path, 'tablet') !== '' || readResponsive(ctx, path, 'mobile') !== '')) {
                hintText = wbText('wbCtl063', '宽屏未设置时使用平板/手机图片。');
            }
            if (hintText) {
                var p = document.createElement('p');
                p.className = 'wb-hint';
                p.textContent = hintText;
                ctx.panel.appendChild(p);
            }
        }
        return;
    }
    createMediaField(ctx, label, path, val, function (url) { commit(ctx, path, url); });
}

// mediaListControl 多图列表（后端 []string，媒体库逐张添加/移除；用于背景轮播）。
export function mediaListControl(ctx: ControlContext, label: string, path: string, ctl: Control): void {
    var wrap = document.createElement('div'); wrap.className = 'wb-field';
    var caption = document.createElement('label'); caption.textContent = label; wrap.appendChild(caption);
    var stored = get(ctx, path);
    var list = (Array.isArray(stored) ? stored as string[] : []);
    var box = document.createElement('div'); box.className = 'wb-medialist';
    list.forEach(function (url, idx) {
        var row = document.createElement('div'); row.className = 'wb-medialist-row';
        var img = document.createElement('img'); img.className = 'wb-medialist-thumb'; img.alt = '';
        img.src = normalizeAssetURL(url) || url;
        var del = document.createElement('button'); del.type = 'button';
        del.className = 'wb-btn wb-btn-ghost wb-btn-sm'; del.textContent = wbText('wbCtl054', '移除');
        del.addEventListener('click', function () {
            var current = get(ctx, path);
            var next: string[] = (Array.isArray(current) ? current as string[] : []).slice();
            next.splice(idx, 1);
            commit(ctx, path, next);
            ctx.self.syncInspector();
        });
        row.appendChild(img); row.appendChild(del); box.appendChild(row);
    });
    var add = document.createElement('button'); add.type = 'button';
    add.className = 'wb-btn wb-btn-secondary wb-btn-sm'; add.textContent = wbText('wbCtl055', '+ 添加图片');
    add.addEventListener('click', function () {
        ctx.self.openMediaPicker!(function (u) {
            var current = get(ctx, path);
            var next: string[] = (Array.isArray(current) ? current as string[] : []).slice();
            next.push(u);
            commit(ctx, path, next);
            ctx.self.syncInspector();
        });
    });
    box.appendChild(add);
    wrap.appendChild(box);
    ctx.panel.appendChild(wrap);
}

// spacer 三端高度已由 schema 驱动（ct:"rtext"）渲染。
// gallery 图片列表：缩略图网格（计数 + 3 列格 + 选中详情）。
//
// 为什么不再是一行一张卡：检查器面板只有 260px 宽，一行一张卡时 10 张图要滚三屏，
// 而这组图的编辑动作是「挑图、排序、改一两处文案」—— 逐行卡片把「整组长什么样」
// 挤出视野，用户看不出图集效果。缩略图网格把整组压进一屏，文字字段收进选中后展开的详情区。
//
// 状态约定：selectedIdx 是**本地 UI 状态**，不进 props、不参与 commit，选中只改界面。
// 数据变更一律走 save() → commit(ctx, itemsPath, items)；增删清空后 syncInspector() 重取面板。
type GalleryPick = (urls: string[], items: unknown[]) => void;

function galleryBlankItem(url: string): GalleryItem {
    return { url: url, alt: '', caption: '', link: '', loading: '', fetchPriority: '' };
}

export function galleryItemsPanel(ctx: ControlContext, itemsPath: string): void {
    if (!Array.isArray(get(ctx, itemsPath))) set(ctx, itemsPath, []);
    // 面板持有独立草稿，避免提交前原地修改文档使 journal 差异变为空。
    var items = structuredClone(get(ctx, itemsPath) as GalleryItem[]);
    var selected = -1;
    var dragFrom = -1;

    function active(): boolean {
        return root.isConnected && ctx.self.selectedId === ctx.node.id;
    }
    function save(): void {
        if (!active()) { return; }
        commit(ctx, itemsPath, structuredClone(items));
    }
    function reload(): void { ctx.self.syncInspector(); }

    // 多选追加：宿主有多选走多选；只有单选时退化为「开一次选一张」，不报错、不改预期。
    function pick(onPick: GalleryPick): boolean {
        var documentAtOpen = ctx.self.doc;
        var nodeAtOpen = ctx.self.findNode(ctx.node.id);
        function accept(urls: string[]): void {
            // 媒体库迟到结果只属于打开时的文档、节点与检查器。
            if (!active() || ctx.self.doc !== documentAtOpen || ctx.self.findNode(ctx.node.id) !== nodeAtOpen) { return; }
            onPick(urls, []);
        }
        if (typeof ctx.self.openMediaPickerMulti === 'function') {
            ctx.self.openMediaPickerMulti(function (urls) { accept(Array.isArray(urls) ? urls : []); });
            return true;
        }
        if (typeof ctx.self.openMediaPicker === 'function') {
            ctx.self.openMediaPicker(function (url) { accept(url ? [url] : []); });
            return true;
        }
        return false;
    }

    function append(urls: string[]): void {
        var added = 0;
        urls.forEach(function (url) {
            if (!url) { return; }
            items.push(galleryBlankItem(url));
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

    // ---------------- 顶部：计数 + 清空（二次确认，3 秒未确认复原） ----------------
    function head(): HTMLElement {
        var box = document.createElement('div'); box.className = 'wb-gallery-head';
        var count = document.createElement('span'); count.className = 'wb-gallery-count';
        count.textContent = items.length ? wbFormat(wbText('wbCtl064', '{count} 张'), {count: items.length}) : wbText('wbCtl065', '还没有图片');
        box.appendChild(count);
        if (!items.length) { return box; }
        var trashIcon = '<svg viewBox="0 0 24 24" width="13" height="13" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M3 6h18"/><path d="M8 6V4h8v2"/><path d="M19 6v14a2 2 0 0 1-2 2H7a2 2 0 0 1-2-2V6"/></svg>';
        var clear = document.createElement('button');
        clear.type = 'button'; clear.className = 'wb-gallery-clear';
        clear.title = wbText('wbCtl066', '清空全部'); clear.setAttribute('aria-label', wbText('wbCtl067', '清空全部图片'));
        clear.innerHTML = trashIcon;
        var armed = false;
        var timer = 0;
        clear.addEventListener('click', function () {
            if (!armed) {
                armed = true;
                clear.classList.add('is-armed');
                clear.textContent = wbText('wbCtl068', '确认清空');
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

    // ---------------- 网格：3 列缩略图 + 末格「＋」 ----------------
    function cell(item: GalleryItem, idx: number): HTMLElement {
        var box = document.createElement('div');
        box.className = 'wb-gallery-cell';
        box.setAttribute('data-wb-gallery-idx', String(idx));
        box.setAttribute('role', 'button');
        box.setAttribute('tabindex', '0');
        box.setAttribute('aria-label', wbFormat(wbText('wbCtl069', '第 {index} 张{suffix}'), {index: idx + 1, suffix: item.url ? '' : wbText('wbCtl070', '（未选择）')}));
        if (idx === selected) { box.classList.add('is-selected'); }
        var url = normalizeAssetURL(item.url || '');
        if (url) {
            var img = document.createElement('img');
            img.src = url; img.alt = ''; img.loading = 'lazy'; img.draggable = false;
            box.appendChild(img);
            box.draggable = true;
        } else {
            box.classList.add('is-empty');
            var blank = document.createElement('span');
            blank.className = 'wb-gallery-ph'; blank.textContent = wbText('wbCtl071', '未选择');
            box.appendChild(blank);
        }
        var badge = document.createElement('span');
        badge.className = 'wb-gallery-idx'; badge.textContent = String(idx + 1);
        box.appendChild(badge);
        var del = document.createElement('button');
        del.type = 'button'; del.className = 'wb-gallery-del'; del.textContent = '✕'; del.title = wbText('wbCtl072', '删除这张');
        del.setAttribute('aria-label', wbFormat(wbText('wbCtl073', '删除第 {index} 张'), {index: idx + 1}));
        del.addEventListener('click', function (ev) { ev.stopPropagation(); removeAt(idx); });
        box.appendChild(del);
        box.addEventListener('click', function () {
            selected = selected === idx ? -1 : idx;
            render();
        });
        box.addEventListener('keydown', function (ev) {
            if (ev.key === 'Enter' || ev.key === ' ') {
                ev.preventDefault();
                selected = selected === idx ? -1 : idx;
                render();
            }
        });
        // 拖拽排序：只在有图的格子上可拖（空占位没有意义），落下时按「插入到目标位」重排。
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

    function clearDragMarks(): void {
        root.querySelectorAll('.wb-gallery-cell').forEach(function (el) {
            el.classList.remove('is-dragging', 'is-droptarget');
        });
    }

    function addCell(): HTMLElement {
        var btn = document.createElement('button');
        btn.type = 'button'; btn.className = 'wb-gallery-addcell'; btn.title = wbText('wbCtl074', '从媒体库选择图片');
        btn.setAttribute('aria-label', wbText('wbCtl075', '从媒体库添加图片'));
        btn.textContent = '＋';
        btn.addEventListener('click', function () {
            pick(function (urls) { append(urls); });
        });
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
        btn.textContent = wbText('wbCtl074', '从媒体库选择图片');
        btn.addEventListener('click', function () {
            pick(function (urls) { append(urls); });
        });
        return btn;
    }

    // ---------------- 详情：只渲染选中那一张的文字字段 ----------------
    function detailRow(labelText: string): HTMLElement {
        var row = document.createElement('label'); row.className = 'wb-gallery-drow';
        var cap = document.createElement('span'); cap.className = 'wb-gallery-dlabel'; cap.textContent = labelText;
        row.appendChild(cap);
        return row;
    }

    function detailInput(labelText: string, type: string, value: string, placeholder: string, onEdit: (v: string) => void): HTMLElement {
        var row = detailRow(labelText);
        var input = document.createElement('input');
        input.type = type; input.value = value; input.placeholder = placeholder;
        if (labelText === wbText('wbCtl079', '替代文字')) { input.maxLength = 200; }
        input.addEventListener('change', function () { onEdit(input.value); });
        row.appendChild(input);
        return row;
    }

    function detailSelect(labelText: string, options: Array<[string, string]>, current: string, onEdit: (v: string) => void): HTMLElement {
        var row = detailRow(labelText);
        var sel = document.createElement('select');
        sel.className = 'wb-unit-select';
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

    // 单张替换：优先走单选媒体库，宿主只有多选时取第一张。
    function pickSingle(onPick: (url: string) => void): boolean {
        var documentAtOpen = ctx.self.doc;
        var nodeAtOpen = ctx.self.findNode(ctx.node.id);
        function accept(url: string): void {
            if (!active() || ctx.self.doc !== documentAtOpen || ctx.self.findNode(ctx.node.id) !== nodeAtOpen) { return; }
            if (url) { onPick(url); }
        }
        if (typeof ctx.self.openMediaPicker === 'function') {
            ctx.self.openMediaPicker(function (url) { accept(url || ''); });
            return true;
        }
        if (typeof ctx.self.openMediaPickerMulti === 'function') {
            ctx.self.openMediaPickerMulti(function (urls) { accept(Array.isArray(urls) && urls.length ? urls[0] : ''); });
            return true;
        }
        return false;
    }

    function detail(item: GalleryItem, idx: number): HTMLElement {
        var box = document.createElement('div'); box.className = 'wb-gallery-detail';
        box.appendChild(detailInput(wbText('wbCtl078', '图片地址'), 'url', item.url || '', wbText('wbCtl092', 'https://… 或 /storage/…'), function (v) {
            item.url = v.trim();
            save();
            render();
        }));
        var pickRow = document.createElement('div'); pickRow.className = 'wb-gallery-drow';
        var pickCap = document.createElement('span'); pickCap.className = 'wb-gallery-dlabel'; pickCap.textContent = wbText('wbCtl048', '媒体库');
        var pickBtn = document.createElement('button');
        pickBtn.type = 'button'; pickBtn.className = 'wb-btn wb-btn-secondary wb-btn-sm';
        pickBtn.textContent = item.url ? wbText('wbCtl077', '更换图片') : wbText('wbCtl076', '选择图片');
        pickBtn.addEventListener('click', function () {
            pickSingle(function (url) {
                item.url = url;
                save();
                render();
            });
        });
        pickRow.appendChild(pickCap);
        pickRow.appendChild(pickBtn);
        box.appendChild(pickRow);
        box.appendChild(detailInput(wbText('wbCtl079', '替代文字'), 'text', item.alt || '', wbText('wbCtl080', '给读屏与搜索用的一句话'), function (v) { item.alt = v; save(); }));
        box.appendChild(detailInput(wbText('wbCtl081', '说明文字'), 'text', item.caption || '', wbText('wbCtl082', '显示在图下方的说明'), function (v) { item.caption = v; save(); }));
        box.appendChild(detailInput(wbText('wbCtl083', '链接'), 'url', item.link || '', 'https://', function (v) { item.link = v; save(); }));
        box.appendChild(detailSelect(wbText('wbCtl084', '加载策略'), [['', wbText('wbCtl085', '继承组件')], ['on', wbText('wbCtl086', '懒加载')], ['off', wbText('wbCtl087', '立即加载')]], item.loading || '', function (v) { item.loading = v; save(); }));
        box.appendChild(detailSelect(wbText('wbCtl088', '优先级'), [['', wbText('wbCtl028', '自动')], ['high', wbText('wbCtl089', '高优先')], ['low', wbText('wbCtl090', '低优先')]], item.fetchPriority || '', function (v) { item.fetchPriority = v; save(); }));
        var rm = document.createElement('button');
        rm.type = 'button'; rm.className = 'wb-btn wb-btn-ghost wb-btn-sm wb-gallery-remove';
        rm.textContent = wbText('wbCtl091', '移除这张');
        rm.addEventListener('click', function () { removeAt(idx); });
        box.appendChild(rm);
        return box;
    }

    var root = document.createElement('div');
    root.className = 'wb-gallery-panel';
    ctx.panel.appendChild(root);

    // 选中切换只重绘本地面板：不重取清单、不发提交，滚动位置与展开态不受影响。
    function render(): void {
        root.textContent = '';
        root.appendChild(head());
        root.appendChild(items.length ? grid() : empty());
        if (selected >= 0 && items[selected]) { root.appendChild(detail(items[selected], selected)); }
    }
    render();
}
