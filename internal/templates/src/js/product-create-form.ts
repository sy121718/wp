/* 商品新建控件：候选筛选与可选输入接入统一扫描，不复制 SKU 命名或库存业务规则。 */
(function () {
    'use strict';
    var WBUI = window.WBUI;

    function enhance(form: HTMLFormElement): void {
        var input = form.querySelector<HTMLInputElement>('[data-sku-input]');
        if (!input || input.dataset.skuEnhanced === '1') return;
        input.dataset.skuEnhanced = '1';
        form.dataset.skuEnhanced = '1';

        var warehouses = Array.from(form.querySelectorAll<HTMLInputElement>('[data-warehouse-check]'));
        var candidates = form.querySelector<HTMLSelectElement>('[data-sku-candidates]');
        var track = form.querySelector<HTMLInputElement>('[data-track-quantity]');
        var quantity = form.querySelector<HTMLInputElement>('[data-quantity-input]');
        var priceSwitch = form.querySelector<HTMLInputElement>('[data-default-price-switch]');
        var price = form.querySelector<HTMLInputElement>('[data-default-price-input]');

        function syncCandidates() {
            if (!candidates) return;
            var selected = warehouses.filter(function (box) { return box.checked; }).map(function (box) { return box.value; });
            Array.from(candidates.querySelectorAll<HTMLOptionElement>('option')).forEach(function (option) {
                // 未选择仓库时保留所有候选，默认仓、复用与编码最终均由 Service 判定。
                option.disabled = selected.length > 0 && selected.indexOf(option.dataset.warehouse as string) < 0;
            });
        }

        function syncQuantity() {
            if (!quantity) return;
            quantity.disabled = !(track && track.checked);
            if (quantity.disabled) quantity.value = '';
        }

        function syncPrice() {
            if (!price) return;
            price.disabled = !(priceSwitch && priceSwitch.checked);
            price.required = !price.disabled;
        }

        warehouses.forEach(function (box) { box.addEventListener('change', syncCandidates); });
        if (track) track.addEventListener('change', syncQuantity);
        if (priceSwitch) priceSwitch.addEventListener('change', syncPrice);
        syncCandidates();
        syncQuantity();
        syncPrice();
    }

    function scan(scope: ParentNode) {
        // 扫描根可能是 Document；只有元素才有 matches。
        var maybeForm = scope as ParentNode & { matches?: (selector: string) => boolean };
        if (maybeForm.matches && maybeForm.matches('form[data-product-create-form]')) enhance(scope as HTMLFormElement);
        scope.querySelectorAll('form[data-product-create-form]').forEach(function (form) { enhance(form as HTMLFormElement); });
    }

    WBUI.register(scan);
    // 页面专用 defer 脚本可能晚于基座首扫；仍使用相同扫描入口，标记避免重复监听。
    WBUI.ready(function () { scan(document); });
})();
