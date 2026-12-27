// editor/methods/controls/gradient.ts — 渐变背景可视化控件。
//
// 数据仍是 CSS 渐变字符串（Responsive 三端），这里负责解析成「类型 + 角度 + 色标」，
// 让作者用滑块和取色器直接调，而不是手写 CSS；识别不了的复杂值回退到文本输入。

import { wbColorPicker } from '../../core.js';
import type { ColorPickerOptions } from '../../core.ts';
import type { ControlContext } from './base.ts';
import type { Device } from '../../instance.ts';
import { currentDevice, deviceSwitcher, fieldHead, readResponsive, writeResponsive } from './responsive.js';
import { wbText, wbFormat } from '../../i18n.js';

interface GradientStop {
    color: string;
    pos: number | null;
}

interface GradientModel {
    kind: 'linear' | 'radial';
    angle: number | null;
    stops: GradientStop[];
}

/** 选中「渐变」但还没设值时写入的默认双色渐变。 */
export var DEFAULT_GRADIENT = 'linear-gradient(180deg, #2563eb 0%, #ffffff 100%)';

/** 按顶层逗号切分，忽略颜色函数里的逗号。 */
function splitTopLevel(s: string): string[] {
    var out: string[] = [], depth = 0, cur = '';
    for (var i = 0; i < s.length; i++) {
        var ch = s.charAt(i);
        if (ch === '(') depth++;
        else if (ch === ')') depth--;
        if (ch === ',' && depth === 0) {
            if (cur.trim()) out.push(cur.trim());
            cur = '';
        } else {
            cur += ch;
        }
    }
    if (cur.trim()) out.push(cur.trim());
    return out;
}

var TO_ANGLE: Record<string, number> = {
    'to top': 0, 'to top right': 45, 'to right': 90, 'to bottom right': 135,
    'to bottom': 180, 'to bottom left': 225, 'to left': 270, 'to top left': 315,
};

/** 把 linear/radial 渐变解析为可视化模型；不支持的值返回 null（走文本兜底）。 */
export function parseGradient(raw: string): GradientModel | null {
    var m = String(raw || '').trim().match(/^(linear|radial)-gradient\s*\(([\s\S]*)\)$/i);
    if (!m) return null;
    var kind: 'linear' | 'radial' = m[1].toLowerCase() === 'linear' ? 'linear' : 'radial';
    var parts = splitTopLevel(m[2]);
    if (parts.length < 2) return null;
    var angle: number | null = null;
    if (kind === 'linear') {
        var first = parts[0].toLowerCase().trim();
        var ang = first.match(/^(-?[0-9.]+)deg$/);
        if (ang) {
            angle = Number(ang[1]);
            parts.shift();
        } else if (TO_ANGLE[first] != null) {
            angle = TO_ANGLE[first];
            parts.shift();
        } else if (/^to /.test(first)) {
            return null;
        }
    } else {
        var head = parts[0].toLowerCase().trim();
        if (/^(circle|ellipse|closest|farthest|at )/.test(head)) parts.shift();
    }
    if (parts.length < 2 || parts.length > 8) return null;
    var stops: GradientStop[] = [];
    for (var i = 0; i < parts.length; i++) {
        var p = parts[i];
        var pm = p.match(/\s(-?[0-9.]+)%$/);
        var color = p, pos: number | null = null;
        if (pm && pm.index != null) {
            pos = Number(pm[1]);
            color = p.slice(0, pm.index).trim();
        }
        if (!color) return null;
        stops.push({ color: color, pos: pos });
    }
    return stops.length >= 2 ? { kind: kind, angle: angle, stops: stops } : null;
}

/** 模型 → 规范 CSS。位置留空的色标按序号均匀分布。 */
export function serializeGradient(model: GradientModel): string {
    var n = model.stops.length;
    var stops = model.stops.map(function (s, i) {
        var pos = s.pos == null ? Math.round(i * 100 / Math.max(1, n - 1)) : Math.round(s.pos);
        return s.color + ' ' + pos + '%';
    }).join(', ');
    if (model.kind === 'linear') {
        return 'linear-gradient(' + Math.round(model.angle == null ? 180 : model.angle) + 'deg, ' + stops + ')';
    }
    return 'radial-gradient(circle at center, ' + stops + ')';
}

