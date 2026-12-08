/* 调拨建单表单 → 结构化请求对象；发送、CSRF 与失败区交给 write-base 基座。
   明细行由 ui/transfer_lines.js 渲染成 lines[i].stockId / lines[i].quantity 的扁平键，
   这里把它们收成明确的 lines 数组后按 JSON 提交。 */
(function (global: WBUITemplatesHost) {
    'use strict';
    type TransferLine = import('./application-json.generated.d.ts').TransferLineReq;
    type TransferReq = import('./application-json.generated.d.ts').CreateTransferReq;
    var ui = global.WBUI as WBUIRuntime | undefined;
    if (!ui || !ui.writeBase || typeof ui.writeBase.registerPayloadBuilder !== 'function') { return; }

    ui.writeBase.registerPayloadBuilder('inventory-transfer', function (form: HTMLFormElement) {
        var fields = new FormData(form);
        var lines: TransferLine[] = [];
        form.querySelectorAll<HTMLElement>('.transfer-line').forEach(function (row) {
            var stock = row.querySelector<HTMLInputElement>('[data-line-stock]');
            var qty = row.querySelector<HTMLInputElement>('[data-line-qty]');
            var stockId = stock ? String(stock.value || '').trim() : '';
            if (!stockId) { return; }
            var quantity = parseInt(qty ? qty.value : '', 10);
            lines.push({stockId: stockId, quantity: Number.isFinite(quantity) ? quantity : 0});
        });
        return {
            projectId: String(fields.get('projectId') || ''),
            fromWarehouseId: String(fields.get('fromWarehouseId') || ''),
            // 留空 = 签收时再定目标仓：服务端 DTO 的 toWarehouseId 不再是必填。
            toWarehouseId: String(fields.get('toWarehouseId') || ''),
            remark: String(fields.get('remark') || ''),
            lines: lines
        } satisfies Pick<TransferReq, 'projectId' | 'fromWarehouseId' | 'toWarehouseId' | 'remark' | 'lines'>;
    });
})(window as WBUITemplatesHost);
