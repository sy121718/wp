    // ---------- 轮播：箭头 / 圆点 / 自动播放 / 循环 ----------
    // 键盘、自动播放（悬停/聚焦/后台标签/减少动效）与滚动停稳同步走站点共享控制器；
    // 这里只保留 core.slider 的 DOM 契约：索引 = 屏、圆点与进度条。
    function initSliders() {
        var roots = document.querySelectorAll<HTMLElement>('[data-slider]');
        roots.forEach(function (root) {
            function own(selector: string): HTMLElement[] {
                return Array.from(root.querySelectorAll<HTMLElement>(selector)).filter(function (el) { return el.closest('[data-slider]') === root; });
            }
            var track = own('[data-track]')[0];
            var slides = own('.sky-slide');
            if (!track || !slides.length || root.dataset.sliderBound) return;
            root.dataset.sliderBound = '1';
            // 滚动域与箭头定位域分离；共享使用者均由模板提供 viewport。
            var viewport = own('[data-viewport]')[0] || root;
            var idx = skySyncInitial(root, 0);
            var total = slides.length;
            var loop = !!root.dataset.loop;
            var mq = skyReducedMotion();
            function slideWidth() { return slides[0] ? slides[0].getBoundingClientRect().width : 0; }
            function lastIndex() {
                var w = slideWidth();
                var perView = w > 0 ? Math.max(1, Math.round(viewport.clientWidth / w)) : 1;
                return Math.max(0, total - perView);
            }
            function clamp(i: number) { return Math.max(0, Math.min(i, lastIndex())); }
            function go(i: number, fromSync?: boolean) {
                var nextIdx = clamp(i);
                var changed = nextIdx !== idx;
                idx = nextIdx;
                viewport.scrollTo({ left: slideWidth() * idx, behavior: skyScrollBehavior(true, mq) });
                updateDots();
                if (!fromSync && changed) skySyncEmit(root, idx);
            }
            root.addEventListener('sky:sync-set', function (ev: Event) {
                var detail = (ev as CustomEvent<{ index?: number }>).detail;
                if (!detail || typeof detail.index !== 'number') return;
                go(detail.index, true);
            });
            // loop 只在用户/自动播放越过首尾时回绕；原生滚动到末页保持末页。
            function next() { go(loop && idx >= lastIndex() ? 0 : idx + 1); }
            function prev() { go(loop && idx <= 0 ? lastIndex() : idx - 1); }
            var dots = own('.sky-slider-dot');
            var progressBar = own('[data-progress]')[0];
            var progressFill = own('[data-progress-fill]')[0];
            var prevBtn = own('[data-prev]')[0];
            var nextBtn = own('[data-next]')[0];
            var navigation = own('.sky-slider-controls,.sky-slider-dots,.sky-slider-arrows,[data-prev],[data-next],[data-progress]');
            dots.forEach(function (dot, i) {
                dot.addEventListener('click', function (e) { e.preventDefault(); go(i); });
            });
            if (progressBar) {
                progressBar.addEventListener('click', function (e: MouseEvent) {
                    var rect = progressBar.getBoundingClientRect();
                    if (rect.width <= 0) return;
                    var ratio = Math.max(0, Math.min(1, (e.clientX - rect.left) / rect.width));
                    go(Math.round(ratio * lastIndex()));
                });
            }
            function updateDots() {
                var last = lastIndex();
                root.classList.toggle('sky-slider-static', last === 0);
                root.tabIndex = last === 0 ? -1 : 0;
                navigation.forEach(function (nav) {
                    nav.hidden = last === 0;
                    nav.style.display = last === 0 ? 'none' : '';
                });
                dots.forEach(function (d: HTMLElement, i: number) {
                    d.hidden = i > last;
                    d.style.display = d.hidden ? 'none' : '';
                    d.classList.toggle('is-active', i === idx);
                });
                if (prevBtn) prevBtn.classList.toggle('is-disabled', !loop && idx <= 0);
                if (nextBtn) nextBtn.classList.toggle('is-disabled', !loop && idx >= last);
                if (progressFill) {
                    if (last <= 0) {
                        progressFill.style.width = '100%';
                    } else {
                        var minPct = Math.max(15, 100 / (last + 1));
                        var ratio = Math.max(0, Math.min(1, idx / last));
                        progressFill.style.width = (minPct + (100 - minPct) * ratio).toFixed(2) + '%';
                    }
                }
            }
            if (prevBtn) prevBtn.addEventListener('click', prev);
            if (nextBtn) nextBtn.addEventListener('click', next);
            // 内部链接、按钮与表单保留自身键盘语义（共享控制器负责）。
            skyBindCarouselKeys(root, { prev: prev, next: next, first: function () { go(0); }, last: function () { go(lastIndex()); }, scope: '[data-slider]' });
            skyBindCarouselScroll(viewport, function () {
                var w = slideWidth();
                if (w > 0) {
                    var nextIdx = clamp(Math.round(viewport.scrollLeft / w));
                    if (nextIdx !== idx) {
                        idx = nextIdx;
                        updateDots();
                        skySyncEmit(root, idx);
                    }
                }
            });
            skyCarouselAutoplay({ delayMs: parseFloat(root.dataset.autoplay || '0') * 1000, root: root, tick: next });
            var previousLast = lastIndex();
            var resizeObserver = new ResizeObserver(function () {
                var end = previousLast > 0 && idx >= previousLast;
                previousLast = lastIndex();
                idx = clamp(end ? previousLast : idx);
                viewport.scrollTo({ left: slideWidth() * idx, behavior: 'instant' });
                updateDots();
            });
            resizeObserver.observe(viewport);
            resizeObserver.observe(slides[0]);
            updateDots();
        });
    }
