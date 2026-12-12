    // ---------- 图集轮播：箭头 / 自动播放 / 循环 ----------
    // 圆点导航已改构建期锚点（零 JS 可点）；此处仅做箭头与自动播放增强。

    // 服务端 data-carousel 输出的轮播配置形状（见 gallery/jet.go 的 CarouselAttr）。
    type CarouselConfig = {
        autoplay?: boolean;
        interval?: number;
        infinite?: boolean;
        pauseOnHover?: boolean;
        slidesPerView?: { desktop?: number; tablet?: number; mobile?: number };
    };

    function initCarousels() {
        var roots = document.querySelectorAll<HTMLElement>('[data-carousel]');
        if (!roots.length) return;
        roots.forEach(function (root) {
            if (root.dataset.carouselBound === '1') return;
            root.dataset.carouselBound = '1';
            // const 保留判空窄化：下方 go 与滚动回调仍读同一个 track。
            const track = root.querySelector<HTMLElement>('.gallery-track');
            if (!track) return;
            var slides = root.querySelectorAll<HTMLElement>('.gallery-slide');
            if (!slides.length) return;
            // 配置形状以服务端输出为准（见 gallery/jet.go 的 CarouselAttr）。
            var cfg: CarouselConfig = {};
            try { cfg = JSON.parse(root.getAttribute('data-carousel') || '{}') || {}; } catch (e) { cfg = {}; }
            var perView = Math.max(1, parseInt(String(cfg.slidesPerView?.desktop || 1), 10));
            var idx = 0;
            function maxIdx() { return Math.max(0, slides.length - perView); }
            function width() { return slides[0] ? slides[0].offsetWidth * perView : 0; }
            // 用箭头函数：函数声明会丢失外层对 track 的判空窄化。
            const go = (i: number) => {
                idx = Math.max(0, Math.min(i, maxIdx()));
                track.scrollTo({ left: width() * idx, behavior: 'smooth' });
            };
            var prevBtn = root.querySelector('.gallery-prev');
            var nextBtn = root.querySelector('.gallery-next');
            if (prevBtn) prevBtn.addEventListener('click', function () { go(idx - 1); });
            if (nextBtn) nextBtn.addEventListener('click', function () { go(idx + 1); });
            // 滑动同步索引（触摸 / 原生滚动）。
            // 未开始时为 undefined，clearTimeout(undefined) 与 clearTimeout(null) 同样是空操作。
            var st: ReturnType<typeof setTimeout> | undefined;
            track.addEventListener('scroll', function () {
                clearTimeout(st);
                st = setTimeout(function () {
                    var w = width();
                    if (w > 0) idx = Math.round(track.scrollLeft / w);
                }, 80);
            });
            // 循环：滚到末尾回到开头。
            if (cfg.infinite) {
                track.addEventListener('scroll', function () {
                    if (track.scrollLeft >= track.scrollWidth - track.clientWidth - 2) {
                        idx = 0;
                        track.scrollTo({ left: 0, behavior: 'smooth' });
                    }
                });
            }
            // 自动播放（悬停或后台标签页暂停）。
            if (cfg.autoplay) {
                var interval = parseInt(String(cfg.interval || 4000), 10);
                var timer: ReturnType<typeof setInterval> | null = null;
                var hovered = false;
                function play() {
                    if (timer || hovered || document.hidden) return;
                    timer = setInterval(function () {
                        if (!root.isConnected) { stop(); return; }
                        if (idx >= maxIdx()) { go(0); } else { go(idx + 1); }
                    }, interval);
                }
                function stop() { if (timer) { clearInterval(timer); timer = null; } }
                play();
                if (cfg.pauseOnHover) {
                    root.addEventListener('mouseenter', function () { hovered = true; stop(); });
                    root.addEventListener('mouseleave', function () { hovered = false; play(); });
                }
                document.addEventListener('visibilitychange', function () {
                    if (!root.isConnected) { stop(); return; }
                    if (document.hidden) stop(); else play();
                });
            }
        });
    }

