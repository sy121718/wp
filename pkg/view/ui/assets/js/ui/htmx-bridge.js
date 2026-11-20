// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
(function() {
  "use strict";
  if (!window.htmx || typeof window.htmx.process !== "function") return;
  if (window.htmx.config) window.htmx.config.history = false;
  var pending = [];
  var scheduled = false;
  function flush() {
    scheduled = false;
    var batch = pending;
    pending = [];
    batch.forEach(function(el) {
      if (el && el.isConnected !== false) window.htmx.process(el);
    });
  }
  document.addEventListener("htmx:after:swap", function(ev) {
    var el = ev.detail?.ctx?.target;
    if (el?.isConnected) document.dispatchEvent(new CustomEvent("wb:content-ready", { detail: { el } }));
  });
  document.addEventListener("wb:rescan", function(ev) {
    var el = ev && ev.detail && ev.detail.el;
    if (!el) return;
    pending.push(el);
    if (!scheduled) {
      scheduled = true;
      Promise.resolve().then(flush);
    }
  });
  document.addEventListener("wbui:drawer-discard", function(ev) {
    var opener = ev && ev.detail && ev.detail.opener;
    if (!opener || !opener.isConnected) return;
    opener.dispatchEvent(new CustomEvent("htmx:abort", { bubbles: false }));
  });
})();
