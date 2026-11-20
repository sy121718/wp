// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
(function() {
  "use strict";
  var SRE = window.SkyRichEditor = window.SkyRichEditor || {};
  if (SRE.image) {
    return;
  }
  SRE.image = {
    // insert(editor)：打开媒体选择器，选中的图插到光标处。
    // editor 是 Trix 的 editor 实例（toolbar.js 传的是 editorEl.editor）。
    insert: function(editor) {
      if (!editor) {
        return;
      }
      var WBUI = window.WBUI;
      if (!WBUI || typeof WBUI.openMediaPicker !== "function") {
        return;
      }
      WBUI.openMediaPicker(function(url) {
        if (!url) {
          return;
        }
        editor.insertHTML('<img src="' + url + '" alt="">');
      });
    }
  };
  document.addEventListener("trix-attachment-add", function(event) {
    var att = event.attachment;
    if (!att || att.file) {
      return;
    }
    var url = att.getAttribute && att.getAttribute("url");
    if (!url) {
      att.remove();
    }
  });
})();
