// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
(function() {
  "use strict";
  var WBUI = window.WBUI;
  function enhance(form) {
    var input = form.querySelector("[data-sku-input]");
    if (!input || input.dataset.skuEnhanced === "1") return;
    input.dataset.skuEnhanced = "1";
    form.dataset.skuEnhanced = "1";
    var warehouses = Array.from(form.querySelectorAll("[data-warehouse-check]"));
    var candidates = form.querySelector("[data-sku-candidates]");
    var track = form.querySelector("[data-track-quantity]");
    var quantity = form.querySelector("[data-quantity-input]");
    var priceSwitch = form.querySelector("[data-default-price-switch]");
    var price = form.querySelector("[data-default-price-input]");
    function syncCandidates() {
      if (!candidates) return;
      var selected = warehouses.filter(function(box) {
        return box.checked;
      }).map(function(box) {
        return box.value;
      });
      Array.from(candidates.querySelectorAll("option")).forEach(function(option) {
        option.disabled = selected.length > 0 && selected.indexOf(option.dataset.warehouse) < 0;
      });
    }
    function syncQuantity() {
      if (!quantity) return;
      quantity.disabled = !(track && track.checked);
      if (quantity.disabled) quantity.value = "";
    }
    function syncPrice() {
      if (!price) return;
      price.disabled = !(priceSwitch && priceSwitch.checked);
      price.required = !price.disabled;
    }
    warehouses.forEach(function(box) {
      box.addEventListener("change", syncCandidates);
    });
    if (track) track.addEventListener("change", syncQuantity);
    if (priceSwitch) priceSwitch.addEventListener("change", syncPrice);
    syncCandidates();
    syncQuantity();
    syncPrice();
  }
  function scan(scope) {
    var maybeForm = scope;
    if (maybeForm.matches && maybeForm.matches("form[data-product-create-form]")) enhance(scope);
    scope.querySelectorAll("form[data-product-create-form]").forEach(function(form) {
      enhance(form);
    });
  }
  WBUI.register(scan);
  WBUI.ready(function() {
    scan(document);
  });
})();
