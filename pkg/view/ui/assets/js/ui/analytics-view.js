// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
(function(global) {
  "use strict";
  var ui = global.WBUI = global.WBUI || {};
  if (ui.analyticsView) {
    return;
  }
  var INPUT_SEL = "[data-view-input]";
  function viewOf(tab) {
    if (!tab || !tab.getAttribute) {
      return "";
    }
    var m = /-panel-(.+)$/.exec(tab.getAttribute("aria-controls") || "");
    if (m) {
      return m[1];
    }
    m = /-tab-(.+)$/.exec(tab.getAttribute("id") || "");
    return m ? m[1] : "";
  }
  function sync(doc, view) {
    if (!doc || !view) {
      return 0;
    }
    var inputs = doc.querySelectorAll(INPUT_SEL);
    for (var i = 0; i < inputs.length; i++) {
      inputs[i].value = view;
    }
    return inputs.length;
  }
  function syncFromEvent(doc, tab) {
    if (!doc || !tab) {
      return 0;
    }
    return sync(doc, viewOf(tab));
  }
  function selectedTab(doc) {
    var tabs = doc.querySelectorAll('[data-tabs] [role="tab"]');
    for (var i = 0; i < tabs.length; i++) {
      if (tabs[i].getAttribute("aria-selected") === "true") {
        return tabs[i];
      }
    }
    return null;
  }
  function bind(doc) {
    if (!doc || !doc.addEventListener) {
      return false;
    }
    doc.addEventListener("wbui:tabs-change", function(e) {
      var tab = e && e.detail && e.detail.tab;
      if (tab) {
        sync(doc, viewOf(tab));
      }
    });
    return true;
  }
  ui.analyticsView = { viewOf, sync, syncFromEvent, selectedTab, bind };
  if (global.document && global.document.querySelectorAll) {
    bind(global.document);
    var first = selectedTab(global.document);
    if (first) {
      sync(global.document, viewOf(first));
    }
  }
})(typeof window !== "undefined" ? window : globalThis);
