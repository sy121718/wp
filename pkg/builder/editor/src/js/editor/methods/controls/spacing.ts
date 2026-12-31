import { effective, effectiveWithSource } from '../../geometry.js';
// editor/methods/controls/spacing.js — 间距/尺寸/响应式数值控件（从 methods/inspector.js 提取）。

import { wbColorPicker } from '../../core.js';
import { wbText, wbFormat } from '../../i18n.js';
import type { ColorPickerOptions } from '../../core.ts';
import { commit, get, iconInto } from './base.js';
import type { ControlContext } from './base.ts';
import type { Control } from '../../contracts.ts';
import type { Device } from '../../instance.ts';
import { buildSizeField, currentDevice, deviceSwitcher, fieldHead, readResponsive, writeResponsive } from './responsive.js';

export interface UnitInputOptions {
    placeholder?: string;
    hint?: string;
    inherited?: boolean;
    onChange?: (val: string) => void;
}

var DEV_HINT: Record<Device, string> = { desktop: '桌面', tablet: '平板 768px', mobile: '手机 375px' };

// 单位值输入：解析 "16px" -> 值+单位；紧凑一行。
export function unitInput(ctx: ControlContext, label: string, path: string, units?: string[], opts?: UnitInputOptions): void {
    units = units || ['px', '%', 'em', 'rem', 'vw'];
    var wrap = document.createElement('div'); wrap.className = 'wb-field wb-field-unit';
    var caption = document.createElement('label'); caption.textContent = label; wrap.appendChild(caption);
    var row = document.createElement('div'); row.className = 'wb-unit-row';
    var input = document.createElement('input'); input.type = 'text'; input.className = 'wb-unit-value form-input form-input--sm';
    var unitSel = document.createElement('select'); unitSel.className = 'wb-unit-select form-select form-select--compact';
    // 保留原生下拉：单位选择器与 spacing 控件直接联动（值/单位分开回写），
    // 基座下拉会把它换成自绘触发器，联动就会打架 —— 显式声明「这个不要接管」。
    unitSel.setAttribute('data-wb-native', '');
    units.forEach(function (u) {
        var o = document.createElement('option'); o.value = u; o.textContent = u; unitSel.appendChild(o);
    });
    var raw = get(ctx, path) == null ? '' : String(get(ctx, path)).trim();
    var m = raw.match(/^(-?[0-9.]+)\s*([a-z%]+)$/i);
    input.value = m ? m[1] : (raw && !m ? raw : '');
    if (m) unitSel.value = m[2].toLowerCase(); else unitSel.value = units[0];
    if (opts && opts.placeholder && raw === '') input.placeholder = opts.placeholder;
    if (opts && opts.inherited && raw === '') {
        wrap.classList.add('is-inherited');
        if (opts.hint) wrap.title = opts.hint;
    }
    function push() {
        var v = input.value.trim();
        var out = v === '' ? '' : (/^-?[0-9.]+$/.test(v) ? v + unitSel.value : v);
        commit(ctx, path, out);
        wrap.classList.toggle('is-inherited', !!(opts && opts.inherited && v === ''));
        if (opts && opts.onChange) opts.onChange(out);
    }
    input.addEventListener('change', push);
    unitSel.addEventListener('change', function () { if (input.value.trim() !== '') push(); });
    row.appendChild(input); row.appendChild(unitSel); wrap.appendChild(row); ctx.panel.appendChild(wrap);
}

