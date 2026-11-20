// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
(function(global) {
  "use strict";
  function release(root) {
    var nodes = (root || document).querySelectorAll("[data-requires-js]");
    for (var i = 0; i < nodes.length; i++) {
      var el = nodes[i];
      var mode = el.getAttribute("data-requires-js");
      if (mode === "0") {
        continue;
      }
      el.removeAttribute("data-requires-js");
      el.removeAttribute("hidden");
      if (mode !== "keep-disabled") {
        el.removeAttribute("disabled");
      }
    }
  }
  function start() {
    release(document);
    var MO = global.MutationObserver || global.WebKitMutationObserver;
    if (!MO) {
      return;
    }
    var mo = new MO(function(mutations) {
      for (var i = 0; i < mutations.length; i++) {
        var added = mutations[i].addedNodes;
        for (var j = 0; j < added.length; j++) {
          var node = added[j];
          if (node.nodeType !== 1) {
            continue;
          }
          if (node.hasAttribute && node.hasAttribute("data-requires-js")) {
            release(node.parentNode || document);
            continue;
          }
          if (node.querySelector && node.querySelector("[data-requires-js]")) {
            release(node);
          }
        }
      }
    });
    mo.observe(document.documentElement, { childList: true, subtree: true });
  }
  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", start);
  } else {
    start();
  }
})(window);
