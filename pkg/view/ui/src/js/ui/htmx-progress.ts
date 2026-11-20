/* ui/htmx-progress.js — 公共控件：HTMX 全局进度与请求生命周期反馈。
 *
 * 后台与工作台共用同一条 [data-hx-progress]：本文件只监听 HTMX 的 document 级事件，
 * 不直接调用 htmx API（控件层与传输层的边界见 scripts/check-controls-no-htmx.sh）。
 *
 * 所有权边界（与 write-base 同一 htmx 生命周期，不各自猜测状态）：
 *   · 进度条统计**全部**请求，并发只显示一条；只在 finally 收尾 —— 取消、超时、
 *     网络失败都会走到 finally，不以收到响应作为结束。
 *   · 被 write-base 认领的请求（WBUI.writeBase.owns(ctx)）也计数，但收尾不碰它的
 *     aria-busy：认领请求的忙碌态、失败区与成功动作归 write-base。
 *   · 未认领请求的按钮忙碌态优先复用 WBUI.busy（记住原始 disabled 状态、成功失败
 *     都恢复）；没有 busy 时退回 class + aria-busy。
 *   · 错误 toast 只对未认领请求发，同一 ctx 只提示一次（response:error 与 error
 *     不叠加）；失败文案取进度节点的 data-msg-*，属性缺失时用中文兜底。
 * 本仓 HTMX 4 不会因 HTTP >=400 自动停止交换，不能依赖旧版 responseHandling。
 */
