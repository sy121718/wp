// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
(function(global) {
  "use strict";
  if (!global.htmx || typeof global.htmx.process !== "function") return;
  var htmx = global.htmx;
  if ("config" in htmx) htmx.config.history = false;
  var pending = [];
  var scheduled = false;
  function flush() {
    scheduled = false;
    var batch = pending;
    pending = [];
    batch.forEach(function(el) {
      if (el && el.isConnected !== false) htmx.process(el);
    });
  }
  document.addEventListener("htmx:after:swap", function(ev) {
    var detail = ev.detail;
    var el = detail?.ctx?.target;
    if (el?.isConnected) document.dispatchEvent(new CustomEvent("wb:content-ready", { detail: { el } }));
  });
  document.addEventListener("wb:rescan", function(ev) {
    var detail = ev.detail;
    var el = detail && detail.el;
    if (!el) return;
    pending.push(el);
    if (!scheduled) {
      scheduled = true;
      Promise.resolve().then(flush);
    }
  });
  document.addEventListener("wbui:drawer-discard", function(ev) {
    var detail = ev.detail;
    var opener = detail && detail.opener;
    if (!opener || !opener.isConnected) return;
    opener.dispatchEvent(new CustomEvent("htmx:abort", { bubbles: false }));
  });
})(window);
