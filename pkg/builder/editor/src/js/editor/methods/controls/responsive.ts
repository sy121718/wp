import { effective, effectiveWithSource } from '../../geometry.js';
// editor/methods/controls/responsive.js — 三端值读写与紧凑设备切换器（Elementor 式）。
//
// 三端数据有两种形状：字符串（旧的单值，视为桌面值）与对象 {desktop,tablet,mobile}。
// 读时归一，写时把字符串就地迁移成对象，保证旧文档不必先迁移也能编辑。

import { get, commit, segmentFriendly } from './base.js';
import type { ControlContext } from './base.ts';
import type { Control } from '../../contracts.ts';
import type { Device } from '../../instance.ts';
import { normalizeAssetURL } from '../../core.js';
import { wbText, wbFormat } from '../../i18n.js';

/** 当前编辑设备（顶栏设备与检查器共用同一个状态）。 */
export function currentDevice(ctx: ControlContext): Device {
    return ctx.self.device || 'desktop';
}

/** 读某一端的值：字符串视为桌面值，对象按端取。 */
export function readResponsive(ctx: ControlContext, path: string, device: Device): string {
    var cur = get(ctx, path);
    if (typeof cur === 'string') return device === 'desktop' ? cur.trim() : '';
    if (cur && typeof cur === 'object') {
        var v = (cur as Record<string, unknown>)[device];
        return v == null ? '' : String(v).trim();
    }
    return '';
}

/** 写某一端：先把旧字符串迁移成三端对象，再写目标端。 */
export function writeResponsive(ctx: ControlContext, path: string, device: Device, value: string): void {
    var cur = get(ctx, path);
    var obj: Record<string, unknown> = {};
    if (typeof cur === 'string') {
        if (cur !== '') obj.desktop = cur;
    } else if (cur && typeof cur === 'object') {
        (['desktop', 'tablet', 'mobile'] as Device[]).forEach(function (d) {
            var v = (cur as Record<string, unknown>)[d];
            if (v != null && v !== '') obj[d] = v;
        });
    }
    // 空值删键而不是留空串：继承语义只看「有没有这一端」，空串会在文档里留垃圾。
    if (value === '') delete obj[device];
    else obj[device] = value;
    commit(ctx, path, obj);
}

/** 三端数值（网格列数等）：写数字而不是字符串；value 为 null 表示清除该端。 */
export function writeResponsiveNumber(ctx: ControlContext, path: string, device: Device, value: number | null): void {
    var cur = get(ctx, path);
    var obj: Record<string, unknown> = {};
    if (cur && typeof cur === 'object') {
        (['desktop', 'tablet', 'mobile'] as Device[]).forEach(function (d) {
            var v = (cur as Record<string, unknown>)[d];
            if (v != null && v !== '') obj[d] = v;
        });
    }
    // 数值字段不能写空串（后端反序列化是 int）；清除即删键。
    if (value == null) delete obj[device];
    else obj[device] = value;
    commit(ctx, path, obj);
}

/** 设备图标名（与现有 Lucide 图标目录一致）。 */
var DEVICE_TEXT: Record<Device, string> = { desktop: '桌', tablet: '平', mobile: '手' };
var DEVICE_TEXT_KEY: Record<Device, string> = { desktop: 'wbCtl038', tablet: 'wbCtl039', mobile: 'wbCtl040' };
var DEVICE_LABEL: Record<Device, string> = { desktop: '桌面', tablet: '平板 768px', mobile: '手机 375px' };
var DEVICE_LABEL_KEY: Record<Device, string> = { desktop: 'wbCtl009', tablet: 'wbCtl017', mobile: 'wbCtl018' };
function deviceLabel(d: Device): string { return wbText(DEVICE_LABEL_KEY[d], DEVICE_LABEL[d]); }

/** 画一枚紧凑设备徽标（桌 / 平 / 手）：始终清晰可辨，不依赖图标字体或缩小 SVG 框。 */
function deviceIcon(d: Device): HTMLElement {
    var span = document.createElement('span');
    span.className = 'wb-device-icon';
    span.textContent = wbText(DEVICE_TEXT_KEY[d], DEVICE_TEXT[d]);
    return span;
}

