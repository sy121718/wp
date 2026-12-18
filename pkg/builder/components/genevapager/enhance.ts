// genevapager 交互增强：拨动马耳他十字槽轮角度同步切换内容页卡。
function initGenevaPager(): void {
    var els = document.querySelectorAll<HTMLElement>('[data-genevapager]');
    if (!els.length) return;

    els.forEach(function (el) {
        if (el.dataset.genevaBound === '1') return;
        el.dataset.genevaBound = '1';

        var cards = el.querySelectorAll<HTMLElement>('[data-gp-card]');
        var dots = el.querySelectorAll<HTMLButtonElement>('[data-gp-dot]');
        const curOut = el.querySelector<HTMLElement>('[data-gp-cur]');
        const prevBtn = el.querySelector<HTMLButtonElement>('[data-gp-prev]');
        const nextBtn = el.querySelector<HTMLButtonElement>('[data-gp-next]');
        if (cards.length <= 1) return;

        var cur = 0;
        var wheelSteps = 0;
        var total = cards.length;
        var autoplayMs = Math.max(0, parseInt(el.dataset.autoplay || '0', 10) || 0);
        var timerId = 0;
        var hovered = false;
        var visible = false;

        function pad2(n: number): string {
            return n < 10 ? '0' + n : String(n);
        }

        function go(nextIdx: number, dirHint: number): void {
            var target = ((nextIdx % total) + total) % total;
            if (target === cur) return;
            var dir = dirHint !== 0 ? dirHint : (target > cur ? 1 : -1);
            cur = target;
            wheelSteps += dir;

            el.style.setProperty('--gp-step', String(wheelSteps));
            el.style.setProperty('--gp-dir', String(dir));

            cards.forEach(function (card, i) {
                card.classList.toggle('is-active', i === cur);
            });
            dots.forEach(function (dot, i) {
                var on = i === cur;
                dot.classList.toggle('is-active', on);
                dot.setAttribute('aria-pressed', on ? 'true' : 'false');
            });
            if (curOut) curOut.textContent = pad2(cur + 1);
        }

        function stopAuto(): void {
            if (timerId) {
                window.clearInterval(timerId);
                timerId = 0;
            }
        }

        function startAuto(): void {
            stopAuto();
            if (autoplayMs < 800 || hovered || !visible || document.hidden) return;
            timerId = window.setInterval(function () {
                if (!el.isConnected) {
                    stopAuto();
                    return;
                }
                go(cur + 1, 1);
            }, autoplayMs);
        }

        document.addEventListener('visibilitychange', function () {
            if (document.hidden) stopAuto();
            else startAuto();
        });

        if (prevBtn) {
            prevBtn.addEventListener('click', function () {
                go(cur - 1, -1);
                startAuto();
            });
        }
        if (nextBtn) {
            nextBtn.addEventListener('click', function () {
                go(cur + 1, 1);
                startAuto();
            });
        }
        dots.forEach(function (dot, idx) {
            dot.addEventListener('click', function () {
                go(idx, idx > cur ? 1 : -1);
                startAuto();
            });
        });

        el.addEventListener('keydown', function (e: KeyboardEvent) {
            if (e.key === 'ArrowLeft') {
                e.preventDefault();
                go(cur - 1, -1);
                startAuto();
            } else if (e.key === 'ArrowRight') {
                e.preventDefault();
                go(cur + 1, 1);
                startAuto();
            }
        });
        el.addEventListener('pointerenter', function () {
            hovered = true;
            stopAuto();
        });
        el.addEventListener('pointerleave', function () {
            hovered = false;
            startAuto();
        });

        if ('IntersectionObserver' in window) {
            var io = new IntersectionObserver(function (entries) {
                entries.forEach(function (entry) {
                    visible = entry.isIntersecting;
                    if (visible) startAuto();
                    else stopAuto();
                });
            }, { threshold: 0.2 });
            io.observe(el);
        } else {
            visible = true;
            startAuto();
        }
    });
}
