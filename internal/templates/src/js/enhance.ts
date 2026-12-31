/* 构建期按页面标记选择增强，启动入口与选中的函数一起内联到独立作用域。
 *
 * 支持两种条目：
 *   · fn              —— DOMContentLoaded 立即执行（导航、弹窗、表单、购物车等）；
 *   · [fn, selector]  —— 视口延迟初始化：首屏附近（±250px）立即执行，全部在视口外时
 *                        挂 IntersectionObserver，滚动接近时再初始化，降低首屏主线程阻塞。
 */
type SiteEnhanceEntry = (() => void) | [() => void, string];

function skySyncStickyScrollPadding(): void {
    if (typeof document === 'undefined' || typeof window === 'undefined') return;
    const root = document.documentElement;
    if (!root) return;
    const vh = window.innerHeight || 900;
    let maxBottom = 0;
    const nodes = document.querySelectorAll<HTMLElement>('[data-sky-header], header, nav, .sky-section, .sky-c-site-header');
    for (let i = 0; i < nodes.length; i++) {
        const el = nodes[i];
        const cs = getComputedStyle(el);
        if (cs.display === 'none' || cs.visibility === 'hidden') continue;
        if (cs.position !== 'sticky' && cs.position !== 'fixed') continue;
        const rect = el.getBoundingClientRect();
        if (rect.height <= 0 || rect.height > vh * 0.45) continue;
        if (rect.top <= 48 && rect.bottom > maxBottom) {
            maxBottom = rect.bottom;
        }
    }
    if (maxBottom > 0) {
        const pad = Math.ceil(maxBottom + 12) + 'px';
        root.style.scrollPaddingTop = pad;
        root.style.setProperty('--sky-sticky-offset', pad);
    } else {
        root.style.removeProperty('scroll-padding-top');
        root.style.removeProperty('--sky-sticky-offset');
    }
}

function runSiteEnhancements(entries: SiteEnhanceEntry[]): void {
    function invoke(fn: () => void): void {
        try {
            fn();
        } catch (_) {
            // 单个增强失败不影响同页其余交互。
        }
    }

    function nearViewport(nodes: NodeListOf<Element>, margin: number): boolean {
        const vh = (typeof window !== 'undefined' && window.innerHeight) || 900;
        for (let i = 0; i < nodes.length; i++) {
            const rect = nodes[i].getBoundingClientRect();
            if (rect.top < vh + margin && rect.bottom > -margin) {
                return true;
            }
        }
        return false;
    }

    function runAllImmediate(): void {
        skySyncStickyScrollPadding();
        for (const entry of entries) {
            invoke(typeof entry === 'function' ? entry : entry[0]);
        }
    }

    function run(): void {
        skySyncStickyScrollPadding();
        if (typeof window !== 'undefined' && document.documentElement && document.documentElement.dataset && document.documentElement.dataset.skyStickyPadBound !== '1') {
            document.documentElement.dataset.skyStickyPadBound = '1';
            let padRaf = 0;
            const schedulePad = function () {
                if (padRaf) return;
                padRaf = window.requestAnimationFrame(function () {
                    padRaf = 0;
                    skySyncStickyScrollPadding();
                });
            };
            window.addEventListener('resize', schedulePad, { passive: true });
            document.addEventListener('click', function (e: MouseEvent) {
                const t = e.target instanceof Element ? e.target.closest('a[href^="#"]') : null;
                if (t) skySyncStickyScrollPadding();
            }, { capture: true });
        }
        const IO = typeof window !== 'undefined' ? window.IntersectionObserver : undefined;
        const margin = 250;
        for (const entry of entries) {
            if (typeof entry === 'function') {
                invoke(entry);
                continue;
            }
            const fn = entry[0];
            const selector = entry[1];
            if (!IO || !selector) {
                invoke(fn);
                continue;
            }
            const nodes = document.querySelectorAll(selector);
            if (nodes.length === 0 || nearViewport(nodes, margin)) {
                invoke(fn);
                continue;
            }
            let done = false;
            const obs = new IO(function (records) {
                if (done) return;
                for (let i = 0; i < records.length; i++) {
                    if (records[i].isIntersecting) {
                        done = true;
                        obs.disconnect();
                        invoke(fn);
                        return;
                    }
                }
            }, { rootMargin: margin + 'px 0px' });
            for (let i = 0; i < nodes.length; i++) {
                obs.observe(nodes[i]);
            }
        }
    }

    if (document.readyState === 'loading') document.addEventListener('DOMContentLoaded', run, { once: true });
    else run();
    // 常规局部交换在微任务内合并重扫。需要在后续控件初始化前完成的替换可请求同步执行。
    if (typeof window !== 'undefined') {
        (window as unknown as { skySyncStickyScrollPadding?: () => void }).skySyncStickyScrollPadding = skySyncStickyScrollPadding;
        if (document.documentElement && document.documentElement.dataset && document.documentElement.dataset.skyEnhanceSwapBound !== '1') {
            document.documentElement.dataset.skyEnhanceSwapBound = '1';
            let swapScheduled = false;
            const scheduleReinit = function (event: Event) {
                if ((event as CustomEvent<{ immediate?: boolean }>).detail?.immediate === true) {
                    swapScheduled = false;
                    runAllImmediate();
                    return;
                }
                if (swapScheduled) return;
                swapScheduled = true;
                Promise.resolve().then(function () {
                    if (!swapScheduled) return;
                    swapScheduled = false;
                    runAllImmediate();
                });
            };
            document.addEventListener('wb:content-ready', scheduleReinit);
        }
    }
}