// dimensionControl 数值+单位：滑块 + 数字 + 单位（与 rsize 共用同一内部实现）。
export function dimensionControl(ctx: ControlContext, label: string, path: string, ctl: Control): void {
    if (ctx.node.type === 'core.productList' && ctl.key === 'gap') {
        // --sky-space-7 由站点主题决定，组件的 CSS 兜底像素不一定生效。
        ctl = {...ctl, default: wbText('wbOptTheme','随主题')};
    } else if (ctx.node.type === 'core.articleList' && ctl.key === 'gap') {
        const p = ctx.node.props || {};
        const max = Math.max(Number(p.perViewDesktop) || 3, Number(p.perViewTablet) || 0, Number(p.perViewMobile) || 0);
        ctl = {...ctl, default: max === 1 ? '0px' : '16px'};
    }
    buildSizeField(ctx, label, ctl, {
        device: 'desktop',
        read: function () { var v = get(ctx, path); return v == null ? '' : String(v).trim(); },
        write: function (_d, value) { commit(ctx, path, value); },
    });
}

// marginControl 四向边距：上右下左 + 联动 + 单位。
export function marginControl(ctx: ControlContext, label: string, path: string, ctl: Control): void {
    var wrap = document.createElement('div'); wrap.className = 'wb-field';
    var caption = document.createElement('label'); caption.textContent = label; wrap.appendChild(caption);
    var unit = ctl.unit || 'px';
    var sides: Array<[string, string]> = [['top', wbText('wbCtl019', '上')], ['right', wbText('wbCtl020', '右')], ['bottom', wbText('wbCtl021', '下')], ['left', wbText('wbCtl022', '左')]];
    var raw = get(ctx, path) == null ? '' : String(get(ctx, path)).trim();
    // 支持简写：拆成四边或联动值。
    var linked = '';
    var m = raw.match(/^([0-9.]+)(px|em|rem|%|vw)?$/);
    if (m) linked = m[1] + (m[2] || unit);
    var row = document.createElement('div'); row.className = 'wb-margin-row';
    var inputs: Record<string, HTMLInputElement> = {};
    var linkBtn = document.createElement('button'); linkBtn.type='button';
    linkBtn.className = 'btn btn-ghost btn-icon wb-margin-link' + (linked ? ' is-on' : '');
    iconInto(linkBtn, 'link', wbText('wbCtl015', '链'));
    linkBtn.title = wbText('wbCtl023', '四边联动');
    sides.forEach(function (sd) {
        var box = document.createElement('div'); box.className='wb-margin-side';
        var lb = document.createElement('span'); lb.textContent = sd[1];
        var inp = document.createElement('input');
        inp.className = 'form-input form-input--sm'; inp.type='text'; inp.placeholder='—';
        inp.value = linked ? '' : (function () { var mm = raw.match(new RegExp(sd[0] + ':([^;]+)')); return mm ? mm[1] : ''; })();
        inp.addEventListener('change', function () {
            var vals = sides.map(function (sd2) { return inputs[sd2[0]].value.trim(); });
            var all = vals.every(function (v) { return v === '' || v === vals[0]; });
            if (all && vals[0] !== '') { commit(ctx, path, vals[0]); }
            else { commit(ctx, path, sides.map(function (sd2, i) { return inputs[sd2[0]].value.trim() ? sd2[0] + ':' + inputs[sd2[0]].value.trim() : (vals[0] ? sd2[0] + ':' + vals[0] : ''); }).filter(Boolean).join(';')); }
        });
        box.appendChild(lb); box.appendChild(inp);
        inputs[sd[0]] = inp;
        row.appendChild(box);
    });
    // 联动值输入（四边一致）。
    var linkedInput = document.createElement('input'); linkedInput.type='text';
    linkedInput.className='wb-margin-linked form-input form-input--sm'; linkedInput.placeholder=wbText('wbCtl024', '四边统一（如 16px）');
    linkedInput.value = linked;
    linkedInput.addEventListener('change', function(){ commit(ctx, path, linkedInput.value.trim()); });
    row.appendChild(linkBtn);
    wrap.appendChild(row);
    ctx.panel.appendChild(wrap);
    var lw = document.createElement('div'); lw.className='wb-margin-linked-row';
    lw.appendChild(linkedInput);
    wrap.appendChild(lw);
}