/**
 * deviceSwitcher 紧凑三端设备切换器：三端胶囊常显，当前端高亮、已覆盖端带指示点。
 * 点击切换的是全局设备（顶栏同源）；非桌面端有覆盖时可「继承」回桌面/平板值。
 */
export function deviceSwitcher(
    ctx: ControlContext,
    opts?: { hasValue?: (d: Device) => boolean; onReset?: () => void },
): HTMLElement {
    var options = opts || {};
    var current = currentDevice(ctx);
    var box = document.createElement('div');
    box.className = 'wb-device-switcher';
    (['desktop', 'tablet', 'mobile'] as Device[]).forEach(function (d) {
        var btn = document.createElement('button');
        btn.type = 'button';
        btn.className = 'wb-device-btn' + (d === current ? ' is-active' : '');
        btn.dataset.device = d;
        btn.setAttribute('aria-label', deviceLabel(d));
        btn.title = deviceLabel(d);
        btn.setAttribute('aria-pressed', d === current ? 'true' : 'false');
        if (options.hasValue && options.hasValue(d)) btn.classList.add('has-val');
        btn.appendChild(deviceIcon(d));
        btn.addEventListener('click', function () { ctx.self.setDevice(d); });
        box.appendChild(btn);
    });
    if (options.onReset && current !== 'desktop' && options.hasValue && options.hasValue(current)) {
        var reset = document.createElement('button');
        reset.type = 'button';
        reset.className = 'wb-device-reset';
        reset.textContent = wbText('wbCtl035', '继承');
        reset.setAttribute('aria-label', wbText('wbCtl041', '恢复继承值'));
        reset.title = wbText('wbCtl041', '恢复继承值');
        if (window.WBUI && window.WBUI.resetDot) {
            window.WBUI.resetDot.attach(reset, { dirty: true });
        }
        reset.addEventListener('click', function () { options.onReset!(); });
        box.appendChild(reset);
    }
    return box;
}

/** 字段标签行：label 与设备切换器同一行（切换器靠右）。 */
export function fieldHead(ctx: ControlContext, label: string, switcher?: HTMLElement | null): HTMLElement {
    var head = document.createElement('div');
    head.className = 'wb-field-head';
    var caption = document.createElement('label');
    caption.textContent = label;
    head.appendChild(caption);
    if (switcher) head.appendChild(switcher);
    return head;
}

/** 解析 "16px" / "-0.5em" / "auto"：数字与单位分开，无单位时 unit=''。 */
export interface SizeParse {
    num: string;
    unit: string;
    numeric: boolean;
}

export function parseSize(raw: string): SizeParse {
    var m = String(raw || '').trim().match(/^(-?[0-9.]+)\s*([a-z%]+)?$/i);
    if (!m) return { num: String(raw || '').trim(), unit: '', numeric: false };
    return { num: m[1], unit: (m[2] || '').toLowerCase(), numeric: true };
}

/** 单位候选：固定列表 + 当前值单位（不在列表时追加，避免单位被悄悄改掉）。 */
export function unitChoices(currentUnit: string): string[] {
    var list = ['px', '%', 'em', 'rem', 'vw', 'vh'];
    if (currentUnit && list.indexOf(currentUnit) < 0) list.push(currentUnit);
    return list;
}

