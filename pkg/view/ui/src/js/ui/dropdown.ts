/* ui/dropdown.js — 声明式操作菜单（[data-dropdown]）与轻浮层（[data-popover]）。
 *
 * 复用 WBUI.mount + WBUI.popover + WBUI.layer + WBUI.roving：
 *   - 原生 Top-Layer 穿透 overflow:hidden / 表格滚动容器 / 抽屉；
 *   - Esc 与点外关闭永远只关栈顶，菜单闭合后焦点自动还给触发器；
 *   - 菜单内支持 ArrowUp/ArrowDown/Home/End 键盘漫游与 <button>/<a> 混排。
 */
(function (global: WBUIGlobalHost) {
    'use strict';

    var WBUI = (global.WBUI as WBUIRuntime | undefined) || (global.WBUI = {} as WBUIRuntime);
    var nextLayer = 0;

    function openPanel(host: HTMLElement, trigger: HTMLElement, panel: HTMLElement, opts: {
        layerId: string;
        align: 'start' | 'end';
        isMenu: boolean;
    }): void {
        if (WBUI.popover) {
            WBUI.popover.open(trigger, panel, { align: opts.align, gap: 6 });
        } else {
            panel.hidden = false;
            panel.setAttribute('data-state', 'open');
        }
        host.setAttribute('data-state', 'open');
        trigger.setAttribute('aria-expanded', 'true');
        if (WBUI.layer) {
            WBUI.layer.push(opts.layerId, {
                element: panel,
                trigger: trigger,
                onDismiss: function () { closePanel(host, trigger, panel, opts.layerId); }
            });
        }
        if (opts.isMenu) {
            var items = WBUI.$$<HTMLElement>('[role="menuitem"]', panel);
            var first = WBUI.roving ? WBUI.roving(items, null, 'Home', { orientation: 'vertical' }) : items[0];
            if (first && first.focus) { first.focus(); }
        }
    }

    function closePanel(host: HTMLElement, trigger: HTMLElement, panel: HTMLElement, layerId: string): void {
        if (WBUI.layer) { WBUI.layer.pop(layerId); }
        if (WBUI.popover) {
            WBUI.popover.close(panel);
        } else {
            panel.hidden = true;
            panel.setAttribute('data-state', 'closed');
        }
        host.setAttribute('data-state', 'closed');
        trigger.setAttribute('aria-expanded', 'false');
    }

    function bindFloating(host: HTMLElement, kind: 'dropdown' | 'popover'): void {
        var flag = kind === 'dropdown' ? 'Dropdown' : 'Popover';
        var setup = function (signal?: AbortSignal) {
            var triggerSel = kind === 'dropdown' ? '[data-dropdown-trigger]' : '[data-popover-trigger]';
            var panelSel = kind === 'dropdown' ? '[data-dropdown-panel]' : '[data-popover-panel]';
            var rawTrigger = host.querySelector<HTMLElement>(triggerSel);
            var rawPanel = host.querySelector<HTMLElement>(panelSel);
            if (!rawTrigger || !rawPanel) { return; }
            const trigger = rawTrigger;
            const panel = rawPanel;

            var layerId = 'wb-' + kind + '-' + (++nextLayer);
            var align = (host.getAttribute('data-align') === 'end' || panel.getAttribute('data-align') === 'end')
                ? 'end' as const : 'start' as const;
            var isMenu = kind === 'dropdown';

            var isOpen = function (): boolean {
                return host.getAttribute('data-state') === 'open' && !panel.hasAttribute('data-closing');
            };

            var onTriggerClick = function (e: Event) {
                e.preventDefault();
                if ((trigger as HTMLButtonElement).disabled || trigger.getAttribute('aria-disabled') === 'true') { return; }
                if (isOpen()) {
                    closePanel(host, trigger, panel, layerId);
                } else {
                    openPanel(host, trigger, panel, { layerId: layerId, align: align, isMenu: isMenu });
                }
            };

            var onPanelClick = function (e: Event) {
                var target = e.target instanceof Element ? e.target : null;
                if (!target) { return; }
                if (isMenu) {
                    var item = target.closest<HTMLElement>('[role="menuitem"]');
                    if (item && panel.contains(item)) {
                        if ((item as HTMLButtonElement).disabled || item.getAttribute('aria-disabled') === 'true') {
                            e.preventDefault();
                            return;
                        }
                        closePanel(host, trigger, panel, layerId);
                    }
                    return;
                }
                if (target.closest('[data-popover-close]')) {
                    e.preventDefault();
                    closePanel(host, trigger, panel, layerId);
                    if (trigger.isConnected) { trigger.focus(); }
                }
            };

            var onPanelKeydown = function (e: KeyboardEvent) {
                if (!isMenu) { return; }
                var key = e.key;
                if (key === 'Tab') {
                    closePanel(host, trigger, panel, layerId);
                    return;
                }
                if (key !== 'ArrowDown' && key !== 'ArrowUp' && key !== 'Home' && key !== 'End') { return; }
                e.preventDefault();
                var items = WBUI.$$<HTMLElement>('[role="menuitem"]', panel);
                var active = document.activeElement instanceof HTMLElement ? document.activeElement : null;
                var next = WBUI.roving
                    ? WBUI.roving(items, active, key, { orientation: 'vertical', loop: true })
                    : items[0];
                if (next && next.focus) { next.focus(); }
            };

            var onTriggerKeydown = function (e: KeyboardEvent) {
                if (!isMenu) { return; }
                if ((trigger as HTMLButtonElement).disabled || trigger.getAttribute('aria-disabled') === 'true') { return; }
                if (e.key === 'ArrowDown' || e.key === 'Enter' || e.key === ' ') {
                    if (!isOpen()) {
                        e.preventDefault();
                        openPanel(host, trigger, panel, { layerId: layerId, align: align, isMenu: true });
                    }
                }
            };

            var opts = signal ? { signal: signal } : undefined;
            trigger.addEventListener('click', onTriggerClick, opts);
            trigger.addEventListener('keydown', onTriggerKeydown as EventListener, opts);
            panel.addEventListener('click', onPanelClick, opts);
            panel.addEventListener('keydown', onPanelKeydown as EventListener, opts);
            if (signal) {
                signal.addEventListener('abort', function () {
                    closePanel(host, trigger, panel, layerId);
                });
            }
        };

        if (typeof WBUI.mount === 'function') {
            WBUI.mount(host, flag, setup);
        } else if (WBUI.markOnce(host, flag)) {
            setup();
        }
    }

    function init(root: ParentNode): void {
        WBUI.each(WBUI.$$<HTMLElement>('[data-dropdown]', root), function (el) {
            bindFloating(el, 'dropdown');
        });
        WBUI.each(WBUI.$$<HTMLElement>('[data-popover]', root), function (el) {
            bindFloating(el, 'popover');
        });
    }

    WBUI.register(init);
})(window as WBUIGlobalHost);