// spacingControl 三端 × 四向间距（后端 ResponsiveSpacing：{desktop:{top,right,bottom,left}, tablet, mobile}）。
export function spacingControl(ctx: ControlContext, label: string, path: string, ctl: Control): void {
    var wrap = document.createElement('div'); wrap.className = 'wb-field';
    var device = currentDevice(ctx);
    var hasValue = function (d: string): boolean {
        return ['top', 'right', 'bottom', 'left'].some(function (side) {
            var v = get(ctx, path + '.' + d + '.' + side);
            return v != null && String(v) !== '';
        });
    };
    var SIDES = [['top', wbText('wbCtl019', '上')], ['right', wbText('wbCtl020', '右')], ['bottom', wbText('wbCtl021', '下')], ['left', wbText('wbCtl022', '左')]];
    var linked = true;   // 默认联动（WP 式），点联动按钮解除

    // 单位下拉：四边共用。单位只由它决定 —— 输入框里手打的单位会同步到它、
    // 框里只留数字，否则「框里 2rem、下拉 px」这种状态下次改动就按下拉写回去。
    var units = ctl.unit ? [ctl.unit] : ['px', '%', 'em', 'rem', 'vw', 'vh'];
    var unitSel = document.createElement('select');
    unitSel.className = 'wb-unit-select form-select form-select--compact';
    unitSel.setAttribute('data-wb-native', '');
    unitSel.setAttribute('aria-label', wbText('wbCtl025', '单位'));
    units.forEach(function (u) {
        var o = document.createElement('option'); o.value = u; o.textContent = u;
        unitSel.appendChild(o);
    });

    var head = fieldHead(ctx, label, deviceSwitcher(ctx, {
        hasValue: hasValue,
        onReset: function () {
            // 单次提交整端对象，避免产生 4 条撤销历史记录。
            commit(ctx, path + '.' + device, { top: '', right: '', bottom: '', left: '' });
            wrap.classList.remove('is-modified');
            wrap.dataset.valueState = 'inherited';
            if (ctx.self.syncInspector) ctx.self.syncInspector();
        },
    }));
    head.appendChild(unitSel);
    wrap.appendChild(head);
    wrap.classList.toggle('is-modified', hasValue(device));
    wrap.dataset.valueState = hasValue(device) ? 'override' : 'inherited';

    var body = document.createElement('div');
    wrap.appendChild(body);

    function readSide(side: string): string {
        var v = get(ctx, path + '.' + device + '.' + side);
        return v == null ? '' : String(v);
    }
    function writeSide(side: string, val: string): void {
        commit(ctx, path + '.' + device + '.' + side, val);
    }
    function render(): void {
        body.innerHTML = '';
        // WP 式：四向框与联动锁同一行；单位由输入框右侧的下拉统一决定。
        var linkBtn = document.createElement('button'); linkBtn.type = 'button';
        linkBtn.className = 'btn btn-ghost btn-icon wb-margin-link' + (linked ? ' is-on' : '');
        iconInto(linkBtn, linked ? 'link' : 'unlink', linked ? wbText('wbCtl015', '链') : wbText('wbCtl016', '断'));
        linkBtn.title = linked ? wbText('wbCtl026', '已联动：四向一起改') : wbText('wbCtl027', '未联动：四向独立');
        linkBtn.addEventListener('click', function () { linked = !linked; render(); });

        var row = document.createElement('div'); row.className = 'wb-margin-row';
        SIDES.forEach(function (sd) {
            var box = document.createElement('div'); box.className = 'wb-margin-side';
            var lb = document.createElement('span'); lb.textContent = sd[1];
            var inp = document.createElement('input');
            inp.className = 'form-input form-input--sm'; inp.type = 'text'; inp.placeholder = '—';
            var raw = readSide(sd[0]);
            var m = raw.match(/^(-?[0-9.]+)\s*([a-z%]*)$/i);
            // 只取数值：单位归下拉，值里残留的单位不会再显示在框里。
            inp.value = m ? m[1] : raw;
            if (m && m[2] && units.indexOf(m[2]) >= 0) unitSel.value = m[2];
            var syncSideState = function (valStr: string): void {
                var s = valStr.trim();
                inp.dataset.valueState = s === '' ? 'inherited' : (parseFloat(s) === 0 && /^-?0(?:\.0+)?$/.test(s) ? 'zero' : 'override');
            };
            syncSideState(inp.value);
            if (typeof window !== 'undefined' && window.WBUI && window.WBUI.scrub) {
                window.WBUI.scrub.attach(inp, {
                    handle: lb,
                    min: -200,
                    max: 600,
                    step: 1,
                    allowNonNumeric: true,
                    fallback: 0
                });
            }
            inp.addEventListener('change', function () {
                if (ctx.self.selectedId !== ctx.node.id) return;
                var val = inp.value.trim();
                // 输入中允许合法未完成态（如 "-"、"12."），不强置为 0。
                if (val === '-' || val === '.' || val === '-.') return;
                // 框里只留数字：手打的单位交给下拉，并让下拉跟着变 —— 直接丢弃会
                // 把「2rem」写成「2px」，静默缩小 16 倍。
                var typed = val.match(/^(-?[0-9.]+)\s*([a-z%]+)$/i);
                if (typed) {
                    val = typed[1];
                    inp.value = val;
                    if (units.indexOf(typed[2].toLowerCase()) >= 0) unitSel.value = typed[2].toLowerCase();
                }
                var full = val === '' ? '' : val + unitSel.value;
                if (linked) {
                    // 联动四向合并为一条语义历史记录。
                    commit(ctx, path + '.' + device, { top: full, right: full, bottom: full, left: full });
                } else {
                    writeSide(sd[0], full);
                }
                syncSideState(val);
                var modified = hasValue(device);
                wrap.classList.toggle('is-modified', modified);
                wrap.dataset.valueState = modified ? 'override' : 'inherited';
            });
            box.appendChild(lb); box.appendChild(inp);
            row.appendChild(box);
        });
        row.appendChild(linkBtn);
        body.appendChild(row);
    }
    // 更换单位或选择快捷值均一次写入四边，避免四条撤销记录。
    unitSel.addEventListener('change', () => {
        const sides: Record<string, string> = {};
        for (const [side] of SIDES) {
            const raw = readSide(side);
            if (raw) sides[side] = raw.replace(/^(-?[0-9.]+)\s*[a-z%]*$/i, '$1' + unitSel.value);
        }
        if (Object.keys(sides).length) commit(ctx, path + '.' + device, sides);
    });
    const steps = document.createElement('div');
    steps.className = 'wb-prop-options wb-space-steps';
    for (const px of [0, 4, 8, 12, 16, 24, 32, 48, 64]) {
        const button = document.createElement('button');
        button.type = 'button';
        button.className = 'btn btn-sm btn-secondary';
        button.textContent = String(px);
        button.title = wbFormat(wbText('wbPropSides', '四边统一为 {value}'), {value: px + 'px'});
        button.setAttribute('aria-label', button.title);
        button.onclick = () => {
            const value = px + 'px';
            commit(ctx, path + '.' + device, {top: value, right: value, bottom: value, left: value});
        };
        steps.appendChild(button);
    }
    wrap.appendChild(steps);
    render();
    ctx.panel.appendChild(wrap);
}

