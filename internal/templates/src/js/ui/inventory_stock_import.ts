/* 库存 Excel 导入提交表单 → 结构化请求对象（rows 数组）。

   逐行遍历表格 DOM，而不是用 getAll('stockId') 这类独立游标去配对：
   匹配行不输出 skuCode/createNew，未匹配行不输出 stockId，三个独立游标会错行
   （第 1 行未匹配 + 第 2 行已匹配时，第 2 行的 stockId 会错配到第 1 行；
   取消任意 createNew 也会让后续行整体错位）。行边界只认 <tr>。 */
(function (global: WBUITemplatesHost) {
    'use strict';
    type Row = import('./application-json.generated.d.ts').StockImportCommitRow;
    type Req = import('./application-json.generated.d.ts').StockImportCommitReq;
    var ui = global.WBUI as WBUIRuntime | undefined;
    if (!ui || !ui.writeBase || typeof ui.writeBase.registerPayloadBuilder !== 'function') { return; }

    ui.writeBase.registerPayloadBuilder('inventory-stock-import', function (form: HTMLFormElement) {
        var rows: Row[] = [];
        form.querySelectorAll<HTMLElement>('[data-import-row]').forEach(function (tr) {
            var pick = function (name: string): string {
                var el = tr.querySelector<HTMLInputElement>('[name="' + name + '"]');
                return el ? String(el.value || '').trim() : '';
            };
            var target = parseInt(pick('targetQuantity'), 10);
            var stockId = pick('stockId');
            var createEl = tr.querySelector<HTMLInputElement>('[name="createNew"]');
            rows.push({
                stockId: stockId,
                skuCode: stockId ? '' : pick('skuCode'),
                name: stockId ? '' : pick('name'),
                targetQuantity: Number.isFinite(target) ? target : 0,
                createNew: stockId ? false : !!(createEl && createEl.checked)
            });
        });
        var fields = new FormData(form);
        return {
            projectId: String(fields.get('projectId') || ''),
            warehouseId: String(fields.get('warehouseId') || ''),
            remark: String(fields.get('remark') || ''),
            rows: rows
        } satisfies Pick<Req, 'projectId' | 'warehouseId' | 'remark' | 'rows'>;
    });
})(window as WBUITemplatesHost);
