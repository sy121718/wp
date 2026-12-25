/* ui/vernier.ts — 游标精细滑块（Vernier Slider）与速度倾斜读数气泡（Tilt Bubble）。
 *
 * 借鉴 DawnUI set-07/01-vernier-slider & set-05/07-tilt-slider，独立重写：
 *   - 保留原生 <input type="range"> 的全部语义、键盘导航与表单值；
 *   - 拖动时指针垂直偏离轨道越多，微调精度越高（1× → 0.5× → 0.2× → 0.1× 卡尺档位）；
 *   - 拖动过程中在轨道上方展示轻量游标读数气泡，由 WBUI.spring 驱动横向速度倾斜摆角；
 *   - 减动效模式关闭倾斜与弹性，保留精细微调与静态读数反馈。
 */
(function (global: WBUIGlobalHost) {
    'use strict';

    var WBUI = ((global.WBUI as WBUIRuntime | undefined) || (global.WBUI = {} as WBUIRuntime)) as WBUIRuntime;
    global.WBUI = WBUI;
    WBUI.controls = WBUI.controls || [];


    function numOr(raw: string, fallback: number): number {
        var n = Number(raw);
        return raw !== '' && Number.isFinite(n) ? n : fallback;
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

    function precisionTier(dy: number): { scale: number; label: string } {
        if (dy >= 128) { return { scale: 0.1, label: '0.1×' }; }
        if (dy >= 72) { return { scale: 0.2, label: '0.2×' }; }
        if (dy >= 28) { return { scale: 0.5, label: '0.5×' }; }
        return { scale: 1, label: '' };
    }

    function prefersReduced(): boolean {
        return !!(WBUI.motion && typeof WBUI.motion.prefersReduced === 'function' && WBUI.motion.prefersReduced());
    }

    function attach(slider: HTMLInputElement, opts?: WBVernierOptions): () => void {
        var options = opts || {};
        let dispose = () => {};
        WBUI.mount(slider, 'Vernier', (signal, release) => {
            dispose = release;
            setup(slider, options, signal);
        }, options.signal);
        return dispose;
    }

    function setup(slider: HTMLInputElement, options: WBVernierOptions, signal: AbortSignal): void {
        slider.setAttribute('data-wb-vernier', '1');

        var readUnit = function (): string {
            if (!options.unit) {
                return slider.getAttribute('data-vernier-unit') || '';
            }
            return typeof options.unit === 'function' ? options.unit() : options.unit;
        };

        slider.addEventListener('pointerdown', function (ev: PointerEvent) {
            if (ev.button !== 0 || slider.disabled) { return; }

            var rect = slider.getBoundingClientRect();
            if (!rect.width) { return; }
            var trackCenterY = rect.top + rect.height / 2;
            var min = numOr(slider.min, 0);
            var max = numOr(slider.max, 100);
            if (max <= min) { return; }
            var baseStep = Math.max(1e-6, numOr(slider.step, 1));
            var baseDecimals = Math.min(4, stepDecimals(baseStep));

            var dragCtrl = new AbortController();
            // 创建视口固定定位读数气泡。
            var tip = document.createElement('div');
            tip.className = 'wb-vernier-tip';
            tip.setAttribute('aria-hidden', 'true');
            var valEl = document.createElement('span');
            valEl.className = 'wb-vernier-val';
            var scaleEl = document.createElement('span');
            scaleEl.className = 'wb-vernier-scale';
            scaleEl.hidden = true;
            tip.appendChild(valEl);
            tip.appendChild(scaleEl);
            document.body.appendChild(tip);

            var tiltSpring = (WBUI.spring && !prefersReduced())
                ? WBUI.spring.animate({
                    from: 0,
                    to: 0,
                    response: 0.28,
                    damping: 0.72,
                    signal: dragCtrl.signal,
                    onUpdate: function (deg: number) {
                        tip.style.setProperty('--tip-tilt', deg.toFixed(2) + 'deg');
                    }
                })
                : null;

            var lastX = ev.clientX;
            var lastTime = Date.now();
            var startRaw = slider.value;
            var virtualVal = numOr(slider.value, min);
            var precisionActive = false;
            var lastSent = slider.value;

            var positionTip = function (tierLabel: string) {
                var r = slider.getBoundingClientRect();
                var curVal = numOr(slider.value, min);
                var ratio = Math.max(0, Math.min(1, (curVal - min) / (max - min)));
                var pad = 8;
                var px = r.left + pad + ratio * Math.max(0, r.width - pad * 2);
                var py = r.top - 8;
                tip.style.left = Math.round(px) + 'px';
                tip.style.top = Math.round(py) + 'px';
                var unit = readUnit();
                valEl.textContent = slider.value + unit;
                if (tierLabel) {
                    scaleEl.textContent = tierLabel;
                    scaleEl.hidden = false;
                    tip.setAttribute('data-fine', '1');
                } else {
                    scaleEl.hidden = true;
                    tip.removeAttribute('data-fine');
                }
            };

            positionTip('');
            tip.setAttribute('data-open', '1');

            var cleanup = function () {
                dragCtrl.abort();
                if (tiltSpring) { tiltSpring.stop(); }
                slider.removeAttribute('data-vernier-fine');
                if (tip.parentNode) {
                    tip.removeAttribute('data-open');
                    tip.parentNode.removeChild(tip);
                }
            };

            signal.addEventListener('abort', cleanup, { once: true, signal: dragCtrl.signal });

            // 原生拖拽（1× 精度）时同步虚拟游标值并刷新气泡。
            slider.addEventListener('input', function () {
                if (!precisionActive) {
                    virtualVal = numOr(slider.value, min);
                    positionTip('');
                }
            }, { signal: dragCtrl.signal });

            var onMove = function (moveEv: PointerEvent) {
                var dy = Math.abs(moveEv.clientY - trackCenterY);
                var tier = precisionTier(dy);
                var dx = moveEv.clientX - lastX;
                var now = Date.now();
                var dtMs = Math.max(8, now - lastTime);
                lastX = moveEv.clientX;
                lastTime = now;

                if (tiltSpring && Math.abs(dx) > 0.2) {
                    var vx = (dx / dtMs) * 16;
                    var targetTilt = Math.max(-14, Math.min(14, vx * 1.1));
                    tiltSpring.to(targetTilt);
                    tiltSpring.to(0);
                }

                if (tier.scale < 1) {
                    if (!precisionActive) {
                        precisionActive = true;
                        virtualVal = numOr(slider.value, min);
                        slider.setAttribute('data-vernier-fine', tier.label);
                        if (typeof slider.setPointerCapture === 'function') {
                            try { slider.setPointerCapture(ev.pointerId); } catch (_) {}
                        }
                    } else {
                        slider.setAttribute('data-vernier-fine', tier.label);
                    }
                    // 进入游标微调后阻断原生 range 跳回指针绝对位置。
                    moveEv.preventDefault();
                    var span = max - min;
                    var deltaVal = (dx / Math.max(40, rect.width)) * span * tier.scale;
                    virtualVal = Math.max(min, Math.min(max, virtualVal + deltaVal));
                    var fineStep = Math.max(1e-4, baseStep * tier.scale);
                    var snapped = min + Math.round((virtualVal - min) / fineStep) * fineStep;
                    snapped = Math.max(min, Math.min(max, snapped));
                    var fineDecimals = Math.min(4, Math.max(baseDecimals, tier.scale < 1 ? baseDecimals + 1 : baseDecimals));
                    var formatted = String(Number(snapped.toFixed(fineDecimals)));
                    if (formatted !== slider.value) {
                        slider.value = formatted;
                        lastSent = formatted;
                        slider.dispatchEvent(new Event('input', { bubbles: true }));
                    }
                } else if (precisionActive) {
                    // 回到轨道附近但保持当前精细起调位置避免突跳，只切回 1× 步进。
                    slider.removeAttribute('data-vernier-fine');
                    var deltaNormal = (dx / Math.max(40, rect.width)) * (max - min);
                    virtualVal = Math.max(min, Math.min(max, virtualVal + deltaNormal));
                    var snappedNormal = min + Math.round((virtualVal - min) / baseStep) * baseStep;
                    snappedNormal = Math.max(min, Math.min(max, snappedNormal));
                    var formattedNormal = String(Number(snappedNormal.toFixed(baseDecimals)));
                    if (formattedNormal !== slider.value) {
                        slider.value = formattedNormal;
                        lastSent = formattedNormal;
                        slider.dispatchEvent(new Event('input', { bubbles: true }));
                    }
                }

                positionTip(tier.label);
            };

            var onEnd = function () {
                var wasFine = precisionActive;
                cleanup();
                if (wasFine && lastSent !== '' && slider.value !== startRaw) {
                    slider.dispatchEvent(new Event('change', { bubbles: true }));
                }
            };

            var onCancel = function () {
                var changed = slider.value !== startRaw;
                cleanup();
                if (changed) {
                    slider.value = startRaw;
                    slider.dispatchEvent(new Event('input', { bubbles: true }));
                }
            };

            var onKeyCancel = function (kev: KeyboardEvent) {
                if (kev.key === 'Escape') {
                    kev.preventDefault();
                    kev.stopPropagation();
                    onCancel();
                }
            };

            global.addEventListener('pointermove', onMove as EventListener, { signal: dragCtrl.signal });
            global.addEventListener('pointerup', onEnd, { signal: dragCtrl.signal });
            global.addEventListener('pointercancel', onCancel, { signal: dragCtrl.signal });
            slider.addEventListener('lostpointercapture', onCancel, { signal: dragCtrl.signal });
            global.addEventListener('keydown', onKeyCancel as EventListener, { capture: true, signal: dragCtrl.signal });
        }, { signal });
    }

    function init(root: ParentNode): void {
        WBUI.eachInScope<HTMLInputElement>(root, 'input[type="range"].wb-range, input[type="range"][data-wb-vernier]', attach);
    }

    WBUI.vernier = {
        attach: attach
    };
    WBUI.register(init);
})(window as WBUIGlobalHost);
