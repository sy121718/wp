/* ui/password-toggle.js — 密码框的明文 / 密文切换。
 *
 * 为什么要有：输一段 20 位的口令，敲错第 17 个字符时人只能整段重来。
 * 切换只改 input 的 type，不碰 value —— 浏览器的密码管理器与自动填充都认得这个动作。
 *
 * 锚点成对出现：`[data-password-toggle="<input id>"]` 挂在输入框上，
 * 相邻按钮用 `[data-password-show]` 认领。按钮文案来自 data-show-label / data-hide-label，
 * 取词在模板侧完成（控件里不出现人类语言）。
 */
(function (global: WBUIGlobalHost) {
    'use strict';

    var WBUI = (global.WBUI as WBUIRuntime | undefined) || (global.WBUI = {} as WBUIRuntime);
    global.WBUI = WBUI;
    WBUI.controls = WBUI.controls || [];

    function init(scope: ParentNode) {
        WBUI.each(WBUI.$$('[data-password-toggle]', scope), function (input) {
            var id = input.getAttribute('data-password-toggle') as string;
            if (!id) { return; }
            var found = document.getElementById(id) as HTMLInputElement | null;
            if (!found || !WBUI.markOnce(found, 'PasswordToggle')) { return; }
            var box: HTMLInputElement = found;
            var host = box.parentElement;
            var btn = host ? host.querySelector<HTMLElement>('[data-password-show]') : null;
            if (!btn) { return; }
            const trigger: HTMLElement = btn;
            var showLabel = trigger.getAttribute('data-show-label') || 'Show';
            var hideLabel = trigger.getAttribute('data-hide-label') || 'Hide';
            // 无障碍：按钮要说明它作用在哪个输入框上，而不是光写「显示」。
            var label = box.closest('.form-field');
            var name = label ? label.querySelector('.form-label') : null;
            if (name) { trigger.setAttribute('aria-label', (name.textContent || '').trim()); }
            trigger.setAttribute('aria-pressed', 'false');
            trigger.setAttribute('data-revealed', '0');
            trigger.addEventListener('click', function () {
                var toText = box.type === 'password';
                box.type = toText ? 'text' : 'password';
                trigger.textContent = toText ? hideLabel : showLabel;
                trigger.setAttribute('aria-pressed', toText ? 'true' : 'false');
                trigger.setAttribute('data-revealed', toText ? '1' : '0');
                trigger.classList.remove('is-blinking');
                void trigger.offsetWidth;
                trigger.classList.add('is-blinking');
                global.setTimeout(function () {
                    trigger.classList.remove('is-blinking');
                }, 240);
                box.focus();
            });
        });
    }

    WBUI.register(init);
})(window as WBUIGlobalHost);
