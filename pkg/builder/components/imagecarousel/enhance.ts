    // ---------- 图片轮播：分页 + 10 档切换效果 ----------
    // 不复用 core.slider 的滚动脚本：本组件要按「一次切换几张」的步长翻页，
    // 圆点数、落位与循环都按步长算，共用脚本的「索引 = 屏」模型表达不了。
    // slide 走横向滚动容器（保留原生手势），其余 9 档走绝对叠层 + CSS 过渡。
    function initImageCarousels() {
        var roots = document.querySelectorAll<HTMLElement>('[data-imgcarousel]');
        if (!roots.length) return;
        roots.forEach(function (root: HTMLElement) { initImageCarousel(root); });
    }

    function initImageCarousel(root: HTMLElement) {
        var track = root.querySelector('[data-imgcarousel-track]');
        // slide 档的滚动容器是 .sky-ifc-viewport（CSS 只给它 overflow-x:auto），
        // 根节点只是定位域。落位与滚动同步都必须打在真正的滚动元素上，
        // 否则箭头改的是根节点 scrollLeft —— 视觉上一步不动。取不到时回退到根节点。
        var viewport = (root.querySelector('.sky-ifc-viewport') as HTMLElement | null) || root;
        var slides = [].slice.call(root.querySelectorAll<HTMLElement>('.sky-ifc-slide')) as HTMLElement[];
        var total = slides.length;
        if (!track || total === 0) return;

        var effect = root.dataset.effect || 'slide';
        var step = Math.max(1, parseInt(root.dataset.step || '1', 10) || 1);
        var dots = [].slice.call(root.querySelectorAll<HTMLElement>('.sky-ifc-dot')) as HTMLElement[];
        var dotsBox = root.querySelector('.sky-ifc-dots');
        var prevBtn = root.querySelector('[data-prev]');
        var nextBtn = root.querySelector('[data-next]');
        var reduce = !!(window.matchMedia && window.matchMedia('(prefers-reduced-motion: reduce)').matches);
        var animated = effect === 'iris' || effect === 'blinds';
        var idx = 0;
        var savedTabIndex = new WeakMap<HTMLElement, string | null>();

        // 每屏张数由 CSS 变量给：响应式断点在同一处覆盖，脚本与样式不会算出两个数。
        function perView() {
            var n = parseInt(getComputedStyle(root).getPropertyValue('--sky-ifc-pv'), 10);
            if (!n || n < 1) n = 1;
            return Math.min(n, total);
        }
        function maxIdx() { return Math.max(0, total - perView()); }
        // 页数：起点最多能走到 total-perView，每步推 step 张。
        // perView=3/step=1 → total-2 页；perView=3/step=3 → ceil(total/3) 页。
        function pageCount() { var m = maxIdx(); return m <= 0 ? 1 : Math.ceil(m / step) + 1; }
        function pageStart(page: number) { return Math.min(Math.max(0, page) * step, maxIdx()); }
        function pageIndex() {
            var pages = pageCount();
            return Math.min(pages - 1, idx >= maxIdx() ? pages - 1 : Math.floor(idx / step));
        }

        // 圆点按桌面档预生成，断点切换后页数会变：少了克隆补齐（沿用已有文案的数字），
        // 多了就地隐藏。洞点只是辅助入口，补齐后点上去等价于跳页。
        function ensureDots(pages: number) {
            if (!dotsBox) return;
            while (dots.length > pages) {
                var extra = dots.pop();
                if (extra && extra.parentNode) extra.parentNode.removeChild(extra);
            }
            while (dots.length < pages) {
                var base = dots[dots.length - 1];
                var label = base ? (base.getAttribute('aria-label') || '') : '';
                var idxPage = dots.length;
                var a = document.createElement('a');
                a.className = 'sky-ifc-dot';
                a.setAttribute('href', '#' + slides[Math.min(pageStart(idxPage), total - 1)].id);
                a.setAttribute('data-goto', String(idxPage));
                a.setAttribute('aria-label', label.replace(/[0-9]+/, String(idxPage + 1)));
                bindDot(a, idxPage);
                dotsBox.appendChild(a);
                dots.push(a);
            }
        }

        function bindDot(d: HTMLElement, i: number) {
            d.addEventListener('click', function (e: Event) { e.preventDefault(); go(i, true); resetAutoplay(); });
        }

        function setSlideTabOrder(slide: HTMLElement, hidden: boolean) {
            var controls = [slide].concat([].slice.call(slide.querySelectorAll<HTMLElement>('a,button,input,textarea,select,[contenteditable],[tabindex]')) as HTMLElement[]);
            controls.forEach(function (el: HTMLElement) {
                if (hidden) {
                    if (!savedTabIndex.has(el)) savedTabIndex.set(el, el.getAttribute('tabindex'));
                    el.setAttribute('tabindex', '-1');
                } else if (savedTabIndex.has(el)) {
                    var prior = savedTabIndex.get(el);
                    if (prior === null || prior === undefined) el.removeAttribute('tabindex');
                    else el.setAttribute('tabindex', prior);
                    savedTabIndex.delete(el);
                }
            });
        }

        function render() {
            var pv = perView();
            var visibleUntil = Math.min(total, idx + pv);
            slides.forEach(function (s: HTMLElement, i: number) {
                var inView = i >= idx && i < visibleUntil;
                s.style.setProperty('--rel', String(i - idx));
                // coverflow 用相邻两张做出「左右斜插」的层次，其余效果忽略这两个类。
                s.classList.toggle('is-prev', i === idx - 1);
                s.classList.toggle('is-next', i === visibleUntil);
                if (animated && inView && !s.classList.contains('is-active')) {
                    // 揭示类效果每次进屏都要重播：清掉动画再恢复，强制回流重启时间线。
                    s.style.animation = 'none';
                    void s.offsetWidth;
                    s.style.animation = '';
                }
                s.classList.toggle('is-active', inView);
                s.setAttribute('aria-hidden', inView ? 'false' : 'true');
                setSlideTabOrder(s, !inView);
            });

            var pages = pageCount();
            var current = pageIndex();
            ensureDots(pages);
            dots.forEach(function (d: HTMLElement, i: number) {
                d.hidden = i >= pages;
                d.classList.toggle('is-active', i === current);
            });
            root.dataset.page = String(current);
        }

        function place(smooth: boolean) {
            if (effect !== 'slide') return;
            var w = slides[0].offsetWidth;
            if (w <= 0) return;
            // 画布内立即落位，避免焦点切换打断平滑滚动后，滚动监听把页码同步回旧位置。
            var inCanvas = (window as Window & { __WB_CANVAS__?: boolean }).__WB_CANVAS__;
            var behavior: ScrollBehavior = smooth && !reduce && !inCanvas && document.hasFocus() ? 'smooth' : 'instant';
            viewport.scrollTo({ left: idx * w, behavior: behavior });
        }

        function go(page: number, smooth: boolean) {
            idx = pageStart(page);
            render();
            place(smooth);
        }
        // 方向类效果（cube / flip）按前进 / 后退选不同的 transform-origin 与旋转符号。
        function next() {
            var pages = pageCount();
            var p = pageIndex() + 1;
            if (p >= pages) p = root.dataset.loop ? 0 : pages - 1;
            root.dataset.dir = 'next';
            go(p, true);
        }
        function prev() {
            var p = pageIndex() - 1;
            if (p < 0) p = root.dataset.loop ? pageCount() - 1 : 0;
            root.dataset.dir = 'prev';
            go(p, true);
        }

        if (prevBtn) prevBtn.addEventListener('click', function (e: Event) { e.preventDefault(); prev(); resetAutoplay(); });
        if (nextBtn) nextBtn.addEventListener('click', function (e: Event) { e.preventDefault(); next(); resetAutoplay(); });
        dots.forEach(function (d: HTMLElement, i: number) { bindDot(d, i); });

        // 键盘等价入口：容器 tabindex=0，焦点不在内部交互元素时左右键翻页。
        root.addEventListener('keydown', function (e: KeyboardEvent) {
            var t = e.target as Element | null;
            if (t && t.closest && t.closest('a,button,input,textarea,select,[contenteditable]')) return;
            if (e.key === 'ArrowLeft') { prev(); e.preventDefault(); }
            else if (e.key === 'ArrowRight') { next(); e.preventDefault(); }
            else if (e.key === 'Home') { go(0, true); e.preventDefault(); }
            else if (e.key === 'End') { go(pageCount() - 1, true); e.preventDefault(); }
        });

        // 手势/原生滚动后同步页序号：监听真正的滚动容器（.sky-ifc-viewport）。
        var scrollTimer: ReturnType<typeof setTimeout> | undefined;
        viewport.addEventListener('scroll', function () {
            if (effect !== 'slide') return;
            clearTimeout(scrollTimer);
            scrollTimer = setTimeout(function () {
                var w = slides[0].offsetWidth;
                if (w <= 0) return;
                var position = Math.min(Math.max(0, Math.round(viewport.scrollLeft / w)), maxIdx());
                if (position !== idx) {
                    idx = position;
                    render();
                }
            }, 80);
        });

        // 断点切换会改变每屏张数：重算页数与落位，多余的位移就地收回。
        var resizeTimer: ReturnType<typeof setTimeout> | undefined;
        window.addEventListener('resize', function () {
            clearTimeout(resizeTimer);
            resizeTimer = setTimeout(function () {
                idx = Math.min(idx, maxIdx());
                render();
                place(false);
            }, 150);
        });

        // 自动播放（悬停、聚焦或后台标签页暂停）。
        var autoplay = parseFloat(root.dataset.autoplay || '0');
        var timer: ReturnType<typeof setInterval> | null = null;
        var hovered = false;
        var focused = root.contains(document.activeElement);
        function syncPaused() { root.classList.toggle('is-paused', hovered || focused || document.hidden); }
        function play() {
            syncPaused();
            if (!(autoplay > 0) || timer || hovered || focused || reduce || document.hidden) return;
            timer = setInterval(function () {
                if (!root.isConnected) { stop(); return; }
                next();
            }, autoplay * 1000);
        }
        function stop() { syncPaused(); if (timer) { clearInterval(timer); timer = null; } }
        function resetAutoplay() {
            if (!(autoplay > 0)) return;
            stop();
            dots.forEach(function (d: HTMLElement) {
                if (d.classList.contains('is-active')) {
                    d.classList.remove('is-active');
                    void d.offsetWidth;
                    d.classList.add('is-active');
                }
            });
            play();
        }
        if (autoplay > 0) {
            play();
            root.addEventListener('mouseenter', function () { hovered = true; stop(); });
            root.addEventListener('mouseleave', function () { hovered = false; play(); });
            root.addEventListener('focusin', function () { focused = true; stop(); });
            root.addEventListener('focusout', function (e: FocusEvent) {
                var nextTarget = e.relatedTarget as Node | null;
                if (nextTarget && root.contains(nextTarget)) return;
                focused = false;
                play();
            });
            document.addEventListener('visibilitychange', function () {
                if (!root.isConnected) { stop(); return; }
                if (document.hidden) stop(); else play();
            });
        }

        render();
        place(false);
        // data-ready 之前 CSS 关掉过渡与动画：初始落位不该被当成一次切换播出。
        requestAnimationFrame(function () { root.dataset.ready = '1'; });
    }
