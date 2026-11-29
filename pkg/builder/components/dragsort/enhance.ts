    // ---------- 拖拽排序：pointer 拖动 + Alt+方向键 ----------
    // 拖动中不改 DOM：脚本只给被拖项写跟手位移 --sky-ds-dy，给起点与落点之间的项写
    // 让位平移 --sky-ds-shift，两者都由 CSS 过渡；松手才重排 DOM 并派发
    // sky:reorder（detail: {from,to}）。键盘（Alt+↑/↓/Home/End）走同一条落位路径。
    function initDragSorts() {
        var roots = document.querySelectorAll<HTMLElement>('[data-dragsort]');
        if (!roots.length) return;
        roots.forEach(function (root) {
            if (root.dataset.dsBound === '1') return;
            root.dataset.dsBound = '1';
            // 手柄模式：触屏只能从手柄拖起，项本身保留页面纵向滚动；鼠标没有手势冲突，整项可拖。
            var handleMode = root.dataset.handle === '1';

            function items(): HTMLElement[] {
                return [].slice.call(root.querySelectorAll<HTMLElement>('.sky-ds-item')) as HTMLElement[];
            }

            // sync 是落位后的唯一收尾：项序号、隐藏 input 的顺序值都从这里取。
            // 首次初始化也走它：模板静态渲染的序号缺位置语义外的信息时以此为准。
            function sync(): void {
                var list = items();
                var vals: string[] = [];
                list.forEach(function (it: HTMLElement, i: number) {
                    it.setAttribute('aria-posinset', String(i + 1));
                    it.setAttribute('aria-setsize', String(list.length));
                    vals.push(it.dataset.value || '');
                });
                var hidden = root.querySelector<HTMLInputElement>('input[type="hidden"]');
                if (hidden) hidden.value = vals.join(',');
            }

            function emit(el: HTMLElement, from: number, to: number): void {
                sync();
                el.focus();
                root.dispatchEvent(new CustomEvent('sky:reorder', { bubbles: true, detail: { from: from, to: to } }));
            }

            function gapPx(): number {
                var gap = parseFloat(getComputedStyle(root).rowGap || '0');
                return isFinite(gap) ? gap : 0;
            }

            function shiftOf(it: HTMLElement): number {
                var v = parseFloat(getComputedStyle(it).getPropertyValue('--sky-ds-shift') || '0');
                return isFinite(v) ? v : 0;
            }

            // 让位：被拖项跨过的邻居各让出一格；方向由「拖动起点 → 当前落点」的先后决定。
            function paintShift(drag: HTMLElement, at: number, dy: number): void {
                var list = items();
                var from = list.indexOf(drag);
                var step = drag.offsetHeight + gapPx();
                list.forEach(function (it: HTMLElement, i: number) {
                    if (it === drag) return;
                    var shift = 0;
                    if (from < at && i > from && i <= at) shift = -step;
                    else if (from > at && i >= at && i < from) shift = step;
                    it.style.setProperty('--sky-ds-shift', shift ? shift + 'px' : '0px');
                });
                drag.style.setProperty('--sky-ds-dy', dy + 'px');
            }

            function clearShift(): void {
                items().forEach(function (it: HTMLElement) {
                    it.style.removeProperty('--sky-ds-shift');
                    it.style.removeProperty('--sky-ds-dy');
                });
            }

            // 落点 = 被拖项中线越过的邻居个数（= 落位后的下标）。邻居中心含它当前的让位量：
            // 让位后的邻居离中线更远，天然形成回滞，中线在边界附近来回不会让项抖动。
            function targetOf(drag: HTMLElement): number {
                var list = items();
                var mid = drag.getBoundingClientRect().top + drag.offsetHeight / 2;
                var before = 0;
                list.forEach(function (it: HTMLElement) {
                    if (it === drag) return;
                    var r = it.getBoundingClientRect();
                    if (mid > r.top + r.height / 2 + shiftOf(it)) before++;
                });
                return Math.max(0, Math.min(before, list.length - 1));
            }

            // 落位是拖动与键盘共用的一次换位：先重排 DOM，再同步并派发事件。
            function applyMove(el: HTMLElement, to: number): void {
                var list = items();
                var from = list.indexOf(el);
                if (from < 0 || to < 0 || to >= list.length || from === to) return;
                if (to > from) root.insertBefore(el, list[to].nextSibling);
                else root.insertBefore(el, list[to]);
                emit(el, from, to);
            }

            var dragEl: HTMLElement | null = null;
            var pointerId: number | null = null;
            var startY = 0;
            var active = false;
            var suppressClick = false;

            root.addEventListener('pointerdown', function (e: PointerEvent) {
                if (pointerId !== null) return;
                if (e.pointerType === 'mouse' && e.button !== 0) return;
                var target = e.target as HTMLElement;
                const item = target && target.closest ? target.closest<HTMLElement>('.sky-ds-item') : null;
                if (!item || item.parentElement !== root) return;
                if (handleMode && e.pointerType !== 'mouse' && !target.closest('.sky-ds-handle')) return;
                dragEl = item;
                pointerId = e.pointerId;
                startY = e.clientY;
                active = false;
                item.setPointerCapture(e.pointerId);
            });

            root.addEventListener('pointermove', function (e: PointerEvent) {
                if (pointerId === null || e.pointerId !== pointerId || !dragEl) return;
                var dy = e.clientY - startY;
                // 4px 死区：点按与拖动区分开，轻微手抖不算拖动。
                if (!active && Math.abs(dy) > 4) {
                    active = true;
                    dragEl.classList.add('is-dragging');
                }
                if (!active) return;
                paintShift(dragEl, targetOf(dragEl), dy);
                if (e.cancelable) e.preventDefault();
            });

            function finish(e: PointerEvent): void {
                if (pointerId === null || e.pointerId !== pointerId || !dragEl) return;
                if (dragEl.hasPointerCapture && dragEl.hasPointerCapture(e.pointerId)) {
                    dragEl.releasePointerCapture(e.pointerId);
                }
                var el = dragEl;
                var moved = active;
                var to = active ? targetOf(el) : -1;
                dragEl = null;
                pointerId = null;
                active = false;
                el.classList.remove('is-dragging');
                clearShift();
                // 拖动过的那次 click 不导航（链接项松手不应跳页）。
                suppressClick = moved;
                if (moved) applyMove(el, to);
            }

            root.addEventListener('pointerup', finish);
            root.addEventListener('pointercancel', finish);
            // 指针在窗口外松开时 pointerup 可能落在 document 上。
            document.addEventListener('pointerup', finish);

            // 捕获阶段吞掉拖动后的那次点击：拖动结束不是「点击」。
            root.addEventListener('click', function (e: Event) {
                if (!suppressClick) return;
                suppressClick = false;
                e.preventDefault();
                e.stopPropagation();
            }, true);

            // 键盘等价路径：聚焦项后 Alt+↑/↓ 换位，Alt+Home/End 落到首尾。
            root.addEventListener('keydown', function (e: KeyboardEvent) {
                if (!e.altKey) return;
                var target = e.target as HTMLElement;
                const item = target && target.closest ? target.closest<HTMLElement>('.sky-ds-item') : null;
                if (!item || item.parentElement !== root) return;
                var list = items();
                var from = list.indexOf(item);
                if (e.key === 'ArrowUp') applyMove(item, from - 1);
                else if (e.key === 'ArrowDown') applyMove(item, from + 1);
                else if (e.key === 'Home') applyMove(item, 0);
                else if (e.key === 'End') applyMove(item, list.length - 1);
                else return;
                e.preventDefault();
            });

            sync();
        });
    }
