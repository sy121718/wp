// 背景图层按需加载：轮播只加载「当前 + 下一张」，视频进入视口后再加载并播放。
// 无 JS 时第一张轮播图已在服务端内联、视频封面可见，不会空白。
function initBgLayers() {
    var roots = document.querySelectorAll<HTMLElement>('[data-bg-layers]');
    if (!roots.length) return;

    var reduced = false;
    try { reduced = window.matchMedia('(prefers-reduced-motion: reduce)').matches; } catch (e) { reduced = false; }

    function isVisible(el: HTMLElement): boolean {
        return getComputedStyle(el).display !== 'none' && el.offsetParent !== null;
    }

    // 编辑器预览等被嵌入的文档里 IntersectionObserver 可能不回调；
    // 首次初始化时用视口矩形兜底，避免视频永远不加载。
    function inViewport(el: HTMLElement): boolean {
        var r = el.getBoundingClientRect();
        var vh = window.innerHeight || document.documentElement.clientHeight || 0;
        return r.bottom > -200 && r.top < vh + 200;
    }

    // 轮播：首张由服务端内联；这里立即补第二张，之后按间隔逐张补，正好赶在淡入前。
    function initSlides(layer: HTMLElement): void {
        if (layer.dataset.bgStarted === '1') return;
        var slides = layer.querySelectorAll<HTMLElement>('.sky-bg-slide');
        if (slides.length <= 1) return;
        layer.dataset.bgStarted = '1';
        var interval = Math.max(1, parseInt(layer.getAttribute('data-bg-interval') || '6', 10)) * 1000;
        var next = 1;
        var timer: ReturnType<typeof setInterval> | null = null;
        function stopTimer(): void {
            if (timer) { clearInterval(timer); timer = null; }
        }
        function cleanup(): void {
            stopTimer();
            document.removeEventListener('visibilitychange', onVisibilityChange);
        }
        function loadNext(): void {
            if (!layer.isConnected) { cleanup(); return; }
            if (document.hidden) return;
            var el = slides[next];
            if (!el) { cleanup(); return; }
            next++;
            var url = el.getAttribute('data-bg');
            if (url) {
                el.style.backgroundImage = 'url("' + url + '")';
                el.removeAttribute('data-bg');
            }
            if (next >= slides.length) cleanup();
        }
        function startTimer(): void {
            if (timer || next >= slides.length || document.hidden || !layer.isConnected) return;
            timer = setInterval(loadNext, interval);
        }
        function onVisibilityChange(): void {
            if (document.hidden) {
                stopTimer();
                return;
            }
            loadNext();
            startTimer();
        }
        document.addEventListener('visibilitychange', onVisibilityChange);
        loadNext();
        startTimer();
    }

    // 视频：可见且允许动效时才挂 src 并播放；离开视口暂停。
    function initVideo(layer: HTMLElement): void {
        if (layer.dataset.bgStarted === '1') return;
        var found = layer.querySelector<HTMLVideoElement>('video[data-bg-video-src]');
        if (!found) return;
        // 闭包里不会再被赋空，显式收窄，避免 start/stop 里反复判空。
        var video: HTMLVideoElement = found;
        var src = video.getAttribute('data-bg-video-src') || '';
        if (!src) return;
        layer.dataset.bgStarted = '1';
        if (reduced) return; // 保留封面，不自动播放
        function start(): void {
            if (!isVisible(layer)) return;
            if (!video.getAttribute('src')) { video.setAttribute('src', src); video.load(); }
            var p = video.play();
            if (p && typeof p.catch === 'function') p.catch(function () { /* 自动播放被拦截时保留封面 */ });
        }
        function stop(): void { if (!video.paused) video.pause(); }
        if (!('IntersectionObserver' in window)) { start(); return; }
        var io = new IntersectionObserver(function (entries) {
            entries.forEach(function (en) { if (en.isIntersecting) start(); else stop(); });
        }, { rootMargin: '200px' });
        io.observe(layer);
        if (inViewport(layer)) start();
    }

    function initRoot(root: HTMLElement): void {
        root.querySelectorAll<HTMLElement>('.sky-bg-slides').forEach(function (layer) {
            if (isVisible(layer)) initSlides(layer);
        });
        root.querySelectorAll<HTMLElement>('.sky-bg-video').forEach(function (layer) {
            if (isVisible(layer)) initVideo(layer);
        });
    }

    roots.forEach(initRoot);

    // 断点变化后原本隐藏的图层会显示：重新扫描一次（去抖）。
    var timer: ReturnType<typeof setTimeout> | null = null;
    function rescan(): void {
        if (timer) clearTimeout(timer);
        timer = setTimeout(function () { timer = null; roots.forEach(initRoot); }, 150);
    }
    try {
        ['(max-width: 1024px)', '(max-width: 767px)'].forEach(function (q) {
            var mq = window.matchMedia(q);
            if (mq.addEventListener) mq.addEventListener('change', rescan);
            else if ((mq as unknown as { addListener?: (cb: () => void) => void }).addListener) {
                (mq as unknown as { addListener: (cb: () => void) => void }).addListener(rescan);
            }
        });
    } catch (e) { /* 老浏览器忽略 */ }
}
