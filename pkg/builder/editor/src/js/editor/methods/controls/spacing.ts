import { effective, effectiveWithSource } from '../../geometry.js';
// editor/methods/controls/spacing.js — 间距/尺寸/响应式数值控件（从 methods/inspector.js 提取）。

import { wbColorPicker } from '../../core.js';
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
    var input = document.createElement('input'); input.type = 'text'; input.className = 'wb-unit-value';
    var unitSel = document.createElement('select'); unitSel.className = 'wb-unit-select';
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

// 三端响应式单位输入(同类型合并):一个控件 + 设备图标切换,绑 Responsive{desktop,tablet,mobile}。
export function responsiveUnitField(ctx: ControlContext, label: string, objPath: string, units?: string[]): void {
    var unitList = units || ['px', '%', 'em', 'rem', 'vw'];
    var wrap = document.createElement('div'); wrap.className = 'wb-field wb-field-unit';
    var caption = document.createElement('label'); caption.textContent = label; wrap.appendChild(caption);
    var row = document.createElement('div'); row.className = 'wb-unit-row';
    var input = document.createElement('input'); input.type = 'text'; input.className = 'wb-unit-value';
    var unitSel = document.createElement('select'); unitSel.className = 'wb-unit-select';
    // 保留原生下拉：单位选择器与 spacing 控件直接联动（值/单位分开回写），
    // 基座下拉会把它换成自绘触发器，联动就会打架 —— 显式声明「这个不要接管」。
    unitSel.setAttribute('data-wb-native', '');
    unitList.forEach(function (u) {
        var o = document.createElement('option'); o.value = u; o.textContent = u; unitSel.appendChild(o);
    });
    var device: Device = currentDevice(ctx);
    var devices: Array<[Device, string, string]> = [['desktop', '桌', DEV_HINT.desktop], ['tablet', '平', DEV_HINT.tablet], ['mobile', '手', DEV_HINT.mobile]];
    var devRow = document.createElement('div'); devRow.className = 'wb-device-row';
    function readVal(dev: Device): string {
        var v = get(ctx, objPath + '.' + dev);
        return v == null ? '' : String(v).trim();
    }
    function inheritedOf(dev: Device): string {
        if (dev === 'desktop') return '';
        var inf = effectiveWithSource({ desktop: readVal('desktop'), tablet: readVal('tablet'), mobile: readVal('mobile') }, dev);
        return inf.source && inf.source !== dev ? inf.value : '';
    }
    function load(dev: Device): void {
        device = dev;
        var raw = readVal(dev);
        var m = raw.match(/^(-?[0-9.]+)\s*([a-z%]+)$/i);
        input.value = m ? m[1] : (raw && !m ? raw : '');
        unitSel.value = m ? m[2].toLowerCase() : unitList[0];
        var inh = raw === '' ? inheritedOf(dev) : '';
        input.placeholder = inh;
        wrap.classList.toggle('is-inherited', !!inh);
        devBtns.forEach(function (b) {
            var bd = b.dataset.dev as Device;
            b.classList.toggle('is-active', bd === device);
            b.classList.toggle('has-val', !!readVal(bd));
        });
    }
    function push(): void {
        var v = input.value.trim();
        var val = v === '' ? '' : (/^-?[0-9.]+$/.test(v) ? v + unitSel.value : v);
        commit(ctx, objPath + '.' + device, val);
        var inh = v === '' ? inheritedOf(device) : '';
        input.placeholder = inh;
        wrap.classList.toggle('is-inherited', !!inh);
        devBtns.forEach(function (b) { b.classList.toggle('has-val', !!readVal(b.dataset.dev as Device)); });
    }
    input.addEventListener('change', push);
    unitSel.addEventListener('change', function () { if (input.value.trim() !== '') push(); });
    var devBtns: HTMLButtonElement[] = [];
    devices.forEach(function (d) {
        var b = document.createElement('button');
        b.type = 'button'; b.className = 'wb-dev-btn'; b.title = d[2]; b.setAttribute('aria-label', d[2]); b.dataset.dev = d[0];
        var ico = document.createElement('span'); ico.className = 'wb-device-icon'; ico.textContent = d[1]; b.appendChild(ico);
        b.addEventListener('click', function () {
            if (ctx.self && typeof ctx.self.setDevice === 'function') ctx.self.setDevice(d[0]);
            else load(d[0]);
        });
        devBtns.push(b); devRow.appendChild(b);
    });
    row.appendChild(input); row.appendChild(unitSel);
    wrap.appendChild(row);
    var row2 = document.createElement('div'); row2.className = 'wb-unit-row';
    row2.appendChild(devRow);
    wrap.appendChild(row2); ctx.panel.appendChild(wrap);
    load(device);
}

