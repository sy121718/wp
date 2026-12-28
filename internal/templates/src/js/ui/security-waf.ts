// WAF 图表只投影服务端交付的事实，不推导业务合计或攻击比例。
(function (global: WBUIGlobalHost) {
    const ui = global.WBUI as WBUIRuntime;
    const ns = 'http://www.w3.org/2000/svg';
    const node = <K extends keyof SVGElementTagNameMap>(tag: K): SVGElementTagNameMap[K] => document.createElementNS(ns, tag);
    const count = (raw: string | undefined): number | null => {
        if (raw === undefined || !/^\d+$/.test(raw)) return null;
        const value = Number(raw);
        return Number.isSafeInteger(value) && value >= 0 ? value : null;
    };

    const rowText = (row: HTMLElement): string => Array.from(row.querySelectorAll('td')).map(cell => cell.textContent?.trim() || '').join(' · ');

    ui.registerControl('[data-waf-trend]', 'SecurityTrend', (host, signal) => {
        const stage = host.querySelector<HTMLElement>('[data-waf-chart]');
        const rows = Array.from(host.querySelectorAll<HTMLElement>('[data-waf-trend-data] tbody tr[data-day]'));
        if (!stage || rows.length === 0 || rows.length > 7) return;
        const facts = rows.map(row => ({ day: row.dataset.day, events: count(row.dataset.events), matched: count(row.dataset.matched), limited: count(row.dataset.limited) }));
        if (facts.some(fact => !fact.day || fact.events === null || fact.matched === null || fact.limited === null)) return;
        function draw() {
            if (signal.aborted || !host.isConnected) return;
            const width = Math.max(280, stage!.clientWidth), height = Math.max(180, stage!.clientHeight);
            const left = 40, top = 16, bottom = height - 30, right = width - 15;
            // 最大值、坐标与颜色是绘图几何；可见业务数值始终直接取原始表格。
            let maximum = 1;
            for (const fact of facts) maximum = Math.max(maximum, fact.events!, fact.matched!, fact.limited!);
            const svg = node('svg');
            svg.setAttribute('viewBox', `0 0 ${width} ${height}`);
            for (let tick = 0; tick <= 4; tick++) {
                const y = top + (bottom - top) * tick / 4;
                const line = node('line');
                line.setAttribute('x1', String(left)); line.setAttribute('x2', String(right)); line.setAttribute('y1', String(y)); line.setAttribute('y2', String(y)); line.setAttribute('class', 'waf-chart-grid'); svg.appendChild(line);
                const label = node('text'); label.setAttribute('x', String(left - 8)); label.setAttribute('y', String(y + 3)); label.setAttribute('text-anchor', 'end'); label.setAttribute('class', 'waf-chart-label'); label.textContent = String(Math.round(maximum * (1 - tick / 4))); svg.appendChild(label);
            }
            const series = [
                ['events', 'waf-chart-line--events'],
                ['matched', 'waf-chart-line--matched'],
                ['limited', 'waf-chart-line--limited'],
            ] as const;
            series.forEach(([key, className]) => {
                const line = node('polyline');
                line.setAttribute('class', `waf-chart-line ${className}`);
                line.setAttribute('points', facts.map((fact, index) => `${facts.length === 1 ? (left + right) / 2 : left + (right - left) * index / (facts.length - 1)},${bottom - (bottom - top) * fact[key]! / maximum}`).join(' '));
                svg.appendChild(line);
            });
            facts.forEach((fact, index) => {
                const x = facts.length === 1 ? (left + right) / 2 : left + (right - left) * index / (facts.length - 1);
                const label = node('text'); label.setAttribute('x', String(x)); label.setAttribute('y', String(height - 8)); label.setAttribute('text-anchor', 'middle'); label.setAttribute('class', 'waf-chart-label'); label.textContent = fact.day!.slice(5); svg.appendChild(label);
                const dot = node('circle'); dot.setAttribute('cx', String(x)); dot.setAttribute('cy', String(bottom - (bottom - top) * fact.matched! / maximum)); dot.setAttribute('r', '3'); dot.setAttribute('fill', '#27886d');
                const title = node('title'); title.textContent = rowText(rows[index]) || fact.day!; dot.appendChild(title); svg.appendChild(dot);
            });
            stage!.replaceChildren(svg);
        }
        stage.hidden = false;
        draw();
        const observer = new ResizeObserver(draw); observer.observe(stage);
        signal.addEventListener('abort', () => { observer.disconnect(); stage.replaceChildren(); stage.hidden = true; }, { once: true });
    });

    ui.registerControl('[data-waf-world]', 'SecurityWorld', (host, signal) => {
        const stage = host.querySelector<HTMLElement>('[data-waf-map]');
        const status = host.querySelector<HTMLElement>('[data-waf-map-status]');
        const source = host.dataset.mapSrc;
        if (!stage || !source) return;
        const address = new URL(source, location.href);
        if (address.origin !== location.origin || address.pathname !== '/static/data/security-world.svg') return;
        const records = new Map<string, { events: number; text: string }>();
        for (const row of host.querySelectorAll<HTMLElement>('[data-waf-country-data] tbody tr[data-country]')) {
            const code = row.dataset.country, events = count(row.dataset.events);
            if (code && /^[A-Z]{2}$/.test(code) && events !== null) records.set(code, { events, text: rowText(row) || code });
        }
        fetch(address, { signal, credentials: 'same-origin', redirect: 'error', headers: { Accept: 'image/svg+xml' } }).then(async response => {
            if (!response.ok || !(response.headers.get('Content-Type') || '').includes('image/svg+xml')) throw new Error('map');
            const text = await response.text();
            if (text.length > 1_500_000 || signal.aborted || !host.isConnected) return;
            const documentMap = new DOMParser().parseFromString(text, 'image/svg+xml');
            const root = documentMap.documentElement;
            if (root.localName !== 'svg' || root.namespaceURI !== ns || root.getAttribute('viewBox') !== '0 0 1000 500') throw new Error('map');
            const svg = node('svg'); svg.setAttribute('viewBox', '0 0 1000 500');
            let maximum = 1;
            records.forEach(record => { maximum = Math.max(maximum, record.events); });
            // 只复制本地边界的路径几何和国家代码，不引入SVG中的脚本、外链或事件属性。
            for (const boundary of root.querySelectorAll('path[data-country]')) {
                const code = boundary.getAttribute('data-country') || '', geometry = boundary.getAttribute('d') || '';
                if (!/^[A-Z]{2}$/.test(code) || !geometry || geometry.length > 250000 || !/^[MmLlHhVvCcSsQqTtAaZz\d.,\s+eE-]+$/.test(geometry)) continue;
                const path = node('path'); path.setAttribute('d', geometry); path.dataset.country = code;
                if (boundary.getAttribute('fill-rule') === 'evenodd') path.setAttribute('fill-rule', 'evenodd');
                const record = records.get(code);
                if (record && record.events > 0) path.dataset.wafLevel = String(Math.max(1, Math.ceil(Math.log1p(record.events) / Math.log1p(maximum) * 4)));
                const title = node('title'); title.textContent = record ? record.text : `${code} · ${host.dataset.noCountry || ''}`; path.appendChild(title);
                if (record && record.events > 0) { path.setAttribute('tabindex', '0'); path.setAttribute('aria-label', title.textContent || code); }
                path.addEventListener('focus', () => { if (status) status.textContent = title.textContent; }, { signal });
                path.addEventListener('pointerenter', () => { if (status) status.textContent = title.textContent; }, { signal });
                svg.appendChild(path);
            }
            if (!signal.aborted && host.isConnected) stage.replaceChildren(svg);
        }).catch(() => {
            if (!signal.aborted && host.isConnected && status) status.textContent = host.dataset.mapError || '';
        });
    });

    ui.registerControl('[data-waf-screen]', 'SecurityFullscreen', (host, signal) => {
        const button = host.querySelector<HTMLButtonElement>('[data-waf-fullscreen]');
        if (!button || !document.fullscreenEnabled) return;
        button.hidden = false;
        const update = () => { button.textContent = document.fullscreenElement === host ? button.dataset.exit || '' : button.dataset.enter || ''; };
        document.addEventListener('fullscreenchange', update, { signal });
        button.addEventListener('click', () => {
            const operation = document.fullscreenElement === host ? document.exitFullscreen() : host.requestFullscreen();
            void operation.catch(() => { button.focus(); });
        }, { signal });
        signal.addEventListener('abort', () => { if (document.fullscreenElement === host) void document.exitFullscreen().catch(() => {}); }, { once: true });
    });
})(window as WBUIGlobalHost);
