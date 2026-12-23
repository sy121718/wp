/* ui/sse_zone.ts — 声明式 SSE 实时区（配合 pkg/realtime 的 SSE handler）。

 * 契约（模板侧）：
 *   <div data-sse-zone="/admin/ai/jobs/sse?channel=job-1"
 *        data-sse-event="progress"
 *        data-sse-mode="html"
 *        data-sse-target="#job-log"
 *        data-sse-insert="append">…</div>
 *
 * - data-sse-zone：SSE 端点；data-sse-event 可多值（逗号分隔），缺省 message；
 * - data-sse-mode：text（默认，写 textContent）或 html（显式声明才写 innerHTML）；
 * - data-sse-insert：replace（默认）/ append / prepend；
 * - data-sse-target：写入目标选择器，缺省写自身；
 * - 进度区：[data-sse-progress]（aria-valuenow）+ [data-sse-progress-fill]（width）
 *   + [data-sse-progress-label]（文本），帧体按 {"percent":N,"label":"…"} 解析。
 *
 * 生命周期：页面隐藏时断开（省连接），恢复可见时重连；连接状态写进
 * data-sse-state（connecting / live / retry / closed），CSS 可据此显示骨架。
 *
 * 为什么在基座里：SSE 是「一条长连接 + 帧分发」，与具体业务无关；
 * 让每个页面自己 new EventSource 会重复处理可见性、重连与目标定位。
 */
