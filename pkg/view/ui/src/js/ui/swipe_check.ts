/* ui/swipe_check.ts — 表格划选勾选（Swipe Check）与全选比例同步。
 *
 * 借鉴 DawnUI set-07/10 & 11，独立重写：
 *   1. 划选勾选：在 table[data-selectable] 或 [data-swipe-check] 内按住鼠标拖过行勾选列，
 *      顺手成批勾选或取消，往回划即可退回，松手后触发一次汇总 change 让批量条实时更新；
 *   2. 比例同步：给 [data-check-all] 同步 --check-ratio 与 data-check-ratio；
 *      点全选严格遵循标准直觉：全不选 → 全选，部分选中 → 全选，全选 → 全不选。
 */
(function (global: WBUIGlobalHost) {
    'use strict';

    var WBUI = ((global.WBUI as WBUIRuntime | undefined) || (global.WBUI = {} as WBUIRuntime)) as WBUIRuntime;
    global.WBUI = WBUI;
    WBUI.controls = WBUI.controls || [];

    function isHiddenRow(el: Element): boolean {
        if (el.closest('[hidden]')) { return true; }
        var tr = el.closest('tr');
        return !!(tr && tr.hidden);
    }

    function itemBoxes(container: Element): HTMLInputElement[] {
        var out: HTMLInputElement[] = [];
        WBUI.each(WBUI.$$<HTMLInputElement>('input[type="checkbox"][data-check-item]', container), function (cb) {
            if (!cb.disabled && !isHiddenRow(cb)) { out.push(cb); }
        });
        return out;
    }

    function findCheckAll(container: Element): HTMLInputElement | null {
        var local = container.querySelector<HTMLInputElement>('[data-check-all]');
        if (local) { return local; }
        var first = container.querySelector<HTMLInputElement>('input[type="checkbox"][data-check-item][form]');
        var formId = first ? first.getAttribute('form') : null;
        if (!formId) { return null; }
        var ext = document.querySelectorAll<HTMLInputElement>('[data-check-all][form]');
        for (var i = 0; i < ext.length; i++) {
            if (ext[i].getAttribute('form') === formId) { return ext[i]; }
        }
        return null;
    }

    function syncRatio(container: Element, checkAll: HTMLInputElement | null): void {
        if (!checkAll) { return; }
        var boxes = itemBoxes(container);
        var checked = 0;
        for (var i = 0; i < boxes.length; i++) {
            if (boxes[i].checked) { checked++; }
        }
        var ratio = boxes.length > 0 ? checked / boxes.length : 0;
        checkAll.style.setProperty('--check-ratio', ratio.toFixed(3));
        checkAll.setAttribute('data-check-ratio', ratio.toFixed(3));
        if (boxes.length === 0) {
            checkAll.checked = false;
            checkAll.indeterminate = false;
        } else if (checked === 0) {
            checkAll.checked = false;
            checkAll.indeterminate = false;
        } else if (checked === boxes.length) {
            checkAll.checked = true;
            checkAll.indeterminate = false;
        } else {
            checkAll.checked = false;
            checkAll.indeterminate = true;
        }
    }

    function boxFromTarget(container: Element, target: EventTarget | null): HTMLInputElement | null {
        if (!(target instanceof Element)) { return null; }
        if (target instanceof HTMLInputElement && target.type === 'checkbox' && target.hasAttribute('data-check-item')) {
            return target;
        }
        var cell = target.closest('td.col-check, [data-swipe-check-cell]');
        if (!cell || !container.contains(cell)) { return null; }
        return cell.querySelector<HTMLInputElement>('input[type="checkbox"][data-check-item]');
    }

    function setupContainer(container: HTMLElement, signal?: AbortSignal): void {
        const checkAll = findCheckAll(container);
        var ratioTimer: ReturnType<typeof setTimeout> | undefined;

        if (signal) {
            signal.addEventListener('abort', function () {
                if (ratioTimer !== undefined) {
                    clearTimeout(ratioTimer);
                    ratioTimer = undefined;
                }
            }, { once: true });
        }

        var scheduleSyncRatio = function () {
            if (ratioTimer !== undefined) {
                clearTimeout(ratioTimer);
            }
            // 用宏任务等 document 级 change 监听（admin.ts 全选同步行勾选）完成后再刷新比例，
            // 避免微任务插在 click/change 或 bubbling 之间把 checkAll.checked 覆盖回旧态。
            ratioTimer = setTimeout(function () {
                ratioTimer = undefined;
                if (signal && signal.aborted) { return; }
                syncRatio(container, checkAll);
            }, 0);
        };

        syncRatio(container, checkAll);

        container.addEventListener('change', function (ev: Event) {
            var target = ev.target;
            if (!(target instanceof HTMLInputElement) || target.type !== 'checkbox') { return; }
            if (target === checkAll) {
                scheduleSyncRatio();
                return;
            }
            if (target.hasAttribute('data-check-item')) {
                syncRatio(container, checkAll);
            }
        }, signal ? { signal: signal } : undefined);

        // 划选勾选：仅鼠标/笔按住拖动时批量涂选，触屏留给页面纵向滚动防止误选。
        container.addEventListener('pointerdown', function (ev: PointerEvent) {
            if (ev.button !== 0 || ev.pointerType === 'touch') { return; }
            const startBox = boxFromTarget(container, ev.target);
            if (!startBox || startBox.disabled || isHiddenRow(startBox)) { return; }

            var boxes = itemBoxes(container);
            var startIdx = boxes.indexOf(startBox);
            if (startIdx < 0) { return; }

            var targetState = !startBox.checked;
            var initialSnapshot = boxes.map(function (b) { return b.checked; });
            var swiping = false;
            var lastIdx = startIdx;
            var dragCtrl = new AbortController();

            var restoreSnapshot = function () {
                for (var i = 0; i < boxes.length; i++) {
                    boxes[i].checked = initialSnapshot[i];
                }
                syncRatio(container, checkAll);
            };

            var stopSwipe = function () {
                var wasSwiping = swiping;
                dragCtrl.abort();
                container.removeAttribute('data-swipe-checking');
                if (wasSwiping) {
                    // 仅吞掉本轮松手残留的 click，宏任务后自动解除。
                    var clickCtrl = new AbortController();
                    container.addEventListener('click', function (clickEv: Event) {
                        var hit = boxFromTarget(container, clickEv.target);
                        if (hit) {
                            clickEv.preventDefault();
                            clickEv.stopImmediatePropagation();
                            clickCtrl.abort();
                        }
                    }, { capture: true, once: true, signal: clickCtrl.signal });
                    global.setTimeout(function () { clickCtrl.abort(); }, 0);
                    syncRatio(container, checkAll);
                    var anyChanged = false;
                    for (var i = 0; i < boxes.length; i++) {
                        if (boxes[i].checked !== initialSnapshot[i]) { anyChanged = true; break; }
                    }
                    if (anyChanged) {
                        startBox.dispatchEvent(new Event('change', { bubbles: true }));
                    }
                }
            };

            var cancelSwipe = function () {
                var wasSwiping = swiping;
                swiping = false;
                dragCtrl.abort();
                container.removeAttribute('data-swipe-checking');
                if (wasSwiping) {
                    restoreSnapshot();
                }
            };

            if (signal) {
                signal.addEventListener('abort', cancelSwipe, { once: true, signal: dragCtrl.signal });
            }

            var applyRange = function (toIdx: number) {
                var lo = Math.min(startIdx, toIdx);
                var hi = Math.max(startIdx, toIdx);
                for (var i = 0; i < boxes.length; i++) {
                    boxes[i].checked = (i >= lo && i <= hi) ? targetState : initialSnapshot[i];
                }
                syncRatio(container, checkAll);
            };

            var onMove = function (moveEv: PointerEvent) {
                if (moveEv.pointerType === 'touch') { return; }
                var elem = document.elementFromPoint(moveEv.clientX, moveEv.clientY);
                var overBox = boxFromTarget(container, elem);
                if (!overBox) { return; }
                var overIdx = boxes.indexOf(overBox);
                if (overIdx < 0) { return; }
                if (!swiping && overIdx !== startIdx) {
                    swiping = true;
                    container.setAttribute('data-swipe-checking', '1');
                }
                if (swiping && overIdx !== lastIdx) {
                    lastIdx = overIdx;
                    applyRange(overIdx);
                }
            };

            var onKeyCancel = function (kev: KeyboardEvent) {
                if (kev.key === 'Escape' && swiping) {
                    kev.preventDefault();
                    kev.stopPropagation();
                    cancelSwipe();
                }
            };

            global.addEventListener('pointermove', onMove as EventListener, { signal: dragCtrl.signal });
            global.addEventListener('pointerup', stopSwipe, { signal: dragCtrl.signal });
            global.addEventListener('pointercancel', cancelSwipe, { signal: dragCtrl.signal });
            global.addEventListener('keydown', onKeyCancel as EventListener, { capture: true, signal: dragCtrl.signal });
        }, signal ? { signal: signal } : undefined);
    }

    function init(root: ParentNode): void {
        WBUI.each(WBUI.$$<HTMLElement>('table[data-selectable], [data-swipe-check]', root), function (container) {
            var setup = function (signal?: AbortSignal) {
                setupContainer(container, signal);
            };
            if (typeof WBUI.mount === 'function') {
                WBUI.mount(container, 'SwipeCheck', setup);
            } else if (WBUI.markOnce(container, 'SwipeCheck')) {
                setup();
            }
        });
    }

    WBUI.register(init);
})(window as WBUIGlobalHost);
