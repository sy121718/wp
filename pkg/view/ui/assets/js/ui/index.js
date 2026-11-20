// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
(function(global) {
  "use strict";
  var WBUI = global.WBUI || (global.WBUI = {});
  global.WBUI = WBUI;
  WBUI.controls = WBUI.controls || [];
  function scan(el) {
    if (WBUI.scan) {
      WBUI.scan(el || document);
    }
  }
  global.WBUI.ready(function() {
    scan(document);
  });
  var queue = [], removed = [];
  var scheduled = false;
  function flush() {
    scheduled = false;
    var detached = removed;
    removed = [];
    detached.forEach(function(el) {
      if (!el.isConnected) WBUI.dispose(el);
    });
    var batch = queue;
    queue = [];
    var roots = [];
    batch.forEach(function(el) {
      if (!el.isConnected) {
        return;
      }
      for (var i = 0; i < roots.length; i++) {
        if (roots[i].contains(el)) {
          return;
        }
      }
      roots.push(el);
    });
    roots.forEach(scan);
  }
  function observe() {
    var MO = global.MutationObserver || global.WebKitMutationObserver;
    if (!MO) {
      return;
    }
    var mo = new MO(function(mutations) {
      for (var i = 0; i < mutations.length; i++) {
        var added = mutations[i].addedNodes;
        for (var j = 0; j < added.length; j++) {
          var addedNode = added[j];
          if (addedNode.nodeType === 1) {
            queue.push(addedNode);
          }
        }
        var deleted = mutations[i].removedNodes;
        for (var k = 0; k < deleted.length; k++) {
          var removedNode = deleted[k];
          if (removedNode.nodeType === 1) {
            removed.push(removedNode);
          }
        }
      }
      if ((queue.length || removed.length) && !scheduled) {
        scheduled = true;
        Promise.resolve().then(flush);
      }
    });
    mo.observe(document.documentElement, { childList: true, subtree: true });
  }
  global.WBUI.ready(observe);
  document.addEventListener("htmx:after:swap", function(e) {
    var target = e.target;
    scan(target instanceof Element ? target : document);
  });
})(window);
