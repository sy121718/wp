// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
(function() {
  "use strict";
  var SRE = window.SkyRichEditor = window.SkyRichEditor || {};
  if (SRE.attachment) {
    return;
  }
  function escapeAttr(v) {
    return String(v == null ? "" : v).replace(/&/g, "&amp;").replace(/"/g, "&quot;").replace(/</g, "&lt;");
  }
  function escapeText(v) {
    return String(v == null ? "" : v).replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;");
  }
  SRE.attachment = {
    insert: function(editor) {
      if (!editor) {
        return;
      }
      var WBUI = window.WBUI;
      if (!WBUI || typeof WBUI.openMediaPicker !== "function") {
        return;
      }
      WBUI.openMediaPicker(function(url, item) {
        if (!url) {
          return;
        }
        var label = item && item.file_name ? item.file_name : url;
        editor.insertHTML('<a href="' + escapeAttr(url) + '">' + escapeText(label) + "</a>&nbsp;");
      }, { fileType: "all" });
    }
  };
})();
