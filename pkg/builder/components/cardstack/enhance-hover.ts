    // ---------- 卡片堆叠（悬停/默认态）：默认叠放，滑入视口自动展开 ----------
    // 展开态几何全部留在构建期静态 CSS 的 .is-unfolded 规则里，脚本只负责观察视口与交互解锁；
    // 叠页翻书（data-cardstack-flipbook）不做入视口自动展开，改为悬停/聚焦翻开、移开倒序收回，
    // 触屏端通过点击在叠页间切换展开态。
    // 无 JS 或减少动效环境下，卡片仍可经由 CSS :hover 或触屏规则正常查看。
    function initCardStackHover() {
        var roots = document.querySelectorAll<HTMLElement>('[data-cardstack-hover]');
        if (!roots.length) return;
        var mq = skyReducedMotion();
        var reduce = !!(mq && mq.matches);
        var ioSupported = typeof IntersectionObserver !== 'undefined';
        var canHover = !!(window.matchMedia && window.matchMedia('(hover: hover)').matches);

        roots.forEach(function (root) {
            if (root.dataset.hoverBound === '1') return;
            root.dataset.hoverBound = '1';

            if (root.hasAttribute('data-cardstack-flipbook') || root.hasAttribute('data-cardstack-hover-manual')) {
                if (canHover) return;
                root.addEventListener('click', function (ev) {
                    var target = ev.target as HTMLElement | null;
                    if (target && target.closest('a, button, input, label')) return;
                    root.classList.toggle('is-unfolded');
                });
                document.addEventListener('click', function (ev) {
                    if (!root.contains(ev.target as Node)) {
                        root.classList.remove('is-unfolded');
                    }
                });
                return;
            }

            if (reduce || !ioSupported) {
                root.classList.add('is-unfolded');
                return;
            }
            var cancelObserve: (() => void) | null = null;
            function unfold() {
                if (root.classList.contains('is-unfolded')) return;
                root.classList.add('is-unfolded');
                if (cancelObserve) {
                    cancelObserve();
                    cancelObserve = null;
                }
            }
            root.addEventListener('pointerenter', unfold);
            root.addEventListener('focusin', unfold);
            root.addEventListener('click', unfold);
            requestAnimationFrame(function () {
                cancelObserve = skyOnEnterViewport(root, function () { requestAnimationFrame(unfold); }, 0.22);
            });
        });
    }
