// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
(function(global) {
  "use strict";
  var mode = global.document.querySelector('meta[name="site-preview-mode"]');
  var active = !!mode && mode.content === "readonly";
  var marker = global.document.querySelector('meta[name="site-preview-state"]');
  var states = ["default", "loading", "empty", "unauthenticated", "validation-error", "service-error", "submitting", "success", "out-of-stock", "variant-required", "forbidden", "not-found"];
  var state = active && marker && states.indexOf(marker.content) !== -1 ? marker.content : "default";
  global.WPSitePreview = Object.freeze({ active, state, states: Object.freeze(states) });
  if (active) global.document.addEventListener("htmx:config:request", function(event) {
    var detail = event.detail;
    var ctx = detail && detail.ctx;
    var path = ctx && ctx.request && ctx.request.action;
    if (typeof path !== "string") return;
    var url;
    try {
      url = new URL(path, global.location.href);
    } catch (_) {
      event.preventDefault();
      return;
    }
    if (url.pathname.indexOf("/api/site/") === 0 || url.pathname.indexOf("/_fragments/") === 0) event.preventDefault();
  });
})(window);
