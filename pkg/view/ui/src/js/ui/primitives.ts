/* ui/primitives.js — 无框架 Headless 交互原语内核（layer / popover / roving）。
 *
 * 吸收 Radix / Base UI / shadcn 的核心分层，但不引入虚拟 DOM：
 *   1. _util 的 WBUI.mount —— 用 AbortController 托管监听，节点移除时 WBUI.dispose 自动解绑；
 *   2. WBUI.layer    —— 统一叠层栈，全局 1 套 Esc / pointerdown 捕获监听，永远只关栈顶；
 *   3. WBUI.popover  —— 原生 Top-Layer (popover="manual") + 视口边界自动翻转定位；
 *   4. WBUI.roving   —— 统一 Arrow / Home / End 键盘漫游（自动跳过 disabled / hidden）。
 */
(function (global: WBUIGlobalHost) {
    'use strict';

    var WBUI = (global.WBUI as WBUIRuntime | undefined) || (global.WBUI = {} as WBUIRuntime);
    global.WBUI = WBUI;

    // ── 2. WBUI.layer（统一叠层栈）────────────────────────────────────────────
    interface StackItem extends WBUILayerEntry {
        id: string;
    }

    var stack: StackItem[] = [];

    function removeFromStack(id: string): StackItem | null {
        for (var i = stack.length - 1; i >= 0; i--) {
            if (stack[i].id === id) {
                return stack.splice(i, 1)[0];
            }
        }
        return null;
    }

    function pruneDisconnected(): void {
        for (var i = stack.length - 1; i >= 0; i--) {
            var el = stack[i].element;
            if (el && el.isConnected === false) {
                stack.splice(i, 1);
            }
        }
    }

    function topItem(): StackItem | null {
        pruneDisconnected();
        return stack.length > 0 ? stack[stack.length - 1] : null;
    }

    function containsNode(root: Element | null | undefined, node: Node | null): boolean {
        return !!(root && node && typeof root.contains === 'function' && root.contains(node));
    }

    var layerApi: WBUILayerApi = {
        push: function (id, entry) {
            if (!id || !entry || typeof entry.onDismiss !== 'function') return;
            removeFromStack(id);
            stack.push({
                id: id,
                element: entry.element || null,
                trigger: entry.trigger || null,
                onDismiss: entry.onDismiss,
                closeOnEscape: entry.closeOnEscape,
                closeOnOutside: entry.closeOnOutside,
                restoreFocus: entry.restoreFocus
            });
        },
        pop: function (id) {
            removeFromStack(id);
        },
        top: function () {
            return topItem();
        },
        isTop: function (id) {
            var cur = topItem();
            return !!(cur && cur.id === id);
        },
        size: function () {
            pruneDisconnected();
            return stack.length;
        }
    };

    document.addEventListener('keydown', function (e) {
        if (e.key !== 'Escape') return;
        var cur = topItem();
        if (!cur || cur.closeOnEscape === false) return;
        e.preventDefault();
        e.stopPropagation();
        removeFromStack(cur.id);
        cur.onDismiss('escape');
        if (cur.restoreFocus !== false && cur.trigger instanceof HTMLElement && cur.trigger.isConnected) {
            cur.trigger.focus();
        }
    }, true);

    document.addEventListener('pointerdown', function (e) {
        var cur = topItem();
        if (!cur || cur.closeOnOutside === false) return;
        var target = e.target instanceof Node ? e.target : null;
        if (!target) return;
        if (containsNode(cur.element, target) || containsNode(cur.trigger, target)) return;
        removeFromStack(cur.id);
        cur.onDismiss('outside');
    }, true);

    WBUI.layer = layerApi;

    // ── 3. WBUI.popover（原生 Top-Layer + 视口边界自动翻转定位）───────────────
    function supportsPopover(el: HTMLElement): boolean {
        return typeof (el as HTMLElement & { showPopover?: () => void }).showPopover === 'function';
    }

    function reposition(trigger: Element, panel: HTMLElement, opts?: WBUIPopoverOptions): void {
        if (!trigger || !panel || typeof trigger.getBoundingClientRect !== 'function') return;
        var gap = (opts && typeof opts.gap === 'number') ? opts.gap : 4;
        var edge = (opts && typeof opts.edge === 'number') ? opts.edge : 8;
        var align = (opts && opts.align) || 'start';
        var vw = global.innerWidth || document.documentElement.clientWidth || 1024;
        var vh = global.innerHeight || document.documentElement.clientHeight || 768;

        // 测量前解除原容器的绝对定位约束，避免窄滚动区或旧位置改变测量结果。
        panel.style.position = 'fixed';
        panel.style.inset = 'auto';
        panel.style.margin = '0';
        var tr = trigger.getBoundingClientRect();
        if (opts && opts.matchWidth) {
            panel.style.minWidth = Math.max(0, Math.min(Math.round(tr.width), vw - edge * 2)) + 'px';
        }
        panel.style.maxWidth = Math.max(120, vw - edge * 2) + 'px';

        var pr = panel.getBoundingClientRect();
        var pw = panel.offsetWidth || pr.width || tr.width || 160;
        var ph = panel.offsetHeight || pr.height || 160;

        var left = align === 'end' ? (tr.right - pw) : tr.left;
        if (left + pw > vw - edge) left = vw - edge - pw;
        if (left < edge) left = edge;

        var side: 'top' | 'bottom' = (opts && opts.preferSide === 'top') ? 'top' : 'bottom';
        var top: number;
        if (side === 'top') {
            top = tr.top - gap - ph;
            if (top < edge && tr.bottom + gap + ph <= vh - edge) {
                top = tr.bottom + gap;
                side = 'bottom';
            } else if (top < edge) {
                top = edge;
            }
        } else {
            top = tr.bottom + gap;
            if (top + ph > vh - edge && tr.top - gap - ph >= edge) {
                top = tr.top - gap - ph;
                side = 'top';
            } else if (top + ph > vh - edge) {
                top = Math.max(edge, vh - edge - ph);
            }
        }

        panel.style.left = Math.round(left) + 'px';
        panel.style.top = Math.round(top) + 'px';
        panel.setAttribute('data-side', side);
        panel.setAttribute('data-align', align);
    }

    // ── 3b. WBUI.motion（物理退场过渡协调与原生 Top-Layer 探测）────────────────
    var supportsDisplayTransitionCache: boolean | undefined;
    var closeSeqs = new WeakMap<Element, number>();
    var closeTimers = new WeakMap<Element, number>();

    function prefersReduced(): boolean {
        try {
            return typeof global.matchMedia === 'function' && global.matchMedia('(prefers-reduced-motion: reduce)').matches;
        } catch (_) {
            return false;
        }
    }

    function canTransitionDisplay(): boolean {
        if (supportsDisplayTransitionCache !== undefined) { return supportsDisplayTransitionCache; }
        if (!global.CSS || typeof global.CSS.supports !== 'function' || !document.body) {
            return false;
        }
        if (!global.CSS.supports('transition-behavior', 'allow-discrete')) {
            supportsDisplayTransitionCache = false;
            return false;
        }
        var probe = document.createElement('div');
        probe.style.cssText = 'transition: display 1s allow-discrete !important; display: block;';
        document.body.appendChild(probe);
        if (typeof global.getComputedStyle === 'function') {
            global.getComputedStyle(probe).display;
            probe.style.display = 'none';
            supportsDisplayTransitionCache = global.getComputedStyle(probe).display === 'block';
        } else {
            supportsDisplayTransitionCache = false;
        }
        probe.remove();
        return supportsDisplayTransitionCache;
    }

    function supportsTopLayerExit(): boolean {
        return !!(global.CSS && typeof global.CSS.supports === 'function' &&
            global.CSS.supports('overlay', 'auto') && canTransitionDisplay());
    }

    function cancelClose(el: Element | null | undefined): void {
        if (!el) return;
        closeSeqs.set(el, (closeSeqs.get(el) || 0) + 1);
        var timer = closeTimers.get(el);
        if (timer !== undefined && typeof global.clearTimeout === 'function') {
            global.clearTimeout(timer);
        }
        closeTimers.delete(el);
        el.removeAttribute('data-closing');
    }

    function runClose(el: HTMLElement | null | undefined, finish: () => void, opts?: WBUIMotionCloseOptions): void {
        cancelClose(el);
        if (!el || (opts && opts.immediate) || prefersReduced() ||
            typeof global.getComputedStyle !== 'function' ||
            (opts && opts.topLayer && supportsTopLayerExit())) {
            finish();
            return;
        }
        var seq = (closeSeqs.get(el) || 0) + 1;
        closeSeqs.set(el, seq);
        el.setAttribute('data-closing', '');

        var anims = typeof el.getAnimations === 'function' ? el.getAnimations({ subtree: true }) : null;
        var dur = typeof WBUI.transitionTime === 'function' ? WBUI.transitionTime(el) : 0;
        if ((anims && anims.length === 0) || (!anims && dur <= 0)) {
            el.removeAttribute('data-closing');
            finish();
            return;
        }

        var finished = false;
        var done = function () {
            if (finished) return;
            finished = true;
            var timer = closeTimers.get(el);
            if (timer !== undefined && typeof global.clearTimeout === 'function') {
                global.clearTimeout(timer);
            }
            closeTimers.delete(el);
            if (closeSeqs.get(el) !== seq) return;
            el.removeAttribute('data-closing');
            finish();
        };

        var maxWait = Math.min((opts && opts.timeout) || 600, Math.max(dur + 80, 120));
        if (typeof global.setTimeout === 'function') {
            closeTimers.set(el, global.setTimeout(done, maxWait));
        }
        if (anims && anims.length > 0 && typeof Promise !== 'undefined' && typeof Promise.allSettled === 'function') {
            Promise.allSettled(anims.map(function (a) { return a.finished; })).then(done);
        }
    }

    var motionApi: WBUIMotionApi = {
        prefersReduced: prefersReduced,
        canTransitionDisplay: canTransitionDisplay,
        supportsTopLayerExit: supportsTopLayerExit,
        cancel: cancelClose,
        close: runClose
    };
    WBUI.motion = motionApi;

    var popoverCtrls = new WeakMap<HTMLElement, AbortController>();

    WBUI.popover = {
        open: function (trigger, panel, opts) {
            if (!panel) return;
            motionApi.cancel(panel);
            var prevCtrl = popoverCtrls.get(panel);
            if (prevCtrl) { prevCtrl.abort(); }
            var ctrl = new AbortController();
            popoverCtrls.set(panel, ctrl);
            panel.hidden = false;
            panel.setAttribute('data-state', 'open');
            if (supportsPopover(panel)) {
                if (panel.getAttribute('popover') !== 'manual') {
                    panel.setAttribute('popover', 'manual');
                }
                try {
                    if (!panel.matches || !panel.matches(':popover-open')) {
                        (panel as HTMLElement & { showPopover: () => void }).showPopover();
                    }
                } catch (error) {
                    if (!(error instanceof DOMException)) throw error;
                    panel.removeAttribute('popover');
                }
            }
            reposition(trigger, panel, opts);
            if (typeof global.addEventListener === 'function') {
                var onResize = function () {
                    if (!panel.isConnected || panel.hidden) { ctrl.abort(); return; }
                    reposition(trigger, panel, opts);
                };
                global.addEventListener('resize', onResize, { signal: ctrl.signal });
                global.addEventListener('scroll', onResize, { capture: true, passive: true, signal: ctrl.signal });
            }
        },
        close: function (panel) {
            if (!panel) return;
            var prevCtrl = popoverCtrls.get(panel);
            if (prevCtrl) {
                prevCtrl.abort();
                popoverCtrls.delete(panel);
            }
            panel.setAttribute('data-state', 'closed');
            var topLayer = supportsPopover(panel) && panel.getAttribute('popover') === 'manual';
            motionApi.close(panel, function () {
                if (topLayer) {
                    try {
                        (panel as HTMLElement & { hidePopover: () => void }).hidePopover();
                    } catch (error) {
                        if (!(error instanceof DOMException)) throw error;
                        panel.removeAttribute('popover');
                    }
                }
                panel.hidden = true;
                panel.removeAttribute('data-side');
                panel.removeAttribute('data-align');
            });
        },
        reposition: reposition
    };

    // ── 4. WBUI.roving（统一键盘漫游）─────────────────────────────────────────
    function isItemAvailable(el: HTMLElement): boolean {
        if (el.hidden || el.getAttribute('aria-disabled') === 'true') return false;
        if ((el as HTMLButtonElement).disabled) return false;
        return true;
    }

    WBUI.roving = function (items, current, key, opts) {
        var list: HTMLElement[] = [];
        for (var i = 0; i < (items ? items.length : 0); i++) {
            var item = items[i];
            if (item && isItemAvailable(item)) list.push(item);
        }
        if (list.length === 0) return null;

        var orient = (opts && opts.orientation) || 'vertical';
        var loop = !opts || opts.loop !== false;
        var idx = -1;
        for (var j = 0; j < list.length; j++) {
            if (list[j] === current) { idx = j; break; }
        }

        if (key === 'Home') return list[0];
        if (key === 'End') return list[list.length - 1];

        var step = 0;
        if ((orient === 'vertical' || orient === 'both') && key === 'ArrowDown') step = 1;
        else if ((orient === 'vertical' || orient === 'both') && key === 'ArrowUp') step = -1;
        else if ((orient === 'horizontal' || orient === 'both') && key === 'ArrowRight') step = 1;
        else if ((orient === 'horizontal' || orient === 'both') && key === 'ArrowLeft') step = -1;
        if (step === 0) return null;

        if (idx < 0) return step > 0 ? list[0] : list[list.length - 1];
        var next = idx + step;
        if (loop) {
            next = ((next % list.length) + list.length) % list.length;
        } else {
            if (next < 0) next = 0;
            if (next >= list.length) next = list.length - 1;
        }
        return list[next];
    };
})(window as WBUIGlobalHost);
