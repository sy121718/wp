/* ui/order_variant_picker.ts — 订单域共享异步选品器（[data-variant-picker]）：
 *   1. 防抖调用 GET /admin/orders/variant-lookup?project=...&q=... 检索启用变体；
 *   2. 展示商品名 / 规格 / SKU / 单价 / 套餐标识 / 可售库存，支持键盘与鼠标选取；
 *   3. 选中后读取服务器购买选项；标准选择和独立授权的手工 SKU 模式显式切换。
 *      append 模式确认选项后才派发新增行事件。
 */
(function (global: WBUIGlobalHost) {
    'use strict';

    const ui = global.WBUI as WBUIRuntime | undefined;
    if (!ui) { return; }

    const DEFAULT_LOOKUP_URL = '/admin/orders/variant-lookup';
    const DEFAULT_LIMIT = 20;
    const DEBOUNCE_MS = 250;

    type VariantSKULine = import('./application-json.generated.d.ts').OrderVariantSKULineResp;
    type VariantLookupHit = import('./application-json.generated.d.ts').OrderVariantLookupItem;

    function isRecord(v: unknown): v is Record<string, unknown> {
        return typeof v === 'object' && v !== null && !Array.isArray(v);
    }

    function parseSKULines(raw: unknown): VariantSKULine[] {
        if (!Array.isArray(raw)) { return []; }
        const out: VariantSKULine[] = [];
        for (const item of raw) {
            if (!isRecord(item)) { continue; }
            const code = typeof item.skuCode === 'string'
                ? item.skuCode.trim().toUpperCase()
                : (typeof item.sku_code === 'string' ? item.sku_code.trim().toUpperCase() : '');
            const qty = typeof item.qty === 'number' ? Math.trunc(item.qty) : parseInt(String(item.qty ?? ''), 10);
            if (code && Number.isFinite(qty) && qty > 0) {
                out.push({ skuCode: code, qty });
            }
        }
        return out;
    }

    function parseHits(raw: unknown): VariantLookupHit[] {
        if (!Array.isArray(raw)) { return []; }
        const out: VariantLookupHit[] = [];
        for (const item of raw) {
            if (!isRecord(item)) { continue; }
            const productId = typeof item.productId === 'string' ? item.productId.trim() : '';
            const variantId = typeof item.variantId === 'string' ? item.variantId.trim() : '';
            const sku = typeof item.sku === 'string' ? item.sku.trim() : '';
            if (!variantId || !sku) { continue; }
            out.push({
                productId,
                variantId,
                productName: typeof item.productName === 'string' ? item.productName : '',
                variantLabel: typeof item.variantLabel === 'string' ? item.variantLabel : '',
                sku,
                price: typeof item.price === 'number' && Number.isFinite(item.price) ? item.price : 0,
                priceText: typeof item.priceText === 'string' ? item.priceText : '0.00',
                isBundle: item.isBundle === true,
                available: typeof item.available === 'number' && Number.isFinite(item.available) ? item.available : 0,
                hasAvailable: item.hasAvailable === true,
                skuLines: parseSKULines(item.skuLines)
            });
        }
        return out;
    }

    function parseJSONSKULines(raw: string | null): VariantSKULine[] {
        if (!raw) { return []; }
        try {
            return parseSKULines(JSON.parse(raw));
        } catch {
            return [];
        }
    }

    function summaryTextOf(hit: VariantLookupHit, bundleLabel: string): string {
        const parts: string[] = [];
        if (hit.productName) { parts.push(hit.productName); }
        if (hit.variantLabel) { parts.push(hit.variantLabel); }
        const base = parts.join(' · ') || hit.sku;
        const suffix = hit.isBundle && bundleLabel ? ' [' + bundleLabel + ']' : '';
        return base + ' (' + hit.sku + ')' + suffix;
    }

    function resolveProjectID(root: HTMLElement): string {
        const explicit = (root.getAttribute('data-project-id') || '').trim();
        if (explicit) { return explicit; }
        const form = root.closest('form');
        const input = form?.querySelector<HTMLInputElement>('input[name="projectId"], input[name="project"]');
        return input ? input.value.trim() : '';
    }

    function partsOf(root: HTMLElement) {
        return {
            search: root.querySelector<HTMLInputElement>('[data-vp-search]'),
            results: root.querySelector<HTMLElement>('[data-vp-results]'),
            selected: root.querySelector<HTMLElement>('[data-vp-selected]'),
            productId: root.querySelector<HTMLInputElement>('[data-vp-product-id]'),
            variantId: root.querySelector<HTMLInputElement>('[data-vp-variant-id]'),
            sku: root.querySelector<HTMLInputElement>('[data-vp-sku]'),
            linesHost: root.querySelector<HTMLElement>('[data-vp-sku-lines]'),
            linesList: root.querySelector<HTMLElement>('[data-vp-sku-list]')
        };
    }

    function createSKURow(root: HTMLElement, codeName: string, qtyName: string, line: VariantSKULine): HTMLElement {
        const row = document.createElement('div');
        row.className = 'action-row';
        row.setAttribute('data-vp-sku-row', '');

        const codeInput = document.createElement('input');
        codeInput.type = 'text';
        codeInput.className = 'form-input';
        codeInput.name = codeName;
        codeInput.value = line.skuCode;
        codeInput.required = true;
        codeInput.maxLength = 80;
        codeInput.autocomplete = 'off';
        const codeLabel = root.getAttribute('data-vp-sku-code') || 'SKU';
        codeInput.placeholder = codeLabel;
        codeInput.setAttribute('aria-label', codeLabel);

        const qtyInput = document.createElement('input');
        qtyInput.type = 'number';
        qtyInput.className = 'form-input stock-qty';
        qtyInput.name = qtyName;
        qtyInput.min = '1';
        qtyInput.step = '1';
        qtyInput.required = true;
        qtyInput.value = String(line.qty > 0 ? line.qty : 1);
        const qtyLabel = root.getAttribute('data-vp-sku-qty') || 'Qty';
        qtyInput.setAttribute('aria-label', qtyLabel);

        const removeBtn = document.createElement('button');
        removeBtn.type = 'button';
        removeBtn.className = 'btn btn-sm btn-ghost';
        removeBtn.setAttribute('data-vp-sku-remove', '');
        const removeLabel = root.getAttribute('data-vp-remove') || '×';
        removeBtn.setAttribute('aria-label', removeLabel);
        removeBtn.textContent = '×';

        const manual = root.closest('form')?.querySelector<HTMLInputElement>('[data-vp-custom-mode]')?.checked === true;
        codeInput.disabled = !manual;
        qtyInput.disabled = !manual;
        row.appendChild(codeInput);
        row.appendChild(qtyInput);
        row.appendChild(removeBtn);
        return row;
    }

    function renderSKULines(root: HTMLElement, lines: VariantSKULine[], show: boolean) {
        const p = partsOf(root);
        if (!p.linesHost || !p.linesList) { return; }
        const codeName = p.linesHost.getAttribute('data-vp-code-name') || 'skuLineCode';
        const qtyName = p.linesHost.getAttribute('data-vp-qty-name') || 'skuLineQty';
        p.linesList.replaceChildren();
        if (!show) {
            p.linesHost.hidden = true;
            return;
        }
        const effective = lines.length > 0 ? lines : [{ skuCode: '', qty: 1 }];
        for (const l of effective) {
            p.linesList.appendChild(createSKURow(root, codeName, qtyName, l));
        }
        p.linesHost.hidden = root.closest('form')?.querySelector<HTMLInputElement>('[data-vp-custom-mode]')?.checked !== true;
    }

    function closeResults(results: HTMLElement | null) {
        if (!results) { return; }
        results.hidden = true;
        results.replaceChildren();
    }

    function activeHit(results: HTMLElement): HTMLElement | null {
        return results.querySelector<HTMLElement>('[data-vp-hit][aria-selected="true"]');
    }

    function moveActive(results: HTMLElement, delta: number) {
        const hits = Array.from(results.querySelectorAll<HTMLElement>('[data-vp-hit]'));
        if (!hits.length) { return; }
        const cur = activeHit(results);
        const idx = cur ? hits.indexOf(cur) : -1;
        let next = idx + delta;
        if (next < 0) { next = hits.length - 1; }
        if (next >= hits.length) { next = 0; }
        hits.forEach(h => h.setAttribute('aria-selected', 'false'));
        hits[next].setAttribute('aria-selected', 'true');
    }

    function applyPick(root: HTMLElement, hit: VariantLookupHit) {
        const p = partsOf(root);
        const mode = (root.getAttribute('data-vp-mode') || '').trim();
        const bundleLabel = root.getAttribute('data-vp-bundle') || '';
        const stockLabel = root.getAttribute('data-vp-stock') || '';

        closeResults(p.results);
        if (mode === 'coupon') {
            const list = root.querySelector('[data-vp-coupon-selected]');
            const field = root.dataset.vpField;
            const value = root.dataset.vpKind === 'product' ? hit.productId : hit.variantId;
            if (!list || !field || !value || Array.from(list.querySelectorAll<HTMLElement>('[data-vp-coupon-item]')).some(item => item.dataset.value === value)) return;
            const item = document.createElement('div'); item.className = 'action-row'; item.setAttribute('data-vp-coupon-item',''); item.dataset.value = value;
            const input = document.createElement('input'); input.type = 'hidden'; input.name = field; input.value = value;
            const label = document.createElement('span'); label.textContent = root.dataset.vpKind === 'product' ? hit.productName : [hit.productName, hit.variantLabel, hit.sku].filter(Boolean).join(' · ');
            const remove = document.createElement('button'); remove.type = 'button'; remove.className = 'btn btn-sm btn-ghost'; remove.setAttribute('data-vp-coupon-remove',''); remove.textContent = root.dataset.vpRemove || '×';
            item.append(input,label,remove); list.append(item);
            if (p.search) p.search.value = '';
            input.dispatchEvent(new Event('input',{bubbles:true}));
            return;
        }

        pickedVariants.set(root, hit);
        const options = root.querySelector<HTMLElement>('[data-vp-options]');
        const refresh = root.querySelector<HTMLButtonElement>('[data-vp-options-refresh]');
        const append = root.querySelector<HTMLButtonElement>('[data-vp-append]');
        if (append) append.disabled = true;
        options?.replaceChildren();
        if (refresh) {
            const url = new URL(refresh.dataset.readSrc || '', document.baseURI);
            url.searchParams.set('projectId', resolveProjectID(root));
            url.searchParams.set('productId', hit.productId);
            url.searchParams.set('variantId', hit.variantId);
            refresh.dataset.readSrc = url.pathname + url.search;
            refresh.click();
        }
        if (p.productId) { p.productId.value = hit.productId; }
        if (p.variantId) { p.variantId.value = hit.variantId; }
        if (p.sku) { p.sku.value = hit.sku; }
        const label = summaryTextOf(hit, bundleLabel);
        if (p.search) { p.search.value = label; }
        if (p.selected) {
            const stockPart = hit.hasAvailable ? ' · ' + stockLabel + ' ' + hit.available : '';
            p.selected.textContent = label + ' · ' + hit.priceText + stockPart;
            p.selected.hidden = false;
        }

        const forceLines = p.linesHost?.getAttribute('data-vp-force-lines') === '1';
        const isBundle = hit.isBundle || (hit.skuLines?.length || 0) > 1;
        renderSKULines(root, hit.skuLines || [], isBundle || forceLines);

        if (mode !== 'append') root.dispatchEvent(new CustomEvent('wb:variant-picked', { bubbles: true, detail: hit }));
    }

    function renderResults(root: HTMLElement, hits: VariantLookupHit[]) {
        const results = partsOf(root).results;
        if (!results) { return; }
        results.replaceChildren();
        if (!hits.length) {
            const empty = document.createElement('p');
            empty.className = 'hint';
            empty.textContent = root.getAttribute('data-vp-empty') || '';
            results.appendChild(empty);
            results.hidden = false;
            return;
        }
        const bundleLabel = root.getAttribute('data-vp-bundle') || '';
        const stockLabel = root.getAttribute('data-vp-stock') || '';
        hits.forEach((hit, idx) => {
            const btn = document.createElement('button');
            btn.type = 'button';
            btn.className = 'wbs-option';
            btn.setAttribute('data-vp-hit', hit.variantId);
            btn.setAttribute('role', 'option');
            btn.setAttribute('aria-selected', idx === 0 ? 'true' : 'false');

            const main = summaryTextOf(hit, bundleLabel);
            const metaParts = [hit.priceText];
            if (hit.hasAvailable) {
                metaParts.push((stockLabel ? stockLabel + ' ' : '') + String(hit.available));
            }
            btn.textContent = main + ' · ' + metaParts.join(' · ');

            btn.addEventListener('click', () => {
                applyPick(root, hit);
            });
            results.appendChild(btn);
        });
        results.hidden = false;
    }

    const activeControllers = new WeakMap<HTMLElement, AbortController>();
    const pickedVariants = new WeakMap<HTMLElement, VariantLookupHit>();

    function runLookup(root: HTMLElement, outerSignal: AbortSignal) {
        const p = partsOf(root);
        const projectId = resolveProjectID(root);
        if (!projectId) {
            closeResults(p.results);
            return;
        }
        const keyword = (p.search ? p.search.value : '').trim();
        const seq = String((parseInt(root.dataset.vpSeq || '0', 10) || 0) + 1);
        root.dataset.vpSeq = seq;

        const prev = activeControllers.get(root);
        if (prev) { prev.abort(); }

        const ctrl = new AbortController();
        activeControllers.set(root, ctrl);
        if (outerSignal.aborted) { ctrl.abort(); return; }
        outerSignal.addEventListener('abort', () => ctrl.abort(), { once: true });

        const base = root.getAttribute('data-lookup-url') || DEFAULT_LOOKUP_URL;
        const limit = parseInt(root.getAttribute('data-vp-limit') || '', 10) || DEFAULT_LIMIT;
        const url = base
            + '?project=' + encodeURIComponent(projectId)
            + (root.dataset.vpSite ? '&siteId=' + encodeURIComponent(root.dataset.vpSite) : '')
            + '&q=' + encodeURIComponent(keyword)
            + '&limit=' + encodeURIComponent(String(limit));

        fetch(url, {
            headers: { Accept: 'application/json' },
            credentials: 'same-origin',
            redirect: 'error',
            signal: ctrl.signal
        })
            .then(res => {
                if (!ui?.writeBase) { return null; }
                return ui.writeBase.readJSON(res).then(env => (res.ok ? env : null)).catch(() => null);
            })
            .then(env => {
                if (root.dataset.vpSeq !== seq || !root.isConnected) { return; }
                if (!env) { closeResults(p.results); return; }
                renderResults(root, parseHits(env.data));
            })
            .catch(() => {
                if (root.dataset.vpSeq !== seq || !root.isConnected) { return; }
                closeResults(p.results);
            })
            .finally(() => {
                if (activeControllers.get(root) === ctrl) { activeControllers.delete(root); }
            });
    }

    function bindSourceSelectSync(root: HTMLElement, signal: AbortSignal) {
        const form = root.closest('form');
        if (!form) { return; }
        const sourceSel = form.querySelector<HTMLSelectElement>('[data-vp-source-select]');
        if (!sourceSel) { return; }
        const qtyInput = form.querySelector<HTMLInputElement>('[data-vp-qty-sync]');

        const syncFromSource = () => {
            const opt = sourceSel.options[sourceSel.selectedIndex];
            if (!opt) { return; }
            const qty = (opt.getAttribute('data-qty') || '').trim();
            if (qtyInput && qty) { qtyInput.value = qty; }
            const isBundle = opt.getAttribute('data-is-bundle') === '1';
            const lines = parseJSONSKULines(opt.getAttribute('data-sku-lines'));
            const p = partsOf(root);
            if (p.linesHost) {
                p.linesHost.setAttribute('data-vp-force-lines', isBundle || lines.length > 1 ? '1' : '0');
            }
            const hasPickedTarget = !!(p.variantId && p.variantId.value.trim());
            if (!hasPickedTarget) {
                renderSKULines(root, lines, isBundle || lines.length > 1);
            }
        };

        sourceSel.addEventListener('change', syncFromSource, { signal });
        syncFromSource();
    }

    if (typeof ui.registerControl !== 'function') { return; }

    function syncCompositionMode(form: HTMLFormElement): void {
        const toggle = form.querySelector<HTMLInputElement>('[data-vp-custom-mode]');
        const manual = toggle?.checked === true;
        if (!form.dataset.standardAction) form.dataset.standardAction = form.getAttribute('action') || '';
        form.setAttribute('action', manual ? toggle!.dataset.customAction || '' : form.dataset.standardAction);
        form.dataset.customComposition = manual ? 'true' : 'false';
        form.querySelectorAll<HTMLElement>('[data-vp-sku-lines], [data-oia-manual-fields]').forEach(host => { host.hidden = !manual; });
        form.querySelectorAll<HTMLInputElement>('[data-vp-sku-lines] input, [data-oia-sku-row] input').forEach(input => { input.disabled = !manual; });
        form.querySelectorAll<HTMLInputElement>('[data-purchase-facts] input').forEach(input => { input.disabled = manual; });
        const reason = form.querySelector<HTMLTextAreaElement>('[name="reason"]');
        if (reason) {
            if (!reason.dataset.standardRequired) reason.dataset.standardRequired = reason.required ? 'true' : 'false';
            reason.required = manual || reason.dataset.standardRequired === 'true';
        }
    }
    ui.registerControl<HTMLFormElement>('form:has([data-vp-custom-mode])', 'OrderCompositionMode', (form, signal) => {
        form.addEventListener('change', event => {
            if (event.target instanceof HTMLInputElement && event.target.matches('[data-vp-custom-mode]')) syncCompositionMode(form);
        }, {signal});
        syncCompositionMode(form);
    });
    ui.registerControl<HTMLElement>('[data-vp-options] [data-purchase-facts]', 'OrderPurchaseOptions', facts => {
        const root = facts.closest<HTMLElement>('[data-variant-picker]');
        const form = root?.closest('form');
        if (!root || !form) return;
        const prefix = root.dataset.vpSelectionPrefix;
        if (prefix === 'reship') facts.querySelectorAll<HTMLInputElement>('input[name^="selection"]').forEach(input => {
            input.name = 'reship' + input.name.charAt(0).toUpperCase() + input.name.slice(1);
        });
        syncCompositionMode(form);
        root.querySelector<HTMLButtonElement>('[data-vp-append]')?.removeAttribute('disabled');
    });

    ui.registerControl<HTMLElement>('[data-variant-picker]', 'OrderVariantPicker', (root, signal) => {
        const p = partsOf(root);
        if (!p.search) { return; }
        const searchInput = p.search;
        const mode = (root.getAttribute('data-vp-mode') || '').trim();
        let debounceTimer = 0;
        let blurTimer = 0;
        root.querySelector<HTMLButtonElement>('[data-vp-append]')?.addEventListener('click', () => {
            const hit = pickedVariants.get(root);
            const facts = root.querySelector<HTMLElement>('[data-vp-options] [data-purchase-facts]');
            if (!hit || !facts || !Array.from(facts.querySelectorAll<HTMLInputElement>('input')).every(input => input.checkValidity())) return;
            root.dispatchEvent(new CustomEvent('wb:variant-picked', {bubbles:true, detail:{...hit, purchaseOptions:facts}}));
        }, {signal});

        signal.addEventListener('abort', () => {
            if (debounceTimer) { global.clearTimeout(debounceTimer); debounceTimer = 0; }
            if (blurTimer) { global.clearTimeout(blurTimer); blurTimer = 0; }
            const inflight = activeControllers.get(root);
            if (inflight) { inflight.abort(); activeControllers.delete(root); }
        }, { once: true });

        searchInput.addEventListener('input', () => {
            root.dataset.vpSeq = String((Number(root.dataset.vpSeq) || 0) + 1);
            activeControllers.get(root)?.abort();
            closeResults(p.results);
            pickedVariants.delete(root);
            const refresh = root.querySelector<HTMLButtonElement>('[data-vp-options-refresh]');
            if (refresh) refresh.dataset.readSrc = new URL(refresh.dataset.readSrc || '', document.baseURI).pathname;
            root.querySelector('[data-vp-options]')?.replaceChildren();
            root.querySelector<HTMLButtonElement>('[data-vp-append]')?.setAttribute('disabled', '');
            if (mode !== 'append' && mode !== 'coupon') {
                if (p.productId) { p.productId.value = ''; }
                if (p.variantId) { p.variantId.value = ''; }
                if (p.sku) { p.sku.value = ''; }
                if (p.selected) { p.selected.textContent = ''; p.selected.hidden = true; }
            }
            if (debounceTimer) { global.clearTimeout(debounceTimer); }
            debounceTimer = global.setTimeout(() => runLookup(root, signal), DEBOUNCE_MS);
        }, { signal });

        searchInput.addEventListener('focus', () => {
            if (p.results && p.results.hidden) {
                runLookup(root, signal);
            }
        }, { signal });

        searchInput.addEventListener('keydown', (ev: KeyboardEvent) => {
            const results = p.results;
            if (!results || results.hidden) {
                if (ev.key === 'ArrowDown') { runLookup(root, signal); }
                return;
            }
            if (ev.key === 'ArrowDown') { ev.preventDefault(); moveActive(results, 1); return; }
            if (ev.key === 'ArrowUp') { ev.preventDefault(); moveActive(results, -1); return; }
            if (ev.key === 'Escape') { closeResults(results); return; }
            if (ev.key === 'Enter') {
                const hit = activeHit(results);
                if (!hit) { return; }
                ev.preventDefault();
                hit.click();
            }
        }, { signal });

        searchInput.addEventListener('blur', () => {
            if (blurTimer) { global.clearTimeout(blurTimer); }
            blurTimer = global.setTimeout(() => closeResults(p.results), 150);
        }, { signal });

        root.addEventListener('click', (ev: MouseEvent) => {
            const target = ev.target;
            if (!(target instanceof HTMLElement)) { return; }
            const couponRemove = target.closest('[data-vp-coupon-remove]');
            if (couponRemove) { couponRemove.closest('[data-vp-coupon-item]')?.remove(); return; }
            const addBtn = target.closest('[data-vp-sku-add]');
            if (addBtn && p.linesHost && p.linesList) {
                const codeName = p.linesHost.getAttribute('data-vp-code-name') || 'skuLineCode';
                const qtyName = p.linesHost.getAttribute('data-vp-qty-name') || 'skuLineQty';
                p.linesList.appendChild(createSKURow(root, codeName, qtyName, { skuCode: '', qty: 1 }));
                p.linesHost.hidden = false;
                return;
            }
            const removeBtn = target.closest('[data-vp-sku-remove]');
            if (removeBtn) {
                const row = removeBtn.closest('[data-vp-sku-row]');
                if (row) { row.remove(); }
            }
        }, { signal });

        bindSourceSelectSync(root, signal);
    });
})(window as WBUIGlobalHost);
