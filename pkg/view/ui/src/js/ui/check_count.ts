/* ui/check_count.ts — 「已选 N 项」的纯前端计数。

 * 契约（模板侧）：
 *   <div data-check-count-scope="#list">…checkbox 列表…</div>
 *   <span data-check-count>0</span>
 *   <span data-check-count data-check-count-label="已选 {n} 项" data-check-count-hide-zero>0</span>
 *
 * - data-check-count 标在**显示数字的元素**上；作用域取 data-check-count-scope 选择器，
 *   未声明时退回最近的 <form>（没有 form 就整页）。
 * - 只在 DOM 里数 number，不参与业务判断：提交与否仍由表单字段与后端裁决。
 * - htmx 局部替换后重扫：scope 换了会重新绑定（markOnce 只保护同一元素）。
 */
(function (global: WBUIGlobalHost) {
    'use strict';

    // 赋值表达式的类型取左侧声明（WBUIRuntime | WBUIGlobal），外层再收窄一次：
    // 否则在 union 上访问只在 WBUIRuntime 存在的成员（confirm / toast）会报错。
    var WBUI = ((global.WBUI as WBUIRuntime | undefined) || (global.WBUI = {} as WBUIRuntime)) as WBUIRuntime;
    global.WBUI = WBUI;

    function scopeOf(el: HTMLElement): ParentNode {
        var sel = (el.getAttribute('data-check-count-scope') || '').trim();
        if (sel) {
            try {
                var found = document.querySelector(sel);
                if (found) { return found; }
            } catch (e) {
                // 选择器非法时退回 form/document，保持可用。
            }
        }
        return el.closest('form') || document;
    }

    function refresh(el: HTMLElement, scope: ParentNode): void {
        var checked = scope.querySelectorAll<HTMLInputElement>('input[type="checkbox"]:checked').length;
        var label = el.getAttribute('data-check-count-label') || '';
        el.textContent = label ? label.replace('{n}', String(checked)) : String(checked);
        if (el.hasAttribute('data-check-count-hide-zero')) {
            el.hidden = checked === 0;
        }
        // 状态同步到容器：批量条靠它显隐，不必再数一遍。
        var host = el.closest('[data-check-count-host]') as HTMLElement | null;
        if (host) {
            host.setAttribute('data-check-count-value', String(checked));
        }
    }

    function init(root: ParentNode): void {
        WBUI.each(WBUI.$$<HTMLElement>('[data-check-count]', root), function (el) {
            if (!WBUI.markOnce(el, 'CheckCount')) { return; }
            var scope = scopeOf(el);
            // change 冒泡：勾选发生在任何后代上都能收到，不必逐个 checkbox 挂监听。
            scope.addEventListener('change', function () { refresh(el, scope); });
            refresh(el, scope);
        });
    }

    WBUI.register(init);
})(window as WBUIGlobalHost);
