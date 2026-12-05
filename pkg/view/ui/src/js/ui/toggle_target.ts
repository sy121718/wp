/* ui/toggle_target.ts — 声明式「点一下切换某个区块」。

 * 契约（模板侧）：
 *   <button type="button" data-toggle-target="#panel">展开</button>
 *   <button type="button" data-toggle-target="next" data-toggle-class="is-open">…</button>
 *
 * - data-toggle-target 的值：以 # . [ 开头按选择器查（document 作用域）；
 *   写 next 时取自己的下一个兄弟元素（列表项内联展开，不写 id）。
 * - 默认切 hidden；声明 data-toggle-class 时改切类名（过渡类如 is-open 走 CSS）。
 * - 同时维护 aria-expanded，读屏与样式都不必再猜。
 *
 * 为什么不内联 onclick：模板不写 JS（AGENTS.md 前端层判据），
 * 这套属性由本文件统一认领，一个事件委托就够，不必给每个按钮挂监听。
 */
(function (global: WBUIGlobalHost) {
    'use strict';

    // 赋值表达式的类型取左侧声明（WBUIRuntime | WBUIGlobal），外层再收窄一次：
    // 否则在 union 上访问只在 WBUIRuntime 存在的成员（confirm / toast）会报错。
    var WBUI = ((global.WBUI as WBUIRuntime | undefined) || (global.WBUI = {} as WBUIRuntime)) as WBUIRuntime;
    global.WBUI = WBUI;

    function resolve(el: HTMLElement): HTMLElement | null {
        var sel = (el.getAttribute('data-toggle-target') || '').trim();
        if (!sel) { return null; }
        if (sel === 'next') { return el.nextElementSibling as HTMLElement | null; }
        try {
            return document.querySelector<HTMLElement>(sel);
        } catch (e) {
            // 选择器写错时保持静默：控件增强失败不能挡住按钮原本的行为。
            return null;
        }
    }

    function apply(el: HTMLElement, target: HTMLElement): void {
        var cls = (el.getAttribute('data-toggle-class') || '').trim();
        if (cls) {
            target.classList.toggle(cls);
        } else {
            target.hidden = !target.hidden;
        }
        var open = !target.hidden && (!cls || target.classList.contains(cls));
        el.setAttribute('aria-expanded', open ? 'true' : 'false');
        // 双向联动：区块自己需要知道「现在开着」，CSS 与其它控件都读这个属性。
        if (open) {
            target.setAttribute('data-toggle-open', '1');
        } else {
            target.removeAttribute('data-toggle-open');
        }
    }

    function init(root: ParentNode): void {
        WBUI.each(WBUI.$$<HTMLElement>('[data-toggle-target]', root), function (el) {
            if (!WBUI.markOnce(el, 'Toggle')) { return; }
            el.addEventListener('click', function (e) {
                var target = resolve(el);
                if (!target) { return; }
                // 只在真的找到了目标时才阻止默认行为：找不到时按钮应照常工作。
                e.preventDefault();
                apply(el, target);
            });
        });
    }

    WBUI.register(init);
})(window as WBUIGlobalHost);
