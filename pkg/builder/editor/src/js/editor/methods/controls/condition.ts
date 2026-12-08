import { effective } from '../../geometry.js';
// 检查器条件显示（组件 ct tag 的 showif=）。
//
// 判据由组件在 Go 侧声明（pkg/builder/core/controls.go 的 Control.ShowIf），随组件 schema
// 一起发到浏览器；这里只负责按当前节点值求值。显隐就地翻转已有 DOM，不重新请求整份清单 ——
// 否则每切换一次下拉都要等一次网络往返，而且面板重渲染会丢焦点。
import { get } from './base.js';
import type { ControlContext } from './base.ts';
import { componentSchemas } from '../../core.js';
import type { ControlSchema, ShowIfCondition } from '../../contracts.generated.d.ts';

// parseShowIf 解析表达式原文：组间「;」为且，组内「|」为或，冒号前是被引用字段。
export function parseShowIf(expr: string): ShowIfCondition[] {
    var out: ShowIfCondition[] = [];
    String(expr || '').split(';').forEach(function (part) {
        var cut = part.indexOf(':');
        if (cut < 0) { return; }
        var key = part.slice(0, cut).trim();
        var values = part.slice(cut + 1).split('|').map(function (v) { return v.trim(); }).filter(function (v) { return v !== ''; });
        if (key !== '' && values.length > 0) { out.push({ key: key, values: values }); }
    });
    return out;
}

// schemaControl 按字段 key 找回组件声明（生效值的 default 回落要用到）。
function schemaControl(ctx: ControlContext, key: string): ControlSchema | null {
    var list = componentSchemas[ctx.node.type] || [];
    for (var i = 0; i < list.length; i++) {
        if (list[i].key === key) { return list[i]; }
    }
    return null;
}

// effectivePropValue 读字段的生效值：props 有值用 props，否则回落到 schema 的 default。
// 作者没碰过的字段在 props 里根本没有这个键；只看 props 的话，新建节点上的
// showif=clickAction:link 永远看不到目标字段。与后端 effectiveControlValues 同一规则。
export function effectivePropValue(ctx: ControlContext, key: string): string {
    var raw = get(ctx, 'props.' + key);
    if (raw && typeof raw === 'object') return effective(raw, ctx.self.device);
    if (raw !== undefined && raw !== null && raw !== '') { return String(raw); }
    var ctl = schemaControl(ctx, key);
    return ctl && ctl.default ? String(ctl.default) : '';
}

// showIfHolds 判断一组判据是否全部命中；没有判据就是无条件显示。
export function showIfHolds(ctx: ControlContext, conds: ShowIfCondition[] | undefined): boolean {
    if (!conds || conds.length === 0) { return true; }
    return conds.every(function (cond) {
        // 契约里 values 是可空数组（Go 侧 nil 切片序列化成 null）：空取值组一律不命中。
        var values = cond.values || [];
        var got = effectivePropValue(ctx, cond.key).trim();
        return values.some(function (want) {
            if (want === '*') {
                return got !== '' && got !== '0' && got !== 'false';
            }
            return got === want;
        });
    });
}

// refreshConditionalFields 按当前模型就地刷新所有条件字段的显隐。
// 包裹层服务端始终渲染进 DOM，这里只改 hidden —— 切换下拉不需要重新请求清单。
export function refreshConditionalFields(ctx: ControlContext): void {
    var panel = ctx.panel;
    if (!panel || !panel.querySelectorAll) { return; }
    Array.prototype.forEach.call(panel.querySelectorAll('[data-wb-showif]'), function (el: HTMLElement) {
        el.hidden = !showIfHolds(ctx, parseShowIf(el.getAttribute('data-wb-showif') || ''));
    });
}
