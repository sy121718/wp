/* ui/scrub.ts — 拖拽数值调节（Number Scrub）、档位步进（Detent Stepper）与安全四则算式求值。
 *
 * 借鉴 DawnUI set-07/02 & 25，按 go_wp 底座规范独立重写：
 *   - 按住输入框或关联 <label>（handle）横向拖动即可平滑调值；Shift 精细 0.1×，Alt 加速 10×；
 *   - 轻点（移动 <= 4px）自动退让给原生焦点编辑；拖动中只发 input，松手发一次 change 落盘；
 *   - 输入框内支持四则算式（如 120+24、320/2），回车或失焦由手写递归下降求值器安全结算，零 eval；
 *   - [data-wb-stepper] 容器内的增减按钮支持长按加速换挡（×1 → ×5 → ×25）与边界顶住回弹。
 */
(function (global: WBUIGlobalHost) {
    'use strict';

    var WBUI = ((global.WBUI as WBUIRuntime | undefined) || (global.WBUI = {} as WBUIRuntime)) as WBUIRuntime;
    global.WBUI = WBUI;
    WBUI.controls = WBUI.controls || [];

    var DRAG_THRESHOLD_PX = 4;
    const inputSignals = new WeakMap<HTMLInputElement, AbortSignal>();

    // ── 1. 手写递归下降四则算式求值（零 eval / new Function）─────────────────
    function evalExpr(raw: string): number | null {
        var text = String(raw || '').trim();
        if (!text || !/[+\-*/()]/.test(text)) { return null; }
        // 仅允许数字、小数点、空白与四则括号符号。
        if (/[^0-9.+\-*/()\s]/.test(text)) { return null; }
        // 若只是单纯负号数字（如 -12.5），不当作算式改写。
        if (/^-?\d+(?:\.\d+)?$/.test(text)) { return null; }

        var idx = 0;
        var len = text.length;

        function skipWs(): void {
            while (idx < len && /\s/.test(text[idx])) { idx++; }
        }

        function parseNumber(): number | null {
            skipWs();
            var start = idx;
            var hasDigit = false;
            var hasDot = false;
            while (idx < len) {
                var ch = text[idx];
                if (ch >= '0' && ch <= '9') {
                    hasDigit = true;
                    idx++;
                } else if (ch === '.' && !hasDot) {
                    hasDot = true;
                    idx++;
                } else {
                    break;
                }
            }
            if (!hasDigit || idx === start) { return null; }
            var val = Number(text.slice(start, idx));
            return Number.isFinite(val) ? val : null;
        }

        function parseFactor(): number | null {
            skipWs();
            if (idx >= len) { return null; }
            if (text[idx] === '+') {
                idx++;
                return parseFactor();
            }
            if (text[idx] === '-') {
                idx++;
                var neg = parseFactor();
                return neg === null ? null : -neg;
            }
            if (text[idx] === '(') {
                idx++;
                var inner = parseAddSub();
                skipWs();
                if (inner === null || text[idx] !== ')') { return null; }
                idx++;
                return inner;
            }
            return parseNumber();
        }

        function parseMulDiv(): number | null {
            var left = parseFactor();
            if (left === null) { return null; }
            while (true) {
                skipWs();
                var op = text[idx];
                if (op !== '*' && op !== '/') { break; }
                idx++;
                var right = parseFactor();
                if (right === null) { return null; }
                if (op === '/') {
                    if (Math.abs(right) < 1e-12) { return null; }
                    left = left / right;
                } else {
                    left = left * right;
                }
            }
            return Number.isFinite(left) ? left : null;
        }

        function parseAddSub(): number | null {
            var left = parseMulDiv();
            if (left === null) { return null; }
            while (true) {
                skipWs();
                var op = text[idx];
                if (op !== '+' && op !== '-') { break; }
                idx++;
                var right = parseMulDiv();
                if (right === null) { return null; }
                left = op === '+' ? left + right : left - right;
            }
            return Number.isFinite(left) ? left : null;
        }

        var result = parseAddSub();
        skipWs();
        if (result === null || idx !== len || !Number.isFinite(result)) {
            return null;
        }
        return result;
    }

    function stepDecimals(step: number): number {
        var s = String(step);
        var exp = s.indexOf('e-');
        if (exp >= 0) {
            return parseInt(s.slice(exp + 2), 10) || 0;
        }
        var dot = s.indexOf('.');
        return dot >= 0 ? s.length - dot - 1 : 0;
    }

    function roundToStep(value: number, step: number, min?: number, max?: number): number {
        var out = value;
        if (step > 0 && Number.isFinite(step)) {
            var base = min !== undefined && Number.isFinite(min) ? min : 0;
            out = base + Math.round((out - base) / step) * step;
            var dec = Math.min(6, stepDecimals(step));
            out = Number(out.toFixed(dec));
        }
        if (min !== undefined && Number.isFinite(min) && out < min) { out = min; }
        if (max !== undefined && Number.isFinite(max) && out > max) { out = max; }
        return out;
    }

    function parseNumAttr(raw: string | null | undefined): number | undefined {
        if (raw === null || raw === undefined || raw === '') { return undefined; }
        var n = Number(raw);
        return Number.isFinite(n) ? n : undefined;
    }

    function resolveBounds(input: HTMLInputElement, opts?: WBScrubOptions): {
        min: number | undefined;
        max: number | undefined;
        step: number;
    } {
        var dynMin = parseNumAttr(input.getAttribute('data-scrub-min'));
        var dynMax = parseNumAttr(input.getAttribute('data-scrub-max'));
        var dynStep = parseNumAttr(input.getAttribute('data-scrub-step'));
        var min = dynMin !== undefined ? dynMin : (opts && opts.min !== undefined ? opts.min : parseNumAttr(input.min || input.getAttribute('data-min')));
        var max = dynMax !== undefined ? dynMax : (opts && opts.max !== undefined ? opts.max : parseNumAttr(input.max || input.getAttribute('data-max')));
        var stepRaw = dynStep !== undefined ? dynStep : (opts && opts.step !== undefined ? opts.step : parseNumAttr(input.step || input.getAttribute('data-step')));
        var step = stepRaw !== undefined && stepRaw > 0 ? stepRaw : 1;
        return { min: min, max: max, step: step };
    }

    function emit(el: HTMLElement, name: string): void {
        el.dispatchEvent(new Event(name, { bubbles: true }));
    }

    function bindDragTarget(target: HTMLElement, input: HTMLInputElement, opts: WBScrubOptions, signal: AbortSignal): void {
        target.setAttribute('data-wb-scrub-handle', '1');
        var pxPerStep = Math.max(2, opts.pixelsPerStep || 6);

        target.addEventListener('pointerdown', function (ev: PointerEvent) {
            if (ev.button !== 0) { return; }
            if (input.disabled || input.readOnly) { return; }
            // 在输入框本体已有焦点时，把鼠标留给文本选区与光标定位，避免干扰打字。
            if (target === input && document.activeElement === input) { return; }

            var rawTrim = input.value.trim();
            var parsed = Number(rawTrim);
            var isNumeric = rawTrim !== '' && Number.isFinite(parsed);
            if (!isNumeric && !opts.allowNonNumeric) {
                parsed = 0;
            }
            var bounds = resolveBounds(input, opts);
            var startVal = isNumeric
                ? parsed
                : (opts.fallback !== undefined ? opts.fallback : (bounds.min !== undefined && bounds.min > 0 ? bounds.min : 0));

            var startX = ev.clientX;
            var dragging = false;
            var lastVal = startVal;
            var dragCtrl = new AbortController();

            var cleanup = function () {
                dragCtrl.abort();
                document.documentElement.removeAttribute('data-wb-scrubbing');
                input.removeAttribute('data-scrub-active');
                target.removeAttribute('data-scrub-active');
                input.style.removeProperty('--scrub-delta');
            };

            signal.addEventListener('abort', cleanup, { once: true, signal: dragCtrl.signal });

            var onMove = function (moveEv: PointerEvent) {
                var dx = moveEv.clientX - startX;
                if (!dragging) {
                    if (Math.abs(dx) < DRAG_THRESHOLD_PX) { return; }
                    dragging = true;
                    document.documentElement.setAttribute('data-wb-scrubbing', '1');
                    input.setAttribute('data-scrub-active', '1');
                    target.setAttribute('data-scrub-active', '1');
                    if (typeof target.setPointerCapture === 'function') {
                        try { target.setPointerCapture(ev.pointerId); } catch (_) {}
                    }
                    // 拖离焦点避免浏览器选中文本干扰。
                    if (document.activeElement === input && typeof input.blur === 'function') {
                        input.blur();
                    }
                }
                moveEv.preventDefault();
                var b = resolveBounds(input, opts);
                var mult = moveEv.shiftKey ? 0.1 : (moveEv.altKey ? 10 : 1);
                var effectiveStep = b.step * mult;
                var deltaSteps = dx / pxPerStep;
                var next = roundToStep(startVal + deltaSteps * effectiveStep, effectiveStep, b.min, b.max);
                if (next !== lastVal) {
                    lastVal = next;
                    input.value = String(next);
                    emit(input, 'input');
                }
                var clampedPx = Math.max(-18, Math.min(18, Math.round(dx * 0.18)));
                input.style.setProperty('--scrub-delta', clampedPx + 'px');
            };

            var onEnd = function () {
                var wasDragging = dragging;
                cleanup();
                if (wasDragging) {
                    // 仅抑制本轮松手紧随的原生 click，宏任务后自动解除，防止吞掉下一次正常点击。
                    var clickCtrl = new AbortController();
                    target.addEventListener('click', function (clickEv: Event) {
                        clickEv.preventDefault();
                        clickEv.stopImmediatePropagation();
                        clickCtrl.abort();
                    }, { capture: true, once: true, signal: clickCtrl.signal });
                    signal.addEventListener('abort', function () { clickCtrl.abort(); }, { once: true, signal: clickCtrl.signal });
                    global.setTimeout(function () { clickCtrl.abort(); }, 0);
                    emit(input, 'change');
                }
            };

            var onCancel = function () {
                var wasDragging = dragging;
                cleanup();
                if (wasDragging && input.value !== String(startVal)) {
                    input.value = String(startVal);
                    emit(input, 'input');
                }
            };

            var onKeyCancel = function (kev: KeyboardEvent) {
                if (kev.key === 'Escape' && dragging) {
                    kev.preventDefault();
                    kev.stopPropagation();
                    onCancel();
                }
            };

            global.addEventListener('pointermove', onMove as EventListener, { signal: dragCtrl.signal });
            global.addEventListener('pointerup', onEnd, { signal: dragCtrl.signal });
            global.addEventListener('pointercancel', onCancel, { signal: dragCtrl.signal });
            target.addEventListener('lostpointercapture', onCancel, { signal: dragCtrl.signal });
            global.addEventListener('keydown', onKeyCancel as EventListener, { capture: true, signal: dragCtrl.signal });
        }, { signal });
    }

    function attach(input: HTMLInputElement, opts?: WBScrubOptions): () => void {
        var options = opts || {};
        let releaseInput = () => {};
        let releaseHandle = () => {};
        WBUI.mount(input, 'Scrub', (signal, release) => {
            releaseInput = release;
            inputSignals.set(input, signal);
            input.setAttribute('data-wb-scrub', '1');
            bindDragTarget(input, input, options, signal);

            var applyFormula = function () {
                var val = evalExpr(input.value);
                if (val === null) { return; }
                var b = resolveBounds(input, options);
                var rounded = roundToStep(val, b.step, b.min, b.max);
                input.value = String(rounded);
                emit(input, 'input');
                emit(input, 'change');
            };

            input.addEventListener('keydown', function (ev: KeyboardEvent) {
                if (ev.key === 'Enter') {
                    var val = evalExpr(input.value);
                    if (val !== null) {
                        ev.preventDefault();
                        applyFormula();
                    }
                }
            }, { signal });

            input.addEventListener('blur', applyFormula, { signal });
        }, options.signal);

        const handle = options.handle;
        if (handle && handle !== input) {
            WBUI.mount(handle, 'ScrubHandle', (signal, release) => {
                releaseHandle = release;
                inputSignals.get(input)?.addEventListener('abort', release, { once: true, signal });
                bindDragTarget(handle, input, options, signal);
            }, options.signal);
        }
        return function () {
            releaseHandle();
            releaseInput();
        };
    }

    // ── 2. 档位步进（Detent Stepper：[data-wb-stepper]）───────────────────────
    function setupStepper(host: HTMLElement, signal: AbortSignal): void {
        const input = host.querySelector<HTMLInputElement>('input');
        var decBtn = host.querySelector<HTMLButtonElement>('[data-stepper-dec]');
        var incBtn = host.querySelector<HTMLButtonElement>('[data-stepper-inc]');
        if (!input || (!decBtn && !incBtn)) { return; }

        attach(input, { signal });

        let pulseTimer = 0;
        signal.addEventListener('abort', () => {
            global.clearTimeout(pulseTimer);
            host.classList.remove('is-at-limit');
        }, { once: true });
        const pulseLimit = function () {
            host.classList.remove('is-at-limit');
            void host.offsetWidth;
            host.classList.add('is-at-limit');
            global.clearTimeout(pulseTimer);
            pulseTimer = global.setTimeout(function () {
                host.classList.remove('is-at-limit');
            }, 260);
        };

        const bindStepBtn = function (btn: HTMLButtonElement | null, dir: -1 | 1) {
            if (!btn) { return; }
            const targetBtn = btn;
            var holdTimer = 0;
            var repeatTimer = 0;
            var startedAt = 0;
            var changed = false;

            const stop = function () {
                if (holdTimer) { global.clearTimeout(holdTimer); holdTimer = 0; }
                if (repeatTimer) { global.clearTimeout(repeatTimer); repeatTimer = 0; }
                if (changed) {
                    changed = false;
                    emit(input, 'change');
                }
            };

            signal.addEventListener('abort', () => { changed = false; stop(); }, { once: true });
            const stepOnce = function (mult: number) {
                var b = resolveBounds(input);
                var cur = Number(input.value);
                if (!Number.isFinite(cur)) {
                    cur = b.min !== undefined ? b.min : 0;
                }
                var delta = b.step * mult * dir;
                var base = b.min !== undefined && Number.isFinite(b.min) ? b.min : 0;
                var next = mult > 1
                    ? base + Math.round((cur + delta - base) / (b.step * mult)) * (b.step * mult)
                    : cur + delta;
                next = roundToStep(next, b.step, b.min, b.max);
                if (next === cur) {
                    pulseLimit();
                    return;
                }
                input.value = String(next);
                changed = true;
                emit(input, 'input');
            };

            const scheduleRepeat = function () {
                var elapsed = Date.now() - startedAt;
                var mult = elapsed > 1800 ? 25 : (elapsed > 750 ? 5 : 1);
                stepOnce(mult);
                if (signal.aborted) return;
                var interval = elapsed > 1800 ? 60 : (elapsed > 750 ? 85 : 115);
                repeatTimer = global.setTimeout(scheduleRepeat, interval);
            };

            targetBtn.addEventListener('pointerdown', function (ev: PointerEvent) {
                if (ev.button !== 0 || targetBtn.disabled || input.disabled) { return; }
                startedAt = Date.now();
                changed = false;
                stepOnce(1);
                if (signal.aborted) return;
                holdTimer = global.setTimeout(scheduleRepeat, 340);
            }, { signal });

            targetBtn.addEventListener('pointerup', stop, { signal });
            targetBtn.addEventListener('pointercancel', stop, { signal });
            targetBtn.addEventListener('lostpointercapture', stop, { signal });
            targetBtn.addEventListener('blur', stop, { signal });
            targetBtn.addEventListener('click', function (ev: Event) {
                // 鼠标路径已由 pointerdown 步进；键盘 Enter/Space 触发的 click detail===0 需补执行一次。
                if ((ev as MouseEvent).detail === 0) {
                    stepOnce(1);
                    emit(input, 'change');
                }
            }, { signal });
        };

        bindStepBtn(decBtn, -1);
        bindStepBtn(incBtn, 1);
    }

    function init(root: ParentNode): void {
        WBUI.eachInScope<HTMLInputElement>(root, 'input[data-wb-scrub]', attach);
        WBUI.eachInScope<HTMLElement>(root, '[data-wb-scrub-for]', handle => {
            const id = handle.getAttribute('data-wb-scrub-for');
            const target = id && document.getElementById(id);
            if (target instanceof HTMLInputElement) attach(target, { handle });
        });
        WBUI.eachInScope<HTMLElement>(root, '[data-wb-stepper]', host => {
            WBUI.mount(host, 'Stepper', signal => setupStepper(host, signal));
        });
    }

    WBUI.scrub = {
        attach: attach,
        evalExpr: evalExpr
    };
    WBUI.register(init);
})(window as WBUIGlobalHost);
