// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
(function(global) {
  "use strict";
  var ui = global.WBUI;
  if (!ui || !ui.writeBase) {
    return;
  }
  function docOf() {
    var wb = global.__wb;
    if (!wb || !wb.doc) {
      return { settings: {}, root: [] };
    }
    return wb.doc;
  }
  function metaOf() {
    var wb = global.__wb;
    if (wb && wb.meta) {
      return wb.meta;
    }
    var doc = global.document;
    var el = doc && doc.getElementById ? doc.getElementById("wb-meta") : null;
    if (!el || !el.textContent) {
      return {};
    }
    try {
      return JSON.parse(el.textContent) || {};
    } catch (e) {
      return {};
    }
  }
  ui.writeBase.registerPayloadBuilder("workbench-settings", function(form) {
    var pwd = form ? new FormData(form).get("wb-access-password") : "";
    return { document: docOf(), accessPassword: pwd || "" };
  });
  ui.writeBase.registerPayloadBuilder("workbench-seo", function() {
    return { document: docOf(), url: metaOf().draftPath || "" };
  });
  ui.writeBase.registerPayloadBuilder("workbench-diagnostics", function() {
    return { document: docOf() };
  });
  ui.writeBase.registerPayloadBuilder("workbench-global", function() {
    var meta = metaOf();
    return { themeId: meta.themeId || "", settings: meta.themeSettings || {} };
  });
})(window);
