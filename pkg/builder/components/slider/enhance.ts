    // ---------- 轮播：箭头 / 圆点 / 自动播放 / 循环 ----------
    function initSliders() {
        var roots = document.querySelectorAll<HTMLElement>('[data-slider]');
        roots.forEach(function (root) {
            function own(selector: string): HTMLElement[] {
                return Array.from(root.querySelectorAll<HTMLElement>(selector)).filter(function (el) { return el.closest('[data-slider]') === root; });
            }
            var track = own('[data-track]')[0];
            var slides = own('.sky-slide');
            if (!track || !slides.length) return;
            // 滚动域与箭头定位域分离；共享使用者均由模板提供 viewport。
            var viewport = own('[data-viewport]')[0] || root;
            var idx = 0;
            var total = slides.length;
            var loop = !!root.dataset.loop;
            var reducedMotion = window.matchMedia('(prefers-reduced-motion: reduce)');
            function slideWidth() { return slides[0] ? slides[0].getBoundingClientRect().width : 0; }
            function lastIndex() {
                var w = slideWidth();
                var perView = w > 0 ? Math.max(1, Math.round(viewport.clientWidth / w)) : 1;
                return Math.max(0, total - perView);
            }
            function clamp(i: number) { return Math.max(0, Math.min(i, lastIndex())); }
            function go(i: number) {
                idx = clamp(i);
                viewport.scrollTo({ left: slideWidth() * idx, behavior: reducedMotion.matches ? 'instant' : 'smooth' });
                updateDots();
            }
            // loop 只在用户/自动播放越过首尾时回绕；原生滚动到末页保持末页。
            function next() { go(loop && idx >= lastIndex() ? 0 : idx + 1); }
            function prev() { go(loop && idx <= 0 ? lastIndex() : idx - 1); }
            var dots = own('.sky-slider-dot');
            var progressBar = own('[data-progress]')[0];
            var progressFill = own('[data-progress-fill]')[0];
            var prevBtn = own('[data-prev]')[0];
            var nextBtn = own('[data-next]')[0];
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
            // 内部链接、按钮与表单保留自身键盘语义。
            root.addEventListener('keydown', function(e: KeyboardEvent){
                var t = e.target as Element | null;
                if (t && (t.closest('[data-slider]') !== root || t.closest('a,button,input,textarea,select,[contenteditable]'))) return;
                if (e.key === 'ArrowLeft') { prev(); e.preventDefault(); }
                else if (e.key === 'ArrowRight') { next(); e.preventDefault(); }
                else if (e.key === 'Home') { go(0); e.preventDefault(); }
                else if (e.key === 'End') { go(lastIndex()); e.preventDefault(); }
            });
            var scrollTimer: ReturnType<typeof setTimeout> | undefined;
            viewport.addEventListener('scroll', function () {
                clearTimeout(scrollTimer);
                scrollTimer = setTimeout(function () {
                    var w = slideWidth();
                    if (w > 0) { idx = clamp(Math.round(viewport.scrollLeft / w)); updateDots(); }
                }, 80);
            });
            var autoplay = parseFloat(root.dataset.autoplay || '0');
            var timer: ReturnType<typeof setInterval> | null = null;
            var hovered = false;
            var focused = root.contains(document.activeElement);
            function stop() {
                if (timer !== null) { clearInterval(timer); timer = null; }
            }
            function play() {
                if (autoplay > 0 && timer === null && !hovered && !focused && !reducedMotion.matches && !document.hidden) {
                    timer = setInterval(function () {
                        if (!root.isConnected) { stop(); return; }
                        next();
                    }, autoplay * 1000);
                }
            }
            root.addEventListener('mouseenter', function () { hovered = true; stop(); });
            root.addEventListener('mouseleave', function () { hovered = false; play(); });
            root.addEventListener('focusin', function () { focused = true; stop(); });
            root.addEventListener('focusout', function (e: FocusEvent) {
                focused = e.relatedTarget instanceof Node && root.contains(e.relatedTarget);
                if (!focused) play();
            });
            reducedMotion.addEventListener('change', function () { stop(); play(); });
            document.addEventListener('visibilitychange', function () {
                if (!root.isConnected) { stop(); return; }
                if (document.hidden) stop(); else play();
            });
            var previousLast = lastIndex();
            var resizeObserver = new ResizeObserver(function () {
                var end = idx >= previousLast;
                previousLast = lastIndex();
                idx = clamp(end ? previousLast : idx);
                viewport.scrollTo({ left: slideWidth() * idx, behavior: 'instant' });
                updateDots();
            });
            resizeObserver.observe(viewport);
            resizeObserver.observe(slides[0]);
            play();
            updateDots();
        });
    }