// boxSpacingControl 三端 CSS 简写 → 「一行四向 + 联动」编辑
// （声明为 boxspacing 的专属控件）。数据仍是 CSS 简写字符串，
// 编译端零改动；四向解析/回写在这里完成，默认联动、点锁解除。
export function boxSpacingControl(ctx: ControlContext, label: string, path: string, ctl: Control): void {
    var wrap = document.createElement('div'); wrap.className = 'wb-field';
    var SIDES = [['top', wbText('wbCtl019', '上')], ['right', wbText('wbCtl020', '右')], ['bottom', wbText('wbCtl021', '下')], ['left', wbText('wbCtl022', '左')]];
    var device = currentDevice(ctx);
    var linked = true;   // 默认联动（WP 式），点联动按钮解除

    // 单位下拉：与四向输入同源，输入框里只放数值。手打单位会被丢弃并同步下拉，
    // 否则「框里 2rem、下拉 px」这种状态下次拖滑块就按下拉写回去了。
    var units = ctl.unit ? [ctl.unit] : ['px', '%', 'em', 'rem', 'vw', 'vh'];
    var unitSel = document.createElement('select');
    unitSel.className = 'wb-unit-select form-select form-select--compact';
    unitSel.setAttribute('data-wb-native', '');
    unitSel.setAttribute('aria-label', wbText('wbCtl025', '单位'));
    units.forEach(function (u) {
        var o = document.createElement('option'); o.value = u; o.textContent = u;
        unitSel.appendChild(o);
    });

    var hasValue = function (d: string): boolean {
        var v = get(ctx, path + '.' + d);
        return v != null && String(v).trim() !== '';
    };
    var head = fieldHead(ctx, label, deviceSwitcher(ctx, {
        hasValue: hasValue,
        onReset: function () { commit(ctx, path + '.' + device, ''); if (ctx.self.syncInspector) ctx.self.syncInspector(); },
    }));
    head.appendChild(unitSel);
    wrap.appendChild(head);
    var body = document.createElement('div');
    wrap.appendChild(body);

    // parseShorthand：CSS 简写 → [上, 右, 下, 左]（1/2/3/4 值规则）。
    function parseShorthand(v: unknown): string[] {
        var parts = String(v == null ? '' : v).trim().split(/\s+/).filter(Boolean);
        if (!parts.length) return ['', '', '', ''];
        if (parts.length === 1) return [parts[0], parts[0], parts[0], parts[0]];
        if (parts.length === 2) return [parts[0], parts[1], parts[0], parts[1]];
        if (parts.length === 3) return [parts[0], parts[1], parts[2], parts[1]];
        return [parts[0], parts[1], parts[2], parts[3]];
    }
    // buildShorthand：四向 → 最短等价简写（全空回退空串）。
    function buildShorthand(t: string, r: string, b: string, l: string): string {
        if (!t && !r && !b && !l) return '';
        if (t === b && r === l) {
            if (t === r) return t;
            return t + ' ' + r;
        }
        return [t, r, b, l].join(' ');
    }
    function render() {
        body.innerHTML = '';
        var raw = get(ctx, path + '.' + device);
        var sides = parseShorthand(raw == null ? '' : String(raw));
        var row = document.createElement('div'); row.className = 'wb-margin-row';
        var inputs: HTMLInputElement[] = [];
        SIDES.forEach(function (sd, i) {
            var box = document.createElement('div'); box.className = 'wb-margin-side';
            var lb = document.createElement('span'); lb.textContent = sd[1];
            var inp = document.createElement('input');
            inp.className = 'form-input form-input--sm'; inp.type = 'text'; inp.placeholder = '—';
            // 只显示数值：单位归下拉，值里带单位时把它同步给下拉并只保留数字。
            var m = String(sides[i] || '').match(/^(-?[0-9.]+)\s*([a-z%]*)$/i);
            inp.value = m ? m[1] : (sides[i] || '');
            if (m && m[2] && units.indexOf(m[2]) >= 0) unitSel.value = m[2];
            inp.addEventListener('change', function () {
                var val = inp.value.trim();
                var typed = val.match(/^(-?[0-9.]+)\s*([a-z%]+)$/i);
                if (typed) { val = typed[1]; inp.value = val; }
                var full = val === '' ? '' : val + unitSel.value;
                if (linked) { inputs.forEach(function (x) { x.value = val; }); }
                var vals = inputs.map(function (x) {
                    var t = x.value.trim().match(/^(-?[0-9.]+)\s*([a-z%]+)$/i);
                    if (t) x.value = t[1];
                    var n = x.value.trim();
                    return n === '' ? '' : n + unitSel.value;
                });
                commit(ctx, path + '.' + device, buildShorthand(vals[0], vals[1], vals[2], vals[3]));
            });
            box.appendChild(lb); box.appendChild(inp);
            row.appendChild(box);
            inputs.push(inp);
        });
        var linkBtn = document.createElement('button'); linkBtn.type = 'button';
        linkBtn.className = 'btn btn-ghost btn-icon wb-margin-link' + (linked ? ' is-on' : '');
        iconInto(linkBtn, linked ? 'link' : 'unlink', linked ? wbText('wbCtl015', '链') : wbText('wbCtl016', '断'));
        linkBtn.title = linked ? wbText('wbCtl026', '已联动：四向一起改') : wbText('wbCtl027', '未联动：四向独立');
        linkBtn.addEventListener('click', function () { linked = !linked; render(); });
        row.appendChild(linkBtn);
        body.appendChild(row);
    }
    // 换单位：把该端已有的数值按新单位重写，避免「值是 6、单位是 %」的歧义。
    unitSel.addEventListener('change', function () {
        var raw = String(get(ctx, path + '.' + device) == null ? '' : get(ctx, path + '.' + device)).trim();
        if (!raw) return;
        var sides = parseShorthand(raw).map(function (v) {
            var m = v.match(/^(-?[0-9.]+)\s*([a-z%]*)$/i);
            return m ? m[1] + unitSel.value : v;
        });
        commit(ctx, path + '.' + device, buildShorthand(sides[0], sides[1], sides[2], sides[3]));
        if (ctx.self.syncInspector) ctx.self.syncInspector();
    });
    render();
    ctx.panel.appendChild(wrap);
}

