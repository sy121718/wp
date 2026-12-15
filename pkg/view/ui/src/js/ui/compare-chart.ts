/* ui/compare-chart.js — 多维度对比双 Y 轴折线图（商品概览页：销量 / 净销售额 / 毛利）。
 *
 * 服务端只渲染指标明细项（[data-compare-chart-items] > li），不预计算坐标；
 * 本控件按宿主容器实际像素尺寸 1:1 绘制 viewBox="0 0 W H" 的 SVG（随 ResizeObserver 重绘），
 * 避免 preserveAspectRatio="none" 把圆点与刻度文字拉扁，并提供：
 *   - 排序切换（按净销售额 / 毛利 / 销量降序重排 X 轴商品顺序，最多取前 12 项）
 *   - 图例点击显隐单条系列（左轴：净销售额 + 毛利，右轴：销量）
 *   - 悬停 / 点击节点显示竖向参考线与详情浮层（含自动计算的毛利率）
 */
(function (global: WBUIGlobalHost) {
    'use strict';

    var WBUI = (global.WBUI = (global.WBUI as WBUIRuntime | undefined) || ({} as WBUIRuntime));
    var SVG_NS = 'http://www.w3.org/2000/svg';
    var MAX_ITEMS = 12;
    var CHART_H = 260;
    // 实际绘制高度：默认 260；卡片被 .fill-page 拉长时用宿主 svg 的真实高度。
    var chartH = CHART_H;
    var PAD_LEFT = 64;
    var PAD_RIGHT = 46;
    var PAD_TOP = 18;
    var PAD_BOTTOM = 46;

    type SeriesKey = 'sales' | 'profit' | 'units';

    var LINE_CLASSES: Record<SeriesKey, string> = {
        sales: 'compare-chart-line compare-chart-line--sales',
        profit: 'compare-chart-line compare-chart-line--profit',
        units: 'compare-chart-line compare-chart-line--units'
    };
    var DOT_CLASSES: Record<SeriesKey, string> = {
        sales: 'compare-chart-dot compare-chart-dot--sales',
        profit: 'compare-chart-dot compare-chart-dot--profit',
        units: 'compare-chart-dot compare-chart-dot--units'
    };
    var TOOLTIP_DOT_CLASSES: Record<SeriesKey, string> = {
        sales: 'compare-chart-tooltip-dot compare-chart-tooltip-dot--sales',
        profit: 'compare-chart-tooltip-dot compare-chart-tooltip-dot--profit',
        units: 'compare-chart-tooltip-dot compare-chart-tooltip-dot--units'
    };

    interface CompareItem {
        label: string;
        units: number;
        sales: number;
        profit: number;
        prevUnits: number;
        prevSales: number;
        prevProfit: number;
        salesText: string;
        profitText: string;
        href: string;
    }

    function svgEl(tag: string): SVGElement {
        return global.document.createElementNS(SVG_NS, tag) as SVGElement;
    }

    function toNum(v: string | null | undefined): number {
        var n = Number(v);
        return isFinite(n) ? n : 0;
    }

    function niceCeil(v: number, isInt: boolean): number {
        if (v <= 0) { return isInt ? 4 : 100; }
        var raw = v * 1.12;
        if (isInt) {
            if (raw <= 4) { return 4; }
            var pInt = Math.pow(10, Math.floor(Math.log10(raw)));
            var fInt = raw / pInt;
            var stepInt = fInt <= 1.2 ? 1.2 : fInt <= 2 ? 2 : fInt <= 5 ? 5 : 10;
            return Math.max(4, Math.ceil(stepInt * pInt / 4) * 4);
        }
        var p = Math.pow(10, Math.floor(Math.log10(raw)));
        var f = raw / p;
        var step = f <= 1 ? 1 : f <= 2 ? 2 : f <= 5 ? 5 : 10;
        return Math.ceil(step * p);
    }

    function niceFloor(v: number): number {
        if (v >= 0) { return 0; }
        return -niceCeil(Math.abs(v), false);
    }

    function formatMoneyTick(cents: number, cur: string): string {
        var abs = Math.abs(cents) / 100;
        var sign = cents < 0 ? '-' : '';
        if (abs >= 1000000) { return sign + cur + (abs / 1000000).toFixed(1) + 'M'; }
        if (abs >= 1000) { return sign + cur + (abs / 1000).toFixed(1) + 'k'; }
        if (abs === Math.floor(abs)) { return sign + cur + String(abs); }
        return sign + cur + abs.toFixed(0);
    }

    function formatIntTick(v: number): string {
        var r = Math.round(v);
        if (Math.abs(r) >= 1000) { return (r / 1000).toFixed(1) + 'k'; }
        return String(r);
    }

    function truncateLabel(text: string, maxChars: number): string {
        var s = text.trim();
        if (s.length <= maxChars) { return s; }
        if (maxChars <= 2) { return s.slice(0, maxChars); }
        return s.slice(0, maxChars - 1) + '…';
    }

    function readItems(host: HTMLElement): CompareItem[] {
        var list = host.querySelectorAll<HTMLElement>('[data-compare-chart-items] > li');
        var out: CompareItem[] = [];
        for (var i = 0; i < list.length; i++) {
            var li = list[i];
            out.push({
                label: li.getAttribute('data-label') || '',
                units: toNum(li.getAttribute('data-units')),
                sales: toNum(li.getAttribute('data-sales')),
                profit: toNum(li.getAttribute('data-profit')),
                prevUnits: toNum(li.getAttribute('data-prev-units')),
                prevSales: toNum(li.getAttribute('data-prev-sales')),
                prevProfit: toNum(li.getAttribute('data-prev-profit')),
                salesText: li.getAttribute('data-sales-text') || '',
                profitText: li.getAttribute('data-profit-text') || '',
                href: li.getAttribute('data-href') || ''
            });
        }
        return out;
    }

    function mount(host: HTMLElement): void {
        if (!WBUI.markOnce(host, 'CompareChart')) { return; }

        var stage = host.querySelector<HTMLElement>('.compare-chart-stage');
        var svg = host.querySelector<SVGSVGElement>('.compare-chart-svg');
        var tooltip = host.querySelector<HTMLElement>('.compare-chart-tooltip');
        if (!stage || !svg || !tooltip) { return; }

        var stageEl = stage;
        var svgElRef = svg;
        var tooltipEl = tooltip;

        var rawItems = readItems(host);
        if (rawItems.length === 0) { return; }

        // 时间序列模式（data-compare-order="time"）：保持传入的时间顺序，不按值重排、不截断到 12 项。
        var timeMode = host.getAttribute('data-compare-order') === 'time';
        var maxItems = Math.max(1, Number(host.getAttribute('data-max-items')) || MAX_ITEMS);
        // data-compare-prev="1"：每个点带 data-prev-* 时，叠画上一周期的虚线。
        var showPrev = host.getAttribute('data-compare-prev') === '1';

        var cur = host.getAttribute('data-currency') || '';
        var lblSales = host.getAttribute('data-label-sales') || '净销售额';
        var lblProfit = host.getAttribute('data-label-profit') || '毛利';
        var lblUnits = host.getAttribute('data-label-units') || '销量';
        // data-label-margin 缺省才是毛利率；显式写空串表示这页不画毛利率行（如按人数画的图）。
        var marginAttr = host.getAttribute('data-label-margin');
        var lblMargin = marginAttr === null ? '毛利率' : marginAttr;

        var sortKey: SeriesKey = 'sales';
        var visible: Record<SeriesKey, boolean> = { sales: true, profit: true, units: true };
        // 页面只声明了部分图例按钮时（如只画销量一条线），没有按钮的系列不开。
        (['sales', 'profit', 'units'] as SeriesKey[]).forEach(function (k) {
            if (!host.querySelector('[data-compare-toggle="' + k + '"]')) { visible[k] = false; }
        });
        var activeIdx = -1;
        var currentPoints: Array<{ x: number; item: CompareItem; salesY: number; profitY: number; unitsY: number }> = [];
        var guideLine: SVGElement | null = null;
        var dotNodes: Record<SeriesKey, SVGElement[]> = { sales: [], profit: [], units: [] };

        function sortedSlice(): CompareItem[] {
            if (timeMode) { return rawItems.slice(0, maxItems); }
            var copy = rawItems.slice().sort(function (a, b) {
                return b[sortKey] - a[sortKey];
            });
            return copy.slice(0, MAX_ITEMS);
        }

        function updateControlsState() {
            var sortBtns = host.querySelectorAll<HTMLElement>('[data-compare-sort]');
            for (var i = 0; i < sortBtns.length; i++) {
                var k = sortBtns[i].getAttribute('data-compare-sort');
                var on = k === sortKey;
                sortBtns[i].classList.toggle('is-active', on);
                sortBtns[i].setAttribute('aria-pressed', on ? 'true' : 'false');
            }
            var toggleBtns = host.querySelectorAll<HTMLElement>('[data-compare-toggle]');
            for (var j = 0; j < toggleBtns.length; j++) {
                var tk = toggleBtns[j].getAttribute('data-compare-toggle') as SeriesKey | null;
                var active = !!(tk && visible[tk]);
                toggleBtns[j].classList.toggle('is-muted', !active);
                toggleBtns[j].setAttribute('aria-pressed', active ? 'true' : 'false');
            }
        }

        function setActive(idx: number) {
            activeIdx = idx;
            (['sales', 'profit', 'units'] as SeriesKey[]).forEach(function (k) {
                var arr = dotNodes[k];
                for (var i = 0; i < arr.length; i++) {
                    arr[i].classList.toggle('is-active', i === idx);
                }
            });
            if (idx < 0 || idx >= currentPoints.length) {
                if (guideLine) { guideLine.setAttribute('visibility', 'hidden'); }
                tooltipEl.hidden = true;
                return;
            }
            var pt = currentPoints[idx];
            if (guideLine) {
                guideLine.setAttribute('x1', String(pt.x));
                guideLine.setAttribute('x2', String(pt.x));
                guideLine.setAttribute('visibility', 'visible');
            }
            renderTooltip(pt);
        }

        function renderTooltip(pt: { x: number; item: CompareItem; salesY: number; profitY: number; unitsY: number }) {
            var it = pt.item;
            var marginText = it.sales > 0 ? ((it.profit * 100 / it.sales).toFixed(1) + '%') : '—';
            tooltipEl.replaceChildren();

            var title = global.document.createElement('div');
            title.className = 'compare-chart-tooltip-title';
            title.textContent = it.label;
            tooltipEl.appendChild(title);

            var rows: Array<{ key?: SeriesKey; name: string; val: string }> = [
                { key: 'sales', name: lblSales, val: it.salesText },
                { key: 'profit', name: lblProfit, val: it.profitText },
                { key: 'units', name: lblUnits, val: String(it.units) },
                { name: lblMargin, val: marginText }
            ];
            rows = rows.filter(function (r) {
                if (r.key) { return visible[r.key]; }
                return lblMargin !== '' && (visible.sales || visible.profit);
            });
            for (var i = 0; i < rows.length; i++) {
                var row = global.document.createElement('div');
                row.className = 'compare-chart-tooltip-row';
                var left = global.document.createElement('span');
                left.className = 'compare-chart-tooltip-key';
                var rk = rows[i].key;
                if (rk) {
                    var dot = global.document.createElement('span');
                    dot.className = TOOLTIP_DOT_CLASSES[rk];
                    left.appendChild(dot);
                }
                left.appendChild(global.document.createTextNode(rows[i].name));
                var right = global.document.createElement('strong');
                right.textContent = rows[i].val;
                row.appendChild(left);
                row.appendChild(right);
                tooltipEl.appendChild(row);
            }

            tooltipEl.hidden = false;
            var stageW = stageEl.clientWidth || 600;
            var tipW = tooltipEl.offsetWidth || 190;
            var tipH = tooltipEl.offsetHeight || 110;
            var leftPx = pt.x + 14;
            if (leftPx + tipW > stageW - 8) {
                leftPx = Math.max(8, pt.x - tipW - 14);
            }
            var ys: number[] = [];
            if (visible.sales) { ys.push(pt.salesY); }
            if (visible.profit) { ys.push(pt.profitY); }
            if (visible.units) { ys.push(pt.unitsY); }
            var anchorY = ys.length ? Math.min.apply(null, ys) : PAD_TOP + 20;
            var topPx = Math.max(6, Math.min(chartH - PAD_BOTTOM - tipH, anchorY - 12));
            tooltipEl.style.left = Math.round(leftPx) + 'px';
            tooltipEl.style.top = Math.round(topPx) + 'px';
        }

        function draw() {
            var items = sortedSlice();
            var w = Math.max(320, Math.round(stageEl.clientWidth || 640));
            var measured = Math.round(svgElRef.clientHeight || 0);
            var h = measured > 0 ? measured : CHART_H;
            chartH = h;
            var plotW = Math.max(80, w - PAD_LEFT - PAD_RIGHT);
            var plotH = h - PAD_TOP - PAD_BOTTOM;

            svgElRef.setAttribute('viewBox', '0 0 ' + w + ' ' + h);
            svgElRef.replaceChildren();
            dotNodes = { sales: [], profit: [], units: [] };
            currentPoints = [];
            guideLine = null;
            tooltipEl.hidden = true;

            // 左轴金额范围（净销售额 + 毛利）
            var moneyVals: number[] = [0];
            var prevOn = showPrev && items.some(function (it) {
                return it.prevSales !== 0 || it.prevProfit !== 0 || it.prevUnits !== 0;
            });
            for (var i = 0; i < items.length; i++) {
                if (visible.sales) { moneyVals.push(items[i].sales); }
                if (visible.profit) { moneyVals.push(items[i].profit); }
                if (prevOn) {
                    if (visible.sales) { moneyVals.push(items[i].prevSales); }
                    if (visible.profit) { moneyVals.push(items[i].prevProfit); }
                }
            }
            var moneyRawMax = Math.max.apply(null, moneyVals);
            var moneyRawMin = Math.min.apply(null, moneyVals);
            var moneyMax = niceCeil(moneyRawMax, false);
            var moneyMin = niceFloor(moneyRawMin);
            if (moneyMax <= moneyMin) { moneyMax = moneyMin + 100; }

            // 右轴销量范围
            var unitMaxRaw = 0;
            for (var j = 0; j < items.length; j++) {
                if (items[j].units > unitMaxRaw) { unitMaxRaw = items[j].units; }
                if (prevOn && items[j].prevUnits > unitMaxRaw) { unitMaxRaw = items[j].prevUnits; }
            }
            var unitMax = niceCeil(unitMaxRaw, true);

            function yMoney(val: number): number {
                var ratio = (val - moneyMin) / (moneyMax - moneyMin);
                return Math.round(PAD_TOP + plotH - ratio * plotH);
            }
            function yUnits(val: number): number {
                var ratio = unitMax > 0 ? val / unitMax : 0;
                return Math.round(PAD_TOP + plotH - ratio * plotH);
            }

            // 水平参考线与左右 Y 轴刻度（4 档）
            var ticks = 4;
            for (var t = 0; t <= ticks; t++) {
                var ratio = t / ticks;
                var y = Math.round(PAD_TOP + plotH - ratio * plotH);

                var grid = svgEl('line');
                grid.setAttribute('class', t === 0 ? 'compare-chart-axis' : 'compare-chart-grid');
                grid.setAttribute('x1', String(PAD_LEFT));
                grid.setAttribute('x2', String(w - PAD_RIGHT));
                grid.setAttribute('y1', String(y));
                grid.setAttribute('y2', String(y));
                svgElRef.appendChild(grid);

                if (visible.sales || visible.profit) {
                    var mVal = moneyMin + (moneyMax - moneyMin) * ratio;
                    var leftLbl = svgEl('text');
                    leftLbl.setAttribute('class', 'compare-chart-label compare-chart-label--left');
                    leftLbl.setAttribute('x', String(PAD_LEFT - 8));
                    leftLbl.setAttribute('y', String(y + 4));
                    leftLbl.setAttribute('text-anchor', 'end');
                    leftLbl.textContent = formatMoneyTick(mVal, cur);
                    svgElRef.appendChild(leftLbl);
                }

                if (visible.units) {
                    var uVal = unitMax * ratio;
                    var rightLbl = svgEl('text');
                    rightLbl.setAttribute('class', 'compare-chart-label compare-chart-label--right');
                    rightLbl.setAttribute('x', String(w - PAD_RIGHT + 8));
                    rightLbl.setAttribute('y', String(y + 4));
                    rightLbl.setAttribute('text-anchor', 'start');
                    rightLbl.textContent = formatIntTick(uVal);
                    svgElRef.appendChild(rightLbl);
                }
            }

            // 若存在负毛利，单独画出 0 元基准线
            if (moneyMin < 0 && (visible.sales || visible.profit)) {
                var zeroY = yMoney(0);
                var zeroLine = svgEl('line');
                zeroLine.setAttribute('class', 'compare-chart-axis');
                zeroLine.setAttribute('x1', String(PAD_LEFT));
                zeroLine.setAttribute('x2', String(w - PAD_RIGHT));
                zeroLine.setAttribute('y1', String(zeroY));
                zeroLine.setAttribute('y2', String(zeroY));
                svgElRef.appendChild(zeroLine);
            }

            var n = items.length;
            var slotW = n > 0 ? plotW / n : plotW;
            var maxChars = Math.max(6, Math.floor((slotW - 8) / 7));
            // 时间序列点多时抽稀横轴标签：保证相邻标签之间至少留出约 70px。
            var labelStep = Math.max(1, Math.ceil(n / Math.max(4, Math.floor(plotW / 70))));
            var dotR = n > 24 ? 0 : 4;

            // 计算节点 X 坐标 & 写 X 轴商品名
            for (var idx = 0; idx < n; idx++) {
                var x = n === 1
                    ? Math.round(PAD_LEFT + plotW / 2)
                    : Math.round(PAD_LEFT + slotW * (idx + 0.5));
                var it = items[idx];
                currentPoints.push({
                    x: x,
                    item: it,
                    salesY: yMoney(it.sales),
                    profitY: yMoney(it.profit),
                    unitsY: yUnits(it.units)
                });

                if (idx % labelStep === 0) {
                    var xLbl = svgEl('text');
                    xLbl.setAttribute('class', 'compare-chart-label compare-chart-label--x');
                    xLbl.setAttribute('x', String(x));
                    xLbl.setAttribute('y', String(h - PAD_BOTTOM + 18));
                    xLbl.setAttribute('text-anchor', 'middle');
                    xLbl.textContent = truncateLabel(it.label, maxChars);
                    svgElRef.appendChild(xLbl);
                }
            }

            // 竖向交互参考线（先画在折线下方）
            guideLine = svgEl('line');
            guideLine.setAttribute('class', 'compare-chart-guide');
            guideLine.setAttribute('y1', String(PAD_TOP));
            guideLine.setAttribute('y2', String(PAD_TOP + plotH));
            guideLine.setAttribute('visibility', 'hidden');
            svgElRef.appendChild(guideLine);

            // 绘制折线 + 节点圆点
            var seriesOrder: Array<{ key: SeriesKey; yOf: (p: { salesY: number; profitY: number; unitsY: number }) => number; dashed?: boolean }> = [
                { key: 'units', yOf: function (p) { return p.unitsY; }, dashed: true },
                { key: 'profit', yOf: function (p) { return p.profitY; } },
                { key: 'sales', yOf: function (p) { return p.salesY; } }
            ];

            seriesOrder.forEach(function (spec) {
                if (!visible[spec.key] || currentPoints.length === 0) { return; }
                if (currentPoints.length > 1) {
                    var poly = svgEl('polyline');
                    poly.setAttribute('class', LINE_CLASSES[spec.key]);
                    if (spec.dashed) { poly.setAttribute('stroke-dasharray', '5 4'); }
                    poly.setAttribute('points', currentPoints.map(function (p) {
                        return p.x + ',' + spec.yOf(p);
                    }).join(' '));
                    svgElRef.appendChild(poly);
                }
                currentPoints.forEach(function (p) {
                    var dot = svgEl('circle');
                    dot.setAttribute('class', DOT_CLASSES[spec.key]);
                    dot.setAttribute('cx', String(p.x));
                    dot.setAttribute('cy', String(spec.yOf(p)));
                    dot.setAttribute('r', String(dotR));
                    svgElRef.appendChild(dot);
                    dotNodes[spec.key].push(dot);
                });
            });

            // 上一周期虚线：与本期共用坐标轴，弱化为灰色虚线压在当前折线之上。
            if (prevOn && currentPoints.length > 1) {
                (['sales', 'profit', 'units'] as SeriesKey[]).forEach(function (key) {
                    if (!visible[key]) { return; }
                    var ghost = svgEl('polyline');
                    ghost.setAttribute('class', 'compare-chart-line compare-chart-line--prev');
                    ghost.setAttribute('points', currentPoints.map(function (p) {
                        if (key === 'sales') { return p.x + ',' + yMoney(p.item.prevSales); }
                        if (key === 'profit') { return p.x + ',' + yMoney(p.item.prevProfit); }
                        return p.x + ',' + yUnits(p.item.prevUnits);
                    }).join(' '));
                    svgElRef.appendChild(ghost);
                });
            }

            // 透明命中列，确保整列区域都能稳定触发交互
            for (var hi = 0; hi < n; hi++) {
                (function (targetIndex: number) {
                    var hit = svgEl('rect');
                    var hitX = n === 1 ? PAD_LEFT : Math.round(PAD_LEFT + slotW * targetIndex);
                    hit.setAttribute('class', 'compare-chart-hit');
                    hit.setAttribute('x', String(hitX));
                    hit.setAttribute('y', String(PAD_TOP));
                    hit.setAttribute('width', String(Math.max(12, Math.round(slotW))));
                    hit.setAttribute('height', String(plotH));
                    hit.addEventListener('mouseenter', function () { setActive(targetIndex); });
                    hit.addEventListener('click', function (e) {
                        e.stopPropagation();
                        setActive(activeIdx === targetIndex ? -1 : targetIndex);
                    });
                    svgElRef.appendChild(hit);
                })(hi);
            }
        }

        host.addEventListener('click', function (e) {
            var t = e.target as Element | null;
            if (!t || !t.closest) { return; }
            var sortBtn = t.closest<HTMLElement>('[data-compare-sort]');
            if (sortBtn) {
                var nextSort = sortBtn.getAttribute('data-compare-sort') as SeriesKey | null;
                if (nextSort && (nextSort === 'sales' || nextSort === 'profit' || nextSort === 'units')) {
                    sortKey = nextSort;
                    updateControlsState();
                    draw();
                }
                return;
            }
            var toggleBtn = t.closest<HTMLElement>('[data-compare-toggle]');
            if (toggleBtn) {
                var tk = toggleBtn.getAttribute('data-compare-toggle') as SeriesKey | null;
                if (tk && (tk === 'sales' || tk === 'profit' || tk === 'units')) {
                    visible[tk] = !visible[tk];
                    updateControlsState();
                    draw();
                }
            }
        });

        stageEl.addEventListener('mouseleave', function () { setActive(-1); });

        updateControlsState();
        draw();

        if (typeof ResizeObserver === 'function') {
            var ro = new ResizeObserver(function () { draw(); });
            ro.observe(stageEl);
        }
    }

    WBUI.register(function (scope) {
        WBUI.$$<HTMLElement>('[data-compare-chart]', scope).forEach(mount);
    });
})(window as WBUIGlobalHost);
