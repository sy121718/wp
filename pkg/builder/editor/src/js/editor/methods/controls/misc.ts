import { motionTimeline } from './motion-timeline.js';
import { columnPicker } from './columns.js';
import { gridChoice } from '../../grid-layout.js';
// editor/methods/controls/misc.js — schema 字段分发、手写面板编排与 slot 填充（从 methods/inspector.js 提取）。

import { renderCardTools, removePresetControls, listFromCollection } from './card-template.js';
import { componentSchemas, controlLabel, optionLabel, getHost, getHostExtras, paletteItems, buildInsertNode, meta, themePrimary } from '../../core.js';
import type { EditorHost } from '../../core.ts';
import { productFieldValue, sourceChoices, collectionFields, type CollectionSchema } from './field-source.js';
import { get, set, commit, heading, field, checkbox, segmentedField } from './base.js';
import type { ControlContext, AfterCommit } from './base.ts';
import type { ControlSchema, MotionChoices } from '../../contracts.generated.d.ts';
import type { Device } from '../../instance.ts';
import { colorControl } from './color.js';
import { datetimeControl } from './datetime.js';
import { cornersControl } from './corners.js';
import { responsiveGradientField } from './gradient.js';
import { dimensionControl, marginControl, spacingControl, boxSpacingControl, rtextControl, ralignControl } from './spacing.js';
import {
    responsiveSizeControl, responsiveSegmentField,
    responsiveSelectField, responsiveMediaField, responsiveMediaListField,
    readResponsive, readResponsiveList, writeResponsive, currentDevice,
} from './responsive.js';
import { DEFAULT_GRADIENT } from './gradient.js';
import { mediaControl, mediaListControl, galleryItemsPanel } from './media.js';
import { imagecarouselPanel } from './imagecarousel.js';
import { infoboxcarouselPanel } from './infoboxcarousel.js';
import { workflowPanel } from './workflow.js';
import { listPickerControl } from './listpicker.js';
import { richTextField, iconPopupPicker } from './text.js';
import { isNodeSticky, renderStickyGuard } from './sticky-guard.js';
import { listPanel, socialPanel, bindRepeaterPanel, marqueePanel, navPanel, faqPanel, treemenuPanel } from './repeater.js';
import { tablePanel, formPanel, checkoutFormPanel } from './structured.js';
import { slideRowsOf, slideRowIndexOf, duplicateInsertIndex } from '../../slide-list.js';
import type { SlideRow } from '../../slide-list.ts';
import type { ComponentNode } from '../../contracts.ts';
import { wbText, wbFormat } from '../../i18n.js';

// 多个字段共享同一份宿主目录；请求失败后允许重试。
const collectionSchemas = new WeakMap<EditorHost, Promise<CollectionSchema[]>>();
export async function loadCollections(): Promise<CollectionSchema[]> {
    const host = getHost() as EditorHost & {collections?: () => Promise<unknown[]>};
    let pending = collectionSchemas.get(host);
    if (!pending) {
        pending = Promise.resolve().then(async () => (await host.collections?.() || []) as CollectionSchema[]).catch(error => {
            collectionSchemas.delete(host);
            throw error;
        });
        collectionSchemas.set(host, pending);
    }
    return pending;
}

function sourceFieldControl(ctx: ControlContext, label: string, path: string, collectionField: boolean): void {
    const slot = ctx.panel;
    const wrap = document.createElement('div');
    wrap.className = 'wb-field wb-field-source';
    const cap = document.createElement('label');
    cap.textContent = label;
    wrap.appendChild(cap);
    const holder = document.createElement('div');
    holder.className = 'wb-source-control wb-hint';
    wrap.appendChild(holder);
    slot.appendChild(wrap);
    const product = ctx.node.type === 'core.productList';
    const collection = collectionField ? String(get(ctx, 'props.collectionSource') || '') : undefined;
    if (collectionField && !collection) {
        holder.textContent = wbText('wbIns001', '先选「内容集合」，再挑字段');
        return;
    }
    const active = () => wrap.isConnected !== false && ctx.self.selectedId === ctx.node.id &&
        ctx.self.findNode(ctx.node.id)?.type === ctx.node.type &&
        (!collectionField || collection === get(ctx, 'props.collectionSource'));
    const current = () => {
        const raw = get(ctx, path);
        return product ? productFieldValue(path, raw) : String(raw ?? '').trim();
    };
    const custom = '$custom';
    let picker: WBSelectInstance | undefined;
    function select(list: CollectionSchema[], failed = false): void {
        if (!active()) return;
        const value = current();
        const options = sourceChoices(list, value, product, collection);
        if (product && path === 'props.imageAltField') options[0][1] = wbText('wbFldAutoTitle', '跟随标题');
        if (!product) options.push([custom, wbText('wbFldCustom', '自定义')]);
        holder.textContent = '';
        holder.className = 'wb-source-control';
        picker = (window.WBUI.select as WBSelectApi).create(options, value, {
            key: path, label, searchable: true,
            onChange(next) {
                if (!active()) return;
                if (!product && next === custom) {
                    picker?.destroy();
                    picker = undefined;
                    const input = document.createElement('input');
                    input.type = 'text';
                    input.className = 'form-input form-input--sm';
                    input.value = current();
                    input.placeholder = wbText('wbIns007', '或手动输入字段路径');
                    input.setAttribute('aria-label', label);
                    input.addEventListener('change', () => {
                        if (!active()) return;
                        const next = input.value.trim();
                        const schema = collection && list.find(s => s.Source === collection);
                        if (schema && next && !collectionFields(schema).has(next)) {
                            input.setCustomValidity(wbText('wbFldInvalid', '该集合没有此字段，请重新选择。'));
                            input.reportValidity();
                            return;
                        }
                        input.setCustomValidity('');
                        commit(ctx, path, next);
                    });
                    const back = document.createElement('button');
                    back.type = 'button';
                    back.className = 'wb-btn wb-btn-sm wb-btn-secondary';
                    back.textContent = wbText('wbCtl060', '选择');
                    back.addEventListener('click', () => {
                        select(list, failed);
                        picker?.trigger.focus();
                    });
                    holder.replaceChildren(input, back);
                    input.focus();
                    input.select();
                    return;
                }
                commit(ctx, path, next);
            },
        });
        holder.appendChild(picker.root);
        if (failed) {
            const retry = document.createElement('button');
            retry.type = 'button';
            retry.className = 'wb-btn wb-btn-sm wb-btn-secondary';
            retry.textContent = '↻';
            retry.title = wbText('wbFldFailed', '字段加载失败，点击重试');
            retry.setAttribute('aria-label', retry.title);
            retry.addEventListener('click', load);
            holder.appendChild(retry);
        }
    }
    function load(): void {
        picker?.destroy();
        picker = undefined;
        holder.textContent = wbText('wbIns002', '字段载入中…');
        const doc = ctx.self.doc;
        void loadCollections().then(
            list => { if (ctx.self.doc === doc) select(list); },
            () => { if (ctx.self.doc === doc) select([], true); },
        );
    }
    load();
}

// isPlainTextMode core.text 的「纯文本」模式：正文不用 Trix（保留多行输入）。
// mode 切换后经 modeAfter 重建检查器，重新决定编辑形态。
export function isPlainTextMode(ctx: ControlContext): boolean {
    return ctx.node.type === 'core.text' && (get(ctx, 'props.mode') || 'richtext') === 'plaintext';
}

// mode 切换(richtext/plaintext)后重建检查器以切换编辑形态。
//
// 必须先 invalidateInspector：syncInspector 只在「选中的节点换了」时才清空面板，
// 而切换 mode 时节点还是同一个对象 —— 不清空的话 idiomorph 会把旧的 Trix
// 编辑器原样保留下来，正文区看起来「两个模式完全一样」。
export function modeAfter(ctx: ControlContext): void {
    if (ctx.self.invalidateInspector) ctx.self.invalidateInspector();
    ctx.self.syncInspector();
}

