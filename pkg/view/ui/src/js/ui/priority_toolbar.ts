/* ui/priority_toolbar.ts — 优先级自适应工具栏：宽不够时按优先级把次要项收进溢出菜单并透传激活状态点。 */
(function (global: WBUIGlobalHost) {
    'use strict';

    var WBUI = ((global.WBUI as WBUIRuntime | undefined) || (global.WBUI = {} as WBUIRuntime)) as WBUIRuntime;
    global.WBUI = WBUI;

    function init(scope: ParentNode): void {
        WBUI.each(WBUI.$$('[data-wb-priority-bar]', scope), function (bar) {
            if (!WBUI.markOnce(bar, 'PriorityToolbar')) return;
            const rawMore = bar.querySelector<HTMLButtonElement>('[data-priority-more]');
            const rawMenu = bar.querySelector<HTMLElement>('[data-priority-menu]');
            if (!rawMore || !rawMenu) return;
            const moreBtn: HTMLButtonElement = rawMore;
            const menuEl: HTMLElement = rawMenu;

            var items = Array.from(bar.querySelectorAll<HTMLElement>('[data-priority]'));
            if (!items.length) return;

            function closeMenu(): void {
                menuEl.hidden = true;
                moreBtn.setAttribute('aria-expanded', 'false');
            }

            function layout(): void {
                var hostW = bar.clientWidth;
                if (hostW <= 0) return;

                // 先全量展开测量总需宽度，再按高优先级数值从大到小折叠进更多菜单。
                for (var i = 0; i < items.length; i++) {
                    items[i].hidden = false;
                }
                moreBtn.hidden = true;
                menuEl.textContent = '';

                if (bar.scrollWidth <= hostW) {
                    moreBtn.removeAttribute('data-has-active');
                    closeMenu();
                    return;
                }

                moreBtn.hidden = false;
                var sorted = items.slice().sort(function (a, b) {
                    var pa = parseInt(a.getAttribute('data-priority') || '5', 10) || 5;
                    var pb = parseInt(b.getAttribute('data-priority') || '5', 10) || 5;
                    return pb - pa;
                });

                var overflowed: HTMLElement[] = [];
                for (var k = 0; k < sorted.length; k++) {
                    if (bar.scrollWidth <= hostW) break;
                    sorted[k].hidden = true;
                    overflowed.push(sorted[k]);
                }

                if (!overflowed.length) {
                    moreBtn.hidden = true;
                    moreBtn.removeAttribute('data-has-active');
                    closeMenu();
                    return;
                }

                var hasActive = false;
                overflowed.forEach(function (orig) {
                    var isAct = orig.classList.contains('is-active') || orig.getAttribute('aria-pressed') === 'true';
                    if (isAct) hasActive = true;

                    var proxy = document.createElement('button');
                    proxy.type = 'button';
                    proxy.className = 'wb-pbar-item' + (isAct ? ' is-active' : '');
                    proxy.textContent = orig.getAttribute('data-label') || (orig.textContent || '').trim();
                    proxy.addEventListener('click', function () {
                        closeMenu();
                        orig.click();
                        layout();
                    });
                    menuEl.appendChild(proxy);
                });

                if (hasActive) moreBtn.setAttribute('data-has-active', '1');
                else moreBtn.removeAttribute('data-has-active');
            }

            moreBtn.addEventListener('click', function (e: MouseEvent) {
                e.stopPropagation();
                var open = menuEl.hidden;
                menuEl.hidden = !open;
                moreBtn.setAttribute('aria-expanded', open ? 'true' : 'false');
            });

            var bindLifecycle = function (signal?: AbortSignal) {
                var onDocClick = function (e: MouseEvent) {
                    if (menuEl.hidden) return;
                    var target = e.target as Node | null;
                    if (target && !bar.contains(target)) closeMenu();
                };
                var onDocKeydown = function (e: KeyboardEvent) {
                    if (e.key === 'Escape' && !menuEl.hidden) {
                        closeMenu();
                        moreBtn.focus();
                    }
                };
                var opts = signal ? { signal: signal } : undefined;
                document.addEventListener('click', onDocClick, opts);
                document.addEventListener('keydown', onDocKeydown, opts);

                if (typeof ResizeObserver === 'function') {
                    var ro = new ResizeObserver(function () { layout(); });
                    ro.observe(bar);
                    if (signal) {
                        signal.addEventListener('abort', function () { ro.disconnect(); });
                    }
                } else {
                    global.addEventListener('resize', layout, opts);
                }
            };
            if (typeof WBUI.mount === 'function') {
                WBUI.mount(bar, 'PriorityBarLifecycle', bindLifecycle);
            } else {
                bindLifecycle(undefined);
            }
            layout();
        });
    }

    WBUI.register(init);
})(window as WBUIGlobalHost);
