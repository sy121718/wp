/* ui/copy.ts — 声明式复制到剪贴板。

 * 契约（模板侧）：
 *   <button type="button" data-copy="#invite-url">复制链接</button>       ← 以 # . [ 开头按选择器取
 *   <button type="button" data-copy="订单号: A-1024">复制文本</button>      ← 其余当字面量
 *   <button type="button" data-copy="#invite-url" data-copy-done="链接已复制">…</button>
 *
 * - 选择器命中 input/textarea 时取 value，其它元素取 textContent；
 * - 成功用 WBUI.toast 提示（toast 未加载时静默，不报错）；
 * - 剪贴板不可用（非安全上下文）时退回 execCommand，仍失败则提示手动复制。
 */
(function (global: WBUIGlobalHost) {
    'use strict';
    const uiWords = globalThis.document?.getElementById?.('words-ui')?.dataset;

    // 赋值表达式的类型取左侧声明（WBUIRuntime | WBUIGlobal），外层再收窄一次：
    // 否则在 union 上访问只在 WBUIRuntime 存在的成员（confirm / toast）会报错。
    var WBUI = ((global.WBUI as WBUIRuntime | undefined) || (global.WBUI = {} as WBUIRuntime)) as WBUIRuntime;
    global.WBUI = WBUI;

    function looksLikeSelector(v: string): boolean {
        return /^[#.[]/.test(v);
    }

    function textOf(el: HTMLElement): string {
        var raw = (el.getAttribute('data-copy') || '').trim();
        if (!raw) { return ''; }
        if (!looksLikeSelector(raw)) { return raw; }
        var src: HTMLElement | null = null;
        try {
            src = document.querySelector<HTMLElement>(raw);
        } catch (e) {
            return '';
        }
        if (!src) { return ''; }
        var input = src as HTMLInputElement;
        if (typeof input.value === 'string' && (src.tagName === 'INPUT' || src.tagName === 'TEXTAREA')) {
            return input.value;
        }
        return (src.textContent || '').trim();
    }

    function fallbackCopy(text: string): boolean {
        // 离屏复制用的临时元素：不上屏，但仍带基座类，与其它动态控件同一套外观真源。
        var ta = document.createElement('textarea');
        ta.className = 'form-textarea';
        ta.value = text;
        ta.setAttribute('readonly', '');
        ta.style.position = 'fixed';
        ta.style.opacity = '0';
        document.body.appendChild(ta);
        ta.select();
        var ok = false;
        try {
            ok = document.execCommand('copy');
        } catch (e) {
            ok = false;
        }
        document.body.removeChild(ta);
        return ok;
    }

    var COPY_FEEDBACK_MS = 1400;
    var feedbackTimers = new WeakMap<HTMLElement, number>();

    function flashCopiedState(el: HTMLElement): void {
        var prev = feedbackTimers.get(el);
        if (prev !== undefined && typeof global.clearTimeout === 'function') {
            global.clearTimeout(prev);
        }
        el.classList.add('is-copied');
        el.setAttribute('data-wb-copy-state', 'copied');
        if (typeof global.setTimeout === 'function') {
            var id = global.setTimeout(function () {
                feedbackTimers.delete(el);
                el.classList.remove('is-copied');
                el.removeAttribute('data-wb-copy-state');
            }, COPY_FEEDBACK_MS);
            feedbackTimers.set(el, id);
        }
    }

    function done(el: HTMLElement, ok: boolean): void {
        if (ok) {
            flashCopiedState(el);
            var msg = el.getAttribute('data-copy-done') || (uiWords?.uiCopied || '已复制');
            if (WBUI.toast) { WBUI.toast(msg); }
            return;
        }
        if (WBUI.toast) { WBUI.toast((uiWords?.uiCopyFail || '复制失败，请手动选择文本复制'), { type: 'error' }); }
    }

    function init(root: ParentNode): void {
        WBUI.each(WBUI.$$<HTMLElement>('[data-copy]', root), function (el) {
            if (!WBUI.markOnce(el, 'Copy')) { return; }
            el.addEventListener('click', function (e) {
                var text = textOf(el);
                if (!text) { return; }
                e.preventDefault();
                if (navigator.clipboard && navigator.clipboard.writeText) {
                    navigator.clipboard.writeText(text).then(function () {
                        done(el, true);
                    }, function () {
                        done(el, fallbackCopy(text));
                    });
                    return;
                }
                done(el, fallbackCopy(text));
            });
        });
    }

    WBUI.register(init);
})(window as WBUIGlobalHost);
