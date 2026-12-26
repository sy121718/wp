// editor/methods/controls/media.js — 媒体选择与图片列表控件（从 methods/inspector.js 提取）。

import { commit, get } from './base.js';
import type { ControlContext } from './base.ts';
import { normalizeAssetURL } from '../../core.js';
import { carouselItemPanel, detailInput, detailSelect, pickOneImage, type ItemDetailApi } from './imagecarousel.js';
import { wbText } from '../../i18n.js';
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
export function galleryItemsPanel(ctx: ControlContext, itemsPath: string): void {
    carouselItemPanel<GalleryItem>(ctx, {
        itemsPath,
        gallery: true,
        blank: url => ({ url, alt: '', caption: '', link: '', loading: '', fetchPriority: '' }),
        face: item => ({
            text: item.alt || wbText('wbCtl071', '未选择'),
            img: item.url,
            tone: item.url ? '' : 'is-empty',
        }),
        detail,
    });

    function detail(item: GalleryItem, idx: number, api: ItemDetailApi): HTMLElement {
        var box = document.createElement('div'); box.className = 'wb-gallery-detail';
        box.appendChild(detailInput(wbText('wbCtl078', '图片地址'), 'url', item.url || '', wbText('wbCtl092', 'https://… 或 /storage/…'), function (v) {
            item.url = v.trim();
            api.save();
            api.redraw();
        }));
        var pickRow = document.createElement('div'); pickRow.className = 'wb-gallery-drow';
        var pickCap = document.createElement('span'); pickCap.className = 'wb-gallery-dlabel'; pickCap.textContent = wbText('wbCtl048', '媒体库');
        var pickBtn = document.createElement('button');
        pickBtn.type = 'button'; pickBtn.className = 'wb-btn wb-btn-secondary wb-btn-sm';
        pickBtn.textContent = item.url ? wbText('wbCtl077', '更换图片') : wbText('wbCtl076', '选择图片');
        pickBtn.addEventListener('click', function () {
            pickOneImage(ctx, function (url) {
                item.url = url;
                api.save();
                api.redraw();
            });
        });
        pickRow.appendChild(pickCap);
        pickRow.appendChild(pickBtn);
        box.appendChild(pickRow);
        box.appendChild(detailInput(wbText('wbCtl079', '替代文字'), 'text', item.alt || '', wbText('wbCtl080', '给读屏与搜索用的一句话'), function (v) { item.alt = v; api.save(); }, 200));
        box.appendChild(detailInput(wbText('wbCtl081', '说明文字'), 'text', item.caption || '', wbText('wbCtl082', '显示在图下方的说明'), function (v) { item.caption = v; api.save(); }));
        box.appendChild(detailInput(wbText('wbCtl083', '链接'), 'url', item.link || '', 'https://', function (v) { item.link = v; api.save(); }));
        box.appendChild(detailSelect(wbText('wbCtl084', '加载策略'), [['', wbText('wbCtl085', '继承组件')], ['on', wbText('wbCtl086', '懒加载')], ['off', wbText('wbCtl087', '立即加载')]], item.loading || '', function (v) { item.loading = v; api.save(); }));
        box.appendChild(detailSelect(wbText('wbCtl088', '优先级'), [['', wbText('wbCtl028', '自动')], ['high', wbText('wbCtl089', '高优先')], ['low', wbText('wbCtl090', '低优先')]], item.fetchPriority || '', function (v) { item.fetchPriority = v; api.save(); }));
        var rm = document.createElement('button');
        rm.type = 'button'; rm.className = 'wb-btn wb-btn-ghost wb-btn-sm wb-gallery-remove';
        rm.textContent = wbText('wbCtl091', '移除这张');
        rm.addEventListener('click', function () { api.remove(); });
        box.appendChild(rm);
        return box;
    }
}
