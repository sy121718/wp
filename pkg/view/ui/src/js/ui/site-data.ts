/* 静态产物的数据读取基座。业务数据只能进入前端视图，接口不携带 HTML。 */
(function (global: WBUIGlobalHost) {
    'use strict';
    const uiWords = globalThis.document?.getElementById?.('words-site-data')?.dataset;

    type JSONResponse = import('./browser-contracts.generated.d.ts').JSONResponse;

    // 视图注册表：视图名 → 渲染函数 / 预处理 / 预览渲染。
    type ViewRender = (root: Element, data: unknown) => void;
    type ViewPrepare = (input: unknown) => unknown;
    type PreviewRender = (root: Element, state: string) => void;

    interface PreviewEntry {
        render: PreviewRender;
        states?: string[];
    }

    // 数据节点上的挂载/代际标记（服务端渲染不带，运行时补上）。
    type SiteDataElement = Element & {
        _siteGeneration?: number;
        _siteMounted?: boolean;
    };

    // 带 HTTP 状态的读取错误。
    type SiteDataError = Error & { status?: number };

    var views: Record<string, ViewRender | undefined> = Object.create(null),
        preparations: Record<string, ViewPrepare | undefined> = Object.create(null),
        previews: Record<string, PreviewEntry | undefined> = Object.create(null),
        pending = new Map<string, Promise<unknown>>(), ready = false;
    var selector = '[data-site-read][data-site-view]', sessionURL = '/api/site/user/session';
    // 原生访客表单只消费 request 接收的会话令牌，不把账号数据写进表单。
    views.visitorSession = function () {};

    function endpoint(raw: string): string {
        var url = new URL(raw, global.location.href);
        if (url.origin !== global.location.origin || !url.pathname.startsWith('/api/site/')) throw new Error((uiWords?.siteInvalidUrl || '无效的数据地址'));
        return url.pathname + url.search;
    }
    function readError(message: string, status?: number): SiteDataError {
        var error: SiteDataError = new Error(message);
        error.status = Number(status) || 0;
        return error;
    }
    function request(url: string) {
        if (pending.has(url)) return pending.get(url) as Promise<unknown>;
        var session = global.WPSiteSession, token = session && session.csrfToken;
        var initial = url === sessionURL && !token;
        var work = global.fetch(url, {credentials:'same-origin', headers:{Accept:'application/json'}, redirect:'error'})
            .then(function (res) {
                var csrf = res.headers && res.headers.get('X-CSRF-Token');
                function acceptToken() {
                    // 读取也会回传旧令牌，不能覆盖另一请求已完成的会话轮换。
                    if (csrf && global.WPSiteSession === session && (!session || session.csrfToken === token)) {
                        global.WPSiteSession = session || {};
                        global.WPSiteSession.csrfToken = csrf;
                    }
                }
                if (!initial) acceptToken();
                return res.json().catch(function () { throw readError((uiWords?.siteReadFailed || '数据读取失败'), res.status); }).then(function (body: JSONResponse | null) {
                    if (!res.ok || !body || (body.code !== 0 && body.code !== 200)) throw readError(body && body.message || (uiWords?.siteReadFailed || '数据读取失败'), res.status);
                    if (initial) {
                        // 初始会话只在有效响应后就绪，失败响应即使带令牌也不能放行后续读取。
                        acceptToken();
                        if (!global.WPSiteSession?.csrfToken) throw readError((uiWords?.siteWait || '访客会话尚未就绪，请稍后重试'));
                    }
                    return body.data;
                });
            });
        pending.set(url, work);
        work.finally(function () { if (pending.get(url) === work) pending.delete(url); }).catch(function () {});
        return work;
    }
    function refresh(el: Element) {
        var target = el as SiteDataElement;
        var render = views[el.getAttribute('data-site-view') as string] as ViewRender;
        if (!render || !el.isConnected) return Promise.resolve();
        var generation = (target._siteGeneration || 0) + 1;
        target._siteGeneration = generation;
        el.setAttribute('aria-busy', 'true');
        return Promise.resolve().then(function () {
                var name = el.getAttribute('data-site-view') as string;
                if (global.WPSitePreview && global.WPSitePreview.active) {
                    el.setAttribute('data-site-simulated', 'true');
                    var preview = previews[name];
                    if (preview) {
                        var state = global.WPSitePreview.state;
                        if (preview.states && preview.states.indexOf(state) === -1) state = 'default';
                        preview.render(el, state);
                    }
                    return null;
                }
                var prepare = preparations[name] as ViewPrepare;
                if (prepare) prepare(el);
                var url = endpoint(el.getAttribute('data-site-read') as string);
                if (url !== sessionURL && !global.WPSiteSession?.csrfToken && global.document.querySelector?.('[data-write-session="visitor"]')) {
                    // 首次写会话的 Cookie 必须先落定；只合并这一次读取，随后不同 URL 仍可并行。
                    return request(sessionURL).then(function () {
                        if (el.isConnected && target._siteGeneration === generation && !global.WPSitePreview?.active) return request(url);
                    });
                }
                return request(url);
            })
            .then(function (data) {
                if (!el.isConnected || target._siteGeneration !== generation) return;
                if (global.WPSitePreview && global.WPSitePreview.active) return;
                render(el, data);
                el.removeAttribute('data-site-error');
                el.dispatchEvent(new CustomEvent('site:data', {bubbles:true, detail:{data:data}}));
            }).catch(function (err) {
                if (!el.isConnected || target._siteGeneration !== generation) return;
                // 保留上一次内容和用户输入，错误由可见提示或页面监听器接收。
                el.setAttribute('data-site-error', 'true');
                var status = el.querySelector<HTMLElement>('[data-site-status]');
                if (status) status.textContent = (err as Error).message;
                el.dispatchEvent(new CustomEvent('site:data:error', {bubbles:true, detail:{message:(err as Error).message,status:Number((err as SiteDataError).status)||0}}));
            }).finally(function () {
                // 忙碌态是布尔属性：收尾必须移除，写 "false" 会被读屏当成仍在忙碌。
                if (target._siteGeneration === generation) el.removeAttribute('aria-busy');
            });
    }
    function mount(el: Element) {
        var target = el as SiteDataElement;
        var viewName = el.getAttribute('data-site-view') as string;
        if (target._siteMounted || !views[viewName]) return;
        // 折叠态购物车：首屏只读摘要计数（cartCount），展开抽屉时再拉明细（cart）。
        if (viewName === 'cart') {
            const details = el.closest ? el.closest('details') as HTMLDetailsElement | null : null;
            if (details && !details.open) {
                const panel = details;
                if (panel.getAttribute('data-cart-deferred-bound') === '1') return;
                panel.setAttribute('data-cart-deferred-bound', '1');
                panel.addEventListener('toggle', function () {
                    if (!panel.open || panel.getAttribute('data-cart-deferred-bound') !== '1') return;
                    panel.setAttribute('data-cart-deferred-bound', '0');
                    target._siteMounted = false;
                    mount(el);
                });
                return;
            }
        }
        // 首屏商品卡已由服务端静态渲染：初始化不重复发 XHR 重拉第一页（筛选/翻页仍走 refresh）。
        if (viewName === 'catalog' && !global.location.search &&
            el.querySelector('.sky-product-list-items [data-catalog-id]')) {
            target._siteMounted = true;
            return;
        }
        target._siteMounted = true;
        refresh(el);
        var seconds = Number(el.getAttribute('data-site-poll'));
        if (seconds >= 30 && !(global.WPSitePreview && global.WPSitePreview.active)) {
            function poll() {
                if (!el.isConnected) return;
                if (global.document.visibilityState !== 'hidden') refresh(el);
                global.setTimeout(poll, seconds * 1000);
            }
            global.setTimeout(poll, seconds * 1000);
        }
    }
    function scan(root: ParentNode) {
        var element = root instanceof Element ? root : null;
        if (element && element.matches(selector)) mount(element);
        root.querySelectorAll(selector).forEach(mount);
    }
    function start() {
        ready = true;
        scan(global.document);
        new MutationObserver(function (changes) {
            changes.forEach(function (change) { change.addedNodes.forEach(function (node) { if (node.nodeType === 1) scan(node as Element); }); });
        }).observe(global.document.documentElement, {childList:true, subtree:true});
    }
    global.WPSiteData = {
        register:function (name: string, render: ViewRender, prepare?: ViewPrepare) { views[name] = render; preparations[name] = prepare; if (ready) scan(global.document); },
        registerPreview:function (name: string, render: PreviewRender, states?: string[]) {
            previews[name] = {render:render, states:states};
            if (ready && global.WPSitePreview && global.WPSitePreview.active) {
                var roots=global.document.querySelectorAll(selector);
                roots.forEach(function(root){ if(root.getAttribute('data-site-view')===name) refresh(root); });
            }
        },
        supportedPreviewStates:function (root?: Element | null) {
            var helper = global.WPSitePreview;
            if (!helper || !helper.active) return [];
            var previewHelper = helper;
            var present: Record<string, boolean> = Object.create(null);
            var scope: ParentNode = root || global.document;
            var nodes = Array.from(scope.querySelectorAll(selector));
            if (scope instanceof Element && scope.matches(selector)) nodes.unshift(scope);
            nodes.forEach(function (node) {
                var preview = previews[node.getAttribute('data-site-view') as string];
                if (!preview || !Array.isArray(preview.states)) return;
                preview.states.forEach(function (state) { if (previewHelper.states.indexOf(state) !== -1) present[state] = true; });
            });
            return previewHelper.states.filter(function (state) { return present[state]; });
        },
        refresh:refresh
    };
    if (global.document.readyState === 'loading') global.document.addEventListener('DOMContentLoaded', start, {once:true});
    else Promise.resolve().then(start);
})(window as WBUIGlobalHost);
