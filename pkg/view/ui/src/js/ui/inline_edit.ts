/* ui/inline_edit.ts — 行内就地编辑（Inline Edit）与可撤销移除标签（Dismiss Chip）。
 *
 * 借鉴 DawnUI set-07/18 & 34，独立重写：
 *   1. [data-wb-inline-edit]：点击展示值原地切为输入框并全选；Enter / 失焦保存并微弹打勾；Esc 撤回原值；
 *   2. [data-wb-dismiss-chip]：点击移除后先锁住原宽度转成撤销占位，防相邻按钮误移；指针离开容器或超时再平顺合拢。
 */
(function (global: WBUIGlobalHost) {
    'use strict';

    var WBUI = ((global.WBUI as WBUIRuntime | undefined) || (global.WBUI = {} as WBUIRuntime)) as WBUIRuntime;
    global.WBUI = WBUI;
    WBUI.controls = WBUI.controls || [];

    function setupInlineEdit(host: HTMLElement, signal?: AbortSignal): void {
        const displayBtn = host.querySelector<HTMLButtonElement>('[data-inline-display]');
        const input = host.querySelector<HTMLInputElement>('[data-inline-input]');
        if (!displayBtn || !input) { return; }

        var committed = input.value;
        var editing = false;
        var stateTimer = 0;

        var setState = function (state: string) {
            if (stateTimer) { global.clearTimeout(stateTimer); stateTimer = 0; }
            if (!state) {
                host.removeAttribute('data-inline-state');
                return;
            }
            host.setAttribute('data-inline-state', state);
            if (state === 'saved' || state === 'reverted') {
                stateTimer = global.setTimeout(function () {
                    stateTimer = 0;
                    host.removeAttribute('data-inline-state');
                }, 900);
            }
        };

        var renderDisplay = function (val: string) {
            var ph = input.getAttribute('placeholder') || '—';
            displayBtn.textContent = val !== '' ? val : ph;
            host.classList.toggle('is-empty', val === '');
        };

        var enterEdit = function () {
            if (editing || input.disabled) { return; }
            editing = true;
            committed = input.value;
            displayBtn.hidden = true;
            input.hidden = false;
            setState('editing');
            input.focus();
            if (typeof input.select === 'function') { input.select(); }
        };

        var exitEdit = function (commit: boolean) {
            if (!editing) { return; }
            editing = false;
            if (!commit) {
                input.value = committed;
                input.hidden = true;
                displayBtn.hidden = false;
                setState('reverted');
                return;
            }
            var next = input.value;
            var changed = next !== committed;
            var prev = committed;
            committed = next;
            input.hidden = true;
            displayBtn.hidden = false;
            renderDisplay(next);
            if (changed) {
                setState('saved');
                host.dispatchEvent(new CustomEvent('wbui:inline-commit', {
                    bubbles: true,
                    detail: { value: next, prev: prev }
                }));
            } else {
                setState('');
            }
        };

        if (signal) {
            signal.addEventListener('abort', function () {
                if (stateTimer) { global.clearTimeout(stateTimer); stateTimer = 0; }
            }, { once: true });
        }

        renderDisplay(input.value);

        displayBtn.addEventListener('click', function () {
            enterEdit();
        }, signal ? { signal: signal } : undefined);

        input.addEventListener('keydown', function (ev: KeyboardEvent) {
            if (ev.key === 'Enter') {
                ev.preventDefault();
                exitEdit(true);
                displayBtn.focus();
            } else if (ev.key === 'Escape') {
                ev.preventDefault();
                exitEdit(false);
                displayBtn.focus();
            }
        }, signal ? { signal: signal } : undefined);

        input.addEventListener('blur', function () {
            exitEdit(true);
        }, signal ? { signal: signal } : undefined);
    }

    function setupDismissChip(chip: HTMLElement, signal?: AbortSignal): void {
        const removeBtn = chip.querySelector<HTMLButtonElement>('[data-chip-remove]');
        const undoBtn = chip.querySelector<HTMLButtonElement>('[data-chip-undo]');
        if (!removeBtn || !undoBtn) { return; }

        var expireTimer = 0;
        var collapseTimer = 0;
        var pending = false;

        var clearTimers = function () {
            if (expireTimer) { global.clearTimeout(expireTimer); expireTimer = 0; }
            if (collapseTimer) { global.clearTimeout(collapseTimer); collapseTimer = 0; }
        };

        var finalizeRemove = function () {
            if (!pending) { return; }
            pending = false;
            clearTimers();
            chip.setAttribute('data-chip-state', 'closing');
            chip.style.width = '0px';
            chip.style.paddingLeft = '0px';
            chip.style.paddingRight = '0px';
            chip.style.marginLeft = '0px';
            chip.style.marginRight = '0px';
            chip.style.opacity = '0';

            var val = chip.getAttribute('data-chip-value') || '';
            var delay = (WBUI.motion && typeof WBUI.motion.prefersReduced === 'function' && WBUI.motion.prefersReduced()) ? 0 : 180;
            collapseTimer = global.setTimeout(function () {
                collapseTimer = 0;
                chip.dispatchEvent(new CustomEvent('wbui:chip-dismissed', {
                    bubbles: true,
                    detail: { value: val }
                }));
                if (chip.parentNode) { chip.parentNode.removeChild(chip); }
            }, delay);
        };

        var undo = function () {
            if (!pending) { return; }
            pending = false;
            clearTimers();
            chip.removeAttribute('data-chip-state');
            chip.style.removeProperty('width');
            undoBtn.hidden = true;
            removeBtn.hidden = false;
            removeBtn.focus();
        };

        var startPending = function () {
            if (pending) { return; }
            pending = true;
            var rect = chip.getBoundingClientRect();
            if (rect.width > 0) {
                chip.style.width = Math.round(rect.width) + 'px';
            }
            chip.setAttribute('data-chip-state', 'pending');
            removeBtn.hidden = true;
            undoBtn.hidden = false;
            undoBtn.focus();
            expireTimer = global.setTimeout(finalizeRemove, 4000);
        };

        if (signal) {
            signal.addEventListener('abort', clearTimers, { once: true });
        }

        removeBtn.addEventListener('click', function (ev: Event) {
            ev.preventDefault();
            startPending();
        }, signal ? { signal: signal } : undefined);

        undoBtn.addEventListener('click', function (ev: Event) {
            ev.preventDefault();
            undo();
        }, signal ? { signal: signal } : undefined);

        var group = chip.closest('[data-wb-chip-group]') || chip.parentElement;
        if (group) {
            group.addEventListener('pointerleave', function () {
                if (pending) { finalizeRemove(); }
            }, signal ? { signal: signal } : undefined);
        }
    }

    function init(root: ParentNode): void {
        WBUI.each(WBUI.$$<HTMLElement>('[data-wb-inline-edit]', root), function (host) {
            var setup = function (signal?: AbortSignal) { setupInlineEdit(host, signal); };
            if (typeof WBUI.mount === 'function') {
                WBUI.mount(host, 'InlineEdit', setup);
            } else if (WBUI.markOnce(host, 'InlineEdit')) {
                setup();
            }
        });

        WBUI.each(WBUI.$$<HTMLElement>('[data-wb-dismiss-chip]', root), function (chip) {
            var setup = function (signal?: AbortSignal) { setupDismissChip(chip, signal); };
            if (typeof WBUI.mount === 'function') {
                WBUI.mount(chip, 'DismissChip', setup);
            } else if (WBUI.markOnce(chip, 'DismissChip')) {
                setup();
            }
        });
    }

    WBUI.register(init);
})(window as WBUIGlobalHost);
