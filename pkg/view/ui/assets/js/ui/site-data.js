/* 静态产物的数据读取基座。业务数据只能进入前端视图，接口不携带 HTML。 */
(function (global) {
    'use strict';
    var views = Object.create(null), preparations = Object.create(null), previews = Object.create(null), pending = new Map(), ready = false;
    var selector = '[data-site-read][data-site-view]', sessionURL = '/api/site/user/session';
    // 原生访客表单只消费 request 接收的会话令牌，不把账号数据写进表单。
    views.visitorSession = function () {};

    function endpoint(raw) {
        var url = new URL(raw, global.location.href);
        if (url.origin !== global.location.origin || !url.pathname.startsWith('/api/site/')) throw new Error('无效的数据地址');
        return url.pathname + url.search;
    }
    function readError(message, status) {
        var error = new Error(message);
        error.status = Number(status) || 0;
        return error;
    }
    function request(url) {
        if (pending.has(url)) return pending.get(url);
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
                return res.json().catch(function () { throw readError('数据读取失败', res.status); }).then(function (body) {
                    if (!res.ok || !body || (body.code !== 0 && body.code !== 200)) throw readError(body && body.message || '数据读取失败', res.status);
                    if (initial) {
                        // 初始会话只在有效响应后就绪，失败响应即使带令牌也不能放行后续读取。
                        acceptToken();
                        if (!global.WPSiteSession?.csrfToken) throw readError('访客会话尚未就绪，请稍后重试');
                    }
                    return body.data;
                });
            });
        pending.set(url, work);
        work.finally(function () { if (pending.get(url) === work) pending.delete(url); }).catch(function () {});
        return work;
    }
    function refresh(el) {
        var render = views[el.getAttribute('data-site-view')];
        if (!render || !el.isConnected) return Promise.resolve();
        var generation = (el._siteGeneration || 0) + 1;
        el._siteGeneration = generation;
        el.setAttribute('aria-busy', 'true');
        return Promise.resolve().then(function () {
                var name = el.getAttribute('data-site-view');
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
                var prepare = preparations[name];
                if (prepare) prepare(el);
                var url = endpoint(el.getAttribute('data-site-read'));
                if (url !== sessionURL && !global.WPSiteSession?.csrfToken && global.document.querySelector?.('[data-write-session="visitor"]')) {
                    // 首次写会话的 Cookie 必须先落定；只合并这一次读取，随后不同 URL 仍可并行。
                    return request(sessionURL).then(function () {
                        if (el.isConnected && el._siteGeneration === generation && !global.WPSitePreview?.active) return request(url);
                    });
                }
                return request(url);
            })
            .then(function (data) {
                if (!el.isConnected || el._siteGeneration !== generation) return;
                if (global.WPSitePreview && global.WPSitePreview.active) return;
                render(el, data);
                el.removeAttribute('data-site-error');
                el.dispatchEvent(new CustomEvent('site:data', {bubbles:true, detail:{data:data}}));
            }).catch(function (err) {
                if (!el.isConnected || el._siteGeneration !== generation) return;
                // 保留上一次内容和用户输入，错误由可见提示或页面监听器接收。
                el.setAttribute('data-site-error', 'true');
                var status = el.querySelector('[data-site-status]');
                if (status) status.textContent = err.message;
                el.dispatchEvent(new CustomEvent('site:data:error', {bubbles:true, detail:{message:err.message,status:Number(err.status)||0}}));
            }).finally(function () {
                // 忙碌态是布尔属性：收尾必须移除，写 "false" 会被读屏当成仍在忙碌。
                if (el._siteGeneration === generation) el.removeAttribute('aria-busy');
            });
    }
    function mount(el) {
        if (el._siteMounted || !views[el.getAttribute('data-site-view')]) return;
        el._siteMounted = true;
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
    function scan(root) {
        if (root.matches && root.matches(selector)) mount(root);
        root.querySelectorAll(selector).forEach(mount);
    }
    function start() {
        ready = true;
        scan(global.document);
        new MutationObserver(function (changes) {
            changes.forEach(function (change) { change.addedNodes.forEach(function (node) { if (node.nodeType === 1) scan(node); }); });
        }).observe(global.document.documentElement, {childList:true, subtree:true});
    }
    global.WPSiteData = {
        register:function (name, render, prepare) { views[name] = render; preparations[name] = prepare; if (ready) scan(global.document); },
        registerPreview:function (name, render, states) {
            previews[name] = {render:render, states:states};
            if (ready && global.WPSitePreview && global.WPSitePreview.active) {
                var roots=global.document.querySelectorAll(selector);
                roots.forEach(function(root){ if(root.getAttribute('data-site-view')===name) refresh(root); });
            }
        },
        supportedPreviewStates:function (root) {
            var helper = global.WPSitePreview;
            if (!helper || !helper.active) return [];
            var present = Object.create(null);
            var scope = root || global.document;
            var nodes = Array.from(scope.querySelectorAll(selector));
            if (scope.matches && scope.matches(selector)) nodes.unshift(scope);
            nodes.forEach(function (node) {
                var preview = previews[node.getAttribute('data-site-view')];
                if (!preview || !Array.isArray(preview.states)) return;
                preview.states.forEach(function (state) { if (helper.states.indexOf(state) !== -1) present[state] = true; });
            });
            return helper.states.filter(function (state) { return present[state]; });
        },
        refresh:refresh
    };
    if (global.document.readyState === 'loading') global.document.addEventListener('DOMContentLoaded', start, {once:true});
    else Promise.resolve().then(start);
})(window);
