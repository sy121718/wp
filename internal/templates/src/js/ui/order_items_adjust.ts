/* ui/order_items_adjust.ts — 待发货 / 部分发货订单明细改量、删行与新增商品交互：
 *   1. 注册 payload builder "order-items-adjust"，将明细行表格组装为 JSON 提交；
 *   2. 监听共享选品器 [data-variant-picker] 派发的 wb:variant-picked 事件追加新商品行；
 *   3. 支持删除完全未出库行（已出库/补发行锁定不可改删）。
 */
(function (global: WBUIGlobalHost) {
    'use strict';

    const ui = global.WBUI as WBUIRuntime | undefined;
    if (!ui) { return; }

    type AdjustSKULinePayload = import('./application-json.generated.d.ts').PackageSkuLine;
    type AdjustItemPayload = import('./application-json.generated.d.ts').AdjustOrderItemLine;
    type AdjustOrderItemsPayload = import('./application-json.generated.d.ts').AdjustOrderItemsReq;

    type PickedVariantDetail = Partial<import('./application-json.generated.d.ts').OrderVariantLookupItem> & {purchaseOptions?: HTMLElement};

    function parseRowSKULines(tr: HTMLElement): AdjustSKULinePayload[] | undefined {
        const inlineRows = tr.querySelectorAll<HTMLElement>('[data-oia-sku-row]');
        if (inlineRows.length > 0) {
            const out: AdjustSKULinePayload[] = [];
            inlineRows.forEach(r => {
                const code = (r.querySelector<HTMLInputElement>('[data-oia-sku-code]')?.value || '').trim().toUpperCase();
                const qty = parseInt(r.querySelector<HTMLInputElement>('[data-oia-sku-qty]')?.value || '', 10);
                if (code && Number.isFinite(qty) && qty > 0) {
                    out.push({ skuCode: code, qty });
                }
            });
            return out;
        }
        const raw = (tr.getAttribute('data-sku-lines') || '').trim();
        if (!raw) { return undefined; }
        try {
            const parsed: unknown = JSON.parse(raw);
            if (!Array.isArray(parsed)) { return undefined; }
            const out: AdjustSKULinePayload[] = [];
            for (const item of parsed) {
                if (typeof item !== 'object' || item === null) { continue; }
                const rec = item as Record<string, unknown>;
                const code = typeof rec.skuCode === 'string'
                    ? rec.skuCode.trim().toUpperCase()
                    : (typeof rec.sku_code === 'string' ? rec.sku_code.trim().toUpperCase() : '');
                const qty = typeof rec.qty === 'number' ? Math.trunc(rec.qty) : parseInt(String(rec.qty ?? ''), 10);
                if (code && Number.isFinite(qty) && qty > 0) {
                    out.push({ skuCode: code, qty });
                }
            }
            return out.length > 0 ? out : undefined;
        } catch {
            return undefined;
        }
    }

    if (ui.writeBase && typeof ui.writeBase.registerPayloadBuilder === 'function') {
        ui.writeBase.registerPayloadBuilder('order-items-adjust', function (form: HTMLFormElement): AdjustOrderItemsPayload {
            const projectId = (form.querySelector<HTMLInputElement>('input[name="projectId"]')?.value || '').trim();
            const orderId = parseInt(form.querySelector<HTMLInputElement>('input[name="orderId"]')?.value || '0', 10) || 0;
            const reason = (form.querySelector<HTMLTextAreaElement>('textarea[name="reason"]')?.value || '').trim();

            const items: AdjustItemPayload[] = [];
            form.querySelectorAll<HTMLElement>('tr[data-oia-row]').forEach(tr => {
                const orderItemId = parseInt(tr.getAttribute('data-item-id') || '0', 10) || 0;
                const productId = (tr.getAttribute('data-product-id') || '').trim();
                const variantId = (tr.getAttribute('data-variant-id') || '').trim();
                const skuCode = (tr.getAttribute('data-sku') || '').trim();
                const qtyInput = tr.querySelector<HTMLInputElement>('[data-oia-qty]');
                const priceInput = tr.querySelector<HTMLInputElement>('[data-oia-price]');
                const qty = parseInt(qtyInput ? qtyInput.value : '0', 10);
                const unitPrice = priceInput ? priceInput.value.trim() : '';
                const payload: AdjustItemPayload = {
                    orderItemId,
                    productId,
                    variantId,
                    skuCode,
                    quantity: Number.isFinite(qty) ? qty : 0,
                    unitPrice
                };
                if (form.dataset.customComposition === 'true' || orderItemId > 0) {
                    const skuLines = parseRowSKULines(tr);
                    if (skuLines && skuLines.length > 0) payload.skuLines = skuLines;
                }
                if (orderItemId === 0 && form.dataset.customComposition !== 'true') {
                    payload.selections = Array.from(tr.querySelectorAll<HTMLElement>('[data-purchase-selection]')).map(row => ({
                        itemId: row.querySelector<HTMLInputElement>('[name="selectionItemId"]')?.value || '',
                        variantId: row.querySelector<HTMLInputElement>('[name="selectionVariantId"]')?.value || '',
                        quantity: Number(row.querySelector<HTMLInputElement>('[name="selectionQuantity"]')?.value || '0')
                    })).filter(selection => selection.quantity > 0);
                }
                items.push(payload);
            });

            return { projectId, orderId, reason, items };
        });
    }

    function buildNewRow(form: HTMLFormElement, detail: PickedVariantDetail): HTMLTableRowElement {
        const tr = form.querySelector('[data-oia-pattern] tr')!.cloneNode(true) as HTMLTableRowElement;
        tr.dataset.oiaRow = '';
        tr.dataset.productId = detail.productId || '';
        tr.dataset.variantId = detail.variantId || '';
        tr.dataset.sku = detail.sku || '';

        const skuLines: AdjustSKULinePayload[] = [];
        if (Array.isArray(detail.skuLines)) {
            for (const l of detail.skuLines) {
                const code = typeof l.skuCode === 'string' ? l.skuCode.trim().toUpperCase() : '';
                const qty = typeof l.qty === 'number' && Number.isFinite(l.qty) ? Math.trunc(l.qty) : 0;
                if (code && qty > 0) { skuLines.push({ skuCode: code, qty }); }
            }
        }
        tr.setAttribute('data-sku-lines', JSON.stringify(skuLines));

        const stack = tr.querySelector<HTMLElement>('[data-oia-product]')!;
        stack.querySelector('strong')!.textContent = detail.productName || detail.sku || '';
        stack.querySelector('code')!.textContent = detail.sku || '';
        if (detail.variantLabel) {
            const variant = stack.querySelector<HTMLElement>('[data-oia-variant]')!;
            variant.textContent = detail.variantLabel;
            variant.hidden = false;
        }
        if (detail.isBundle && skuLines.length > 0) {
            const lines = stack.querySelector<HTMLElement>('[data-oia-lines]')!;
            lines.textContent = skuLines.map(l => l.skuCode + '×' + l.qty).join(', ');
            lines.hidden = false;
        }
        if (detail.purchaseOptions) {
            const options = detail.purchaseOptions.cloneNode(true) as HTMLElement;
            options.querySelectorAll<HTMLElement>('[id]').forEach(element => element.removeAttribute('id'));
            stack.appendChild(options);
        }
        const fields = stack.querySelector<HTMLElement>('[data-oia-manual-fields]');
        if (fields) {
            const manual = form.dataset.customComposition === 'true';
            fields.hidden = !manual;
            const pattern = fields.querySelector<HTMLElement>('[data-oia-sku-row]')!;
            const add = fields.querySelector('[data-oia-sku-add]')!;
            pattern.remove();
            for (const line of skuLines.length ? skuLines : [{skuCode: detail.sku || '', qty: 1}]) {
                const row = pattern.cloneNode(true) as HTMLElement;
                const code = row.querySelector<HTMLInputElement>('[data-oia-sku-code]')!;
                const quantity = row.querySelector<HTMLInputElement>('[data-oia-sku-qty]')!;
                code.value = line.skuCode;
                quantity.value = String(line.qty);
                code.disabled = quantity.disabled = !manual;
                add.before(row);
            }
        }
        tr.querySelector<HTMLInputElement>('[data-oia-price]')!.value = detail.priceText || '0.00';
        const qtyInput = tr.querySelector<HTMLInputElement>('[data-oia-qty]')!;
        qtyInput.min = detail.purchaseOptions?.dataset.purchaseMinimum || '1';
        qtyInput.value = qtyInput.min;
        return tr;
    }

    if (typeof ui.registerControl !== 'function') { return; }

    ui.registerControl<HTMLFormElement>('[data-write-builder="order-items-adjust"]', 'OrderItemsAdjust', (form, signal) => {
        const tbody = form.querySelector<HTMLElement>('[data-oia-table] tbody, [data-oia-tbody]');
        if (!tbody || !form.querySelector('[data-oia-pattern]')) { return; }

        form.addEventListener('wb:variant-picked', (ev: Event) => {
            const custom = ev as CustomEvent<PickedVariantDetail>;
            const detail = custom.detail;
            if (!detail || !detail.variantId) { return; }
            const row = buildNewRow(form, detail);
            tbody.appendChild(row);
            if (form.dataset.customComposition === 'true') row.querySelectorAll<HTMLInputElement>('[data-purchase-facts] input').forEach(input => { input.disabled = true; });
        }, { signal });

        form.addEventListener('click', (ev: MouseEvent) => {
            const target = ev.target;
            if (!(target instanceof HTMLElement)) { return; }
            const addSKU = target.closest('[data-oia-sku-add]');
            if (addSKU) {
                const fields = addSKU.closest('[data-oia-manual-fields]');
                const source = fields?.querySelector('[data-oia-sku-row]');
                if (source) { const row = source.cloneNode(true) as HTMLElement; row.querySelectorAll<HTMLInputElement>('input').forEach(input => { input.disabled = false; input.value = input.type === 'number' ? '1' : ''; }); addSKU.before(row); }
                return;
            }
            const removeSKU = target.closest('[data-oia-sku-remove]');
            if (removeSKU) {
                const row = removeSKU.closest('[data-oia-sku-row]');
                if (row?.parentElement?.querySelectorAll('[data-oia-sku-row]').length === 1) row.querySelector<HTMLInputElement>('[data-oia-sku-code]')!.value = '';
                else row?.remove();
                return;
            }
            const removeBtn = target.closest('[data-oia-remove]');
            if (!removeBtn) { return; }
            const row = removeBtn.closest<HTMLElement>('tr[data-oia-row]');
            if (!row || row.getAttribute('data-locked') === '1') { return; }
            row.remove();
        }, { signal });
    });
})(window as WBUIGlobalHost);
