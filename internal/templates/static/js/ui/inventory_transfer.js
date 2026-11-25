// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
(function(global) {
  "use strict";
  var ui = global.WBUI;
  if (!ui || !ui.writeBase || typeof ui.writeBase.registerPayloadBuilder !== "function") {
    return;
  }
  ui.writeBase.registerPayloadBuilder("inventory-transfer", function(form) {
    var fields = new FormData(form);
    var lines = [];
    form.querySelectorAll(".transfer-line").forEach(function(row) {
      var stock = row.querySelector("[data-line-stock]");
      var qty = row.querySelector("[data-line-qty]");
      var stockId = stock ? String(stock.value || "").trim() : "";
      if (!stockId) {
        return;
      }
      var quantity = parseInt(qty ? qty.value : "", 10);
      lines.push({ stockId, quantity: Number.isFinite(quantity) ? quantity : 0 });
    });
    return {
      projectId: String(fields.get("projectId") || ""),
      fromWarehouseId: String(fields.get("fromWarehouseId") || ""),
      toWarehouseId: String(fields.get("toWarehouseId") || ""),
      remark: String(fields.get("remark") || ""),
      lines
    };
  });
})(window);