// rtextControl 三端文本值（后端 Responsive{desktop,tablet,mobile}，如三端颜色、宽高比、容器内距等）。
export function rtextControl(ctx: ControlContext, label: string, path: string, ctl: Control, placeholder?: string): void {
    var wrap = document.createElement('div'); wrap.className = 'wb-field';
    var device = currentDevice(ctx);
    wrap.appendChild(fieldHead(ctx, label, deviceSwitcher(ctx, {
        hasValue: function (d: string) { return readResponsive(ctx, path, d as typeof device) !== ''; },
        onReset: function () { writeResponsive(ctx, path, device, ''); if (ctx.self.syncInspector) ctx.self.syncInspector(); },
    })));
    if (/(^|\.)(color|backgroundColor|overlay)$/i.test(path)) {
        var own = readResponsive(ctx, path, device);
        var inherited = !own && path.startsWith('props.advanced.') ? effective(get(ctx, path), device) : '';
        var cpTimer: ReturnType<typeof setTimeout> | null = null;
        var cpOptions: ColorPickerOptions = {
            value: own,
            placeholder: placeholder || ctl.placeholder || '#rrggbb / var(--sky-c-…)',
            onInput: function (v, final) {
                if (cpTimer) { clearTimeout(cpTimer); cpTimer = null; }
                var next = v.trim();
                if (final) { writeResponsive(ctx, path, device, next); return; }
                cpTimer = setTimeout(function () { cpTimer = null; writeResponsive(ctx, path, device, next); }, 150);
            },
        };
        if (inherited) cpOptions.preview = inherited;
        wrap.appendChild(wbColorPicker(cpOptions));
        ctx.panel.appendChild(wrap);
        return;
    }
    if (/aspectRatio$/i.test(path)) {
        wrap.className = 'wb-field wb-field-ratio';
        var ownRatio = readResponsive(ctx, path, device);
        var shownRatio = ownRatio || (path.startsWith('props.advanced.') ? effective(get(ctx, path), device) : '');
        var parseRatioPair = function (raw: string): [string, string] {
            var m = /^\s*(\d+)\s*(?:[^\d\s]+|\s+)\s*(\d+)\s*$/.exec(raw || '');
            return m ? [m[1], m[2]] : ['', ''];
        };
        var locked = !!ctx.node.locked;
        var ratioPresets = [
            { label: wbText('wbCtl028', '自动'), val: device === 'desktop' ? '' : 'auto', w: '', h: '' },
            { label: '16:9', val: '16 / 9', w: '16', h: '9' },
            { label: '4:3', val: '4 / 3', w: '4', h: '3' },
            { label: '1:1', val: '1 / 1', w: '1', h: '1' },
            { label: '3:4', val: '3 / 4', w: '3', h: '4' },
        ];
        var seg = document.createElement('div');
        seg.className = 'wb-seg';
        seg.setAttribute('role', 'radiogroup');
        seg.setAttribute('aria-label', wbText('wbCtl029', '常用宽高比'));
        var presetButtons: Array<{ btn: HTMLButtonElement; val: string }> = [];

        var row = document.createElement('div');
        row.className = 'wb-ratio-row';
        var makePart = function (part: 'w' | 'h', ph: string, aria: string): HTMLInputElement {
            var inp = document.createElement('input');
            inp.type = 'number';
            inp.className = 'wb-ratio-input form-input form-input--sm';
            inp.setAttribute('data-wb-ratio-part', part);
            inp.min = '1';
            inp.max = '10000';
            inp.step = '1';
            inp.placeholder = ph;
            inp.setAttribute('aria-label', aria);
            if (locked) inp.disabled = true;
            return inp;
        };
        var wInput = makePart('w', wbText('wbCtl030', '宽，如 16'), wbText('wbCtl031', '宽'));
        var sep = document.createElement('span');
        sep.className = 'wb-ratio-sep';
        sep.setAttribute('aria-hidden', 'true');
        sep.textContent = '×';
        var hInput = makePart('h', wbText('wbCtl032', '高，如 9'), wbText('wbCtl033', '高'));

        var syncActive = function (val: string) {
            var norm = (val || '').trim();
            var target = '';
            if (norm === '' || norm === 'auto') {
                target = device === 'desktop' ? '' : 'auto';
            } else {
                var pair = parseRatioPair(norm);
                if (pair[0] && pair[1]) target = pair[0] + ' / ' + pair[1];
            }
            presetButtons.forEach(function (entry) {
                var on = (norm === '' || norm === 'auto')
                    ? (entry.val === '' || entry.val === 'auto')
                    : entry.val === target;
                entry.btn.classList.toggle('is-active', on);
                entry.btn.setAttribute('aria-checked', on ? 'true' : 'false');
            });
        };

        ratioPresets.forEach(function (preset) {
            var b = document.createElement('button');
            b.type = 'button';
            b.className = 'wb-seg-btn';
            b.textContent = preset.label;
            b.setAttribute('role', 'radio');
            if (locked) b.disabled = true;
            b.addEventListener('click', function () {
                if (locked) return;
                wInput.value = preset.w;
                hInput.value = preset.h;
                writeResponsive(ctx, path, device, preset.val);
                syncActive(preset.val);
            });
            presetButtons.push({ btn: b, val: preset.val });
            seg.appendChild(b);
        });

        var commitPair = function () {
            if (locked) return;
            var wv = wInput.value.trim();
            var hv = hInput.value.trim();
            if (wv === '' && hv === '') {
                writeResponsive(ctx, path, device, '');
                syncActive('');
                return;
            }
            var wn = Number(wv);
            var hn = Number(hv);
            if (!Number.isInteger(wn) || !Number.isInteger(hn) || wn < 1 || wn > 10000 || hn < 1 || hn > 10000) {
                return;
            }
            var next = wn + ' / ' + hn;
            writeResponsive(ctx, path, device, next);
            syncActive(next);
        };
        wInput.addEventListener('change', commitPair);
        hInput.addEventListener('change', commitPair);

        var initPair = parseRatioPair(shownRatio);
        wInput.value = initPair[0];
        hInput.value = initPair[1];
        syncActive(shownRatio);

        row.appendChild(wInput);
        row.appendChild(sep);
        row.appendChild(hInput);
        wrap.appendChild(seg);
        wrap.appendChild(row);
        ctx.panel.appendChild(wrap);
        return;
    }
    var input = document.createElement('input');
    input.className = 'form-input form-input--sm'; input.type = 'text';
    if (placeholder || ctl.placeholder) {
        input.placeholder = (placeholder || ctl.placeholder) as string;
    } else {
        input.placeholder = wbText('wbCtl034', 'CSS 值，如 10px 20px / auto');
    }
    input.value = path.startsWith("props.advanced.")?effective(get(ctx,path),device):readResponsive(ctx, path, device);
    input.addEventListener('change', function () { writeResponsive(ctx, path, device, input.value.trim()); });
    wrap.appendChild(input);
    ctx.panel.appendChild(wrap);
}