// 四向维度输入(WP 式):上右下左 + 链接联动 + 三端切换。
// 值形态为 CSS 简写字符串(单值/两值/四值),编译端 padding/margin 直接输出,
// 后端零改动。继承语义:某端未设置则回退桌面值。
export function dimensionsField(ctx: ControlContext, label: string, objPath: string, units?: string[]): void {
    units = units || ['px', '%', 'em', 'rem', 'vw'];
    var wrap = document.createElement('div'); wrap.className = 'wb-field wb-field-dims';
    var caption = document.createElement('label'); caption.textContent = label; wrap.appendChild(caption);
    var device: Device = currentDevice(ctx);
    var linked = true;
    var inputs: HTMLInputElement[] = [];  // [top, right, bottom, left]
    var unitSel = document.createElement('select'); unitSel.className = 'wb-unit-select';
    // 保留原生下拉：单位选择器与 spacing 控件直接联动（值/单位分开回写），
    // 基座下拉会把它换成自绘触发器，联动就会打架 —— 显式声明「这个不要接管」。
    unitSel.setAttribute('data-wb-native', '');
    units.forEach(function (u) {
        var o = document.createElement('option'); o.value = u; o.textContent = u; unitSel.appendChild(o);
    });
    var linkBtn = document.createElement('button');
    linkBtn.type = 'button'; linkBtn.className = 'wb-dims-link is-linked'; linkBtn.title = '四边联动';
    iconInto(linkBtn, 'link', '链');
    linkBtn.addEventListener('click', function () {
        linked = !linked;
        linkBtn.classList.toggle('is-linked', linked);
        iconInto(linkBtn, linked ? 'link' : 'unlink', linked ? '链' : '断');
    });
    function parseShorthand(raw: string | null | undefined): string[] {
        var parts = String(raw || '').trim().split(/\s+/).filter(Boolean);
        if (!parts.length) return ['', '', '', ''];
        function strip(v: string): string { var m = v.match(/^(-?[0-9.]+)\s*([a-z%]+)$/i); return m ? m[1] : v; }
        var unitSeen: string | null = null;
        parts.forEach(function (v) { var m = v.match(/^(-?[0-9.]+)\s*([a-z%]+)$/i); if (m) { unitSeen = m[2].toLowerCase(); } });
        if (unitSeen) unitSel.value = unitSeen;
        var t = strip(parts[0]);
        var r2 = parts.length > 1 ? strip(parts[1]) : t;
        var b = parts.length > 2 ? strip(parts[2]) : t;
        var l = parts.length > 3 ? strip(parts[3]) : r2;
        return [t, r2, b, l];
    }
    function readRaw(dev: Device): string {
        var v = get(ctx, objPath + '.' + dev);
        return v == null ? '' : String(v).trim();
    }
    var devBtns: HTMLButtonElement[] = [];
    var grid = document.createElement('div'); grid.className = 'wb-dims-grid';
    function buildInputs(): void {
        grid.innerHTML = '';
        inputs = [];
        var sides = ['上', '右', '下', '左'];
        for (var i = 0; i < 4; i++) {
            var inp = document.createElement('input');
            inp.type = 'text'; inp.className = 'wb-dims-input'; inp.placeholder = sides[i];
            inp.dataset.side = String(i);
            inp.addEventListener('change', function (ev) { onInput((ev.target as HTMLInputElement).dataset.side as string); });
            inputs.push(inp); grid.appendChild(inp);
        }
        grid.appendChild(linkBtn);
        grid.appendChild(unitSel);
    }
    function syncSides(): void {
        // 联动:任一输入变化同步其余(仅链接开时)。
        if (linked) {
            var v = inputs[0].value;
            for (var i = 1; i < 4; i++) inputs[i].value = v;
        }
    }
    function onInput(sideIdx: string): void {
        if (linked) syncSides();
        write();
    }
    function write(): void {
        var t = inputs[0].value.trim(), r2 = inputs[1].value.trim(), b = inputs[2].value.trim(), l = inputs[3].value.trim();
        var u = unitSel.value;
        function fmt(v: string): string { if (v === '') return ''; return isNaN(parseFloat(v)) ? v : v + u; }
        var ft = fmt(t), fr = fmt(r2), fb = fmt(b), fl = fmt(l);
        var out: string | undefined;
        if (linked || (t === b && r2 === l)) out = ft || (fr || fb || fl);
        else if (t === b) out = ft + ' ' + fr;
        else out = [ft, fr, fb, fl].join(' ');
        if (out === undefined) out = '';
        commit(ctx, objPath + '.' + device, out.trim());
        devBtns.forEach(function (btn) { btn.classList.toggle('has-val', !!readRaw(btn.dataset.dev as Device)); });
    }
    function load(dev: Device): void {
        device = dev;
        buildInputs();
        var four = parseShorthand(readRaw(dev));
        for (var i = 0; i < 4; i++) inputs[i].value = four[i];
        devBtns.forEach(function (btn) { btn.classList.toggle('is-active', btn.dataset.dev === device); btn.classList.toggle('has-val', !!readRaw(btn.dataset.dev as Device)); });
    }
    var devRow = document.createElement('div'); devRow.className = 'wb-device-row';
    ([['desktop', '桌', DEV_HINT.desktop], ['tablet', '平', DEV_HINT.tablet], ['mobile', '手', DEV_HINT.mobile]] as Array<[Device, string, string]>).forEach(function (d) {
        var b = document.createElement('button');
        b.type = 'button'; b.className = 'wb-dev-btn'; b.title = d[2]; b.setAttribute('aria-label', d[2]); b.dataset.dev = d[0];
        var ico = document.createElement('span'); ico.className = 'wb-device-icon'; ico.textContent = d[1]; b.appendChild(ico);
        b.addEventListener('click', function () {
            if (ctx.self && typeof ctx.self.setDevice === 'function') ctx.self.setDevice(d[0]);
            else load(d[0]);
        });
        devBtns.push(b); devRow.appendChild(b);
    });
    var row = document.createElement('div'); row.className = 'wb-unit-row';
    row.appendChild(grid);
    wrap.appendChild(row);
    var row2 = document.createElement('div'); row2.className = 'wb-unit-row';
    row2.appendChild(devRow);
    wrap.appendChild(row2);
    ctx.panel.appendChild(wrap);
    load(device);
}