(function (global: WBUIGlobalHost) {
    'use strict';

    // 赋值表达式的类型取左侧声明（WBUIRuntime | WBUIGlobal），外层再收窄一次：
    // 否则在 union 上访问只在 WBUIRuntime 存在的成员（confirm / toast）会报错。
    var WBUI = ((global.WBUI as WBUIRuntime | undefined) || (global.WBUI = {} as WBUIRuntime)) as WBUIRuntime;
    global.WBUI = WBUI;

    // 元素 → 连接：重复扫描时复用同一条连接，避免同一 URL 叠出多条 EventSource。
    var connections = new WeakMap<HTMLElement, EventSource>();

    function targetOf(el: HTMLElement): HTMLElement {
        var sel = (el.getAttribute('data-sse-target') || '').trim();
        if (sel) {
            try {
                var found = document.querySelector<HTMLElement>(sel);
                if (found) { return found; }
            } catch (e) {
                // 选择器非法时退回自身。
            }
        }
        return el;
    }

    function sanitizeHTMLFragment(raw: string): DocumentFragment {
        var tpl = document.createElement('template');
        tpl.innerHTML = raw;
        var blocked = tpl.content.querySelectorAll('script, iframe, object, embed, style, link, meta, base');
        for (var i = 0; i < blocked.length; i++) {
            blocked[i].remove();
        }
        var all = tpl.content.querySelectorAll('*');
        for (var j = 0; j < all.length; j++) {
            var attrs = all[j].attributes;
            for (var k = attrs.length - 1; k >= 0; k--) {
                var name = attrs[k].name.toLowerCase();
                var val = (attrs[k].value || '').trim().toLowerCase();
                if (name.indexOf('on') === 0 || ((name === 'href' || name === 'src' || name === 'xlink:href' || name === 'action' || name === 'formaction') && /^(?:javascript|vbscript|data:text\/html)/i.test(val))) {
                    all[j].removeAttribute(attrs[k].name);
                }
            }
        }
        return tpl.content;
    }

    function applyFrame(el: HTMLElement, data: string): void {
        var target = targetOf(el);
        var html = (el.getAttribute('data-sse-mode') || 'text').trim() === 'html';
        var insert = (el.getAttribute('data-sse-insert') || 'replace').trim();
        if (html) {
            var frag = sanitizeHTMLFragment(data);
            if (insert === 'append') {
                target.appendChild(frag);
            } else if (insert === 'prepend') {
                target.insertBefore(frag, target.firstChild);
            } else {
                target.replaceChildren(frag);
            }
        } else if (insert === 'append') {
            target.textContent = (target.textContent || '') + data;
        } else if (insert === 'prepend') {
            target.textContent = data + (target.textContent || '');
        } else {
            target.textContent = data;
        }
        el.setAttribute('data-sse-state', 'live');
    }

    // 进度帧：{"percent":42,"label":"已处理 42/100"}；解析失败或非数字时不动 DOM。
    function applyProgress(el: HTMLElement, data: string): boolean {
        var bar = el.querySelector<HTMLElement>('[data-sse-progress]');
        if (!bar) { return false; }
        var percent = NaN;
        var label = '';
        try {
            var payload = JSON.parse(data) as { percent?: unknown; label?: unknown };
            percent = Number(payload.percent);
            label = payload.label === undefined || payload.label === null ? '' : String(payload.label);
        } catch (e) {
            return false;
        }
        if (!isFinite(percent)) { return false; }
        var clamped = Math.max(0, Math.min(100, percent));
        bar.setAttribute('aria-valuenow', String(clamped));
        var fill = bar.querySelector<HTMLElement>('[data-sse-progress-fill]');
        if (fill) { fill.style.width = clamped + '%'; }
        if (label) {
            // 标签既可写在进度条内部，也可与进度条并列放在区域内。
            var lbl = bar.querySelector<HTMLElement>('[data-sse-progress-label]') ||
                el.querySelector<HTMLElement>('[data-sse-progress-label]');
            if (lbl) { lbl.textContent = label; }
        }
        return true;
    }

    function connect(el: HTMLElement): void {
        var url = (el.getAttribute('data-sse-zone') || '').trim();
        if (!url || connections.has(el)) { return; }
        if (typeof EventSource === 'undefined') {
            // 老浏览器：保持静态内容，不报错（渐进增强）。
            el.setAttribute('data-sse-state', 'closed');
            return;
        }
        var source = new EventSource(url);
        connections.set(el, source);
        el.setAttribute('data-sse-state', 'connecting');

        var onFrame = function (e: MessageEvent): void {
            var data = typeof e.data === 'string' ? e.data : String(e.data || '');
            if (applyProgress(el, data)) { return; }
            applyFrame(el, data);
        };

        var names = (el.getAttribute('data-sse-event') || 'message').split(',');
        for (var i = 0; i < names.length; i++) {
            var name = names[i].trim();
            if (!name) { continue; }
            // message 是 EventSource 的默认事件，走 onmessage 才能拿到；
            // 其余命名事件必须 addEventListener。
            if (name === 'message') {
                source.onmessage = onFrame;
            } else {
                source.addEventListener(name, onFrame as EventListener);
            }
        }
        source.onopen = function (): void { el.setAttribute('data-sse-state', 'live'); };
        // EventSource 自带指数退避重连，这里只反映状态，不自己 setTimeout。
        source.onerror = function (): void {
            if (source.readyState === 2) {
                el.setAttribute('data-sse-state', 'closed');
                return;
            }
            el.setAttribute('data-sse-state', 'retry');
        };
    }

    function disconnect(el: HTMLElement): void {
        var source = connections.get(el);
        if (!source) { return; }
        source.close();
        connections.delete(el);
        el.setAttribute('data-sse-state', 'closed');
    }

    function init(root: ParentNode): void {
        WBUI.each(WBUI.$$<HTMLElement>('[data-sse-zone]', root), function (el) {
            if (typeof WBUI.mount === 'function') {
                WBUI.mount(el, 'Sse', function (signal) {
                    connect(el);
                    signal.addEventListener('abort', function () {
                        disconnect(el);
                    }, { once: true });
                });
                return;
            }
            if (!WBUI.markOnce(el, 'Sse')) { return; }
            connect(el);
        });
    }

    // 隐藏标签页时断开长连接：后台 10 个页签各挂一条 SSE 是真实的连接浪费。
    document.addEventListener('visibilitychange', function () {
        var zones = document.querySelectorAll<HTMLElement>('[data-sse-zone]');
        for (var i = 0; i < zones.length; i++) {
            if (document.hidden) {
                disconnect(zones[i]);
            } else if (zones[i].isConnected) {
                connect(zones[i]);
            }
        }
    });

    WBUI.sse = { open: connect, close: disconnect };
    WBUI.register(init);
})(window as WBUIGlobalHost);