/**
 * ralignControl 三端对齐：取值域是 left / center / right（空 = 继承）。
 *
 * 这一项曾是自由文本框，提示还写着「CSS 值，如 10px 20px」—— 而编译端只认
 * 这三个词，填别的会被静默丢弃，用户以为改了其实没变。这里换成三选一：
 * 桌面端不提供「继承」，平板 / 手机端提供，与其它三端字段一致。
 */
export function ralignControl(ctx: ControlContext, label: string, path: string): void {
    var wrap = document.createElement('div');
    wrap.className = 'wb-field wb-field-seg';
    var device = currentDevice(ctx);
    wrap.appendChild(fieldHead(ctx, label, deviceSwitcher(ctx, {
        hasValue: function (d: string) { return readResponsive(ctx, path, d as typeof device) !== ''; },
        onReset: function () { writeResponsive(ctx, path, device, ''); if (ctx.self.syncInspector) ctx.self.syncInspector(); },
    })));

    var seg = document.createElement('div');
    seg.className = 'wb-seg';
    seg.setAttribute('role', 'radiogroup');
    seg.setAttribute('aria-label', label);
    var current = readResponsive(ctx, path, device);
    var choices: Array<[string, string]> = [];
    // 桌面端没有可继承的对象；平板 / 手机留空表示沿用桌面。
    if (device !== 'desktop') choices.push(['', wbText('wbCtl035', '继承')]);
    choices.push(['left', wbText('wbCtl022', '左')], ['center', wbText('wbCtl036', '居中')], ['right', wbText('wbCtl020', '右')]);
    if (path === 'props.align' && (ctx.node.type === 'core.text' || ctx.node.type === 'core.heading')) choices.push(['justify', wbText('wbCtl101', '两端')]);
    var buttons: HTMLButtonElement[] = [];
    choices.forEach(function (ch) {
        var b = document.createElement('button');
        b.type = 'button'; b.className = 'wb-seg-btn';
        b.textContent = ch[1]; b.title = ch[0] || wbText('wbCtl037', '继承桌面');
        b.setAttribute('role', 'radio');
        var on = ch[0] === current;
        if (on) b.classList.add('is-active');
        b.setAttribute('aria-checked', on ? 'true' : 'false');
        b.addEventListener('click', function () {
            writeResponsive(ctx, path, device, ch[0]);
            buttons.forEach(function (x) {
                var active = x === b;
                x.classList.toggle('is-active', active);
                x.setAttribute('aria-checked', active ? 'true' : 'false');
            });
        });
        buttons.push(b);
        seg.appendChild(b);
    });
    wrap.appendChild(seg);
    ctx.panel.appendChild(wrap);
}

