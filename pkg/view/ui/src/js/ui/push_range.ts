/* ui/push_range.ts — 推挤双滑块：高低端互推且不交叉死锁。 */
(function (global: WBUIGlobalHost) {
    'use strict';

    var WBUI = ((global.WBUI as WBUIRuntime | undefined) || (global.WBUI = {} as WBUIRuntime)) as WBUIRuntime;
    global.WBUI = WBUI;

    function init(scope: ParentNode): void {
        WBUI.each(WBUI.$$('[data-wb-push-range]', scope), function (host) {
            if (!WBUI.markOnce(host, 'PushRange')) return;
            const rawLow = host.querySelector<HTMLInputElement>('[data-range-low]');
            const rawHigh = host.querySelector<HTMLInputElement>('[data-range-high]');
            if (!rawLow || !rawHigh) return;
            const lowEl: HTMLInputElement = rawLow;
            const highEl: HTMLInputElement = rawHigh;
            const fillEl = host.querySelector<HTMLElement>('.wb-pr-fill');
            const lowOut = host.querySelector<HTMLElement>('[data-range-low-out]');
            const highOut = host.querySelector<HTMLElement>('[data-range-high-out]');

            var min = parseFloat(host.getAttribute('data-min') || lowEl.min || '0');
            var max = parseFloat(host.getAttribute('data-max') || highEl.max || '100');
            var step = parseFloat(host.getAttribute('data-step') || lowEl.step || '1');
            var gap = Math.max(0, parseFloat(host.getAttribute('data-min-gap') || '0') || 0);
            if (!isFinite(min)) min = 0;
            if (!isFinite(max) || max <= min) max = min + 100;
            if (!isFinite(step) || step <= 0) step = 1;
            if (gap > max - min) gap = max - min;

            var unit = host.getAttribute('data-unit') || '';

            function fmt(v: number): string {
                if (Math.abs(v - Math.round(v)) < 1e-6) return String(Math.round(v)) + unit;
                return Number(v.toFixed(2)) + unit;
            }

            function clamp(v: number, lo: number, hi: number): number {
                return Math.max(lo, Math.min(hi, v));
            }

            function sync(source: 'low' | 'high' | 'init'): void {
                var lo = parseFloat(lowEl.value);
                var hi = parseFloat(highEl.value);
                if (!isFinite(lo)) lo = min;
                if (!isFinite(hi)) hi = max;

                lo = clamp(lo, min, max - gap);
                hi = clamp(hi, min + gap, max);

                if (source === 'low') {
                    if (lo + gap > hi) {
                        hi = clamp(lo + gap, min + gap, max);
                        lo = clamp(hi - gap, min, max - gap);
                    }
                } else if (source === 'high') {
                    if (hi - gap < lo) {
                        lo = clamp(hi - gap, min, max - gap);
                        hi = clamp(lo + gap, min + gap, max);
                    }
                } else if (lo + gap > hi) {
                    hi = clamp(lo + gap, min + gap, max);
                }

                lowEl.value = String(lo);
                highEl.value = String(hi);

                var span = Math.max(1e-6, max - min);
                var startPct = ((lo - min) / span) * 100;
                var endPct = ((hi - min) / span) * 100;
                host.style.setProperty('--pr-start', startPct.toFixed(2) + '%');
                host.style.setProperty('--pr-end', endPct.toFixed(2) + '%');
                if (fillEl) {
                    fillEl.style.left = startPct.toFixed(2) + '%';
                    fillEl.style.width = Math.max(0, endPct - startPct).toFixed(2) + '%';
                }
                if (lowOut) lowOut.textContent = fmt(lo);
                if (highOut) highOut.textContent = fmt(hi);

                if (source !== 'init') {
                    host.dispatchEvent(new CustomEvent('wb:rangechange', {
                        bubbles: true,
                        detail: { low: lo, high: hi }
                    }));
                }
            }

            lowEl.addEventListener('input', function () { sync('low'); });
            highEl.addEventListener('input', function () { sync('high'); });
            sync('init');
        });
    }

    WBUI.register(init);
})(window as WBUIGlobalHost);
