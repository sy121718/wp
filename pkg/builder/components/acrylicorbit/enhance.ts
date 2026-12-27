// acrylicorbit 交互增强：点击侧卡或翻页按钮绕椭圆轨道聚焦切卡。
function initAcrylicOrbit(): void {
    var els = document.querySelectorAll<HTMLElement>('[data-acrylicorbit]');
    if (!els.length) return;

    els.forEach(function (el) {
        if (el.dataset.orbitBound === '1') return;
        el.dataset.orbitBound = '1';

        var cards = el.querySelectorAll<HTMLButtonElement>('[data-ao-card]');
        const curOut = el.querySelector<HTMLElement>('[data-ao-cur]');
        const prevBtn = el.querySelector<HTMLButtonElement>('[data-ao-prev]');
        const nextBtn = el.querySelector<HTMLButtonElement>('[data-ao-next]');
        var total = cards.length;
        if (total <= 1) return;

        var cur = Math.max(0, Math.min(skySyncInitial(el, 0), total - 1));

        function pad2(n: number): string {
            return n < 10 ? '0' + n : String(n);
        }

        function slotOf(idx: number, active: number): number {
            var diff = (((idx - active) % total) + total) % total;
            if (diff > total / 2) diff -= total;
            return diff;
        }

        function focusIndex(nextIdx: number, fromSync?: boolean): void {
            var target = ((nextIdx % total) + total) % total;
            var changed = target !== cur;
            cur = target;
            cards.forEach(function (card, idx) {
                var slot = slotOf(idx, cur);
                card.setAttribute('data-slot', String(slot));
                card.setAttribute('aria-current', slot === 0 ? 'true' : 'false');
            });
            el.style.setProperty('--ao-pct', (((cur + 1) * 100) / total).toFixed(2) + '%');
            if (curOut) curOut.textContent = pad2(cur + 1);
            if (!fromSync && changed) skySyncEmit(el, cur);
        }
        el.addEventListener('sky:sync-set', function (ev: Event) {
            var detail = (ev as CustomEvent<{ index?: number }>).detail;
            if (!detail || typeof detail.index !== 'number') return;
            focusIndex(detail.index, true);
        });
        if (cur !== 0) focusIndex(cur, true);

        cards.forEach(function (card, idx) {
            card.addEventListener('click', function () {
                if (idx !== cur) focusIndex(idx);
            });
        });

        if (prevBtn) {
            prevBtn.addEventListener('click', function () { focusIndex(cur - 1); });
        }
        if (nextBtn) {
            nextBtn.addEventListener('click', function () { focusIndex(cur + 1); });
        }
        el.addEventListener('keydown', function (e: KeyboardEvent) {
            if (e.key === 'ArrowLeft') {
                e.preventDefault();
                focusIndex(cur - 1);
            } else if (e.key === 'ArrowRight') {
                e.preventDefault();
                focusIndex(cur + 1);
            }
        });
    });
}
