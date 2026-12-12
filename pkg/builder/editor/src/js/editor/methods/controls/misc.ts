// editor/methods/controls/misc.js — schema 字段分发、手写面板编排与 slot 填充（从 methods/inspector.js 提取）。

import { componentSchemas, controlLabel, optionLabel, getHost, getHostExtras, paletteItems, buildInsertNode, meta, themePrimary } from '../../core.js';
import type { EditorHost } from '../../core.ts';
import { get, set, commit, heading, field, checkbox, segmentedField } from './base.js';
import type { ControlContext, AfterCommit } from './base.ts';
import type { ControlSchema } from '../../contracts.generated.d.ts';
import type { Device } from '../../instance.ts';
import { colorControl } from './color.js';
import { datetimeControl } from './datetime.js';
import { cornersControl } from './corners.js';
import { responsiveGradientField } from './gradient.js';
import { dimensionControl, marginControl, spacingControl, boxSpacingControl, rtextControl, ralignControl } from './spacing.js';
import {
    responsiveSizeControl, responsiveNumberField, responsiveSegmentField,
    responsiveSelectField, responsiveMediaField, responsiveMediaListField,
    readResponsive, readResponsiveList, writeResponsive, currentDevice,
} from './responsive.js';
import { DEFAULT_GRADIENT } from './gradient.js';
import { mediaControl, mediaListControl, galleryItemsPanel } from './media.js';
import { imagecarouselPanel } from './imagecarousel.js';
import { infoboxcarouselPanel } from './infoboxcarousel.js';
import { workflowPanel } from './workflow.js';
import { articlePickerControl } from './articlepicker.js';
import { richTextField, typographyPanel, iconPopupPicker } from './text.js';
import { isNodeSticky, renderStickyGuard } from './sticky-guard.js';
import { listPanel, socialPanel, bindRepeaterPanel, marqueePanel, navPanel, faqPanel, treemenuPanel } from './repeater.js';
import { tablePanel, formPanel, checkoutFormPanel } from './structured.js';
import { slideRowsOf, slideRowIndexOf, duplicateInsertIndex } from '../../slide-list.js';
import type { SlideRow } from '../../slide-list.ts';
import type { ComponentNode } from '../../contracts.ts';

/** 集合目录条目（/api/content/collections 返回的 data.collections 元素）。 */
interface CollectionSchema {
    Source?: string;
    Label?: string;
    Fields?: string[];
}

