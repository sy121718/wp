    // ---------- 筛选标签：切换选中态，同步隐藏 input ----------
    function initFilterChips() {
        var els = document.querySelectorAll<HTMLElement>('[data-filter-chips]');
        if (!els.length) return;
        els.forEach(function (el) {
            if (el.dataset.chipsBound === '1') return;
            el.dataset.chipsBound = '1';
            var multiple = el.dataset.multiple === '1';
            el.addEventListener('click', function (e) {
                var target = e.target as HTMLElement;
                const chip = target.closest<HTMLElement>('.sky-chip');
                if (!chip) return;
                var on = chip.getAttribute('aria-pressed') !== 'true';
                if (!multiple && on) {
                    // 单选：先清掉其它选中项。
                    el.querySelectorAll<HTMLElement>('.sky-chip').forEach(function (c) {
                        c.classList.remove('is-active');
                        c.setAttribute('aria-pressed', 'false');
                    });
                }
                chip.classList.toggle('is-active', on);
                chip.setAttribute('aria-pressed', on ? 'true' : 'false');
                el.dispatchEvent(new CustomEvent('sky:filters', { bubbles: true, detail: { value: chip.dataset.value, active: on } }));
            });
        });
    }
