    // ---------- 下拉刷新：下拉露出指示，过阈值松手触发 ----------
    function initPullRefresh() {
        var els = document.querySelectorAll<HTMLElement>('[data-pull-refresh]');
        if (!els.length) return;
        els.forEach(function (el) {
            if (el.dataset.prBound === '1') return;
            el.dataset.prBound = '1';
            var startY = 0;
            var pulling = false;
            var threshold = 64;
            el.addEventListener('pointerdown', function (e: PointerEvent) {
                // 只在已经滚到顶部时才开始记录下拉。
                if (el.scrollTop > 0) return;
                startY = e.clientY;
                pulling = true;
            });
            el.addEventListener('pointermove', function (e: PointerEvent) {
                if (!pulling) return;
                var dy = e.clientY - startY;
                if (dy <= 0) { el.style.setProperty('--sky-pr-pull', '0px'); return; }
                // 阻尼：越往下拉越吃力，最多 96px。
                var dist = Math.min(96, dy * 0.5);
                el.style.setProperty('--sky-pr-pull', dist + 'px');
                el.classList.toggle('is-pulling', dist >= threshold);
            });
            var end = function () {
                if (!pulling) return;
                pulling = false;
                var wasReady = el.classList.contains('is-pulling');
                el.style.setProperty('--sky-pr-pull', '0px');
                if (wasReady) {
                    el.classList.add('is-refreshing');
                    el.dispatchEvent(new CustomEvent('sky:refresh', { bubbles: true }));
                    // 宿主接真实刷新；这里 900ms 后收尾，避免永远转。
                    window.setTimeout(function () { el.classList.remove('is-refreshing', 'is-pulling'); }, 900);
                } else {
                    el.classList.remove('is-pulling');
                }
            };
            el.addEventListener('pointerup', end);
            el.addEventListener('pointerleave', end);
        });
    }