// schema 控件 → 表单字段（key 即 props 顶层键，与后端 JSON 序列化一致）。
export function schemaField(ctx: ControlContext, ctl: ControlSchema): void {
    // hidden 控件不渲染（如 image 的外部地址字段，由媒体控件内嵌输入承担）。
    if (ctl.hidden) return;
    // 背景自定义定位 / 自定义尺寸仅在选了 custom 时出现。
    if (ctl.key === 'visual.bgPositionXY' && get(ctx, 'props.visual.bgPosition') !== 'custom') return;
    if (ctl.key === 'visual.bgSizeValue' && get(ctx, 'props.visual.bgSize') !== 'custom') return;
    if (ctl.key.startsWith('drawer.') && ctl.key !== 'drawer.enabled' && !get(ctx, 'props.drawer.enabled')) return;
    // 四角圆角：首个角一并渲染四角，其余跳过（联动锁 + 单位 + 三端切换）。
    // 两种命名：组件级 radiusTL/TR/BR/BL（单端）与通用层 advanced.radius.<device>.<corner>（三端）。
    if (/(^|\.)radiusTL$/.test(ctl.key)) {
        cornersControl(ctx, ctl.label || '圆角', ctl, 'props.' + ctl.key.replace(/TL$/, ''),
            [['TL', '左上'], ['TR', '右上'], ['BR', '右下'], ['BL', '左下']]);
        return;
    }
    if (/(^|\.)radius\.desktop\.topLeft$/.test(ctl.key)) {
        cornersControl(ctx, ctl.label || '圆角', ctl, 'props.' + ctl.key.replace(/desktop\.topLeft$/, ''),
            [['topLeft', '左上'], ['topRight', '右上'], ['bottomRight', '右下'], ['bottomLeft', '左下']], true);
        return;
    }
    // 其余角与平板/手机分组都由上面的合并控件按当前设备读写，不再单独成行。
    if (/(^|\.)radius\.(desktop\.(topRight|bottomRight|bottomLeft)|tablet\.|mobile\.)/.test(ctl.key)) return;
    // 形状分隔线的位置/颜色只在选了分隔线时出现（与后端 inspectorFieldVisible 同一判据）。
    if ((ctl.key === 'styleEx.shapeDividerPosition' || ctl.key === 'styleEx.shapeColor') &&
        !(get(ctx, 'props.styleEx.shapeDivider') as string)) return;
    // 按钮/容器自带外观字段（含主题变量回退），跳过通用层的重复外观项。
    if ((ctx.node.type === 'core.button' || ctx.node.type === 'core.container') &&
        /^advanced\.(border\.|radius\.|shadow$)/.test(ctl.key)) return;
    // 显示名优先用 ct tag 声明的中文标签，其次字段名映射表。
    var label = ctl.label || controlLabel(ctl.key);
    var path = 'props.' + ctl.key;
    // 时间点字段（ct:"datetime"）：原生日期时间选择器，存储值仍是 "YYYY-MM-DD HH:MM:SS"。
    if (ctl.kind === 'datetime') { datetimeControl(ctx, label, path, ctl); return; }
    // 富文本字段（ct:"richtext"）：Trix 编辑器。
    // core.text 的「纯文本」模式是唯一例外（mode=plaintext 时回退多行输入）。
    if (ctl.kind === 'richtext') {
        if (isPlainTextMode(ctx)) { field(ctx, label, path, 'textarea'); return; }
        richTextField(ctx, label, path);
        return;
    }
    // 显式控件类型（ct tag 声明）：媒体/颜色/数值单位/四向边距。
    if (ctl.kind === 'media') { mediaControl(ctx, label, path, ctl); return; }
    if (ctl.kind === 'color') { colorControl(ctx, label, path, ctl); return; }
    if (ctl.kind === 'dimension') { dimensionControl(ctx, label, path, ctl); return; }
    if (ctl.kind === 'margin') { marginControl(ctx, label, path, ctl); return; }
    if (ctl.kind === 'spacing') { spacingControl(ctx, label, path, ctl); return; }
    if (ctl.kind === 'boxspacing') { boxSpacingControl(ctx, label, path, ctl); return; }
    if (ctl.kind === 'rselect') { responsiveSelectField(ctx, label, path, (ctl.options || []).map(o => [o.value, o.label || o.value] as [string,string])); return; }
    if (ctl.kind === 'rtext') { rtextControl(ctx, label, path, ctl); return; }
    if (ctl.kind === 'ralign') { ralignControl(ctx, label, path); return; }
    if (ctl.kind === 'rsize') { responsiveSizeControl(ctx, label, path, ctl); return; }
    if (ctl.kind === 'mediaList') { mediaListControl(ctx, label, path, ctl); return; }
    // 节点级条件工作流（advanced.workflow）：规则卡片面板，不用 JSON 文本框。
    if (ctl.kind === 'workflow') { workflowPanel(ctx); return; }
    // 集合字段下拉（内置组件的集合绑定）：选项来自后端字段白名单。
    if (ctl.kind === 'collectionfield') { collectionFieldControl(ctx, label, path); return; }
    // 内容字段绑定（heading/text/image 的 binding.field）：item.* 取当前卡片项，<type>.* 取页面内容。
    if (ctl.kind === 'bindingfield') { bindingFieldControl(ctx, label, path); return; }
    if (ctl.kind === 'select') {
        // 选项归一为 [value, label]：ct tag 已声明中文标签时优先。
        var opts: Array<[string, string]> = (ctl.options || []).map(function (o): [string, string] {
            var value = (o && typeof o === 'object') ? o.value : o;
            var text = (o && typeof o === 'object' && o.label) ? o.label : optionLabel(value);
            return [value, text || (value === '' ? '（无）' : value)];
        });
        // 短枚举(≤6 项)用分段按钮组(WP 式节省空间),长列表保留下拉。
        if (opts.length <= 6) {
            segmentedField(ctx, label, path, ctl, (ctx.node.type === 'core.text' && ctl.key === 'mode') ? modeAfter : null);
            return;
        }
        var choices = opts;
        if (ctl.default) choices.unshift(['', '（默认）']);
        // text.mode 切换后重建面板，切换富文本/纯文本编辑形态；
        // 集合源切换后同样重建 —— 字段下拉的选项依赖它。
        var afterSel: AfterCommit | null = null;
        if (ctx.node.type === 'core.text' && ctl.key === 'mode') afterSel = modeAfter;
        if (ctl.key === 'collectionSource') afterSel = function (c) { if (c.self.syncInspector) c.self.syncInspector(); };
        field(ctx, label, path, 'select', choices, afterSel, ctl.numeric ? { number: true } : null);
    } else if (ctl.kind === 'cssdecls') {
        // CSS 声明编辑：三端覆盖与「自定义 CSS」共用。
        // 只写声明、不写选择器 —— 作用域由编译端限定到当前节点（.sky-c-<id>），
        // 作者写不出全局规则，也就改不坏别的组件或整页。
        var cw = document.createElement('div'); cw.className = 'wb-field';
        var cl = document.createElement('label'); cl.textContent = label; cw.appendChild(cl);
        var ta = document.createElement('textarea'); ta.rows = 3;
        ta.placeholder = '只写属性，不写选择器，如 padding:20px; color:red';
        ta.value = get(ctx, path) == null ? '' : String(get(ctx, path));
        ta.addEventListener('change', function () { commit(ctx, path, ta.value.trim()); });
        cw.appendChild(ta);
        var quick = document.createElement('div'); quick.className = 'wb-inline-btns';
        [['字号', 'font-size:16px'], ['内距', 'padding:12px 16px'], ['宽度', 'width:100%'], ['隐藏', 'display:none']].forEach(function (pair) {
            var qb = document.createElement('button'); qb.type = 'button';
            qb.className = 'wb-btn wb-btn-sm wb-btn-secondary'; qb.textContent = pair[0];
            qb.title = '插入 ' + pair[1];
            qb.addEventListener('click', function () {
                var sep = ta.value.trim() === '' || /;\s*$/.test(ta.value) ? '' : '; ';
                ta.value = ta.value.trim() + sep + pair[1];
                ta.dispatchEvent(new Event('change', { bubbles: true }));
            });
            quick.appendChild(qb);
        });
        cw.appendChild(quick);
        ctx.panel.appendChild(cw);
        return;
    } else if (ctl.kind === 'textarea') {
        field(ctx, label, path, 'textarea');
    } else if (ctl.kind === 'text') {
        if (ctl.maxLen && ctl.maxLen > 0 && ctl.maxLen <= 120) {
            var textExtra: { maxLen: number; placeholder?: string; hint?: string } = { maxLen: ctl.maxLen };
            if (ctl.placeholder) textExtra.placeholder = ctl.placeholder;
            if (ctl.help) textExtra.hint = ctl.help;
            field(ctx, label, path, 'input', null, null, textExtra);
        } else {
            field(ctx, label, path, 'textarea');
        }
    } else if (ctl.kind === 'int' || ctl.kind === 'slider') {
        // slider 声明额外并联一个滑块（拖动调参）；int 仍是纯数字输入。
        field(ctx, label, path, 'number', null, null, {
            min: ctl.min, max: ctl.max, step: ctl.step || 1, range: ctl.kind === 'slider'
        });
    } else if (ctl.kind === 'number') {
        field(ctx, label, path, 'number', null, null, { min: ctl.min, max: ctl.max, step: ctl.step || 0.1 });
    } else if (ctl.kind === 'bool') {
        checkbox(ctx, label, path);
    } else {
        // string / safe / url / regex：文本输入。占位符与说明来自 ct tag 的
        // placeholder= / help=（渐变这类取值光给标签猜不出该填什么）。
        field(ctx, label, path, 'input', null, null, { placeholder: ctl.placeholder, hint: ctl.help });
    }
}