/** 探测浏览器是否支持 Top-Layer 的 overlay + 离散 display 退场过渡（规避 Firefox/Safari 直关）。 */
let _skyTopLayerExitSupported: boolean | undefined;
function skySupportsTopLayerExit(): boolean {
    if (_skyTopLayerExitSupported !== undefined) return _skyTopLayerExitSupported;
    if (typeof window === 'undefined' || !window.CSS?.supports?.('overlay', 'auto') ||
        !window.CSS?.supports?.('transition-behavior', 'allow-discrete') || !document.body) {
        _skyTopLayerExitSupported = false;
        return false;
    }
    const probe = document.createElement('div');
    probe.style.cssText = 'transition: display 1s allow-discrete !important; display: block;';
    document.body.appendChild(probe);
    getComputedStyle(probe).display;
    probe.style.display = 'none';
    _skyTopLayerExitSupported = getComputedStyle(probe).display === 'block';
    probe.remove();
    return _skyTopLayerExitSupported;
}

/** 共享对话框优雅退场：支持跨浏览器（Safari/Firefox）播放退场过渡后再 close()。 */
function skyCloseDialog(el: HTMLDialogElement): void {
    if (!el.open) return;
    const reduced = typeof window !== 'undefined' && typeof window.matchMedia === 'function' &&
        window.matchMedia('(prefers-reduced-motion: reduce)').matches;
    if (reduced || skySupportsTopLayerExit() || typeof el.getAnimations !== 'function') {
        el.removeAttribute('data-closing');
        el.close();
        return;
    }
    if (el.hasAttribute('data-closing')) return;
    el.setAttribute('data-closing', '');
    const anims = el.getAnimations({ subtree: true });
    if (anims.length === 0) {
        el.removeAttribute('data-closing');
        el.close();
        return;
    }
    Promise.race([
        Promise.allSettled(anims.map(function (a) { return a.finished; })),
        new Promise(function (resolve) { window.setTimeout(resolve, 450); }),
    ]).then(function () {
        if (!el.hasAttribute('data-closing')) return;
        el.removeAttribute('data-closing');
        if (el.open) el.close();
    });
}

// 关闭的 dialog 本身没有布局盒，必须检查其宿主。隐藏祖先中的 showModal()
// 仍会令整个页面不可交互，却不会显示可供用户关闭的弹窗。
function skyCanShowDialog(el: HTMLDialogElement): boolean {
    if (!el.isConnected || el.closest('[hidden],[inert]')) return false;
    for (let parent = el.parentElement; parent; parent = parent.parentElement) {
        const css = getComputedStyle(parent);
        if (css.display === 'none' || css.visibility !== 'visible' || css.contentVisibility === 'hidden') return false;
    }
    return true;
}

