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
        const tr = document.createElement('tr');
        tr.setAttribute('data-oia-row', '');
        tr.setAttribute('data-item-id', '0');
        tr.setAttribute('data-product-id', detail.productId || '');
        tr.setAttribute('data-variant-id', detail.variantId || '');
        tr.setAttribute('data-sku', detail.sku || '');
        tr.setAttribute('data-locked', '0');

        const skuLines: AdjustSKULinePayload[] = [];
        if (Array.isArray(detail.skuLines)) {
            for (const l of detail.skuLines) {
                const code = typeof l.skuCode === 'string' ? l.skuCode.trim().toUpperCase() : '';
                const qty = typeof l.qty === 'number' && Number.isFinite(l.qty) ? Math.trunc(l.qty) : 0;
                if (code && qty > 0) { skuLines.push({ skuCode: code, qty }); }
            }
        }
        tr.setAttribute('data-sku-lines', JSON.stringify(skuLines));

        const prodCell = document.createElement('td');
        prodCell.setAttribute('data-label', form.getAttribute('data-oia-col-prod') || '');
        const stack = document.createElement('div');
        stack.className = 'cell-stack';
        const title = document.createElement('strong');
        title.textContent = detail.productName || detail.sku || '';
        stack.appendChild(title);
        if (detail.variantLabel) {
            const meta = document.createElement('span');
            meta.className = 'move-meta';
            meta.textContent = detail.variantLabel;
            stack.appendChild(meta);
        }
        const skuEl = document.createElement('code');
        skuEl.textContent = detail.sku || '';
        stack.appendChild(skuEl);
        if (detail.isBundle && skuLines.length > 0) {
            const linesText = document.createElement('span');
            linesText.className = 'move-meta';
            linesText.textContent = skuLines.map(l => l.skuCode + '×' + l.qty).join(', ');
            stack.appendChild(linesText);
        }
        if (detail.purchaseOptions) {
            const options = detail.purchaseOptions.cloneNode(true) as HTMLElement;
            options.querySelectorAll<HTMLElement>('[id]').forEach(element => element.removeAttribute('id'));
            stack.appendChild(options);
        }
        const manual = form.dataset.customComposition === 'true';
        const manualFields = document.createElement('div');
        manualFields.className = 'stack'; manualFields.setAttribute('data-oia-manual-fields',''); manualFields.hidden = !manual;
        {
            for (const line of skuLines.length ? skuLines : [{skuCode: detail.sku || '', qty: 1}]) {
                const row = document.createElement('div');
                row.setAttribute('data-oia-sku-row', '');
                const code = document.createElement('input');
                code.className = 'form-input';
                code.setAttribute('data-oia-sku-code', ''); code.value = line.skuCode; code.required = true;
                code.setAttribute('aria-label', form.dataset.oiaSkuLabel || 'SKU');
                const quantity = document.createElement('input');
                quantity.className = 'form-input';
                quantity.type = 'number'; quantity.min = '1'; quantity.step = '1'; quantity.value = String(line.qty); quantity.required = true;
                quantity.setAttribute('data-oia-sku-qty', ''); quantity.setAttribute('aria-label', form.dataset.oiaColQty || 'Quantity');
                code.disabled = !manual; quantity.disabled = !manual;
                const remove = document.createElement('button'); remove.type = 'button'; remove.className = 'btn btn-sm btn-ghost'; remove.setAttribute('data-oia-sku-remove',''); remove.textContent = form.dataset.oiaRemoveLabel || '×';
                row.append(code, quantity, remove); manualFields.appendChild(row);
            }
        }
        const addSKU = document.createElement('button'); addSKU.type = 'button'; addSKU.className = 'btn btn-sm'; addSKU.setAttribute('data-oia-sku-add',''); addSKU.textContent = form.dataset.oiaAddSku || 'SKU +';
        manualFields.append(addSKU); stack.append(manualFields);
        prodCell.appendChild(stack);

        const priceCell = document.createElement('td');
        priceCell.setAttribute('data-label', form.getAttribute('data-oia-col-price') || '');
        const priceInput = document.createElement('input');
        priceInput.type = 'text';
        priceInput.className = 'form-input';
        priceInput.inputMode = 'decimal';
        priceInput.autocomplete = 'off';
        priceInput.required = true;
        priceInput.value = detail.priceText || '0.00';
        priceInput.setAttribute('data-oia-price', '');
        priceInput.setAttribute('aria-label', form.getAttribute('data-oia-col-price') || 'Price');
        priceCell.appendChild(priceInput);

        const qtyCell = document.createElement('td');
        qtyCell.setAttribute('data-label', form.getAttribute('data-oia-col-qty') || '');
        const qtyInput = document.createElement('input');
        qtyInput.type = 'number';
        qtyInput.className = 'form-input stock-qty';
        qtyInput.min = detail.purchaseOptions?.dataset.purchaseMinimum || '1';
        qtyInput.step = '1';
        qtyInput.required = true;
        qtyInput.value = qtyInput.min;
        qtyInput.setAttribute('data-oia-qty', '');
        qtyInput.setAttribute('aria-label', form.getAttribute('data-oia-col-qty') || 'Quantity');
        qtyCell.appendChild(qtyInput);

        const shippedCell = document.createElement('td');
        shippedCell.setAttribute('data-label', form.getAttribute('data-oia-col-shipped') || '');
        shippedCell.textContent = '0';

        const actCell = document.createElement('td');
        actCell.className = 'col-actions';
        actCell.setAttribute('data-label', form.getAttribute('data-oia-col-act') || '');
        const delBtn = document.createElement('button');
        delBtn.type = 'button';
        delBtn.className = 'btn btn-sm btn-ghost';
        delBtn.setAttribute('data-oia-remove', '');
        delBtn.textContent = form.getAttribute('data-oia-remove-label') || '×';
        actCell.appendChild(delBtn);

        tr.appendChild(prodCell);
        tr.appendChild(priceCell);
        tr.appendChild(qtyCell);
        tr.appendChild(shippedCell);
        tr.appendChild(actCell);
        return tr;
    }

    if (typeof ui.registerControl !== 'function') { return; }

    ui.registerControl<HTMLFormElement>('[data-write-builder="order-items-adjust"]', 'OrderItemsAdjust', (form, signal) => {
        const tbody = form.querySelector<HTMLElement>('[data-oia-table] tbody, [data-oia-tbody]');
        if (!tbody) { return; }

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
