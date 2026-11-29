    // ---------- 分段控制器：点击切换选中项，背景由 --sky-seg-index 驱动滑动 ----------
    function initSegmented() {
        var els = document.querySelectorAll<HTMLElement>('[data-segmented]');
        if (!els.length) return;
        els.forEach(function (el) {
            if (el.dataset.segBound === '1') return;
            el.dataset.segBound = '1';
            const items = el.querySelectorAll<HTMLElement>('.sky-seg-item');
            el.addEventListener('click', function (e) {
                var target = e.target as HTMLElement;
                var btn = target.closest<HTMLElement>('.sky-seg-item');
                if (!btn) return;
                var idx = parseInt(btn.dataset.segIndex || '0', 10);
                el.style.setProperty('--sky-seg-index', String(idx));
                items.forEach(function (b) {
                    var on = b === btn;
                    b.classList.toggle('is-active', on);
                    b.setAttribute('aria-selected', on ? 'true' : 'false');
                });
                el.dispatchEvent(new CustomEvent('sky:segmented', { bubbles: true, detail: { index: idx } }));
            });
        });
    }
