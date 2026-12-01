    // ---------- 筛选标签：切换选中态，同步隐藏 input 并过滤同容器内容项 ----------
    function initFilterChips() {
        var els = document.querySelectorAll<HTMLElement>('[data-filter-chips]');
        if (!els.length) return;
        els.forEach(function (el) {
            if (el.dataset.chipsBound === '1') return;
            el.dataset.chipsBound = '1';
            var multiple = el.dataset.multiple === '1';
            var fieldName = el.dataset.fieldName || '';
            function syncInputsAndTargets() {
                var activeVals: string[] = [];
                el.querySelectorAll<HTMLElement>('.sky-chip').forEach(function (c) {
                    if (c.getAttribute('aria-pressed') === 'true') {
                        activeVals.push(c.dataset.value || '');
                    }
                });
                if (fieldName) {
                    el.querySelectorAll('input[type="hidden"]').forEach(function (inp) { inp.remove(); });
                    activeVals.forEach(function (val) {
                        var inp = document.createElement('input');
                        inp.type = 'hidden';
                        inp.name = fieldName;
                        inp.value = val;
                        el.appendChild(inp);
                    });
                }
                // 就近在当前区块或整页过滤带 data-category / data-filter-item 的条目。
                var scope = el.closest('section, .sky-section') || document;
                var targets = scope.querySelectorAll<HTMLElement>('[data-category], [data-filter-item]');
                if (!targets.length) return;
                var showAll = activeVals.length === 0 || activeVals.some(function (v) {
                    var lv = v.toLowerCase();
                    return lv === '*' || lv === 'all' || v === '全部';
                });
                targets.forEach(function (item) {
                    if (showAll) {
                        item.hidden = false;
                        return;
                    }
                    var raw = item.dataset.category || item.dataset.filterItem || '';
                    var cats = raw.split(',').map(function (s) { return s.trim(); }).filter(Boolean);
                    item.hidden = !activeVals.some(function (v) { return cats.indexOf(v) >= 0; });
                });
            }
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
                syncInputsAndTargets();
                el.dispatchEvent(new CustomEvent('sky:filters', { bubbles: true, detail: { value: chip.dataset.value, active: on } }));
            });
        });
    }
