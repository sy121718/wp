/* ui/sortable.ts — 单轴指针拖拽与键盘 Grab-Move-Drop 无障碍重排原语。
 *
 * 契约：
 *   - 仅在专用手柄 [data-wb-drag-handle] 上启动拖拽，保留项内文字选择、输入和页面滚动；
 *   - 指针拖拽锁定单一 pointerId，拖拽途中不移动兄弟节点，以落点指示线（.wb-drop-line）标示目标空隙；
 *   - 松手时以 moveBefore（降级 insertBefore/appendChild）原子移动现有 DOM 节点，保留项内状态；
 *   - 键盘：Space/Enter 拾起（aria-pressed=true），方向键/Home/End 移动，Space/Enter 放下，Esc 还原初始位置；
 *   - 通过列表旁单一 role="status" 播报位置变更或取消，绝不在列表容器上挂 aria-live。
 */
(function (global: WBUIGlobalHost) {
    'use strict';

    var WBUI = ((global.WBUI as WBUIRuntime | undefined) || (global.WBUI = {} as WBUIRuntime)) as WBUIRuntime;
    global.WBUI = WBUI;

    function prefersReducedMotion(): boolean {
        return !!(global.matchMedia && global.matchMedia('(prefers-reduced-motion: reduce)').matches);
    }

    function moveNodeBefore(container: HTMLElement, item: HTMLElement, refNode: Element | null): void {
        if (refNode === item || item.nextElementSibling === refNode) { return; }
        var mover = (container as unknown as { moveBefore?: (node: Node, child: Node | null) => void }).moveBefore;
        if (typeof mover === 'function') {
            try {
                mover.call(container, item, refNode);
                return;
            } catch (_) {
                // 降级到标准 DOM 插入。
            }
        }
        if (refNode) {
            container.insertBefore(item, refNode);
        } else {
            container.appendChild(item);
        }
    }

    function getItems(list: HTMLElement): HTMLElement[] {
        var out: HTMLElement[] = [];
        var children = list.children;
        for (var i = 0; i < children.length; i++) {
            var el = children[i];
            if (el instanceof HTMLElement && el.hasAttribute('data-wb-sortable-item')) {
                out.push(el);
            }
        }
        return out;
    }

    function getItemLabel(item: HTMLElement): string {
        return (item.getAttribute('data-wb-item-label') || item.getAttribute('data-wb-sortable-item') || '').trim();
    }

    function ensureStatusEl(list: HTMLElement): HTMLElement {
        var parent = list.parentElement;
        var found = parent ? parent.querySelector<HTMLElement>('[data-wb-sortable-status]') : null;
        if (found) { return found; }
        var p = document.createElement('p');
        p.className = 'sr-only';
        p.setAttribute('role', 'status');
        p.setAttribute('data-wb-sortable-status', '1');
        if (list.nextSibling && list.parentNode) {
            list.parentNode.insertBefore(p, list.nextSibling);
        } else if (list.parentNode) {
            list.parentNode.appendChild(p);
        }
        return p;
    }

    function mountSortable(list: HTMLElement, signal: AbortSignal): void {
        var axisAttr = (list.getAttribute('data-wb-sortable') || 'vertical').trim().toLowerCase();
        var isHorizontal = axisAttr === 'horizontal' || axisAttr === 'row';
        var statusEl = ensureStatusEl(list);

        var dropLine = document.createElement('div');
        dropLine.className = 'wb-drop-line' + (isHorizontal ? ' wb-drop-line--vertical' : '');
        dropLine.setAttribute('aria-hidden', 'true');
        dropLine.hidden = true;
        list.appendChild(dropLine);

        // 每次重排如果位于 form 内，保存初始顺序以便 form reset 时还原 DOM 顺序！
        var initialOrderIds = getItems(list).map(function (it) {
            return it.getAttribute('data-wb-sortable-item') || '';
        });

        var kbdItem: HTMLElement | null = null;
        var kbdHandle: HTMLButtonElement | null = null;
        var kbdOriginNext: Element | null = null;
        var kbdMoved = false;
        var suppressBlurDrop = false;

        var dragPointerId: number | null = null;
        var dragItem: HTMLElement | null = null;
        var dragHandle: HTMLButtonElement | null = null;
        var dragStartX = 0;
        var dragStartY = 0;
        var dropRefNode: Element | null = null;
        var dropIsNoop = true;

        function announce(msg: string): void {
            statusEl.textContent = '';
            global.setTimeout(function () {
                statusEl.textContent = msg;
            }, 20);
        }

        function formatTpl(attr: string, fallback: string, vars: Record<string, string>): string {
            var tpl = list.getAttribute(attr) || fallback;
            Object.keys(vars).forEach(function (k) {
                tpl = tpl.replace('{' + k + '}', function () { return vars[k]; });
            });
            return tpl;
        }

        function emitOrderChanged(movedItem: HTMLElement): void {
            var items = getItems(list);
            var order = items.map(function (el) { return el.getAttribute('data-wb-sortable-item') || ''; });
            list.dispatchEvent(new CustomEvent('wb:sortchange', {
                bubbles: true,
                detail: {
                    order: order,
                    item: movedItem.getAttribute('data-wb-sortable-item') || ''
                }
            }));
            // 通知外层表单（如 dirty_guard）字段顺序已变更。
            var hiddenInput = movedItem.querySelector('input[type="hidden"]');
            if (hiddenInput) {
                hiddenInput.dispatchEvent(new Event('change', { bubbles: true }));
            } else {
                list.dispatchEvent(new Event('change', { bubbles: true }));
            }
        }

        function animateFlip(beforeRects: Map<HTMLElement, DOMRect>): void {
            if (prefersReducedMotion()) { return; }
            beforeRects.forEach(function (oldRect, el) {
                if (typeof el.animate !== 'function') { return; }
                var newRect = el.getBoundingClientRect();
                var dx = oldRect.left - newRect.left;
                var dy = oldRect.top - newRect.top;
                if (Math.abs(dx) < 1 && Math.abs(dy) < 1) { return; }
                try {
                    el.animate(
                        [
                            { transform: 'translate(' + dx + 'px, ' + dy + 'px)' },
                            { transform: 'translate(0, 0)' }
                        ],
                        { duration: 160, easing: 'cubic-bezier(0.2, 0, 0, 1)' }
                    );
                } catch (_) { /* ignore */ }
            });
        }

        function finishAllAnimations(): void {
            getItems(list).forEach(function (el) {
                if (typeof el.getAnimations === 'function') {
                    el.getAnimations().forEach(function (anim) {
                        try { anim.finish(); } catch (_) { /* ignore */ }
                    });
                }
            });
        }

        function snapshotRects(): Map<HTMLElement, DOMRect> {
            finishAllAnimations();
            var m = new Map<HTMLElement, DOMRect>();
            getItems(list).forEach(function (el) {
                m.set(el, el.getBoundingClientRect());
            });
            return m;
        }

        // ── 键盘 Grab-Move-Drop ───────────────────────────────────────────
        function startKbdGrab(item: HTMLElement, handle: HTMLButtonElement): void {
            if (kbdItem && kbdItem !== item) {
                finishKbdGrab(false);
            }
            kbdItem = item;
            kbdHandle = handle;
            // 记录下一个非 dropLine 的可排序兄弟节点。
            var items = getItems(list);
            var idx = items.indexOf(item);
            kbdOriginNext = idx >= 0 && idx + 1 < items.length ? items[idx + 1] : dropLine;
            kbdMoved = false;
            item.classList.add('is-grabbed');
            handle.setAttribute('aria-pressed', 'true');
            announce(formatTpl('data-sort-grabbed', '已拾起 {item}，方向键移动，空格放下，Esc 取消', {
                item: getItemLabel(item)
            }));
        }

        function finishKbdGrab(cancelled: boolean): void {
            if (!kbdItem || !kbdHandle) { return; }
            var item = kbdItem;
            var handle = kbdHandle;
            var origNext = kbdOriginNext;
            var didMove = kbdMoved;
            kbdItem = null;
            kbdHandle = null;
            kbdOriginNext = null;
            kbdMoved = false;

            item.classList.remove('is-grabbed');
            handle.setAttribute('aria-pressed', 'false');

            if (cancelled && didMove) {
                var rects = snapshotRects();
                suppressBlurDrop = true;
                moveNodeBefore(list, item, origNext);
                try { handle.focus({ preventScroll: true }); } catch (_) { handle.focus(); }
                suppressBlurDrop = false;
                animateFlip(rects);
            }
            if (cancelled) {
                announce(formatTpl('data-sort-cancelled', '已取消移动 {item}', {
                    item: getItemLabel(item)
                }));
            } else if (didMove) {
                emitOrderChanged(item);
            }
        }

        function stepKbdMove(delta: number, toBoundary?: 'start' | 'end'): void {
            if (!kbdItem || !kbdHandle) { return; }
            var items = getItems(list);
            var curIdx = items.indexOf(kbdItem);
            if (curIdx < 0) { return; }
            var targetIdx = toBoundary === 'start' ? 0 : (toBoundary === 'end' ? items.length - 1 : curIdx + delta);
            if (targetIdx < 0 || targetIdx >= items.length || targetIdx === curIdx) { return; }

            var rects = snapshotRects();
            var ref: Element | null;
            if (targetIdx > curIdx) {
                ref = targetIdx + 1 < items.length ? items[targetIdx + 1] : dropLine;
            } else {
                ref = items[targetIdx];
            }
            suppressBlurDrop = true;
            moveNodeBefore(list, kbdItem, ref);
            if (kbdItem.scrollIntoView) {
                kbdItem.scrollIntoView({ block: 'nearest', inline: 'nearest' });
            }
            try { kbdHandle.focus({ preventScroll: true }); } catch (_) { kbdHandle.focus(); }
            suppressBlurDrop = false;
            kbdMoved = true;
            animateFlip(rects);

            var updated = getItems(list);
            var newPos = updated.indexOf(kbdItem) + 1;
            announce(formatTpl('data-sort-moved', '{item} 已移至第 {pos} 位（共 {total} 项）', {
                item: getItemLabel(kbdItem),
                pos: String(newPos),
                total: String(updated.length)
            }));
        }

        // ── 指针拖拽（布局中点落点线，忽略进行中的 translate/FLIP 动画）────
        function updateDropSpot(clientX: number, clientY: number): void {
            if (!dragItem) { return; }
            var items = getItems(list);
            var listRect = list.getBoundingClientRect();
            var relX = clientX - listRect.left + list.scrollLeft;
            var relY = clientY - listRect.top + list.scrollTop;
            var chosenRef: Element | null = dropLine;
            var chosenIdx = items.length;

            for (var i = 0; i < items.length; i++) {
                var sib = items[i];
                var mid = isHorizontal
                    ? (sib.offsetLeft + sib.offsetWidth / 2)
                    : (sib.offsetTop + sib.offsetHeight / 2);
                var ptr = isHorizontal ? relX : relY;
                if (ptr < mid) {
                    chosenRef = sib;
                    chosenIdx = i;
                    break;
                }
            }

            var selfIdx = items.indexOf(dragItem);
            dropIsNoop = (chosenIdx === selfIdx || chosenIdx === selfIdx + 1);
            dropRefNode = chosenRef;

            if (dropIsNoop) {
                dropLine.hidden = true;
                return;
            }

            dropLine.hidden = false;
            if (isHorizontal) {
                var xPos = 0;
                if (chosenIdx === 0) {
                    xPos = items[0].offsetLeft;
                } else if (chosenIdx >= items.length) {
                    var lastH = items[items.length - 1];
                    xPos = lastH.offsetLeft + lastH.offsetWidth;
                } else {
                    var prevH = items[chosenIdx - 1];
                    var nextH = items[chosenIdx];
                    xPos = ((prevH.offsetLeft + prevH.offsetWidth) + nextH.offsetLeft) / 2;
                }
                dropLine.style.transform = 'translate3d(' + Math.round(xPos) + 'px, 0, 0)';
            } else {
                var yPos = 0;
                if (chosenIdx === 0) {
                    yPos = items[0].offsetTop;
                } else if (chosenIdx >= items.length) {
                    var lastV = items[items.length - 1];
                    yPos = lastV.offsetTop + lastV.offsetHeight;
                } else {
                    var prevV = items[chosenIdx - 1];
                    var nextV = items[chosenIdx];
                    yPos = ((prevV.offsetTop + prevV.offsetHeight) + nextV.offsetTop) / 2;
                }
                dropLine.style.transform = 'translate3d(0, ' + Math.round(yPos) + 'px, 0)';
            }
        }

        function cleanupPointerDrag(): { item: HTMLElement | null; handle: HTMLButtonElement | null } {
            var it = dragItem;
            var hd = dragHandle;
            var pid = dragPointerId;
            dragPointerId = null;
            dragItem = null;
            dragHandle = null;
            dropLine.hidden = true;
            document.documentElement.classList.remove('is-wb-dragging');
            if (it) {
                it.classList.remove('is-dragging');
                it.style.transform = '';
            }
            if (hd && pid !== null && typeof hd.releasePointerCapture === 'function') {
                try {
                    if (hd.hasPointerCapture && hd.hasPointerCapture(pid)) {
                        hd.releasePointerCapture(pid);
                    }
                } catch (_) { /* ignore */ }
            }
            return { item: it, handle: hd };
        }

        function cancelPointerDrag(): void {
            if (dragPointerId === null || !dragItem) { return; }
            var label = getItemLabel(dragItem);
            var cleaned = cleanupPointerDrag();
            if (cleaned.handle) {
                try { cleaned.handle.focus({ preventScroll: true }); } catch (_) { cleaned.handle.focus(); }
            }
            announce(formatTpl('data-sort-cancelled', '已取消移动 {item}', { item: label }));
        }

        function commitPointerDrag(): void {
            if (dragPointerId === null || !dragItem) { return; }
            var ref = dropRefNode;
            var noop = dropIsNoop;
            var cleaned = cleanupPointerDrag();
            var item = cleaned.item;
            var handle = cleaned.handle;
            if (!item) { return; }

            if (!noop && ref) {
                var rects = snapshotRects();
                moveNodeBefore(list, item, ref);
                if (item.scrollIntoView) {
                    item.scrollIntoView({ block: 'nearest', inline: 'nearest' });
                }
                if (handle) {
                    try { handle.focus({ preventScroll: true }); } catch (_) { handle.focus(); }
                }
                animateFlip(rects);

                var updated = getItems(list);
                var newPos = updated.indexOf(item) + 1;
                announce(formatTpl('data-sort-moved', '{item} 已移至第 {pos} 位（共 {total} 项）', {
                    item: getItemLabel(item),
                    pos: String(newPos),
                    total: String(updated.length)
                }));
                emitOrderChanged(item);
            }
        }

        list.addEventListener('pointerdown', function (e: PointerEvent) {
            if (e.button !== 0 || dragPointerId !== null) { return; }
            var target = e.target instanceof Element ? e.target : null;
            var handle = target ? target.closest<HTMLButtonElement>('[data-wb-drag-handle]') : null;
            if (!handle || !list.contains(handle)) { return; }
            var item = handle.closest<HTMLElement>('[data-wb-sortable-item]');
            if (!item || item.parentElement !== list) { return; }

            if (kbdItem) { finishKbdGrab(false); }
            e.preventDefault();
            dragPointerId = e.pointerId;
            dragItem = item;
            dragHandle = handle;
            dragStartX = e.clientX;
            dragStartY = e.clientY;
            dropRefNode = dropLine;
            dropIsNoop = true;

            item.classList.add('is-dragging');
            document.documentElement.classList.add('is-wb-dragging');
            if (typeof handle.setPointerCapture === 'function') {
                try { handle.setPointerCapture(e.pointerId); } catch (_) { /* ignore */ }
            }
            updateDropSpot(e.clientX, e.clientY);
        }, { signal: signal });

        document.addEventListener('pointermove', function (e: PointerEvent) {
            if (dragPointerId === null || e.pointerId !== dragPointerId || !dragItem) { return; }
            var dx = isHorizontal ? (e.clientX - dragStartX) : 0;
            var dy = isHorizontal ? 0 : (e.clientY - dragStartY);
            dragItem.style.transform = 'translate3d(' + Math.round(dx) + 'px, ' + Math.round(dy) + 'px, 0)';
            updateDropSpot(e.clientX, e.clientY);
        }, { signal: signal });

        document.addEventListener('pointerup', function (e: PointerEvent) {
            if (dragPointerId === null || e.pointerId !== dragPointerId) { return; }
            updateDropSpot(e.clientX, e.clientY);
            commitPointerDrag();
        }, { signal: signal });

        document.addEventListener('pointercancel', function (e: PointerEvent) {
            if (dragPointerId === null || e.pointerId !== dragPointerId) { return; }
            cancelPointerDrag();
        }, { signal: signal });

        document.addEventListener('keydown', function (e: KeyboardEvent) {
            if (dragPointerId !== null && e.key === 'Escape') {
                e.preventDefault();
                e.stopPropagation();
                cancelPointerDrag();
            }
        }, { signal: signal });

        list.addEventListener('keydown', function (e: KeyboardEvent) {
            var target = e.target instanceof Element ? e.target : null;
            var handle = target ? target.closest<HTMLButtonElement>('[data-wb-drag-handle]') : null;
            if (!handle || !list.contains(handle)) { return; }
            var item = handle.closest<HTMLElement>('[data-wb-sortable-item]');
            if (!item || item.parentElement !== list) { return; }

            if (e.key === ' ' || e.key === 'Enter') {
                e.preventDefault();
                if (kbdItem === item) {
                    finishKbdGrab(false);
                } else {
                    startKbdGrab(item, handle);
                }
                return;
            }
            if (kbdItem !== item) { return; }

            if (e.key === 'Escape') {
                e.preventDefault();
                e.stopPropagation();
                finishKbdGrab(true);
            } else if ((!isHorizontal && e.key === 'ArrowUp') || (isHorizontal && e.key === 'ArrowLeft')) {
                e.preventDefault();
                stepKbdMove(-1);
            } else if ((!isHorizontal && e.key === 'ArrowDown') || (isHorizontal && e.key === 'ArrowRight')) {
                e.preventDefault();
                stepKbdMove(1);
            } else if (e.key === 'Home') {
                e.preventDefault();
                stepKbdMove(0, 'start');
            } else if (e.key === 'End') {
                e.preventDefault();
                stepKbdMove(0, 'end');
            }
        }, { signal: signal });

        list.addEventListener('focusout', function (e: FocusEvent) {
            if (suppressBlurDrop || !kbdHandle) { return; }
            if (e.target === kbdHandle) {
                finishKbdGrab(false);
            }
        }, { signal: signal });

        var hostForm = list.closest('form');
        if (hostForm) {
            hostForm.addEventListener('reset', function () {
                global.setTimeout(function () {
                    var byId = new Map<string, HTMLElement>();
                    getItems(list).forEach(function (it) {
                        byId.set(it.getAttribute('data-wb-sortable-item') || '', it);
                    });
                    initialOrderIds.forEach(function (id) {
                        var el = byId.get(id);
                        if (el) { moveNodeBefore(list, el, dropLine); }
                    });
                }, 0);
            }, { signal: signal });
        }

        signal.addEventListener('abort', function () {
            if (dragPointerId !== null) { cleanupPointerDrag(); }
            if (kbdItem) { finishKbdGrab(false); }
        }, { once: true });
    }

    if (WBUI.registerControl) {
        WBUI.registerControl<HTMLElement>('[data-wb-sortable]', 'Sortable', mountSortable);
    }
})(window as WBUIGlobalHost);
