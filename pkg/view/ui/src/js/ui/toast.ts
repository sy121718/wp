/* ui/toast.js — 原始控件：轻提示（非模态操作反馈）。
 *
 * 与 confirm.js 的 WBUI.alert 分工（两者是同一个问题的两种强度）：
 *   alert  = 模态框，用户必须点一下才继续 —— 「必须被看到、且需要做决定」的信息；
 *   toast  = 非模态，几秒后自己消失   —— 「操作做完了」这类顺带反馈。
 * 「已复制 URL」「已保存」用模态框是过重的：它打断用户，却什么都没改变。
 *
 * 用法：
 *   WBUI.toast('已复制 URL')
 *   WBUI.toast('已保存')
 *   WBUI.toast('请先勾选要下载的图片', { type: 'error' })
 *   WBUI.toast('保存失败：名称重复', { type: 'error', duration: 6000 })
 *   WBUI.toast.dismiss(el)          // 手动关掉某一条
 *
 * opts.type      'info'（默认）| 'success' | 'error'
 * opts.duration  毫秒；默认 3000，error 默认 5000；传 0 表示不自动消失
 * opts.dismissible 是否带关闭按钮；默认只有 error 带
 *
 * 无障碍：容器 role="status" + aria-live="polite"；error 单条用 role="alert"，读屏会立刻播报。
 *
 * 为什么移除 DOM 不依赖 transitionend：无头 / 自动化环境可能不产生渲染帧
 * （AGENTS.md 记过这个坑），靠事件收尾会让 toast 永远留在页面上。用固定时长兜底，
 * 动画只是锦上添花 —— 行为在任何环境都可断言。
 */
