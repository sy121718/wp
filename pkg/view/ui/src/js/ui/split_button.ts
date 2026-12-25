/* ui/split_button.ts — 拆分按钮（Split Button）。
 *
 * 借鉴 DawnUI set-07/09-split-button，复用 WBUI.popover + WBUI.layer + WBUI.roving 独立重写：
 *   - 主动作按钮 [data-split-primary] 与箭头按钮 [data-split-toggle] 并排组合；
 *   - 展开下拉菜单 [data-split-menu] 时两者呈现微分离感；
 *   - 若选中的菜单项带 data-split-promote，则同步更新主按钮文案与 value 并派发 wbui:split-change。
 */
(function (global: WBUIGlobalHost) {
    'use strict';

    var WBUI = ((global.WBUI as WBUIRuntime | undefined) || (global.WBUI = {} as WBUIRuntime)) as WBUIRuntime;
    global.WBUI = WBUI;
    WBUI.controls = WBUI.controls || [];

    var nextSplitId = 0;

    function setupSplit(host: HTMLElement, signal?: AbortSignal): void {
        const primary = host.querySelector<HTMLButtonElement>('[data-split-primary]');
        const toggle = host.querySelector<HTMLButtonElement>('[data-split-toggle]');
        const menu = host.querySelector<HTMLElement>('[data-split-menu]');
        if (!toggle || !menu) { return; }

        var allItems = WBUI.$$<HTMLElement>('[role="menuitem"]', menu);
        if (allItems.length === 0) {
            toggle.hidden = true;
            toggle.setAttribute('aria-expanded', 'false');
            host.setAttribute('data-state', 'closed');
            host.setAttribute('data-split-single', '1');
            return;
        }
        host.removeAttribute('data-split-single');

        var layerId = 'wb-split-' + (++nextSplitId);

        var isItemDisabled = function (el: HTMLElement): boolean {
            return (el as HTMLButtonElement).disabled === true || el.getAttribute('aria-disabled') === 'true';
        };

        var isOpen = function (): boolean {
            return host.getAttribute('data-state') === 'open' && !menu.hasAttribute('data-closing');
        };

        var close = function () {
            if (WBUI.layer) { WBUI.layer.pop(layerId); }
            if (WBUI.popover) {
                WBUI.popover.close(menu);
            } else {
                menu.hidden = true;
                menu.setAttribute('data-state', 'closed');
            }
            host.setAttribute('data-state', 'closed');
            toggle.setAttribute('aria-expanded', 'false');
        };

        var open = function () {
            if (toggle.disabled || toggle.hidden) { return; }
            if (WBUI.popover) {
                WBUI.popover.open(host, menu, { align: 'end', gap: 6 });
            } else {
                menu.hidden = false;
                menu.setAttribute('data-state', 'open');
            }
            host.setAttribute('data-state', 'open');
            toggle.setAttribute('aria-expanded', 'true');
            if (WBUI.layer) {
                WBUI.layer.push(layerId, {
                    element: menu,
                    trigger: toggle,
                    onDismiss: close
                });
            }
            var items = WBUI.$$<HTMLElement>('[role="menuitem"]', menu);
            var first = WBUI.roving ? WBUI.roving(items, null, 'Home', { orientation: 'vertical' }) : items[0];
            if (first && first.focus) { first.focus(); }
        };

        if (signal) {
            signal.addEventListener('abort', function () {
                if (isOpen()) { close(); }
            }, { once: true });
        }

        toggle.addEventListener('click', function (ev: Event) {
            ev.preventDefault();
            if (toggle.disabled || toggle.hidden) { return; }
            if (isOpen()) { close(); } else { open(); }
        }, signal ? { signal: signal } : undefined);

        toggle.addEventListener('keydown', function (ev: KeyboardEvent) {
            if (toggle.disabled || toggle.hidden) { return; }
            if ((ev.key === 'ArrowDown' || ev.key === 'Enter' || ev.key === ' ') && !isOpen()) {
                ev.preventDefault();
                open();
            }
        }, signal ? { signal: signal } : undefined);

        menu.addEventListener('keydown', function (ev: KeyboardEvent) {
            var key = ev.key;
            if (key === 'Tab') {
                close();
                return;
            }
            if (key !== 'ArrowDown' && key !== 'ArrowUp' && key !== 'Home' && key !== 'End') { return; }
            ev.preventDefault();
            var items = WBUI.$$<HTMLElement>('[role="menuitem"]', menu);
            var active = document.activeElement instanceof HTMLElement ? document.activeElement : null;
            var next = WBUI.roving
                ? WBUI.roving(items, active, key, { orientation: 'vertical', loop: true })
                : items[0];
            if (next && next.focus) { next.focus(); }
        }, signal ? { signal: signal } : undefined);

        menu.addEventListener('click', function (ev: Event) {
            var target = ev.target instanceof Element ? ev.target : null;
            var item = target ? target.closest<HTMLElement>('[role="menuitem"]') : null;
            if (!item || !menu.contains(item)) { return; }
            if (isItemDisabled(item)) {
                ev.preventDefault();
                return;
            }
            var isLink = item.tagName === 'A';
            var val = item.getAttribute('data-split-value') || '';
            if (primary && item.hasAttribute('data-split-promote')) {
                var label = (item.getAttribute('data-split-label') || item.textContent || '').trim();
                if (label) { primary.textContent = label; }
                if (val !== '') { primary.value = val; }
                host.dispatchEvent(new CustomEvent('wbui:split-change', {
                    bubbles: true,
                    detail: { value: val, label: label }
                }));
            }
            close();
            if (!isLink && toggle.isConnected && !toggle.hidden) {
                toggle.focus();
            }
        }, signal ? { signal: signal } : undefined);
    }

    function init(root: ParentNode): void {
        WBUI.each(WBUI.$$<HTMLElement>('[data-wb-split-btn]', root), function (host) {
            var setup = function (signal?: AbortSignal) { setupSplit(host, signal); };
            if (typeof WBUI.mount === 'function') {
                WBUI.mount(host, 'SplitButton', setup);
            } else if (WBUI.markOnce(host, 'SplitButton')) {
                setup();
            }
        });
    }

    WBUI.register(init);
})(window as WBUIGlobalHost);
