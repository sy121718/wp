/* ui/drawer.js — 抽屉开合、焦点、内容生命周期与 URL 历史，不负责网络或 JSON 展示。
 * 本地：data-drawer-open="#template"；远程：data-drawer-open + hx-get + hx-target。
 * Jet 提供外壳、错误区和片段；远程请求与交换统一交给 HTMX。
 *
 * URL 协议：本地写 ?drawer=<选择器>，远程写 ?drawer-url=<opener 的 hx-get 原值>。
 * 打开时 push 一条本页条目；抽屉已开时切换内容原地 replace，避免后退回到上一个抽屉。
 * 关闭时按条目来源分流：本页 push 的条目 history.back()；带抽屉 URL 直达的条目
 * replaceState 清除参数，绝不 history.back() 离开页面。
 */
(function (global) {
    'use strict';

    var WBUI = global.WBUI || (global.WBUI = {});
    var drawer = null, mask = null, body = null, titleEl = null;
    var returnFocus = null, inertSiblings = [];
    var historyApi = global.history;
    var locationApi = global.location;
    var current = null;      // { opener, identity, remote, pushed }
    var restoring = false;   // 直达/历史恢复期间，真实 opener 点击不得再写历史
    var popping = false;     // popstate 驱动期间不再写历史
    var pendingBack = false; // 主动关闭已回退自建条目，等待 popstate 收尾
    var pendingOpen = null;  // 回退收尾期间的新打开请求，等落点稳定后重放
    var INVALID = '抽屉链接已失效，已返回列表';

    function canHistory() {
        return !!(historyApi && locationApi && historyApi.pushState);
    }

    function drawerState() {
        var state = historyApi && historyApi.state;
        return state && state.wbDrawer ? state.wbDrawer : null;
    }

    function cleanState(state) {
        var next = {};
        if (state && typeof state === 'object') {
            Object.keys(state).forEach(function (key) {
                // 抽屉条目不携带 htmx 的历史标记：它会让 htmx 在回退时整页恢复，
                // 覆盖抽屉自己的 URL/界面落点。
                if (key !== 'wbDrawer' && key !== 'htmx') next[key] = state[key];
            });
        }
        return next;
    }

    function writeState(entry, url, replace) {
        if (!canHistory()) return;
        var state = cleanState(historyApi.state);
        if (entry) state.wbDrawer = entry;
        var next = url || (locationApi.pathname + locationApi.search + locationApi.hash);
        if (replace) historyApi.replaceState(state, '', next);
        else historyApi.pushState(state, '', next);
    }

    function drawerURL(identity, remote) {
        var url = new URL(locationApi.href);
        url.searchParams.delete('drawer');
        url.searchParams.delete('drawer-url');
        url.searchParams.set(remote ? 'drawer-url' : 'drawer', identity);
        return url.pathname + url.search + url.hash;
    }

    function clearURL() {
        var url = new URL(locationApi.href);
        url.searchParams.delete('drawer');
        url.searchParams.delete('drawer-url');
        return url.pathname + url.search + url.hash;
    }

    function restoreEntry() {
        if (!locationApi) return null;
        var params = new URLSearchParams(locationApi.search);
        var local = params.get('drawer');
        if (local) return { identity: local, remote: false, pushed: false };
        var remote = params.get('drawer-url');
        if (remote) return { identity: remote, remote: true, pushed: false };
        return null;
    }

    function findOpener(entry) {
        if (!entry || !entry.identity || !document.querySelectorAll) return null;
        if (entry.remote) {
            var openers = document.querySelectorAll('[data-drawer-open][hx-get]');
            for (var i = 0; i < openers.length; i++) {
                if (openers[i].getAttribute('hx-get') === entry.identity) return openers[i];
            }
            return null;
        }
        // 本地标识是模板选择器：逐个 opener 比对属性原值，避免把值拼进选择器后注入。
        var local = document.querySelectorAll('[data-drawer-open]:not([hx-get])');
        for (var j = 0; j < local.length; j++) {
            if (local[j].getAttribute('data-drawer-open') === entry.identity) return local[j];
        }
        return null;
    }

    function notifyInvalid() {
        document.dispatchEvent(new CustomEvent('wbui:drawer-invalid'));
        if (typeof WBUI.toast === 'function') WBUI.toast(INVALID, { type: 'error', duration: 6000 });
    }

    function clearInvalid() {
        current = null;
        if (canHistory()) writeState(null, clearURL(), true);
        notifyInvalid();
    }

    // 控件不直接触传输层：只广播被替换的 opener，由 htmx-bridge 翻译成 htmx:abort。
    function discard(entry) {
        if (!entry || !entry.remote) return;
        document.dispatchEvent(new CustomEvent('wbui:drawer-discard', { detail: { opener: entry.opener } }));
    }

    function resetBody() {
        // 每次打开和关闭都换掉目标实例，旧 GET 即使返回也不能命中新一轮抽屉。
        var next = body.cloneNode(false);
        next.removeAttribute('aria-busy');
        body.replaceWith(next);
        body = next;
        var status = drawer.querySelector('[data-write-status]');
        if (status) {
            status.replaceChildren();
            status.hidden = true;
            status.removeAttribute('data-tone');
        }
    }

    function focusableElements() {
        return Array.prototype.filter.call(drawer.querySelectorAll(
            'a[href], button, input:not([type=hidden]), select, textarea, [tabindex], [contenteditable=true]'
        ), function (el) {
            return !el.disabled && el.tabIndex >= 0 && !el.closest('[hidden], [inert]') && el.getClientRects().length > 0;
        });
    }

    function requestHtmxScan(el) {
        document.dispatchEvent(new CustomEvent('wb:rescan', { detail: { el: el } }));
    }

    function activateDrawer(tplSel) {
        // 先增强再聚焦，避免焦点留在视觉隐藏的原生 select 上。
        if (WBUI.scan) WBUI.scan(body);
        document.dispatchEvent(new CustomEvent('wbui:drawer-open', { detail: { body: body, template: tplSel } }));
        var first = focusableElements().find(function (el) { return body.contains(el); });
        (first || drawer).focus();
    }

    function openDrawer(opener, opts) {
        opts = opts || {};
        var remote = opener.hasAttribute('hx-get');
        var tplSel = opener.getAttribute('data-drawer-open');
        var tpl = null;
        if (!remote && tplSel) {
            // 模板选择器可能随页面改版失效；querySelector 抛错不能中断整个点击。
            try { tpl = document.querySelector(tplSel); } catch (error) { tpl = null; }
        }
        if (!tpl && !remote) {
            notifyInvalid();
            return;
        }
        // 远程入口的标识必须完整（path + query），否则刷新恢复会打开错误的记录。
        return remote ? openRemote(opener, opts) : openLocal(opener, tpl, tplSel, opts);
    }

    function openRemote(opener, opts) {
        var identity = opener.getAttribute('hx-get');
        if (!identity) { notifyInvalid(); return; }
        commit(opener, identity, true, opts);
        drawer.focus();
    }

    function openLocal(opener, tpl, tplSel, opts) {
        if (!tplSel) { notifyInvalid(); return; }
        commit(opener, tplSel, false, opts);
        // commit 已重置目标；本地模板必须随这一轮实例一起注入。
        body.appendChild(tpl.content.cloneNode(true));
        requestHtmxScan(body);
        activateDrawer(tplSel);
    }

    function commit(opener, identity, remote, opts) {
        // 新内容不再使用旧请求：远程 GET 由适配层作废，其迟到响应不能命中新目标。
        if (current && current.remote && current.identity !== identity) discard(current);
        var wasHidden = drawer.hidden;
        if (wasHidden) returnFocus = document.activeElement;
        resetBody();
        setTitle(opener);
        var state = drawerState();
        // 历史前进后退或直达恢复都不再写历史，只让界面与当前落点一致。
        var mode = (popping || restoring) ? 'none' : (opts.history || (wasHidden ? 'push' : 'replace'));
        // 条目来源决定关闭方式：push 的条目可后退，直达/替换来的条目只能原地清除。
        var pushed = mode === 'push' ? true
            : (mode === 'replace' ? (state ? !!state.pushed : !!(current && current.pushed)) : !!state);
        current = { opener: opener, identity: identity, remote: remote, pushed: pushed };
        if (mode !== 'none' && canHistory()) {
            // 当前条目去掉 htmx 历史标记：本仓不使用 hx-push-url，留着它回退时会被
            // htmx 整页恢复，覆盖抽屉自己的关闭落点。
            historyApi.replaceState(cleanState(state), '', locationApi.href);
            // 抽屉已开时切换内容原地替换，后退回到打开抽屉之前，而不是上一个抽屉。
            writeState({ identity: identity, remote: remote, pushed: pushed },
                drawerURL(identity, remote), mode === 'replace');
        }
        showDrawer();
    }

    function setTitle(opener) {
        if (titleEl) titleEl.textContent = opener.getAttribute('data-drawer-title') || '';
    }

    function showDrawer() {
        var wasHidden = drawer.hidden;
        drawer.hidden = false;
        drawer.setAttribute('aria-hidden', 'false');
        if (wasHidden) {
            Array.prototype.forEach.call(drawer.parentElement.children, function (el) {
                if (el !== drawer && el !== mask && !el.inert && !el.matches('script, style, link, template')) {
                    el.inert = true;
                    inertSiblings.push(el);
                }
            });
        }
        mask.hidden = false;
        document.body.classList.add('drawer-open');
    }

    // 用户主动关闭（按钮/遮罩/Esc/写成功）与历史前进后退的落点分流。
    // opts.immediate：写成功这类随后可能 reload/navigate 的路径必须同步收尾，
    // 否则 reload 会带着尚未回退的抽屉参数重开抽屉。
    function closeDrawer(opts) {
        if (!drawer || drawer.hidden) return;
        var immediate = !!(opts && opts.immediate);
        // 等待 popstate 收尾期间，普通关闭不得再退一层；写成功的同步收尾必须放行。
        if (pendingBack && !immediate) return;
        var entry = drawerState();
        // 本页 push 的条目：回退一步消除自建条目，随后由 popstate 收尾界面与焦点；
        // 不在这里先关，否则浏览器回退时的聚焦恢复会被抽屉的焦点归还覆盖。
        if (!immediate && canHistory() && entry && entry.pushed && !popping) {
            // 只回退一次；重复的关闭入口（按钮 + Esc）不得再退一层。
            pendingBack = true;
            historyApi.back();
            return;
        }
        // 直达抽屉 URL（或来自旧条目的恢复）：原地清除参数，绝不离站。
        if (canHistory() && !popping) writeState(null, clearURL(), true);
        finishClose();
    }

    function finishClose() {
        if (!drawer || drawer.hidden) return;
        if (current && current.remote) discard(current);
        current = null;
        resetBody();
        inertSiblings.forEach(function (el) { el.inert = false; });
        inertSiblings = [];
        if (returnFocus && returnFocus.isConnected) returnFocus.focus();
        returnFocus = null;
        drawer.hidden = true;
        drawer.setAttribute('aria-hidden', 'true');
        mask.hidden = true;
        document.body.classList.remove('drawer-open');
        document.dispatchEvent(new CustomEvent('wbui:drawer-close'));
    }

    // 按 URL/历史状态重开：远程走真实 opener 点击，让 HTMX 自己发出请求。
    function restoreFrom(entry) {
        var opener = findOpener(entry);
        if (!opener) { clearInvalid(); return; }
        if (!drawer.hidden && current && current.identity === entry.identity) return;
        if (current && current.remote && current.identity !== entry.identity) discard(current);
        if (opener.hasAttribute('hx-get')) {
            // 真实点击会再次进入 openDrawer；恢复期间按历史落点语义处理，不重复写历史。
            restoring = true;
            try { opener.click(); } finally { restoring = false; }
        } else {
            openDrawer(opener, { history: 'none' });
        }
    }

    // 回退收尾后再重放打开：不能直接提交新抽屉，否则随后的 popstate 会把新条目关掉。
    function reopenQueued(queued) {
        if (!queued || !queued.opener) return;
        var opener = queued.opener;
        if (opener.isConnected) {
            // 真实点击让 HTMX 自己发请求；本地入口也会重新走 openDrawer。
            opener.click();
            return;
        }
        var remote = opener.hasAttribute('hx-get');
        if (remote) {
            var found = findOpener({ identity: opener.getAttribute('hx-get'), remote: true });
            if (found) { found.click(); return; }
            notifyInvalid();
            return;
        }
        // 本地入口可能随关闭时的 resetBody 被移除，但模板选择器仍有效。
        openDrawer(opener, queued.opts || {});
    }

    function onPopState() {
        popping = true;
        pendingBack = false;
        var queued = pendingOpen;
        pendingOpen = null;
        try {
            // 历史状态与 URL 一致时优先按 URL 恢复；失效记录只提示一次并清除参数。
            var entry = drawerState() || restoreEntry();
            if (entry) restoreFrom(entry);
            else if (!drawer.hidden) finishClose();
        } finally { popping = false; }
        if (queued) setTimeout(function () { reopenQueued(queued); }, 0);
    }

    function restoreOnLoad() {
        if (!drawer.hidden) return;
        var entry = drawerState() || restoreEntry();
        // 等传输层完成首轮扫描再借真实 opener 点击：htmx 在自己的启动任务里认领 DOM。
        if (entry) setTimeout(function () { if (drawer.hidden) restoreFrom(entry); }, 0);
    }

    WBUI.register(function () {
        var el = document.querySelector('[data-drawer]');
        var mk = document.querySelector('[data-drawer-mask]');
        if (!el || !mk || !el.querySelector('[data-drawer-body]')) return;
        if (!WBUI.markOnce(el, 'Drawer')) return;
        drawer = el;
        mask = mk;
        body = drawer.querySelector('[data-drawer-body]');
        titleEl = drawer.querySelector('[data-drawer-title]');
        drawer.setAttribute('role', 'dialog');
        drawer.setAttribute('aria-modal', 'true');
        drawer.setAttribute('tabindex', '-1');
        if (titleEl) {
            if (!titleEl.id) titleEl.id = 'wbui-drawer-title';
            drawer.setAttribute('aria-labelledby', titleEl.id);
        }

        // 捕获阶段先准备新目标；HTMX 随后的点击处理才解析 hx-target。
        document.addEventListener('click', function (e) {
            var opener = e.target.closest('[data-drawer-open]');
            if (!opener) return;
            // 关闭回退尚未收尾：先排队，等 popstate 稳定后再重放；现在提交会被回退关掉。
            if (pendingBack) {
                pendingOpen = { opener: opener, opts: {} };
                e.preventDefault();
                e.stopImmediatePropagation();
                return;
            }
            // 直达 URL 的恢复借真实 opener 点击触发 HTMX 请求，历史写入由 restoring 抑制。
            if (!opener.hasAttribute('hx-get')) e.preventDefault();
            openDrawer(opener);
        }, true);
        if (global.addEventListener) global.addEventListener('popstate', onPopState);
        if (WBUI.ready) WBUI.ready(restoreOnLoad);
        document.addEventListener('click', function (e) {
            if (e.target.closest('[data-drawer-close]') || e.target === mask) {
                e.preventDefault();
                closeDrawer();
            }
        });
        document.addEventListener('wb:content-ready', function (e) {
            if (!drawer.hidden && e.detail.el === body) activateDrawer(null);
        });
        document.addEventListener('keydown', function (e) {
            if (drawer.hidden || e.defaultPrevented) return;
            if (e.key === 'Escape') { e.preventDefault(); closeDrawer(); return; }
            if (e.key !== 'Tab') return;
            var fields = focusableElements();
            var first = fields[0], last = fields[fields.length - 1];
            if (!first) { e.preventDefault(); drawer.focus(); return; }
            if (e.shiftKey && (document.activeElement === first || !fields.includes(document.activeElement))) {
                e.preventDefault(); last.focus();
            } else if (!e.shiftKey && (document.activeElement === last || !fields.includes(document.activeElement))) {
                e.preventDefault(); first.focus();
            }
        });
    });

    WBUI.closeDrawer = closeDrawer;
})(window);