(function (global: WBUIGlobalHost) {
    'use strict';

    var WBUI = (global.WBUI as WBUIRuntime | undefined) || (global.WBUI = {} as WBUIRuntime);
    global.WBUI = WBUI;
    WBUI.controls = WBUI.controls || [];

    // 入口只加载一次；重复加载不再叠第二套监听。
    if (WBUI.htmxProgress) { return; }
    WBUI.htmxProgress = {};

    var document = global.document;
    var inflight = 0;
    var pending = new Map<Element, () => void>();     // 触发元素 → 忙碌态收尾函数
    var started = new WeakSet<object>();  // 仅收尾真正开始的请求，编码错误不会误减其他请求计数。
    var reported = new WeakSet<object>(); // 同一请求只提示一次，response:error 与 error 不叠加。

    // 进度节点按需查询：局部替换或后插入的壳也能被找到。
    function bar(): HTMLElement | null { return document.querySelector<HTMLElement>('[data-hx-progress]'); }

    function owned(ctx: HTMXRequestContext): boolean {
        return !!(WBUI.writeBase && typeof WBUI.writeBase.owns === 'function' && WBUI.writeBase.owns(ctx));
    }

    function fallback(key: string, text: string): string {
        var node = bar();
        return (node && node.getAttribute('data-msg-' + key)) || text;
    }

    function setBar(on: boolean) {
        var node = bar();
        if (!node) { return; }
        if (on) { node.removeAttribute('hidden'); } else { node.setAttribute('hidden', ''); }
    }

    // 忙碌态落在触发元素（或其内的提交按钮）上，只服务未认领请求。
    function markBusy(elt: Element | undefined) {
        if (!elt || elt.nodeType !== 1 || pending.has(elt)) { return; }
        var btn: Element | null = elt;
        if (btn.tagName !== 'BUTTON' && !(btn.tagName === 'INPUT' && (btn as HTMLInputElement).type === 'submit')) {
            btn = btn.querySelector('button[type="submit"], input[type="submit"], button');
        }
        if (!btn) { return; }
        var finish: () => void;
        var button = btn as HTMLElement;
        if (WBUI.busy) {
            finish = WBUI.busy(button);
        } else {
            button.classList.add('is-busy');
            button.setAttribute('aria-busy', 'true');
            finish = function () {
                button.classList.remove('is-busy');
                button.removeAttribute('aria-busy');
            };
        }
        pending.set(elt, finish);
    }

    function unmarkBusy(elt: Element | undefined) {
        var finish = elt && pending.get(elt);
        if (!finish) { return; }
        pending.delete(elt as Element);
        finish();
    }

    // 只取纯文本：服务端可能回 JSON（统一响应结构）或 HTML 错误页，剥掉标签后再交给
    // toast —— 提示文案不是注入点。
    function clean(s: unknown): string {
        return String(s).replace(/[<>]/g, '').replace(/\s+/g, ' ').trim().slice(0, 200);
    }

    function bodyMessage(raw: unknown): string {
        if (!raw || typeof raw !== 'string') { return ''; }
        var s = raw.trim();
        if (!s) { return ''; }
        if (s.charAt(0) === '{' || s.charAt(0) === '[') {
            try {
                var obj = JSON.parse(s);
                var msg = obj && (obj.message || obj.msg || obj.error || obj.Message || obj.Msg || obj.Error);
                if (typeof msg === 'string' && msg) { return clean(msg); }
            } catch (err) { /* 不是 JSON，按文本继续 */ }
        }
        var doc = null;
        try { doc = new global.DOMParser().parseFromString(s, 'text/html'); } catch (err) { doc = null; }
        return clean(doc && doc.body ? doc.body.textContent : s);
    }

    // htmx 4 的 detail 形状：{ ctx }，请求/响应都在 ctx 里。
    //   ctx.sourceElement —— 触发元素
    //   ctx.response      —— { raw: 原生 Response, status, headers }
    //   ctx.text          —— 响应正文
    // 取不到时回空对象，调用点各自做空值判断 —— 事件在异常路径上也可能缺 ctx。
    function ctxOf(e: Event): HTMXRequestContext {
        var detail = (e as CustomEvent<HTMXAfterSwapDetail | undefined>).detail;
        return (detail && detail.ctx) || {};
    }

    function report(e: Event, kind: string) {
        var ctx = ctxOf(e);
        if (owned(ctx)) { return; }
        if (reported.has(ctx)) { return; }
        reported.add(ctx);
        var res = (ctx.response || {}) as { status?: number };
        var tail = kind === 'network' ? fallback('network', '网络异常，请求未送达')
            : kind === 'timeout' ? fallback('timeout', '请求超时，请重试')
                : fallback('error', '请求失败，请重试');
        var head = bodyMessage(ctx.text);
        if (!head && res.status) { head = 'HTTP ' + res.status; }
        if (WBUI.toast) {
            WBUI.toast(head ? head + ' — ' + tail : tail, { type: 'error', duration: 6000 });
        }
    }

    document.addEventListener('htmx:before:request', function (e) {
        var ctx = ctxOf(e);
        if (started.has(ctx)) { return; }
        started.add(ctx);
        inflight++;
        setBar(true);
        // 写表单由 HTMX 的 hx-disable 管按钮，避免两套机制争抢 disabled。
        if (!owned(ctx)) { markBusy(ctx.sourceElement as Element | undefined); }
    });

    // 网络异常、取消和异步结果处理均在 finally 收尾，不以收到响应作为结束。
    document.addEventListener('htmx:finally:request', function (e) {
        var ctx = ctxOf(e);
        if (!started.has(ctx)) { return; }
        started.delete(ctx);
        inflight = Math.max(0, inflight - 1);
        if (inflight === 0) { setBar(false); }
        if (!owned(ctx)) { unmarkBusy(ctx.sourceElement as Element | undefined); }
    });

    // htmx 4 的错误事件只有两个，且分工明确（官方文档 htmx:error / htmx:response:error）：
    //   htmx:response:error —— 服务端回 4xx/5xx（HTTP 层错误）
    //   htmx:error          —— 请求或 swap 抛异常（网络失败 / fetch 被拒 / timeout 也在这里）
    // v2 的 sendError 与 timeout 在 v4 里都不存在，分别并入 htmx:error。
    document.addEventListener('htmx:response:error', function (e) { report(e, 'response'); });
    document.addEventListener('htmx:error', function (e) { report(e, 'network'); });
})(window as WBUIGlobalHost);
