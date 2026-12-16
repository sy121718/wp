    // ---------- 卡片堆叠（悬停/默认态）：默认叠放，滑入视口自动展开 ----------
    // 展开态几何全部留在构建期静态 CSS 的 .is-unfolded 规则里，脚本只负责观察视口与交互解锁；
    // 无 JS 或减少动效环境下，卡片仍可经由 CSS :hover 或触屏展开规则正常查看。
    function initCardStackHover() {
        var roots = document.querySelectorAll<HTMLElement>('[data-cardstack-hover]');
        if (!roots.length) return;
        var reduce = !!(window.matchMedia && window.matchMedia('(prefers-reduced-motion: reduce)').matches);
        var ioSupported = typeof IntersectionObserver !== 'undefined';

        roots.forEach(function (root) {
            if (root.dataset.hoverBound === '1') return;
            root.dataset.hoverBound = '1';
            if (reduce || !ioSupported) {
                root.classList.add('is-unfolded');
                return;
            }
            var io: IntersectionObserver | null = null;
            function unfold() {
                if (root.classList.contains('is-unfolded')) return;
                root.classList.add('is-unfolded');
                if (io) {
                    io.disconnect();
                    io = null;
                }
            }
            root.addEventListener('pointerenter', unfold);
            root.addEventListener('focusin', unfold);
            root.addEventListener('click', unfold);
            requestAnimationFrame(function () {
                io = new IntersectionObserver(function (entries) {
                    if (entries.some(function (entry) { return entry.isIntersecting; })) {
                        requestAnimationFrame(unfold);
                    }
                }, { threshold: 0.22 });
                io.observe(root);
            });
        });
    }
