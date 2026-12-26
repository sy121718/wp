/* ui/drawer.js — 抽屉开合、焦点、内容生命周期与 URL 历史，不负责网络或 JSON 展示。
 * 本地：data-drawer-open="#template"；远程：data-drawer-open + data-drawer-src。
 * Jet 提供外壳、错误区和片段；远程请求和片段校验交给共享请求基座。
 *
 * URL 协议：本地写 ?drawer=<选择器>，远程写 ?drawer-url=<opener 的 data-drawer-src 原值>。
 * 打开时 push 一条本页条目；抽屉已开时切换内容原地 replace，避免后退回到上一个抽屉。
 * 关闭时按条目来源分流：本页 push 的条目 history.back()；带抽屉 URL 直达的条目
 * replaceState 清除参数，绝不 history.back() 离开页面。
 */
(function (global: WBUIGlobalHost) {
    'use strict';
    const uiWords = globalThis.document?.getElementById?.('words-ui')?.dataset;

    // 抽屉落点的最小形状：按 URL/历史状态查找 opener 只需要标识与远程标记。
    interface DrawerRef {
        identity?: string | null;
        remote: boolean;
    }

    // 写进 history.state.wbDrawer 的抽屉条目只记录地址和来源。
    interface DrawerEntry extends DrawerRef {
        pushed: boolean;
    }

    // 打开选项：history 缺省按「隐藏时 push、已开时 replace」决定。
    interface DrawerOpenOptions {
        history?: 'none' | 'push' | 'replace';
    }

    // 关闭选项：写成功这类随后可能 reload/navigate 的路径要求同步收尾。
    interface DrawerCloseOptions {
        immediate?: boolean;
    }

    // 回退收尾期间排队的新打开请求。
    interface PendingOpen {
        opener: HTMLElement;
        opts: DrawerOpenOptions;
    }

    var WBUI = (global.WBUI as WBUIRuntime | undefined) || (global.WBUI = {} as WBUIRuntime);
    // 外壳/遮罩/内容容器在 register 回调里才赋值；此前的真值判断要看到 null，所以初始值保持 null。
    var drawer = null as unknown as HTMLElement, mask = null as unknown as HTMLElement, body = null as unknown as HTMLElement, titleEl: HTMLElement | null = null;
    var returnFocus: HTMLElement | null = null, inertSiblings: HTMLElement[] = [];
    var historyApi = global.history;
    var locationApi = global.location;
    var current: DrawerEntry | null = null;
    var loading: {action: string; controller: AbortController} | null = null;
    var popping = false;     // popstate 驱动期间不再写历史
    var pendingBack = false; // 主动关闭已回退自建条目，等待 popstate 收尾
    var pendingOpen: PendingOpen | null = null;  // 回退收尾期间的新打开请求，等落点稳定后重放
    var INVALID = (uiWords?.uiDrawerGone || '抽屉链接已失效，已返回列表');

    function canHistory() {
        return !!(historyApi && locationApi && historyApi.pushState);
    }

    function drawerState(): DrawerEntry | null {
        var state = historyApi && historyApi.state;
        return state && state.wbDrawer ? state.wbDrawer : null;
    }

    function cleanState(state: unknown): Record<string, unknown> {
        var next: Record<string, unknown> = {};
        if (state && typeof state === 'object') {
            var src = state as Record<string, unknown>;
            Object.keys(src).forEach(function (key) {
                if (key !== 'wbDrawer') next[key] = src[key];
            });
        }
        return next;
    }

    function writeState(entry: DrawerEntry | null, url?: string, replace?: boolean) {
        if (!canHistory()) return;
        var state = cleanState(historyApi.state);
        if (entry) state.wbDrawer = entry;
        var next = url || (locationApi.pathname + locationApi.search + locationApi.hash);
        if (replace) historyApi.replaceState(state, '', next);
        else historyApi.pushState(state, '', next);
    }

    function drawerURL(identity: string, remote: boolean) {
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

    function restoreEntry(): DrawerEntry | null {
        if (!locationApi) return null;
        var params = new URLSearchParams(locationApi.search);
        var local = params.get('drawer');
        if (local) return { identity: local, remote: false, pushed: false };
        var remote = params.get('drawer-url');
        if (remote) return { identity: remote, remote: true, pushed: false };
        return null;
    }

    function findOpener(entry: DrawerRef | null): HTMLElement | null {
        if (!entry || !entry.identity || !document.querySelectorAll) return null;
        // 逐个比对属性原值，避免拼接选择器。恢复时只认仍可操作的入口。
        const selector = entry.remote ? '[data-drawer-open][data-drawer-src]' : '[data-drawer-open]:not([data-drawer-src])';
        const key = entry.remote ? 'data-drawer-src' : 'data-drawer-open';
        for (const opener of document.querySelectorAll<HTMLElement>(selector)) {
            if (opener.getAttribute(key) === entry.identity && !opener.matches(':disabled, [aria-disabled="true"]')) return opener;
        }
        return null;
    }

    function notifyInvalid() {
        document.dispatchEvent(new CustomEvent('wbui:drawer-invalid'));
        if (typeof WBUI.toast === 'function') WBUI.toast(INVALID, { type: 'error', duration: 6000 });
    }

    function clearInvalid() {
        if (!drawer.hidden) finishClose(true);
        if (canHistory()) writeState(null, clearURL(), true);
        notifyInvalid();
    }

    function discard() {
        loading?.controller.abort();
        loading = null;
    }

    function validSource(action: string | null): action is string {
        return !!action && /^\/(?![/\\])/.test(action) && !/[\r\n\t]/.test(action);
    }

    // 初次打开和抽屉内的下一步共享一个请求槽。后者只在成功后替换内容。
    async function load(action: string, retryStep?: () => void) {
        if (!validSource(action) || !WBUI.writeBase) { notifyInvalid(); return; }
        if (loading?.action === action) return;
        discard();
        const controller = new AbortController();
        loading = {action, controller};
        const target = body;
        const status = drawer.querySelector<HTMLElement>(':scope > [data-write-status]');
        if (status) {
            status.hidden = true;
            status.replaceChildren();
        }
        try {
            const ok = await WBUI.writeBase.request({method:'GET', action, target, signal:controller.signal});
            if (!ok && !controller.signal.aborted && target === body && status && !status.hidden) {
                const retry = document.createElement('button');
                retry.type = 'button';
                retry.className = 'btn btn-sm';
                retry.setAttribute('data-drawer-retry', '');
                retry.textContent = document.querySelector('[data-request-progress]')?.getAttribute('data-retry') || (uiWords?.ufRetry || '重试');
                // 表单重试必须重新经过原生校验并采集最新输入。
                retry.addEventListener('click', retryStep || (() => { void load(action); }));
                status.append(retry);
            }
        } finally {
            if (loading?.controller === controller) loading = null;
        }
    }

    function resetBody() {
        // 每次打开和关闭都换掉目标实例，旧 GET 即使返回也不能命中新一轮抽屉。
        var next = body.cloneNode(false) as HTMLElement;
        next.removeAttribute('aria-busy');
        body.replaceWith(next);
        body = next;
        var status = drawer.querySelector('[data-write-status]') as HTMLElement | null;
        if (status) {
            status.replaceChildren();
            status.hidden = true;
            status.removeAttribute('data-tone');
        }
    }

    function focusableElements(): HTMLElement[] {
        return Array.prototype.filter.call(drawer.querySelectorAll(
            'a[href], button, input:not([type=hidden]), select, textarea, [tabindex], [contenteditable=true]'
        ), function (el: Element) {
            // 非表单控件没有 disabled 属性，读取结果为 undefined，保持原有的真值判断。
            var item = el as HTMLElement & { disabled?: boolean };
            return !item.disabled && item.tabIndex >= 0 && !item.closest('[hidden], [inert]') && item.getClientRects().length > 0;
        }) as HTMLElement[];
    }

    function requestScan(el: Element) {
        document.dispatchEvent(new CustomEvent('wb:rescan', { detail: { el: el } }));
    }

    function activateDrawer(tplSel: string | null) {
        body.removeAttribute('aria-busy');
        // 先增强再聚焦，避免焦点留在视觉隐藏的原生 select 上。
        if (WBUI.scan) WBUI.scan(body);
        document.dispatchEvent(new CustomEvent('wbui:drawer-open', { detail: { body: body, template: tplSel } }));
        var first = focusableElements().find(function (el) { return body.contains(el); });
        (first || drawer).focus();
    }

    function openDrawer(opener: HTMLElement, opts?: DrawerOpenOptions) {
        opts = opts || {};
        var remote = opener.hasAttribute('data-drawer-src');
        var tplSel = opener.getAttribute('data-drawer-open');
        var tpl: HTMLTemplateElement | null = null;
        if (!remote && tplSel) {
            // 模板选择器可能随页面改版失效；querySelector 抛错不能中断整个点击。
            try { tpl = document.querySelector(tplSel) as HTMLTemplateElement | null; } catch (error) { tpl = null; }
        }
        if (!tpl?.content && !remote) {
            notifyInvalid();
            return;
        }
        // 远程入口的标识必须完整（path + query），否则刷新恢复会打开错误的记录。
        return remote ? openRemote(opener, opts) : openLocal(opener, tpl, tplSel, opts);
    }

    function openRemote(opener: HTMLElement, opts: DrawerOpenOptions) {
        var identity = opener.getAttribute('data-drawer-src');
        if (!validSource(identity) || !WBUI.writeBase) { notifyInvalid(); return; }
        if (current?.remote && current.identity === identity && loading?.action === identity) return;
        commit(opener, identity, true, opts);
        drawer.focus();
        void load(identity);
    }

    function openLocal(opener: HTMLElement, tpl: HTMLTemplateElement | null, tplSel: string | null, opts: DrawerOpenOptions) {
        if (!tplSel) { notifyInvalid(); return; }
        commit(opener, tplSel, false, opts);
        // commit 已重置目标；本地模板必须随这一轮实例一起注入。
        body.appendChild(tpl!.content.cloneNode(true));
        requestScan(body);
        activateDrawer(tplSel);
    }

    function commit(opener: HTMLElement, identity: string, remote: boolean, opts: DrawerOpenOptions) {
        discard();
        var wasHidden = drawer.hidden || drawer.hasAttribute('data-closing');
        if (wasHidden) returnFocus = document.activeElement as HTMLElement | null;
        resetBody();
        setTitle(opener);
        setSize(opener);
        var state = drawerState();
        // 历史前进后退或直达恢复都不再写历史，只让界面与当前落点一致。
        var mode: 'none' | 'push' | 'replace' = popping ? 'none' : (opts.history || (wasHidden ? 'push' : 'replace'));
        // 条目来源决定关闭方式：push 的条目可后退，直达/替换来的条目只能原地清除。
        var pushed = mode === 'push' ? true
            : (mode === 'replace' ? (state ? !!state.pushed : !!(current && current.pushed)) : !!state);
        current = { identity: identity, remote: remote, pushed: pushed };
        if (mode !== 'none' && canHistory()) {
            // 抽屉已开时切换内容原地替换，后退回到打开抽屉之前，而不是上一个抽屉。
            writeState({ identity: identity, remote: remote, pushed: pushed },
                drawerURL(identity, remote), mode === 'replace');
        }
        showDrawer();
    }

    function setTitle(opener: HTMLElement) {
        if (titleEl) titleEl.textContent = opener.getAttribute('data-drawer-title') || '';
    }

    // 抽屉宽度由发起处声明：data-drawer-size="wide" 走宽抽屉（明细表 / 分栏表单），
    // 其余保持基座默认宽度。外壳是全局唯一实例，每次打开都要重设，不能遗留上一条的宽度。
    function setSize(opener: HTMLElement) {
        var size = (opener.getAttribute('data-drawer-size') || '').trim();
        if (size === 'wide') drawer.setAttribute('data-drawer-size', 'wide');
        else drawer.removeAttribute('data-drawer-size');
    }

    function showDrawer() {
        if (WBUI.motion) {
            WBUI.motion.cancel(drawer);
            WBUI.motion.cancel(mask);
        }
        var wasHidden = drawer.hidden || inertSiblings.length === 0;
        drawer.hidden = false;
        drawer.setAttribute('aria-hidden', 'false');
        drawer.setAttribute('data-state', 'open');
        if (WBUI.layer) {
            WBUI.layer.push('wb-drawer', {
                element: drawer,
                trigger: returnFocus,
                closeOnOutside: false,
                closeOnEscape: true,
                restoreFocus: false,
                onDismiss: function () { closeDrawer(); }
            });
        }
        if (wasHidden) {
            Array.prototype.forEach.call(drawer.parentElement!.children, function (el: Element) {
                var sibling = el as HTMLElement;
                if (sibling !== drawer && sibling !== mask && !sibling.inert && !sibling.matches('script, style, link, template')) {
                    sibling.inert = true;
                    inertSiblings.push(sibling);
                }
            });
        }
        mask.hidden = false;
        document.body.classList.add('drawer-open');
    }

    // 用户主动关闭（按钮/遮罩/Esc/写成功）与历史前进后退的落点分流。
    // opts.immediate：写成功这类随后可能 reload/navigate 的路径必须同步收尾，
    // 否则 reload 会带着尚未回退的抽屉参数重开抽屉。
    function dirtyFormInsideDrawer(): HTMLFormElement | null {
        if (!drawer || !WBUI.dirty) return null;
        var forms = drawer.querySelectorAll<HTMLFormElement>('form[data-dirty-guard]');
        for (var i = 0; i < forms.length; i++) {
            if (WBUI.dirty.of(forms[i])) return forms[i];
        }
        return null;
    }

    function closeDrawer(opts?: DrawerCloseOptions) {
        if (!drawer || drawer.hidden) return;
        var immediate = !!(opts && opts.immediate);
        if (!immediate) {
            var dirtyForm = dirtyFormInsideDrawer();
            if (dirtyForm && WBUI.confirm) {
                // WBUI.layer 在回调 onDismiss 前已弹出 wb-drawer；此处先重新压栈，确保确认框取消后抽屉仍可被 Esc 关闭。
                if (WBUI.layer) {
                    WBUI.layer.push('wb-drawer', {
                        element: drawer,
                        trigger: returnFocus,
                        closeOnOutside: false,
                        closeOnEscape: true,
                        restoreFocus: false,
                        onDismiss: function () { closeDrawer(); }
                    });
                }
                var message = dirtyForm.getAttribute('data-dirty-guard-message') || (uiWords?.uiCloseDirty || '有未保存的改动，确定关闭？');
                WBUI.confirm(message, function () {
                    if (WBUI.dirty) WBUI.dirty.clear(dirtyForm);
                    closeDrawerNow(opts);
                }, { title: (uiWords?.uiUnsaved || '未保存的改动'), ok: (uiWords?.uiDiscardClose || '放弃改动并关闭'), danger: true });
                return;
            }
        }
        closeDrawerNow(opts);
    }

    function closeDrawerNow(opts?: DrawerCloseOptions) {
        if (!drawer || drawer.hidden) return;
        var immediate = !!(opts && opts.immediate);
        if (drawer.hasAttribute('data-closing') && !immediate) return;
        // 等待 popstate 收尾期间，普通关闭不得再退一层；写成功的同步收尾必须放行。
        if (pendingBack && !immediate) return;
        var entry = drawerState();
        // 本页 push 的条目：回退一步消除自建条目，随后由 popstate 收尾界面与焦点；
        // 不在这里先关，否则浏览器回退时的聚焦恢复会被抽屉的焦点归还覆盖。
        if (!immediate && canHistory() && entry && entry.pushed && !popping) {
            // 只回退一次；重复的关闭入口（按钮 + Esc）不得再退一层。
            discard();
            pendingBack = true;
            historyApi.back();
            return;
        }
        // 直达抽屉 URL（或来自旧条目的恢复）：原地清除参数，绝不离站。
        if (canHistory() && !popping) writeState(null, clearURL(), true);
        finishClose(immediate);
    }

    function finishClose(immediate?: boolean) {
        if (!drawer || drawer.hidden) return;
        if (drawer.hasAttribute('data-closing') && !immediate) return;
        discard();
        current = null;
        inertSiblings.forEach(function (el) { el.inert = false; });
        inertSiblings = [];
        if (returnFocus && returnFocus.isConnected) returnFocus.focus();
        returnFocus = null;
        drawer.setAttribute('aria-hidden', 'true');
        drawer.setAttribute('data-state', 'closed');
        if (WBUI.layer) { WBUI.layer.pop('wb-drawer'); }
        document.body.classList.remove('drawer-open');
        var completeHide = function () {
            resetBody();
            drawer.hidden = true;
            mask.hidden = true;
            mask.removeAttribute('data-closing');
            document.dispatchEvent(new CustomEvent('wbui:drawer-close'));
        };
        if (!immediate && WBUI.motion && !WBUI.motion.prefersReduced() &&
            typeof WBUI.transitionTime === 'function' && WBUI.transitionTime(drawer) > 0) {
            mask.setAttribute('data-closing', '');
            WBUI.motion.close(drawer, completeHide);
            return;
        }
        if (WBUI.motion) {
            WBUI.motion.cancel(drawer);
            WBUI.motion.cancel(mask);
        }
        completeHide();
    }

    // 恢复只能使用当前页面授权后真实存在的入口，URL 参数不直接参与请求。
    function restoreFrom(entry: DrawerEntry) {
        var opener = findOpener(entry);
        if (!opener || (entry.remote && !validSource(entry.identity || null))) { clearInvalid(); return; }
        if (!drawer.hidden && current && current.identity === entry.identity) return;
        openDrawer(opener, {history:'none'});
    }

    // 回退收尾后再重放打开：不能直接提交新抽屉，否则随后的 popstate 会把新条目关掉。
    function reopenQueued(queued: PendingOpen | null) {
        if (!queued || !queued.opener) return;
        var opener = queued.opener;
        if (opener.isConnected) {
            openDrawer(opener, queued.opts);
            return;
        }
        var remote = opener.hasAttribute('data-drawer-src');
        if (remote) {
            var found = findOpener({ identity: opener.getAttribute('data-drawer-src'), remote: true });
            if (found) { openDrawer(found, queued.opts); return; }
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
            else if (!drawer.hidden && !drawer.hasAttribute('data-closing')) finishClose();
        } finally { popping = false; }
        if (queued) setTimeout(function () { reopenQueued(queued); }, 0);
    }

    function restoreOnLoad() {
        if (!drawer.hidden && !drawer.hasAttribute('data-closing')) return;
        var entry = drawerState() || restoreEntry();
        // 等页面控件注册完成后再恢复，确保首次聚焦落在增强后的控件上。
        if (entry) {
            var restored = entry;
            setTimeout(function () { if (drawer.hidden || drawer.hasAttribute('data-closing')) restoreFrom(restored); }, 0);
        }
    }

    WBUI.register(function () {
        var el = document.querySelector('[data-drawer]');
        var mk = document.querySelector('[data-drawer-mask]');
        if (!el || !mk || !el.querySelector('[data-drawer-body]')) return;
        if (!WBUI.markOnce(el as HTMLElement, 'Drawer')) return;
        drawer = el as HTMLElement;
        mask = mk as HTMLElement;
        body = drawer.querySelector('[data-drawer-body]') as HTMLElement;
        titleEl = drawer.querySelector('[data-drawer-title]') as HTMLElement | null;
        drawer.setAttribute('role', 'dialog');
        drawer.setAttribute('aria-modal', 'true');
        drawer.setAttribute('tabindex', '-1');
        if (titleEl) {
            if (!titleEl.id) titleEl.id = 'wbui-drawer-title';
            drawer.setAttribute('aria-labelledby', titleEl.id);
        }

        // 委托处理动态插入的入口和抽屉内切换。
        document.addEventListener('click', function (e) {
            var target = e.target as Element;
            var opener = target.closest('[data-drawer-open]') as HTMLElement | null;
            if (!opener) {
                const step = target.closest('button[data-drawer-src]');
                if (step && body.contains(step) && current && !pendingBack) {
                    e.preventDefault();
                    void load(step.getAttribute('data-drawer-src') || '');
                }
                return;
            }
            // 关闭回退尚未收尾：先排队，等 popstate 稳定后再重放；现在提交会被回退关掉。
            if (pendingBack) {
                pendingOpen = { opener: opener, opts: {} };
                e.preventDefault();
                e.stopImmediatePropagation();
                return;
            }
            e.preventDefault();
            openDrawer(opener);
        }, true);
        document.addEventListener('submit', function (e) {
            const form = e.target;
            if (e.defaultPrevented || !(form instanceof HTMLFormElement) ||
                !form.hasAttribute('data-drawer-step') || !body.contains(form)) return;
            e.preventDefault();
            if (!current || pendingBack || loading) return;
            const action = form.getAttribute('action');
            if ((form.getAttribute('method') || 'get').toLowerCase() !== 'get' || !validSource(action)) { notifyInvalid(); return; }
            const url = new URL(action, document.baseURI);
            const data = new FormData(form, e.submitter);
            for (const [key, value] of data) {
                if (typeof value !== 'string' || key === 'csrf_token') continue;
                url.searchParams.append(key, value);
            }
            const buttons = Array.from(form.querySelectorAll<HTMLButtonElement>('button:enabled'));
            buttons.forEach(button => { button.disabled = true; });
            const submitter = e.submitter;
            void load(url.pathname + url.search, () => {
                if (!body.contains(form)) return;
                if (submitter && (!form.contains(submitter) || submitter.matches(':disabled'))) return;
                form.requestSubmit(submitter || undefined);
            }).finally(() => {
                buttons.forEach(button => { button.disabled = false; });
            });
        });
        if (global.addEventListener) global.addEventListener('popstate', onPopState);
        if (WBUI.ready) WBUI.ready(restoreOnLoad);
        document.addEventListener('click', function (e) {
            var target = e.target as Element;
            if (target.closest('[data-drawer-close]') || target === mask) {
                e.preventDefault();
                closeDrawer();
            }
        });
        document.addEventListener('wb:content-ready', function (e) {
            if (!drawer.hidden && !drawer.hasAttribute('data-closing') && (e as CustomEvent<WBRescanDetail>).detail.el === body) activateDrawer(null);
        });
        document.addEventListener('keydown', function (e) {
            if (drawer.hidden || drawer.hasAttribute('data-closing') || e.defaultPrevented) return;
            if (e.key === 'Escape') {
                if (WBUI.layer && !WBUI.layer.isTop('wb-drawer')) return;
                e.preventDefault();
                closeDrawer();
                return;
            }
            if (e.key !== 'Tab') return;
            var fields = focusableElements();
            var first = fields[0], last = fields[fields.length - 1];
            if (!first) { e.preventDefault(); drawer.focus(); return; }
            if (e.shiftKey && (document.activeElement === first || !fields.includes(document.activeElement as HTMLElement))) {
                e.preventDefault(); last.focus();
            } else if (!e.shiftKey && (document.activeElement === last || !fields.includes(document.activeElement as HTMLElement))) {
                e.preventDefault(); first.focus();
            }
        });
    });

    WBUI.closeDrawer = closeDrawer;
})(window as WBUIGlobalHost);