/** 集合元数据缓存（宿主提供，一次会话只拉一次）。 */
var collectionSchemas: CollectionSchema[] | null = null;

/** loadCollections 拉取集合源与字段白名单，失败降级为空列表（不阻断编辑）。 */
function loadCollections(cb: (list: CollectionSchema[]) => void): void {
    if (collectionSchemas) { cb(collectionSchemas); return; }
    var done = function (list?: CollectionSchema[]) { collectionSchemas = list || null; cb(list || []); };
    try {
        // 宿主接口把扩展点声明为 unknown；收窄到对象类型后仍按方法调用（`this` 不变）。
        var host = getHost() as EditorHost & { collections?: () => Promise<unknown[]> };
        Promise.resolve(host.collections ? host.collections() : [])
            .then(function (list) { done(list as CollectionSchema[]); })
            .catch(function () { done([]); });
    } catch (e) { done([]); }
}

/**
 * collectionFieldControl 集合字段下拉：选项 = 后端字段白名单（按当前节点的
 * 「内容集合」过滤），并额外提供 slug（链接字段常用）。白名单只有一处来源，
 * 组件侧与工作台共用同一份 —— 手填字段名会绕过它，所以这里用下拉而非输入框。
 */
function collectionFieldControl(ctx: ControlContext, label: string, path: string): void {
    var wrap = document.createElement('div'); wrap.className = 'wb-field';
    var cap = document.createElement('label'); cap.textContent = label; wrap.appendChild(cap);
    ctx.panel.appendChild(wrap);

    var source = get(ctx, 'props.collectionSource') || '';
    if (!source) {
        var hint = document.createElement('div');
        hint.className = 'wb-hint';
        hint.textContent = '先选「内容集合」，再挑字段';
        wrap.appendChild(hint);
        return;
    }
    var holder = document.createElement('div');
    holder.className = 'wb-hint';
    holder.textContent = '字段载入中…';
    wrap.appendChild(holder);

    loadCollections(function (list) {
        var schema: CollectionSchema | null = null;
        list.forEach(function (c) { if (c.Source === source) schema = c; });
        var options: Array<[string, string]> = [['', '（不显示）'], ['slug', 'slug（链接用）']];
        // 回调内的赋值不在 TS 的收窄范围内，这里显式断言一次（运行期语义不变）。
        var matched = schema as CollectionSchema | null;
        if (matched) {
            (matched.Fields || []).forEach(function (f) { options.push([f, f]); });
        }
        holder.textContent = '';
        holder.className = '';
        holder.appendChild(window.WBUI.select.create(options, String(get(ctx, path) || ''), {
            key: path, label: label, searchable: true,
            onChange: function (v) { commit(ctx, path, v); }
        }).root);
    });
}

/**
 * bindingFieldControl 内容字段绑定下拉：两类来源同一份白名单接口 ——
 *   item.<字段>  当前卡片项（在 cardstack 集合卡里生效，见 core.ItemScope）
 *   <类型>.<字段> 页面内容（contenttemplate/presentation 路径）
 * 前缀写错会绕过白名单，所以这里不给输入框。
 */
