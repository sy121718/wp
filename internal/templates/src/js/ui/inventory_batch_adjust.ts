/* ui/inventory_batch_adjust.ts — 仓库 SKU 批量库存变动交互：
 *   1. 批量调整抽屉 [data-batch-adjust-form]：按方向联动原因选项、更新数量约束、支持统一填充数量
 *   2. 注册 writeBase payload builder: 'inventory-batch-adjust'，将表单组装为 JSON 提交给 Action 端点
 */
(function (global: WBUITemplatesHost) {
    'use strict';

    interface BatchAdjustItemPayload {
        stockId: string;
        quantity: number;
    }

    interface BatchAdjustPayload {
        projectId: string;
        direction: string;
        reasonCode: string;
        sourceRef: string;
        remark: string;
        attachmentIds: number[];
        items: BatchAdjustItemPayload[];
    }

    const ui = global.WBUI as WBUIRuntime | undefined;
    if (!ui) return;

    if (ui.writeBase && typeof ui.writeBase.registerPayloadBuilder === 'function') {
        ui.writeBase.registerPayloadBuilder('inventory-batch-adjust', function (form: HTMLFormElement): BatchAdjustPayload {
            const fields = new FormData(form);
            const attachmentIds: number[] = [];
            const seenAtt = new Set<number>();
            form.querySelectorAll<HTMLInputElement>('input[name="attachmentIds"]').forEach(el => {
                const id = parseInt(el.value, 10);
                if (Number.isSafeInteger(id) && id > 0 && !seenAtt.has(id)) {
                    seenAtt.add(id);
                    attachmentIds.push(id);
                }
            });

            const items: BatchAdjustItemPayload[] = [];
            form.querySelectorAll<HTMLElement>('tr[data-batch-adjust-row]').forEach(tr => {
                const stockId = (tr.getAttribute('data-stock-id') || tr.querySelector<HTMLInputElement>('input[name="stockId"]')?.value || '').trim();
                const qtyRaw = tr.querySelector<HTMLInputElement>('[data-batch-adjust-qty]')?.value ?? '';
                const quantity = parseInt(qtyRaw, 10);
                if (!stockId) return;
                items.push({
                    stockId,
                    quantity: Number.isFinite(quantity) ? quantity : 0,
                });
            });

            return {
                projectId: String(fields.get('projectId') || ''),
                direction: String(fields.get('direction') || ''),
                reasonCode: String(fields.get('reasonCode') || ''),
                sourceRef: String(fields.get('sourceRef') || ''),
                remark: String(fields.get('remark') || ''),
                attachmentIds,
                items,
            };
        });
    }

    if (typeof ui.registerControl !== 'function') return;

    // 批量库存变动抽屉：方向与变动原因联动 + 统一填充数量。
    ui.registerControl<HTMLFormElement>('[data-batch-adjust-form]', 'BatchAdjustForm', (form, signal) => {
        const dirSel = form.querySelector<HTMLSelectElement>('[data-batch-adjust-direction]');
        const reasonSel = form.querySelector<HTMLSelectElement>('[data-batch-adjust-reason]');
        const fillInput = form.querySelector<HTMLInputElement>('[data-batch-adjust-fill-input]');
        const fillBtn = form.querySelector<HTMLButtonElement>('[data-batch-adjust-fill-btn]');

        const syncDirection = () => {
            const dir = dirSel ? dirSel.value : '';
            if (reasonSel) {
                let currentValid = reasonSel.value === '';
                Array.from(reasonSel.options).forEach(opt => {
                    const optDir = opt.getAttribute('data-direction') || '';
                    if (!optDir) return;
                    const visible = !dir || optDir === dir;
                    opt.hidden = !visible;
                    opt.disabled = !visible;
                    if (visible && opt.value === reasonSel.value) currentValid = true;
                });
                if (!currentValid) reasonSel.value = '';
                ui.select?.sync(reasonSel);
            }

            const minVal = dir === 'adjust' ? '0' : '1';
            if (fillInput) fillInput.min = minVal;
            form.querySelectorAll<HTMLTableRowElement>('tr[data-batch-adjust-row]').forEach(tr => {
                const qty = tr.querySelector<HTMLInputElement>('[data-batch-adjust-qty]');
                if (!qty) return;
                qty.min = minVal;
                if (dir === 'out') {
                    const avail = tr.getAttribute('data-available');
                    if (avail !== null && avail !== '') qty.max = avail;
                } else {
                    qty.removeAttribute('max');
                }
            });
        };

        dirSel?.addEventListener('change', syncDirection, { signal });

        fillBtn?.addEventListener('click', () => {
            if (!fillInput) return;
            const raw = fillInput.value.trim();
            if (raw === '') return;
            const n = parseInt(raw, 10);
            if (!Number.isFinite(n) || n < 0) return;
            form.querySelectorAll<HTMLInputElement>('[data-batch-adjust-qty]').forEach(input => {
                input.value = String(n);
            });
        }, { signal });

        syncDirection();
    });
})(window as WBUITemplatesHost);
