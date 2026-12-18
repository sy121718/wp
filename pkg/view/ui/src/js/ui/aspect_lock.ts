/* ui/aspect_lock.ts — 比例锁：锁定宽高比实时联动换算，支持常见比例快速吸附。 */
(function (global: WBUIGlobalHost) {
    'use strict';

    var WBUI = ((global.WBUI as WBUIRuntime | undefined) || (global.WBUI = {} as WBUIRuntime)) as WBUIRuntime;
    global.WBUI = WBUI;

    function init(scope: ParentNode): void {
        WBUI.each(WBUI.$$('[data-wb-aspect-lock]', scope), function (host) {
            if (!WBUI.markOnce(host, 'AspectLock')) return;
            const rawW = host.querySelector<HTMLInputElement>('[data-aspect-w]');
            const rawH = host.querySelector<HTMLInputElement>('[data-aspect-h]');
            const rawBtn = host.querySelector<HTMLElement>('[data-aspect-btn]');
            if (!rawW || !rawH) return;
            const wEl: HTMLInputElement = rawW;
            const hEl: HTMLInputElement = rawH;

            function positiveNum(v: string, fallback: number): number {
                var n = parseFloat(v);
                return isFinite(n) && n > 0 ? n : fallback;
            }

            function calcRatio(): number {
                var attr = parseFloat(host.getAttribute('data-ratio') || '0');
                if (isFinite(attr) && attr > 0) return attr;
                var w = positiveNum(wEl.value, 16);
                var h = positiveNum(hEl.value, 9);
                return w / h;
            }

            var locked = rawBtn
                ? (rawBtn.getAttribute('aria-pressed') === 'true' || host.getAttribute('data-locked') === '1')
                : (host.getAttribute('data-locked') === '1');
            var ratio = calcRatio();
            var syncing = false;

            function formatDim(n: number, templateVal: string): string {
                if (templateVal.indexOf('.') >= 0) return String(Number(n.toFixed(2)));
                return String(Math.max(1, Math.round(n)));
            }

            function syncLockAttr(): void {
                host.setAttribute('data-locked', locked ? '1' : '0');
                if (rawBtn) {
                    rawBtn.setAttribute('aria-pressed', locked ? 'true' : 'false');
                    rawBtn.classList.toggle('is-locked', locked);
                }
            }

            function emit(el: HTMLInputElement): void {
                el.dispatchEvent(new Event('input', { bubbles: true }));
                el.dispatchEvent(new Event('change', { bubbles: true }));
            }

            wEl.addEventListener('input', function () {
                if (syncing || !locked) return;
                var w = parseFloat(wEl.value);
                if (!isFinite(w) || w <= 0) return;
                syncing = true;
                hEl.value = formatDim(w / ratio, hEl.value);
                emit(hEl);
                syncing = false;
            });

            hEl.addEventListener('input', function () {
                if (syncing || !locked) return;
                var h = parseFloat(hEl.value);
                if (!isFinite(h) || h <= 0) return;
                syncing = true;
                wEl.value = formatDim(h * ratio, wEl.value);
                emit(wEl);
                syncing = false;
            });

            if (rawBtn) {
                rawBtn.addEventListener('click', function () {
                    locked = !locked;
                    if (locked) {
                        ratio = positiveNum(wEl.value, 16) / positiveNum(hEl.value, 9);
                    }
                    syncLockAttr();
                });
            }

            WBUI.each(host.querySelectorAll<HTMLElement>('[data-aspect-preset]'), function (presetBtn) {
                presetBtn.addEventListener('click', function () {
                    var raw = presetBtn.getAttribute('data-aspect-preset') || '';
                    var parts = raw.split(':');
                    if (parts.length !== 2) return;
                    var a = parseFloat(parts[0]);
                    var b = parseFloat(parts[1]);
                    if (!isFinite(a) || !isFinite(b) || a <= 0 || b <= 0) return;

                    ratio = a / b;
                    locked = true;
                    syncLockAttr();

                    var baseW = positiveNum(wEl.value, 160);
                    syncing = true;
                    wEl.value = formatDim(baseW, wEl.value);
                    hEl.value = formatDim(baseW / ratio, hEl.value);
                    emit(wEl);
                    emit(hEl);
                    syncing = false;
                });
            });

            syncLockAttr();
        });
    }

    WBUI.register(init);
})(window as WBUIGlobalHost);