function bindingFieldControl(ctx: ControlContext, label: string, path: string): void {
    var wrap = document.createElement('div'); wrap.className = 'wb-field';
    var cap = document.createElement('label'); cap.textContent = label; wrap.appendChild(cap);
    ctx.panel.appendChild(wrap);
    var holder = document.createElement('div');
    holder.className = 'wb-hint';
    holder.textContent = '字段载入中…';
    wrap.appendChild(holder);

    loadCollections(function (list) {
        var options: Array<[string, string]> = [['', '（不使用）']];
        var seen: Record<string, boolean> = { '': true };
        function pushUnique(val: string, text: string) {
            if (seen[val]) return;
            seen[val] = true;
            options.push([val, text]);
        }
        (list || []).forEach(function (c) {
            var type = String(c.Source || '').replace('content:', '');
            var fields = (c.Fields || []).slice();
            if (fields.indexOf('slug') < 0) fields.push('slug');
            fields.forEach(function (f) {
                pushUnique('item.' + f, '当前卡片项 · ' + f);
            });
            fields.forEach(function (f) {
                pushUnique(type + '.' + f, (c.Label || type) + ' · ' + f);
            });
        });
        holder.textContent = '';
        holder.className = '';
        holder.appendChild(window.WBUI.select.create(options, String(get(ctx, path) || ''), {
            key: path, label: label, searchable: true,
            onChange: function (v) { commit(ctx, path, v); }
        }).root);
        // 手动输入兜底：数据源未注册或接口不可用时下拉是空的，没有兜底就等于
        // 「组件配不出来」；而字段白名单由服务端 ValidateFieldRefs 与构建期解析器
        // 两道校验守住，下拉只是让常见情况不必记字段名。
        var manual = document.createElement('input');
        manual.type = 'text';
        manual.className = 'wb-input';
        manual.placeholder = '或手动输入字段路径';
        manual.value = String(get(ctx, path) || '');
        manual.addEventListener('change', function () { commit(ctx, path, manual.value.trim()); });
        wrap.appendChild(manual);
    });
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
        var cols = grid.columns as Record<string, unknown> | null;
        if (!cols || !cols.desktop) set(ctx, 'props.layout.grid.columns', { desktop: 2 });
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
var PATTERN_CHOICES: Array<[string, string]> = [
    ['', '无'], ['dots', '点阵'], ['grid', '网格'], ['overlay', '细网格'],
    ['diagonal-stripes', '斜纹'], ['diagonal-lines', '细斜线'],
    ['vertical-stripes', '竖纹'], ['horizontal-stripes', '横纹'],
    ['zigzag', '锯齿'], ['checkerboard', '棋盘'], ['triangles', '三角'],
    ['diamond', '菱形'], ['crosses', '十字'], ['plus', '加号'],
    ['squares', '方块'], ['circles', '大圆点'], ['polka', '交错波点'],
    ['ripple', '同心波纹'], ['bricks', '砖块'], ['rain', '雨丝'], ['honeycomb', '蜂窝'],
];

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
    var group = sectionFor(ctx, 'background', '背景');
    var panel = ctx.panel;
    var device = currentDevice(ctx);
    var type = effectiveBgType(ctx, device);
    var holder = document.createElement('div');
    into(ctx, holder, function () {
        var choices: Array<[string, string]> = device === 'desktop'
            ? [['', '无'], ['gradient', '渐变'], ['pattern', '图案'], ['image', '图片'], ['slides', '轮播'], ['video', '视频']]
            : [['', '继承'], ['none', '无'], ['gradient', '渐变'], ['pattern', '图案'], ['image', '图片'], ['slides', '轮播'], ['video', '视频']];
        responsiveSegmentField(ctx, '背景类型', 'props.visual.bgType', choices, function () {
            // 桌面选「渐变」但还没设值时给一套默认渐变，画布不至于仍是空白；
            // 平板/手机留空表示继承桌面，不在这里覆盖成默认色。
            if (device === 'desktop' && effectiveBgType(ctx, device) === 'gradient' &&
                readResponsive(ctx, 'props.visual.bgGradient', 'desktop') === '') {
                writeResponsive(ctx, 'props.visual.bgGradient', 'desktop', DEFAULT_GRADIENT);
            }
            if (ctx.self.syncInspector) ctx.self.syncInspector();
        });
        if (type === 'gradient') {
            responsiveGradientField(ctx, '背景渐变', 'props.visual.bgGradient');
        } else if (type === 'pattern') {
            responsiveSelectField(ctx, '图案背景', 'props.visual.pattern', PATTERN_CHOICES);
        } else if (type === 'image') {
            responsiveMediaField(ctx, '背景图片', 'props.visual.bgImage');
        } else if (type === 'slides') {
            responsiveMediaListField(ctx, '背景轮播图', 'props.visual.bgSlides');
        } else if (type === 'video') {
            rtextControl(ctx, '视频地址', 'props.visual.bgVideo', { key: 'bgVideo', kind: 'rtext' }, 'mp4/webm 直链');
            responsiveMediaField(ctx, '视频封面', 'props.visual.bgVideoPoster');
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
    field(ctx, '排版方式', 'props.layout.engine', 'segment', [['flex', 'Flex'], ['grid', 'Grid']], function (c: ControlContext, value: unknown) {
        ensureLayoutDefaults(c, String(value || ''));
        c.self.syncInspector();
    });
    if (get(ctx, 'props.layout.engine') === 'grid') {
        heading(ctx, '网格布局');
        responsiveSelectField(ctx, '列宽比例预设', 'props.layout.grid.preset', [
            ['', '等宽列数（按下方列数）'],
            ['1.5-1', '左宽右窄 (1.5 : 1)'],
            ['1-1.5', '左窄右宽 (1 : 1.5)'],
            ['2-1', '主次分栏 (2 : 1)'],
            ['1-2', '次主分栏 (1 : 2)'],
            ['1-2-1', '三栏中主 (1 : 2 : 1)'],
            ['sidebar-left', '左侧定宽栏 260px + 自适应'],
            ['sidebar-right', '自适应 + 右侧定宽栏 280px'],
            ['header-3col', '顶栏三段 (左中右自适应)'],
            ['auto-fit', '自适应流式卡片网格'],
        ]);
        responsiveNumberField(ctx, '列数', 'props.layout.grid.columns', { min: 1, max: 12, step: 1 });
        responsiveSegmentField(ctx, '垂直对齐', 'props.layout.grid.align', [['stretch', '拉伸'], ['center', '居中'], ['flex-start', '顶部'], ['flex-end', '底部']]);
        responsiveSegmentField(ctx, '水平对齐', 'props.layout.grid.justify', [['stretch', '拉伸'], ['start', '居左'], ['center', '居中'], ['end', '居右']]);
        responsiveSizeControl(ctx, '列间距', 'props.layout.grid.columnGap', { key: 'columnGap', kind: 'rsize' });
        responsiveSizeControl(ctx, '行间距', 'props.layout.grid.rowGap', { key: 'rowGap', kind: 'rsize' });
    } else {
        heading(ctx, 'Flex 布局');
        responsiveSegmentField(ctx, '排列方向', 'props.layout.flex.direction', [['column', '纵向'], ['row', '横向']]);
        responsiveSegmentField(ctx, '主轴分布', 'props.layout.flex.justify', [['flex-start', '起始'], ['center', '居中'], ['flex-end', '末端'], ['space-between', '两端'], ['space-around', '环绕'], ['space-evenly', '均分']]);
        responsiveSegmentField(ctx, '交叉对齐', 'props.layout.flex.align', [['stretch', '拉伸'], ['center', '居中'], ['flex-start', '起始'], ['flex-end', '末端']]);
        responsiveSegmentField(ctx, '换行', 'props.layout.flex.wrap', [['wrap', '换行'], ['nowrap', '不换行']]);
        responsiveSizeControl(ctx, '组件间距', 'props.layout.flex.gap', { key: 'gap', kind: 'rsize' });
    }
}
// container 视觉面板。
// 容器背景/边框/圆角/阴影/布局/动效均已统一到 schema 驱动的折叠区块，无需手写面板。

// slider 轮播面板：每屏显示数（三端）+ 开关组。
export function sliderPanel(ctx: ControlContext): void {
    heading(ctx, '每屏显示数');
    [['desktop', '桌面'], ['tablet', '平板'], ['mobile', '手机']].forEach(function (d) {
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
 * 屏就是 host.children —— slider.jet 用 `range .Children` 一屏一 child，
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
    var title = document.createElement('span'); title.className = 'wb-slide-list-title'; title.textContent = '轮播屏';
    var count = document.createElement('span'); count.className = 'wb-slide-list-count'; count.textContent = slides.length + ' 屏';
    var add = document.createElement('button'); add.type = 'button';
    add.className = 'wb-btn wb-btn-secondary wb-btn-sm wb-slide-list-add';
    add.textContent = '＋ 加一屏';
    head.append(title, count, add);

    var list = document.createElement('div'); list.className = 'wb-slide-list-items';
    slideRowsOf(slides, labelOfType).forEach(function (row: SlideRow) {
        // 行整块是一个可点区域（选中），复制/删除挂在行尾。
        // 当前屏标记：选中节点落在这一屏里就点亮 —— 作者永远知道自己在第几屏。
        var isCurrent = row.index === currentRow;
        var item = document.createElement('div'); item.className = 'wb-slide-list-item' + (isCurrent ? ' is-current' : '');
        var pick = document.createElement('button'); pick.type = 'button';
        pick.className = 'wb-slide-list-pick' + (row.empty ? ' is-empty' : '') + (isCurrent ? ' is-current' : '');
        pick.setAttribute('aria-current', isCurrent ? 'true' : 'false');
        pick.title = row.empty
            ? '第 ' + row.index + ' 屏是空的：选中后往里加组件'
            : '在画布选中第 ' + row.index + ' 屏';
        var no = document.createElement('span'); no.className = 'wb-slide-list-no'; no.textContent = String(row.index);
        var nm = document.createElement('span'); nm.className = 'wb-slide-list-name'; nm.textContent = row.label;
        pick.append(no, nm);
        // 一屏里不止一个组件时给出「+N」：行标题只是第一个组件的名字，否则会误导成「这屏就一个」。
        if (row.count > 1) {
            var more = document.createElement('span'); more.className = 'wb-slide-list-more';
            more.textContent = '+' + (row.count - 1);
            more.title = '这一屏还有 ' + (row.count - 1) + ' 个组件';
            pick.appendChild(more);
        }
        pick.addEventListener('click', function () { if (row.targetId) { ctx.self.select(row.targetId); } });

        var acts = document.createElement('div'); acts.className = 'wb-slide-list-acts';
        var dup = document.createElement('button'); dup.type = 'button';
        dup.className = 'wb-icon-btn wb-slide-list-act'; dup.textContent = '⧉';
        dup.title = '复制第 ' + row.index + ' 屏';
        dup.setAttribute('aria-label', '复制第 ' + row.index + ' 屏');
        dup.addEventListener('click', function () {
            var live = liveSlide(ctx, host.id, row.index);
            if (live) { duplicateSlide(ctx, host, live); }
        });
        var del = document.createElement('button'); del.type = 'button';
        del.className = 'wb-icon-btn wb-slide-list-act'; del.textContent = '✕';
        del.title = '删除第 ' + row.index + ' 屏';
        del.setAttribute('aria-label', '删除第 ' + row.index + ' 屏');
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
        blank.textContent = '还没有屏：点「＋ 加一屏」开始，或从组件库拖一个组件进轮播。';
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
    parent.children.push(node);
    // 不需要 syncAlignFromChildren：那是给 tabs/accordion 这类「children ↔ props 数组
    // 双写」的结构型组件用的（alignKeyOf(slider) 为空，调用本来就是空操作）。
    // 选中新屏本身：面板不跳走（屏列表对 slider 的任意子孙都显示），
    // 配合桥接的 revealSelected 还能把这屏滚进视口 —— 加完就能直接往里拖。
    self.selectedId = node.id;
    afterSlidesChanged(ctx, '已新增第 ' + (at + 1) + ' 屏：点这一行进入后往里拖组件');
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
    afterSlidesChanged(ctx, '已复制第 ' + (index + 1) + ' 屏');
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
    afterSlidesChanged(ctx, '已删除第 ' + (index + 1) + ' 屏');
}

var ENTRANCE_OPTIONS: [string, string][] = [
    ['fade-in', '淡入'], ['fade-in-up', '淡入·上'], ['fade-in-down', '淡入·下'],
    ['fade-in-left', '淡入·右移'], ['fade-in-right', '淡入·左移'],
    ['zoom-in', '缩放进入'], ['zoom-in-out', '缩放退出'],
    ['slide-in-up', '上滑'], ['slide-in-down', '下滑'],
    ['slide-in-left', '右滑'], ['slide-in-right', '左滑'],
    ['flip-in-x', '翻转 X'], ['flip-in-y', '翻转 Y'],
    ['blur-in', '模糊入场'], ['bounce-in', '弹跳入场'], ['rotate-in', '旋转入场'],
    ['mask-in', '遮罩揭示'], ['pop-in', '弹性弹入'],
    ['anticipate-in', '预备动作'], ['glitch-in', '故障干扰']
];

function themeSettingsObj(): Record<string, Record<string, unknown>> {
    var raw = meta && meta.themeSettings;
    if (!raw || typeof raw !== 'object' || Array.isArray(raw)) return {};
    return raw as Record<string, Record<string, unknown>>;
}

function entranceLabelOf(code: string): string {
    for (var i = 0; i < ENTRANCE_OPTIONS.length; i++) {
        if (ENTRANCE_OPTIONS[i][0] === code) return ENTRANCE_OPTIONS[i][1];
    }
    return code || '淡入·上';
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
    var lazyVal = String(images.lazyLoad || 'on') === 'off' ? '关闭懒加载' : '开启懒加载';
    var primary = themePrimary();
    var selects = panel.querySelectorAll('select');
    Array.prototype.forEach.call(selects, function (sel: HTMLSelectElement) {
        var opt = sel.querySelector<HTMLOptionElement>('option[value=""]');
        if (!opt) return;
        var text = (opt.textContent || '').trim();
        var path = sel.getAttribute('data-wb-path') || sel.getAttribute('name') || '';
        if (text.indexOf('默认（继承主题）') === 0 || /(^|\.)loading$/.test(path)) {
            opt.textContent = '跟随主题（当前：' + lazyVal + '）';
        } else if (text.indexOf('跟随主题主色') === 0 || /(^|\.)palette$/.test(path)) {
            opt.textContent = '跟随主题主色（当前：' + primary + '）';
        } else if (/(^|\.)reveal$/.test(path)) {
            opt.textContent = '跟随主题（当前：' + (revealOn ? '开启' : '关闭') + '）';
        }
    });
}

// interactionPanel 动效分组（效果基本库，全组件：AdvancedProps.Interaction）。
// 面板选项与 core/groups.go 的白名单逐项对齐：入场 17 / 悬浮 21 / 循环 17 / 按压 4。
// 悬浮与循环此前只暴露 5 种，后端已有能力用户在编辑器里选不到；这里补齐。
// 图片类悬浮项只在节点有图时生效（编译期 .img 选择器无匹配即无效果），列出供选用。
export function interactionPanel(ctx: ControlContext): void {
    // 路径适配：原子组件用 advanced.interaction，容器用自己的 interaction（无 Advanced 层）。
    var IA = (ctx.node.type === 'core.container') ? 'props.interaction' : 'props.advanced.interaction';
    var ts = themeSettingsObj();
    var motion = ts.motion || {};
    var revealOn = !!motion.scrollRevealDefault;
    var defaultEnt = entranceLabelOf(String(motion.defaultEntrance || 'fade-in-up'));
    var entranceFollow = revealOn ? ('跟随主题（当前：' + defaultEnt + '）') : '跟随主题（当前：无）';
    var revealFollow = revealOn ? '跟随主题（当前：滚动到视口时）' : '跟随主题（当前：加载即播）';
    field(ctx, '入场动画', IA + '.entrance', 'select', ([['', entranceFollow]] as [string, string][]).concat(ENTRANCE_OPTIONS));
    field(ctx, '时长', IA + '.entranceDuration', 'select', [
        ['', '标准 0.6s'], ['fast', '快 0.3s'], ['slow', '慢 1s']
    ]);
    field(ctx, '延迟(s)', IA + '.entranceDelay', 'number');
    field(ctx, '滚动触发', IA + '.scrollReveal', 'select', [
        ['', revealFollow], ['reveal', '滚动到视口时']
    ]);
    // 滚动叙事：随滚动进度连续的形态变化，与上面「进入视口才播放」的触发是两件事。
    field(ctx, '滚动叙事', IA + '.scrollStory', 'select', [
        ['', '无'], ['zoom', '随滚动缩放'], ['rise', '随滚动上浮'],
        ['fade', '随滚动淡入'], ['parallax', '随滚动视差'], ['curtain', '随滚动扫开']
    ]);
    field(ctx, '悬浮效果', IA + '.hoverEffect', 'select', [
        ['', '无'], ['lift', '上浮'], ['scale', '放大'], ['glow', '发光'],
        ['shadow', '阴影加深'], ['underline', '下划线生长'], ['shine', '扫光'],
        ['wipe-up', '向上擦除填充'],
        ['sink', '下沉'], ['grow', '放大加强'], ['border-glow', '边框发光'],
        ['text-glow', '文字发光'], ['skew', '倾斜'],
        ['img-zoom', '图片放大'], ['img-zoom-out', '图片缩小回位'],
        ['img-gray', '图片去灰'], ['img-blur', '图片去模糊'],
        ['img-bright', '图片提亮'], ['img-sepia', '图片去旧色'],
        ['img-rotate', '图片轻旋'], ['img-flip', '图片翻转'], ['img-hue', '图片色相流动'],
        ['tilt', '3D 倾斜']
    ]);
    field(ctx, '循环动画', IA + '.loopEffect', 'select', [
        ['', '无'], ['pulse', '脉冲'], ['float', '漂浮'], ['drift', '漂移'],
        ['shake', '抖动'], ['jello', '果冻晃'], ['heartbeat', '心跳'],
        ['blob', '形变'], ['flash', '闪烁'], ['rubber-band', '橡皮筋'],
        ['swing', '摆动'], ['tada', '庆祝摆'], ['wobble', '摇摆'],
        ['head-shake', '摇头'], ['bounce', '弹跳'], ['glow', '呼吸发光'], ['spin', '旋转'],
        ['neon', '霓虹闪烁'], ['squash', '挤压回弹']
    ]);
    field(ctx, '按压反馈', IA + '.activeEffect', 'select', [
        ['', '无'], ['press', '按下缩小'], ['sink', '按下下沉'],
        ['pop', '按下放大'], ['glow', '按下发光'], ['ring', '按下光环']
    ]);
    checkbox(ctx, '滚动吸顶（Sticky）', IA + '.sticky', function () { ctx.self.syncInspector(); });
    if (get(ctx, IA + '.sticky')) {
        field(ctx, '吸顶偏移', IA + '.stickyTop', 'input', null, null, { placeholder: '如 96px（需大于吸顶页眉高度）' });
    }
    if (ctx.node.type === 'core.container') {
        field(ctx, '光标提示词', IA + '.cursorText', 'input', null, null, { maxLen: 20, placeholder: '如 Play / View / Drag' });
    }
    renderStickyGuard(ctx);
}

// ---- 增强字段填充：服务端 slot → 既有控件函数（复用旧面板实现，零重写）----
// 说明：这些函数曾被误删（与旧渲染主流程同段），缺失时 slot 不填充、
// 手写面板不出现，且异常被 fetch 的 catch 吞成「面板加载失败」。
export function fillInspectorSlots(ctx: ControlContext): void {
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
            if (/(^|\.)radiusTL$/.test(key)) {
                cornersControl(ctx, label, ctl, 'props.' + key.replace(/TL$/, ''),
                    [['TL', '左上'], ['TR', '右上'], ['BR', '右下'], ['BL', '左下']]);
            } else if (/(^|\.)radius\.desktop\.topLeft$/.test(key)) {
                cornersControl(ctx, label, ctl, 'props.' + key.replace(/desktop\.topLeft$/, ''),
                    [['topLeft', '左上'], ['topRight', '右上'], ['bottomRight', '右下'], ['bottomLeft', '左下']], true);
            } else if (ctl.kind === 'color') {
                colorControl(ctx, label, path, ctl);
            } else if (ctl.kind === 'spacing' || ctl.kind === 'margin') {
                spacingControl(ctx, label, path, ctl);
            } else if (ctl.kind === 'boxspacing') {
                boxSpacingControl(ctx, label, path, ctl);
            } else if (ctl.kind === 'rselect') {
 responsiveSelectField(ctx, label, path, (ctl.options || []).map(o => [o.value,o.label||o.value] as [string,string]));
 } else if (ctl.kind === 'rtext') {
                rtextControl(ctx, label, path, ctl);
            } else if (ctl.kind === 'ralign') {
                ralignControl(ctx, label, path);
            } else if (ctl.kind === 'rsize') {
                responsiveSizeControl(ctx, label, path, ctl);
            } else if (ctl.kind === 'workflow') {
                workflowPanel(ctx);
            } else if (ctl.kind === 'articlepicker') {
                // 文章选择器：搜标题 → 多选 → 调顺序，值仍是逗号分隔 uuid（顺序即展示顺序）。
                articlePickerControl(ctx, label, path);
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
                collectionFieldControl(ctx, label, path);
            } else if (ctl.kind === 'kv') {
                var kvWrap = document.createElement('div'); kvWrap.className = 'wb-field';
                var kvLabel = document.createElement('label'); kvLabel.textContent = label;
                kvWrap.appendChild(kvLabel);
                ctx.panel.appendChild(kvWrap);
            } else if (ctl.kind === 'bindingfield') {
                bindingFieldControl(ctx, label, path);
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
    if (ctx.self.tab === 'style') {
        if (ctx.node.type === 'core.container') containerBackgroundPanel(ctx);
        if (ctx.node.type === 'core.heading' || ctx.node.type === 'core.text') {
            into(ctx, sectionFor(ctx, 'style', '基础'), function () { typographyPanel(ctx, 'props.typography'); });
        }
    } else if (ctx.self.tab === 'motion') {
        into(ctx, sectionFor(ctx, 'motion', '动效与交互'), interactionPanel);
    } else if (ctx.self.tab === 'layout') {
        if (ctx.node.type === 'core.container') {
            var group = sectionFor(ctx, 'layout', '布局');
            var fields = Array.from(group.children).filter(function (child) { return child.tagName !== 'SUMMARY'; });
            into(ctx, group, containerLayout);
            fields.forEach(function (child) { group.appendChild(child); });
        }
        if (isNodeSticky(ctx.node, ctx.self.device || 'desktop')) {
            into(ctx, sectionFor(ctx, 'layout', '布局'), renderStickyGuard);
        }
    } else if (ctx.self.tab === 'content') {
        var contentGroup = sectionFor(ctx, 'content', '内容');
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
            bindRepeaterPanel(ctx);
            if (ctx.node.type === 'core.marquee') marqueePanel(ctx);
            // 宿主扩展面板（业务组件专属字段）由应用注入，工具不内置业务组件分支。
            var extras = getHostExtras() as { inspectorExtras?: (ctx: ControlContext) => void };
            if (extras.inspectorExtras) extras.inspectorExtras(ctx);
            if (ctx.node.type === 'core.gallery' || ctx.node.type === 'core.arcgallery') {
                heading(ctx, '图片列表');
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
                responsiveSizeControl(ctx, '留白高度', 'props.advanced.height', { key: 'height', kind: 'rsize' });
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
    nameLabel.textContent = '元素名称';
    var nameInput = document.createElement('input');
    nameInput.value = ctx.node.name || '';
    nameInput.setAttribute('aria-label', '元素名称');
    nameInput.addEventListener('change', function () { commit(ctx, 'name', nameInput.value); ctx.self.showEditPanel(); });
    nameWrap.append(nameLabel, nameInput);
    ctx.panel.prepend(nameWrap);
    var actions = document.createElement('div');
    actions.className = 'wb-inspector-actions';
    // 锁定后仍可从面板解锁；会改动这个节点的动作禁用，只读与解锁保持可点。
    var locked = !!ctx.node.locked;
    var actionPairs: Array<[string, () => void, boolean?]> = [
        ['创建副本', ctx.self.duplicate.bind(ctx.self)],
        ['复制样式', ctx.self.copyStyle.bind(ctx.self)],
        ['粘贴样式', ctx.self.pasteStyle.bind(ctx.self)],
        // 隐藏也在编辑期生效，锁定后允许切换（与解锁同属「标记」而非「内容」）。
        [ctx.node.hidden ? '显示元素' : '隐藏元素', function () { ctx.self.toggleHidden(ctx.node.id); ctx.self.syncInspector(); }],
        [locked ? '解锁元素' : '锁定元素', function () { ctx.self.toggleLocked(ctx.node.id); ctx.self.syncInspector(); }],
        ['删除元素', ctx.self.deleteSelected.bind(ctx.self), locked],
    ];
    actionPairs.forEach(function (pair) {
        var button = document.createElement('button');
        button.type = 'button';
        button.className = 'wb-btn wb-btn-secondary wb-btn-sm';
        button.textContent = pair[0];
        button.disabled = !!pair[2];
        if (pair[2]) button.title = '先解锁元素';
        button.addEventListener('click', pair[1]);
        actions.appendChild(button);
    });
    ctx.panel.appendChild(actions);
}