/** 滑块范围：显式 ctl 优先（min 允许为 0，如宽度），其次按字段语义与单位给默认。 */
export function sizeRange(key: string, unit: string, ctl: Control): { min: number; max: number; step: number } {
    if (ctl.max && ctl.max > 0 && ctl.max > (ctl.min || 0)) {
        return { min: ctl.min || 0, max: ctl.max, step: ctl.step && ctl.step > 0 ? ctl.step : 1 };
    }
    var k = String(key || '').toLowerCase();
    if (k.indexOf('letterspacing') >= 0) return { min: -10, max: 50, step: 1 };
    if (k.indexOf('lineheight') >= 0) return { min: 0, max: 5, step: 0.1 };
    if (k.indexOf('fontsize') >= 0) return { min: 0, max: 120, step: 1 };
    if (k.indexOf('radius') >= 0) return { min: 0, max: 100, step: 1 };
    if (k.indexOf('shadow') >= 0 || /(^|\.)(top|right|bottom|left)$/.test(k)) return { min: -200, max: 200, step: 1 };
    if (unit === '%') return { min: 0, max: 100, step: 1 };
    if (unit === 'em' || unit === 'rem') return { min: 0, max: 50, step: 1 };
    if (unit === 'vw' || unit === 'vh') return { min: 0, max: 100, step: 1 };
    if (!unit) return { min: 0, max: 10, step: 0.1 };
    return { min: 0, max: 1200, step: 1 };
}

/** 尺寸字段的读写端口：普通字段只有桌面端，响应式字段按当前设备读写。 */
interface SizeIO {
    device: Device;
    read: (d: Device) => string;
    write: (d: Device, value: string) => void;
}

/**
 * buildSizeField 尺寸控件的唯一实现：标签行（单位下拉在右）+ 滑块 + 文本输入。
 * dimensionControl 与 responsiveSizeControl 共用它，避免两份解析/提交逻辑分叉。
 */