// ensureLayoutDefaults 切换排版引擎时补齐该引擎必需的参数字段。
// 只写 engine 会让构建校验失败（grid 缺 grid、flex 缺 flex），表现为预览 422。
function ensureLayoutDefaults(ctx: ControlContext, engine: string): void {
    if (engine === 'grid') {
        var grid = get(ctx, 'props.layout.grid') as Record<string, unknown> | null;
        if (!grid || typeof grid !== 'object') { grid = {}; set(ctx, 'props.layout.grid', grid); }
        if (!gridChoice(grid, 'desktop')) set(ctx, 'props.layout.grid.columns.desktop', 2);
        if (!grid.columnGap) set(ctx, 'props.layout.grid.columnGap', { desktop: '20px' });
        if (!grid.rowGap) set(ctx, 'props.layout.grid.rowGap', { desktop: '20px' });
        return;
    }
    var flex = get(ctx, 'props.layout.flex') as Record<string, unknown> | null;
    if (!flex || typeof flex !== 'object') { flex = {}; set(ctx, 'props.layout.flex', flex); }
    if (!flex.direction) set(ctx, 'props.layout.flex.direction', { desktop: 'column' });
    if (!flex.gap) set(ctx, 'props.layout.flex.gap', { desktop: '16px' });
}

// 图案选项与 Go 侧 patternOptions 保持一致。
function patternChoices(): Array<[string, string]> {
    return [
        ['', wbText('wbIns008', '无')], ['dots', wbText('wbIns009', '点阵')],
        ['grid', wbText('wbIns010', '网格')], ['overlay', wbText('wbIns011', '细网格')],
        ['diagonal-stripes', wbText('wbIns012', '斜纹')], ['diagonal-lines', wbText('wbIns013', '细斜线')],
        ['vertical-stripes', wbText('wbIns014', '竖纹')], ['horizontal-stripes', wbText('wbIns015', '横纹')],
        ['zigzag', wbText('wbIns016', '锯齿')], ['checkerboard', wbText('wbIns017', '棋盘')],
        ['triangles', wbText('wbIns018', '三角')], ['diamond', wbText('wbIns019', '菱形')],
        ['crosses', wbText('wbIns020', '十字')], ['plus', wbText('wbIns021', '加号')],
        ['squares', wbText('wbIns022', '方块')], ['circles', wbText('wbIns023', '大圆点')],
        ['polka', wbText('wbIns024', '交错波点')], ['ripple', wbText('wbIns025', '同心波纹')],
        ['bricks', wbText('wbIns026', '砖块')], ['rain', wbText('wbIns027', '雨丝')],
        ['honeycomb', wbText('wbIns028', '蜂窝')],
    ];
}

/** 某端显式写的背景类型（空 = 继承/未设）。 */
function bgTypeRaw(ctx: ControlContext, device: Device): string {
    return readResponsive(ctx, 'props.visual.bgType', device);
}

/** 某端实际生效的背景类型：本端 → 桌面 → 仅一端有值 → 旧优先级推断。 */
function effectiveBgType(ctx: ControlContext, device: Device): string {
    var own = bgTypeRaw(ctx, device);
    if (own !== '') return own;
    var desktop = bgTypeRaw(ctx, 'desktop');
    if (device !== 'desktop' && desktop !== '') return desktop;
    var nonEmpty = (['desktop', 'tablet', 'mobile'] as Device[]).map(function (d) { return bgTypeRaw(ctx, d); })
        .filter(function (v) { return v !== ''; });
    if (nonEmpty.length === 1) return nonEmpty[0];
    if (readResponsiveList(ctx, 'props.visual.bgSlides', device).length) return 'slides';
    if (readResponsive(ctx, 'props.visual.bgGradient', device)) return 'gradient';
    if (readResponsive(ctx, 'props.visual.bgImage', device)) return 'image';
    if (readResponsive(ctx, 'props.visual.pattern', device)) return 'pattern';
    if (readResponsive(ctx, 'props.visual.bgVideo', device)) return 'video';
    return '';
}

// 背景类型决定哪些 schema 字段可见（素材字段已由手写面板承担）。
var BG_SCHEMA_FIELDS: Record<string, string[]> = {
    gradient: ['visual.bgGradientAnimated'],
    pattern: ['visual.patternColor'],
    image: ['visual.bgPosition', 'visual.bgPositionXY', 'visual.bgAttachment', 'visual.bgRepeat', 'visual.bgSize', 'visual.bgSizeValue'],
    slides: ['visual.bgSlideInterval'],
    video: [],
    none: [],
};
var ALL_BG_SCHEMA_FIELDS = Object.keys(BG_SCHEMA_FIELDS).reduce(function (out: string[], key) {
    return out.concat(BG_SCHEMA_FIELDS[key]);
}, []);

function schemaFieldEl(panel: Element, key: string): HTMLElement | null {
    var slot = panel.querySelector<HTMLElement>('[data-wb-slot="' + key + '"]');
    if (slot) return slot;
    var input = panel.querySelector<HTMLElement>('[data-wb-path="' + key + '"]');
    return input ? input.closest<HTMLElement>('.wb-field') : null;
}

function filterBackgroundSchemaFields(panel: Element, type: string): void {
    var show: Record<string, boolean> = {};
    (BG_SCHEMA_FIELDS[type] || []).forEach(function (key) { show[key] = true; });
    ALL_BG_SCHEMA_FIELDS.forEach(function (key) {
        var el = schemaFieldEl(panel, key);
        if (el) el.hidden = !show[key];
    });
}

/**
 * containerBackgroundPanel 容器背景面板：类型按设备选择，只显示当前类型的素材控件；
 * 类型相关的 schema 字段（图案颜色/图片定位等）按类型显隐。
 */
export function containerBackgroundPanel(ctx: ControlContext): void {
    var group = sectionFor(ctx, 'background', wbText('wbIns029', '背景'));
    var panel = ctx.panel;
    var device = currentDevice(ctx);
    var type = effectiveBgType(ctx, device);
    var holder = document.createElement('div');
    into(ctx, holder, function () {
        var baseChoices: Array<[string, string]> = [
            ['gradient', wbText('wbIns030', '渐变')], ['pattern', wbText('wbIns031', '图案')],
            ['image', wbText('wbIns032', '图片')], ['slides', wbText('wbIns033', '轮播')],
            ['video', wbText('wbIns034', '视频')],
        ];
        var choices: Array<[string, string]> = device === 'desktop'
            ? ([['', wbText('wbIns008', '无')]] as [string, string][]).concat(baseChoices)
            : ([['', wbText('wbIns035', '继承')], ['none', wbText('wbIns008', '无')]] as [string, string][]).concat(baseChoices);
        responsiveSegmentField(ctx, wbText('wbIns036', '背景类型'), 'props.visual.bgType', choices, function () {
            // 桌面选「渐变」但还没设值时给一套默认渐变，画布不至于仍是空白；
            // 平板/手机留空表示继承桌面，不在这里覆盖成默认色。
            if (device === 'desktop' && effectiveBgType(ctx, device) === 'gradient' &&
                readResponsive(ctx, 'props.visual.bgGradient', 'desktop') === '') {
                writeResponsive(ctx, 'props.visual.bgGradient', 'desktop', DEFAULT_GRADIENT);
            }
            if (ctx.self.syncInspector) ctx.self.syncInspector();
        });
        if (type === 'gradient') {
            responsiveGradientField(ctx, wbText('wbIns037', '背景渐变'), 'props.visual.bgGradient');
        } else if (type === 'pattern') {
            responsiveSelectField(ctx, wbText('wbIns038', '图案背景'), 'props.visual.pattern', patternChoices());
        } else if (type === 'image') {
            responsiveMediaField(ctx, wbText('wbIns039', '背景图片'), 'props.visual.bgImage');
        } else if (type === 'slides') {
            responsiveMediaListField(ctx, wbText('wbIns040', '背景轮播图'), 'props.visual.bgSlides');
        } else if (type === 'video') {
            rtextControl(ctx, wbText('wbIns041', '视频地址'), 'props.visual.bgVideo', { key: 'bgVideo', kind: 'rtext' }, wbText('wbIns042', 'mp4/webm 直链'));
            responsiveMediaField(ctx, wbText('wbIns043', '视频封面'), 'props.visual.bgVideoPoster');
        }
    });
    // 插到背景分组顶部（summary 之后），现有字段保持在下。
    var summary = group.querySelector(':scope > summary');
    var anchor: Node | null = summary ? summary.nextSibling : group.firstChild;
    while (holder.firstChild) group.insertBefore(holder.firstChild, anchor);
    filterBackgroundSchemaFields(panel, type);
}

