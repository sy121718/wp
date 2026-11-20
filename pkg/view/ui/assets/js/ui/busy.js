// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
(function(global) {
  "use strict";
  var WBUI = global.WBUI || (global.WBUI = {});
  global.WBUI = WBUI;
  WBUI.controls = WBUI.controls || [];
  function busy(btn, wait, opts) {
    if (!btn) {
      return function() {
      };
    }
    if (wait && typeof wait === "object" && typeof wait.then !== "function") {
      opts = wait;
      wait = null;
    }
    opts = opts || {};
    if (btn.__wbBusyFinish) {
      return btn.__wbBusyFinish;
    }
    var prevDisabled = !!btn.disabled;
    var prevHTML = null;
    if (opts.label != null) {
      prevHTML = btn.innerHTML;
      btn.textContent = opts.label;
    }
    btn.disabled = true;
    btn.classList.add("is-busy");
    btn.setAttribute("aria-busy", "true");
    var finished = false;
    var finish = function() {
      if (finished) {
        return;
      }
      finished = true;
      btn.__wbBusyFinish = null;
      btn.classList.remove("is-busy");
      btn.removeAttribute("aria-busy");
      btn.disabled = prevDisabled;
      if (prevHTML != null) {
        btn.innerHTML = prevHTML;
      }
    };
    btn.__wbBusyFinish = finish;
    if (wait && typeof wait.then === "function") {
      wait.then(finish, finish);
    }
    return finish;
  }
  WBUI.busy = busy;
  WBUI.register(function() {
  });
})(window);