export function buildSizeField(ctx: ControlContext, label: string, ctl: Control, io: SizeIO, switcher?: HTMLElement | null): void {
    var wrap = document.createElement('div');
    wrap.className = 'wb-field';

    var own=io.read(io.device);
    // 继承要能说出「从哪一端来」：移动端只写着「继承值」时，作者无法判断该去改哪一端。
    var inf = ctl.key.startsWith('advanced.')
        ? effectiveWithSource(get(ctx,'props.'+ctl.key),io.device)
        : { value: '', source: '' as Device | '' };
    var inherited = inf.value;
    var parsed = parseSize(own || inherited);
    if(!own && inherited){
        wrap.dataset.inherited='true';
        if(inf.source) wrap.dataset.inheritedFrom=inf.source;
        wrap.title = inf.source ? wbFormat(wbText('wbCtl012', '继承自{device}：{value}'), {device: deviceLabel(inf.source), value: inherited}) : wbFormat(wbText('wbCtl042', '继承值：{value}'), {value: inherited});
    }
    var filled = parsed.num !== '';
    // 尺寸留空 = 自动；其它数值字段留空 = 默认。空态不能显示成「0」。
    var emptyLabel = ctl.kind === 'rsize' ? wbText('wbCtl028', '自动') : wbText('wbCtl043', '默认');
    var units = unitChoices(parsed.unit);
    // 无单位的纯数字（如行高 1.5）保留「无单位」项，否则单位下拉会把值改写成 1.5px。
    if (parsed.numeric && parsed.num !== '' && parsed.unit === '') units.unshift('');
    var unitSel = document.createElement('select');
    unitSel.className = 'wb-unit-select';
    // 保留原生下拉：单位与数值联动回写，基座自绘下拉会打断联动。
    unitSel.setAttribute('data-wb-native', '');
    unitSel.setAttribute('aria-label', wbText('wbCtl025', '单位'));
    units.forEach(function (u) {
        var o = document.createElement('option');
        o.value = u;
        o.textContent = u || wbText('wbCtl044', '无单位');
        unitSel.appendChild(o);
    });
    unitSel.value = parsed.unit && units.indexOf(parsed.unit) >= 0 ? parsed.unit : (parsed.numeric && parsed.num !== '' ? units[0] : 'px');
    var prevUnit = unitSel.value;

    var head = fieldHead(ctx, label, switcher);
    head.appendChild(unitSel);
    if(!own && inherited && inf.source){
        var note = document.createElement('span');
        note.className = 'wb-inherit-note';
        note.textContent = wbFormat(wbText('wbCtl045', '继承自{device}'), {device: deviceLabel(inf.source)});
        note.title = wrap.title;
        head.appendChild(note);
    }
    wrap.appendChild(head);

    // 用下拉里实际生效的单位：值为空时 parsed.unit 是 ''，会误取「无单位」的 0~10 档，
    // 而界面明明显示 px；间距/宽度这类空值字段因此拖不动。
    var range = sizeRange(ctl.key, unitSel.value, ctl);
    var slider = document.createElement('input');
    slider.type = 'range';
    slider.className = 'wb-range';
    slider.min = String(range.min);
    slider.max = String(range.max);
    slider.step = String(range.step);
    slider.setAttribute('aria-label', label);

    var input = document.createElement('input');
    input.type = 'text';
    input.className = 'wb-size-value';
    // 非数字值（auto / calc() / var()）原样进文本框，滑块仍可用数字替换。
    input.value = parsed.num;
    input.setAttribute('aria-label', label);
    input.title = wbFormat(wbText('wbCtl046', '留空 = {label}'), {label: emptyLabel});
    slider.title = input.title;

    function clampSlider(n: number): number {
        return Math.min(range.max, Math.max(range.min, n));
    }
    // 空值时滑块从安全位置开始（约 30% 档位），而不是 0：
    // 之前空值滑块停在最左，一碰就写入 0px，容器直接被压没。
    function safePos(): number {
        var raw = input.value.trim();
        var n = Number(raw);
        if (raw !== '' && isFinite(n)) return clampSlider(n);
        var mid = range.min < 0 ? 0 : range.min + (range.max - range.min) * 0.3;
        return clampSlider(Number((Math.round(mid / range.step) * range.step).toFixed(2)));
    }
    function setFilled(v: boolean): void {
        filled = v;
        wrap.classList.toggle('is-auto', !v);
        input.placeholder = v ? '' : emptyLabel;
    }
    slider.value = String(safePos());
    setFilled(filled);

    function write(v: string): void { io.write(io.device, v); }

    var timer: ReturnType<typeof setTimeout> | null = null;
    function commitDebounced(v: string): void {
        if (timer) { clearTimeout(timer); timer = null; }
        timer = setTimeout(function () { timer = null; write(v); }, 120);
    }

    // 滑块：回填文本，120ms 防抖提交；松手立即提交。
    slider.addEventListener('input', function () {
        input.value = slider.value;
        setFilled(true);
        commitDebounced(slider.value + unitSel.value);
    });
    slider.addEventListener('change', function () {
        if (timer) { clearTimeout(timer); timer = null; }
        input.value = slider.value;
        setFilled(true);
        write(slider.value + unitSel.value);
    });

    // 文本：空值清空并回到自动；纯数字补单位；其余（auto / calc() / var()）原样写，绝不拼单位。
    //
    // 带单位的输入（如手打「16px」）要归一：单位只由右侧下拉决定，
    // 手输的单位会被丢弃并同步下拉 —— 否则同一个值会出现「框里写 2rem、下拉显示 px」
    // 这种自相矛盾的状态，下次拖滑块就按下拉的单位写回去了。
    input.addEventListener('change', function () {
        var v = input.value.trim();
        if (v === '') {
            write('');
            setFilled(false);
            slider.value = String(safePos());
            return;
        }
        var typed = v.match(/^(-?[0-9.]+)\s*([a-z%]+)$/i);
        if (typed) {
            var unit = typed[2].toLowerCase();
            if (units.indexOf(unit) >= 0) unitSel.value = unit;
            v = typed[1];
            input.value = v;
        }
        if (/^-?[0-9.]+$/.test(v)) {
            write(v + unitSel.value);
            slider.value = String(safePos());
            setFilled(true);
            return;
        }
        write(v);
        setFilled(true);
    });

    var convertUnitValue = function (val: number, fromUnit: string, toUnit: string): number {
        if (!Number.isFinite(val) || fromUnit === toUnit) { return val; }
        var isRootScale = function (u: string): boolean { return u === 'rem' || u === 'em'; };
        if (fromUnit === 'px' && isRootScale(toUnit)) {
            return Number((val / 16).toFixed(2));
        }
        if (isRootScale(fromUnit) && toUnit === 'px') {
            return Number((val * 16).toFixed(1));
        }
        return val;
    };

    unitSel.addEventListener('change', function () {
        var nextUnit = unitSel.value;
        var v = input.value.trim();
        var num = Number(v);
        if (v !== '' && /^-?[0-9.]+$/.test(v) && Number.isFinite(num)) {
            var converted = convertUnitValue(num, prevUnit, nextUnit);
            input.value = String(converted);
            input.classList.remove('is-unit-switched');
            void input.offsetWidth;
            input.classList.add('is-unit-switched');
            window.setTimeout(function () { input.classList.remove('is-unit-switched'); }, 320);
        }
        prevUnit = nextUnit;
        range = sizeRange(ctl.key, nextUnit, ctl);
        slider.min = String(range.min);
        slider.max = String(range.max);
        slider.step = String(range.step);
        slider.value = String(safePos());
        input.dataset.scrubMin = String(range.min);
        input.dataset.scrubMax = String(range.max);
        input.dataset.scrubStep = String(range.step);
        var cur = input.value.trim();
        if (cur !== '' && /^-?[0-9.]+$/.test(cur)) {
            write(cur + nextUnit);
            setFilled(true);
        }
    });

    var headCaption = head.querySelector('label');
    if (window.WBUI && window.WBUI.scrub) {
        window.WBUI.scrub.attach(input, {
            handle: headCaption,
            min: range.min,
            max: range.max,
            step: range.step,
            allowNonNumeric: true,
            fallback: safePos()
        });
    }
    if (window.WBUI && window.WBUI.vernier) {
        window.WBUI.vernier.attach(slider, {
            unit: function () { return unitSel.value; }
        });
    }

    var row = document.createElement('div');
    row.className = 'wb-size-row';
    row.appendChild(slider);
    row.appendChild(input);
    wrap.appendChild(row);
    ctx.panel.appendChild(wrap);
}

