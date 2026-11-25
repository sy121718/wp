// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
(function(global) {
  "use strict";
  var ui = global.WBUI;
  if (!ui || !ui.writeBase || typeof ui.writeBase.registerPayloadBuilder !== "function") {
    return;
  }
  ui.writeBase.registerPayloadBuilder("navigation-translations", function(form) {
    var fields = new FormData(form);
    var rows = [];
    form.querySelectorAll(".nav-tr-row").forEach(function(row) {
      var item = { context: "", hash: "", target: "" };
      row.querySelectorAll("input[name]").forEach(function(node) {
        var name = node.getAttribute("name");
        if (name === "context" || name === "hash" || name === "target") {
          item[name] = node.value;
        }
      });
      rows.push(item);
    });
    return {
      action: "translations",
      lang: String(fields.get("lang") || ""),
      project: String(fields.get("project") || ""),
      rows
    };
  });
})(window);
