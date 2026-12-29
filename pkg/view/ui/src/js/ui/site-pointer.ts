// 仅含指针效果的文档加载。事件委托兼容画布热更新和局部列表替换。
(() => {
    const root = document.documentElement;
    if (root.dataset.skyPointerBound || !window.KeyframeEffect || !window.Animation || !window.AbortController ||
        !KeyframeEffect.prototype.setKeyframes || !('composite' in KeyframeEffect.prototype)) return;
    root.dataset.skyPointerBound = '1';
    const motion = matchMedia('(prefers-reduced-motion: no-preference)');
    // 混合输入设备仍允许鼠标，纯触控设备不注册高频事件。
    const touchOnly = matchMedia('(any-pointer: coarse) and (not (any-pointer: fine))');
    let listeners: AbortController | undefined;
    let host: HTMLElement | null = null;
    let animation: Animation | undefined;
    let frame = 0;
    let x = 0, y = 0;

    function reset() {
        cancelAnimationFrame(frame);
        frame = 0;
        observer?.disconnect();
        animation?.cancel();
        animation = undefined;
        draw = undefined;
        host = null;
    }
    const observer = 'IntersectionObserver' in window ? new IntersectionObserver(entries => {
        for (const entry of entries) {
            if (entry.target === host && !entry.isIntersecting) reset();
        }
    }) : undefined;

    function start(el: HTMLElement) {
        reset();
        host = el;
        observer?.observe(el);
        const magnet = el.classList.contains('sky-pointer-magnet');
        const both = el.classList.contains('sky-pointer-tilt-light');
        const tilt = both || el.classList.contains('sky-pointer-tilt');
        const light = both || el.classList.contains('sky-pointer-light');
        // 增量合成保留作者的变换、阴影和既有动画。取消后不遗留内联样式。
        const effect = new KeyframeEffect(el, [], { duration: 1, fill: 'both', composite: 'add' });
        animation = new Animation(effect);
        animation.currentTime = 0;
        let u = 0, v = 0;
        // 首帧测量未变换的边界，避免位移改变自己的输入。
        let rect: DOMRect;
        return function draw() {
            frame = 0;
            if (!el.isConnected) return reset();
            rect ??= el.getBoundingClientRect();
            if (!rect.width || !rect.height) return reset();
            const dx = Math.max(-1, Math.min(1, 2 * (x - rect.left) / rect.width - 1));
            const dy = Math.max(-1, Math.min(1, 2 * (y - rect.top) / rect.height - 1));
            u += (dx - u) * .28;
            v += (dy - v) * .28;
            const key: Keyframe = {};
            if (magnet) key.transform = `translate(${u * Math.min(8, rect.width * .06)}px,${v * Math.min(8, rect.height * .06)}px)`;
            if (tilt) key.transform = `perspective(850px) rotateX(${-v * 6}deg) rotateY(${u * 6}deg)`;
            if (light) key.boxShadow = `inset ${-u * 14}px ${-v * 14}px 28px -10px rgb(255 255 255 / .48), inset ${u * 10}px ${v * 10}px 22px -8px rgb(35 99 235 / .15)`;
            effect.setKeyframes([key, key]);
            if (Math.max(Math.abs(dx - u), Math.abs(dy - v)) > .002) frame = requestAnimationFrame(draw);
        };
    }

    let draw: FrameRequestCallback | undefined;
    function move(event: PointerEvent) {
        if (event.pointerType !== 'mouse' || !(event.target instanceof Element)) {
            if (host) reset();
            return;
        }
        if (event.buttons) return;
        const el = event.target.closest('.sky-pointer');
        if (!(el instanceof HTMLElement) || event.target.closest('input,textarea,select,[contenteditable],iframe')) {
            if (host) reset();
            return;
        }
        if (host !== el) draw = start(el);
        x = event.clientX;
        y = event.clientY;
        if (!frame && draw) frame = requestAnimationFrame(draw);
    }

    function stop() {
        listeners?.abort();
        listeners = undefined;
        reset();
    }
    function sync() {
        if (!motion.matches || touchOnly.matches || document.hidden) return stop();
        if (listeners) return;
        listeners = new AbortController();
        const opts = { passive: true, signal: listeners.signal };
        document.addEventListener('pointermove', move, opts);
        document.addEventListener('pointerout', event => {
            if (host && (!(event.relatedTarget instanceof Node) || !host.contains(event.relatedTarget))) reset();
        }, opts);
        document.addEventListener('pointerdown', () => {
            // 点击开始后保持命中位置，直到指针再次移动。
            cancelAnimationFrame(frame);
            frame = 0;
        }, opts);
        document.addEventListener('pointercancel', reset, opts);
        document.addEventListener('wb:node-dispose', event => {
            if (host && event.target instanceof Element && event.target.contains(host)) reset();
        }, opts);
        window.addEventListener('blur', reset, opts);
        window.addEventListener('resize', reset, opts);
        window.addEventListener('scroll', () => { if (host) reset(); }, { ...opts, capture: true });
    }
    motion.addEventListener?.('change', sync);
    touchOnly.addEventListener?.('change', sync);
    document.addEventListener('visibilitychange', sync);
    window.addEventListener('pagehide', stop);
    window.addEventListener('pageshow', sync);
    sync();
})();
