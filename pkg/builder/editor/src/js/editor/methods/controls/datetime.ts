// editor/methods/controls/datetime.js — 时间点字段：原生日期时间选择器。
//
// 为什么不用文本框：时间是要精确输入的值，多一个尾空格整页预览就 422
// （错误长这样：无效的目标时间: "2030-01-01 00:00:00 "，%q 里的空格就是元凶）。
// 原生控件只产出自己的格式，从源头消灭手输中间态。
// 存储格式保持 "YYYY-MM-DD HH:MM:SS"：存量文档必须能继续解析，后端也认这个格式。

import { commit, get } from './base.js';
import type { ControlContext } from './base.js';
import type { ControlSchema } from '../../contracts.generated.js';

/** 存储值 → 选择器值：认 "YYYY-MM-DD HH:MM(:SS)" 与 ISO 的 "T" 分隔，认不出返回空串。 */
var STORE_PATTERN = /^(\d{4}-\d{2}-\d{2})[ T](\d{2}):(\d{2})(?::(\d{2}))?/;

/** 选择器值 → 存储值：秒统一补 00，日期与时间之间用空格（后端 countdown 的既有口径）。 */
var PICKER_PATTERN = /^(\d{4}-\d{2}-\d{2})T(\d{2}):(\d{2})(?::(\d{2}))?$/;

export function storeToInput(value: unknown): string {
    var m = STORE_PATTERN.exec(String(value == null ? '' : value).trim());
    if (!m) { return ''; }
    return m[1] + 'T' + m[2] + ':' + m[3];
}

export function inputToStore(value: string): string {
    var m = PICKER_PATTERN.exec(String(value || '').trim());
    if (!m) { return ''; }
    return m[1] + ' ' + m[2] + ':' + m[3] + ':' + (m[4] || '00');
}

export function datetimeControl(ctx: ControlContext, label: string, path: string, ctl: ControlSchema): void {
    var wrap = document.createElement('div');
    wrap.className = 'wb-field';
    var caption = document.createElement('label');
    caption.textContent = label;
    wrap.appendChild(caption);

    var input = document.createElement('input');
    input.type = 'datetime-local';
    // 分钟精度：倒计时不吃秒，选择器也就不该逼人填秒。
    input.step = '60';
    if (ctl.placeholder) { input.placeholder = ctl.placeholder; }
    input.value = storeToInput(get(ctx, path));

    // 说明行：正常显示 ct tag 的 help；存量值认不出来时换成红色提示。
    // 提示只说明本字段，不拦提交 —— 其它字段照常可编辑。
    var hint = document.createElement('div');
    hint.className = 'wb-field-hint is-help';
    wrap.appendChild(input);
    wrap.appendChild(hint);

    var refreshHint = function (): void {
        var raw = String(get(ctx, path) == null ? '' : get(ctx, path));
        if (raw !== '' && storeToInput(raw) === '') {
            hint.textContent = '无法识别的目标时间：' + raw + '（请在上方重新选择）';
            hint.style.color = 'var(--sky-c-danger, #dc2626)';
            return;
        }
        hint.textContent = ctl.help || '';
        hint.style.color = '';
    };
    refreshHint();

    input.addEventListener('change', function () {
        // change 而不是 input：选择器确认选择后才是一次完整值，中间态不写模型。
        commit(ctx, path, inputToStore(input.value), null);
        refreshHint();
    });

    ctx.panel.appendChild(wrap);
}
