/* ui/_util.js — 控件基座的共用助手。
 *
 * 这一层是给「原始控件」（select / input / tabs / modal …）共用的底座：
 * 它们都需要「DOM 就绪后扫描一遍」「按选择器找元素」「可重复增强（局部替换后重扫）」。
 * 放在普通脚本里（非 ES module）是因为两个消费方都吃不了 import：
 * 后台页面用 <script src>，前台产物由构建期内联。
 */
(function (global: WBUIGlobalHost) {
    'use strict';

    var WBUI = (global.WBUI as WBUIRuntime | undefined) || (global.WBUI = {} as WBUIRuntime);


    // ready DOM 就绪后回调（已就绪则同步执行）。
    WBUI.ready = function (fn) {
        if (document.readyState === 'loading') {
            document.addEventListener('DOMContentLoaded', fn);
        } else {
            fn();
        }
    };

    // each 类数组遍历（NodeList 在老环境没有 forEach）。
    WBUI.each = function <T>(list: ArrayLike<T> | null | undefined, fn: (value: T, index: number) => void): void {
        Array.prototype.forEach.call(list || [], fn);
    };

    // $$ 查询（scope 缺省 document）。默认只命中 HTML 元素，调用方可指定更窄的元素子类型。
    WBUI.$$ = function <T extends HTMLElement = HTMLElement>(sel: string, scope?: ParentNode | null): NodeListOf<T> {
        return (scope || document).querySelectorAll<T>(sel);
    };

    // 局部插入时，根本身也可能是待增强的控件。
    WBUI.eachInScope = function <T extends HTMLElement>(root: ParentNode, selector: string, fn: (el: T) => void): void {
        if (root instanceof HTMLElement && root.matches(selector)) fn(root as T);
        WBUI.each(WBUI.$$<T>(selector, root), fn);
    };

    // 每次写入重新读取，只有上传控件允许退回页面隐藏字段。访客凭据归访客会话。
    WBUI.pageToken = function (fallback) {
        const token = document.querySelector<HTMLMetaElement>('meta[name="csrf-token"]')?.content;
        if (token || fallback !== 'input') return token || '';
        return document.querySelector<HTMLInputElement>('input[name="csrf_token"]')?.value || '';
    };

    // markOnce 打一次性标记：同一元素不会被二次增强。
    // 反复增强是这类脚本最常见的坑 —— 局部替换后重扫时，
    // 没标记就会在同一元素上叠出第二套菜单/监听。
    WBUI.markOnce = function (el, flag) {
        if (!el || el.dataset['wbui' + flag] === '1') { return false; }
        el.dataset['wbui' + flag] = '1';
        return true;
    };

    // register 登记增强及实际需要的销毁回调；DOM 移动不算销毁。
    var disposers: Array<(scope: ParentNode) => void> = [];
    WBUI.controls = WBUI.controls || [];
    WBUI.register = function (init, dispose) {
        WBUI.controls.push(init);
        if (dispose) disposers.push(dispose);
    };

    // 声明式控件统一覆盖局部根节点和后代，卸载后同一节点可重新挂载。
    WBUI.registerControl = function <T extends HTMLElement>(selector: string, flag: string, setup: (host: T, signal: AbortSignal) => void) {
        WBUI.register(root => WBUI.eachInScope<T>(root, selector, host => {
            WBUI.mount(host, flag, signal => setup(host, signal));
        }));
    };

    // 手动挂载和声明式扫描共用同一实例，释放句柄只对本次挂载有效。
    var mounted = new WeakMap<Element, Map<string, AbortController>>();
    let hasMounted = false;
    WBUI.mount = function (el, flag, setup, owner) {
        if (!el || !flag || owner?.aborted) return false;
        const map = mounted.get(el) || new Map<string, AbortController>();
        if (map.has(flag)) return false;
        hasMounted = true;
        mounted.set(el, map);
        const ctrl = new AbortController();
        map.set(flag, ctrl);
        const release = function () {
            if (mounted.get(el) !== map || map.get(flag) !== ctrl) return;
            map.delete(flag);
            if (!map.size) mounted.delete(el);
            ctrl.abort();
        };
        owner?.addEventListener('abort', release, { once: true, signal: ctrl.signal });
        try {
            setup(ctrl.signal, release);
        } catch (err) {
            release();
            throw err;
        }
        return true;
    };

    disposers.push(function (scope) {
        if (!hasMounted) return;
        // 先摘除整个范围再触发 abort，避免回调重挂的控件被同一轮误删。
        const pending: AbortController[] = [];
        function detach(el: Element) {
            const map = mounted.get(el);
            if (!map) return;
            mounted.delete(el);
            map.forEach(ctrl => pending.push(ctrl));
        }
        if (scope instanceof Element) detach(scope);
        WBUI.each(scope.querySelectorAll('*'), detach);
        pending.forEach(ctrl => ctrl.abort());
    });

    WBUI.dispose = function (scope) {
        var errors: unknown[] = [];
        disposers.forEach(function (dispose) {
            try {
                dispose(scope);
            } catch (e) {
                errors.push(e);
                console.error('[WBUI] 控件销毁失败', e);
                document.dispatchEvent(new CustomEvent('wbui:error', { detail: { error: e, scope: scope } }));
            }
        });
        return errors;
    };

    // 读取实际 CSS 过渡时长，JS 收尾不再维护第二份毫秒常量。
    WBUI.transitionTime = function (el) {
        var style = global.getComputedStyle(el);
        function times(value: string): number[] {
            return value.split(',').map(function (part) {
                part = part.trim();
                return (parseFloat(part) || 0) * (part.endsWith('ms') ? 1 : 1000);
            });
        }
        var durations = times(style.transitionDuration);
        var delays = times(style.transitionDelay);
        return Math.max.apply(null, durations.map(function (time, i) { return time + delays[i % delays.length]; }));
    };

    // assetVersion 取当前页面注入的资产版本：优先 <meta name="asset-version">，
    // 其次页面已有带 ?v= 的 /static/ 资源标签（与模板 jsVer 同源）；读不到返回空串。
    WBUI.assetVersion = function (): string {
        if (typeof document.querySelector === 'function') {
            var meta = document.querySelector('meta[name="asset-version"]');
            var content = meta ? (meta.getAttribute('content') || '') : '';
            if (content) { return content; }
        }
        if (typeof document.querySelectorAll !== 'function') { return ''; }
        var nodes = document.querySelectorAll('script[src],link[href]');
        for (var i = 0; i < nodes.length; i++) {
            var raw = nodes[i].getAttribute('src') || nodes[i].getAttribute('href') || '';
            if (raw.indexOf('/static/') < 0) { continue; }
            var matched = /[?&]v=([^&]+)/.exec(raw);
            if (!matched || !matched[1]) { continue; }
            try {
                return decodeURIComponent(matched[1]);
            } catch (e) {
                return matched[1];
            }
        }
        return '';
    };

    // 拖动输入和滑杆读数共用步长精度，各控件分别限制显示位数。
    WBUI.stepDecimals = function (step: number): number {
        const [mantissa, exponent = '0'] = String(step).split('e');
        const fraction = mantissa.split('.')[1] || '';
        return Math.max(0, fraction.length - Number(exponent));
    };

    // ── 通用懒加载（WBUI.loadModule + WBUI.lazy）─────────────────────────────
    //
    // 通过原生动态 import(url) 按需拉取重型控件，避免每个页面首屏全量加载：
    //   · 同一 URL 并发共享同一个 Promise；失败后清缓存，下次交互可重试；
    //   · 模块加载完成后仅让新增控件接管 document，并行导入不重复初始化；
    //   · 支持两种触发模式：DOM 出现即加载（无 events）与真正交互时加载（带 events）。
    const modulePromises: Record<string, Promise<void> | undefined> = Object.create(null);
    var lazyDomSpecs: WBUILazySpec[] = [];

    // moduleKey 去掉 ?v= 版本参数，其余查询串保留：带版本与不带版本的同一模块
    // 共享已加载状态与并发 Promise。
    function moduleKey(url: string): string {
        var q = url.indexOf('?');
        if (q < 0) { return url; }
        var query = url.slice(q + 1).split('&').filter(function (part) {
            return part !== '' && part.indexOf('v=') !== 0;
        }).join('&');
        return query ? url.slice(0, q) + '?' + query : url.slice(0, q);
    }

    // assetURL 给 /static/ 模块 URL 补当前资产版本；已有 ?v=、非静态路径
    // 或读不到版本时原样返回（兼容无版本的夹具页面）。
    WBUI.assetURL = function (url: string): string {
        if (url.indexOf('/static/') !== 0) { return url; }
        if (/(^|[?&])v=/.test(url)) { return url; }
        var version = WBUI.assetVersion();
        if (!version) { return url; }
        return url + (url.indexOf('?') < 0 ? '?' : '&') + 'v=' + encodeURIComponent(version);
    };

    const styles = new Map<string, Promise<void>>();
    WBUI.loadStylesheet = function (path: string): Promise<void> {
        const href = WBUI.assetURL(path);
        const pending = styles.get(href);
        if (pending) return pending;
        const ready = new Promise<void>((resolve, reject) => {
            const link = document.createElement('link');
            link.rel = 'stylesheet';
            link.href = href;
            link.onload = () => resolve();
            link.onerror = () => {
                link.remove();
                reject(new Error(href));
            };
            document.head.appendChild(link);
        });
        styles.set(href, ready);
        ready.catch(() => styles.delete(href));
        return ready;
    };

    function dynamicImport(url: string): Promise<unknown> {
        var custom = (global as unknown as Record<string, unknown>).__wbuiImport;
        if (typeof custom === 'function') {
            return Promise.resolve((custom as (u: string) => unknown)(url));
        }
        return import(url);
    }

    const scannedDocument = new WeakSet<WBControlInit>();
    // 页面缓存保留已有控件。离页期间只完成模块登记，恢复时补挂新控件，旧交互不重放。
    let suspended = false;
    let pageEpoch = 0;
    function activateModules(start: number) {
        if (suspended) return;
        checkLazyDom(document);
        const additions = WBUI.controls.slice(start).filter(init => !scannedDocument.has(init));
        runControls(document, additions);
    }
    global.addEventListener?.('pagehide', () => {
        suspended = true;
        pageEpoch++;
    });
    global.addEventListener?.('pageshow', () => {
        if (!suspended) return;
        suspended = false;
        activateModules(0);
    });

    WBUI.loadModule = function (url, stylesheet) {
        const key = moduleKey(url);
        const existing = modulePromises[key];
        if (existing) return existing;
        const target = WBUI.assetURL(url);
        const start = WBUI.controls.length;
        // 先登记再导入，同步重入也能拿到同一 Promise。
        let resolve!: () => void;
        let reject!: (error: unknown) => void;
        const pending = new Promise<void>((ok, fail) => { resolve = ok; reject = fail; });
        modulePromises[key] = pending;
        async function load() {
            try {
                if (stylesheet) await WBUI.loadStylesheet(stylesheet);
                await dynamicImport(target);
                // 并行导入不一定按注册顺序完成，不能用单个全局游标跳过较早的注册。
                // 和显式 scan 一样按快照执行。控件初始化中发起的新导入由自己的 Promise 接管。
                activateModules(start);
                resolve();
            } catch (err) {
                delete modulePromises[key];
                console.error('[WBUI] 懒加载模块失败：' + target, err);
                reject(err);
            }
        }
        void load();
        return pending;
    };

    // 只推迟显式标注的面板。首个命中被隐藏时，仍需寻找同一控件的可见实例。
    function lazyTarget(scope: ParentNode, selector: string): Element | null {
        const first = scope instanceof Element && scope.matches?.(selector)
            ? scope : scope.querySelector?.(selector);
        if (!first || !first.closest?.('[data-lazy-panel][hidden]')) return first || null;
        if (scope instanceof Element && scope.closest('[data-lazy-panel][hidden]')) return null;
        return Array.from(scope.querySelectorAll(selector)).find(el => !el.closest('[data-lazy-panel][hidden]')) || null;
    }

    function checkLazyDom(scope: ParentNode) {
        if (suspended || !lazyDomSpecs.length) { return; }
        for (var i = 0; i < lazyDomSpecs.length; i++) {
            var spec = lazyDomSpecs[i];
            var key = moduleKey(spec.url);
            if (modulePromises[key]) { continue; }
            const trigger = lazyTarget(scope, spec.selector);
            if (trigger) {
                const entry = spec;
                const epoch = pageEpoch;
                WBUI.loadModule(entry.url, entry.stylesheet).then(() => {
                    if (trigger?.isConnected && epoch === pageEpoch) entry.onLoaded?.(trigger);
                }).catch(() => { /* 已在 loadModule 内记录错误 */ });
            }
        }
    }

    WBUI.lazy = function (spec) {
        if (!spec || !spec.url || !spec.selector) { return; }
        if (spec.eagerWhen) {
            var shouldEager = false;
            try { shouldEager = !!spec.eagerWhen(); } catch (e) { shouldEager = false; }
            if (shouldEager) {
                WBUI.loadModule(spec.url, spec.stylesheet).catch(() => {
                    WBUI.lazy({...spec, eagerWhen: undefined});
                });
                return;
            }
        }
        if (spec.events && spec.events.length > 0) {
            var events = spec.events.slice();
            var handler = function (e: Event) {
                var raw = e.target;
                const target = raw instanceof Element ? raw.closest(spec.selector) : null;
                if (!(target instanceof HTMLElement) || suspended) return;
                const epoch = pageEpoch;
                let active = true;
                let release = () => {};
                WBUI.mount(target, 'Lazy:' + moduleKey(spec.url), (signal, dispose) => {
                    release = dispose;
                    signal.addEventListener('abort', () => { active = false; }, {once:true});
                });
                events.forEach(function (evt) {
                    document.removeEventListener(evt, handler, true);
                });
                WBUI.loadModule(spec.url, spec.stylesheet).then(function () {
                    const replay = active && target.isConnected && epoch === pageEpoch;
                    release();
                    if (replay) spec.onLoaded?.(target, e);
                }, function () {
                    release();
                    // 加载失败时恢复监听，允许用户再次点击重试。
                    events.forEach(function (evt) {
                        document.addEventListener(evt, handler, true);
                    });
                });
            };
            events.forEach(function (evt) {
                document.addEventListener(evt, handler, true);
            });
            return;
        }
        lazyDomSpecs.push(spec);
    };

    // scan 对给定范围跑一遍全部已登记控件，并触发命中的 DOM 级懒加载控件。
    WBUI.scan = function (scope) {
        var targetScope = scope || document;
        checkLazyDom(targetScope);
        return runControls(targetScope, WBUI.controls.slice());
    };

    function runControls(targetScope: ParentNode, controls: WBControlInit[]) {
        if (targetScope === document) controls.forEach(init => scannedDocument.add(init));
        var errors: unknown[] = [];
        controls.forEach(function (init) {
            try {
                init(targetScope);
            } catch (e) {
                // 保留其余控件的初始化，但错误必须可观测，调用方可显示就地提示。
                errors.push(e);
                console.error('[WBUI] 控件初始化失败', e);
                document.dispatchEvent(new CustomEvent('wbui:error', { detail: { error: e, scope: targetScope } }));
            }
        });
        return errors;
    }
})(window as WBUIGlobalHost);