/** 数字 + 滑块 + 单位后缀：渐变角度/色标位置共用。 */
function numberRow(
    wrap: HTMLElement, label: string, value: number, min: number, max: number, step: number,
    suffix: string, onChange: (v: number, final: boolean) => void,
): void {
    var row = document.createElement('div');
    row.className = 'wb-gradient-num';
    var cap = document.createElement('span');
    cap.className = 'wb-gradient-num-label';
    cap.textContent = label;
    var range = document.createElement('input');
    range.type = 'range'; range.className = 'wb-range';
    range.min = String(min); range.max = String(max); range.step = String(step);
    range.value = String(value);
    range.setAttribute('aria-label', label);
    var num = document.createElement('input');
    num.type = 'number'; num.className = 'wb-size-value form-input form-input--sm';
    num.min = String(min); num.max = String(max); num.step = String(step);
    num.value = String(Math.round(value));
    num.setAttribute('aria-label', label);
    var unit = document.createElement('span');
    unit.className = 'wb-range-suffix';
    unit.textContent = suffix;
    var timer: ReturnType<typeof setTimeout> | null = null;
    function emit(v: number, final: boolean): void {
        if (timer) { clearTimeout(timer); timer = null; }
        if (final) { onChange(v, true); return; }
        timer = setTimeout(function () { timer = null; onChange(v, false); }, 150);
    }
    range.addEventListener('input', function () {
        num.value = range.value;
        emit(Number(range.value), false);
    });
    range.addEventListener('change', function () { emit(Number(range.value), true); });
    num.addEventListener('change', function () {
        var v = Number(num.value);
        if (!isFinite(v)) { num.value = range.value; return; }
        v = Math.min(max, Math.max(min, v));
        num.value = String(v); range.value = String(v);
        emit(v, true);
    });
    row.appendChild(cap); row.appendChild(range); row.appendChild(num); row.appendChild(unit);
    wrap.appendChild(row);
}

/**
 * responsiveGradientField 三端渐变控件：类型、角度、色标颜色与位置都可直接调，
 * 预览条实时显示。无法识别的渐变回退到文本编辑。
 */
