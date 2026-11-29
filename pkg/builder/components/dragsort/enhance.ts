    // ---------- 拖拽排序：pointer 拖动 + Alt+方向键 ----------
    // 拖动中不移动 DOM：脚本只给被拖项写跟手位移 --sky-ds-dy，给让位项写平移
    // --sky-ds-shift。两者都由 CSS 过渡，视觉上是「其他项让位」；
    // 松手才重排 DOM 并派发 sky:reorder（detail: {from,to}）。键盘走同一条落位路径。
    function initDragSorts() {
        var roots = document.querySelectorAll<HTMLElement>('[data-dragsort]');
        if (!roots.length) return;
        roots.forEach(function (root) {
            if (root.dataset.dsBound === '1') return;
            root.dataset.dsBound = '1';
            var handleMode = root.dataset.handle === '1';
            // 手柄模式下项自身保留纵向滚动，触屏只能从手柄拖起；否则整项都是拖动起点。
            if (handleMode) {
                root.style.setProperty('touch-action', 'pan-y');
                root.querySelectorAll<HTMLElement>('.sky-ds-handle').forEach(function (h) {
                    h.addEventListener('pointerdown', function (e: PointerEvent) {
                        if (e.pointerType !== 'mouse') return;
                        // 鼠标从手柄按下也要作为拖起点：阻止触屏分支之外的内层滚动干扰。
                        e.stopPropagation();
                    });
                });
            }

            function items(): HTMLElement[] {
                return [].slice.call(root.querySelectorAll<HTMLElement>('.sky-ds-item')) as HTMLElement[];
            }

            // sync 是重排后的唯一落库入口：位置序号、隐藏 input、事件回读都从这里取。
            function sync(): void {
                var list = items();
                var vals: string[] = [];
                list.forEach(function (it: HTMLElement, i: number) {
                    it.setAttribute('aria-posinset', String(i + 1));
                    vals.push(it.dataset.value || '');
                });
                var hidden = root.querySelector<HTMLInputElement>('input[type="hidden"]');
                if (hidden) hidden.value = vals.join(',');
            }

            function moveItem(from: number, to: number): boolean {
                var list = items();
                if (from < 0 || from >= list.length || to < 0 || to >= list.length || from === to) return false;
                var item = list[from];
                if (to > from) root.insertBefore(item, list[to].nextSibling);
                else root.insertBefore(item, list[to]);
                sync();
                item.focus();
                root.dispatchEvent(new CustomEvent('sky:reorder', { bubbles: true, detail: { from: from, to: to } }));
                return true;
            }

            // 让位：给拖动起点与落点之间（不含落点）的项写平移量，方向由落点相对起点的位置决定。
            function paintShift(drag: HTMLElement, at: number, dy: number): void {
                var list = items();
                var from = list.indexOf(drag);
                list.forEach(function (it: HTMLElement, i: number) {
                    if (it === drag) return;
                    var shift = 0;
                    if (from < at && i > from && i <= at) shift = -drag.offsetHeight - gapPx();
                    else if (from > at && i >= at && i < from) shift = drag.offsetHeight + gapPx();
                    it.style.setProperty('--sky-ds-shift', shift ? shift + 'px' : '0px');
                });
                drag.style.setProperty('--sky-ds-dy', dy + 'px');
            }

            function gapPx(): number {
                var gap = parseFloat(getComputedStyle(root).rowGap || '0');
                return isFinite(gap) ? gap : 0;
            }

            var dragEl: HTMLElement | null = null;
            var startY = 0;
            var at = 0;
            var active = false;
            var pointerId: number | null = null;

            root.addEventListener('pointerdown', function (e: PointerEvent) {
                if (pointerId !== null) return;
                if (e.pointerType === 'mouse' && e.button !== 0) return;
                var target = e.target as HTMLElement;
                const item = target && target.closest ? target.closest<HTMLElement>('.sky-ds-item') : null;
                if (!item || item.parentElement !== root) return;
                // 手柄模式：鼠标可整项拖起（桌面没有滚动与拖拽的手势冲突），触屏必须从手柄起。
                if (handleMode && e.pointerType !== 'mouse') {
                    const handle = target.closest<HTMLElement>('.sky-ds-handle');
                    if (!handle) return;
                }
                dragEl = item;
                startY = e.clientY;
                at = items().indexOf(item);
                active = false;
                pointerId = e.pointerId;
                item.setPointerCapture(e.pointerId);
            });

            root.addEventListener('pointermove', function (e: PointerEvent) {
                if (pointerId === null || e.pointerId !== pointerId || !dragEl) return;
                var dy = e.clientY - startY;
                // 4px 死区：点按与拖动区分开，避免轻微手抖就被当成拖动。
                if (!active && Math.abs(dy) > 4) {
                    active = true;
                    dragEl.classList.add('is-dragging');
                }
                if (!active) return;
                var list = items();
                // 落点 = 被拖项中线当前压住的那一项（中线随跟手位移移动）。
                var mid = dragEl.getBoundingClientRect().top + dragEl.offsetHeight / 2;
                var next = 0;
                list.forEach(function (it: HTMLElement, i: number) {
                    if (it === dragEl) return;
                    var r = it.getBoundingClientRect();
                    var center = r.top + r.height / 2 + shiftOf(it);
                    if (mid > center) next = i;
                });
                at = next;
                paintShift(dragEl, at, dy);
                if (e.cancelable) e.preventDefault();
            });

            function shiftOf(it: HTMLElement): number {
                var v = parseFloat(getComputedStyle(it).getPropertyValue('--sky-ds-shift') || '0');
                return isFinite(v) ? v : 0;
            }

            function clearShift(): void {
                items().forEach(function (it: HTMLElement) {
                    it.style.removeProperty('--sky-ds-shift');
                    it.style.removeProperty('--sky-ds-dy');
                });
            }

            function finish(e: PointerEvent): void {
                if (pointerId === null || e.pointerId !== pointerId || !dragEl) return;
                if (dragEl.hasPointerCapture && dragEl.hasPointerCapture(e.pointerId)) {
                    dragEl.releasePointerCapture(e.pointerId);
                }
                var el = dragEl;
                var moved = active;
                var target = at;
                dragEl = null;
                pointerId = null;
                active = false;
                el.classList.remove('is-dragging');
                clearShift();
                if (!moved) return;
                var from = items().indexOf(el);
                if (from === target) return;
                // 松手落位：先重排 DOM 再同步，事件 detail 的 from/to 就是最终下标。
                var list = items();
                if (target > from) root.insertBefore(el, list[target].nextSibling);
                else root.insertBefore(el, list[target]);
                sync();
                el.focus();
                root.dispatchEvent(new CustomEvent('sky:reorder', { bubbles: true, detail: { from: from, to: target } }));
            }

            root.addEventListener('pointerup', finish);
            root.addEventListener('pointercancel', finish);
            // 指针在窗口外松开时 pointerup 可能落在 document 上。
            document.addEventListener('pointerup', finish);

            // 链接项被拖动过的那次 click 不应导航。
            root.addEventListener('click', function (e: Event) {
                if (!pointerId && active) return;
                var target = e.target as Element | null;
                if (target && target.closest && target.closest('.sky-ds-item[data-ds-dragged]')) e.preventDefault();
            });

            // 键盘等价路径：聚焦项后 Alt+↑/↓ 换位，Home/End 落到首尾。
            root.addEventListener('keydown', function (e: KeyboardEvent) {
                var target = e.target as HTMLElement;
                const item = target && target.closest ? target.closest<HTMLElement>('.sky-ds-item') : null;
                if (!item || item.parentElement !== root) return;
                var from = items().indexOf(item);
                var to = from;
                if (e.altKey && e.key === 'ArrowUp') to = from - 1;
                else if (e.altKey && e.key === 'ArrowDown') to = from + 1;
                else if (e.altKey && e.key === 'Home') to = 0;
                else if (e.altKey && e.key === 'End') to = items().length - 1;
                else return;
                e.preventDefault();
                moveItem(from, to);
            });

            sync();
        });
    }
