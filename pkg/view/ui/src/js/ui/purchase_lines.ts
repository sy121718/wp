/* ui/purchase_lines.js — 新建采购单的动态行：克隆模板行、删除行、保底保留一行。
 *
 * 只为交互存在：选项全部由 Jet 渲染进 <template data-po-line-template>，
 * 这里不拼 option、不做金额计算（金额与校验都在后端）。
 */
(function (global: WBUIGlobalHost) {
    'use strict';

    var WBUI = global.WBUI as WBUIRuntime | undefined;
    if (!WBUI) { return; }

    function lineEls(root: HTMLElement): HTMLElement[] {
        return Array.prototype.slice.call(WBUI!.$$('[data-po-line]', root)) as HTMLElement[];
    }

    function addLine(root: HTMLElement): void {
        var tpl = document.querySelector<HTMLTemplateElement>('[data-po-line-template]');
        if (!tpl || !tpl.content) { return; }
        root.appendChild(tpl.content.cloneNode(true) as DocumentFragment);
        WBUI!.scan(root);
    }

    function resetLine(row: HTMLElement): void {
        var inputs = row.querySelectorAll<HTMLInputElement>('input');
        for (var i = 0; i < inputs.length; i++) { inputs[i].value = ''; }
        var select = row.querySelector<HTMLSelectElement>('select');
        if (select) { select.selectedIndex = 0; }
    }

    WBUI.register(function (scope) {
        WBUI!.$$('[data-purchase-lines]', scope).forEach(function (node) {
            var root = node as HTMLElement;
            if (!WBUI!.markOnce(root, 'PurchaseLines')) { return; }
            // 新增按钮在行容器之外（在下面的 form-inline 里），所以监听整个表单。
            var host = (root.closest('form') || root) as HTMLElement;
            host.addEventListener('click', function (e) {
                var target = e.target as HTMLElement | null;
                if (!target) { return; }
                if (target.closest('[data-po-line-add]')) {
                    e.preventDefault();
                    addLine(root);
                    return;
                }
                var rm = target.closest('[data-po-line-remove]');
                if (!rm) { return; }
                e.preventDefault();
                var row = rm.closest('[data-po-line]') as HTMLElement | null;
                if (!row) { return; }
                // 至少留一行：全删光后提交只会换来一条「明细为空」的参数错误。
                if (lineEls(root).length <= 1) {
                    resetLine(row);
                    return;
                }
                row.remove();
            });
        });
    });
})(window as WBUIGlobalHost);
