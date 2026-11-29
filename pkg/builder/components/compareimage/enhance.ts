    // ---------- 前后对比：range 值驱动裁切与分隔线位置 ----------
    function initCompareImages() {
        var els = document.querySelectorAll<HTMLElement>('[data-compare-image]');
        if (!els.length) return;
        els.forEach(function (el) {
            if (el.dataset.ciBound === '1') return;
            el.dataset.ciBound = '1';
            // const 保留判空窄化：input 回调仍读同一个 range。
            const range = el.querySelector<HTMLInputElement>('.sky-ci-range');
            if (!range) return;
            var paint = function () {
                el.style.setProperty('--sky-ci-pos', range.value + '%');
            };
            range.addEventListener('input', paint);
            paint();
        });
    }