// container 布局面板（嵌套结构未走 ct 声明，字段路径与编译端手写对齐）。
export function containerLayout(ctx: ControlContext): void {
    field(ctx, wbText('wbLayFlow','排列'), 'props.layout.engine', 'segment', [['flex',wbText('wbLayFlex','弹性')], ['grid',wbText('wbLayGrid','网格')]], function (c: ControlContext, value: unknown) {
        ensureLayoutDefaults(c, String(value || ''));
        c.self.syncInspector();
    });
    const flexButton = ctx.panel.querySelector<HTMLButtonElement>('[data-prop-key="layout.engine"] .wb-seg-btn');
    if (flexButton) flexButton.title=wbText('wbLayFlexHelp','按行或列排列，空间不够时可换行');
    columnPicker(ctx);
    if (get(ctx, 'props.layout.engine') === 'grid') {
        responsiveSegmentField(ctx, wbText('wbIns057', '垂直对齐'), 'props.layout.grid.align', [['stretch', wbText('wbIns058', '拉伸')], ['center', wbText('wbIns059', '居中')], ['flex-start', wbText('wbIns060', '顶部')], ['flex-end', wbText('wbIns061', '底部')]]);
        responsiveSegmentField(ctx, wbText('wbIns062', '水平对齐'), 'props.layout.grid.justify', [['stretch', wbText('wbIns058', '拉伸')], ['start', wbText('wbIns063', '居左')], ['center', wbText('wbIns059', '居中')], ['end', wbText('wbIns064', '居右')]]);
        responsiveSizeControl(ctx, wbText('wbLayGapX', '栏距'), 'props.layout.grid.columnGap', { key: 'columnGap', kind: 'rsize' });
        responsiveSizeControl(ctx, wbText('wbLayGapY', '行距'), 'props.layout.grid.rowGap', { key: 'rowGap', kind: 'rsize' });
    } else {
        responsiveSegmentField(ctx, wbText('wbLayDir', '方向'), 'props.layout.flex.direction', [['column', wbText('wbIns069', '纵向')], ['row', wbText('wbIns070', '横向')]]);
        responsiveSegmentField(ctx, wbText('wbLayDist', '分布'), 'props.layout.flex.justify', [['flex-start', wbText('wbIns072', '起始')], ['center', wbText('wbIns059', '居中')], ['flex-end', wbText('wbIns073', '末端')], ['space-between', wbText('wbIns074', '两端')], ['space-around', wbText('wbIns075', '环绕')], ['space-evenly', wbText('wbIns076', '均分')]]);
        responsiveSegmentField(ctx, wbText('wbLayAlign', '对齐'), 'props.layout.flex.align', [['stretch', wbText('wbIns058', '拉伸')], ['center', wbText('wbIns059', '居中')], ['flex-start', wbText('wbIns072', '起始')], ['flex-end', wbText('wbIns073', '末端')]]);
        responsiveSegmentField(ctx, wbText('wbIns078', '换行'), 'props.layout.flex.wrap', [['wrap', wbText('wbIns078', '换行')], ['nowrap', wbText('wbIns079', '不换行')]]);
        responsiveSizeControl(ctx, wbText('wbLayGap', '间距'), 'props.layout.flex.gap', { key: 'gap', kind: 'rsize' });
    }
}
// container 视觉面板。
// 容器背景/边框/圆角/阴影/布局/动效均已统一到 schema 驱动的折叠区块，无需手写面板。

// slider 轮播面板：每屏显示数（三端）+ 开关组。
export function sliderPanel(ctx: ControlContext): void {
    heading(ctx, wbText('wbIns081', '每屏显示数'));
    [['desktop', wbText('wbIns082', '桌面')], ['tablet', wbText('wbIns083', '平板')], ['mobile', wbText('wbIns084', '手机')]].forEach(function (d) {
        var seg = document.createElement('div'); seg.className = 'wb-field wb-field-seg';
        var cap = document.createElement('label'); cap.textContent = d[1]; seg.appendChild(cap);
        var inner = document.createElement('div'); inner.className = 'wb-seg';
        var cur = get(ctx, 'props.perView.' + d[0]) || 1;
        [1, 2, 3, 4].forEach(function (n) {
            var b = document.createElement('button'); b.type = 'button'; b.className = 'wb-seg-btn';
            b.textContent = String(n);
            if (cur === n) b.classList.add('is-active');
            b.addEventListener('click', function () {
                commit(ctx, 'props.perView.' + d[0], n);
                inner.querySelectorAll('.wb-seg-btn').forEach(function (x) { x.classList.toggle('is-active', x === b); });
            });
            inner.appendChild(b);
        });
        seg.appendChild(inner); ctx.panel.appendChild(seg);
    });
    // 自动播放/箭头/圆点/间距已由 schema 驱动渲染（ct tag），此处只处理每屏显示数。
    // 屏列表不在这里：它在 renderInspectorExtras 里前置到内容分组最前，见 findSliderHost。
}

/** 组件类型 → 组件库显示名（面板行标题用；目录由应用注入，工具不内置清单）。 */
function labelOfType(type: string): string {
    var item = paletteItems.find(function (it) { return it.type === type; });
    return item ? item.label : '';
}

/**
 * findSliderHost 找到当前节点所属的轮播（含自己是的情况）。
 *
 * 面板在选中轮播本身时要显示屏列表；选中某一屏里的标题/图片时**同样**要显示 ——
 * 9 屏的轮播里作者点进第 6 屏，如果这时屏列表消失，他就再也回不到别的屏。
 */
function findSliderHost(ctx: ControlContext): ComponentNode | null {
    var node: ComponentNode | null = ctx.node;
    // 文档树深度有限，guard 只为防御 findParent 在脏数据上成环。
    for (var guard = 0; node && guard < 64; guard++) {
        if (node.type === 'core.slider') return node;
        node = ctx.self.findParent(node.id);
    }
    return null;
}

/**
 * slideListPanel 轮播屏列表。
 *
 * 屏就是 host.children —— slider.html 用 `range .Children` 一屏一 child，
 * 所以这里不加「屏数组」字段，增删复制全部落在画布既有的节点路径上：
 * 选中走 self.select、复制走 deepCopyStripMeta + prepareInsertedNodes、
 * 删除走 removeById、新增走 buildInsertNode。
 *
 * group 是内容分组（details）：列表插到 summary 之后、所有 schema 字段之前 ——
 * 作者打开轮播第一件事是选屏，不是调「自动播放间隔」。
 */
function slideListPanel(ctx: ControlContext, group: Element, host: ComponentNode): void {
    var slides = host.children || [];
    var currentRow = slideRowIndexOf(slides, ctx.self.selectedId);
    var wrap = document.createElement('div');
    wrap.className = 'wb-field wb-slide-list';

    var head = document.createElement('div'); head.className = 'wb-slide-list-head';
    var title = document.createElement('span'); title.className = 'wb-slide-list-title'; title.textContent = wbText('wbIns085', '轮播屏');
    var count = document.createElement('span'); count.className = 'wb-slide-list-count'; count.textContent = wbFormat(wbText('wbIns086', '{count} 屏'), { count: slides.length });
    var add = document.createElement('button'); add.type = 'button';
    add.className = 'wb-btn wb-btn-secondary wb-btn-sm wb-slide-list-add';
    add.textContent = wbText('wbIns087', '＋ 加一屏');
    head.append(title, count, add);

    var list = document.createElement('div'); list.className = 'wb-slide-list-items';
    slideRowsOf(slides, labelOfType).forEach(function (row: SlideRow) {
        // 行整块是一个可点区域（选中），复制/删除挂在行尾。
        // 当前屏标记：选中节点落在这一屏里就点亮 —— 作者永远知道自己在第几屏。
        var isCurrent = row.index === currentRow;
        var item = document.createElement('div'); item.className = 'wb-slide-list-item' + (isCurrent ? ' is-current' : '');
        var pick = document.createElement('button'); pick.type = 'button';
        pick.className = 'wb-btn wb-btn-sm wb-btn-ghost wb-slide-list-pick' + (row.empty ? ' is-empty' : '') + (isCurrent ? ' is-current' : '');
        pick.setAttribute('aria-current', isCurrent ? 'true' : 'false');
        pick.title = row.empty
            ? wbFormat(wbText('wbIns088', '第 {index} 屏是空的：选中后往里加组件'), { index: row.index })
            : wbFormat(wbText('wbIns089', '在画布选中第 {index} 屏'), { index: row.index });
        var no = document.createElement('span'); no.className = 'wb-slide-list-no'; no.textContent = String(row.index);
        var nm = document.createElement('span'); nm.className = 'wb-slide-list-name'; nm.textContent = row.label;
        pick.append(no, nm);
        // 一屏里不止一个组件时给出「+N」：行标题只是第一个组件的名字，否则会误导成「这屏就一个」。
        if (row.count > 1) {
            var more = document.createElement('span'); more.className = 'wb-slide-list-more';
            more.textContent = '+' + (row.count - 1);
            more.title = wbFormat(wbText('wbIns090', '这一屏还有 {count} 个组件'), { count: row.count - 1 });
            pick.appendChild(more);
        }
        pick.addEventListener('click', function () { if (row.targetId) { ctx.self.select(row.targetId); } });

        var acts = document.createElement('div'); acts.className = 'wb-slide-list-acts';
        var dup = document.createElement('button'); dup.type = 'button';
        dup.className = 'wb-icon-btn wb-slide-list-act'; dup.textContent = '⧉';
        dup.title = wbFormat(wbText('wbIns091', '复制第 {index} 屏'), { index: row.index });
        dup.setAttribute('aria-label', wbFormat(wbText('wbIns091', '复制第 {index} 屏'), { index: row.index }));
        dup.addEventListener('click', function () {
            var live = liveSlide(ctx, host.id, row.index);
            if (live) { duplicateSlide(ctx, host, live); }
        });
        var del = document.createElement('button'); del.type = 'button';
        del.className = 'wb-icon-btn wb-slide-list-act'; del.textContent = '✕';
        del.title = wbFormat(wbText('wbIns092', '删除第 {index} 屏'), { index: row.index });
        del.setAttribute('aria-label', wbFormat(wbText('wbIns092', '删除第 {index} 屏'), { index: row.index }));
        del.addEventListener('click', function () {
            var live = liveSlide(ctx, host.id, row.index);
            if (live) { removeSlide(ctx, host, live); }
        });
        acts.append(dup, del);
        item.append(pick, acts);
        list.appendChild(item);
    });
    if (!slides.length) {
        var blank = document.createElement('p'); blank.className = 'wb-slide-list-blank';
        blank.textContent = wbText('wbIns093', '还没有屏：点「＋ 加一屏」开始，或从组件库拖一个组件进轮播。');
        list.appendChild(blank);
    }
    wrap.append(head, list);
    // 前置到内容分组最前：紧跟分组标题，排在任何 schema 驱动字段之前。
    var summary = group.querySelector(':scope > summary');
    group.insertBefore(wrap, summary ? summary.nextSibling : group.firstChild);
    add.addEventListener('click', function () { addSlide(ctx, host); });
}

