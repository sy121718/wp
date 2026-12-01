    // ---------- 文章列表分页：静态全量渲染 + 页内切分 ----------
    // 访客页是静态产物，运行时不允许回查文档树；这里只按 data-sky-al-page-size
    // 切分已经渲染好的卡片，并同步页码条。没有脚本时卡片全部可见、页码条不出现。
    function initArticleListPager() {
        var roots = document.querySelectorAll<HTMLElement>('[data-sky-al-pager]');
        if (!roots.length) return;
        roots.forEach(function (root) {
            // const：narrowing 会带进下面的 keydown 闭包，var 不会（TS18047）。
            const nav = root.querySelector<HTMLElement>('[data-sky-al-pager-nav]');
            if (!nav) return;
            var buttons = [].slice.call(nav.querySelectorAll<HTMLElement>('[data-sky-al-page]'));
            var cards = [].slice.call(root.querySelectorAll<HTMLElement>('.sky-article-list-card'));
            if (!buttons.length || !cards.length) return;
            var size = parseInt(root.dataset.skyAlPageSize || '0', 10);
            if (!(size > 0)) return;
            var pageCount = Math.ceil(cards.length / size);
            if (pageCount < 2) return;
            function show(page: number) {
                var current = Math.max(1, Math.min(page, pageCount));
                // 卡片编号取渲染顺序，模板不需要额外的下标属性。
                cards.forEach(function (card: HTMLElement, idx: number) {
                    card.hidden = Math.floor(idx / size) + 1 !== current;
                });
                buttons.forEach(function (btn: HTMLElement) {
                    var on = parseInt(btn.dataset.skyAlPage || '0', 10) === current;
                    btn.classList.toggle('is-active', on);
                    if (on) btn.setAttribute('aria-current', 'page');
                    else btn.removeAttribute('aria-current');
                });
            }
            function pageOf(btn: HTMLElement): number {
                var n = parseInt(btn.dataset.skyAlPage || '0', 10);
                return n > 0 ? n : 1;
            }
            buttons.forEach(function (btn: HTMLElement) {
                btn.addEventListener('click', function () {
                    show(pageOf(btn));
                    if (root.scrollIntoView) root.scrollIntoView({ behavior: 'smooth', block: 'nearest' });
                });
            });
            // 键盘等价入口：页码条内的方向键翻页（按钮自身 tab 顺序已可逐格跳）。
            nav.addEventListener('keydown', function (e: KeyboardEvent) {
                var t = e.target as Element | null;
                if (!t || !t.closest || !t.closest('[data-sky-al-page]')) return;
                var active = nav.querySelector<HTMLElement>('[data-sky-al-page].is-active');
                var cur = active ? pageOf(active) : 1;
                if (e.key === 'ArrowLeft' || e.key === 'Home') {
                    show(e.key === 'Home' ? 1 : cur - 1);
                    e.preventDefault();
                } else if (e.key === 'ArrowRight' || e.key === 'End') {
                    show(e.key === 'End' ? pageCount : cur + 1);
                    e.preventDefault();
                }
            });
            root.classList.add('is-paged');
            nav.hidden = false;
            show(1);
        });

        var filterBars = document.querySelectorAll<HTMLElement>('[data-sky-al-filter]');
        filterBars.forEach(function (bar) {
            if (bar.dataset.alFilterBound === '1') return;
            bar.dataset.alFilterBound = '1';
            var host = bar.closest<HTMLElement>('.sky-article-list');
            if (!host) return;
            var cards = [].slice.call(host.querySelectorAll<HTMLElement>('.sky-article-list-card')) as HTMLElement[];
            var btns = [].slice.call(bar.querySelectorAll<HTMLElement>('[data-al-cat]')) as HTMLElement[];
            bar.addEventListener('click', function (e: Event) {
                var target = e.target as HTMLElement | null;
                var btn = target && target.closest ? target.closest<HTMLElement>('[data-al-cat]') : null;
                if (!btn) return;
                var cat = btn.dataset.alCat || '*';
                btns.forEach(function (b) {
                    var on = b === btn;
                    b.classList.toggle('is-active', on);
                    b.setAttribute('aria-pressed', on ? 'true' : 'false');
                });
                cards.forEach(function (c) {
                    if (cat === '*') {
                        c.hidden = false;
                        return;
                    }
                    c.hidden = (c.dataset.alCategory || '') !== cat;
                });
            });
        });
    }
