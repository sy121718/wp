// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
function recordOf(value) {
  return typeof value === "object" && value !== null ? value : null;
}
(function(global) {
  "use strict";
  var ui = global.WBUI;
  if (!ui || !ui.writeBase) {
    return;
  }
  var candidate = Reflect.get(ui.writeBase, "registerPayloadBuilder");
  if (typeof candidate !== "function") {
    return;
  }
  var register = candidate;
  function registerPayloadBuilder(name, build) {
    Reflect.apply(register, ui.writeBase, [name, build]);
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
      var live = wb.meta;
      return live;
    }
    var doc = global.document;
    var el = doc && doc.getElementById ? doc.getElementById("wb-meta") : null;
    if (!el || !el.textContent) {
      return {};
    }
    var parsed;
    try {
      parsed = JSON.parse(el.textContent);
    } catch (e) {
      return {};
    }
    var view = recordOf(parsed);
    if (!view) {
      return {};
    }
    var draftPath = view["draftPath"];
    var themeId = view["themeId"];
    var themeSettings = recordOf(view["themeSettings"]);
    return {
      draftPath: typeof draftPath === "string" ? draftPath : void 0,
      themeId: typeof themeId === "string" ? themeId : void 0,
      themeSettings: themeSettings || void 0
    };
  }
  registerPayloadBuilder("workbench-settings", function(form) {
    var pwd = form instanceof HTMLFormElement ? new FormData(form).get("wb-access-password") : "";
    return { document: docOf(), accessPassword: typeof pwd === "string" ? pwd : "" };
  });
  registerPayloadBuilder("workbench-seo", function() {
    return { document: docOf(), url: metaOf().draftPath || "" };
  });
  registerPayloadBuilder("workbench-diagnostics", function() {
    return { document: docOf() };
  });
  registerPayloadBuilder("workbench-global", function() {
    var meta = metaOf();
    return { themeId: meta.themeId || "", settings: meta.themeSettings || {} };
  });
})(window);