/** liveSlide 按序号取当前屏的节点：面板闭包可能持有重建前的 children，按序号重取最新引用。 */
function liveSlide(ctx: ControlContext, hostId: string, rowIndex: number): ComponentNode | null {
    var parent = ctx.self.findNode(hostId);
    var slides = (parent && parent.children) || [];
    return slides[rowIndex - 1] || null;
}

/** afterSlidesChanged 结构变更后的统一收尾：标脏、备份、重渲染树/画布/面板。 */
function afterSlidesChanged(ctx: ControlContext, notice: string): void {
    var self = ctx.self;
    self.saveState = 'dirty';
    self.backupDoc();
    self.renderTree();
    self.refreshCanvas();
    self.syncInspector();
    self.renderUI();
    if (notice) { self.setNotice(notice); }
}

/** addSlide 在末尾新增一屏：一个空容器，选好后往里拖组件即可。 */
function addSlide(ctx: ControlContext, host: ComponentNode): void {
    var self = ctx.self;
    var item = paletteItems.find(function (it) { return it.type === 'core.container'; });
    if (!item) { return; }
    var node = buildInsertNode(item, self.makeIdAllocator());
    if (!node) { return; }
    self.snapshot();
    var parent = self.findNode(host.id) || host;
    parent.children = parent.children || [];
    var at = parent.children.length;
    if (!node.name) node.name = wbFormat(wbText('wbSlideName', '第 {num} 屏'), { num: at + 1 });
    parent.children.push(node);
    // 不需要 syncAlignFromChildren：那是给 tabs/accordion 这类「children ↔ props 数组
    // 双写」的结构型组件用的（alignKeyOf(slider) 为空，调用本来就是空操作）。
    // 选中新屏本身：面板不跳走（屏列表对 slider 的任意子孙都显示），
    // 配合桥接的 revealSelected 还能把这屏滚进视口 —— 加完就能直接往里拖。
    self.selectedId = node.id;
    afterSlidesChanged(ctx, wbFormat(wbText('wbIns094', '已新增第 {index} 屏：点这一行进入后往里拖组件'), { index: at + 1 }));
}

/** duplicateSlide 复制一屏，插在原屏之后（与画布右键「复制」同一套深拷贝 + 重写 id）。 */
function duplicateSlide(ctx: ControlContext, host: ComponentNode, slide: ComponentNode): void {
    var self = ctx.self;
    var parent = self.findParent(slide.id);
    var siblings = parent ? (parent.children || []) : self.doc.root;
    var index = siblings.indexOf(slide);
    if (index < 0) { return; }
    self.snapshot();
    var copy = self.deepCopyStripMeta(slide);
    self.prepareInsertedNodes([copy]);
    siblings.splice(duplicateInsertIndex(index), 0, copy);
    afterSlidesChanged(ctx, wbFormat(wbText('wbIns095', '已复制第 {index} 屏'), { index: index + 1 }));
}

/** removeSlide 删除一屏；删到 0 屏是合法形状（轮播自己走空态）。 */
function removeSlide(ctx: ControlContext, host: ComponentNode, slide: ComponentNode): void {
    var self = ctx.self;
    var parent = self.findParent(slide.id);
    var siblings = parent ? (parent.children || []) : self.doc.root;
    var index = siblings.indexOf(slide);
    if (index < 0) { return; }
    self.snapshot();
    // 选中在被删的这一屏里 → 回退到轮播本身，否则面板会挂在一个已不存在的节点上。
    var selectedInside = !!self.selectedId && self.containsNode(slide, self.selectedId);
    self.removeById(slide.id);
    if (selectedInside || self.selectedId === slide.id) { self.selectedId = host.id; }
    afterSlidesChanged(ctx, wbFormat(wbText('wbIns096', '已删除第 {index} 屏'), { index: index + 1 }));
}

function entranceOptions(): [string, string][] {
    return Object.entries({
        'fade-in': wbText('wbIns097', '淡入'),
        'fade-in-up': wbText('wbIns098', '淡入·上'),
        'fade-in-down': wbText('wbIns099', '淡入·下'),
        'fade-in-left': wbText('wbIns100', '淡入·右移'),
        'fade-in-right': wbText('wbIns101', '淡入·左移'),
        'zoom-in': wbText('wbIns102', '缩放进入'),
        'zoom-in-out': wbText('wbIns103', '缩放退出'),
        'slide-in-up': wbText('wbIns104', '上滑'),
        'slide-in-down': wbText('wbIns105', '下滑'),
        'slide-in-left': wbText('wbIns106', '右滑'),
        'slide-in-right': wbText('wbIns107', '左滑'),
        'flip-in-x': wbText('wbIns108', '翻转 X'),
        'flip-in-y': wbText('wbIns109', '翻转 Y'),
        'blur-in': wbText('wbIns110', '模糊入场'),
        'bounce-in': wbText('wbIns111', '弹跳入场'),
        'rotate-in': wbText('wbIns112', '旋转入场'),
        'mask-in': wbText('wbIns113', '遮罩揭示'),
        'pop-in': wbText('wbIns114', '弹性弹入'),
        'anticipate-in': wbText('wbIns115', '预备动作'),
        'glitch-in': wbText('wbIns116', '故障干扰'),
        'back-in-up': wbText('moBackUp', '回拉 · 向上'),
        'back-in-down': wbText('moBackDown', '回拉 · 向下'),
        'back-in-left': wbText('moBackLeft', '回拉 · 向左'),
        'back-in-right': wbText('moBackRight', '回拉 · 向右'),
        'bounce-in-up': wbText('moBounceUp', '弹跳 · 向上'),
        'bounce-in-down': wbText('moBounceDown', '弹跳 · 向下'),
        'bounce-in-left': wbText('moBounceLeft', '弹跳 · 向左'),
        'bounce-in-right': wbText('moBounceRight', '弹跳 · 向右'),
        'zoom-in-up': wbText('moZoomUp', '缩放 · 向上'),
        'zoom-in-down': wbText('moZoomDown', '缩放 · 向下'),
        'zoom-in-left': wbText('moZoomLeft', '缩放 · 向左'),
        'zoom-in-right': wbText('moZoomRight', '缩放 · 向右'),
        'fade-in-top-left': wbText('moFadeTL', '淡入 · 左上'),
        'fade-in-top-right': wbText('moFadeTR', '淡入 · 右上'),
        'fade-in-bottom-left': wbText('moFadeBL', '淡入 · 左下'),
        'fade-in-bottom-right': wbText('moFadeBR', '淡入 · 右下'),
        'rotate-in-down-left': wbText('moRotateDL', '旋转 · 左下'),
        'rotate-in-down-right': wbText('moRotateDR', '旋转 · 右下'),
        'rotate-in-up-left': wbText('moRotateUL', '旋转 · 左上'),
        'rotate-in-up-right': wbText('moRotateUR', '旋转 · 右上'),
        'light-speed-in-left': wbText('moSpeedLeft', '闪入 · 向左'),
        'light-speed-in-right': wbText('moSpeedRight', '闪入 · 向右'),
        'roll-in': wbText('moRollIn', '滚动入场'),
        'jack-in-the-box': wbText('moJackIn', '弹盒入场'),
    } satisfies Record<MotionChoices['entrance'], string>);
}