export function responsiveGradientField(ctx: ControlContext, label: string, path: string): void {
    var device = currentDevice(ctx);
    var wrap = document.createElement('div');
    wrap.className = 'wb-field';
    var hasValue = function (d: Device): boolean { return readResponsive(ctx, path, d) !== ''; };
    wrap.appendChild(fieldHead(ctx, label, deviceSwitcher(ctx, {
        hasValue: hasValue,
        onReset: function () {
            writeResponsive(ctx, path, device, '');
            if (ctx.self.syncInspector) ctx.self.syncInspector();
        },
    })));

    var raw = readResponsive(ctx, path, device);
    var model = parseGradient(raw);
    // 空值是「还没设置」，给一个可调的双色默认值；只有非空且识别不了才回退文本。
    if (!model && raw.trim() === '') {
        model = { kind: 'linear', angle: 180, stops: [{ color: '#2563eb', pos: 0 }, { color: '#ffffff', pos: 100 }] };
    }
    if (!model) {
        var input = document.createElement('input');
        input.className = 'form-input form-input--sm';
        input.type = 'text';
        input.placeholder = 'linear-gradient(180deg, #000000 0%, #ffffff 100%)';
        input.value = raw;
        input.addEventListener('change', function () {
            writeResponsive(ctx, path, device, input.value.trim());
        });
        var hint = document.createElement('div');
        hint.className = 'wb-field-hint';
        hint.textContent = wbText('wbWid290', '未识别为线性/径向渐变，可直接编辑 CSS');
        wrap.appendChild(input);
        wrap.appendChild(hint);
        ctx.panel.appendChild(wrap);
        return;
    }

    var body = document.createElement('div');
    wrap.appendChild(body);
    ctx.panel.appendChild(wrap);

    var timer: ReturnType<typeof setTimeout> | null = null;
    function commit(final: boolean): void {
        if (timer) { clearTimeout(timer); timer = null; }
        if (final) { writeResponsive(ctx, path, device, serializeGradient(model!)); return; }
        timer = setTimeout(function () { timer = null; writeResponsive(ctx, path, device, serializeGradient(model!)); }, 150);
    }

    var preview: HTMLElement | null = null;
    function refreshPreview(): void {
        if (preview) preview.style.backgroundImage = serializeGradient(model!);
    }

    function render(): void {
        body.innerHTML = '';
        preview = document.createElement('div');
        preview.className = 'wb-gradient-preview';
        refreshPreview();
        body.appendChild(preview);

        // 类型：线性 / 径向
        var typeRow = document.createElement('div');
        typeRow.className = 'wb-gradient-type';
        var typeCap = document.createElement('span');
        typeCap.className = 'wb-gradient-num-label';
        typeCap.textContent = wbText('wbWid291', '类型');
        typeRow.appendChild(typeCap);
        var seg = document.createElement('div');
        seg.className = 'wb-seg';
        (['linear', 'radial'] as Array<'linear' | 'radial'>).forEach(function (kind) {
            var b = document.createElement('button');
            b.type = 'button';
            b.className = 'wb-seg-btn' + (model!.kind === kind ? ' is-active' : '');
            b.textContent = kind === 'linear' ? wbText('wbWid292', '线性') : wbText('wbWid293', '径向');
            b.addEventListener('click', function () {
                model!.kind = kind;
                render();
                commit(true);
            });
            seg.appendChild(b);
        });
        typeRow.appendChild(seg);
        body.appendChild(typeRow);

        if (model!.kind === 'linear') {
            numberRow(body, wbText('wbWid294', '角度'), model!.angle == null ? 180 : model!.angle, 0, 360, 1, 'deg', function (v, final) {
                model!.angle = v;
                refreshPreview();
                commit(final);
            });
        }

        model!.stops.forEach(function (stop, idx) {
            var block = document.createElement('div');
            block.className = 'wb-gradient-stop';
            var cap = document.createElement('div');
            cap.className = 'wb-gradient-stop-head';
            var title = document.createElement('span');
            title.className = 'wb-gradient-num-label';
            title.textContent = wbFormat(wbText('wbWid295', '色标 {num}'), { num: idx + 1 });
            cap.appendChild(title);
            if (model!.stops.length > 2) {
                var del = document.createElement('button');
                del.type = 'button';
                del.className = 'wb-btn wb-btn-ghost wb-btn-sm';
                del.textContent = wbText('wbWid286', '移除');
                del.addEventListener('click', function () {
                    model!.stops.splice(idx, 1);
                    render();
                    commit(true);
                });
                cap.appendChild(del);
            }
            block.appendChild(cap);

            var ctl: ColorPickerOptions = {
                value: stop.color,
                onInput: function (v, final) {
                    stop.color = v;
                    refreshPreview();
                    commit(final);
                },
            };
            block.appendChild(wbColorPicker(ctl));

            var defaultPos = Math.round(idx * 100 / Math.max(1, model!.stops.length - 1));
            numberRow(block, wbText('wbWid296', '位置'), stop.pos == null ? defaultPos : stop.pos, 0, 100, 1, '%', function (v, final) {
                stop.pos = v;
                refreshPreview();
                commit(final);
            });
            body.appendChild(block);
        });

        if (model!.stops.length < 8) {
            var add = document.createElement('button');
            add.type = 'button';
            add.className = 'wb-btn wb-btn-secondary wb-btn-sm';
            add.textContent = wbText('wbWid297', '+ 添加色标');
            add.addEventListener('click', function () {
                var last = model!.stops[model!.stops.length - 1];
                model!.stops.push({ color: last.color, pos: null });
                render();
                commit(true);
            });
            body.appendChild(add);
        }
    }

    render();
}
