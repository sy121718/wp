/* ui/tabs.ts — 声明式标签页（配合 admin/partials/tabs_shell.html）。

 * 契约（模板侧，由 tabsShell 生成）：
 *   <div data-tabs>
 *     <div role="tablist">
 *       <button role="tab" id="p1-tab" aria-controls="p1" aria-selected="true">…</button>
 *     </div>
 *     <div role="tabpanel" id="p1" aria-labelledby="p1-tab">…</div>
 *   </div>
 *
 * 行为：点 tab 或按 ←/→/Home/End 切换；激活项 aria-selected=true 且
 * tabindex=0，其余 tabindex=-1（roving tabindex）；面板用 hidden 显隐。
 *
 * 为什么单独一个控件：tabs_shell 只声明结构，没有行为就只是两排 div——
 * 服务端渲染出 radix 式的 aria 结构，客户端必须把它变成真的可操作控件。
 */
(function (global: WBUIGlobalHost) {
    'use strict';

    var WBUI = ((global.WBUI as WBUIRuntime | undefined) || (global.WBUI = {} as WBUIRuntime)) as WBUIRuntime;

    function panelOf(group: Element, tab: Element): HTMLElement | null {
        var id = tab.getAttribute('aria-controls');
        if (!id) { return null; }
        var doc = group.ownerDocument;
        var panel = doc ? doc.getElementById(id) : null;
        // 面板必须是本组的：aria-controls 写错时不能跨组点亮别人的面板。
        return panel && group.contains(panel) ? (panel as HTMLElement) : null;
    }

    function select(group: Element, tab: Element): void {
        var tabs = WBUI.$$<HTMLElement>('[role="tab"]', group);
        for (var i = 0; i < tabs.length; i++) {
            var item = tabs[i];
            var active = item === tab;
            item.setAttribute('aria-selected', active ? 'true' : 'false');
            item.setAttribute('tabindex', active ? '0' : '-1');
            if (active) {
                item.setAttribute('data-tab-active', '1');
            } else {
                item.removeAttribute('data-tab-active');
            }
            var panel = panelOf(group, item);
            if (panel) { panel.hidden = !active; }
        }
    }

    function activeTab(group: Element): HTMLElement | null {
        return group.querySelector<HTMLElement>('[role="tab"][aria-selected="true"]');
    }

    function move(group: Element, current: Element, step: number): void {
        var tabs = WBUI.$$<HTMLElement>('[role="tab"]', group);
        if (!tabs.length) { return; }
        var index = 0;
        for (var i = 0; i < tabs.length; i++) { if (tabs[i] === current) { index = i; break; } }
        var next = (index + step + tabs.length) % tabs.length;
        select(group, tabs[next]);
        tabs[next].focus();
    }

    function init(root: ParentNode): void {
        WBUI.each(WBUI.$$<HTMLElement>('[data-tabs]', root), function (group) {
            if (!WBUI.markOnce(group, 'Tabs')) { return; }
            // 首次增强时校准一次：模板可能只标了 aria-selected，没有 tabindex/hidden。
            var current = activeTab(group) || group.querySelector<HTMLElement>('[role="tab"]');
            if (current) { select(group, current); }

            group.addEventListener('click', function (ev) {
                var tab = (ev.target as Element | null)?.closest('[role="tab"]');
                if (!tab || !group.contains(tab)) { return; }
                ev.preventDefault();
                select(group, tab);
            });

            group.addEventListener('keydown', function (ev) {
                var tab = (ev.target as Element | null)?.closest('[role="tab"]');
                if (!tab || !group.contains(tab)) { return; }
                var key = (ev as KeyboardEvent).key;
                if (key === 'ArrowRight') { ev.preventDefault(); move(group, tab, 1); }
                else if (key === 'ArrowLeft') { ev.preventDefault(); move(group, tab, -1); }
                else if (key === 'Home') { ev.preventDefault(); move(group, tab, -1 * WBUI.$$('[role="tab"]', group).length); }
                else if (key === 'End') { ev.preventDefault(); move(group, tab, WBUI.$$('[role="tab"]', group).length); }
            });
        });
    }

    WBUI.register(init);
})(window as WBUIGlobalHost);