(function (global: WBUIGlobalHost) {
    'use strict';
    const uiWords = globalThis.document?.getElementById?.('words-ui')?.dataset;

    var WBUI = (global.WBUI as WBUIRuntime | undefined) || (global.WBUI = {} as WBUIRuntime);
    global.WBUI = WBUI;
    WBUI.controls = WBUI.controls || [];

    var HOST_CLASS = 'wb-toasts';
    var MAX = 4;          // 同屏最多几条，超了先挤掉最早的
    var FLASH_KEY = 'wbui:toast-flash';
    var FLASH_TTL = 15000;
    var RESUME_MIN_MS = 400;

    function syncStackIndices(box: ParentNode | null): void {
        if (!box || typeof box.querySelectorAll !== 'function') { return; }
        var items = box.querySelectorAll<HTMLElement>('.wb-toast:not(.is-leaving)');
        var total = items.length;
        for (var i = 0; i < total; i++) {
            var depth = total - 1 - i;
            if (items[i].style && typeof items[i].style.setProperty === 'function') {
                items[i].style.setProperty('--toast-idx', String(depth));
            }
        }
    }

    // 模态框以外的内容会被浏览器置为 inert。移动同一提示栈，保留关闭按钮与剩余计时。
    let stack: HTMLElement | null = null;
    let watcher: MutationObserver | null = null;
    function placeStack(): void {
        if (!stack) return;
        let target: HTMLElement = document.body;
        if (global.CSS?.supports?.('selector(dialog:modal)')) {
            // 确认框的入场变换会把固定定位的提示栈压在操作按钮上，提示留在原页面或下层弹窗。
            const dialogs = document.querySelectorAll<HTMLElement>('dialog:modal:not(.wb-confirm)');
            target = document.activeElement?.closest<HTMLElement>('dialog:modal:not(.wb-confirm)') ||
                dialogs[dialogs.length - 1] || document.body;
        }
        if (stack.parentNode !== target) target.appendChild(stack);
    }

    function host(): HTMLElement {
        if (!stack) {
            stack = document.createElement('div');
            stack.className = HOST_CLASS;
            stack.setAttribute('role', 'status');
            stack.setAttribute('aria-live', 'polite');
        }
        placeStack();
        if (!watcher && typeof MutationObserver !== 'undefined') {
            watcher = new MutationObserver(records => {
                if (!stack?.isConnected || records.some(record =>
                    record.target instanceof HTMLDialogElement ||
                    Array.from(record.addedNodes).some(node => node instanceof HTMLDialogElement)
                )) placeStack();
            });
            watcher.observe(document.body, { subtree: true, childList: true, attributeFilter: ['open'] });
        }
        return stack;
    }

    function dismiss(el: HTMLElement | null) {
        if (!el || el.dataset['wbToastLeaving'] === '1') { return; }
        el.dataset['wbToastLeaving'] = '1';
        el.classList.add('is-leaving');
        syncStackIndices(el.parentNode);
        global.setTimeout(function () {
            if (el.parentNode) {
                var parent = el.parentNode;
                parent.removeChild(el);
                syncStackIndices(parent);
                if (parent === stack && parent.children.length === 0) {
                    watcher?.disconnect();
                    watcher = null;
                    stack.parentNode?.removeChild(stack);
                    stack = null;
                }
            }
        }, WBUI.transitionTime(el));
    }

    function toast(message: unknown, opts?: WBToastOptions): HTMLElement | null {
        opts = opts || {};
        var type = opts.type || 'info';
        var box = host();

        var el = document.createElement('div');
        el.className = 'wb-toast is-' + type;
        el.setAttribute('role', type === 'error' ? 'alert' : 'status');

        var text = document.createElement('span');
        text.className = 'wb-toast-text';
        text.textContent = message == null ? '' : String(message);
        el.appendChild(text);

        var withClose = opts.dismissible != null ? !!opts.dismissible : type === 'error';
        if (withClose) {
            var x = document.createElement('button');
            x.type = 'button';
            x.className = 'wb-toast-x';
            x.setAttribute('aria-label', (uiWords?.uiCloseToast || '关闭提示'));
            x.textContent = '×';
            x.addEventListener('click', function () { dismiss(el); });
            el.appendChild(x);
        }

        var live = box.querySelectorAll<HTMLElement>('.wb-toast');
        if (live.length >= MAX) { dismiss(live[0]); }
        box.appendChild(el);
        syncStackIndices(box);

        var ms = opts.duration != null ? opts.duration : (type === 'error' ? 5000 : 3000);
        if (ms > 0) {
            var remaining = ms;
            var startedAt = Date.now();
            var timerId = 0;
            var paused = false;

            var schedule = function (waitMs: number) {
                if (timerId && typeof global.clearTimeout === 'function') {
                    global.clearTimeout(timerId);
                }
                startedAt = Date.now();
                timerId = global.setTimeout(function () {
                    timerId = 0;
                    dismiss(el);
                }, waitMs);
            };

            var pause = function () {
                if (paused || el.dataset['wbToastLeaving'] === '1') { return; }
                paused = true;
                if (timerId && typeof global.clearTimeout === 'function') {
                    global.clearTimeout(timerId);
                    timerId = 0;
                }
                remaining = Math.max(RESUME_MIN_MS, remaining - Math.max(0, Date.now() - startedAt));
                el.setAttribute('data-toast-paused', '1');
            };

            var resume = function () {
                if (!paused || el.dataset['wbToastLeaving'] === '1') { return; }
                paused = false;
                el.removeAttribute('data-toast-paused');
                schedule(remaining);
            };

            if (typeof el.addEventListener === 'function') {
                el.addEventListener('pointerenter', pause);
                el.addEventListener('focusin', pause);
                el.addEventListener('pointerleave', resume);
                el.addEventListener('focusout', resume);
            }
            schedule(remaining);
        }
        return el;
    }

    function flash(message: unknown, opts?: WBToastOptions): void {
        var text = message == null ? '' : String(message).trim();
        if (!text) { return; }
        opts = opts || {};
        try {
            global.sessionStorage.setItem(FLASH_KEY, JSON.stringify({
                message: text,
                type: opts.type || 'success',
                duration: opts.duration,
                ts: Date.now()
            }));
        } catch (e) { /* 无痕/禁用存储时静默降级 */ }
    }

    function consumeFlash(): void {
        var raw: string | null = null;
        try {
            raw = global.sessionStorage.getItem(FLASH_KEY);
            if (raw) { global.sessionStorage.removeItem(FLASH_KEY); }
        } catch (e) { return; }
        if (!raw) { return; }
        try {
            var item = JSON.parse(raw) as { message?: string; type?: string; duration?: number; ts?: number };
            if (!item || !item.message) { return; }
            if (item.ts && Date.now() - item.ts > FLASH_TTL) { return; }
            toast(item.message, { type: item.type || 'success', duration: item.duration });
        } catch (e) { /* 忽略损坏闪存 */ }
    }

    // toast 同时是「可调用 + dismiss + flash」多用：装配完整签名后再挂到基座上。
    var api: WBToastApi = Object.assign(toast, { dismiss: dismiss, flash: flash });
    WBUI.toast = api;

    if (document.readyState === 'loading') {
        document.addEventListener('DOMContentLoaded', consumeFlash, { once: true });
    } else {
        consumeFlash();
    }

    WBUI.register(function () { /* API 控件：无声明式用法，不需要按元素增强 */ });
})(window as WBUIGlobalHost);
