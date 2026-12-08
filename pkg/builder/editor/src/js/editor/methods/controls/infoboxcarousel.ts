// editor/methods/controls/infoboxcarousel.js — core.infoboxcarousel 的条目面板。
//
// 与图片轮播同一副骨架（carouselItemPanel），差异只在两处：
//   1. 格子里不画真图 —— 检查器面板只有 260px 宽，一张背景图缩进 4/3 的格子里
//      既看不清图也看不出文字层级。改用「标题文字 + 模式色块」示意：背景图模式
//      整格压深并反白，无图标模式用虚线格，编号模式在角落写编号。
//   2. 详情区字段随「图标区」类型联动显隐（Elementor condition 那种行为）：
//      icon/background → 图片地址；number → 编号文字；background → 额外一条遮罩滑块。
//      联动靠 redraw()（重绘本面板）而不是隐藏 DOM：切换后字段是「不存在」，
//      不会出现隐藏字段仍被 Tab 聚焦、仍参与表单读值的半吊子状态。
import { heading } from './base.js';
import type { ControlContext } from './base.ts';
import {
    carouselItemPanel, detailInput, detailSelect, detailTextarea, detailRange,
    detailInputWithButton, pickOneImage, detailRow,
} from './imagecarousel.js';
import type { ItemDetailApi } from './imagecarousel.ts';

interface InfoboxItem {
    visualType?: string;
    image?: string;
    iconText?: string;
    overlay?: number;
    title?: string;
    subtitle?: string;
    content?: string;
    buttonText?: string;
    link?: string;
    linkTarget?: string;
}

const VISUAL_LABELS: Array<[string, string]> = [
    ['none', '不显示'],
    ['icon', '图标'],
    ['background', '背景图'],
    ['number', '编号文字'],
];

const VISUAL_TAG: Record<string, string> = {
    none: '无图标',
    icon: '小图标',
    background: '背景图',
    number: '编号',
};

/** 卡片形态的默认值：后端 ct tag default=number、overlay default=35。 */
const DEFAULT_VISUAL = 'number';
const DEFAULT_OVERLAY = 35;

function visualOf(item: InfoboxItem): string {
    return item.visualType || DEFAULT_VISUAL;
}

/** 从媒体库选到的图默认当背景（infobox 的图只在背景模式上成规模用）。 */
function blankInfobox(url: string): InfoboxItem {
    if (!url) {
        return { visualType: DEFAULT_VISUAL, image: '', iconText: '', overlay: DEFAULT_OVERLAY, title: '', subtitle: '', content: '', buttonText: '', link: '', linkTarget: '' };
    }
    return { visualType: 'background', image: url, iconText: '', overlay: DEFAULT_OVERLAY, title: '', subtitle: '', content: '', buttonText: '', link: '', linkTarget: '' };
}

export function infoboxcarouselPanel(ctx: ControlContext): void {
    heading(ctx, '卡片列表');
    carouselItemPanel<InfoboxItem>(ctx, {
        itemsPath: 'props.items',
        unit: '张',
        emptyLabel: '从媒体库选择背景图',
        blank: blankInfobox,
        face: function (item) {
            var type = visualOf(item);
            var sub = VISUAL_TAG[type] || '编号';
            if (type === 'number' && item.iconText) { sub = '编号 ' + item.iconText; }
            if (type === 'background') { sub = '背景图 · 遮罩 ' + (typeof item.overlay === 'number' ? item.overlay : DEFAULT_OVERLAY) + '%'; }
            var tone = 'is-ifc';
            if (type === 'background') { tone += ' is-ifc-bg'; }
            if (type === 'none') { tone += ' is-ifc-none'; }
            return {
                text: item.title || (item.image ? '已选图' : '未命名卡片'),
                sub: sub,
                tone: tone,
            };
        },
        // 编号卡片不需要图，媒体库导入之外还要一条「新建空卡片」的通路。
        extra: function (api) {
            var wrap = document.createElement('div'); wrap.className = 'wb-gallery-head';
            var add = document.createElement('button');
            add.type = 'button'; add.className = 'wb-btn wb-btn-secondary wb-btn-sm';
            add.textContent = '＋ 新建空卡片';
            add.addEventListener('click', function () { api.append(blankInfobox('')); });
            wrap.appendChild(add);
            return wrap;
        },
        detail: function (item, idx, api) { return detailOf(ctx, item, api); },
    });
}

function detailOf(ctx: ControlContext, item: InfoboxItem, api: ItemDetailApi): HTMLElement {
    var type = visualOf(item);
    var box = document.createElement('div'); box.className = 'wb-gallery-detail';

    box.appendChild(detailSelect('图标区', VISUAL_LABELS, type, function (v) {
        item.visualType = v;
        api.save();
        api.redraw();   // 字段随类型重建：切换后旧字段彻底消失，不留隐藏输入框
    }));

    if (type === 'icon' || type === 'background') {
        box.appendChild(detailInputWithButton('图片地址', 'url', item.image || '', 'https://', '选图',
            function (v) { item.image = v; api.save(); api.reload(); },
            function () { pickOneImage(ctx, function (url) { item.image = url; api.save(); api.reload(); }); }));
    }
    if (type === 'icon') {
        box.appendChild(note('小图标显示在标题上方，建议正方形、约 48px。'));
    }
    if (type === 'number') {
        box.appendChild(detailInput('编号文字', 'text', item.iconText || '', '01.', function (v) { item.iconText = v; api.save(); }));
    }
    if (type === 'background') {
        box.appendChild(detailRange('遮罩浓度', typeof item.overlay === 'number' ? item.overlay : DEFAULT_OVERLAY, function (v) {
            item.overlay = v; api.save();
        }));
        box.appendChild(note('数值越大背景越暗、文字越清晰；背景图模式卡片文字自动反白。'));
    }

    box.appendChild(detailInput('标题', 'text', item.title || '', '卡片主标题', function (v) { item.title = v; api.save(); }));
    box.appendChild(detailInput('副标题', 'text', item.subtitle || '', '标题上方的一行小字', function (v) { item.subtitle = v; api.save(); }));
    box.appendChild(detailTextarea('正文', item.content || '', '支持换行，纯文本', 3, function (v) { item.content = v; api.save(); }));
    box.appendChild(detailInput('按钮文字', 'text', item.buttonText || '', '留空则不显示按钮', function (v) { item.buttonText = v; api.save(); }));
    box.appendChild(detailInput('链接', 'url', item.link || '', 'https://', function (v) { item.link = v; api.save(); }));
    box.appendChild(detailSelect('打开方式', [['', '当前窗口'], ['_blank', '新窗口']], item.linkTarget || '', function (v) { item.linkTarget = v; api.save(); }));
    box.appendChild(note('按钮文字留空时，整张卡片变成可点链接（前提是填了链接）。'));

    var rm = document.createElement('button');
    rm.type = 'button'; rm.className = 'wb-btn wb-btn-ghost wb-btn-sm wb-gallery-remove';
    rm.textContent = '移除这一张';
    rm.addEventListener('click', function () { api.remove(); });
    box.appendChild(rm);
    return box;
}

function note(text: string): HTMLElement {
    var row = detailRow('');
    var span = document.createElement('span'); span.className = 'wb-carousel-note'; span.textContent = text;
    row.appendChild(span);
    row.className = 'wb-gallery-drow wb-carousel-note-row';
    return row;
}
