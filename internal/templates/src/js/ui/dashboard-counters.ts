/* 仪表盘 KPI 数值平滑滚入：仅增强已渲染的数字，结束后精确还原原始文本，零精度误差。 */
(function initDashCounters() {
    var nodes = document.querySelectorAll<HTMLElement>('[data-dash-count]');
    if (!nodes.length) return;
    if (window.matchMedia && window.matchMedia('(prefers-reduced-motion: reduce)').matches) return;

    function formatValue(num: number, decimals: number, useGrouping: boolean): string {
        var fixed = decimals > 0 ? num.toFixed(decimals) : String(Math.round(num));
        if (!useGrouping) return fixed;
        var parts = fixed.split('.');
        parts[0] = parts[0].replace(/\B(?=(\d{3})+(?!\d))/g, ',');
        return parts.join('.');
    }

    Array.prototype.forEach.call(nodes, function (el: HTMLElement) {
        if (el.dataset.dashCounted === '1') return;
        el.dataset.dashCounted = '1';
        var raw = (el.textContent || '').trim();
        var m = raw.match(/^([^0-9\-]*)(-?\d[\d,]*(?:\.\d+)?)(.*)$/);
        if (!m) return;
        var prefix = m[1];
        var numStr = m[2];
        var suffix = m[3];
        var target = parseFloat(numStr.replace(/,/g, ''));
        if (!isFinite(target) || target === 0) return;

        var dotIdx = numStr.indexOf('.');
        var decimals = dotIdx >= 0 ? numStr.length - dotIdx - 1 : 0;
        var useGrouping = numStr.indexOf(',') >= 0;
        var duration = 460;
        var start = performance.now();

        function tick(now: number): void {
            var p = Math.min(1, (now - start) / duration);
            var eased = 1 - Math.pow(1 - p, 3);
            if (p >= 1) {
                el.textContent = raw;
                return;
            }
            el.textContent = prefix + formatValue(target * eased, decimals, useGrouping) + suffix;
            requestAnimationFrame(tick);
        }
        requestAnimationFrame(tick);
    });
})();
