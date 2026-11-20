// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
(function(global) {
  "use strict";
  var WBUI = global.WBUI || (global.WBUI = {});
  WBUI.ready = function(fn) {
    if (document.readyState === "loading") {
      document.addEventListener("DOMContentLoaded", fn);
    } else {
      fn();
    }
  };
  WBUI.each = function(list, fn) {
    Array.prototype.forEach.call(list || [], fn);
  };
  WBUI.$$ = function(sel, scope) {
    return (scope || document).querySelectorAll(sel);
  };
  WBUI.markOnce = function(el, flag) {
    if (!el || el.dataset["wbui" + flag] === "1") {
      return false;
    }
    el.dataset["wbui" + flag] = "1";
    return true;
  };
  var disposers = [];
  WBUI.controls = WBUI.controls || [];
  WBUI.register = function(init, dispose) {
    WBUI.controls.push(init);
    if (dispose) disposers.push(dispose);
  };
  WBUI.dispose = function(scope) {
    var errors = [];
    disposers.forEach(function(dispose) {
      try {
        dispose(scope);
      } catch (e) {
        errors.push(e);
        console.error("[WBUI] 控件销毁失败", e);
        document.dispatchEvent(new CustomEvent("wbui:error", { detail: { error: e, scope } }));
      }
    });
    return errors;
  };
  WBUI.transitionTime = function(el) {
    var style = global.getComputedStyle(el);
    function times(value) {
      return value.split(",").map(function(part) {
        part = part.trim();
        return (parseFloat(part) || 0) * (part.endsWith("ms") ? 1 : 1e3);
      });
    }
    var durations = times(style.transitionDuration);
    var delays = times(style.transitionDelay);
    return Math.max.apply(null, durations.map(function(time, i) {
      return time + delays[i % delays.length];
    }));
  };
  WBUI.scan = function(scope) {
    var errors = [];
    WBUI.controls.forEach(function(init) {
      try {
        init(scope || document);
      } catch (e) {
        errors.push(e);
        console.error("[WBUI] 控件初始化失败", e);
        document.dispatchEvent(new CustomEvent("wbui:error", { detail: { error: e, scope } }));
      }
    });
    return errors;
  };
})(window);
