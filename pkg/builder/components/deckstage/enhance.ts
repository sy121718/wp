// ---------- 叠卡展台：左侧不对称叠卡 + 右侧详情同步 + 分类筛选 + 联动组协议 ----------
function initDeckStages(): void {
    var roots = document.querySelectorAll<HTMLElement>('[data-deckstage]');
    if (!roots.length) return;
    roots.forEach(function (root) {
        if (root.dataset.dsBound === '1') return;
        root.dataset.dsBound = '1';

        var allCards = Array.prototype.slice.call(root.querySelectorAll<HTMLElement>('[data-ds-card]')) as HTMLElement[];
        var allPanels = Array.prototype.slice.call(root.querySelectorAll<HTMLElement>('[data-ds-panel]')) as HTMLElement[];
        var filters = Array.prototype.slice.call(root.querySelectorAll<HTMLButtonElement>('[data-ds-filter]')) as HTMLButtonElement[];
        var stage = root.querySelector<HTMLElement>('.sky-ds-stage');
        var curEl = root.querySelector<HTMLElement>('[data-ds-cur]');
        var totalEl = root.querySelector<HTMLElement>('[data-ds-total]');
        var prevBtn = root.querySelector<HTMLButtonElement>('[data-ds-prev]');
        var nextBtn = root.querySelector<HTMLButtonElement>('[data-ds-next]');
        var loop = root.getAttribute('data-ds-loop') === '1';

        if (!allCards.length) return;

        var currentCat = '';
        var visibleIndices: number[] = allCards.map(function (_, i) { return i; });
        var activePos = Math.max(0, Math.min(skySyncInitial(root, 0), visibleIndices.length - 1));

        function pad2(n: number): string {
            return n < 10 ? '0' + n : String(n);
        }

        function rebuildVisible(cat: string): void {
            currentCat = cat;
            visibleIndices = [];
            for (var i = 0; i < allCards.length; i++) {
                var cardCat = allCards[i].getAttribute('data-ds-cat') || '';
                if (!cat || cardCat === cat) visibleIndices.push(i);
            }
            if (!visibleIndices.length) {
                visibleIndices = allCards.map(function (_, i) { return i; });
            }
            activePos = 0;
        }

        function apply(): void {
            var total = visibleIndices.length;
            var posByIndex: Record<number, number> = Object.create(null);
            for (var p = 0; p < total; p++) {
                posByIndex[visibleIndices[p]] = p;
            }
            var activeRawIdx = visibleIndices[activePos];
            var half = total / 2;

            for (var i = 0; i < allCards.length; i++) {
                var card = allCards[i];
                var visPos = posByIndex[i];
                if (visPos === undefined) {
                    card.classList.add('is-filtered-out');
                    card.classList.remove('is-active');
                    card.setAttribute('aria-hidden', 'true');
                    continue;
                }
                card.classList.remove('is-filtered-out');
                var off = visPos - activePos;
                if (loop && total > 2) {
                    off = ((off + half) % total + total) % total - half;
                }
                var side = off < 0 ? 'prev' : (off > 0 ? 'next' : 'active');
                card.style.setProperty('--ds-off', String(off));
                card.style.setProperty('--ds-abs', String(Math.abs(off)));
                card.dataset.dsSide = side;
                card.classList.toggle('is-active', side === 'active');
                card.setAttribute('aria-hidden', Math.abs(off) > 4 ? 'true' : 'false');
            }

            for (var j = 0; j < allPanels.length; j++) {
                var on = j === activeRawIdx;
                allPanels[j].classList.toggle('is-active', on);
                allPanels[j].setAttribute('aria-hidden', on ? 'false' : 'true');
            }

            if (curEl) curEl.textContent = pad2(activePos + 1);
            if (totalEl) totalEl.textContent = pad2(total);
            if (prevBtn) prevBtn.disabled = !loop && activePos <= 0;
            if (nextBtn) nextBtn.disabled = !loop && activePos >= total - 1;
        }

        function go(pos: number, fromSync?: boolean): void {
            var total = visibleIndices.length;
            if (!total) return;
            var next: number;
            if (loop) {
                next = ((pos % total) + total) % total;
            } else {
                next = Math.max(0, Math.min(pos, total - 1));
            }
            if (next === activePos) return;
            activePos = next;
            apply();
            if (!fromSync) skySyncEmit(root, activePos);
        }

        root.addEventListener('sky:sync-set', function (ev: Event) {
            var detail = (ev as CustomEvent<{ index?: number }>).detail;
            if (!detail || typeof detail.index !== 'number') return;
            go(detail.index, true);
        });

        allCards.forEach(function (card, rawIdx) {
            card.addEventListener('click', function (ev: MouseEvent) {
                if (moved) {
                    moved = false;
                    ev.preventDefault();
                    ev.stopPropagation();
                    return;
                }
                var pos = visibleIndices.indexOf(rawIdx);
                if (pos >= 0 && pos !== activePos) {
                    ev.preventDefault();
                    go(pos);
                }
            });
        });

        if (prevBtn) prevBtn.addEventListener('click', function () { go(activePos - 1); });
        if (nextBtn) nextBtn.addEventListener('click', function () { go(activePos + 1); });

        filters.forEach(function (btn) {
            btn.addEventListener('click', function () {
                var cat = btn.getAttribute('data-ds-filter') || '';
                if (cat === currentCat) return;
                filters.forEach(function (f) {
                    var active = f === btn;
                    f.classList.toggle('is-active', active);
                    f.setAttribute('aria-selected', active ? 'true' : 'false');
                });
                rebuildVisible(cat);
                apply();
                skySyncEmit(root, activePos);
            });
        });

        var drag: { x: number; dx: number } | null = null;
        var moved = false;
        var SWIPE_PX = 60;
        if (stage) {
            const stageEl: HTMLElement = stage;
            var activePointerId: number | null = null;
            var captured = false;
            stageEl.addEventListener('pointerdown', function (e: PointerEvent) {
                if (e.button && e.button !== 0) return;
                var target = e.target as HTMLElement | null;
                if (target && target.closest && target.closest('button, a, input, label, select, textarea')) return;
                drag = { x: e.clientX, dx: 0 };
                activePointerId = e.pointerId;
                captured = false;
                moved = false;
            });
            stageEl.addEventListener('pointermove', function (e: PointerEvent) {
                if (!drag || e.pointerId !== activePointerId) return;
                drag.dx = e.clientX - drag.x;
                if (Math.abs(drag.dx) > 8) {
                    moved = true;
                    root.classList.add('is-dragging');
                    if (!captured && stageEl.setPointerCapture) {
                        captured = true;
                        try { stageEl.setPointerCapture(e.pointerId); } catch (_) {}
                    }
                }
            });
            var endDrag = function () {
                if (!drag) return;
                var dx = drag.dx;
                drag = null;
                activePointerId = null;
                captured = false;
                root.classList.remove('is-dragging');
                if (dx <= -SWIPE_PX) go(activePos + 1);
                else if (dx >= SWIPE_PX) go(activePos - 1);
            };
            stageEl.addEventListener('pointerup', endDrag);
            stageEl.addEventListener('pointercancel', endDrag);
            stageEl.addEventListener('lostpointercapture', endDrag);

            var WHEEL_STEP = 50;
            var WHEEL_COOLDOWN = 360;
            var acc = 0;
            var lockUntil = 0;
            stageEl.addEventListener('wheel', function (e: WheelEvent) {
                var d = e.deltaY !== 0 ? e.deltaY : e.deltaX;
                if (!d) return;
                var now = Date.now();
                if (now < lockUntil) {
                    acc = 0;
                    e.preventDefault();
                    return;
                }
                acc += d;
                if (Math.abs(acc) < WHEEL_STEP) {
                    e.preventDefault();
                    return;
                }
                var dir = acc > 0 ? 1 : -1;
                acc = 0;
                var total = visibleIndices.length;
                var next = activePos + dir;
                if (!loop && (next < 0 || next >= total)) return;
                go(next);
                lockUntil = now + WHEEL_COOLDOWN;
                e.preventDefault();
            }, { passive: false });
        }

        root.addEventListener('keydown', function (e: KeyboardEvent) {
            if (e.key === 'ArrowLeft') { go(activePos - 1); e.preventDefault(); }
            else if (e.key === 'ArrowRight') { go(activePos + 1); e.preventDefault(); }
        });

        apply();

        // 叠卡共用同一栅格，原生懒加载会在进入视口之前同时请求整组封面。
        // 观察有固定比例的外层，图片尚未显示时也能准确判断哪张侧卡需要加载。
        var covers = root.querySelectorAll<HTMLElement>('.sky-ds-media');
        if (covers.length > 0) {
            if ('IntersectionObserver' in window) {
                var observer = new IntersectionObserver(function (entries) {
                    entries.forEach(function (entry) {
                        if (!entry.isIntersecting) return;
                        entry.target.classList.add('is-in-view');
                        observer.unobserve(entry.target);
                    });
                });
                covers.forEach(function (cover) { observer.observe(cover); });
            } else {
                covers.forEach(function (cover) { cover.classList.add('is-in-view'); });
            }
        }
    });
}
