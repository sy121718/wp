// editor/methods/controls/corners.ts — 四角圆角控件（从 methods/inspector.js 提取）。
// 三端入口复用 responsive.ts 的设备切换机制（currentDevice / deviceSwitcher / fieldHead），不新造控件。

import { commit, get, iconInto } from './base.js';
import { wbText, wbFormat } from '../../i18n.js';
import type { ControlContext } from './base.ts';
import type { Control } from '../../contracts.ts';
import { currentDevice, deviceSwitcher, fieldHead } from './responsive.js';

// 三端圆角的继承来源：从当前端往上一档找第一个真正写了这一角的那一端。
// 每一角可能来自不同的端（平板只改了左上角，其余仍来自桌面），所以按角算而不是按整组算。
const CORNER_DEVICES = ['desktop', 'tablet', 'mobile'] as const;
const DEVICE_NAME: Record<string, string> = {desktop: '桌面', tablet: '平板', mobile: '手机'};
const DEVICE_NAME_KEY: Record<string, string> = {desktop: 'wbCtl009', tablet: 'wbCtl010', mobile: 'wbCtl011'};
function cornerSource(ctx: ControlContext, prefix: string, device: string, corner: string): {device: string; value: string} {
    var start = CORNER_DEVICES.indexOf(device as (typeof CORNER_DEVICES)[number]) - 1;
    for (var i = start; i >= 0; i--) {
        var v = get(ctx, prefix + CORNER_DEVICES[i] + '.' + corner);
        if (v != null && String(v) !== '') return {device: CORNER_DEVICES[i], value: String(v)};
    }
    return {device: '', value: ''};
}

// 四角联动和预设都只写当前端。
export function cornersControl(
    ctx: ControlContext, label: string, ctl: Control, prefix: string, CORNERS: Array<[string, string]>,
): void {
    var unit = ctl.unit || 'px';
    var linked = false;
    var device = currentDevice(ctx);
    var pathOf = function (corner: string): string {
        return prefix + device + '.' + corner;
    };
    var wrap = document.createElement('div'); wrap.className = 'wb-field';

    wrap.appendChild(fieldHead(ctx, label, deviceSwitcher(ctx, {
        hasValue: function (d: string): boolean {
            return CORNERS.some(function (cn) {
                var v = get(ctx, prefix + d + '.' + cn[0]);
                return v != null && String(v) !== '';
            });
        },
        onReset: function (): void {
            commit(ctx, prefix + device, {});
            if (ctx.self.syncInspector) ctx.self.syncInspector();
        },
    })));

    var unitRow = document.createElement('div'); unitRow.className = 'wb-unit-row';
    var unitSel = document.createElement('select'); unitSel.className = 'wb-unit-select form-select form-select--compact';
    unitSel.setAttribute('data-wb-native', '');   // 保留原生：与圆角/单位联动，不接受基座接管
    ['px', '%', 'em', 'rem'].forEach(function (u) {
        var o = document.createElement('option'); o.value = u; o.textContent = u; unitSel.appendChild(o);
    });
    var linkBtn = document.createElement('button'); linkBtn.type = 'button';
    linkBtn.className = 'btn btn-ghost btn-icon wb-margin-link';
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
            var inp = document.createElement('input');
            inp.className = 'form-input form-input--sm'; inp.type = 'text'; inp.placeholder = '—';
            var stored = get(ctx, pathOf(cn[0]));
            var raw = stored == null ? '' : String(stored);
            var m = raw.match(/^(-?[0-9.]+)\s*([a-z%]*)$/i);
            inp.value = m ? m[1] : raw;
            if (m && m[2]) unit = m[2];
            if (raw === '') {
                // 空角 = 继承。占位符直接显示继承来的值并注明来源端，作者不必切回去猜。
                var src = cornerSource(ctx, prefix, device, cn[0]);
                if (src.device) {
                    inp.placeholder = src.value;
                    inp.title = wbFormat(wbText('wbCtl012', '继承自{device}：{value}'), {device: wbText(DEVICE_NAME_KEY[src.device], DEVICE_NAME[src.device]), value: src.value});
                    inp.classList.add('is-inherited');
                }
            }
            inp.addEventListener('change', function () {
                var val = inp.value.trim();
                var full = val === '' ? '' : (/[a-z%]/i.test(val) ? val : val + unit);
                if (linked) {
                    commit(ctx, prefix + device, Object.fromEntries(CORNERS.map(([key]) => [key, full])));
                    render();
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
        linkBtn.className = 'btn btn-ghost btn-icon wb-margin-link' + (linked ? ' is-on' : '');
        linkBtn.title = linked ? wbText('wbCtl013', '已联动：四角一起改') : wbText('wbCtl014', '未联动：四角独立');
        iconInto(linkBtn, linked ? 'link' : 'unlink', linked ? wbText('wbCtl015', '链') : wbText('wbCtl016', '断'));
    }
    const steps = document.createElement('div');
    steps.className = 'wb-prop-options';
    for (const value of ['0px', '4px', '8px', '16px', '24px', '50%']) {
        const button = document.createElement('button');
        button.type = 'button';
        button.className = 'btn btn-sm btn-secondary';
        button.textContent = value;
        button.onclick = () => {
            commit(ctx, prefix + device, Object.fromEntries(CORNERS.map(([key]) => [key, value])));
            render();
        };
        steps.appendChild(button);
    }
    wrap.appendChild(steps);
    render();
    ctx.panel.appendChild(wrap);
}