function themeSettingsObj(): Record<string, Record<string, unknown>> {
    var raw = meta && meta.themeSettings;
    if (!raw || typeof raw !== 'object' || Array.isArray(raw)) return {};
    return raw as Record<string, Record<string, unknown>>;
}

function entranceLabelOf(code: string): string {
    var options = entranceOptions();
    for (var i = 0; i < options.length; i++) {
        if (options[i][0] === code) return options[i][1];
    }
    return code || wbText('wbIns098', '淡入·上');
}

/**
 * hydrateThemeInheritOptions 把属性面板里抽象的「默认（继承主题）」「跟随主题主色」
 * 动态映射为当前主题真实生效的值（底层仍存空串，保留主题联动能力）。
 */
export function hydrateThemeInheritOptions(panel: Element | null): void {
    if (!panel) return;
    var ts = themeSettingsObj();
    var motion = ts.motion || {};
    var images = ts.images || {};
    var revealOn = !!motion.scrollRevealDefault;
    var lazyVal = String(images.lazyLoad || 'on') === 'off'
        ? wbText('wbIns117', '关闭懒加载') : wbText('wbIns118', '开启懒加载');
    var primary = themePrimary();
    var selects = panel.querySelectorAll('select');
    Array.prototype.forEach.call(selects, function (sel: HTMLSelectElement) {
        var opt = sel.querySelector<HTMLOptionElement>('option[value=""]');
        if (!opt) return;
        var text = (opt.textContent || '').trim();
        var path = sel.getAttribute('data-wb-path') || sel.getAttribute('name') || '';
        if (text.indexOf('默认（继承主题）') === 0 || /(^|\.)loading$/.test(path)) {
            opt.textContent = wbFormat(wbText('wbIns119', '跟随主题（当前：{value}）'), { value: lazyVal });
        } else if (text.indexOf('跟随主题主色') === 0 || /(^|\.)palette$/.test(path)) {
            opt.textContent = wbFormat(wbText('wbIns120', '跟随主题主色（当前：{value}）'), { value: primary });
        } else if (/(^|\.)reveal$/.test(path)) {
            opt.textContent = wbFormat(wbText('wbIns119', '跟随主题（当前：{value}）'), { value: revealOn ? wbText('wbIns121', '开启') : wbText('wbIns122', '关闭') });
        }
    });
}

// interactionPanel 动效分组（效果基本库，全组件：AdvancedProps.Interaction）。
// 用生成的动效值域约束选项。编译器新增、删除或更名时，未同步的选项会在类型检查时报错。
// 图片类悬浮项只在节点有图时生效（编译期 .img 选择器无匹配即无效果），列出供选用。
// 常用入场预览与完整下拉共用选项、提交路径和主题继承值。
function entrancePreviews(ctx: ControlContext, path: string): void {
    const strip = document.createElement('div');
    strip.className = 'wb-motion-choices';
    const active = get(ctx, path);
    const samples: Record<string, Keyframe> = {
        'fade-in': {opacity:0}, 'fade-in-up': {opacity:0,transform:'translateY(8px)'},
        'zoom-in': {transform:'scale(.35)'}, 'slide-in-left': {transform:'translateX(-16px)'},
        'flip-in-y': {transform:'perspective(40px) rotateY(90deg)'}, 'blur-in': {filter:'blur(5px)'}
    };
    for(const [key,label] of entranceOptions()){
        const first=samples[key];
        if(!first)continue;
        const button=document.createElement('button');
        button.type='button';
        button.className='wb-btn wb-btn-sm wb-btn-secondary';
        button.dataset.entrance=key;
        button.setAttribute('aria-pressed',String(key===active));
        const shape=document.createElement('span');
        shape.setAttribute('aria-hidden','true');
        button.append(shape,label);
        const preview=()=>{
            if (matchMedia('(prefers-reduced-motion: reduce)').matches) return;
            shape.getAnimations().forEach(animation=>animation.cancel());
            shape.animate([first,{opacity:1,transform:'none',filter:'none'}],{duration:530,easing:'ease-out'});
        };
        button.onpointerenter=preview;
        button.onfocus=preview;
        button.onclick=()=>commit(ctx,path,key,()=>ctx.self.syncInspector());
        strip.append(button);
    }
    const play=document.createElement('button');
    play.className='wb-btn wb-btn-sm wb-btn-secondary wb-play-motion';
    play.type='button';
    play.textContent=wbText('wbPropPlay','重播动画');
    play.onclick=()=>ctx.self.replayCanvasMotion();
    const row=ctx.panel.lastElementChild;
    if(row)row.append(strip,play);
}

