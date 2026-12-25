/* ui/priority_toolbar.ts — 优先级自适应工具栏 + 工作区可见动作命令入口：
 *   1. 宽不够时按 data-priority 数值从大到小把次要项收进溢出菜单并透传激活状态点；
 *   2. 溢出菜单支持方向键 / Home / End / Tab / Esc 与禁用项跳过，保持原按钮表单归属与确认；
 *   3. 可选 [data-wb-cmd-trigger] 打开可搜索动作面板，仅收集当前工具栏内的可见动作，
 *      不遍历后台路由、不吞 IME 组合输入、不劫持浏览器 Ctrl+F、禁用项不可触发。 */
(function (global: WBUIGlobalHost) {
    'use strict';

    var WBUI = ((global.WBUI as WBUIRuntime | undefined) || (global.WBUI = {} as WBUIRuntime)) as WBUIRuntime;
    global.WBUI = WBUI;

    function isDisabled(el: HTMLElement): boolean {
        return (el as HTMLButtonElement).disabled === true ||
            el.getAttribute('aria-disabled') === 'true' ||
            el.hasAttribute('disabled');
    }

    function itemLabel(el: HTMLElement): string {
        return (el.getAttribute('data-label') || el.getAttribute('aria-label') || (el.textContent || '')).replace(/\s+/g, ' ').trim();
    }

    function focusableMenuItems(menuEl: HTMLElement): HTMLElement[] {
        return Array.from(menuEl.querySelectorAll<HTMLElement>('[role="menuitem"]'));
    }

    function initPriorityBars(scope: ParentNode): void {
        WBUI.each(WBUI.$$('[data-wb-priority-bar]', scope), function (bar) {
            if (!WBUI.markOnce(bar, 'PriorityToolbar')) return;
            const rawMore = bar.querySelector<HTMLButtonElement>('[data-priority-more]');
            const rawMenu = bar.querySelector<HTMLElement>('[data-priority-menu]');
            if (!rawMore || !rawMenu) return;
            const moreBtn: HTMLButtonElement = rawMore;
            const menuEl: HTMLElement = rawMenu;
            menuEl.setAttribute('role', 'menu');

            var items = Array.from(bar.querySelectorAll<HTMLElement>('[data-priority]'));
            if (!items.length) {
                moreBtn.hidden = true;
                return;
            }

            function closeMenu(restoreFocus?: boolean): void {
                menuEl.hidden = true;
                moreBtn.setAttribute('aria-expanded', 'false');
                if (restoreFocus) { moreBtn.focus(); }
            }

            function openMenu(focusFirst?: boolean): void {
                if (moreBtn.hidden) return;
                menuEl.hidden = false;
                moreBtn.setAttribute('aria-expanded', 'true');
                if (focusFirst) {
                    var menuItems = focusableMenuItems(menuEl);
                    var first = WBUI.roving
                        ? WBUI.roving(menuItems, null, 'Home', { orientation: 'vertical' })
                        : menuItems.find(function (el) { return !isDisabled(el); });
                    if (first) { first.focus(); }
                }
            }

            function layout(): void {
                var hostW = bar.clientWidth;
                if (hostW <= 0) return;

                // 先全量展开测量总需宽度，再按优先级数值从大到小折叠进更多菜单。
                for (var i = 0; i < items.length; i++) {
                    items[i].hidden = false;
                }
                moreBtn.hidden = true;
                menuEl.textContent = '';

                if (bar.scrollWidth <= hostW) {
                    moreBtn.removeAttribute('data-has-active');
                    closeMenu(false);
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
                    closeMenu(false);
                    return;
                }

                var hasActive = false;
                overflowed.forEach(function (orig) {
                    var isAct = orig.classList.contains('is-active') || orig.getAttribute('aria-pressed') === 'true';
                    var disabled = isDisabled(orig);
                    if (isAct) hasActive = true;

                    var proxy = document.createElement('button');
                    proxy.type = 'button';
                    proxy.setAttribute('role', 'menuitem');
                    proxy.className = 'wb-pbar-item' + (isAct ? ' is-active' : '');
                    if (disabled) {
                        proxy.disabled = true;
                        proxy.setAttribute('aria-disabled', 'true');
                    }
                    var label = itemLabel(orig);
                    proxy.textContent = label;
                    var sc = orig.getAttribute('data-shortcut');
                    if (sc) {
                        var kbd = document.createElement('kbd');
                        kbd.className = 'wb-pbar-kbd';
                        kbd.textContent = sc;
                        proxy.appendChild(kbd);
                    }
                    proxy.addEventListener('click', function () {
                        if (isDisabled(orig)) return;
                        closeMenu(false);
                        // 临时恢复可点击态以兼容部分浏览器对 hidden 节点/锚点的表单或确认定位。
                        var wasHidden = orig.hidden;
                        if (wasHidden && orig.hasAttribute('data-confirm')) {
                            orig.hidden = false;
                            orig.click();
                            orig.hidden = true;
                        } else {
                            orig.click();
                        }
                        layout();
                    });
                    menuEl.appendChild(proxy);
                });

                if (hasActive) moreBtn.setAttribute('data-has-active', '1');
                else moreBtn.removeAttribute('data-has-active');
            }

            moreBtn.addEventListener('click', function (e: MouseEvent) {
                e.stopPropagation();
                if (menuEl.hidden) { openMenu(true); } else { closeMenu(false); }
            });
            moreBtn.addEventListener('keydown', function (e: KeyboardEvent) {
                if (e.isComposing) return;
                if ((e.key === 'ArrowDown' || e.key === 'Enter' || e.key === ' ') && menuEl.hidden) {
                    e.preventDefault();
                    openMenu(true);
                }
            });
            menuEl.addEventListener('keydown', function (e: KeyboardEvent) {
                if (e.isComposing) return;
                if (e.key === 'Tab') { closeMenu(false); return; }
                if (e.key === 'Escape') {
                    e.preventDefault();
                    e.stopPropagation();
                    closeMenu(true);
                    return;
                }
                if (e.key !== 'ArrowDown' && e.key !== 'ArrowUp' && e.key !== 'Home' && e.key !== 'End') return;
                e.preventDefault();
                var menuItems = focusableMenuItems(menuEl);
                var active = document.activeElement instanceof HTMLElement ? document.activeElement : null;
                var next = WBUI.roving
                    ? WBUI.roving(menuItems, active, e.key, { orientation: 'vertical', loop: true })
                    : menuItems.find(function (el) { return !isDisabled(el); });
                if (next) { next.focus(); }
            });

            var bindLifecycle = function (signal?: AbortSignal) {
                var onDocClick = function (e: MouseEvent) {
                    if (menuEl.hidden) return;
                    var target = e.target as Node | null;
                    if (target && !bar.contains(target)) closeMenu(false);
                };
                var onDocKeydown = function (e: KeyboardEvent) {
                    if (e.key === 'Escape' && !menuEl.hidden) {
                        closeMenu(true);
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

    function initCommandLaunchers(scope: ParentNode): void {
        WBUI.each(WBUI.$$<HTMLButtonElement>('[data-wb-cmd-trigger]', scope), function (trigger) {
            if (!WBUI.markOnce(trigger, 'CmdLauncher')) return;
            var scopeSel = trigger.getAttribute('data-wb-cmd-scope') || '';
            var dlg: HTMLElement | null = null;
            var listEl: HTMLElement | null = null;
            var searchEl: HTMLInputElement | null = null;
            var lastFocus: HTMLElement | null = null;
            var activeIdx = -1;
            var composing = false;
            var entries: Array<{ el: HTMLElement; label: string; shortcut: string; disabled: boolean; node?: HTMLButtonElement }> = [];

            function collect(): Array<{ el: HTMLElement; label: string; shortcut: string; disabled: boolean }> {
                var host: ParentNode | null = scopeSel ? document.querySelector(scopeSel) : trigger.closest('[data-wb-priority-bar], .page-actions');
                if (!host) return [];
                var nodes = Array.from(host.querySelectorAll<HTMLElement>('a[href], button'));
                return nodes.filter(function (el) {
                    if (el === trigger || el.hasAttribute('data-wb-cmd-trigger') || el.hasAttribute('data-priority-more')) return false;
                    if (el.closest('[data-priority-menu]')) return false;
                    return !!itemLabel(el);
                }).map(function (el) {
                    return {
                        el: el,
                        label: itemLabel(el),
                        shortcut: el.getAttribute('data-shortcut') || '',
                        disabled: isDisabled(el)
                    };
                });
            }

            function closeDlg(): void {
                if (!dlg || dlg.hidden) return;
                dlg.hidden = true;
                if (lastFocus && lastFocus.isConnected) { lastFocus.focus(); }
                lastFocus = null;
            }

            function visibleEntries() {
                return entries.filter(function (it) { return it.node && !it.node.hidden; });
            }

            function setHighlight(idx: number): void {
                var vis = visibleEntries();
                var enabled = vis.filter(function (it) { return !it.disabled; });
                if (!enabled.length) {
                    activeIdx = -1;
                    entries.forEach(function (it) { if (it.node) it.node.classList.remove('is-active'); });
                    return;
                }
                if (idx < 0) idx = enabled.length - 1;
                if (idx >= enabled.length) idx = 0;
                activeIdx = idx;
                entries.forEach(function (it) {
                    if (it.node) it.node.classList.toggle('is-active', it === enabled[idx]);
                });
            }

            function runItem(it: { el: HTMLElement; disabled: boolean }): void {
                if (it.disabled || isDisabled(it.el)) return;
                closeDlg();
                var wasHidden = it.el.hidden;
                if (wasHidden && it.el.hasAttribute('data-confirm')) {
                    it.el.hidden = false;
                    it.el.click();
                    it.el.hidden = true;
                } else {
                    it.el.click();
                }
            }

            function filterList(): void {
                if (!listEl || !searchEl) return;
                var q = searchEl.value.trim().toLowerCase();
                var shown = 0;
                entries.forEach(function (it) {
                    var hit = !q || it.label.toLowerCase().indexOf(q) >= 0 || it.shortcut.toLowerCase().indexOf(q) >= 0;
                    if (it.node) { it.node.hidden = !hit; }
                    if (hit) shown++;
                });
                var empty = listEl.querySelector<HTMLElement>('[data-cmd-empty]');
                if (empty) empty.hidden = shown > 0;
                setHighlight(0);
            }

            function ensureDlg(): void {
                if (dlg) return;
                dlg = document.createElement('div');
                dlg.className = 'wb-cmd-backdrop';
                dlg.setAttribute('data-wb-cmd-dialog', '');
                dlg.hidden = true;
                var panel = document.createElement('div');
                panel.className = 'wb-cmd-panel';
                panel.setAttribute('role', 'dialog');
                panel.setAttribute('aria-modal', 'true');
                panel.setAttribute('aria-label', trigger.getAttribute('aria-label') || '快捷命令');
                searchEl = document.createElement('input');
                searchEl.type = 'search';
                searchEl.className = 'form-input wb-cmd-search';
                searchEl.placeholder = trigger.getAttribute('data-placeholder') || '搜索当前工具栏动作…';
                searchEl.setAttribute('autocomplete', 'off');
                listEl = document.createElement('div');
                listEl.className = 'wb-cmd-list';
                listEl.setAttribute('role', 'listbox');
                panel.appendChild(searchEl);
                panel.appendChild(listEl);
                dlg.appendChild(panel);
                document.body.appendChild(dlg);

                dlg.addEventListener('click', function (e) { if (e.target === dlg) closeDlg(); });
                searchEl.addEventListener('compositionstart', function () { composing = true; });
                searchEl.addEventListener('compositionend', function () { composing = false; filterList(); });
                searchEl.addEventListener('input', function () { if (!composing) filterList(); });
                searchEl.addEventListener('keydown', function (e) {
                    if (composing || e.isComposing) return;
                    if (e.key === 'Escape') { e.preventDefault(); e.stopPropagation(); closeDlg(); return; }
                    if (e.key === 'ArrowDown') { e.preventDefault(); setHighlight(activeIdx + 1); return; }
                    if (e.key === 'ArrowUp') { e.preventDefault(); setHighlight(activeIdx - 1); return; }
                    if (e.key === 'Enter') {
                        e.preventDefault();
                        var enabled = visibleEntries().filter(function (it) { return !it.disabled; });
                        if (activeIdx >= 0 && enabled[activeIdx]) runItem(enabled[activeIdx]);
                    }
                });
            }

            function openDlg(): void {
                ensureDlg();
                lastFocus = document.activeElement instanceof HTMLElement ? document.activeElement : trigger;
                entries = collect().map(function (c) { return Object.assign({}, c); });
                listEl!.textContent = '';
                entries.forEach(function (it) {
                    var btn = document.createElement('button');
                    btn.type = 'button';
                    btn.className = 'wb-cmd-item';
                    btn.setAttribute('role', 'option');
                    if (it.disabled) {
                        btn.disabled = true;
                        btn.setAttribute('aria-disabled', 'true');
                    }
                    var span = document.createElement('span');
                    span.textContent = it.label;
                    btn.appendChild(span);
                    if (it.shortcut) {
                        var kbd = document.createElement('kbd');
                        kbd.className = 'wb-pbar-kbd';
                        kbd.textContent = it.shortcut;
                        btn.appendChild(kbd);
                    }
                    btn.addEventListener('click', function () { runItem(it); });
                    it.node = btn;
                    listEl!.appendChild(btn);
                });
                var empty = document.createElement('p');
                empty.className = 'wb-cmd-empty';
                empty.setAttribute('data-cmd-empty', '');
                empty.textContent = '没有匹配的动作';
                empty.hidden = true;
                listEl!.appendChild(empty);

                searchEl!.value = '';
                dlg!.hidden = false;
                filterList();
                searchEl!.focus();
            }

            trigger.addEventListener('click', function (e) {
                e.preventDefault();
                openDlg();
            });

            var bindKey = function (signal?: AbortSignal) {
                var onKey = function (e: KeyboardEvent) {
                    if (e.isComposing) return;
                    if ((e.ctrlKey || e.metaKey) && !e.altKey && !e.shiftKey && e.key.toLowerCase() === 'k') {
                        if (!trigger.isConnected) return;
                        e.preventDefault();
                        if (dlg && !dlg.hidden) closeDlg();
                        else openDlg();
                    }
                };
                document.addEventListener('keydown', onKey, signal ? { signal: signal } : undefined);
            };
            if (typeof WBUI.mount === 'function') {
                WBUI.mount(trigger, 'CmdLauncherKey', bindKey);
            } else {
                bindKey(undefined);
            }
        });
    }

    function init(scope: ParentNode): void {
        initPriorityBars(scope);
        initCommandLaunchers(scope);
    }

    WBUI.register(init);
})(window as WBUIGlobalHost);
