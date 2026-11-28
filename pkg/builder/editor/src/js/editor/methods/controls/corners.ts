// editor/methods/controls/corners.ts — 四角圆角控件（从 methods/inspector.js 提取）。
// 两种入口：组件级 radiusTL/TR/BR/BL（单端扁平）与通用层 advanced.radius.<device>.<corner>（三端）。
// 三端入口复用 responsive.ts 的设备切换机制（currentDevice / deviceSwitcher / fieldHead），不新造控件。

import { commit, get, iconInto } from './base.js';
import type { ControlContext } from './base.js';
import type { Control } from '../../contracts.js';
import { currentDevice, deviceSwitcher, fieldHead } from './responsive.js';

// cornersControl 四角圆角（四输入 + 单位 + 联动锁；三端入口额外带设备切换）。
// deviceAware=true 时值落在 prefix + device + corner（与 ResponsiveRadius 同构），
// false 时落在 prefix + corner（组件级 radiusTL 家族）。
export function cornersControl(
    ctx: ControlContext, label: string, ctl: Control, prefix: string, CORNERS: Array<[string, string]>,
    deviceAware = false,
): void {
    var unit = ctl.unit || 'px';
    var linked = false;
    var device = currentDevice(ctx);
    var pathOf = function (corner: string): string {
        return deviceAware ? prefix + device + '.' + corner : prefix + corner;
    };
    var wrap = document.createElement('div'); wrap.className = 'wb-field';

    if (deviceAware) {
        wrap.appendChild(fieldHead(ctx, label, deviceSwitcher(ctx, {
            hasValue: function (d: string): boolean {
                return CORNERS.some(function (cn) {
                    var v = get(ctx, prefix + d + '.' + cn[0]);
                    return v != null && String(v) !== '';
                });
            },
            onReset: function (): void {
                CORNERS.forEach(function (cn) { commit(ctx, prefix + device + '.' + cn[0], ''); });
                if (ctx.self.syncInspector) ctx.self.syncInspector();
            },
        })));
    } else {
        var caption = document.createElement('label'); caption.textContent = label; wrap.appendChild(caption);
    }

    var unitRow = document.createElement('div'); unitRow.className = 'wb-unit-row';
    var unitSel = document.createElement('select'); unitSel.className = 'wb-unit-select';
    unitSel.setAttribute('data-wb-native', '');   // 保留原生：与圆角/单位联动，不接受基座接管
    ['px', '%', 'em', 'rem'].forEach(function (u) {
        var o = document.createElement('option'); o.value = u; o.textContent = u; unitSel.appendChild(o);
    });
    var linkBtn = document.createElement('button'); linkBtn.type = 'button';
    linkBtn.className = 'wb-margin-link';
    linkBtn.addEventListener('click', function () { linked = !linked; render(); });
    unitRow.appendChild(unitSel); unitRow.appendChild(linkBtn);
    wrap.appendChild(unitRow);

    var body = document.createElement('div');
    wrap.appendChild(body);

    function render(): void {
        body.innerHTML = '';
        var row = document.createElement('div'); row.className = 'wb-margin-row';
        CORNERS.forEach(function (cn) {
            var box = document.createElement('div'); box.className = 'wb-margin-side';
            var lb = document.createElement('span'); lb.textContent = cn[1];
            var inp = document.createElement('input'); inp.type = 'text'; inp.placeholder = '—';
            var stored = get(ctx, pathOf(cn[0]));
            var raw = stored == null ? '' : String(stored);
            var m = raw.match(/^(-?[0-9.]+)\s*([a-z%]*)$/i);
            inp.value = m ? m[1] : raw;
            if (m && m[2]) unit = m[2];
            inp.addEventListener('change', function () {
                var val = inp.value.trim();
                var full = val === '' ? '' : (/[a-z%]/i.test(val) ? val : val + unit);
                if (linked) {
                    CORNERS.forEach(function (c2) { commit(ctx, pathOf(c2[0]), full); });
                } else {
                    commit(ctx, pathOf(cn[0]), full);
                }
            });
            box.appendChild(lb); box.appendChild(inp);
            row.appendChild(box);
        });
        body.appendChild(row);
        unitSel.value = unit;
        // 联动按钮跟随状态：图标与高亮一起切换，避免只有图标没有状态。
        linkBtn.className = 'wb-margin-link' + (linked ? ' is-on' : '');
        linkBtn.title = linked ? '已联动：四角一起改' : '未联动：四角独立';
        iconInto(linkBtn, linked ? 'link' : 'unlink', linked ? '链' : '断');
    }
    render();
    ctx.panel.appendChild(wrap);
}
