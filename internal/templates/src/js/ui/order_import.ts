/* ui/order_import.ts — Excel 批量导入订单预览确认表单：
 * 1. 注册 data-write-builder="order-import"，按订单卡片 [data-import-order] 与明细行 [data-import-item-row]
 *    组装结构化 JSON，彻底避免平行表单数组错行；
 * 2. 下拉切换商品变体时，若当前行单价未手动覆写，则自动带出所选变体原价；手动修改单价后不再覆盖。
 */
(function (global: WBUIGlobalHost) {
    'use strict';

    const ui = global.WBUI as WBUIRuntime | undefined;
    if (!ui) { return; }

    interface OrderImportCommitItemPayload {
        variantId: string;
        quantity: number;
        unitPrice: string;
    }

    interface OrderImportCommitOrderPayload {
        sheetName: string;
        customerName: string;
        customerEmail: string;
        customerPhone: string;
        shipCountry: string;
        shipProvince: string;
        shipCity: string;
        shipDistrict: string;
        shipAddress: string;
        shipZip: string;
        currency: string;
        shippingFee: string;
        remark: string;
        items: OrderImportCommitItemPayload[];
    }

    interface OrderImportCommitPayload {
        projectId: string;
        orderMode: string;
        orders: OrderImportCommitOrderPayload[];
    }

    function readControlValue(scope: ParentNode, name: string): string {
        const el = scope.querySelector<HTMLInputElement | HTMLSelectElement | HTMLTextAreaElement>('[name="' + name + '"]');
        return el ? String(el.value || '').trim() : '';
    }

    if (ui.writeBase && typeof ui.writeBase.registerPayloadBuilder === 'function') {
        ui.writeBase.registerPayloadBuilder('order-import', function (form: HTMLFormElement): OrderImportCommitPayload {
            const orders: OrderImportCommitOrderPayload[] = [];
            form.querySelectorAll<HTMLElement>('[data-import-order]').forEach((card) => {
                const items: OrderImportCommitItemPayload[] = [];
                card.querySelectorAll<HTMLElement>('[data-import-item-row]').forEach((row) => {
                    const qtyRaw = parseInt(readControlValue(row, 'quantity'), 10);
                    items.push({
                        variantId: readControlValue(row, 'variantId'),
                        quantity: Number.isFinite(qtyRaw) && qtyRaw > 0 ? qtyRaw : 1,
                        unitPrice: readControlValue(row, 'unitPrice')
                    });
                });
                orders.push({
                    sheetName: readControlValue(card, 'sheetName'),
                    customerName: readControlValue(card, 'customerName'),
                    customerEmail: readControlValue(card, 'customerEmail'),
                    customerPhone: readControlValue(card, 'customerPhone'),
                    shipCountry: readControlValue(card, 'shipCountry'),
                    shipProvince: readControlValue(card, 'shipProvince'),
                    shipCity: readControlValue(card, 'shipCity'),
                    shipDistrict: readControlValue(card, 'shipDistrict'),
                    shipAddress: readControlValue(card, 'shipAddress'),
                    shipZip: readControlValue(card, 'shipZip'),
                    currency: readControlValue(card, 'currency'),
                    shippingFee: readControlValue(card, 'shippingFee'),
                    remark: readControlValue(card, 'remark'),
                    items
                });
            });
            return {
                projectId: readControlValue(form, 'projectId'),
                orderMode: readControlValue(form, 'orderMode'),
                orders
            };
        });
    }

    if (typeof ui.registerControl === 'function') {
        ui.registerControl<HTMLFormElement>('[data-write-builder="order-import"]', 'OrderImportPreview', (form, signal) => {
            form.addEventListener('input', (event) => {
                const target = event.target;
                if (target instanceof HTMLInputElement && target.hasAttribute('data-import-price')) {
                    target.setAttribute('data-price-auto', target.value.trim() === '' ? '1' : '0');
                }
            }, { signal });

            form.addEventListener('change', (event) => {
                const target = event.target;
                if (!(target instanceof HTMLSelectElement) || !target.hasAttribute('data-import-variant')) { return; }
                const row = target.closest<HTMLElement>('[data-import-item-row]');
                if (!row) { return; }
                const priceInput = row.querySelector<HTMLInputElement>('[data-import-price]');
                if (!priceInput) { return; }
                const selectedOpt = target.options[target.selectedIndex];
                const defaultPrice = selectedOpt ? (selectedOpt.getAttribute('data-price') || '').trim() : '';
                const isAuto = priceInput.getAttribute('data-price-auto') === '1' || priceInput.value.trim() === '';
                if (isAuto && defaultPrice !== '') {
                    priceInput.value = defaultPrice;
                    priceInput.setAttribute('data-price-auto', '1');
                }
            }, { signal });
        });
    }
})(window as WBUIGlobalHost);