/** 三端尺寸：标签行带设备切换器，读写走各端。 */
export function responsiveSizeControl(
    ctx: ControlContext, label: string, path: string, ctl: Control, beforeWrite?: (device: Device, value: string) => void,
): void {
    var device = currentDevice(ctx);
    var hasValue = function (d: Device): boolean { return readResponsive(ctx, path, d) !== ''; };
    var switcher = deviceSwitcher(ctx, {
        hasValue: hasValue,
        onReset: function () {
            writeResponsive(ctx, path, device, '');
            if (ctx.self.syncInspector) ctx.self.syncInspector();
        },
    });
    buildSizeField(ctx, label, ctl, {
        device: device,
        read: function (d) { return readResponsive(ctx, path, d); },
        write: function (d, value) {
            // 回调在写值前跑：与尺寸值同一次 commit 落盘与重渲染（容器版心顺带开居中）。
            if (beforeWrite) beforeWrite(d, value);
            writeResponsive(ctx, path, d, value);
        },
    }, switcher);
}

/** 三端数值控件（网格列数等）：滑块 + 数字输入，写数字。 */
export function responsiveNumberField(
    ctx: ControlContext, label: string, path: string,
    opts: { min?: number; max?: number; step?: number; onChange?: (device: Device, value: number | null) => void },
): void {
    var min = opts.min == null ? 1 : opts.min;
    var max = opts.max == null ? 12 : opts.max;
    var step = opts.step == null ? 1 : opts.step;
    var device = currentDevice(ctx);
    var raw = readResponsive(ctx, path, device);
    var cur = raw === '' ? '' : Number(raw);

    var wrap = document.createElement('div');
    wrap.className = 'wb-field';
    wrap.appendChild(fieldHead(ctx, label, deviceSwitcher(ctx, {
        hasValue: function (d) { return readResponsive(ctx, path, d) !== ''; },
        // 整数三端不能写空串：清除即删掉该端键。
        onReset: function () {
            writeResponsiveNumber(ctx, path, device, null);
            if (opts.onChange) opts.onChange(device, null);
            if (ctx.self.syncInspector) ctx.self.syncInspector();
        },
    })));

    var slider = document.createElement('input');
    slider.type = 'range';
    slider.className = 'wb-range';
    slider.min = String(min);
    slider.max = String(max);
    slider.step = String(step);
    slider.setAttribute('aria-label', label);
    slider.value = String(cur === '' || !isFinite(cur as number) ? min : Math.min(max, Math.max(min, cur as number)));

    var input = document.createElement('input');
    input.type = 'number';
    input.className = 'wb-size-value';
    input.min = String(min);
    input.max = String(max);
    input.step = String(step);
    input.value = cur === '' || !isFinite(cur as number) ? '' : String(cur);
    input.setAttribute('aria-label', label);

    var timer: ReturnType<typeof setTimeout> | null = null;
    function write(v: number | null): void {
        writeResponsiveNumber(ctx, path, device, v);
        if (opts.onChange) opts.onChange(device, v);
    }
    function flush(v: number, delay: number): void {
        if (timer) { clearTimeout(timer); timer = null; }
        timer = setTimeout(function () { timer = null; write(v); }, delay);
    }
    slider.addEventListener('input', function () {
        var n = Number(slider.value);
        input.value = slider.value;
        flush(n, 120);
    });
    slider.addEventListener('change', function () {
        if (timer) { clearTimeout(timer); timer = null; }
        write(Number(slider.value));
    });
    input.addEventListener('change', function () {
        if (input.value === '') { write(null); return; }
        var n = Number(input.value);
        if (!isFinite(n)) return;
        var clamped = Math.min(max, Math.max(min, n));
        slider.value = String(clamped);
        write(clamped);
    });

    var row = document.createElement('div');
    row.className = 'wb-size-row';
    row.appendChild(slider);
    row.appendChild(input);
    wrap.appendChild(row);
    ctx.panel.appendChild(wrap);
}

