/* 折扣规则抽屉编辑器：动态增删条件/动作行，按选中类型同步提示与 BOGO/免运费控件显隐。 */
(function (ui: WBUIRuntime) {
    function syncDiscountRow(row: Element) {
        var select = row.querySelector<HTMLSelectElement>('[data-dr-kind]');
        if (!select) return;
        var opt = select.selectedOptions && select.selectedOptions[0];
        var ph = opt ? opt.getAttribute('data-ph') || '' : '';
        var valInput = row.querySelector<HTMLInputElement>('[data-dr-val]');
        var bogoBox = row.querySelector<HTMLElement>('[data-dr-bogo]');
        var kind = select.value;
        if (valInput) {
            if (ph) valInput.placeholder = ph;
            valInput.hidden = kind === 'free_shipping' || kind === 'bogo';
            if (kind === 'free_shipping' || kind === 'bogo') valInput.value = '';
        }
        if (bogoBox) {
            bogoBox.hidden = kind !== 'bogo';
        }
    }


    ui.register(scope => ui.eachInScope(scope, '[data-dr-editor]', editor => {
        ui.mount(editor, 'DiscountRows', signal => {
            editor.querySelectorAll('[data-dr-list] [data-dr-row]').forEach(syncDiscountRow);
            editor.addEventListener('change', function (e) {
                var target = e.target as Element | null;
                if (!target || typeof target.matches !== 'function' || !target.matches('[data-dr-kind]')) return;
                var row = target.closest('[data-dr-row]');
                if (row) syncDiscountRow(row);
            }, { signal });

            editor.addEventListener('click', function (e) {
                var target = e.target as Element | null;
                if (!target || typeof target.closest !== 'function') return;
                var addBtn = target.closest<HTMLElement>('[data-dr-add]');
                if (addBtn) {
                    var kind = addBtn.getAttribute('data-dr-add') || '';
                    if (!kind) return;
                    var list = editor.querySelector('[data-dr-list="' + kind + '"]');
                    var tplRow = editor.querySelector('[data-dr-tpl="' + kind + '"] > [data-dr-row]');
                    if (!list || !tplRow) return;
                    var clone = tplRow.cloneNode(true) as Element;
                    Array.prototype.forEach.call(clone.querySelectorAll('[disabled]'), function (el: Element) {
                        el.removeAttribute('disabled');
                    });
                    clone.querySelectorAll('select[data-wb-native]').forEach(el => el.removeAttribute('data-wb-native'));
                    list.appendChild(clone);
                    syncDiscountRow(clone);
                    ui.scan(clone);
                    return;
                }
                var rmBtn = target.closest<HTMLElement>('[data-dr-remove]');
                if (rmBtn) {
                    var row = rmBtn.closest('[data-dr-row]');
                    if (row) { ui.dispose(row); row.remove(); }
                }
            }, { signal });
        });
    }));
})(window.WBUI as WBUIRuntime);