/** 共享对话框打开器：记住真实触发元素并标记 data-state="open"。 */
function skyOpenDialog(el: HTMLDialogElement, opener?: Element | null): void {
    el.removeAttribute('data-closing');
    if (el.open || !skyCanShowDialog(el)) return;
    const prev = opener instanceof HTMLElement ? opener
        : (document.activeElement instanceof HTMLElement && document.activeElement !== document.body ? document.activeElement : null);
    (el as HTMLDialogElement & { __skyOpener?: HTMLElement | null }).__skyOpener = prev;
    el.setAttribute('data-state', 'open');
    if (typeof el.showModal === 'function') {
        el.showModal();
    } else {
        el.setAttribute('open', '');
    }
    // 断点切换和外层面板收起均可能移除布局盒，必须一并释放浏览器模态。
    const closeHidden = () => {
        if (el.open && (!skyCanShowDialog(el) || !el.getClientRects().length)) el.close();
    };
    const observer = typeof ResizeObserver === 'function' ? new ResizeObserver(closeHidden) : null;
    observer?.observe(el);
    window.addEventListener('resize', closeHidden);
    el.addEventListener('close', () => {
        observer?.disconnect();
        window.removeEventListener('resize', closeHidden);
    }, { once: true });
    closeHidden();
}

/** 共享对话框基础绑定：点击遮罩/关闭按钮关窗，close 时同步 data-state 并归还焦点给 opener。 */
function skyInitThemeToggle(): void {
    if (typeof document === 'undefined' || typeof window === 'undefined') return;
    const root = document.documentElement;
    if (!root || root.dataset.skyThemeToggleBound === '1') return;
    root.dataset.skyThemeToggleBound = '1';
    const key = 'theme';
    const current = (): string => root.getAttribute('data-theme') === 'dark' ? 'dark' : 'light';
    const sync = (): void => {
        const theme = current();
        document.querySelectorAll<HTMLElement>('[data-sky-theme-toggle]').forEach((btn) => {
            btn.setAttribute('aria-pressed', theme === 'dark' ? 'true' : 'false');
        });
    };
    const apply = (theme: string): void => {
        root.setAttribute('data-theme', theme);
        try { window.localStorage.setItem(key, theme); } catch (_) { /* 隐私模式 */ }
        sync();
    };
    document.addEventListener('click', (e: Event) => {
        const target = e.target instanceof Element ? e.target.closest<HTMLElement>('[data-sky-theme-toggle]') : null;
        if (!target) return;
        e.preventDefault();
        apply(current() === 'dark' ? 'light' : 'dark');
    });
    sync();
}
// 页面只绑定一次打开入口。弹窗和底部抽屉共享触发器查找、遮罩、焦点与退场逻辑。
function skyBindDialogOpeners(): void {
    if (document.documentElement.dataset.skyDialogOpenBound) return;
    document.documentElement.dataset.skyDialogOpenBound = '1';
    document.addEventListener('click', event => {
        if (event.defaultPrevented || !(event.target instanceof Element)) return;
        const opener = event.target.closest('[data-dialog-open],[data-sheet-open],[data-modal-open]');
        if (!opener) return;
        const local = opener.getAttribute('data-dialog-open') ?? opener.getAttribute('data-sheet-open');
        const id = local?.replace(/^#/, '') ?? opener.getAttribute('data-modal-open');
        if (!id) return;
        let target: Element | null = document.getElementById(id);
        if (!(target instanceof HTMLDialogElement)) {
            target = document.getElementById('sky-dlg-' + id);
        }
        if (!(target instanceof HTMLDialogElement) && local == null) {
            target = Array.from(document.querySelectorAll('dialog[data-modal-id]'))
                .find(el => el.getAttribute('data-modal-id') === id) ?? null;
        }
        if (!(target instanceof HTMLDialogElement) && /^[A-Za-z0-9_-]+$/.test(id)) {
            target = document.querySelector('.sky-c-' + id + ' > dialog[data-dialog], .sky-c-' + id + ' > dialog[data-bottom-sheet]');
        }
        if (!(target instanceof HTMLDialogElement) || !target.matches('[data-dialog],[data-bottom-sheet]')) return;
        event.preventDefault();
        skyOpenDialog(target, opener);
    });
}

function skyBindDialog(el: HTMLDialogElement, opts: { closeSelector: string; fallbackTriggerSelector?: string }): void {
    skyBindDialogOpeners();
    el.setAttribute('data-state', el.open ? 'open' : 'closed');
    el.addEventListener('click', function (e: MouseEvent) {
        const target = e.target;
        if (!(target instanceof Element) || target.closest('dialog') !== el) return;
        if (target === el || target.closest(opts.closeSelector)) {
            skyCloseDialog(el);
        }
    });
    el.addEventListener('cancel', function (e: Event) {
        e.preventDefault();
        skyCloseDialog(el);
    });
    el.addEventListener('close', function () {
        // close 事件可能在同一轮动作已重新打开弹窗后才送达。
        if (el.open) return;
        el.removeAttribute('data-closing');
        el.setAttribute('data-state', 'closed');
        const holder = el as HTMLDialogElement & { __skyOpener?: HTMLElement | null };
        const opener = holder.__skyOpener;
        holder.__skyOpener = null;
        if (opener && opener.isConnected && opener.focus) {
            opener.focus();
            return;
        }
        if (opts.fallbackTriggerSelector && el.parentElement) {
            const fallback = el.parentElement.querySelector<HTMLElement>(opts.fallbackTriggerSelector);
            if (fallback && fallback.focus) fallback.focus();
        }
    });
}

/* ---------- 共享轮播 / 灯箱控制器 ----------
 *
 * 站点增强源与各组件内联增强拼进同一作用域：DOM 契约因组件而异的部分留在
 * 组件 enhance.ts，方向键 / 指针滑动 / 自动播放 / 减少动效 / 后台标签页暂停
 * 与原生 <dialog> 灯箱这些交互语义统一放在这里，不再每个组件各写一份。
 */

type SkyCarouselKeyHandlers = {
    prev(): void;
    next(): void;
    first?(): void;
    last?(): void;
    /** 同名组件可嵌套时传根选择器：只由离事件目标最近的根响应。 */
    scope?: string;
};

/** 方向键 / Home / End：忽略内部交互元素；嵌套同名组件只由最近的根响应。 */
function skyBindCarouselKeys(root: HTMLElement, handlers: SkyCarouselKeyHandlers): void {
    root.addEventListener('keydown', function (e: KeyboardEvent) {
        var target = e.target as Element | null;
        if (target && target.closest && target.closest('a,button,input,textarea,select,[contenteditable]')) return;
        if (handlers.scope) {
            var owner = target && target.closest ? target.closest(handlers.scope) : null;
            if (owner !== root) return;
        }
        if (e.key === 'ArrowLeft') { handlers.prev(); e.preventDefault(); }
        else if (e.key === 'ArrowRight') { handlers.next(); e.preventDefault(); }
        else if (e.key === 'Home' && handlers.first) { handlers.first(); e.preventDefault(); }
        else if (e.key === 'End' && handlers.last) { handlers.last(); e.preventDefault(); }
    });
}

type SkyCarouselSwipeHandlers = { prev(): void; next(): void; threshold?: number };

/** 指针横滑：滚动档靠原生滚动，叠层/3D 等非滚动档借它补上触摸滑动。 */
function skyBindCarouselSwipe(el: HTMLElement, handlers: SkyCarouselSwipeHandlers): void {
    var threshold = handlers.threshold || 40;
    var startX = 0, startY = 0, pointerId: number | null = null;
    el.addEventListener('pointerdown', function (e: PointerEvent) {
        if (e.pointerType === 'mouse' && e.button !== 0) return;
        var target = e.target as Element | null;
        if (target && target.closest && target.closest('a,button,input,textarea,select,[contenteditable]')) return;
        pointerId = e.pointerId;
        startX = e.clientX;
        startY = e.clientY;
    });
    el.addEventListener('pointerup', function (e: PointerEvent) {
        if (pointerId === null || e.pointerId !== pointerId) return;
        pointerId = null;
        var dx = e.clientX - startX;
        var dy = e.clientY - startY;
        if (Math.abs(dx) < threshold || Math.abs(dx) <= Math.abs(dy)) return;
        if (dx < 0) handlers.next(); else handlers.prev();
    });
    el.addEventListener('pointercancel', function () { pointerId = null; });
}

function skyReducedMotion(): MediaQueryList | null {
    return typeof window !== 'undefined' && typeof window.matchMedia === 'function'
        ? window.matchMedia('(prefers-reduced-motion: reduce)')
        : null;
}

/** 是否支持精细指针且允许悬停动效（未开启减少动效）。 */
function skyCanHoverFine(): boolean {
    try {
        return typeof window !== 'undefined' && typeof window.matchMedia === 'function'
            && window.matchMedia('(hover: hover) and (pointer: fine)').matches
            && !(skyReducedMotion()?.matches);
    } catch {
        return false;
    }
}

type SkyPointerTrackHandlers = {
    onEnter?(): void;
    onMove(nx: number, ny: number, clientX: number, clientY: number): void;
    onLeave?(): void;
};

/** 归一化指针追踪（精细指针 + 减动效守卫 + rAF 合帧 + 离场清理）。 */
function skyBindPointerTrack(el: HTMLElement, handlers: SkyPointerTrackHandlers): void {
    if (!skyCanHoverFine()) return;
    var raf = 0;
    var nx = 0.5, ny = 0.5, cx = 0, cy = 0;
    function flush(): void {
        raf = 0;
        handlers.onMove(nx, ny, cx, cy);
    }
    el.addEventListener('pointerenter', function () {
        if (handlers.onEnter) handlers.onEnter();
    });
    el.addEventListener('pointermove', function (ev: PointerEvent) {
        var rect = el.getBoundingClientRect();
        if (rect.width <= 0 || rect.height <= 0) return;
        cx = ev.clientX;
        cy = ev.clientY;
        nx = Math.max(0, Math.min(1, (cx - rect.left) / rect.width));
        ny = Math.max(0, Math.min(1, (cy - rect.top) / rect.height));
        if (!raf) raf = window.requestAnimationFrame(flush);
    }, { passive: true });
    el.addEventListener('pointerleave', function () {
        if (raf) {
            window.cancelAnimationFrame(raf);
            raf = 0;
        }
        if (handlers.onLeave) handlers.onLeave();
    });
}

// 循环动画随各自节点进出视口而启停。没有观察器时沿用可见状态。
function skyTrackViewport(el: HTMLElement, update: (visible: boolean) => void, threshold = 0.2): void {
    if (typeof IntersectionObserver === 'undefined') {
        update(true);
        return;
    }
    const observer = new IntersectionObserver(entries => {
        for (const entry of entries) update(entry.isIntersecting);
    }, { threshold });
    observer.observe(el);
}

// 展开前先绘制初态，用户提前操作时取消尚未开始的观察。
function skyUnfoldOnEnter(root: HTMLElement, reveal: () => void): () => void {
    if (skyReducedMotion()?.matches || typeof IntersectionObserver === 'undefined') {
        reveal();
        return () => {};
    }
    let done = false;
    let cancel: (() => void) | undefined;
    const unfold = () => {
        if (done) return;
        done = true;
        cancel?.();
        reveal();
    };
    requestAnimationFrame(() => {
        if (!done) cancel = skyOnEnterViewport(root, () => requestAnimationFrame(unfold));
    });
    return unfold;
}

/** 一次性入视口触发：减动效或不支持 IntersectionObserver 时立即执行终态回调。返回取消监听函数。 */
function skyOnEnterViewport(el: HTMLElement, onEnter: () => void, threshold?: number): () => void {
    var mq = skyReducedMotion();
    if ((mq && mq.matches) || typeof IntersectionObserver === 'undefined') {
        onEnter();
        return function () {};
    }
    var done = false;
    var io = new IntersectionObserver(function (entries) {
        if (done) return;
        if (entries.some(function (entry) { return entry.isIntersecting; })) {
            done = true;
            io.disconnect();
            onEnter();
        }
    }, { threshold: threshold === undefined ? 0.22 : threshold });
    io.observe(el);
    return function () {
        done = true;
        io.disconnect();
    };
}

function skyScrollBehavior(smooth: boolean, mq: MediaQueryList | null): ScrollBehavior {
    return smooth && !(mq && mq.matches) ? 'smooth' : 'instant';
}

/** 原生横向滚动（触摸滑动）停稳后回报一次，用来同步页码。 */
function skyBindCarouselScroll(viewport: HTMLElement, onSettled: () => void, delay?: number): void {
    var timer: ReturnType<typeof setTimeout> | undefined;
    viewport.addEventListener('scroll', function () {
        clearTimeout(timer);
        timer = setTimeout(onSettled, delay || 80);
    });
}

type SkyCarouselAutoplayOptions = {
    delayMs: number;
    root: HTMLElement;
    tick(): void;
    canPlay?(): boolean;
    pauseOnHover?: boolean;
    onPausedChange?(paused: boolean): void;
};

type SkyCarouselAutoplay = { play(): void; stop(): void; restart(): void };

/** 自动播放：悬停 / 聚焦 / 后台标签页 / 减少动效统一停表，条件解除后续播。 */
function skyCarouselAutoplay(opts: SkyCarouselAutoplayOptions): SkyCarouselAutoplay {
    var root = opts.root;
    const mq = skyReducedMotion();
    var timer: ReturnType<typeof setInterval> | null = null;
    var hovered = false;
    var focused = root.contains(document.activeElement);
    var enabled = opts.delayMs > 0;
    var pauseOnHover = opts.pauseOnHover !== false;
    function paused(): boolean {
        return hovered || focused || document.hidden || !!(mq && mq.matches) || !!(opts.canPlay && !opts.canPlay());
    }
    function notify(): void {
        if (opts.onPausedChange) opts.onPausedChange(paused());
    }
    function stop(): void {
        if (timer !== null) { clearInterval(timer); timer = null; }
        notify();
    }
    function play(): void {
        notify();
        if (!enabled || timer !== null || paused()) return;
        timer = setInterval(function () {
            if (!root.isConnected) { stop(); return; }
            if (paused()) { stop(); return; }
            opts.tick();
        }, opts.delayMs);
    }
    function restart(): void {
        if (!enabled) return;
        stop();
        play();
    }
    if (enabled) {
        if (pauseOnHover) {
            root.addEventListener('mouseenter', function () { hovered = true; stop(); });
            root.addEventListener('mouseleave', function () { hovered = false; play(); });
        }
        root.addEventListener('focusin', function () { focused = true; stop(); });
        root.addEventListener('focusout', function (e: FocusEvent) {
            var next = e.relatedTarget as Node | null;
            focused = !!(next && root.contains(next));
            if (!focused) play();
        });
        var onVisibilityChange = function () {
            if (!root.isConnected) {
                stop();
                document.removeEventListener('visibilitychange', onVisibilityChange);
                if (mq && typeof mq.removeEventListener === 'function') {
                    mq.removeEventListener('change', onMotionChange);
                }
                return;
            }
            if (document.hidden) stop(); else play();
        };
        var onMotionChange = function () {
            if (!root.isConnected) {
                stop();
                document.removeEventListener('visibilitychange', onVisibilityChange);
                if (mq && typeof mq.removeEventListener === 'function') {
                    mq.removeEventListener('change', onMotionChange);
                }
                return;
            }
            if (mq && mq.matches) stop(); else play();
        };
        document.addEventListener('visibilitychange', onVisibilityChange);
        if (mq && typeof mq.addEventListener === 'function') {
            mq.addEventListener('change', onMotionChange);
        }
        play();
    }
    return { play: play, stop: stop, restart: restart };
}

/** 共享滚动锁：计数放 documentElement.dataset.skyScrollLock，叠加的浮层只恢复一次。 */
function skyLockScroll(): void {
    var rootEl = document.documentElement;
    var count = parseInt(rootEl.dataset.skyScrollLock || '0', 10) || 0;
    if (count === 0) rootEl.dataset.skyPrevOverflow = document.body.style.overflow;
    rootEl.dataset.skyScrollLock = String(count + 1);
    document.body.style.overflow = 'hidden';
}

function skyUnlockScroll(): void {
    var rootEl = document.documentElement;
    var next = Math.max(0, (parseInt(rootEl.dataset.skyScrollLock || '0', 10) || 0) - 1);
    if (next === 0) {
        document.body.style.overflow = rootEl.dataset.skyPrevOverflow || '';
        delete rootEl.dataset.skyScrollLock;
        delete rootEl.dataset.skyPrevOverflow;
    } else {
        rootEl.dataset.skyScrollLock = String(next);
    }
}

type SkyLightboxOptions = {
    closeSelector?: string;
    lockScroll?: boolean;
    onClose?(): void;
};

type SkyLightbox = {
    dialog: HTMLDialogElement;
    open(opener?: Element | null): void;
    close(): void;
};

/** 共享灯箱控制器：原生 <dialog> + showModal()，Esc / 关闭 / 遮罩 / 焦点归还 / 滚动锁统一。 */
function skyLightboxDialog(dialog: HTMLDialogElement, opts?: SkyLightboxOptions): SkyLightbox {
    var options = opts || {};
    var closeSelector = options.closeSelector || '[data-lightbox-close]';
    var lockScroll = options.lockScroll !== false;
    var active = dialog.open;
    var locked = false;
    var ctl: SkyLightbox;

    dialog.setAttribute('data-lightbox-dialog', '');
    dialog.setAttribute('role', 'dialog');
    dialog.setAttribute('aria-modal', 'true');

    function finish(): void {
        var holder = dialog as HTMLDialogElement & { __skyOpener?: HTMLElement | null };
        if (!active) {
            if (dialog.open) dialog.close();
            return;
        }
        if (dialog.open) dialog.close();
        active = false;
        if (locked) {
            locked = false;
            if (lockScroll) skyUnlockScroll();
        }
        var opener = holder.__skyOpener;
        holder.__skyOpener = null;
        if (opener && opener.isConnected && opener.focus) opener.focus();
        if (options.onClose) options.onClose();
    }

    ctl = {
        dialog: dialog,
        open: function (opener?: Element | null) {
            if (!dialog.isConnected) document.body.appendChild(dialog);
            if (!skyCanShowDialog(dialog)) return;
            if (active && dialog.open) {
                // 已打开时再次调用（例如 hash 同步与点击处理先后各跑一次）也要把焦点
                // 拉回关闭按钮：fragment 导航可能把焦点吸到 dialog 自身。
                var existing = dialog.querySelector<HTMLElement>(closeSelector);
                if (existing) existing.focus();
                return;
            }
            active = true;
            if (lockScroll && !locked) {
                locked = true;
                skyLockScroll();
            }
            skyOpenDialog(dialog, opener || document.activeElement);
            var focusTarget = dialog.querySelector<HTMLElement>(closeSelector) || dialog;
            focusTarget.focus();
        },
        close: function () {
            finish();
        },
    };

    // 原生模态对话框在部分浏览器里 Tab 走到最后一个可聚焦元素后会离开文档；
    // 显式首尾回绕，保证焦点循环只留在灯箱内。
    dialog.addEventListener('keydown', function (e: KeyboardEvent) {
        if (e.key !== 'Tab') return;
        var items = Array.from(dialog.querySelectorAll<HTMLElement>(
            'a[href],button:not([disabled]),input:not([disabled]),select:not([disabled]),textarea:not([disabled]),[tabindex]:not([tabindex="-1"])'
        ));
        if (!items.length) return;
        var first = items[0], last = items[items.length - 1];
        var current = document.activeElement;
        if (e.shiftKey) {
            if (current === first || !dialog.contains(current)) { e.preventDefault(); last.focus(); }
        } else if (current === last || !dialog.contains(current)) {
            e.preventDefault();
            first.focus();
        }
    });
    dialog.addEventListener('click', function (e: MouseEvent) {
        var target = e.target as Element | null;
        if (!target) return;
        if (target === dialog || (target.closest && target.closest(closeSelector))) {
            e.preventDefault();
            ctl.close();
        }
    });
    dialog.addEventListener('cancel', function (e: Event) {
        e.preventDefault();
        ctl.close();
    });
    dialog.addEventListener('close', function () {
        // close 事件是异步派发的：若同一帧内已重新 showModal，这条是上一次关闭的迟到事件。
        if (dialog.open) return;
        finish();
    });

    return ctl;
}

// ---------- 多组件索引联动辅助：无 data-sync-group 时零开销 ----------
function skySyncEmit(el: HTMLElement, index: number): void {
    if (!el || !el.hasAttribute('data-sync-group')) return;
    if (el.getAttribute('data-sync-role') === 'target') return;
    if (!Number.isFinite(index)) return;
    el.dispatchEvent(new CustomEvent('sky:sync-change', {
        bubbles: true,
        detail: { index: Math.max(0, Math.round(index)) }
    }));
}

function skySyncInitial(el: HTMLElement, fallback: number): number {
    if (!el || !el.dataset || el.dataset.syncIndex === undefined || el.dataset.syncIndex === '') {
        return fallback;
    }
    var n = parseInt(el.dataset.syncIndex, 10);
    return !isNaN(n) && n >= 0 ? n : fallback;
}