/**
 * 三端分段控件：非桌面端额外提供「继承」（空值）。
 *
 * 放不下一行时自动退回下拉 —— 与 schema 字段同一套预算（segmentFriendly），
 * 否则「主轴分布」这类 6 项、按钮总宽 247px 的字段会挤成两行，
 * 比下拉更难扫读。
 */
export function responsiveSegmentField(
    ctx: ControlContext, label: string, path: string, choices: Array<[string, string]>, after?: () => void,
): void {
    var device = currentDevice(ctx);
    var list = choices.slice();
    var inherit = device !== 'desktop' && !list.some(function (c) { return c[0] === ''; });
    if (inherit) list.unshift(['', wbText('wbCtl035', '继承')]);
    if (!segmentFriendly(list)) { responsiveSelectField(ctx, label, path, list); return; }
    var wrap = document.createElement('div');
    wrap.className = 'wb-field wb-field-seg';
    wrap.appendChild(fieldHead(ctx, label, deviceSwitcher(ctx, {
        hasValue: function (d) { return readResponsive(ctx, path, d) !== ''; },
        onReset: function () { writeResponsive(ctx, path, device, ''); if (ctx.self.syncInspector) ctx.self.syncInspector(); },
    })));

    var seg = document.createElement('div');
    seg.className = 'wb-seg';
    var current = readResponsive(ctx, path, device);
    var buttons: HTMLButtonElement[] = [];
    list.forEach(function (ch) {
        var b = document.createElement('button');
        b.type = 'button';
        b.className = 'wb-seg-btn';
        b.textContent = ch[1];
        b.title = ch[0];
        if (ch[0] === current) b.classList.add('is-active');
        b.addEventListener('click', function () {
            writeResponsive(ctx, path, device, ch[0]);
            buttons.forEach(function (x) { x.classList.toggle('is-active', x === b); });
            if (after) after();
        });
        buttons.push(b);
        seg.appendChild(b);
    });
    wrap.appendChild(seg);
    ctx.panel.appendChild(wrap);
}

