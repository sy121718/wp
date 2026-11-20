// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
(function() {
  "use strict";
  var DEBOUNCE_MS = 200;
  var BASE_HEAD = '<!doctype html><html><head><meta charset="utf-8"><style>body{background:#fff;color:#1f2328;margin:0;padding:24px;font:16px/1.75 -apple-system,"Segoe UI",Roboto,"Helvetica Neue","PingFang SC","Microsoft YaHei",sans-serif;}h1,h2,h3,h4,h5{line-height:1.3;margin:1.2em 0 .5em;}p{margin:.6em 0;}ul,ol{margin:.6em 0;padding-left:1.6em;}img{max-width:100%;height:auto;}blockquote{margin:1em 0;padding:.4em 1em;border-left:4px solid #d0d7de;color:#57606a;}pre{background:#f6f8fa;padding:12px;border-radius:6px;overflow:auto;}code{font-family:ui-monospace,SFMono-Regular,Consolas,monospace;}table{border-collapse:collapse;width:100%;}td,th{border:1px solid #d0d7de;padding:6px 10px;}</style></head><body>';
  var BASE_TAIL = "</body></html>";
  function editorHTML(el) {
    if (el.editor && el.editor.getDocument) {
      try {
        return el.editor.getDocument().toString();
      } catch (e) {
      }
    }
    var input = document.getElementById(String(el.getAttribute("input")));
    return input ? input.value : "";
  }
  function render(frame, editors) {
    var html = "";
    for (var i = 0; i < editors.length; i++) {
      html += editorHTML(editors[i]);
    }
    frame.srcdoc = BASE_HEAD + html + BASE_TAIL;
  }
  function init() {
    const host = document.getElementById("article-live-preview");
    if (!host) return;
    const frame = host;
    var editors = Array.prototype.slice.call(document.querySelectorAll("trix-editor"));
    if (!editors.length) return;
    var timer = null;
    function schedule() {
      if (timer) return;
      timer = setTimeout(function() {
        timer = null;
        render(frame, editors);
      }, DEBOUNCE_MS);
    }
    editors.forEach(function(el) {
      el.addEventListener("trix-change", schedule);
    });
    render(frame, editors);
  }
  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", init);
  } else {
    init();
  }
})();
