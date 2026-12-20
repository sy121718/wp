/* ui/wp-htmx — 控件层与 HTMX 之间唯一的协议层（T54-B 收口）。
 *
 * 合并前它分成两个文件：htmx-bridge（控件广播 wb:rescan → htmx.process，
 * 以及交换后就绪通知）与 write-base（写请求基座：CSRF、响应校验、错误区、
 * 成功动作）。分成两个的理由是「层次不同」，但两者本来就是同一件事的两端：
 * 都在描述「请求怎么发、响应怎么判、控件怎么被认领」，而且必须同进同退
 * （关掉 htmx 的 history、认领新 DOM、判定迟到响应）。
 *
 * 现在一个文件承载协议层，对外仍是两件能力：
 *   · WBUI.writeBase —— 写请求基座（htmx 扩展名仍叫 "write-base"，它是协议标识
 *     不是文件名；模板侧不写 hx-ext，改名没有收益，故保持）；
 *   · 传输层桥：包一层 htmx.process / 关闭 history / 广播 wb:content-ready。
 *
 * 控件依旧不得直接调 htmx API（scripts/check-controls-no-htmx.sh 守这条）：
 * 它们只广播 wb:rescan，由本文件翻译成传输层调用。
 */
(function () {
    'use strict';
    var global = window as WBUIGlobalHost;
    var ui = (global.WBUI = (global.WBUI as WBUIRuntime | undefined) || ({} as WBUIRuntime));
    if (ui.writeBase) return;

    // HTMX 请求描述：本文件读取的字段（headers 由基座直接改写）。
    interface WriteRequest {
        form?: HTMLFormElement | null;
        submitter?: HTMLElement | null;
        headers: Record<string, string>;
        method: string;
        action: string;
        body?: BodyInit | null;
        timeout?: number | null;
        redirect?: string;
    }

    // HTMX 响应描述：原生 Response 与协议头。
    interface WriteResponse {
        headers: Headers;
        raw: Response;
    }

    // HTMX 请求上下文：请求、响应、交换目标与响应指令容器。
    interface WriteCtx {
        request: WriteRequest;
        response: WriteResponse;
        target?: Element;
        text?: string;
        hx?: Record<string, unknown>;
        [key: string]: unknown;
    }

    // 单次写请求的状态：归属、错误区、代数与成功动作。
    interface WriteState {
        owner: Element;
        submitter: Element | null;
        target?: Element;
        errorBox: Element | null;
        write?: boolean;
        scope?: Element;
        error?: string;
        visitor?: boolean;
        session?: WBSiteSessionApi | null;
        csrfToken?: string;
        generation?: number;
        successDetail?: Record<string, unknown>;
        successMessage?: string;
        widgetID?: string;
        widgetSwap?: string;
        widgetParent?: Element | null;
        widgetNext?: Node | null;
        widgetAttrs?: Record<string, string>;
        next?: string;
        started?: boolean;
        accepted?: boolean;
        done?: boolean;
    }

    // HTMX 扩展事件的 detail：只声明本文件读取的 ctx。
    interface WriteDetail {
        ctx: WriteCtx;
    }

    var requests = new WeakMap<object, WriteState>();
    var generations = new WeakMap<Element, number>();
    var active = new WeakMap<Element, number>();
    var builders: Record<string, (owner: Element, submitter: Element | null) => unknown> = Object.create(null);

    function attr(state: WriteState, name: string): string {
        if (state.submitter?.hasAttribute(name)) return state.submitter.getAttribute(name) || '';
        return state.owner.getAttribute(name) || '';
    }

    function hasAttr(state: WriteState, name: string): boolean {
        return !!state.submitter?.hasAttribute(name) || state.owner.hasAttribute(name);
    }

    function statusOf(owner: Element): Element | null {
        // 隐藏表单（.hidden-form）里的错误区跟着表单一起不可见：把业务错误写进去
        // 等于什么都没提示，还会让 fail() 误以为已有失败出口而跳过 toast。
        // 这类 action-only 表单交给基座 toast 兜底，保证 4xx 的真实文案对用户可见。
        var hostForm = owner.closest?.('form');
        if (owner.classList?.contains('hidden-form') || hostForm?.classList?.contains('hidden-form')) return null;
        var own = owner.querySelector('[data-write-status]');
        if (own) return own;
        var host = owner.closest('[data-write-host]');
        if (!host) return null;
        // 宿主错误区不能借用其他表单、嵌套宿主或懒加载业务组件内的区域；不猜测多个候选的归属。
        var boxes = Array.from(host.querySelectorAll('[data-write-status]')).filter(function (box) {
            return !box.closest('form') && !box.closest('[data-widget]') && box.closest('[data-write-host]') === host;
        });
        return boxes.length === 1 ? boxes[0] : null;
    }

    function widgetOf(state: WriteState): Element | null {
        if (state.write) return null;
        if (state.owner.matches?.('[data-widget]')) return state.owner;
        if (state.target?.matches?.('[data-widget]')) return state.target;
        return null;
    }

    function setWidgetState(widget: Element, mode: 'loading' | 'ready' | 'error'): void {
        widget.setAttribute('data-widget-state', mode);
        if (mode === 'ready' || mode === 'error') {
            widget.setAttribute('data-widget-loaded', '1');
        }
        var skeletons = widget.querySelectorAll ? widget.querySelectorAll('[data-slot="skeleton"]') : [];
        for (var i = 0; i < skeletons.length; i++) {
            (skeletons[i] as HTMLElement).hidden = mode !== 'loading';
        }
        var errWrap = widget.querySelector ? widget.querySelector('[data-widget-error]') as HTMLElement | null : null;
        if (errWrap) errWrap.hidden = mode !== 'error';
    }

    function stale(state: WriteState): boolean {
        return !state.owner.isConnected || generations.get(state.scope as Element) !== state.generation ||
            (!!state.target && !state.target.isConnected);
    }

    function toast(message: string): void {
        if (typeof ui.toast === 'function') ui.toast(message, { type: 'error', duration: 6000 });
    }

    function focusFirstInvalid(root: ParentNode | null | undefined): void {
        if (!root || typeof (root as Element).querySelector !== 'function') return;
        var invalid = (root as Element).querySelector('[aria-invalid="true"]:not(:disabled)') as HTMLElement | null;
        if (invalid && typeof invalid.focus === 'function') invalid.focus();
    }

    function fail(state: WriteState, message: string, fragment?: Element | DocumentFragment | null): void {
        if (state.done || stale(state)) return;
        state.done = true;
        var widget = widgetOf(state);
        if (widget) setWidgetState(widget, 'error');
        var box = state.errorBox;
        if (!box && widget && state.target) {
            // 后续刷新失败时，若 innerHTML 已替换掉初始骨架与 [data-widget-error]，
            // 在目标区内渲染可重试错误块，避免旧数据滞留且无重试入口。
            var bar = document.querySelector('[data-hx-progress]');
            var retryLabel = (bar && bar.getAttribute('data-retry')) || '重试';
            var errPanel = document.createElement('div');
            errPanel.className = 'ui-error-panel';
            errPanel.setAttribute('data-ui-error', '');
            errPanel.setAttribute('data-hx-partial-error', '');
            errPanel.setAttribute('role', 'alert');
            var msgNode = document.createElement('span');
            if (fragment) msgNode.appendChild(fragment);
            else msgNode.textContent = message;
            var retryBtn = document.createElement('button');
            retryBtn.type = 'button';
            retryBtn.className = 'btn btn-sm';
            retryBtn.setAttribute('data-hx-retry', '');
            retryBtn.setAttribute('data-widget-retry', '');
            retryBtn.textContent = retryLabel;
            errPanel.appendChild(msgNode);
            errPanel.appendChild(retryBtn);
            state.target.replaceChildren(errPanel);
            return;
        }
        if (box) {
            if (fragment) box.replaceChildren(fragment);
            else box.textContent = message;
            (box as HTMLElement).hidden = false;
            box.setAttribute('data-tone', 'error');
            if (box.hasAttribute('data-write-status')) box.setAttribute('role', 'alert');
            if (!widget && typeof (box as HTMLElement).scrollIntoView === 'function') {
                (box as HTMLElement).scrollIntoView({ behavior: 'smooth', block: 'nearest' });
            }
        }
        // 服务端已回填 aria-invalid 的字段优先获得焦点，键盘用户可直接修正。
        focusFirstInvalid(state.owner);
        if (fragment) focusFirstInvalid(fragment as unknown as ParentNode);
        // 业务错误已有 Jet 错误区；传输/协议异常或缺失错误区才使用通用提示。
        // 没有错误区但拿到了 Jet 错误片段时，片段里的文案才是真实业务错误
        // （如「该分类下还有子分类」），优先于通用的「请求失败，请重试」。
        // 独立懒加载组件（[data-widget]）已有内联错误区与重试按钮时不再弹出重复全局 toast。
        if ((!fragment || !box) && !(widget && box)) {
            var detail = fragment ? ((fragment as Element).textContent || '').trim() : '';
            toast(detail || message);
        }
    }

    function successTextOf(fragment: DocumentFragment): string {
        if (!fragment || typeof fragment.querySelector !== 'function') return '';
        var status = fragment.querySelector('[role="status"]');
        var text = status ? (status.textContent || '').trim() : '';
        return text && text.length <= 120 ? text : '';
    }

    function fragmentOf(text: string | undefined): DocumentFragment | null {
        if (!text?.trim() || /<!doctype\b|<\/?(?:html|head|body)\b/i.test(text)) return null;
        var template = document.createElement('template');
        template.innerHTML = text;
        return template.content;
    }

    function errorOf(fragment: DocumentFragment): Element | null {
        var root = fragment.firstElementChild;
        if (!root || fragment.children.length !== 1 || !root.matches('[data-ui-error][role="alert"]')) return null;
        // 错误模板是静态事实展示，不接受脚本、表单或跨区域交换指令。
        for (var node of [root, ...root.querySelectorAll('*')]) {
            if (/^(SCRIPT|STYLE|LINK|META|IFRAME|OBJECT|EMBED|FORM|INPUT|BUTTON|SELECT|TEXTAREA|TEMPLATE)$/.test(node.tagName) || node.tagName.startsWith('HX-')) return null;
            for (var attribute of node.attributes) {
                if (/^(hx-|data-hx-|on)/i.test(attribute.name)) return null;
            }
        }
        return root;
    }

    function drawerFragmentOf(fragment: DocumentFragment): boolean {
        var root = fragment.firstElementChild;
        if (!root || fragment.children.length !== 1 || !root.matches('[data-drawer-fragment]')) return false;
        if (!root.matches('[data-drawer-readonly], form') && !root.querySelector('form')) return false;
        // 抽屉只接纳显式声明的单根片段；拒绝活动内容与外站表单/资源。
        for (var node of [root, ...root.querySelectorAll('*')]) {
            if (/^(SCRIPT|STYLE|LINK|META|BASE|IFRAME|OBJECT|EMBED|SVG|MATH|TEMPLATE|NOSCRIPT)$/.test(node.tagName) || node.tagName.startsWith('HX-')) return false;
            for (var attribute of node.attributes) {
                if (/^on/i.test(attribute.name) || /^(srcdoc|formaction|is)$/i.test(attribute.name)) return false;
                if (/^(href|src|action|xlink:href|(?:data-)?hx-(?:get|post|put|patch|delete))$/i.test(attribute.name)) {
                    var url = new URL(attribute.value, document.baseURI);
                    if (!/^https?:$/.test(url.protocol) || url.origin !== location.origin || url.username || url.password) return false;
                }
            }
        }
        return true;
    }

    function nextURL(state: WriteState, fragment: DocumentFragment): string {
        // 去向在提交前已知时由发起表单直接声明；返回片段只负责携带
        // 依赖保存后事实（如新实体 ID）的链接。
        var direct = attr(state, 'data-write-next');
        if (direct) {
            var target = new URL(direct, document.baseURI);
            if (target.origin !== location.origin) throw new Error('成功导航必须使用本站链接');
            return target.href;
        }
        var selector = attr(state, 'data-write-nav');
        if (!selector) return '';
        var link = fragment.querySelector(selector);
        if (!link?.matches('a[href]')) throw new Error('成功响应缺少声明的下一步链接');
        var url = new URL(link.getAttribute('href') as string, document.baseURI);
        if (url.origin !== location.origin) throw new Error('成功导航必须使用本站链接');
        return url.href;
    }

    function succeed(state: WriteState, ctx: WriteCtx): void {
        if (state.done || generations.get(state.scope as Element) !== state.generation) return;
        state.done = true;
        if (state.errorBox?.isConnected) {
            state.errorBox.replaceChildren();
            (state.errorBox as HTMLElement).hidden = true;
            state.errorBox.removeAttribute('data-tone');
            if (state.errorBox.hasAttribute('data-write-status')) state.errorBox.setAttribute('role', 'status');
        }
        if (!state.write) return;
        var eventTarget: Element | Document = state.owner.isConnected ? state.owner : document;
        eventTarget.dispatchEvent(new CustomEvent('write:success', {
            bubbles: true, detail: { ...state.successDetail, owner: state.owner, ctx: ctx }
        }));
        var close = attr(state, 'data-write-close');
        if (close) {
            var panel = document.querySelector(close) as HTMLElement | null;
            // 成功动作常紧跟 reload/navigate：抽屉必须同步收尾并清掉 URL 参数。
            if (panel?.matches('[data-drawer]') && typeof ui.closeDrawer === 'function') ui.closeDrawer({ immediate: true });
            else if (panel) {
                panel.hidden = true;
                panel.dispatchEvent(new CustomEvent('wbui:drawer-close', { bubbles: true }));
            }
        }
        var willLeave = !!(state.next || hasAttr(state, 'data-write-reload'));
        var toastApi = ui.toast as WBToastApi | undefined;
        var flashMsg = state.successMessage || (willLeave && typeof toastApi?.flash === 'function' ? '操作成功' : '');
        if (willLeave) {
            if (flashMsg && typeof toastApi?.flash === 'function') toastApi.flash(flashMsg, { type: 'success' });
        } else if (state.successMessage && typeof toastApi === 'function') {
            toastApi(state.successMessage, { type: 'success' });
        }
        if (state.next) window.location.assign(state.next);
        else if (hasAttr(state, 'data-write-reload')) window.location.reload();
    }

    htmx.registerExtension('write-base', {
        htmx_config_request: function (elt: Element, detail: WriteDetail) {
            var ctx = detail.ctx;
            var request = ctx.request;
            var owner: Element = request.form || (elt as HTMLFormElement).form || elt.closest('form') || elt;
            var submitter = request.submitter || (elt !== owner ? elt : null);
            var state: WriteState = { owner: owner, submitter: submitter, target: ctx.target, errorBox: statusOf(owner) };
            var unsafe = !/^(GET|HEAD|OPTIONS)$/i.test(request.method);
            if (unsafe && !hasAttr(state, 'data-write')) return;
            state.write = unsafe;
            // 抽屉入口在外壳之外，错误区仍由目标所在的 Jet 宿主明确提供。
            if (!unsafe && state.target?.matches('[data-drawer-body]')) state.errorBox = statusOf(state.target);
            // 迟到判定按**目标区域**，不按表单：同一块区域可以有几个不同表单在写
            // （工作台的页面设置与「设置访问密码」就是两个表单写同一个面板）。
            // 按表单隔离时，慢的旧响应会把快的新结果覆盖掉，用户看到的是过期面板。
            // 目标未声明时退回表单自身（与只提交、不换区域的行为一致）。
            state.scope = ctx.target || owner;
            requests.set(ctx, state);
            request.headers.Accept = 'text/html';
            request.redirect = 'error';
            var url = new URL(request.action, document.baseURI);
            if (url.origin !== location.origin) state.error = '界面请求必须使用本站端点';
            if (!unsafe) return;
            if (global.WPSitePreview?.active) state.error = '模拟预览：不会提交真实数据，请在发布页面中操作。';
            var session = attr(state, 'data-write-session');
            state.visitor = session === 'visitor';
            if (session && session !== 'visitor') state.error = '未知的写请求会话类型';
            state.session = state.visitor ? global.WPSiteSession : null;
            var token = state.visitor ? state.session?.csrfToken :
                owner.querySelector<HTMLInputElement>('[name="csrf_token"]')?.value || document.querySelector<HTMLMetaElement>('meta[name="csrf-token"]')?.content;
            state.csrfToken = token;
            if (!token) state.error = state.visitor ? '访客会话尚未就绪，请稍后重试' : '缺少 CSRF 令牌，请刷新页面';
            else request.headers['X-CSRF-Token'] = token;
        },
        htmx_before_request: function (_elt: Element, detail: WriteDetail) {
            var ctx = detail.ctx;
            var state = requests.get(ctx);
            if (!state) return;
            state.generation = (generations.get(state.scope as Element) || 0) + 1;
            generations.set(state.scope as Element, state.generation);
            if (state.error) throw new Error(state.error);
            var name = state.write && attr(state, 'data-write-builder');
            if (name) {
                if (!builders[name]) throw new Error('未注册的业务对象提供器: ' + name);
                var payload = builders[name](state.owner, state.submitter);
                if (!payload || typeof payload !== 'object' || Array.isArray(payload) || typeof (payload as { then?: unknown }).then === 'function') throw new Error('业务对象提供器必须返回对象');
                ctx.request.body = JSON.stringify(payload);
                ctx.request.headers['Content-Type'] = 'application/json';
            }
            // 后台成功确认按提交时的值比对，multipart 不复制文件；访客只通知成功，不留正文快照。
            if (state.write && !state.visitor) {
                var body = ctx.request.body;
                state.successDetail = {
                    requestBody: body instanceof URLSearchParams ? body.toString() :
                        typeof body === 'string' ? body : undefined
                };
            }
            if (ctx.request.timeout == null && !htmx.config.defaultTimeout) ctx.request.timeout = 30000;
            state.started = true;
            active.set(state.owner, (active.get(state.owner) || 0) + 1);
            state.owner.setAttribute('aria-busy', 'true');
            var widget = widgetOf(state);
            if (widget) {
                state.widgetSwap = (widget.getAttribute('hx-swap') || '').trim();
                if (state.widgetSwap.startsWith('outerHTML')) {
                    state.widgetID = widget.id || '';
                    state.widgetParent = widget.parentElement;
                    state.widgetNext = widget.nextSibling;
                    var keep: Record<string, string> = {};
                    var attrNames = ['hx-get', 'hx-include', 'hx-trigger', 'hx-sync', 'hx-target', 'hx-swap', 'data-widget-trigger'];
                    for (var ai = 0; ai < attrNames.length; ai++) {
                        var k = attrNames[ai];
                        var v = widget.getAttribute(k);
                        if (v === null || v === '') continue;
                        if (k === 'hx-trigger') {
                            // outerHTML 替换后不得延续首载触发器（load/revealed/intersect/wb:widget-load），
                            // 否则 wb:rescan 会重新触发首载造成无限请求循环；仅保留重试/联动触发。
                            var keptTriggers = v.split(',').map(function (s) { return s.trim(); }).filter(function (s) {
                                return s !== '' && !/^(load|revealed|intersect|wb:widget-load)(\s|$)/i.test(s);
                            });
                            if (keptTriggers.length > 0) keep[k] = keptTriggers.join(', ');
                            continue;
                        }
                        keep[k] = v;
                    }
                    state.widgetAttrs = keep;
                }
                setWidgetState(widget, 'loading');
                if (state.errorBox) {
                    state.errorBox.replaceChildren();
                    (state.errorBox as HTMLElement).hidden = true;
                    state.errorBox.removeAttribute('data-tone');
                    if (state.errorBox.hasAttribute('data-write-status')) state.errorBox.setAttribute('role', 'status');
                }
            }
        },
        htmx_before_response: function (_elt: Element, detail: WriteDetail) {
            var ctx = detail.ctx;
            var state = requests.get(ctx);
            if (!state) return;
            if (state.visitor && state.session && global.WPSiteSession === state.session) {
                var token = ctx.response.headers.get('X-CSRF-Token');
                // 会话轮换独立于表单代数；迟到响应只能更新发出时仍有效的令牌。
                if (token && state.session.csrfToken === state.csrfToken) state.session.csrfToken = token;
            }
            for (var header of ctx.response.headers.keys()) {
                if (header.toLowerCase().startsWith('hx-')) state.error = '界面响应不得携带后端导航或交换指令头';
            }
            if (ctx.response.raw.redirected) state.error = '界面响应不得重定向';
            // 在读取正文与任何后端导航、trigger、历史更新之前清除响应指令。
            ctx.hx = {};
        },
        htmx_after_request: function (_elt: Element, detail: WriteDetail) {
            var ctx = detail.ctx;
            var state = requests.get(ctx);
            if (!state) return;
            if (stale(state)) return false;
            var html = /^text\/html(?:;|$)/i.test(ctx.response.headers.get('Content-Type') || '');
            var fragment = html && fragmentOf(ctx.text);
            if (state.error || !fragment) {
                fail(state, state.error || '接口未返回有效 HTML 片段');
                return false;
            }
            if (!ctx.response.raw.ok) {
                var error = errorOf(fragment);
                fail(state, '请求失败，请重试', error);
                return false;
            }
            try {
                if (state.target?.matches('[data-drawer-body]') && !drawerFragmentOf(fragment)) {
                    fail(state, '接口未返回有效抽屉片段');
                    return false;
                }
                state.next = state.write ? nextURL(state, fragment) : '';
            }
            catch (error) { fail(state, '接口未返回有效 HTML 片段'); return false; }
            state.successMessage = state.write ? successTextOf(fragment) : '';
            state.accepted = true;
            // 成功交回 HTMX 原生交换，不解释 JSON 或生成界面。
        },
        htmx_before_swap: function (_elt: Element, detail: WriteDetail) {
            var state = requests.get(detail.ctx);
            if (state && (!state.accepted || stale(state))) return false;
        },
        htmx_after_swap: function (_elt: Element, detail: WriteDetail) {
            var state = requests.get(detail.ctx);
            if (!state?.accepted) return;
            var widget = widgetOf(state);
            if (widget) {
                var host: Element | null = null;
                if (widget.isConnected) {
                    host = widget;
                } else if (state.target && state.target.isConnected) {
                    host = state.target;
                } else if (state.widgetID) {
                    host = document.getElementById(state.widgetID);
                } else if (state.widgetParent && state.widgetParent.isConnected) {
                    var cand = state.widgetNext ? state.widgetNext.previousSibling : state.widgetParent.lastChild;
                    while (cand && cand.nodeType !== 1) cand = cand.previousSibling;
                    if (cand && (cand as Element).matches?.('[data-widget]')) host = cand as Element;
                }
                if (host && host.matches('[data-widget]')) {
                    var inherited = false;
                    if (state.widgetAttrs) {
                        for (var ak in state.widgetAttrs) {
                            if (!host.hasAttribute(ak)) {
                                host.setAttribute(ak, state.widgetAttrs[ak]);
                                inherited = true;
                            }
                        }
                    }
                    setWidgetState(host, 'ready');
                    if (inherited) {
                        document.dispatchEvent(new CustomEvent('wb:rescan', { detail: { el: host } }));
                    }
                }
            }
            succeed(state, detail.ctx);
        },
        htmx_error: function (_elt: Element, detail: WriteDetail) {
            var state = detail.ctx && requests.get(detail.ctx);
            if (state) fail(state, state.error || attr(state, 'data-msg-failed') || '请求失败，请重试');
        },
        htmx_finally_request: function (_elt: Element, detail: WriteDetail) {
            var state = requests.get(detail.ctx);
            if (!state?.started) return;
            var count = Math.max(0, (active.get(state.owner) || 1) - 1);
            active.set(state.owner, count);
            if (!count) state.owner.removeAttribute('aria-busy');
        }
    });

    // 运行时只导出 owns / registerPayloadBuilder；globals.d.ts 的 begin / errorBoxOf
    // 是编辑器宿主声明的旧形状，本实现不提供（与既有产物一致）。
    ui.writeBase = {
        owns: function (ctx: unknown) { return !!ctx && requests.has(ctx as object); },
        registerPayloadBuilder: function (name: string, fn: (owner: Element, submitter: Element | null) => unknown) {
            if (!name || typeof fn !== 'function') throw new Error('注册能力需要名称和函数');
            if (Object.prototype.hasOwnProperty.call(builders, name)) throw new Error('能力重复注册: ' + name);
            builders[name] = fn;
        }
    } as unknown as WBWriteBaseApi;

    // 静态编辑器预览也拦截未被 HTMX 认领的原生写提交，不发送真实业务请求。
    document.addEventListener('submit', function (event) {
        // submit 的 target 是提交的表单元素。
        var form = event.target as HTMLFormElement;
        if (global.WPSitePreview?.active && (form.method.toLowerCase() !== 'get' || form.hasAttribute('data-write'))) {
            event.preventDefault();
            var box = statusOf(form);
            if (box) {
                box.textContent = '模拟预览：不会提交真实数据，请在发布页面中操作。';
                (box as HTMLElement).hidden = false;
            }
        }
    }, true);

    // ── 传输层桥（原 ui/htmx-bridge：控件与 htmx 之间唯一的适配点）────────────
    //
    // 控件不 import htmx：任何按能力裁剪脚本的访问面都可能没有 htmx，
    // 那时控件只是「交互不生效」，不该因为 htmx is not defined 整段崩掉。
    function bridgeTransport(): void {
        if (!global.htmx || typeof global.htmx.process !== 'function') { return; }
        var htmx = global.htmx;

        // 页面历史归 drawer.js：本仓不使用 hx-push-url / hx-replace-url，
        // htmx 自带的 traverse 拦截会重新请求整页并 outerSync，冲掉抽屉的落点。
        if ('config' in htmx) { htmx.config.history = false; }

        // 一次只处理一个 el；同一 tick 里的重复请求合并（抽屉 + 模态同时开）。
        var pending: Element[] = [];
        var scheduled = false;

        function flush(): void {
            scheduled = false;
            var batch = pending;
            pending = [];
            batch.forEach(function (el) {
                if (el && el.isConnected !== false) { htmx.process(el); }
            });
        }

        // 传输层交换结束后广播内容就绪，控件无需订阅 HTMX 或调用其 API。
        // outerHTML 替换时旧目标可能已脱离文档或首节点为文本空白，回退取已连接的元素节点或父元素。
        document.addEventListener('htmx:after:swap', function (ev) {
            var detail = (ev as CustomEvent<HTMXAfterSwapDetail>).detail;
            var rawTarget = detail?.ctx?.target;
            var candidate: Node | null | undefined = (rawTarget && rawTarget.isConnected)
                ? rawTarget
                : (detail?.ctx?.sourceElement || (ev.target as Node | null));
            if (candidate && candidate.isConnected && candidate.nodeType !== undefined && candidate.nodeType !== 1) {
                candidate = (candidate as ChildNode).parentElement;
            }
            var el = candidate as Element | null;
            if (el && el.isConnected && (el.nodeType === undefined || el.nodeType === 1)) {
                document.dispatchEvent(new CustomEvent('wb:content-ready', { detail: { el: el } }));
            }
        });

        document.addEventListener('wb:rescan', function (ev) {
            var detail = (ev as CustomEvent<WBRescanDetail>).detail;
            var el = detail && detail.el;
            if (!el) { return; }
            pending.push(el);
            if (!scheduled) {
                scheduled = true;
                // 微任务合并：同一轮里多个控件各广播一次时 htmx 只被调一次。
                Promise.resolve().then(flush);
            }
        });

        // 控件要求作废在途请求（抽屉关闭或切换内容）：只在意图层广播，
        // 由这里翻译成 htmx 在触发元素上的 htmx:abort。
        document.addEventListener('wbui:drawer-discard', function (ev) {
            var detail = (ev as CustomEvent<WBDrawerDiscardDetail>).detail;
            var opener = detail && detail.opener;
            if (!opener || !opener.isConnected) { return; }
            opener.dispatchEvent(new CustomEvent('htmx:abort', { bubbles: false }));
        });
    }

    // ── hx-get 局部刷新统一错误区与重试 ───────────────────────────────────
    // 失败的原请求按触发声明重新执行：load/revealed/自定义事件走 htmx.trigger，
    // 表单提交走 requestSubmit，其余（点击按钮/链接）回退 click()。
    function retryPartialRequest(source: Element): void {
        if (!source || !source.isConnected) return;
        var triggerAttr = (source.getAttribute('hx-trigger') || '').trim();
        var firstSpec = triggerAttr ? triggerAttr.split(',')[0].trim() : '';
        var eventName = '';
        firstSpec.split(/\s+/).forEach(function (token) {
            if (!token || eventName) return;
            if (token.indexOf(':') >= 0) return;
            if (token === 'changed' || token === 'once' || token === 'consume') return;
            eventName = token;
        });
        if (!eventName) {
            if (source instanceof HTMLFormElement) eventName = 'submit';
            else if (source.matches('input, select, textarea')) eventName = 'change';
            else eventName = 'click';
        }
        if (eventName === 'submit' && source instanceof HTMLFormElement) {
            if (typeof source.requestSubmit === 'function') {
                source.requestSubmit();
                return;
            }
        }
        var htmxHost = (window as unknown as { htmx?: { trigger?: (elt: Element, event: string) => void } }).htmx;
        if (eventName !== 'click' && htmxHost && typeof htmxHost.trigger === 'function') {
            try {
                htmxHost.trigger(source, eventName);
                return;
            } catch (_e) { /* 回退到 click */ }
        }
        if (typeof (source as HTMLElement).click === 'function') {
            (source as HTMLElement).click();
        }
    }

    // 失败的局部请求在目标区渲染统一的 role=alert 错误块，提供「重试」按钮重新触发原请求。
    function partialErrorPanel(e: Event, kind: string): void {
        var detail = (e as CustomEvent<{ ctx?: Record<string, unknown> } | undefined>).detail;
        var ctx = (detail && detail.ctx) || {};
        if (ui.writeBase && typeof ui.writeBase.owns === 'function' && ui.writeBase.owns(ctx)) return;
        var req = (ctx.request || {}) as { method?: string; elt?: Element };
        var source = (ctx.sourceElement as Element | undefined) || req.elt;
        if (!source || typeof source.hasAttribute !== 'function' || !source.hasAttribute('hx-get')) return;
        if (req.method && !/^GET$/i.test(req.method)) return;
        var target = ctx.target as Element | undefined;
        if (!target || !(target instanceof Element)) return;
        if (target.querySelector(':scope > [data-hx-partial-error]')) return;
        var bar = document.querySelector('[data-hx-progress]');
        var msg = kind === 'network'
            ? (bar && bar.getAttribute('data-msg-network')) || '网络异常，请求未送达'
            : (bar && bar.getAttribute('data-msg-error')) || '请求失败，请重试';
        var retryLabel = (bar && bar.getAttribute('data-retry')) || '重试';
        var box = document.createElement('div');
        box.className = 'ui-error-panel';
        box.setAttribute('data-ui-error', '');
        box.setAttribute('data-hx-partial-error', '');
        box.setAttribute('role', 'alert');
        var text = document.createElement('span');
        text.textContent = msg;
        var retry = document.createElement('button');
        retry.type = 'button';
        retry.className = 'btn btn-sm';
        retry.setAttribute('data-hx-retry', '');
        retry.textContent = retryLabel;
        var retrySource = source;
        retry.addEventListener('click', function () {
            retryPartialRequest(retrySource);
        });
        box.appendChild(text);
        box.appendChild(retry);
        target.replaceChildren(box);
    }
    document.addEventListener('htmx:response:error', function (e) { partialErrorPanel(e, 'response'); });
    document.addEventListener('htmx:error', function (e) { partialErrorPanel(e, 'network'); });

    // 懒加载业务组件内的重试按钮点击后通过原生 CustomEvent 触发 HTMX 重新加载。
    document.addEventListener('click', function (event) {
        var raw = event.target as Node | null;
        var el = raw && (raw.nodeType === undefined || raw.nodeType === 1 ? raw as Element : (raw as ChildNode).parentElement);
        var retryBtn = el?.closest?.('[data-widget-retry]');
        if (!retryBtn) return;
        var widget = retryBtn.closest?.('[data-widget]');
        if (!widget || widget.getAttribute('aria-busy') === 'true') return;
        widget.dispatchEvent(new CustomEvent('wb:widget-retry', { bubbles: false }));
    });

    // 共享筛选表单联动（生产契约）：表单声明 data-widget-filter 后，
    // 提交只刷新已加载且通过 hx-include 显式引用该表单的 [data-widget]；
    // 未激活/隐藏组件不预取，首次激活时 HTMX 自动通过 hx-include 读取表单最新值。
    document.addEventListener('submit', function (event) {
        var form = event.target as HTMLFormElement | null;
        if (!form || !(form instanceof HTMLFormElement) || !form.matches('form[data-widget-filter]') || !form.id) return;
        event.preventDefault();
        var selector = '#' + form.id;
        var widgets = document.querySelectorAll('[data-widget][hx-include]');
        for (var i = 0; i < widgets.length; i++) {
            var w = widgets[i];
            if (!w.isConnected || !w.hasAttribute('data-widget-loaded')) continue;
            var parts = (w.getAttribute('hx-include') || '').split(',').map(function (s) { return s.trim(); });
            if (parts.indexOf(selector) < 0) continue;
            w.dispatchEvent(new CustomEvent('wb:widget-retry', { bubbles: false }));
        }
    });

    bridgeTransport();
})();