/** 三端下拉：按当前设备读写对象形状。 */
export function responsiveSelectField(
    ctx: ControlContext, label: string, path: string, options: Array<[string, string]>,
    onChange?: (device: Device, value: string) => void,
): void {
    var device = currentDevice(ctx);
    var wrap = document.createElement('div');
    wrap.className = 'wb-field';
    wrap.appendChild(fieldHead(ctx, label, deviceSwitcher(ctx, {
        hasValue: function (d) { return readResponsive(ctx, path, d) !== ''; },
        onReset: function () {
            writeResponsive(ctx, path, device, '');
            if (onChange) onChange(device, '');
            if (ctx.self.syncInspector) ctx.self.syncInspector();
        },
    })));
    wrap.appendChild(window.WBUI.select.create(options, path.startsWith("props.advanced.")?effective(get(ctx,path),device):readResponsive(ctx, path, device), {
        key: path, label: label,
        onChange: function (v) {
            writeResponsive(ctx, path, device, v);
            if (onChange) onChange(device, v);
        },
    }).root);
    ctx.panel.appendChild(wrap);
}

/** 三端媒体：按当前设备读写单张图片。 */
export function responsiveMediaField(ctx: ControlContext, label: string, path: string): void {
    var device = currentDevice(ctx);
    var wrap = document.createElement('div');
    wrap.className = 'wb-field wb-field-media';
    wrap.appendChild(fieldHead(ctx, label, deviceSwitcher(ctx, {
        hasValue: function (d) { return readResponsive(ctx, path, d) !== ''; },
        onReset: function () { writeResponsive(ctx, path, device, ''); if (ctx.self.syncInspector) ctx.self.syncInspector(); },
    })));

    var current = readResponsive(ctx, path, device);
    var header = document.createElement('div');
    header.className = 'wb-media-header';
    var box = document.createElement('button');
    box.type = 'button'; box.className = 'wb-media-field';
    box.setAttribute('aria-label', wbFormat(wbText('wbCtl047', '从媒体库选择：{label}'), {label: label}));
    var img = document.createElement('img'); img.alt = '';
    box.appendChild(img);
    var info = document.createElement('div'); info.className = 'wb-media-info';
    var name = document.createElement('span'); name.className = 'wb-media-name';
    var row = document.createElement('div'); row.className = 'wb-media-row';
    var pick = document.createElement('button');
    pick.type = 'button'; pick.className = 'wb-btn wb-btn-secondary wb-btn-sm'; pick.textContent = wbText('wbCtl048', '媒体库');
    var clear = document.createElement('button');
    clear.type = 'button'; clear.className = 'wb-btn wb-btn-ghost wb-btn-sm'; clear.textContent = wbText('wbCtl049', '清除');
    row.appendChild(pick); row.appendChild(clear);
    info.appendChild(name); info.appendChild(row);
    header.appendChild(box); header.appendChild(info);
    wrap.appendChild(header);
    var ext = document.createElement('input');
    ext.type = 'url'; ext.placeholder = wbText('wbCtl050', '完整媒体地址（https://…）');
    ext.setAttribute('aria-label', wbFormat(wbText('wbCtl051', '{label}完整地址'), {label: label}));
    ext.value = current;
    wrap.appendChild(ext);

    function preview(url: string): void {
        var src = url ? (normalizeAssetURL(url) || url) : '';
        if (src) {
            img.src = src; img.classList.remove('is-empty'); box.classList.add('has-image');
        } else {
            img.removeAttribute('src'); img.classList.add('is-empty'); box.classList.remove('has-image');
        }
        var filename = '';
        if (src) {
            try { filename = decodeURIComponent(new URL(src, typeof window !== 'undefined' && window.location ? window.location.origin : 'https://example.invalid').pathname.split('/').pop() || ''); } catch (e) { /* 未选资源 */ }
        }
        name.textContent = filename || wbText('wbCtl052', '尚未选择媒体'); name.title = src || '';
        clear.disabled = !src;
    }
    function apply(rawUrl: unknown): void {
        var trimmed = typeof rawUrl === 'string' ? rawUrl.trim() : '';
        var url = trimmed ? (normalizeAssetURL(trimmed) || (/^\/static\/[A-Za-z0-9./_-]+$/.test(trimmed) ? trimmed : '')) : '';
        if (trimmed && !url) {
            ext.setCustomValidity(wbText('wbCtl053', '请填写有效的完整 HTTP(S) 媒体地址'));
            ext.reportValidity();
            return;
        }
        ext.setCustomValidity('');
        writeResponsive(ctx, path, device, url);
        ext.value = url; preview(url);
    }
    function choose(): void {
        ctx.self.openMediaPicker!(function (url) { apply(url); });
    }
    box.addEventListener('click', choose);
    pick.addEventListener('click', choose);
    clear.addEventListener('click', function () { apply(''); });
    ext.addEventListener('input', function () { ext.setCustomValidity(''); });
    ext.addEventListener('change', function () { apply(ext.value.trim()); });
    preview(current);
    ctx.panel.appendChild(wrap);
}

