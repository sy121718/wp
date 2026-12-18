/* ui/swipe_check.ts — 表格划选勾选（Swipe Check）与三态记忆全选（Tri-state Check）。
 *
 * 借鉴 DawnUI set-07/10 & 11，独立重写：
 *   1. 划选勾选：在 table[data-selectable] 或 [data-swipe-check] 内按住鼠标拖过行勾选列，
 *      顺手成批勾选或取消，往回划即可退回，松手后触发一次汇总 change 让批量条实时更新；
 *   2. 三态比例与记忆：给 [data-check-all] 同步 --check-ratio 与半选比例，记忆部分勾选组合，
 *      点全选按「部分 → 全选 → 全不选 → 恢复部分组合」优雅流转（无部分记忆时正常全选/全不选）。
 */
(function (global: WBUIGlobalHost) {
    'use strict';

    var WBUI = ((global.WBUI as WBUIRuntime | undefined) || (global.WBUI = {} as WBUIRuntime)) as WBUIRuntime;
    global.WBUI = WBUI;
    WBUI.controls = WBUI.controls || [];

    function itemBoxes(container: Element): HTMLInputElement[] {
        var out: HTMLInputElement[] = [];
        WBUI.each(WBUI.$$<HTMLInputElement>('input[type="checkbox"][data-check-item]', container), function (cb) {
            if (!cb.disabled) { out.push(cb); }
        });
        return out;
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
        const checkAll = container.querySelector<HTMLInputElement>('[data-check-all]');
        var remembered: HTMLInputElement[] | null = null;
        var suppressRemember = false;

        var updateMemoryFromItems = function () {
            if (suppressRemember) { return; }
            var boxes = itemBoxes(container);
            var picked: HTMLInputElement[] = [];
            for (var i = 0; i < boxes.length; i++) {
                if (boxes[i].checked) { picked.push(boxes[i]); }
            }
            if (picked.length > 0 && picked.length < boxes.length) {
                remembered = picked;
            } else if (picked.length === 0 && boxes.length > 0 && remembered && remembered.length > 0) {
                // 全不选后若再点一次全选可回到部分组合；用户单独清空时不抹除记忆。
            }
        };

        syncRatio(container, checkAll);

        container.addEventListener('change', function (ev: Event) {
            var target = ev.target;
            if (!(target instanceof HTMLInputElement) || target.type !== 'checkbox') { return; }
            if (target === checkAll) { return; }
            if (target.hasAttribute('data-check-item')) {
                updateMemoryFromItems();
                syncRatio(container, checkAll);
            }
        }, signal ? { signal: signal } : undefined);

        if (checkAll) {
            checkAll.addEventListener('click', function (ev: Event) {
                var boxes = itemBoxes(container);
                if (boxes.length === 0) { return; }
                var checkedCount = 0;
                for (var i = 0; i < boxes.length; i++) {
                    if (boxes[i].checked) { checkedCount++; }
                }
                // 部分选中 → 记住当前组合并切到全选；全不选且有有效记忆 → 先恢复部分组合。
                if (checkedCount > 0 && checkedCount < boxes.length) {
                    remembered = boxes.filter(function (b) { return b.checked; });
                } else if (checkedCount === 0 && remembered && remembered.length > 0) {
                    var valid = remembered.filter(function (b) { return b.isConnected && !b.disabled; });
                    if (valid.length > 0 && valid.length < boxes.length) {
                        ev.preventDefault();
                        suppressRemember = true;
                        for (var j = 0; j < boxes.length; j++) {
                            boxes[j].checked = valid.indexOf(boxes[j]) >= 0;
                        }
                        suppressRemember = false;
                        syncRatio(container, checkAll);
                        // 冒泡通知 bulk_bar 与 check_count 更新计数。
                        boxes[0].dispatchEvent(new Event('change', { bubbles: true }));
                        return;
                    }
                }
                Promise.resolve().then(function () {
                    syncRatio(container, checkAll);
                });
            }, signal ? { signal: signal } : undefined);
        }

        // 划选勾选：按住指针穿过多个勾选行时批量涂选。
        container.addEventListener('pointerdown', function (ev: PointerEvent) {
            if (ev.button !== 0) { return; }
            const startBox = boxFromTarget(container, ev.target);
            if (!startBox || startBox.disabled) { return; }

            var boxes = itemBoxes(container);
            var startIdx = boxes.indexOf(startBox);
            if (startIdx < 0) { return; }

            var targetState = !startBox.checked;
            var initialSnapshot = boxes.map(function (b) { return b.checked; });
            var swiping = false;
            var lastIdx = startIdx;
            var dragCtrl = new AbortController();

            var stopSwipe = function () {
                dragCtrl.abort();
                container.removeAttribute('data-swipe-checking');
                if (swiping) {
                    // 吞掉起点/终点残留 click，保持划选终态稳定。
                    container.addEventListener('click', function (clickEv: Event) {
                        var hit = boxFromTarget(container, clickEv.target);
                        if (hit) {
                            clickEv.preventDefault();
                            clickEv.stopImmediatePropagation();
                        }
                    }, { capture: true, once: true });
                    suppressRemember = false;
                    updateMemoryFromItems();
                    syncRatio(container, checkAll);
                    startBox.dispatchEvent(new Event('change', { bubbles: true }));
                }
            };

            if (signal) {
                signal.addEventListener('abort', stopSwipe, { once: true });
            }

            var applyRange = function (toIdx: number) {
                var lo = Math.min(startIdx, toIdx);
                var hi = Math.max(startIdx, toIdx);
                suppressRemember = true;
                for (var i = 0; i < boxes.length; i++) {
                    boxes[i].checked = (i >= lo && i <= hi) ? targetState : initialSnapshot[i];
                }
                syncRatio(container, checkAll);
            };

            var onMove = function (moveEv: PointerEvent) {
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

            global.addEventListener('pointermove', onMove as EventListener, { signal: dragCtrl.signal });
            global.addEventListener('pointerup', stopSwipe, { signal: dragCtrl.signal });
            global.addEventListener('pointercancel', stopSwipe, { signal: dragCtrl.signal });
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
