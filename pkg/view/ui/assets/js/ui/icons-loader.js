// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
(function(global) {
  "use strict";
  var WBUI = global.WBUI || (global.WBUI = {});
  global.WBUI = WBUI;
  var state = 0;
  var pending = null;
  function iconsReady() {
    var icons = global.WPIcons;
    return !!(icons && typeof icons.picker === "function");
  }
  function ensureIcons() {
    if (iconsReady()) {
      state = 2;
      return Promise.resolve(global.WPIcons);
    }
    if (pending) {
      return pending;
    }
    state = 1;
    pending = new Promise(function(resolve, reject) {
      var script = document.createElement("script");
      script.src = "/static/js/icons.js";
      script.async = true;
      script.onload = function() {
        if (!iconsReady()) {
          state = 3;
          pending = null;
          reject(new Error("图标库加载完成但缺少 WPIcons.picker"));
          return;
        }
        state = 2;
        resolve(global.WPIcons);
        try {
          document.dispatchEvent(new CustomEvent("wb:icons-ready"));
        } catch (e) {
        }
      };
      script.onerror = function() {
        state = 3;
        pending = null;
        reject(new Error("图标库加载失败"));
      };
      document.head.appendChild(script);
    });
    return pending;
  }
  WBUI.ensureIcons = ensureIcons;
  WBUI.iconsReady = iconsReady;
  Object.defineProperty(WBUI, "iconsState", {
    get: function() {
      return state;
    }
  });
})(window);