/** 读当前设备的图集列表（兼容旧的裸数组：视为桌面）。 */
export function readResponsiveList(ctx: ControlContext, path: string, device: Device): string[] {
    var cur = get(ctx, path);
    if (Array.isArray(cur)) return device === 'desktop' ? (cur as string[]) : [];
    if (cur && typeof cur === 'object') {
        var v = (cur as Record<string, unknown>)[device];
        return Array.isArray(v) ? (v as string[]) : [];
    }
    return [];
}

/** 写当前设备的图集列表：空列表删键；旧裸数组迁移成对象。 */
export function writeResponsiveList(ctx: ControlContext, path: string, device: Device, list: string[]): void {
    var cur = get(ctx, path);
    var obj: Record<string, unknown> = {};
    if (Array.isArray(cur)) {
        if ((cur as string[]).length) obj.desktop = cur;
    } else if (cur && typeof cur === 'object') {
        (['desktop', 'tablet', 'mobile'] as Device[]).forEach(function (d) {
            var v = (cur as Record<string, unknown>)[d];
            if (Array.isArray(v) && (v as string[]).length) obj[d] = v;
        });
    }
    if (list.length) obj[device] = list;
    else delete obj[device];
    commit(ctx, path, obj);
}

/** 三端图集：当前设备的图片列表，添加/移除只改当前设备。 */
export function responsiveMediaListField(ctx: ControlContext, label: string, path: string): void {
    var device = currentDevice(ctx);
    var wrap = document.createElement('div');
    wrap.className = 'wb-field';
    wrap.appendChild(fieldHead(ctx, label, deviceSwitcher(ctx, {
        hasValue: function (d) { return readResponsiveList(ctx, path, d).length > 0; },
        onReset: function () { writeResponsiveList(ctx, path, device, []); if (ctx.self.syncInspector) ctx.self.syncInspector(); },
    })));

    var list = readResponsiveList(ctx, path, device);
    var box = document.createElement('div');
    box.className = 'wb-medialist';
    list.forEach(function (url, idx) {
        var row = document.createElement('div'); row.className = 'wb-medialist-row';
        var thumb = document.createElement('img');
        thumb.className = 'wb-medialist-thumb'; thumb.alt = '';
        thumb.src = normalizeAssetURL(url) || url;
        var del = document.createElement('button');
        del.type = 'button'; del.className = 'wb-btn wb-btn-ghost wb-btn-sm'; del.textContent = wbText('wbCtl054', '移除');
        del.addEventListener('click', function () {
            var next = readResponsiveList(ctx, path, device).slice();
            next.splice(idx, 1);
            writeResponsiveList(ctx, path, device, next);
            if (ctx.self.syncInspector) ctx.self.syncInspector();
        });
        row.appendChild(thumb); row.appendChild(del); box.appendChild(row);
    });
    var add = document.createElement('button');
    add.type = 'button'; add.className = 'wb-btn wb-btn-secondary wb-btn-sm'; add.textContent = wbText('wbCtl055', '+ 添加图片');
    add.addEventListener('click', function () {
        ctx.self.openMediaPicker!(function (url) {
            var next = readResponsiveList(ctx, path, device).slice();
            next.push(url);
            writeResponsiveList(ctx, path, device, next);
            if (ctx.self.syncInspector) ctx.self.syncInspector();
        });
    });
    box.appendChild(add);
    wrap.appendChild(box);
    ctx.panel.appendChild(wrap);
}
