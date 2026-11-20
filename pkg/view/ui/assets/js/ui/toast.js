// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
(function(global) {
  "use strict";
  var WBUI = global.WBUI || (global.WBUI = {});
  global.WBUI = WBUI;
  WBUI.controls = WBUI.controls || [];
  var HOST_CLASS = "wb-toasts";
  var MAX = 4;
  function host() {
    var el = document.querySelector("." + HOST_CLASS);
    if (el) {
      return el;
    }
    el = document.createElement("div");
    el.className = HOST_CLASS;
    el.setAttribute("role", "status");
    el.setAttribute("aria-live", "polite");
    document.body.appendChild(el);
    return el;
  }
  function dismiss(el) {
    if (!el || el.dataset["wbToastLeaving"] === "1") {
      return;
    }
    el.dataset["wbToastLeaving"] = "1";
    el.classList.add("is-leaving");
    global.setTimeout(function() {
      if (el.parentNode) {
        el.parentNode.removeChild(el);
      }
    }, WBUI.transitionTime(el));
  }
  function toast(message, opts) {
    opts = opts || {};
    var type = opts.type || "info";
    var box = host();
    var el = document.createElement("div");
    el.className = "wb-toast is-" + type;
    el.setAttribute("role", type === "error" ? "alert" : "status");
    var text = document.createElement("span");
    text.className = "wb-toast-text";
    text.textContent = message == null ? "" : String(message);
    el.appendChild(text);
    var withClose = opts.dismissible != null ? !!opts.dismissible : type === "error";
    if (withClose) {
      var x = document.createElement("button");
      x.type = "button";
      x.className = "wb-toast-x";
      x.setAttribute("aria-label", "关闭提示");
      x.textContent = "×";
      x.addEventListener("click", function() {
        dismiss(el);
      });
      el.appendChild(x);
    }
    var live = box.querySelectorAll(".wb-toast");
    if (live.length >= MAX) {
      dismiss(live[0]);
    }
    box.appendChild(el);
    var ms = opts.duration != null ? opts.duration : type === "error" ? 5e3 : 3e3;
    if (ms > 0) {
      global.setTimeout(function() {
        dismiss(el);
      }, ms);
    }
    return el;
  }
  var api = Object.assign(toast, { dismiss });
  WBUI.toast = api;
  WBUI.register(function() {
  });
})(window);
