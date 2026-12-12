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
    // 编辑器画布的局部刷新与访客面 HTMX 局部交换只替换节点 HTML，不会执行新脚本：
    // 把初始化入口留给桥接（__WB_REINIT_ENHANCE__）并在真实浏览器中监听 htmx:after:swap / wb:content-ready
    // 微任务合并重跑。各增强函数都带 data-*-bound 幂等守卫，重跑安全无副作用。
    if (typeof window !== 'undefined') {
        (window as unknown as { __WB_REINIT_ENHANCE__?: () => void; skySyncStickyScrollPadding?: () => void }).__WB_REINIT_ENHANCE__ = runAllImmediate;
        (window as unknown as { skySyncStickyScrollPadding?: () => void }).skySyncStickyScrollPadding = skySyncStickyScrollPadding;
        if (document.documentElement && document.documentElement.dataset && document.documentElement.dataset.skyEnhanceSwapBound !== '1') {
            document.documentElement.dataset.skyEnhanceSwapBound = '1';
            let swapScheduled = false;
            const scheduleReinit = function () {
                if (swapScheduled) return;
                swapScheduled = true;
                Promise.resolve().then(function () {
                    swapScheduled = false;
                    runAllImmediate();
                });
            };
            document.addEventListener('htmx:after:swap', scheduleReinit);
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

/** 共享对话框打开器：记住真实触发元素并标记 data-state="open"。 */
function skyOpenDialog(el: HTMLDialogElement, opener?: Element | null): void {
    el.removeAttribute('data-closing');
    if (el.open) return;
    const prev = opener instanceof HTMLElement ? opener
        : (document.activeElement instanceof HTMLElement && document.activeElement !== document.body ? document.activeElement : null);
    (el as HTMLDialogElement & { __skyOpener?: HTMLElement | null }).__skyOpener = prev;
    el.setAttribute('data-state', 'open');
    if (typeof el.showModal === 'function') {
        el.showModal();
        return;
    }
    el.setAttribute('open', '');
}

/** 共享对话框基础绑定：点击遮罩/关闭按钮关窗，close 时同步 data-state 并归还焦点给 opener。 */
function skyBindDialog(el: HTMLDialogElement, opts: { closeSelector: string; fallbackTriggerSelector?: string }): void {
    el.setAttribute('data-state', el.open ? 'open' : 'closed');
    el.addEventListener('click', function (e: MouseEvent) {
        const target = e.target;
        if (!(target instanceof Element)) return;
        if (target === el || target.closest(opts.closeSelector)) {
            skyCloseDialog(el);
        }
    });
    el.addEventListener('cancel', function (e: Event) {
        e.preventDefault();
        skyCloseDialog(el);
    });
    el.addEventListener('close', function () {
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
