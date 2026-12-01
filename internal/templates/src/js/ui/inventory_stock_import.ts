/* 库存 Excel 导入提交表单 → 结构化请求对象（rows 数组）。
   表格每一行是三个同名控件（stockId / skuCode / name / targetQuantity / createNew），
   基座按同名多值收集后再按行对齐，输出明确的 rows[i].{...} 结构。

   为什么不用普通表单嵌套下标：Gin 不认任意嵌套下标（与调拨行同因），
   多值控件按出现顺序对齐才是这里唯一可靠的行边界。 */
(function (global: WBUITemplatesHost) {
    'use strict';
    type Row = import('./application-json.generated.js').StockImportCommitRow;
    type Req = import('./application-json.generated.js').StockImportCommitReq;
    var ui = global.WBUI as WBUIRuntime | undefined;
    if (!ui || !ui.writeBase || typeof ui.writeBase.registerPayloadBuilder !== 'function') { return; }

    ui.writeBase.registerPayloadBuilder('inventory-stock-import', function (form: HTMLFormElement) {
        var fields = new FormData(form);
        var raw = function (name: string): string[] {
            return fields.getAll(name).map(function (v) { return String(v || '').trim(); });
        };
        var stockIds = raw('stockId');
        var skuCodes = raw('skuCode');
        var names = raw('name');
        var targets = raw('targetQuantity');
        var creates = raw('createNew');
        // 行数以目标数量为准：每一行都有目标输入，未匹配行才有 skuCode/name/createNew。
        var rows: Row[] = [];
        var stockCursor = 0, newCursor = 0;
        targets.forEach(function (targetText, i) {
            var quantity = parseInt(targetText, 10);
            var stockId = stockIds[stockCursor] || '';
            var skuCode = '', name = '', createNew = false;
            if (!stockId) {
                skuCode = skuCodes[newCursor] || '';
                name = names[newCursor] || '';
                createNew = creates[newCursor] === '1';
                newCursor += 1;
            } else {
                stockCursor += 1;
            }
            void i;
            rows.push({
                stockId: stockId,
                skuCode: skuCode,
                name: name,
                targetQuantity: Number.isFinite(quantity) ? quantity : 0,
                createNew: createNew
            });
        });
        return {
            projectId: String(fields.get('projectId') || ''),
            warehouseId: String(fields.get('warehouseId') || ''),
            remark: String(fields.get('remark') || ''),
            rows: rows
        } satisfies Pick<Req, 'projectId' | 'warehouseId' | 'remark' | 'rows'>;
    });
})(window as WBUITemplatesHost);
