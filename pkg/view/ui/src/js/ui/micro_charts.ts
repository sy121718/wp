/* ui/micro_charts.ts — 仪表盘与运营微图表集合（点状预算仪表、双向占比环、点阵柱状图、预测区间带、扫描环、实时任务流）。 */
(function (global: WBUIGlobalHost) {
    'use strict';
    const uiWords = globalThis.document?.getElementById?.('words-ui')?.dataset;

    var WBUI = ((global.WBUI as WBUIRuntime | undefined) || (global.WBUI = {} as WBUIRuntime)) as WBUIRuntime;
    global.WBUI = WBUI;

    var SVG_NS = 'http://www.w3.org/2000/svg';

    function svgEl(tag: string): SVGElement {
        return document.createElementNS(SVG_NS, tag) as SVGElement;
    }

    function parseNumList(raw: string | null): number[] {
        if (!raw) return [];
        var out: number[] = [];
        raw.split(',').forEach(function (part) {
            var s = part.trim();
            if (!s) return;
            var n = parseFloat(s);
            if (isFinite(n)) out.push(n);
        });
        return out;
    }

    // 1. 预算点状弧形仪表
    function initGauges(scope: ParentNode): void {
        WBUI.eachInScope(scope, '[data-wb-gauge]', function (host) {
            if (!WBUI.markOnce(host, 'Gauge')) return;
            const svg = host.querySelector<SVGSVGElement>('.wb-gauge-svg');
            const valEl = host.querySelector<HTMLElement>('.wb-gauge-val');
            if (!svg) return;

            var value = Math.max(0, Math.min(100, parseFloat(host.getAttribute('data-value') || '0') || 0));
            var warn = parseFloat(host.getAttribute('data-warn') || '75');
            var danger = parseFloat(host.getAttribute('data-danger') || '90');
            var segs = Math.max(8, Math.min(40, parseInt(host.getAttribute('data-segments') || '24', 10) || 24));
            if (!isFinite(warn)) warn = 75;
            if (!isFinite(danger)) danger = 90;

            var tone = 'ok';
            if (value >= danger) tone = 'danger';
            else if (value >= warn) tone = 'warn';
            host.setAttribute('data-tone', tone);
            if (valEl) valEl.textContent = Math.round(value) + '%';

            while (svg.firstChild) svg.removeChild(svg.firstChild);
            var litCount = Math.round((value / 100) * segs);
            var cx = 60;
            var cy = 62;
            var r = 46;
            var startDeg = -200;
            var sweepDeg = 220;

            for (var i = 0; i < segs; i++) {
                var deg = startDeg + (i * sweepDeg) / Math.max(1, segs - 1);
                var rad = (deg * Math.PI) / 180;
                var x = cx + r * Math.cos(rad);
                var y = cy + r * Math.sin(rad);
                var dot = svgEl('circle');
                dot.setAttribute('cx', x.toFixed(1));
                dot.setAttribute('cy', y.toFixed(1));
                dot.setAttribute('r', '2.8');
                dot.setAttribute('class', i < litCount ? 'wb-gauge-dot is-lit' : 'wb-gauge-dot');
                svg.appendChild(dot);
            }
        });
    }

    // 2. 双向悬停联动占比环形图
    function initDonuts(scope: ParentNode): void {
        WBUI.eachInScope(scope, '[data-wb-donut]', function (host) {
            if (!WBUI.markOnce(host, 'Donut')) return;
            const svg = host.querySelector<SVGSVGElement>('.wb-donut-svg');
            const centerLabel = host.querySelector<HTMLElement>('.wb-donut-center-label');
            const centerVal = host.querySelector<HTMLElement>('.wb-donut-center-val');
            if (!svg) return;

            var items = Array.from(host.querySelectorAll<HTMLElement>('[data-donut-item]'));
            if (!items.length) return;

            var origLabel = centerLabel ? (centerLabel.textContent || '') : '';
            var origVal = centerVal ? (centerVal.textContent || '') : '';
            var parsed: Array<{ el: HTMLElement; label: string; value: number; color: string }> = [];
            var total = 0;

            items.forEach(function (item, idx) {
                var val = Math.max(0, parseFloat(item.getAttribute('data-value') || '0') || 0);
                var label = item.getAttribute('data-label') || (item.textContent || '').trim();
                var color = item.getAttribute('data-color') || ('var(--chart-c' + ((idx % 8) + 1) + ')');
                total += val;
                parsed.push({ el: item, label: label, value: val, color: color });
                var dot = item.querySelector<HTMLElement>('.wb-donut-swatch');
                if (dot) dot.style.backgroundColor = color;
            });

            while (svg.firstChild) svg.removeChild(svg.firstChild);
            var radius = 44;
            var circ = 2 * Math.PI * radius;
            var offset = 0;
            var segEls: SVGElement[] = [];

            function highlight(idx: number | null): void {
                host.classList.toggle('has-hover', idx !== null);
                parsed.forEach(function (it, i) {
                    var on = i === idx;
                    it.el.classList.toggle('is-active', on);
                    if (segEls[i]) segEls[i].classList.toggle('is-active', on);
                });
                if (idx !== null && parsed[idx]) {
                    var pct = total > 0 ? ((parsed[idx].value * 100) / total).toFixed(1) + '%' : '0%';
                    if (centerLabel) centerLabel.textContent = parsed[idx].label;
                    if (centerVal) centerVal.textContent = pct;
                } else {
                    if (centerLabel) centerLabel.textContent = origLabel;
                    if (centerVal) centerVal.textContent = origVal;
                }
            }

            parsed.forEach(function (it, idx) {
                var frac = total > 0 ? it.value / total : 0;
                var segLen = Math.max(0, frac * circ - 3);
                var seg = svgEl('circle');
                seg.setAttribute('class', 'wb-donut-seg');
                seg.setAttribute('cx', '60');
                seg.setAttribute('cy', '60');
                seg.setAttribute('r', String(radius));
                seg.setAttribute('fill', 'none');
                seg.setAttribute('stroke', it.color);
                seg.setAttribute('stroke-width', '14');
                seg.setAttribute('stroke-dasharray', segLen.toFixed(2) + ' ' + circ.toFixed(2));
                seg.setAttribute('stroke-dashoffset', (-offset).toFixed(2));
                seg.setAttribute('tabindex', '0');
                seg.setAttribute('aria-label', it.label);
                offset += frac * circ;

                seg.addEventListener('pointerenter', function () { highlight(idx); });
                seg.addEventListener('focus', function () { highlight(idx); });
                seg.addEventListener('pointerleave', function () { highlight(null); });
                seg.addEventListener('blur', function () { highlight(null); });
                svg.appendChild(seg);
                segEls.push(seg);

                it.el.addEventListener('pointerenter', function () { highlight(idx); });
                it.el.addEventListener('focusin', function () { highlight(idx); });
                it.el.addEventListener('pointerleave', function () { highlight(null); });
                it.el.addEventListener('focusout', function () { highlight(null); });
            });
        });
    }

    // 3. 点阵柱状收入图
    function initDotBars(scope: ParentNode): void {
        WBUI.eachInScope(scope, '[data-wb-dot-bars]', function (host) {
            if (!WBUI.markOnce(host, 'DotBars')) return;
            const plotEl = host.querySelector<HTMLElement>('.wb-dotbars-plot');
            const readoutEl = host.querySelector<HTMLElement>('.wb-dotbars-readout');
            const refEl = host.querySelector<HTMLElement>('.wb-dotbars-ref');
            if (!plotEl) return;

            var unit = host.getAttribute('data-unit') || '';
            var items = Array.from(host.querySelectorAll<HTMLElement>('[data-bar-item]'));
            if (!items.length) return;

            var rows = 10;
            var values = items.map(function (it) {
                return Math.max(0, parseFloat(it.getAttribute('data-value') || '0') || 0);
            });
            var peak = Math.max(1, Math.max.apply(null, values));
            plotEl.textContent = '';

            var cols: HTMLElement[] = [];
            items.forEach(function (it, idx) {
                var val = values[idx];
                var label = it.getAttribute('data-label') || (it.textContent || '').trim();
                var lit = Math.round((val / peak) * rows);

                const col = document.createElement('button');
                col.type = 'button';
                col.className = 'wb-dotbars-col';
                col.setAttribute('aria-label', label + ': ' + val + unit);

                var stack = document.createElement('span');
                stack.className = 'wb-dotbars-stack';
                for (var r = 0; r < rows; r++) {
                    var cell = document.createElement('span');
                    cell.className = r < lit ? 'wb-dotbars-cell is-lit' : 'wb-dotbars-cell';
                    stack.appendChild(cell);
                }
                var cap = document.createElement('span');
                cap.className = 'wb-dotbars-lbl';
                cap.textContent = label;
                col.appendChild(stack);
                col.appendChild(cap);

                function activate(): void {
                    cols.forEach(function (c, i) { c.classList.toggle('is-active', i === idx); });
                    if (readoutEl) readoutEl.textContent = label + ' · ' + val + unit;
                    if (refEl) {
                        var pct = Math.max(0, Math.min(100, (lit / rows) * 100));
                        refEl.style.bottom = (pct * 0.72 + 22).toFixed(1) + '%';
                        refEl.classList.add('is-show');
                    }
                }
                col.addEventListener('pointerenter', activate);
                col.addEventListener('focus', activate);
                col.addEventListener('click', activate);
                plotEl.appendChild(col);
                cols.push(col);
            });
        });
    }

    // 4. 实线 + 虚线预测区间图
    function initForecast(scope: ParentNode): void {
        WBUI.eachInScope(scope, '[data-wb-forecast]', function (host) {
            if (!WBUI.markOnce(host, 'Forecast')) return;
            const svg = host.querySelector<SVGSVGElement>('.wb-forecast-svg');
            const readout = host.querySelector<HTMLElement>('.wb-fc-readout');
            if (!svg) return;

            var actual = parseNumList(host.getAttribute('data-actual'));
            var forecast = parseNumList(host.getAttribute('data-forecast'));
            var low = parseNumList(host.getAttribute('data-low'));
            var high = parseNumList(host.getAttribute('data-high'));
            var unit = host.getAttribute('data-unit') || '';
            var totalPts = actual.length + forecast.length;
            if (totalPts < 2) return;

            var allNums = actual.concat(forecast, low, high);
            var minVal = Math.min.apply(null, allNums);
            var maxVal = Math.max.apply(null, allNums);
            if (maxVal <= minVal) maxVal = minVal + 1;

            var W = 320;
            var H = 110;
            var PX = 10;
            var PY = 12;

            function xAt(i: number): number {
                return PX + (i * (W - 2 * PX)) / Math.max(1, totalPts - 1);
            }
            function yAt(v: number): number {
                return H - PY - ((v - minVal) * (H - 2 * PY)) / (maxVal - minVal);
            }

            while (svg.firstChild) svg.removeChild(svg.firstChild);

            // 置信阴影带（覆盖预测段及历史末点衔接）
            if (forecast.length > 0 && low.length >= forecast.length && high.length >= forecast.length) {
                var bandPts: string[] = [];
                var startIdx = Math.max(0, actual.length - 1);
                if (actual.length > 0) {
                    bandPts.push(xAt(startIdx).toFixed(1) + ',' + yAt(actual[actual.length - 1]).toFixed(1));
                }
                for (var hiIdx = 0; hiIdx < forecast.length; hiIdx++) {
                    bandPts.push(xAt(actual.length + hiIdx).toFixed(1) + ',' + yAt(high[hiIdx]).toFixed(1));
                }
                for (var loIdx = forecast.length - 1; loIdx >= 0; loIdx--) {
                    bandPts.push(xAt(actual.length + loIdx).toFixed(1) + ',' + yAt(low[loIdx]).toFixed(1));
                }
                var poly = svgEl('polygon');
                poly.setAttribute('class', 'wb-fc-band');
                poly.setAttribute('points', bandPts.join(' '));
                svg.appendChild(poly);
            }

            if (actual.length > 0) {
                var actPts = actual.map(function (v, i) {
                    return xAt(i).toFixed(1) + ',' + yAt(v).toFixed(1);
                });
                if (actPts.length > 1) {
                    var actLine = svgEl('polyline');
                    actLine.setAttribute('class', 'wb-fc-actual');
                    actLine.setAttribute('points', actPts.join(' '));
                    svg.appendChild(actLine);
                }
            }

            if (forecast.length > 0) {
                var predPts: string[] = [];
                if (actual.length > 0) {
                    predPts.push(xAt(actual.length - 1).toFixed(1) + ',' + yAt(actual[actual.length - 1]).toFixed(1));
                }
                forecast.forEach(function (v, i) {
                    predPts.push(xAt(actual.length + i).toFixed(1) + ',' + yAt(v).toFixed(1));
                });
                var predLine = svgEl('polyline');
                predLine.setAttribute('class', 'wb-fc-pred');
                predLine.setAttribute('points', predPts.join(' '));
                svg.appendChild(predLine);
            }

            if (actual.length > 0) {
                var lastI = actual.length - 1;
                var nowDot = svgEl('circle');
                nowDot.setAttribute('class', 'wb-fc-now');
                nowDot.setAttribute('cx', xAt(lastI).toFixed(1));
                nowDot.setAttribute('cy', yAt(actual[lastI]).toFixed(1));
                nowDot.setAttribute('r', '4');
                svg.appendChild(nowDot);
            }

            const cursor = svgEl('line');
            cursor.setAttribute('class', 'wb-fc-cursor');
            cursor.setAttribute('y1', String(PY));
            cursor.setAttribute('y2', String(H - PY));
            svg.appendChild(cursor);

            svg.addEventListener('pointermove', function (e: PointerEvent) {
                var rect = svg.getBoundingClientRect();
                if (rect.width <= 0) return;
                var ratio = Math.max(0, Math.min(1, (e.clientX - rect.left) / rect.width));
                var idx = Math.round(ratio * (totalPts - 1));
                var x = xAt(idx);
                cursor.setAttribute('x1', x.toFixed(1));
                cursor.setAttribute('x2', x.toFixed(1));
                cursor.classList.add('is-show');
                if (readout) {
                    var isPred = idx >= actual.length;
                    var v = isPred ? forecast[idx - actual.length] : actual[idx];
                    readout.textContent = (isPred ? (uiWords?.uiForecastNo || '预测 #{n}').replace('{n}', () => String(idx - actual.length + 1)) : (uiWords?.uiActualNo || '实测 #{n}').replace('{n}', () => String(idx + 1))) + ' · ' + v + unit;
                }
            });
            svg.addEventListener('pointerleave', function () {
                cursor.classList.remove('is-show');
                if (readout) readout.textContent = '';
            });
        });
    }

    // 5. 扫描状态环
    function initScanRings(scope: ParentNode): void {
        WBUI.eachInScope(scope, '[data-wb-scan-ring]', function (host) {
            var pct = Math.max(0, Math.min(100, parseFloat(host.getAttribute('data-progress') || '0') || 0));
            host.style.setProperty('--scan-pct', String(pct / 100));
            var pctEl = host.querySelector<HTMLElement>('.wb-scan-pct');
            if (pctEl) pctEl.textContent = Math.round(pct) + '%';
        });
    }

    // 6. 实时任务计数汇总
    function initLiveTasks(scope: ParentNode): void {
        WBUI.eachInScope(scope, '[data-wb-live-tasks]', function (host) {
            var counts: Record<string, number> = { running: 0, done: 0, failed: 0, queued: 0 };
            host.querySelectorAll<HTMLElement>('[data-task-state]').forEach(function (row) {
                var st = row.getAttribute('data-task-state') || 'queued';
                counts[st] = (counts[st] || 0) + 1;
            });
            (['running', 'done', 'failed', 'queued'] as const).forEach(function (k) {
                var out = host.querySelector<HTMLElement>('[data-run-count="' + k + '"]');
                if (out) out.textContent = String(counts[k] || 0);
            });
        });
    }

    var sparkGradSeq = 0;

    // 7. KPI 卡片迷你趋势折线（折线 + 垂直渐变填充 + 末点）
    function initSparklines(scope: ParentNode): void {
        WBUI.eachInScope(scope, '[data-wb-sparkline]', function (host) {
            if (!WBUI.markOnce(host, 'Sparkline')) return;
            const svg = host.querySelector<SVGSVGElement>('.stat-spark-svg');
            if (!svg) return;

            var values = parseNumList(host.getAttribute('data-points'));
            if (values.length < 2) {
                host.hidden = true;
                return;
            }

            var W = 88;
            var H = 30;
            var PX = 2.5;
            var PR = 4.5;
            var PY = 4.5;
            var PB = 4;

            var minVal = Math.min.apply(null, values);
            var maxVal = Math.max.apply(null, values);
            var span = maxVal - minVal;

            function xAt(i: number): number {
                return PX + (i * (W - PX - PR)) / Math.max(1, values.length - 1);
            }
            function yAt(v: number): number {
                if (span <= 0) {
                    return v === 0 ? H - PB : H / 2;
                }
                return H - PB - ((v - minVal) * (H - PY - PB)) / span;
            }

            var coords = values.map(function (v, i) {
                return { x: xAt(i), y: yAt(v) };
            });

            while (svg.firstChild) svg.removeChild(svg.firstChild);

            sparkGradSeq += 1;
            var gradId = 'wb-spark-grad-' + sparkGradSeq;

            var defs = svgEl('defs');
            var grad = svgEl('linearGradient');
            grad.setAttribute('id', gradId);
            grad.setAttribute('x1', '0');
            grad.setAttribute('y1', '0');
            grad.setAttribute('x2', '0');
            grad.setAttribute('y2', '1');

            var stopTop = svgEl('stop');
            stopTop.setAttribute('offset', '0%');
            stopTop.setAttribute('stop-color', 'currentColor');
            stopTop.setAttribute('stop-opacity', '0.24');

            var stopBot = svgEl('stop');
            stopBot.setAttribute('offset', '100%');
            stopBot.setAttribute('stop-color', 'currentColor');
            stopBot.setAttribute('stop-opacity', '0');

            grad.appendChild(stopTop);
            grad.appendChild(stopBot);
            defs.appendChild(grad);
            svg.appendChild(defs);

            var ptPairs = coords.map(function (p) {
                return p.x.toFixed(1) + ',' + p.y.toFixed(1);
            });
            var first = coords[0];
            var last = coords[coords.length - 1];

            var area = svgEl('path');
            area.setAttribute('class', 'stat-spark-area');
            area.setAttribute(
                'd',
                'M ' +
                    ptPairs.join(' L ') +
                    ' L ' +
                    last.x.toFixed(1) +
                    ',' +
                    H +
                    ' L ' +
                    first.x.toFixed(1) +
                    ',' +
                    H +
                    ' Z',
            );
            area.setAttribute('fill', 'url(#' + gradId + ')');
            svg.appendChild(area);

            var line = svgEl('polyline');
            line.setAttribute('class', 'stat-spark-line');
            line.setAttribute('points', ptPairs.join(' '));
            svg.appendChild(line);

            var dot = svgEl('circle');
            dot.setAttribute('class', 'stat-spark-dot');
            dot.setAttribute('cx', last.x.toFixed(1));
            dot.setAttribute('cy', last.y.toFixed(1));
            dot.setAttribute('r', '2.5');
            svg.appendChild(dot);
        });
    }

    function initAll(scope?: ParentNode): void {
        var root = scope || document;
        initGauges(root);
        initDonuts(root);
        initDotBars(root);
        initForecast(root);
        initScanRings(root);
        initLiveTasks(root);
        initSparklines(root);
    }

    WBUI.charts = { refresh: initAll };
    WBUI.register(initAll);
})(window as WBUIGlobalHost);
