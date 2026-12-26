/* ui/priority_toolbar.ts — 优先级自适应工具栏 + 工作区可见动作命令入口：
 *   1. 布局只恢复本控件自身折叠的项（data-priority-overflowed），绝不展开业务隐藏项；
 *   2. 收集和执行时均核对连接状态、当前宿主、隐藏、禁用、inert 与祖先可见性；
 *   3. 溢出菜单支持方向键 / Home / End / Tab / Esc 与禁用项跳过，保持原按钮表单归属与确认；
 *   4. 命令入口支持输入/编辑区/IME/多实例快捷键分流，宿主销毁时释放 body 弹层与监听。 */
(function (global: WBUIGlobalHost) {
    'use strict';
    const uiWords = globalThis.document?.getElementById?.('words-ui')?.dataset;

    var WBUI = ((global.WBUI as WBUIRuntime | undefined) || (global.WBUI = {} as WBUIRuntime)) as WBUIRuntime;
    global.WBUI = WBUI;

    function isDisabled(el: HTMLElement): boolean {
        return (el as HTMLButtonElement).disabled === true ||
            el.getAttribute('aria-disabled') === 'true' ||
            el.hasAttribute('disabled');
    }

    function isTypingTarget(target: EventTarget | null): boolean {
        var el = target as HTMLElement | null;
        if (!el || !el.tagName) return false;
        if (el.isContentEditable) return true;
        if (el.closest && el.closest('[contenteditable="true"], [contenteditable=""], trix-editor')) return true;
        return /^(INPUT|TEXTAREA|SELECT)$/.test(el.tagName);
    }

    function hasHiddenAncestor(el: HTMLElement, stopAt: Element | null): boolean {
        var cur: HTMLElement | null = el.parentElement;
        while (cur) {
            if (cur.hidden || cur.hasAttribute('inert') || cur.getAttribute('aria-hidden') === 'true') return true;
            if (cur === stopAt) break;
            cur = cur.parentElement;
        }
        return false;
    }

    function hasAnyHiddenAncestor(el: HTMLElement): boolean {
        return !!el.closest('[inert], [aria-hidden="true"]') || hasHiddenAncestor(el, document.documentElement);
    }

    function isSelfOverflowed(el: HTMLElement, set?: Set<HTMLElement>): boolean {
        return (set ? set.has(el) : false) || el.hasAttribute('data-priority-overflowed');
    }

    function isActionCollectible(el: HTMLElement, host: Element, allowOverflowed: boolean): boolean {
        if (!el.isConnected || !host.contains(el)) return false;
        if (el.closest('[inert], [aria-hidden="true"]')) return false;
        if (el.hidden && !(allowOverflowed && el.hasAttribute('data-priority-overflowed'))) return false;
        if (hasHiddenAncestor(el, document.documentElement)) return false;
        return true;
    }

    function isActionExecutable(el: HTMLElement, host: Element, selfOverflowed?: Set<HTMLElement>): boolean {
        if (!el.isConnected || !host.contains(el)) return false;
        if (isDisabled(el)) return false;
        if (el.closest('[inert], [aria-hidden="true"]')) return false;
        if (el.hidden && !isSelfOverflowed(el, selfOverflowed)) return false;
        if (hasHiddenAncestor(el, document.documentElement)) return false;
        return true;
    }

    function itemLabel(el: HTMLElement): string {
        return (el.getAttribute('data-label') || el.getAttribute('aria-label') || (el.textContent || '')).replace(/\s+/g, ' ').trim();
    }

    function focusableMenuItems(menuEl: HTMLElement): HTMLElement[] {
        return Array.from(menuEl.querySelectorAll<HTMLElement>('[role="menuitem"]'));
    }

    function clickAction(orig: HTMLElement): void {
        var wasHidden = orig.hidden;
        if (wasHidden && (orig.hasAttribute('data-confirm') || orig.hasAttribute('data-confirm-danger'))) {
            orig.hidden = false;
            try { orig.click(); } finally { orig.hidden = true; }
        } else {
            orig.click();
        }
    }

    function initPriorityBars(scope: ParentNode): void {
        WBUI.each(WBUI.$$<HTMLElement>('[data-wb-priority-bar]', scope), function (bar) {
            var setup = function (signal?: AbortSignal) {
                const rawMore = bar.querySelector<HTMLButtonElement>('[data-priority-more]');
                const rawMenu = bar.querySelector<HTMLElement>('[data-priority-menu]');
                if (!rawMore || !rawMenu) return;
                const moreBtn: HTMLButtonElement = rawMore;
                const menuEl: HTMLElement = rawMenu;
                menuEl.setAttribute('role', 'menu');

                var selfOverflowed = new Set<HTMLElement>();

                function restoreSelfOverflowed(): void {
                    selfOverflowed.forEach(function (el) {
                        if (el.hasAttribute('data-priority-overflowed')) {
                            el.hidden = false;
                            el.removeAttribute('data-priority-overflowed');
                        }
                    });
                    selfOverflowed.clear();
                }

                function closeMenu(restoreFocus?: boolean): void {
                    menuEl.hidden = true;
                    moreBtn.setAttribute('aria-expanded', 'false');
                    if (restoreFocus && moreBtn.isConnected && !moreBtn.hidden) { moreBtn.focus(); }
                }

                function openMenu(focusFirst?: boolean): void {
                    if (moreBtn.hidden || !bar.isConnected) return;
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
                    if (!bar.isConnected) return;
                    var hostW = bar.clientWidth;
                    if (hostW <= 0) return;

                    // 只恢复本控件自己上次折叠的项，绝不展开业务/权限隐藏项。
                    restoreSelfOverflowed();
                    moreBtn.hidden = true;
                    menuEl.textContent = '';

                    var items = Array.from(bar.querySelectorAll<HTMLElement>('[data-priority]')).filter(function (el) {
                        return isActionCollectible(el, bar, false);
                    });
                    if (!items.length) {
                        moreBtn.removeAttribute('data-has-active');
                        closeMenu(false);
                        return;
                    }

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
                        sorted[k].setAttribute('data-priority-overflowed', '1');
                        selfOverflowed.add(sorted[k]);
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
                        if (isAct && !disabled) hasActive = true;

                        var proxy = document.createElement('button');
                        proxy.type = 'button';
                        proxy.setAttribute('role', 'menuitem');
                        proxy.className = 'wb-pbar-item' + (isAct ? ' is-active' : '');
                        if (disabled) {
                            proxy.disabled = true;
                            proxy.setAttribute('aria-disabled', 'true');
                        }
                        proxy.textContent = itemLabel(orig);
                        var sc = orig.getAttribute('data-shortcut');
                        if (sc) {
                            var kbd = document.createElement('kbd');
                            kbd.className = 'wb-pbar-kbd';
                            kbd.textContent = sc;
                            proxy.appendChild(kbd);
                        }
                        proxy.addEventListener('click', function () {
                            if (!isActionExecutable(orig, bar, selfOverflowed)) {
                                closeMenu(false);
                                layout();
                                return;
                            }
                            closeMenu(false);
                            clickAction(orig);
                            layout();
                        });
                        menuEl.appendChild(proxy);
                    });

                    if (hasActive) moreBtn.setAttribute('data-has-active', '1');
                    else moreBtn.removeAttribute('data-has-active');
                }

                var opts = signal ? { signal: signal } : undefined;
                moreBtn.addEventListener('click', function (e: MouseEvent) {
                    e.stopPropagation();
                    if (menuEl.hidden) { openMenu(true); } else { closeMenu(false); }
                }, opts);
                moreBtn.addEventListener('keydown', function (e: KeyboardEvent) {
                    if (e.isComposing) return;
                    if ((e.key === 'ArrowDown' || e.key === 'Enter' || e.key === ' ') && menuEl.hidden) {
                        e.preventDefault();
                        openMenu(true);
                    }
                }, opts);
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
                }, opts);

                document.addEventListener('click', function (e: MouseEvent) {
                    if (menuEl.hidden) return;
                    var target = e.target as Node | null;
                    if (target && !bar.contains(target)) closeMenu(false);
                }, opts);
                document.addEventListener('keydown', function (e: KeyboardEvent) {
                    if (e.key === 'Escape' && !menuEl.hidden) {
                        closeMenu(true);
                    }
                }, opts);

                if (typeof ResizeObserver === 'function') {
                    var ro = new ResizeObserver(function () { layout(); });
                    ro.observe(bar);
                    if (signal) {
                        signal.addEventListener('abort', function () {
                            ro.disconnect();
                            closeMenu(false);
                            restoreSelfOverflowed();
                        }, { once: true });
                    }
                } else {
                    global.addEventListener('resize', layout, opts);
                    if (signal) {
                        signal.addEventListener('abort', function () {
                            closeMenu(false);
                            restoreSelfOverflowed();
                        }, { once: true });
                    }
                }
                layout();
            };

            if (typeof WBUI.mount === 'function') {
                WBUI.mount(bar, 'PriorityToolbar', setup);
            } else if (WBUI.markOnce(bar, 'PriorityToolbar')) {
                setup(undefined);
            }
        });
    }

    // 多实例命令入口统一分流：同一页面多个工作区只响应聚焦所在实例（或首个可用可见实例）。
    interface CmdEntryReg {
        trigger: HTMLButtonElement;
        hostOf: () => HTMLElement | null;
        isOpen: () => boolean;
        open: () => void;
        close: () => void;
        containsNode: (n: Node | null) => boolean;
    }
    var cmdRegistry: CmdEntryReg[] = [];
    var globalCmdKeyBound = false;

    function pruneCmdRegistry(): void {
        for (var i = cmdRegistry.length - 1; i >= 0; i--) {
            if (!cmdRegistry[i].trigger.isConnected) {
                cmdRegistry[i].close();
                cmdRegistry.splice(i, 1);
            }
        }
    }

    function ensureGlobalCmdKey(): void {
        if (globalCmdKeyBound) return;
        globalCmdKeyBound = true;
        document.addEventListener('keydown', function (e: KeyboardEvent) {
            if (e.isComposing) return;
            if (!((e.ctrlKey || e.metaKey) && !e.altKey && !e.shiftKey && e.key.toLowerCase() === 'k')) return;
            pruneCmdRegistry();
            if (!cmdRegistry.length) return;

            var target = e.target as Node | null;
            // 已经打开的面板内按 Ctrl+K 直接关闭。
            var opened = cmdRegistry.find(function (r) { return r.isOpen(); });
            if (opened) {
                e.preventDefault();
                opened.close();
                return;
            }
            // 输入框、可编辑区、选择器内不得抢占 Ctrl+K。
            if (isTypingTarget(e.target)) return;

            var usable = cmdRegistry.filter(function (r) {
                return r.trigger.isConnected && !isDisabled(r.trigger) && !r.trigger.hidden && !hasAnyHiddenAncestor(r.trigger);
            });
            if (!usable.length) return;

            // 优先匹配焦点所在的工作区宿主；否则落到首个可用实例。
            var match = usable.find(function (r) {
                if (r.containsNode(target)) return true;
                var h = r.hostOf();
                return !!(h && target && h.contains(target));
            }) || usable[0];

            e.preventDefault();
            match.open();
        });
    }

    function initCommandLaunchers(scope: ParentNode): void {
        ensureGlobalCmdKey();
        WBUI.each(WBUI.$$<HTMLButtonElement>('[data-wb-cmd-trigger]', scope), function (trigger) {
            var setup = function (signal?: AbortSignal) {
                var scopeSel = trigger.getAttribute('data-wb-cmd-scope') || '';
                var dlg: HTMLElement | null = null;
                var listEl: HTMLElement | null = null;
                var searchEl: HTMLInputElement | null = null;
                var lastFocus: HTMLElement | null = null;
                var activeIdx = -1;
                var composing = false;
                var entries: Array<{ el: HTMLElement; host: HTMLElement; label: string; shortcut: string; disabled: boolean; node?: HTMLButtonElement }> = [];

                function resolveHost(): HTMLElement | null {
                    if (scopeSel) {
                        var scoped = document.querySelector<HTMLElement>(scopeSel);
                        if (scoped && scoped.isConnected) return scoped;
                    }
                    return trigger.closest<HTMLElement>('[data-wb-priority-bar], .page-actions');
                }

                function collect(): Array<{ el: HTMLElement; host: HTMLElement; label: string; shortcut: string; disabled: boolean }> {
                    var host = resolveHost();
                    if (!host || !host.isConnected || hasAnyHiddenAncestor(host) || host.hidden) return [];
                    var nodes = Array.from(host.querySelectorAll<HTMLElement>('a[href], button'));
                    return nodes.filter(function (el) {
                        if (el === trigger || el.hasAttribute('data-wb-cmd-trigger') || el.hasAttribute('data-priority-more')) return false;
                        if (el.closest('[data-priority-menu]')) return false;
                        if (!isActionCollectible(el, host!, true)) return false;
                        return !!itemLabel(el);
                    }).map(function (el) {
                        return {
                            el: el,
                            host: host!,
                            label: itemLabel(el),
                            shortcut: el.getAttribute('data-shortcut') || '',
                            disabled: isDisabled(el)
                        };
                    });
                }

                function closeDlg(restoreFocus = true): void {
                    if (!dlg || dlg.hidden) return;
                    dlg.hidden = true;
                    if (restoreFocus && lastFocus && lastFocus.isConnected && !isDisabled(lastFocus) && !lastFocus.hidden && !hasAnyHiddenAncestor(lastFocus)) {
                        lastFocus.focus();
                    }
                    lastFocus = null;
                }

                function destroyDlg(): void {
                    if (dlg) {
                        dlg.remove();
                        dlg = null;
                        listEl = null;
                        searchEl = null;
                    }
                    entries = [];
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

                function runItem(it: { el: HTMLElement; host: HTMLElement; disabled: boolean }): void {
                    var liveHost = resolveHost();
                    if (it.disabled || !liveHost || liveHost !== it.host || !isActionExecutable(it.el, liveHost)) {
                        closeDlg(true);
                        return;
                    }
                    closeDlg(false);
                    clickAction(it.el);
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
                    if (dlg && dlg.isConnected) return;
                    dlg = document.createElement('div');
                    dlg.className = 'wb-cmd-backdrop';
                    dlg.setAttribute('data-wb-cmd-dialog', '');
                    dlg.hidden = true;
                    var panel = document.createElement('div');
                    panel.className = 'wb-cmd-panel';
                    panel.setAttribute('role', 'dialog');
                    panel.setAttribute('aria-modal', 'true');
                    panel.setAttribute('aria-label', trigger.getAttribute('aria-label') || (uiWords?.uiCmdOpen || '快捷命令'));
                    searchEl = document.createElement('input');
                    searchEl.type = 'search';
                    searchEl.className = 'form-input wb-cmd-search';
                    searchEl.placeholder = trigger.getAttribute('data-placeholder') || (uiWords?.uiFindCommand || '搜索当前工具栏动作…');
                    searchEl.setAttribute('autocomplete', 'off');
                    listEl = document.createElement('div');
                    listEl.className = 'wb-cmd-list';
                    listEl.setAttribute('role', 'listbox');
                    panel.appendChild(searchEl);
                    panel.appendChild(listEl);
                    dlg.appendChild(panel);
                    document.body.appendChild(dlg);

                    dlg.addEventListener('click', function (e) { if (e.target === dlg) closeDlg(true); });
                    searchEl.addEventListener('compositionstart', function () { composing = true; });
                    searchEl.addEventListener('compositionend', function () { composing = false; filterList(); });
                    searchEl.addEventListener('input', function () { if (!composing) filterList(); });
                    searchEl.addEventListener('keydown', function (e) {
                        if (composing || e.isComposing) return;
                        if (e.key === 'Escape') { e.preventDefault(); e.stopPropagation(); closeDlg(true); return; }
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
                    if (!trigger.isConnected || isDisabled(trigger) || trigger.hidden || hasAnyHiddenAncestor(trigger)) return;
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
                    empty.textContent = (uiWords?.uiNoCommands || '没有匹配的动作');
                    empty.hidden = true;
                    listEl!.appendChild(empty);

                    searchEl!.value = '';
                    dlg!.hidden = false;
                    filterList();
                    searchEl!.focus();
                }

                var reg: CmdEntryReg = {
                    trigger: trigger,
                    hostOf: resolveHost,
                    isOpen: function () { return !!(dlg && dlg.isConnected && !dlg.hidden); },
                    open: openDlg,
                    close: function () { closeDlg(true); },
                    containsNode: function (n) { return !!(dlg && n && dlg.contains(n)); }
                };
                cmdRegistry.push(reg);

                trigger.addEventListener('click', function (e) {
                    e.preventDefault();
                    openDlg();
                }, signal ? { signal: signal } : undefined);

                if (signal) {
                    signal.addEventListener('abort', function () {
                        var idx = cmdRegistry.indexOf(reg);
                        if (idx >= 0) cmdRegistry.splice(idx, 1);
                        destroyDlg();
                    }, { once: true });
                }
            };

            if (typeof WBUI.mount === 'function') {
                WBUI.mount(trigger, 'CmdLauncher', setup);
            } else if (WBUI.markOnce(trigger, 'CmdLauncher')) {
                setup(undefined);
            }
        });
    }

    function init(scope: ParentNode): void {
        initPriorityBars(scope);
        initCommandLaunchers(scope);
    }

    WBUI.register(init);
})(window as WBUIGlobalHost);
