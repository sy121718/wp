/* ui/count_ring.ts — 字数环（Count Ring）与表单输入校验轻摇反馈。
 *
 * 借鉴 DawnUI set-07/17 & set-08/11，独立重写：
 *   1. [data-wb-count-ring]：关联输入框（data-for="#id" 或同容器输入框），渲染环形填充，
 *      剩余 <=20% 切换警告倒数，超限切 danger 并显示超出负数（-N）；
 *   2. 监听 document invalid 事件，给校验未通过的控件添加瞬时轻摇 feedback（尊重减动效）。
 */
(function (global: WBUIGlobalHost) {
    'use strict';

    var WBUI = ((global.WBUI as WBUIRuntime | undefined) || (global.WBUI = {} as WBUIRuntime)) as WBUIRuntime;
    global.WBUI = WBUI;
    WBUI.controls = WBUI.controls || [];

    var CIRCUMFERENCE = 2 * Math.PI * 8; // r = 8

    function resolveTarget(host: HTMLElement): HTMLInputElement | HTMLTextAreaElement | null {
        var forRef = (host.getAttribute('data-for') || '').trim();
        if (forRef) {
            var id = forRef.charAt(0) === '#' ? forRef.slice(1) : forRef;
            var byId = document.getElementById(id);
            if (byId instanceof HTMLInputElement || byId instanceof HTMLTextAreaElement) {
                return byId;
            }
        }
        var scope = host.closest('.form-field, .wb-field, form') || host.parentElement;
        if (!scope) { return null; }
        return scope.querySelector<HTMLInputElement | HTMLTextAreaElement>('textarea, input:not([type="hidden"]):not([type="checkbox"]):not([type="radio"])');
    }

    function ensureRingDom(host: HTMLElement): { fg: SVGCircleElement; text: HTMLElement } {
        var existingFg = host.querySelector<SVGCircleElement>('.wb-count-ring-fg');
        var existingText = host.querySelector<HTMLElement>('.wb-count-ring-num');
        if (existingFg && existingText) {
            return { fg: existingFg, text: existingText };
        }
        host.innerHTML =
            '<svg class="wb-count-ring-svg" viewBox="0 0 20 20" width="18" height="18" aria-hidden="true">' +
            '<circle class="wb-count-ring-bg" cx="10" cy="10" r="8" fill="none" stroke-width="2.2"/>' +
            '<circle class="wb-count-ring-fg" cx="10" cy="10" r="8" fill="none" stroke-width="2.2" stroke-linecap="round"/>' +
            '</svg><span class="wb-count-ring-num"></span>';
        var fg = host.querySelector<SVGCircleElement>('.wb-count-ring-fg')!;
        var text = host.querySelector<HTMLElement>('.wb-count-ring-num')!;
        fg.style.strokeDasharray = CIRCUMFERENCE.toFixed(2);
        return { fg: fg, text: text };
    }

    function setupRing(host: HTMLElement, signal?: AbortSignal): void {
        const target = resolveTarget(host);
        if (!target) { return; }

        var rawMax = parseInt(host.getAttribute('data-max-chars') || '', 10);
        if (!Number.isFinite(rawMax) || rawMax <= 0) {
            rawMax = target.maxLength > 0 ? target.maxLength : 160;
        }
        const maxChars = rawMax;
        const dom = ensureRingDom(host);

        var update = function () {
            var len = (target.value || '').length;
            var left = maxChars - len;
            var ratio = Math.max(0, Math.min(1, len / maxChars));
            var offset = CIRCUMFERENCE * (1 - ratio);
            dom.fg.style.strokeDashoffset = offset.toFixed(2);

            if (left < 0) {
                host.setAttribute('data-ring-tone', 'over');
                dom.text.textContent = String(left);
            } else if (left <= Math.max(5, Math.ceil(maxChars * 0.2))) {
                host.setAttribute('data-ring-tone', 'warn');
                dom.text.textContent = String(left);
            } else {
                host.setAttribute('data-ring-tone', 'normal');
                dom.text.textContent = '';
            }
        };

        update();
        target.addEventListener('input', update, signal ? { signal: signal } : undefined);
        target.addEventListener('change', update, signal ? { signal: signal } : undefined);
    }

    function init(root: ParentNode): void {
        WBUI.each(WBUI.$$<HTMLElement>('[data-wb-count-ring]', root), function (host) {
            var setup = function (signal?: AbortSignal) { setupRing(host, signal); };
            if (typeof WBUI.mount === 'function') {
                WBUI.mount(host, 'CountRing', setup);
            } else if (WBUI.markOnce(host, 'CountRing')) {
                setup();
            }
        });
    }

    // 表单校验失败时给输入框瞬时轻摇反馈。
    document.addEventListener('invalid', function (ev: Event) {
        const el = ev.target;
        if (!(el instanceof HTMLElement)) { return; }
        if (!el.matches('.form-input, .form-select, .form-textarea, input, textarea, select')) { return; }
        el.classList.remove('is-invalid-shake');
        void el.offsetWidth;
        el.classList.add('is-invalid-shake');
        global.setTimeout(function () {
            el.classList.remove('is-invalid-shake');
        }, 340);
    }, true);

    WBUI.register(init);
})(window as WBUIGlobalHost);
