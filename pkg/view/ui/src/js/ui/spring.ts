/* ui/spring.ts — 物理弹簧求解器与核心微交互原语。
 *
 * 提供全站（后台、编辑器检查器、访客静态产物）共享的 4 组底层原语：
 *   1. WBUI.spring        —— 帧率无关的阻尼弹簧求解器与 rAF 驱动器（支持速度继承与打断）；
 *   2. WBUI.motion.stretch     —— 领跑/拖尾滑块变量同步（Tabs / Segmented / 指示条）；
 *   3. WBUI.motion.inTriangle / createIntent —— 安全三角斜滑判定与意图延时控制器；
 *   4. WBUI.motion.holdConfirm —— 按住充能确认 + 松手弹簧物理回卷（含 [data-hold-confirm] 声明式增强）。
 */
(function (global: WBUIGlobalHost) {
    'use strict';

    var WBUI = ((global.WBUI as WBUIRuntime | undefined) || (global.WBUI = {} as WBUIRuntime)) as WBUIRuntime;
    global.WBUI = WBUI;
    WBUI.controls = WBUI.controls || [];

    var TAU = Math.PI * 2;
    var MAX_DT = 0.064;
    var SUBSTEP_HZ = 240;

    function nowMs(): number {
        if (global.performance && typeof global.performance.now === 'function') {
            return global.performance.now();
        }
        return Date.now();
    }

    function defaultReducedMotion(): boolean {
        if (WBUI.motion && typeof WBUI.motion.prefersReduced === 'function') {
            return WBUI.motion.prefersReduced();
        }
        return typeof global.matchMedia === 'function' &&
            global.matchMedia('(prefers-reduced-motion: reduce)').matches;
    }

    function sanitizeNumber(v: number, fallback: number): number {
        return typeof v === 'number' && Number.isFinite(v) ? v : fallback;
    }

    // ── 1. 阻尼弹簧求解器（response + damping）───────────────────────────────
    function createSpring(initial?: number, opts?: WBSpringOptions): WBSpringInstance {
        var initVal = sanitizeNumber(initial !== undefined ? initial : 0, 0);
        var precision = Math.max(1e-6, sanitizeNumber(opts && opts.precision !== undefined ? opts.precision : 0.001, 0.001));
        var isReduced = (opts && opts.reducedMotion) || defaultReducedMotion;

        var k = 0;
        var c = 0;

        var inst: WBSpringInstance = {
            value: initVal,
            target: initVal,
            velocity: 0,
            tune: function (response: number, damping: number): WBSpringInstance {
                var r = Math.max(0.02, sanitizeNumber(response, 0.34));
                var d = Math.max(0.05, sanitizeNumber(damping, 0.82));
                var omega = TAU / r;
                k = omega * omega;
                c = 2 * d * omega;
                return inst;
            },
            to: function (target: number, velocity?: number): WBSpringInstance {
                inst.target = sanitizeNumber(target, inst.target);
                if (velocity !== undefined) {
                    inst.velocity = sanitizeNumber(velocity, inst.velocity);
                }
                return inst;
            },
            jump: function (value: number): WBSpringInstance {
                var next = sanitizeNumber(value, inst.value);
                inst.value = next;
                inst.target = next;
                inst.velocity = 0;
                return inst;
            },
            settled: function (): boolean {
                return Math.abs(inst.value - inst.target) <= precision &&
                    Math.abs(inst.velocity) <= precision;
            },
            step: function (dt: number): number {
                if (isReduced()) {
                    inst.jump(inst.target);
                    return inst.value;
                }
                if (inst.settled()) {
                    inst.value = inst.target;
                    inst.velocity = 0;
                    return inst.value;
                }
                var clamped = Math.max(0, Math.min(MAX_DT, sanitizeNumber(dt, 0)));
                if (clamped <= 0) {
                    return inst.value;
                }
                var steps = Math.max(1, Math.ceil(clamped * SUBSTEP_HZ));
                var h = clamped / steps;
                for (var i = 0; i < steps; i++) {
                    var force = -k * (inst.value - inst.target) - c * inst.velocity;
                    inst.velocity += force * h;
                    inst.value += inst.velocity * h;
                }
                if (inst.settled()) {
                    inst.value = inst.target;
                    inst.velocity = 0;
                }
                return inst.value;
            }
        };

        inst.tune(
            opts && opts.response !== undefined ? opts.response : 0.34,
            opts && opts.damping !== undefined ? opts.damping : 0.82
        );
        return inst;
    }

    function animateSpring(opts: WBSpringAnimateOptions): WBSpringHandle {
        var from = opts.from !== undefined ? opts.from : 0;
        var spring = createSpring(from, opts);
        var isReduced = opts.reducedMotion || defaultReducedMotion;
        var rafId = 0;
        var lastAt = 0;
        var active = false;
        var disposed = false;

        function cancelFrame(): void {
            if (rafId && typeof global.cancelAnimationFrame === 'function') {
                global.cancelAnimationFrame(rafId);
            }
            rafId = 0;
            active = false;
        }

        if (opts.signal) {
            if (opts.signal.aborted) {
                disposed = true;
            } else {
                opts.signal.addEventListener('abort', function () {
                    disposed = true;
                    cancelFrame();
                }, { once: true });
            }
        }

        function tick(frameMs: number): void {
            if (disposed || !active) { return; }
            var now = typeof frameMs === 'number' && Number.isFinite(frameMs) ? frameMs : nowMs();
            var dt = lastAt > 0 ? (now - lastAt) / 1000 : (1 / 60);
            lastAt = now;
            var val = spring.step(dt);
            opts.onUpdate(val, spring.velocity);
            if (spring.settled()) {
                active = false;
                rafId = 0;
                if (opts.onComplete) { opts.onComplete(); }
                return;
            }
            if (typeof global.requestAnimationFrame === 'function') {
                rafId = global.requestAnimationFrame(tick);
            }
        }

        function start(): void {
            if (disposed) { return; }
            if (isReduced() || typeof global.requestAnimationFrame !== 'function') {
                cancelFrame();
                spring.jump(spring.target);
                opts.onUpdate(spring.value, 0);
                if (opts.onComplete) { opts.onComplete(); }
                return;
            }
            if (spring.settled()) {
                opts.onUpdate(spring.value, 0);
                if (opts.onComplete) { opts.onComplete(); }
                return;
            }
            if (!active) {
                active = true;
                lastAt = nowMs();
                rafId = global.requestAnimationFrame(tick);
            }
        }

        var handle: WBSpringHandle = {
            to: function (target: number, velocity?: number): void {
                if (disposed) { return; }
                spring.to(target, velocity);
                start();
            },
            jump: function (value: number): void {
                cancelFrame();
                spring.jump(value);
                if (!disposed) {
                    opts.onUpdate(spring.value, 0);
                }
            },
            stop: function (): void {
                cancelFrame();
            },
            value: function (): number {
                return spring.value;
            },
            target: function (): number {
                return spring.target;
            },
            running: function (): boolean {
                return active;
            }
        };

        if (opts.to !== undefined && opts.to !== from) {
            handle.to(opts.to, opts.velocity);
        } else if (opts.velocity) {
            spring.velocity = sanitizeNumber(opts.velocity, 0);
            start();
        }
        return handle;
    }

    var springApi: WBSpringApi = {
        create: createSpring,
        animate: animateSpring
    };
    WBUI.spring = springApi;

    // ── 2. 领跑/拖尾滑块过渡（stretch）───────────────────────────────────────
    function stretch(host: HTMLElement, opts: WBStretchOptions): void {
        if (!host || !opts) { return; }
        var prefix = opts.varPrefix || 'seg';
        var x = Math.round(sanitizeNumber(opts.x, 0));
        var w = Math.max(0, Math.round(sanitizeNumber(opts.width, 0)));
        if (w <= 0) { return; }

        if (opts.fromX !== undefined && opts.fromX !== x) {
            host.setAttribute('data-' + prefix + '-dir', x > opts.fromX ? 'right' : 'left');
        }
        if (opts.animate && !defaultReducedMotion()) {
            host.setAttribute('data-' + prefix + '-animated', '1');
        } else if (opts.animate === false) {
            host.removeAttribute('data-' + prefix + '-animated');
        }
        host.style.setProperty('--' + prefix + '-x', x + 'px');
        host.style.setProperty('--' + prefix + '-w', w + 'px');
        if (opts.y !== undefined) {
            host.style.setProperty('--' + prefix + '-y', Math.round(sanitizeNumber(opts.y, 0)) + 'px');
        }
        if (opts.height !== undefined) {
            host.style.setProperty('--' + prefix + '-h', Math.max(0, Math.round(sanitizeNumber(opts.height, 0))) + 'px');
        }
        host.setAttribute('data-' + prefix + '-ready', '1');
    }

    // ── 3. 安全三角（Safe-Triangle）& 意图延时控制器（createIntent）────────
    function crossSign(p: WBPoint2D, a: WBPoint2D, b: WBPoint2D): number {
        return (p.x - b.x) * (a.y - b.y) - (a.x - b.x) * (p.y - b.y);
    }

    function inTriangle(p: WBPoint2D, a: WBPoint2D, b: WBPoint2D, c: WBPoint2D): boolean {
        if (!p || !a || !b || !c) { return false; }
        // 退化三角形（面积接近 0）直接判否，避免共线点误锁菜单。
        var area2 = Math.abs((b.x - a.x) * (c.y - a.y) - (c.x - a.x) * (b.y - a.y));
        if (area2 < 1e-3) { return false; }
        var d1 = crossSign(p, a, b);
        var d2 = crossSign(p, b, c);
        var d3 = crossSign(p, c, a);
        var hasNeg = d1 < 0 || d2 < 0 || d3 < 0;
        var hasPos = d1 > 0 || d2 > 0 || d3 > 0;
        return !(hasNeg && hasPos);
    }

    function createIntent(opts?: WBIntentOptions): WBIntentController {
        var enterDelay = Math.max(0, sanitizeNumber(opts && opts.enterDelay !== undefined ? opts.enterDelay : 80, 80));
        var leaveDelay = Math.max(0, sanitizeNumber(opts && opts.leaveDelay !== undefined ? opts.leaveDelay : 140, 140));
        var enterTimer = 0;
        var leaveTimer = 0;
        var isActive = false;
        var disposed = false;

        function clearTimers(): void {
            if (enterTimer) { global.clearTimeout(enterTimer); enterTimer = 0; }
            if (leaveTimer) { global.clearTimeout(leaveTimer); leaveTimer = 0; }
        }

        if (opts && opts.signal) {
            if (opts.signal.aborted) {
                disposed = true;
            } else {
                opts.signal.addEventListener('abort', function () {
                    disposed = true;
                    clearTimers();
                }, { once: true });
            }
        }

        return {
            enter: function (): void {
                if (disposed) { return; }
                if (leaveTimer) { global.clearTimeout(leaveTimer); leaveTimer = 0; }
                if (isActive || enterTimer) { return; }
                if (enterDelay <= 0) {
                    isActive = true;
                    if (opts && opts.onEnter) { opts.onEnter(); }
                    return;
                }
                enterTimer = global.setTimeout(function () {
                    enterTimer = 0;
                    if (disposed || isActive) { return; }
                    isActive = true;
                    if (opts && opts.onEnter) { opts.onEnter(); }
                }, enterDelay);
            },
            leave: function (): void {
                if (disposed) { return; }
                if (enterTimer) { global.clearTimeout(enterTimer); enterTimer = 0; }
                if (!isActive || leaveTimer) { return; }
                if (leaveDelay <= 0) {
                    isActive = false;
                    if (opts && opts.onLeave) { opts.onLeave(); }
                    return;
                }
                leaveTimer = global.setTimeout(function () {
                    leaveTimer = 0;
                    if (disposed || !isActive) { return; }
                    isActive = false;
                    if (opts && opts.onLeave) { opts.onLeave(); }
                }, leaveDelay);
            },
            cancel: function (): void {
                clearTimers();
            },
            active: function (): boolean {
                return isActive;
            }
        };
    }

    // ── 4. 按住确认 + 松手物理回卷（holdConfirm）──────────────────────────────
    function holdConfirm(el: HTMLElement, opts?: WBHoldConfirmOptions): WBHoldConfirmHandle {
        var options = opts || {};
        var duration = Math.max(120, sanitizeNumber(options.duration !== undefined ? options.duration : 900, 900));
        var ctrl = new AbortController();
        var progress = 0;
        var holding = false;
        var confirmed = false;
        var holdRaf = 0;
        var lastHoldAt = 0;
        var resetTimer = 0;
        var rewindHandle: WBSpringHandle | null = null;

        if (options.signal) {
            if (options.signal.aborted) {
                ctrl.abort();
            } else {
                options.signal.addEventListener('abort', function () {
                    destroy();
                }, { once: true });
            }
        }

        function setProgress(next: number): void {
            var clamped = Math.max(0, Math.min(1, next));
            progress = clamped;
            if (clamped <= 0) {
                el.style.removeProperty('--hold-p');
            } else {
                el.style.setProperty('--hold-p', clamped.toFixed(4));
            }
            if (options.onProgress) { options.onProgress(clamped); }
        }

        function stopHoldLoop(): void {
            if (holdRaf && typeof global.cancelAnimationFrame === 'function') {
                global.cancelAnimationFrame(holdRaf);
            }
            holdRaf = 0;
        }

        function stopRewind(): void {
            if (rewindHandle) {
                rewindHandle.stop();
                rewindHandle = null;
            }
        }

        function finishConfirm(): void {
            holding = false;
            confirmed = true;
            stopHoldLoop();
            stopRewind();
            setProgress(1);
            el.setAttribute('data-hold-state', 'confirmed');
            el.dispatchEvent(new CustomEvent('wbui:hold-confirmed', { bubbles: true }));
            if (options.onConfirm) { options.onConfirm(); }
            if (resetTimer) { global.clearTimeout(resetTimer); }
            resetTimer = global.setTimeout(function () {
                resetTimer = 0;
                confirmed = false;
                setProgress(0);
                el.removeAttribute('data-hold-state');
            }, defaultReducedMotion() ? 60 : 520);
        }

        function beginHold(): void {
            if (ctrl.signal.aborted || holding || confirmed) { return; }
            if ((el as HTMLButtonElement).disabled || el.getAttribute('aria-disabled') === 'true') { return; }
            if (resetTimer) { global.clearTimeout(resetTimer); resetTimer = 0; }
            stopRewind();
            holding = true;
            el.setAttribute('data-hold-state', 'holding');

            const rafFn = global.requestAnimationFrame;
            if (defaultReducedMotion() || typeof rafFn !== 'function') {
                // 无 rAF / 减动效环境用定时器保持按住语义，不瞬间误提交。
                lastHoldAt = nowMs();
                resetTimer = global.setTimeout(function () {
                    resetTimer = 0;
                    if (holding) { finishConfirm(); }
                }, duration);
                return;
            }

            lastHoldAt = nowMs();
            const stepHold = function (frameMs: number): void {
                if (!holding || ctrl.signal.aborted) { return; }
                var now = typeof frameMs === 'number' && Number.isFinite(frameMs) ? frameMs : nowMs();
                var dtMs = Math.max(0, Math.min(64, now - lastHoldAt));
                lastHoldAt = now;
                var next = progress + dtMs / duration;
                if (next >= 1) {
                    finishConfirm();
                    return;
                }
                setProgress(next);
                holdRaf = rafFn.call(global, stepHold);
            };
            holdRaf = rafFn.call(global, stepHold);
        }

        function cancelHold(): void {
            if (!holding) { return; }
            holding = false;
            stopHoldLoop();
            if (resetTimer) { global.clearTimeout(resetTimer); resetTimer = 0; }
            if (progress <= 0 || defaultReducedMotion() || typeof global.requestAnimationFrame !== 'function') {
                setProgress(0);
                el.removeAttribute('data-hold-state');
                if (options.onCancel) { options.onCancel(); }
                return;
            }
            el.setAttribute('data-hold-state', 'rewinding');
            var triggeredCancel = false;
            rewindHandle = animateSpring({
                from: progress,
                to: 0,
                response: 0.28,
                damping: 0.72,
                signal: ctrl.signal,
                onUpdate: function (val: number): void {
                    setProgress(Math.max(0, val));
                },
                onComplete: function (): void {
                    rewindHandle = null;
                    setProgress(0);
                    el.removeAttribute('data-hold-state');
                    if (!triggeredCancel) {
                        triggeredCancel = true;
                        if (options.onCancel) { options.onCancel(); }
                    }
                }
            });
        }

        function destroy(): void {
            holding = false;
            stopHoldLoop();
            stopRewind();
            if (resetTimer) { global.clearTimeout(resetTimer); resetTimer = 0; }
            setProgress(0);
            el.removeAttribute('data-hold-state');
            ctrl.abort();
        }

        el.addEventListener('pointerdown', function (ev: PointerEvent) {
            if (ev.button !== 0) { return; }
            if (typeof el.setPointerCapture === 'function') {
                try { el.setPointerCapture(ev.pointerId); } catch (_) {}
            }
            beginHold();
        }, { signal: ctrl.signal });

        el.addEventListener('pointerup', function () { cancelHold(); }, { signal: ctrl.signal });
        el.addEventListener('pointercancel', function () { cancelHold(); }, { signal: ctrl.signal });
        el.addEventListener('lostpointercapture', function () { cancelHold(); }, { signal: ctrl.signal });
        el.addEventListener('blur', function () { cancelHold(); }, { signal: ctrl.signal });

        el.addEventListener('keydown', function (ev: KeyboardEvent) {
            if (ev.repeat) { return; }
            if (ev.key === ' ' || ev.key === 'Enter') {
                ev.preventDefault();
                beginHold();
            }
        }, { signal: ctrl.signal });

        el.addEventListener('keyup', function (ev: KeyboardEvent) {
            if (ev.key === ' ' || ev.key === 'Enter') {
                cancelHold();
            }
        }, { signal: ctrl.signal });

        return {
            progress: function (): number { return progress; },
            cancel: cancelHold,
            destroy: destroy
        };
    }

    // 保留 primitives.ts 既有的 prefersReduced/canTransitionDisplay/supportsTopLayerExit/cancel/close，只增补新原语。
    var motionTarget: Partial<WBUIMotionApi> = WBUI.motion || {};
    motionTarget.spring = springApi;
    motionTarget.stretch = stretch;
    motionTarget.inTriangle = inTriangle;
    motionTarget.createIntent = createIntent;
    motionTarget.holdConfirm = holdConfirm;
    WBUI.motion = motionTarget as WBUIMotionApi;

    // 声明式 [data-hold-confirm]：需要按住达到阈值才真正派发 click；防止误点触发危险操作。
    function initHoldConfirm(root: ParentNode): void {
        WBUI.each(WBUI.$$<HTMLElement>('[data-hold-confirm]', root), function (el) {
            var setup = function (signal?: AbortSignal) {
                var rawMs = parseInt(el.getAttribute('data-hold-confirm') || '', 10);
                var ms = Number.isFinite(rawMs) && rawMs >= 120 ? rawMs : 850;
                var allowClick = false;

                el.addEventListener('click', function (ev: Event) {
                    if (allowClick) {
                        allowClick = false;
                        return;
                    }
                    ev.preventDefault();
                    ev.stopImmediatePropagation();
                }, signal ? { capture: true, signal: signal } : { capture: true });

                holdConfirm(el, {
                    duration: ms,
                    signal: signal,
                    onConfirm: function (): void {
                        allowClick = true;
                        el.click();
                    }
                });
            };

            if (typeof WBUI.mount === 'function') {
                WBUI.mount(el, 'HoldConfirm', setup);
            } else if (WBUI.markOnce(el, 'HoldConfirm')) {
                setup();
            }
        });
    }

    WBUI.register(initHoldConfirm);
})(window as WBUIGlobalHost);