export function interactionPanel(ctx: ControlContext): void {
    var IA = 'props.advanced.interaction';
    var ts = themeSettingsObj();
    var motion = ts.motion || {};
    var revealOn = !!motion.scrollRevealDefault;
    var defaultEnt = entranceLabelOf(String(motion.defaultEntrance || 'fade-in-up'));
    var entranceFollow = revealOn
        ? wbFormat(wbText('wbIns119', '跟随主题（当前：{value}）'), { value: defaultEnt })
        : wbFormat(wbText('wbIns119', '跟随主题（当前：{value}）'), { value: wbText('wbIns008', '无') });
    var revealFollow = wbFormat(wbText('wbIns119', '跟随主题（当前：{value}）'), {
        value: revealOn ? wbText('wbIns130', '滚动到视口时') : wbText('wbIns131', '加载即播')
    });
    field(ctx, wbText('wbIns123', '入场动画'), IA + '.entrance', 'select', ([['', entranceFollow]] as [string, string][]).concat(entranceOptions()), (_,value)=>{
        ctx.panel.querySelectorAll<HTMLButtonElement>('[data-entrance]').forEach(btn=>btn.setAttribute('aria-pressed',String(btn.dataset.entrance===value)));
    });
    entrancePreviews(ctx,IA + '.entrance');
    field(ctx, wbText('wbIns124', '时长'), IA + '.entranceDuration', 'select', [
        ['', wbText('wbIns125', '标准 0.6s')], ['fast', wbText('wbIns126', '快 0.3s')], ['slow', wbText('wbIns127', '慢 1s')]
    ]);
    field(ctx, wbText('moEasing', '入场缓动'), IA + '.entranceEasing', 'select', [['', wbText('moDefault', '默认（标准弹簧）')], ...Object.entries({
        'spring': wbText('moSpring', '标准弹簧'),
        'soft': wbText('moSoft', '柔和弹簧'),
        'bouncy': wbText('moBouncy', '强回弹'),
        'classic': wbText('moClassic', '经典缓动'),
        'circ-out': wbText('moCircOut', '圆形减速'),
        'circ-in-out': wbText('moCircInOut', '圆形加减速'),
        'back-out': wbText('moBackOut', '回弹减速'),
        'quint-in-out': wbText('moQuint', '五次方加减速'),
    } satisfies Record<MotionChoices['entranceEasing'], string>)]);
    field(ctx, wbText('wbIns128', '延迟(s)'), IA + '.entranceDelay', 'number');
    field(ctx, wbText('wbIns129', '滚动触发'), IA + '.scrollReveal', 'select', [
        ['', revealFollow], ['reveal', wbText('wbIns130', '滚动到视口时')]
    ]);
    // 滚动叙事：随滚动进度连续的形态变化，与上面「进入视口才播放」的触发是两件事。
    field(ctx, wbText('wbIns132', '滚动叙事'), IA + '.scrollStory', 'select', [['', wbText('wbIns008', '无')], ...Object.entries({
        'zoom': wbText('wbIns133', '随滚动缩放'),
        'rise': wbText('wbIns134', '随滚动上浮'),
        'fade': wbText('wbIns135', '随滚动淡入'),
        'parallax': wbText('wbIns136', '随滚动视差'),
        'curtain': wbText('wbIns137', '随滚动扫开'),
        'stage': wbText('wbScrollStage', '分层滚动舞台'),
    } satisfies Record<MotionChoices['scrollStory'], string>)]);
    field(ctx, wbText('wbIns138', '悬浮效果'), IA + '.hoverEffect', 'select', [['', wbText('wbIns008', '无')], ...Object.entries({
        'lift': wbText('wbIns139', '上浮'),
        'scale': wbText('wbIns140', '放大'),
        'glow': wbText('wbIns141', '发光'),
        'shadow': wbText('wbIns142', '阴影加深'),
        'underline': wbText('wbIns143', '下划线生长'),
        'shine': wbText('wbIns144', '扫光'),
        'wipe-up': wbText('wbIns145', '向上擦除填充'),
        'sink': wbText('wbIns146', '下沉'),
        'grow': wbText('wbIns147', '放大加强'),
        'border-glow': wbText('wbIns148', '边框发光'),
        'text-glow': wbText('wbIns149', '文字发光'),
        'skew': wbText('wbIns150', '倾斜'),
        'img-zoom': wbText('wbIns151', '图片放大'),
        'img-zoom-out': wbText('wbIns152', '图片缩小回位'),
        'img-gray': wbText('wbIns153', '图片去灰'),
        'img-blur': wbText('wbIns154', '图片去模糊'),
        'img-bright': wbText('wbIns155', '图片提亮'),
        'img-sepia': wbText('wbIns156', '图片去旧色'),
        'img-rotate': wbText('wbIns157', '图片轻旋'),
        'img-flip': wbText('wbIns158', '图片翻转'),
        'img-hue': wbText('wbIns159', '图片色相流动'),
        'tilt': wbText('wbIns160', '3D 倾斜'),
        'hard-lift': wbText('wbHoverHardLift', '硬影抬升'),
        'straighten': wbText('wbHoverReset', '悬停回正'),
        'card-light': wbText('wbCardLight', '卡片光影'),
        'card-glow': wbText('wbCardGlow', '卡片光影与图片放大'),
    } satisfies Record<MotionChoices['hoverEffect'], string>)], () => ctx.self.syncInspector());
    const hoverFx = String(get(ctx, IA + '.hoverEffect') || '');
    if (hoverFx === 'hard-lift' || hoverFx === 'card-light' || hoverFx === 'card-glow') {
        colorControl(ctx, wbText('wbHoverTint', '悬浮光影颜色'), IA + '.hoverTint', { key: 'advanced.interaction.hoverTint', kind: 'color' });
    }
    field(ctx, wbText('moPointer', '指针互动'), IA + '.pointerEffect', 'select', [['', wbText('wbIns008', '无')], ...Object.entries({
        'magnet': wbText('moMagnet', '磁吸'),
        'tilt': wbText('moTilt', '跟随倾斜'),
        'light': wbText('moLight', '跟随光影'),
        'tilt-light': wbText('moTiltLight', '跟随倾斜与光影'),
    } satisfies Record<MotionChoices['pointerEffect'], string>)]);
    field(ctx, wbText('wbIns161', '循环动画'), IA + '.loopEffect', 'select', [['', wbText('wbIns008', '无')], ...Object.entries({
        'pulse': wbText('wbIns162', '脉冲'),
        'float': wbText('wbIns163', '漂浮'),
        'drift': wbText('wbIns164', '漂移'),
        'shake': wbText('wbIns165', '抖动'),
        'jello': wbText('wbIns166', '果冻晃'),
        'heartbeat': wbText('wbIns167', '心跳'),
        'blob': wbText('wbIns168', '形变'),
        'flash': wbText('wbIns169', '闪烁'),
        'rubber-band': wbText('wbIns170', '橡皮筋'),
        'swing': wbText('wbIns171', '摆动'),
        'tada': wbText('wbIns172', '庆祝摆'),
        'wobble': wbText('wbIns173', '摇摆'),
        'head-shake': wbText('wbIns174', '摇头'),
        'bounce': wbText('wbIns175', '弹跳'),
        'glow': wbText('wbIns176', '呼吸发光'),
        'spin': wbText('wbIns177', '旋转'),
        'neon': wbText('wbIns178', '霓虹闪烁'),
        'squash': wbText('wbIns179', '挤压回弹'),
    } satisfies Record<MotionChoices['loopEffect'], string>)]);
    field(ctx, wbText('wbIns180', '按压反馈'), IA + '.activeEffect', 'select', [['', wbText('wbIns008', '无')], ...Object.entries({
        'press': wbText('wbIns181', '按下缩小'),
        'sink': wbText('wbIns182', '按下下沉'),
        'pop': wbText('wbIns183', '按下放大'),
        'glow': wbText('wbIns184', '按下发光'),
        'ring': wbText('wbIns185', '按下光环'),
    } satisfies Record<MotionChoices['activeEffect'], string>)]);
    checkbox(ctx, wbText('wbIns186', '滚动吸顶（Sticky）'), IA + '.sticky', function () { ctx.self.syncInspector(); });
    if (get(ctx, IA + '.sticky')) {
        field(ctx, wbText('wbIns187', '吸顶偏移'), IA + '.stickyTop', 'input', null, null, { placeholder: wbText('wbIns188', '如 96px（需大于吸顶页眉高度）') });
    }
    if (ctx.node.type === 'core.container') {
        field(ctx, wbText('wbIns189', '光标提示词'), IA + '.cursorText', 'input', null, null, { maxLen: 20, placeholder: wbText('wbIns190', '如 Play / View / Drag') });
    }
    renderStickyGuard(ctx);
    motionTimeline(ctx);
}

// ---- 增强字段填充：服务端 slot → 既有控件函数（复用旧面板实现，零重写）----
// 说明：这些函数曾被误删（与旧渲染主流程同段），缺失时 slot 不填充、
// 手写面板不出现，且异常被 fetch 的 catch 吞成「面板加载失败」。
export function fillInspectorSlots(ctx: ControlContext): void {
    removePresetControls(ctx);
    hydrateThemeInheritOptions(ctx.panel);
    var slots = ctx.panel.querySelectorAll('[data-wb-slot]');
    if (!slots.length) return;
    var list = componentSchemas[ctx.node.type] || [];
    var byKey: Record<string, ControlSchema> = {};
    list.forEach(function (c) { byKey[c.key] = c; });
    Array.prototype.forEach.call(slots, function (slot: Element) {
        // 取原始属性后转成字符串：与原实现的属性键强制转换语义一致（null → "null"）。
        var key = String(slot.getAttribute('data-wb-slot'));
        var ctl = byKey[key];
        if (!ctl) return;
        var label = ctl.label || controlLabel(key);
        var path = 'props.' + key;
        var prev = ctx.panel;
        ctx.panel = slot;   // 控件函数统一 appendChild 到 panel，这里临时指向 slot
        try {
            if (/(^|\.)radius\.desktop\.topLeft$/.test(key)) {
                cornersControl(ctx, label, ctl, 'props.' + key.replace(/desktop\.topLeft$/, ''),
                    [['topLeft', wbText('wbIns191', '左上')], ['topRight', wbText('wbIns192', '右上')], ['bottomRight', wbText('wbIns193', '右下')], ['bottomLeft', wbText('wbIns194', '左下')]]);
            } else if (ctl.kind === 'color') {
                // 继承色由画布异步返回，此时共享 ctx.panel 已切回面板。
                colorControl({...ctx, panel:slot}, label, path, ctl);
            } else if (ctl.kind === 'spacing' || ctl.kind === 'margin') {
                spacingControl(ctx, label, path, ctl);
            } else if (ctl.kind === 'boxspacing') {
                boxSpacingControl(ctx, label, path, ctl);
            } else if (ctl.kind === 'rselect') {
                const pairs = (ctl.options || []).map(o => [o.value, o.label || o.value] as [string,string]);
                if (/\.(align|direction|orientation|justify|wrap)$/.test(path)) responsiveSegmentField(ctx, label, path, pairs);
                else responsiveSelectField(ctx, label, path, pairs);
            } else if (ctl.kind === 'rtext') {
                rtextControl(ctx, label, path, ctl);
            } else if (ctl.kind === 'ralign') {
                ralignControl(ctx, label, path);
            } else if (ctl.kind === 'rsize') {
                responsiveSizeControl(ctx, label, path, ctl);
            } else if (ctl.kind === 'workflow') {
                workflowPanel(ctx);
            } else if (ctl.kind === 'articlepicker' || ctl.kind === 'productpicker') {
                listPickerControl({...ctx, panel:slot}, ctl.kind, path);
            } else if (ctl.kind === 'richtext') {
                // 富文本字段：服务端只输出 data-wb-slot 占位（slot 名 = 字段 key），
                // 这里用既有 Trix 控件就地填充；core.text 的 plaintext 模式回退多行输入。
                if (isPlainTextMode(ctx)) { field(ctx, label, path, 'textarea'); }
                else { richTextField(ctx, label, path); }
            } else if (ctl.kind === 'media') {
                mediaControl(ctx, label, path, ctl);
            } else if (ctl.kind === 'mediaList') {
                mediaListControl(ctx, label, path, ctl);
            } else if (ctl.kind === 'dimension') {
                dimensionControl(ctx, label, path, ctl);
            } else if (ctl.kind === 'collectionfield') {
                // 集合字段下拉：选项来自后端字段白名单（同一个控件函数，两条渲染路径共用）。
                sourceFieldControl(ctx, label, path, true);
            } else if (ctl.kind === 'kv') {
                var kvWrap = document.createElement('div'); kvWrap.className = 'wb-field';
                var kvLabel = document.createElement('label'); kvLabel.textContent = label;
                kvWrap.appendChild(kvLabel);
                ctx.panel.appendChild(kvWrap);
            } else if (ctl.kind === 'bindingfield') {
                sourceFieldControl(ctx, label, path, false);
            } else if (ctl.kind === 'icon') {
                // 图标名：弹层选择器（搜索 + 分类 + 分页），复用列表项那套控件。
                // 可选清空 —— 按钮没有图标是合法形态（退化为纯文字按钮）。
                var cur = get(ctx, path) == null ? '' : String(get(ctx, path));
                var ipo = iconPopupPicker(ctx, label, cur, function (v) {
                    commit(ctx, path, v);
                    ipo.refresh(v);
                }, { allowEmpty: true });
                var wrap = document.createElement('div'); wrap.className = 'wb-field';
                var cap = document.createElement('label'); cap.textContent = label; wrap.appendChild(cap);
                var box = document.createElement('div'); box.className = 'wb-icon-pop-wrap';
                box.appendChild(ipo.btn); box.appendChild(ipo.pop);
                wrap.appendChild(box);
                ctx.panel.appendChild(wrap);
            } else {
                field(ctx, label, path, 'input');
            }
        } finally {
            ctx.panel = prev;
        }
    });
    attachAspectLockIfPresent(ctx);
}

