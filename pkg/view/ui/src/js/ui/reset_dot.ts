/* ui/reset_dot.ts — 改动提示蓝点（Reset Dot）。
 *
 * 借鉴 DawnUI set-07/28-reset-dot，独立重写：
 *   - 字段相对默认/继承值有改动时呈现一颗安静的强调色小圆点，悬停或聚焦平滑展开成复位按钮；
 *   - 点击执行复位回调并带轻微弹跳反馈；也可直接无侵入附着到现有复位按钮（如 .wb-device-reset）。
 */
(function (global: WBUIGlobalHost) {
    'use strict';

    var WBUI = ((global.WBUI as WBUIRuntime | undefined) || (global.WBUI = {} as WBUIRuntime)) as WBUIRuntime;
    global.WBUI = WBUI;
    WBUI.controls = WBUI.controls || [];

    var RESET_SVG = '<svg viewBox="0 0 16 16" width="11" height="11" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M3 7a5 5 0 1 1 1.4 3.5"/><path d="M3 3.5V7h3.5"/></svg>';

    function attach(btn: HTMLButtonElement, opts?: { dirty?: boolean }): void {
        if (!btn) { return; }
        btn.classList.add('wb-reset-dot');
        if (!btn.querySelector('.wb-reset-dot-ico')) {
            var labelText = (btn.textContent || btn.getAttribute('aria-label') || '恢复默认').trim();
            btn.textContent = '';
            var dot = document.createElement('span');
            dot.className = 'wb-reset-dot-pip';
            dot.setAttribute('aria-hidden', 'true');
            var ico = document.createElement('span');
            ico.className = 'wb-reset-dot-ico';
            ico.innerHTML = RESET_SVG;
            var txt = document.createElement('span');
            txt.className = 'wb-reset-dot-label';
            txt.textContent = labelText;
            btn.appendChild(dot);
            btn.appendChild(ico);
            btn.appendChild(txt);
        }
        var dirty = opts && opts.dirty !== undefined ? !!opts.dirty : true;
        btn.setAttribute('data-dirty', dirty ? '1' : '0');
        btn.hidden = !dirty;
    }

    function create(opts?: WBResetDotOptions): WBResetDotHandle {
        var options = opts || {};
        var btn = document.createElement('button');
        btn.type = 'button';
        var label = options.label || '恢复默认';
        btn.textContent = label;
        btn.setAttribute('aria-label', label);
        btn.title = label;
        attach(btn, { dirty: !!options.dirty });

        if (options.onReset) {
            var onReset = options.onReset;
            btn.addEventListener('click', function () {
                pulse();
                onReset();
            });
        }

        function setDirty(dirty: boolean): void {
            btn.setAttribute('data-dirty', dirty ? '1' : '0');
            btn.hidden = !dirty;
        }

        function pulse(): void {
            btn.classList.remove('is-resetting');
            void btn.offsetWidth;
            btn.classList.add('is-resetting');
            global.setTimeout(function () {
                btn.classList.remove('is-resetting');
            }, 260);
        }

        return {
            el: btn,
            setDirty: setDirty,
            pulse: pulse
        };
    }

    function pulseBtn(btn: HTMLButtonElement, timerRef: { id: number }): void {
        btn.classList.remove('is-resetting');
        void btn.offsetWidth;
        btn.classList.add('is-resetting');
        if (timerRef.id) { global.clearTimeout(timerRef.id); }
        timerRef.id = global.setTimeout(function () {
            timerRef.id = 0;
            btn.classList.remove('is-resetting');
        }, 260);
    }

    function init(root: ParentNode): void {
        WBUI.each(WBUI.$$<HTMLButtonElement>('button[data-wb-reset-dot]', root), function (btn) {
            var setup = function (signal?: AbortSignal) {
                var timerRef = { id: 0 };
                var targetId = btn.getAttribute('data-reset-for') || '';
                var target = targetId ? document.getElementById(targetId) as HTMLInputElement | null : null;
                if (target) {
                    var initVal = btn.getAttribute('data-reset-default');
                    var defaultVal = initVal !== null ? initVal : target.defaultValue;
                    var sync = function () {
                        var dirty = target!.value !== defaultVal;
                        btn.setAttribute('data-dirty', dirty ? '1' : '0');
                        btn.hidden = !dirty;
                    };
                    attach(btn, { dirty: target.value !== defaultVal });
                    target.addEventListener('input', sync, signal ? { signal: signal } : undefined);
                    target.addEventListener('change', sync, signal ? { signal: signal } : undefined);
                    btn.addEventListener('click', function () {
                        target!.value = defaultVal;
                        target!.dispatchEvent(new Event('input', { bubbles: true }));
                        target!.dispatchEvent(new Event('change', { bubbles: true }));
                        pulseBtn(btn, timerRef);
                        sync();
                        if (target!.isConnected && typeof target!.focus === 'function') {
                            target!.focus();
                        }
                    }, signal ? { signal: signal } : undefined);
                } else {
                    var dirtyAttr = btn.getAttribute('data-dirty');
                    attach(btn, { dirty: dirtyAttr !== '0' });
                }
                if (signal) {
                    signal.addEventListener('abort', function () {
                        if (timerRef.id) {
                            global.clearTimeout(timerRef.id);
                            timerRef.id = 0;
                        }
                        btn.classList.remove('is-resetting');
                    }, { once: true });
                }
            };
            if (typeof WBUI.mount === 'function') {
                WBUI.mount(btn, 'ResetDot', setup);
            } else if (WBUI.markOnce(btn, 'ResetDot')) {
                setup();
            }
        });
    }

    WBUI.resetDot = {
        create: create,
        attach: attach
    };
    WBUI.register(init);
})(window as WBUIGlobalHost);