// dimensionControl 数值+单位：滑块 + 数字 + 单位（与 rsize 共用同一内部实现）。
export function dimensionControl(ctx: ControlContext, label: string, path: string, ctl: Control): void {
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
    var sides: Array<[string, string]> = [['top','上'],['right','右'],['bottom','下'],['left','左']];
    var raw = get(ctx, path) == null ? '' : String(get(ctx, path)).trim();
    // 支持简写：拆成四边或联动值。
    var linked = '';
    var m = raw.match(/^([0-9.]+)(px|em|rem|%|vw)?$/);
    if (m) linked = m[1] + (m[2] || unit);
    var row = document.createElement('div'); row.className = 'wb-margin-row';
    var inputs: Record<string, HTMLInputElement> = {};
    var linkBtn = document.createElement('button'); linkBtn.type='button';
    linkBtn.className = 'wb-margin-link' + (linked ? ' is-on' : '');
    iconInto(linkBtn, 'link', '链');
    linkBtn.title = '四边联动';
    sides.forEach(function (sd) {
        var box = document.createElement('div'); box.className='wb-margin-side';
        var lb = document.createElement('span'); lb.textContent = sd[1];
        var inp = document.createElement('input'); inp.type='text'; inp.placeholder='—';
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
    linkedInput.className='wb-margin-linked'; linkedInput.placeholder='四边统一（如 16px）';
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
    var SIDES = [['top', '上'], ['right', '右'], ['bottom', '下'], ['left', '左']];
    var linked = true;   // 默认联动（WP 式），点联动按钮解除

    // 单位下拉：四边共用。单位只由它决定 —— 输入框里手打的单位会同步到它、
    // 框里只留数字，否则「框里 2rem、下拉 px」这种状态下次改动就按下拉写回去。
    var units = ctl.unit ? [ctl.unit] : ['px', '%', 'em', 'rem', 'vw', 'vh'];
    var unitSel = document.createElement('select');
    unitSel.className = 'wb-unit-select';
    unitSel.setAttribute('data-wb-native', '');
    unitSel.setAttribute('aria-label', '单位');
    units.forEach(function (u) {
        var o = document.createElement('option'); o.value = u; o.textContent = u;
        unitSel.appendChild(o);
    });

    var head = fieldHead(ctx, label, deviceSwitcher(ctx, {
        hasValue: hasValue,
        onReset: function () {
            ['top', 'right', 'bottom', 'left'].forEach(function (side) { commit(ctx, path + '.' + device + '.' + side, ''); });
            if (ctx.self.syncInspector) ctx.self.syncInspector();
        },
    }));
    head.appendChild(unitSel);
    wrap.appendChild(head);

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
        linkBtn.className = 'wb-margin-link' + (linked ? ' is-on' : '');
        iconInto(linkBtn, linked ? 'link' : 'unlink', linked ? '链' : '断');
        linkBtn.title = linked ? '已联动：四向一起改' : '未联动：四向独立';
        linkBtn.addEventListener('click', function () { linked = !linked; render(); });

        var row = document.createElement('div'); row.className = 'wb-margin-row';
        SIDES.forEach(function (sd) {
            var box = document.createElement('div'); box.className = 'wb-margin-side';
            var lb = document.createElement('span'); lb.textContent = sd[1];
            var inp = document.createElement('input'); inp.type = 'text'; inp.placeholder = '—';
            var raw = readSide(sd[0]);
            var m = raw.match(/^(-?[0-9.]+)\s*([a-z%]*)$/i);
            // 只取数值：单位归下拉，值里残留的单位不会再显示在框里。
            inp.value = m ? m[1] : raw;
            if (m && m[2] && units.indexOf(m[2]) >= 0) unitSel.value = m[2];
            inp.addEventListener('change', function () {
                var val = inp.value.trim();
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
                    SIDES.forEach(function (s2) { writeSide(s2[0], full); });
                } else {
                    writeSide(sd[0], full);
                }
            });
            box.appendChild(lb); box.appendChild(inp);
            row.appendChild(box);
        });
        row.appendChild(linkBtn);
        body.appendChild(row);
    }
    unitSel.addEventListener('change', function () {
        var changed = false;
        SIDES.forEach(function (sd) {
            var raw = readSide(sd[0]).trim();
            var m = raw.match(/^(-?[0-9.]+)\s*([a-z%]*)$/i);
            if (!m) return;
            writeSide(sd[0], m[1] + unitSel.value);
            changed = true;
        });
        if (changed && ctx.self.syncInspector) ctx.self.syncInspector();
    });
    render();
    ctx.panel.appendChild(wrap);
}