function attachAspectLockIfPresent(ctx: ControlContext): void {
    var wSlot = ctx.panel.querySelector<HTMLElement>('[data-wb-slot="advanced.width"]');
    var hSlot = ctx.panel.querySelector<HTMLElement>('[data-wb-slot="advanced.height"]');
    if (!wSlot || !hSlot || hSlot.dataset.aspectWired === '1') return;

    const wInput = wSlot.querySelector<HTMLInputElement>('.wb-size-value, input[type="number"]');
    const hInput = hSlot.querySelector<HTMLInputElement>('.wb-size-value, input[type="number"]');
    if (!wInput || !hInput) return;

    var head = hSlot.querySelector<HTMLElement>('.wb-field-head') || hSlot.querySelector<HTMLElement>('label');
    if (!head) return;
    hSlot.dataset.aspectWired = '1';

    const btn = document.createElement('button');
    btn.type = 'button';
    btn.className = 'wb-icon-btn wb-editor-aspect-btn';
    btn.setAttribute('aria-pressed', 'false');
    btn.title = wbText('wbCtlAspectLock', '锁定宽高比');
    btn.innerHTML = '<svg viewBox="0 0 20 20" fill="none" stroke="currentColor" stroke-width="1.8" aria-hidden="true"><path stroke-linecap="round" stroke-linejoin="round" d="M8.5 11.5l3-3M7 13a3 3 0 0 1 0-4.2l1.8-1.8a3 3 0 0 1 4.2 4.2l-.7.7M13 7a3 3 0 0 1 0 4.2l-1.8 1.8a3 3 0 0 1-4.2-4.2l.7-.7"/></svg>';
    head.appendChild(btn);

    var locked = false;
    var ratio = 16 / 9;
    var syncing = false;

    function posNum(el: HTMLInputElement): number | null {
        var n = parseFloat(el.value.trim());
        return Number.isFinite(n) && n > 0 ? n : null;
    }

    function fmtLike(val: number, peer: HTMLInputElement): string {
        if (peer.value.indexOf('.') >= 0) return String(Number(val.toFixed(1)));
        return String(Math.max(1, Math.round(val)));
    }

    btn.addEventListener('click', function () {
        locked = !locked;
        btn.classList.toggle('is-locked', locked);
        btn.setAttribute('aria-pressed', locked ? 'true' : 'false');
        if (locked) {
            var w = posNum(wInput);
            var h = posNum(hInput);
            if (w && h) ratio = w / h;
        }
    });

    function syncPeer(source: HTMLInputElement, target: HTMLInputElement, targetSlot: HTMLElement, mul: number): void {
        if (!locked || syncing) return;
        var v = posNum(source);
        if (!v) return;
        syncing = true;
        var next = fmtLike(v * mul, target);
        target.value = next;
        var range = targetSlot.querySelector<HTMLInputElement>('input[type="range"]');
        if (range) range.value = next;
        target.dispatchEvent(new Event('change', { bubbles: true }));
        syncing = false;
    }

    wInput.addEventListener('change', function () { syncPeer(wInput, hInput, hSlot as HTMLElement, 1 / ratio); });
    hInput.addEventListener('change', function () { syncPeer(hInput, wInput, wSlot as HTMLElement, ratio); });
}

// ---- 组件手写面板（repeater 等）+ 操作按钮：服务端片段不含这部分 ----
// 这些面板必须落在对应折叠分组内（服务端按 section 渲染 <details>）。
export function sectionFor(ctx: ControlContext, key: string, title: string): HTMLDetailsElement {
    // 服务端按 section 渲染 <details data-wb-section>；这里按成员契约收窄（运行期不变）。
    var selector = '[data-wb-section="' + key + '"]';
    // querySelector 只查后代：调用方常常已经把 ctx.panel 切到该分组本身
    // （into(ctx, sectionFor(...), fn) 的写法），不比对自身就会再建一个同名分组，
    // 用户看到的就是「内容 1」与「内容」并存、新字段落进折叠的空壳里。
    if (ctx.panel.matches && ctx.panel.matches(selector)) {
        return ctx.panel as HTMLDetailsElement;
    }
    var el = ctx.panel.querySelector<HTMLDetailsElement>(selector);
    if (el) return el;
    var d = document.createElement('details');
    d.className = 'wb-inspector-group';
    d.dataset.wbSection = key;
    var s = document.createElement('summary');
    s.className = 'wb-inspector-section';
    s.textContent = title;
    d.appendChild(s);
    // 兜底同样不能嵌套：ctx.panel 若已是别的分组，新分组挂到它的宿主面板上。
    var host: Element = ctx.panel;
    var ownSection = host.closest ? host.closest('[data-wb-section]') : null;
    if (ownSection && ownSection.parentElement) host = ownSection.parentElement;
    host.appendChild(d);
    return d;
}

export function into(ctx: ControlContext, target: Element, fn: (ctx: ControlContext) => void): void {
    var prev = ctx.panel;
    ctx.panel = target;
    try { fn(ctx); } finally { ctx.panel = prev; }
}

/**
 * pruneInspectorSections 剪掉空分组：除 summary 外没有子元素的分组直接移除。
 * 内容页签会无条件建一个「内容」分组，无对应控件时它就是个空壳。
 */
export function pruneInspectorSections(panel: Element): void {
    panel.querySelectorAll('[data-wb-section]').forEach(function (section) {
        var hasContent = false;
        Array.prototype.forEach.call(section.children, function (child: Element) {
            if (child.tagName !== 'SUMMARY') hasContent = true;
        });
        if (!hasContent) section.remove();
    });
}

/**
 * flattenSoleSection 只有一个分组时取消折叠：加 is-static、强制展开、summary 不可聚焦。
 * 标题保留 —— 作者仍需要知道这组是什么，只是没有第二个分组可折叠对比。
 */
export function flattenSoleSection(panel: Element): void {
    var sections = panel.querySelectorAll<HTMLDetailsElement>('[data-wb-section]');
    // morph 会保留旧节点：先复位上一轮加的静态标记，再按本轮分组数重新判断。
    sections.forEach(function (section) {
        section.classList.remove('is-static');
        var head = section.querySelector('summary');
        if (head) head.removeAttribute('tabindex');
    });
    if (sections.length !== 1) return;
    var sole = sections[0];
    sole.classList.add('is-static');
    sole.open = true;
    var summary = sole.querySelector('summary');
    if (summary) summary.tabIndex = -1;
}

