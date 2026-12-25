/* ui/guarded_switch.ts — 保险翻盖开关（Guarded Switch）与乐观开关（Optimistic Switch）。
 *
 * 借鉴 DawnUI set-07/29 & 30，独立重写：
 *   1. 保险开关 [data-wb-guarded-switch]：先掀开保护盖再拨动内部真实 checkbox，超时自动合盖；
 *   2. 乐观开关 [data-wb-opt-switch]：点击立即切态，监听 wbui:switch-pending/ok/fail 实现慢转圈与失败弹簧回弹。
 */
(function (global: WBUIGlobalHost) {
    'use strict';

    var WBUI = ((global.WBUI as WBUIRuntime | undefined) || (global.WBUI = {} as WBUIRuntime)) as WBUIRuntime;
    global.WBUI = WBUI;
    WBUI.controls = WBUI.controls || [];

    function setupGuarded(host: HTMLElement, signal?: AbortSignal): void {
        const lid = host.querySelector<HTMLButtonElement>('[data-switch-lid]');
        const input = host.querySelector<HTMLInputElement>('input[type="checkbox"]');
        if (!lid || !input) { return; }

        var closeTimer = 0;

        var clearAutoClose = function () {
            if (closeTimer) {
                global.clearTimeout(closeTimer);
                closeTimer = 0;
            }
        };

        var closeLid = function () {
            clearAutoClose();
            host.setAttribute('data-lid', 'closed');
            lid.setAttribute('aria-expanded', 'false');
            input.tabIndex = -1;
        };

        var scheduleAutoClose = function (ms: number) {
            clearAutoClose();
            closeTimer = global.setTimeout(closeLid, ms);
        };

        var openLid = function () {
            host.setAttribute('data-lid', 'open');
            lid.setAttribute('aria-expanded', 'true');
            input.tabIndex = 0;
            scheduleAutoClose(4000);
        };

        if (signal) {
            signal.addEventListener('abort', clearAutoClose, { once: true });
        }

        closeLid();

        lid.addEventListener('click', function (ev: Event) {
            ev.preventDefault();
            if (input.disabled) { return; }
            if (host.getAttribute('data-lid') === 'open') {
                closeLid();
            } else {
                openLid();
                input.focus();
            }
        }, signal ? { signal: signal } : undefined);

        input.addEventListener('click', function (ev: Event) {
            if (host.getAttribute('data-lid') !== 'open') {
                ev.preventDefault();
                openLid();
            }
        }, signal ? { signal: signal } : undefined);

        input.addEventListener('change', function () {
            host.setAttribute('data-checked', input.checked ? '1' : '0');
            if (host.getAttribute('data-lid') === 'open') {
                scheduleAutoClose(1800);
            }
        }, signal ? { signal: signal } : undefined);

        host.addEventListener('keydown', function (ev: KeyboardEvent) {
            if (ev.key === 'Escape' && host.getAttribute('data-lid') === 'open') {
                ev.preventDefault();
                ev.stopPropagation();
                closeLid();
                if (lid.isConnected) { lid.focus(); }
            }
        }, signal ? { signal: signal } : undefined);

        host.setAttribute('data-checked', input.checked ? '1' : '0');
    }

    function setupOptimistic(host: HTMLElement, signal?: AbortSignal): void {
        const input = host.querySelector<HTMLInputElement>('input[type="checkbox"]') ||
            (host instanceof HTMLInputElement ? host : null);
        if (!input) { return; }

        var committed = input.checked;
        var reqSeq = 0;
        var activeSeq = 0;
        var inFlight = false;
        var activeExplicitSeq = false;
        var pendingTimer = 0;
        var okTimer = 0;
        var resetErrTimer = 0;

        var clearPending = function () {
            if (pendingTimer) {
                global.clearTimeout(pendingTimer);
                pendingTimer = 0;
            }
            host.removeAttribute('data-switch-pending');
            host.removeAttribute('aria-busy');
        };

        var clearStateTimers = function () {
            if (okTimer) { global.clearTimeout(okTimer); okTimer = 0; }
            if (resetErrTimer) { global.clearTimeout(resetErrTimer); resetErrTimer = 0; }
        };

        var readSeq = function (ev: Event): number | null {
            var detail = (ev as CustomEvent<{ seq?: number }>).detail;
            if (detail !== null && typeof detail === 'object' && typeof detail.seq === 'number' && Number.isFinite(detail.seq)) {
                return detail.seq;
            }
            return null;
        };

        var canSettle = function (ev: Event): boolean {
            if (!inFlight) { return false; }
            var seq = readSeq(ev);
            if (activeExplicitSeq) {
                return seq !== null && seq === activeSeq;
            }
            return seq === null || seq === activeSeq;
        };

        if (signal) {
            signal.addEventListener('abort', function () {
                inFlight = false;
                activeExplicitSeq = false;
                clearPending();
                clearStateTimers();
            }, { once: true });
        }

        host.addEventListener('wbui:switch-pending', function (ev: Event) {
            var seq = readSeq(ev);
            activeExplicitSeq = seq !== null;
            reqSeq = seq !== null ? seq : (reqSeq + 1);
            activeSeq = reqSeq;
            inFlight = true;
            clearPending();
            clearStateTimers();
            host.setAttribute('aria-busy', 'true');
            host.setAttribute('data-switch-seq', String(activeSeq));
            host.removeAttribute('data-switch-state');
            // 超过 220ms 未完成才显示加载微转圈，防止快接口闪一下。
            pendingTimer = global.setTimeout(function () {
                pendingTimer = 0;
                if ((signal && signal.aborted) || !inFlight) { return; }
                host.setAttribute('data-switch-pending', '1');
            }, 220);
        }, signal ? { signal: signal } : undefined);

        host.addEventListener('wbui:switch-ok', function (ev: Event) {
            if (!canSettle(ev)) { return; }
            inFlight = false;
            activeExplicitSeq = false;
            var detail = (ev as CustomEvent<{ checked?: boolean }>).detail;
            clearPending();
            clearStateTimers();
            committed = (detail && typeof detail.checked === 'boolean') ? detail.checked : input.checked;
            input.checked = committed;
            host.setAttribute('data-switch-state', 'ok');
            okTimer = global.setTimeout(function () {
                okTimer = 0;
                if (host.getAttribute('data-switch-state') === 'ok') {
                    host.removeAttribute('data-switch-state');
                }
            }, 600);
        }, signal ? { signal: signal } : undefined);

        host.addEventListener('wbui:switch-fail', function (ev: Event) {
            if (!canSettle(ev)) { return; }
            inFlight = false;
            activeExplicitSeq = false;
            clearPending();
            clearStateTimers();
            input.checked = committed;
            host.setAttribute('data-switch-state', 'error');
            resetErrTimer = global.setTimeout(function () {
                resetErrTimer = 0;
                if (host.getAttribute('data-switch-state') === 'error') {
                    host.removeAttribute('data-switch-state');
                }
            }, 650);
        }, signal ? { signal: signal } : undefined);

        host.addEventListener('wbui:switch-cancel', function (ev: Event) {
            if (!canSettle(ev)) { return; }
            inFlight = false;
            activeExplicitSeq = false;
            clearPending();
            clearStateTimers();
            input.checked = committed;
            host.removeAttribute('data-switch-state');
        }, signal ? { signal: signal } : undefined);
    }

    function init(root: ParentNode): void {
        WBUI.each(WBUI.$$<HTMLElement>('[data-wb-guarded-switch]', root), function (host) {
            var setup = function (signal?: AbortSignal) { setupGuarded(host, signal); };
            if (typeof WBUI.mount === 'function') {
                WBUI.mount(host, 'GuardedSwitch', setup);
            } else if (WBUI.markOnce(host, 'GuardedSwitch')) {
                setup();
            }
        });

        WBUI.each(WBUI.$$<HTMLElement>('[data-wb-opt-switch]', root), function (host) {
            var setup = function (signal?: AbortSignal) { setupOptimistic(host, signal); };
            if (typeof WBUI.mount === 'function') {
                WBUI.mount(host, 'OptSwitch', setup);
            } else if (WBUI.markOnce(host, 'OptSwitch')) {
                setup();
            }
        });
    }

    WBUI.register(init);
})(window as WBUIGlobalHost);
