// glassmetrics 交互增强：悬停追踪指针位置并更新流体光晕与轻量 3D 倾角。
function initGlassMetrics(): void {
    var roots = document.querySelectorAll<HTMLElement>('[data-glassmetrics]');
    if (!roots.length) return;

    var reduced = typeof window.matchMedia === 'function' &&
        window.matchMedia('(prefers-reduced-motion: reduce)').matches;
    var finePointer = typeof window.matchMedia === 'function' &&
        window.matchMedia('(hover: hover) and (pointer: fine)').matches;
    if (reduced || !finePointer) return;

    roots.forEach(function (root) {
        if (root.dataset.glassmetricsBound === '1') return;
        root.dataset.glassmetricsBound = '1';

        var cards = root.querySelectorAll<HTMLElement>('.sky-gm-card');
        cards.forEach(function (card) {
            const c = card;
            var rafId = 0;
            var lastX = 0.5;
            var lastY = 0.5;

            function flush(): void {
                rafId = 0;
                var px = (lastX * 100).toFixed(2) + '%';
                var py = (lastY * 100).toFixed(2) + '%';
                var rx = ((0.5 - lastY) * 6).toFixed(2) + 'deg';
                var ry = ((lastX - 0.5) * 6).toFixed(2) + 'deg';
                c.style.setProperty('--gm-x', px);
                c.style.setProperty('--gm-y', py);
                c.style.setProperty('--gm-rx', rx);
                c.style.setProperty('--gm-ry', ry);
            }

            c.addEventListener('pointermove', function (e: PointerEvent) {
                var rect = c.getBoundingClientRect();
                if (rect.width <= 0 || rect.height <= 0) return;
                lastX = Math.max(0, Math.min(1, (e.clientX - rect.left) / rect.width));
                lastY = Math.max(0, Math.min(1, (e.clientY - rect.top) / rect.height));
                c.classList.add('is-lit');
                if (!rafId) {
                    rafId = window.requestAnimationFrame(flush);
                }
            });

            c.addEventListener('pointerleave', function () {
                if (rafId) {
                    window.cancelAnimationFrame(rafId);
                    rafId = 0;
                }
                c.classList.remove('is-lit');
                c.style.setProperty('--gm-rx', '0deg');
                c.style.setProperty('--gm-ry', '0deg');
            });
        });
    });
}