/**
 * hoistContentPanels 把「内容数据」面板提到 schema 字段之前。
 *
 * 服务端按 ct tag 先渲染一屏控件（一次切换几张 / 自动播放间隔 / 间距…），
 * 内容面板（图片列表、列表项、表格数据、菜单项）是渲染之后才 append 进来的 ——
 * 于是作者打开「内容」页签，看到的第一屏全是参数，真正要改的图集被挤到最下面。
 *
 * fieldMark 是字段区最后一个节点（into 之前的 lastElementChild）：它之后的顶层节点
 * 全是本轮新加的内容面板，按原顺序搬到 summary 之后、字段区之前。
 * 参数控件在调用方延后到本函数之后再渲染，因此不会被搬走。
 */
function hoistContentPanels(group: Element, fieldMark: Element | null): void {
    var summary = group.querySelector(':scope > summary');
    // 锚点：summary 之后第一个节点；没有 summary 时是分组第一个子节点。
    var anchor: Node | null = summary ? summary.nextSibling : group.firstChild;
    // 起点：字段区末尾之后。没有字段时分组开头就是内容面板，不需要搬。
    var node: Node | null = fieldMark ? fieldMark.nextSibling : null;
    var moves: Element[] = [];
    while (node) {
        var next = node.nextSibling;
        if (node.nodeType === 1) moves.push(node as Element);
        node = next;
    }
    moves.forEach(function (el) {
        if (el === anchor) return;
        group.insertBefore(el, anchor);
    });
}

export function renderInspectorExtras(ctx: ControlContext): void {
    renderCardTools(ctx);
    if (ctx.self.tab === 'style') {
        if (ctx.node.type === 'core.container') containerBackgroundPanel(ctx);
    } else if (ctx.self.tab === 'motion') {
        const motionGroup=sectionFor(ctx, 'motion', wbText('wbIns196', '动效与交互'));
        const perComponent=Array.from(motionGroup.children).filter(el=>el.tagName!=='SUMMARY');
        into(ctx, motionGroup, interactionPanel);
        for(const row of perComponent)motionGroup.append(row);
    } else if (ctx.self.tab === 'layout') {
        if (ctx.node.type === 'core.container') {
            var group = sectionFor(ctx, 'layout', wbText('wbIns197', '布局'));
            var fields = Array.from(group.children).filter(function (child) { return child.tagName !== 'SUMMARY'; });
            into(ctx, group, containerLayout);
            fields.forEach(function (child) { group.appendChild(child); });
        }
        if (isNodeSticky(ctx.node, ctx.self.device || 'desktop')) {
            into(ctx, sectionFor(ctx, 'layout', wbText('wbIns197', '布局')), renderStickyGuard);
        }
    } else if (ctx.self.tab === 'content') {
        var contentGroup = sectionFor(ctx, 'content', wbText('wbIns198', '内容'));
        var sliderHost = findSliderHost(ctx);
        // 参数控件不是「内容数据」，不能跟着内容面板一起上移：
        // 每屏显示数属行为参数，留在 schema 字段区。
        var perViewParams = ctx.node.type === 'core.slider';
        // 字段区末尾：into 之前分组里已有的节点全是服务端按 schema 渲染的控件。
        var fieldMark = contentGroup.lastElementChild;
        into(ctx, contentGroup, function () {
            if (ctx.node.type === 'core.list') listPanel(ctx);
            if (ctx.node.type === 'core.faq') faqPanel(ctx);
            if (ctx.node.type === 'core.table') tablePanel(ctx);
            if (ctx.node.type === 'core.form') formPanel(ctx);
            if (ctx.node.type === 'core.checkoutForm') checkoutFormPanel(ctx);
            if (ctx.node.type === 'core.social_buttons') socialPanel(ctx);
            if (ctx.node.type === 'core.nav') navPanel(ctx);
            if (ctx.node.type === 'core.treemenu') treemenuPanel(ctx);
            if (!listFromCollection(ctx.node)) bindRepeaterPanel(ctx);
            if (ctx.node.type === 'core.marquee') marqueePanel(ctx);
            // 宿主扩展面板（业务组件专属字段）由应用注入，工具不内置业务组件分支。
            var extras = getHostExtras() as { inspectorExtras?: (ctx: ControlContext) => void };
            if (extras.inspectorExtras) extras.inspectorExtras(ctx);
            if (ctx.node.type === 'core.gallery' || ctx.node.type === 'core.arcgallery') {
                heading(ctx, wbText('wbIns199', '图片列表'));
                galleryItemsPanel(ctx, 'props.items');
            }
            // 两个轮播的 Items 是数组、后端 parseControls 不展开切片，schema 里没有这个
            // 控件 —— 面板必须显式接一条通路，否则画布能看效果、面板里一条都改不了。
            if (ctx.node.type === 'core.imagecarousel') imagecarouselPanel(ctx);
            if (ctx.node.type === 'core.infoboxcarousel') infoboxcarouselPanel(ctx);
        });
        // 内容数据面板统一提到字段区之前，参数控件留在字段区。
        hoistContentPanels(contentGroup, fieldMark);
        into(ctx, contentGroup, function () {
            if (perViewParams) sliderPanel(ctx);
            if (ctx.node.type === 'core.spacer') {
                responsiveSizeControl(ctx, wbText('wbIns200', '留白高度'), 'props.advanced.height', { key: 'height', kind: 'rsize' });
            }
        });
        // 轮播屏列表压在所有内容面板之上（紧跟「元素名称」）：作者打开轮播或其中一屏，
        // 第一眼要看到的是屏导航，不是「自动播放间隔」。
        if (sliderHost) { slideListPanel(ctx, contentGroup, sliderHost); }
    }
    ctx.panel.querySelectorAll('[data-wb-section]').forEach(function (section, index) {
        if (index === 0 || ctx.self.tab === 'motion') (section as HTMLDetailsElement).open = true;
    });
    if (ctx.self.tab !== 'content') return;
    var nameWrap = document.createElement('div');
    nameWrap.className = 'wb-field';
    var nameLabel = document.createElement('label');
    nameLabel.textContent = wbText('wbIns201', '元素名称');
    var nameInput = document.createElement('input');
    nameInput.className = 'form-input form-input--sm';
    nameInput.value = ctx.node.name || '';
    nameInput.setAttribute('aria-label', wbText('wbIns201', '元素名称'));
    nameInput.addEventListener('change', function () { commit(ctx, 'name', nameInput.value); ctx.self.showEditPanel(); });
    nameWrap.append(nameLabel, nameInput);
    ctx.panel.prepend(nameWrap);
    var actions = document.createElement('div');
    actions.className = 'wb-inspector-actions';
    // 锁定后仍可从面板解锁；会改动这个节点的动作禁用，只读与解锁保持可点。
    var locked = !!ctx.node.locked;
    var actionPairs: Array<[string, () => void, boolean?]> = [
        [wbText('wbIns202', '创建副本'), ctx.self.duplicate.bind(ctx.self)],
        [wbText('wbIns203', '复制样式'), ctx.self.copyStyle.bind(ctx.self)],
        [wbText('wbIns204', '粘贴样式'), ctx.self.pasteStyle.bind(ctx.self)],
        // 隐藏也在编辑期生效，锁定后允许切换（与解锁同属「标记」而非「内容」）。
        [ctx.node.hidden ? wbText('wbIns205', '显示元素') : wbText('wbIns206', '隐藏元素'), function () { ctx.self.toggleHidden(ctx.node.id); ctx.self.syncInspector(); }],
        [locked ? wbText('wbIns207', '解锁元素') : wbText('wbIns208', '锁定元素'), function () { ctx.self.toggleLocked(ctx.node.id); ctx.self.syncInspector(); }],
        [wbText('wbIns209', '删除元素'), ctx.self.deleteSelected.bind(ctx.self), locked],
    ];
    actionPairs.forEach(function (pair) {
        var button = document.createElement('button');
        button.type = 'button';
        button.className = 'wb-btn wb-btn-secondary wb-btn-sm';
        button.textContent = pair[0];
        button.disabled = !!pair[2];
        if (pair[2]) button.title = wbText('wbIns210', '先解锁元素');
        button.addEventListener('click', pair[1]);
        actions.appendChild(button);
    });
    ctx.panel.appendChild(actions);
}
