// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
(function(global) {
  "use strict";
  var WBUI = global.WBUI || (global.WBUI = {});
  var DEFAULT_VIEWPORT = 1440;
  var DEFAULT_HEIGHT = 900;
  function scaleOf(root) {
    var viewport = parseFloat(root.getAttribute("data-preview-viewport") || "") || DEFAULT_VIEWPORT;
    var avail = root.clientWidth;
    if (!avail || viewport <= 0) {
      return 1;
    }
    return Math.min(1, avail / viewport);
  }
  function apply(root) {
    var scale = scaleOf(root);
    root.style.setProperty("--preview-scale", String(scale));
    var viewport = parseFloat(root.getAttribute("data-preview-viewport") || "") || DEFAULT_VIEWPORT;
    var height = parseFloat(root.getAttribute("data-preview-height") || "") || DEFAULT_HEIGHT;
    root.style.setProperty("--preview-aspect", viewport + " / " + height);
  }
  WBUI.register(function(scope) {
    WBUI.$$("[data-preview-thumb]", scope).forEach(function(root) {
      if (!WBUI.markOnce(root, "PreviewThumb")) {
        apply(root);
        return;
      }
      apply(root);
      if (typeof ResizeObserver === "function") {
        var ro = new ResizeObserver(function() {
          apply(root);
        });
        ro.observe(root);
      }
    });
  });
})(window);
