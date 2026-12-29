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
        // 面板必须是本组的：aria-controls 写错或嵌套 tabs 时不能跨组点亮别人的面板。
        return panel && panel.closest('[data-tabs]') === group ? (panel as HTMLElement) : null;
    }

    function ownTabs(group: Element): HTMLElement[] {
        var out: HTMLElement[] = [];
        WBUI.each(WBUI.$$<HTMLElement>('[role="tab"]', group), function (tab) {
            if (tab.closest('[data-tabs]') === group) {
                out.push(tab);
            }
        });
        return out;
    }

    function syncIndicator(group: Element, tab: HTMLElement | null, animate: boolean): void {
        if (!tab) { return; }
        var tablist = tab.closest('[role="tablist"]') as HTMLElement | null;
        if (!tablist || !group.contains(tablist)) { return; }
        var w = tab.offsetWidth;
        if (!w) { return; }
        if (animate) {
            tablist.setAttribute('data-tab-animated', '1');
        }
        tablist.style.setProperty('--tab-x', tab.offsetLeft + 'px');
        tablist.style.setProperty('--tab-y', Math.max(0, tab.offsetTop + tab.offsetHeight - 2) + 'px');
        tablist.style.setProperty('--tab-w', w + 'px');
        tablist.setAttribute('data-tab-ready', '1');
    }

    function select(group: Element, tab: Element, animate?: boolean): void {
        var tabs = ownTabs(group);
        for (var i = 0; i < tabs.length; i++) {
            var item = tabs[i];
            var active = item === tab;
            item.setAttribute('aria-selected', active ? 'true' : 'false');
            item.setAttribute('tabindex', active ? '0' : '-1');
            item.setAttribute('data-state', active ? 'active' : 'inactive');
            if (active) {
                item.setAttribute('data-tab-active', '1');
            } else {
                item.removeAttribute('data-tab-active');
            }
            var panel = panelOf(group, item);
            if (panel) {
                const reveal = active && panel.hidden && panel.hasAttribute('data-lazy-panel');
                panel.hidden = !active;
                if (reveal) WBUI.scan(panel);
                panel.setAttribute('data-state', active ? 'active' : 'inactive');
            }
        }
        // 仅更新本组声明的隐藏域。空字符串是有效值，未声明 value 时不写入。
        const id = group.getAttribute('data-tabs-input');
        const value = tab.getAttribute('value');
        if (id && value !== null) {
            const input = group.ownerDocument.getElementById(id);
            if (input instanceof HTMLInputElement && input.type === 'hidden') input.value = value;
        }
        syncIndicator(group, tab as HTMLElement, !!animate);
        if (animate && group.hasAttribute('data-tabs-persist') && global.history && typeof global.history.replaceState === 'function') {
            var targetId = tab.getAttribute('aria-controls');
            if (targetId && global.location && global.location.hash !== '#' + targetId) {
                global.history.replaceState(global.history.state, '', '#' + targetId);
            }
        }
        if (animate) {
            tab.dispatchEvent(new CustomEvent('wbui:tabs-change', {
                bubbles: true,
                detail: { root: group, tab, panel: tab.getAttribute('aria-controls') || '' }
            }));
        }
    }

    function activeTab(group: Element): HTMLElement | null {
        var tabs = ownTabs(group);
        for (var i = 0; i < tabs.length; i++) {
            if (tabs[i].getAttribute('aria-selected') === 'true') { return tabs[i]; }
        }
        return null;
    }

    function nextByStep(tabs: HTMLElement[], current: Element, key: string): HTMLElement | null {
        if (!tabs.length) { return null; }
        if (typeof WBUI.roving === 'function') {
            return WBUI.roving(tabs, current, key, { orientation: 'horizontal', loop: true });
        }
        if (key === 'Home') { return tabs[0]; }
        if (key === 'End') { return tabs[tabs.length - 1]; }
        var step = key === 'ArrowRight' ? 1 : (key === 'ArrowLeft' ? -1 : 0);
        if (step === 0) { return null; }
        var index = 0;
        for (var i = 0; i < tabs.length; i++) { if (tabs[i] === current) { index = i; break; } }
        return tabs[(index + step + tabs.length) % tabs.length];
    }

    WBUI.registerControl('[data-tabs]', 'Tabs', (group, signal) => {
        // 首次增强时校准一次：模板可能只标了 aria-selected，没有 tabindex/hidden。
        var tabs = ownTabs(group);
        var current = activeTab(group) || tabs[0] || null;
        if (group.hasAttribute('data-tabs-persist') && global.location && global.location.hash) {
            var hashPanel = global.location.hash.slice(1);
            for (var hi = 0; hi < tabs.length; hi++) {
                if (tabs[hi].getAttribute('aria-controls') === hashPanel) {
                    current = tabs[hi];
                    break;
                }
            }
        }
        if (current) {
            select(group, current, false);
        }

        var onClick = function (ev: Event) {
            var tab = (ev.target as Element | null)?.closest<HTMLElement>('[role="tab"]');
            if (!tab || tab.closest('[data-tabs]') !== group) { return; }
            ev.preventDefault();
            select(group, tab, true);
            tab.focus();
        };

        var onKeydown = function (ev: KeyboardEvent) {
            var tab = (ev.target as Element | null)?.closest<HTMLElement>('[role="tab"]');
            if (!tab || tab.closest('[data-tabs]') !== group) { return; }
            if (ev.key !== 'ArrowRight' && ev.key !== 'ArrowLeft' && ev.key !== 'Home' && ev.key !== 'End') { return; }
            ev.preventDefault();
            var next = nextByStep(ownTabs(group), tab, ev.key);
            if (next) {
                select(group, next, true);
                next.focus();
            }
        };

        var tablist = current ? current.closest('[role="tablist"]') : group.querySelector('[role="tablist"]');
        var onResize = function () {
            syncIndicator(group, activeTab(group), false);
        };
        if (tablist && typeof global.ResizeObserver === 'function') {
            var ro = new global.ResizeObserver(onResize);
            ro.observe(tablist);
            signal.addEventListener('abort', function () { ro.disconnect(); }, { once: true });
        }
        if (typeof global.addEventListener === 'function') {
            global.addEventListener('resize', onResize, { signal });
        }

        group.addEventListener('click', onClick, { signal });
        group.addEventListener('keydown', onKeydown as EventListener, { signal });
    });
    WBUI.registerControl('[data-tab-jump]', 'TabJump', (btn, signal) => {
        btn.addEventListener('click', function () {
            var panelId = btn.getAttribute('data-tab-jump');
            if (!panelId) { return; }
            var doc = btn.ownerDocument;
            var tab = doc ? doc.querySelector<HTMLElement>('[role="tab"][aria-controls="' + panelId + '"]') : null;
            if (!tab) { return; }
            var group = tab.closest('[data-tabs]');
            if (!group) { return; }
            select(group, tab, true);
            tab.focus();
        }, { signal });
    });
})(window as WBUIGlobalHost);