// boxSpacingControl 三端 CSS 简写 → 「一行四向 + 联动」编辑
// （声明为 boxspacing 的专属控件）。数据仍是 CSS 简写字符串，
// 编译端零改动；四向解析/回写在这里完成，默认联动、点锁解除。
export function boxSpacingControl(ctx: ControlContext, label: string, path: string, ctl: Control): void {
    var wrap = document.createElement('div'); wrap.className = 'wb-field';
    var SIDES = [['top', '上'], ['right', '右'], ['bottom', '下'], ['left', '左']];
    var device = currentDevice(ctx);
    var linked = true;   // 默认联动（WP 式），点联动按钮解除

    // 单位下拉：与四向输入同源，输入框里只放数值。手打单位会被丢弃并同步下拉，
    // 否则「框里 2rem、下拉 px」这种状态下次拖滑块就按下拉写回去了。
    var units = ctl.unit ? [ctl.unit] : ['px', '%', 'em', 'rem', 'vw', 'vh'];
    var unitSel = document.createElement('select');
    unitSel.className = 'wb-unit-select';
    unitSel.setAttribute('data-wb-native', '');
    unitSel.setAttribute('aria-label', '单位');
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
            var inp = document.createElement('input'); inp.type = 'text'; inp.placeholder = '—';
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
        linkBtn.className = 'wb-margin-link' + (linked ? ' is-on' : '');
        iconInto(linkBtn, linked ? 'link' : 'unlink', linked ? '链' : '断');
        linkBtn.title = linked ? '已联动：四向一起改' : '未联动：四向独立';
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
            { label: '自动', val: device === 'desktop' ? '' : 'auto', w: '', h: '' },
            { label: '16:9', val: '16 / 9', w: '16', h: '9' },
            { label: '4:3', val: '4 / 3', w: '4', h: '3' },
            { label: '1:1', val: '1 / 1', w: '1', h: '1' },
            { label: '3:4', val: '3 / 4', w: '3', h: '4' },
        ];
        var seg = document.createElement('div');
        seg.className = 'wb-seg';
        seg.setAttribute('role', 'radiogroup');
        seg.setAttribute('aria-label', '常用宽高比');
        var presetButtons: Array<{ btn: HTMLButtonElement; val: string }> = [];

        var row = document.createElement('div');
        row.className = 'wb-ratio-row';
        var makePart = function (part: 'w' | 'h', ph: string, aria: string): HTMLInputElement {
            var inp = document.createElement('input');
            inp.type = 'number';
            inp.className = 'wb-ratio-input';
            inp.setAttribute('data-wb-ratio-part', part);
            inp.min = '1';
            inp.max = '10000';
            inp.step = '1';
            inp.placeholder = ph;
            inp.setAttribute('aria-label', aria);
            if (locked) inp.disabled = true;
            return inp;
        };
        var wInput = makePart('w', '宽，如 16', '宽');
        var sep = document.createElement('span');
        sep.className = 'wb-ratio-sep';
        sep.setAttribute('aria-hidden', 'true');
        sep.textContent = '×';
        var hInput = makePart('h', '高，如 9', '高');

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
    var input = document.createElement('input'); input.type = 'text';
    if (placeholder || ctl.placeholder) {
        input.placeholder = (placeholder || ctl.placeholder) as string;
    } else {
        input.placeholder = 'CSS 值，如 10px 20px / auto';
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
    if (device !== 'desktop') choices.push(['', '继承']);
    choices.push(['left', '左'], ['center', '居中'], ['right', '右']);
    var buttons: HTMLButtonElement[] = [];
    choices.forEach(function (ch) {
        var b = document.createElement('button');
        b.type = 'button'; b.className = 'wb-seg-btn';
        b.textContent = ch[1]; b.title = ch[0] || '继承桌面';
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

