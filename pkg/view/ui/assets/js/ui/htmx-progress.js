// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
(function(global) {
  "use strict";
  var WBUI = global.WBUI || (global.WBUI = {});
  global.WBUI = WBUI;
  WBUI.controls = WBUI.controls || [];
  if (WBUI.htmxProgress) {
    return;
  }
  WBUI.htmxProgress = {};
  var document = global.document;
  var inflight = 0;
  var pending = /* @__PURE__ */ new Map();
  var started = /* @__PURE__ */ new WeakSet();
  var reported = /* @__PURE__ */ new WeakSet();
  function bar() {
    return document.querySelector("[data-hx-progress]");
  }
  function owned(ctx) {
    return !!(WBUI.writeBase && typeof WBUI.writeBase.owns === "function" && WBUI.writeBase.owns(ctx));
  }
  function fallback(key, text) {
    var node = bar();
    return node && node.getAttribute("data-msg-" + key) || text;
  }
  function setBar(on) {
    var node = bar();
    if (!node) {
      return;
    }
    if (on) {
      node.removeAttribute("hidden");
    } else {
      node.setAttribute("hidden", "");
    }
  }
  function markBusy(elt) {
    if (!elt || elt.nodeType !== 1 || pending.has(elt)) {
      return;
    }
    var btn = elt;
    if (btn.tagName !== "BUTTON" && !(btn.tagName === "INPUT" && btn.type === "submit")) {
      btn = btn.querySelector('button[type="submit"], input[type="submit"], button');
    }
    if (!btn) {
      return;
    }
    var finish;
    var button = btn;
    if (WBUI.busy) {
      finish = WBUI.busy(button);
    } else {
      button.classList.add("is-busy");
      button.setAttribute("aria-busy", "true");
      finish = function() {
        button.classList.remove("is-busy");
        button.removeAttribute("aria-busy");
      };
    }
    pending.set(elt, finish);
  }
  function unmarkBusy(elt) {
    var finish = elt && pending.get(elt);
    if (!finish) {
      return;
    }
    pending.delete(elt);
    finish();
  }
  function clean(s) {
    return String(s).replace(/[<>]/g, "").replace(/\s+/g, " ").trim().slice(0, 200);
  }
  function bodyMessage(raw) {
    if (!raw || typeof raw !== "string") {
      return "";
    }
    var s = raw.trim();
    if (!s) {
      return "";
    }
    if (s.charAt(0) === "{" || s.charAt(0) === "[") {
      try {
        var obj = JSON.parse(s);
        var msg = obj && (obj.message || obj.msg || obj.error || obj.Message || obj.Msg || obj.Error);
        if (typeof msg === "string" && msg) {
          return clean(msg);
        }
      } catch (err) {
      }
    }
    var doc = null;
    try {
      doc = new global.DOMParser().parseFromString(s, "text/html");
    } catch (err) {
      doc = null;
    }
    return clean(doc && doc.body ? doc.body.textContent : s);
  }
  function ctxOf(e) {
    var detail = e.detail;
    return detail && detail.ctx || {};
  }
  function report(e, kind) {
    var ctx = ctxOf(e);
    if (owned(ctx)) {
      return;
    }
    if (reported.has(ctx)) {
      return;
    }
    reported.add(ctx);
    var res = ctx.response || {};
    var tail = kind === "network" ? fallback("network", "网络异常，请求未送达") : kind === "timeout" ? fallback("timeout", "请求超时，请重试") : fallback("error", "请求失败，请重试");
    var head = bodyMessage(ctx.text);
    if (!head && res.status) {
      head = "HTTP " + res.status;
    }
    if (WBUI.toast) {
      WBUI.toast(head ? head + " — " + tail : tail, { type: "error", duration: 6e3 });
    }
  }
  document.addEventListener("htmx:before:request", function(e) {
    var ctx = ctxOf(e);
    if (started.has(ctx)) {
      return;
    }
    started.add(ctx);
    inflight++;
    setBar(true);
    if (!owned(ctx)) {
      markBusy(ctx.sourceElement);
    }
  });
  document.addEventListener("htmx:finally:request", function(e) {
    var ctx = ctxOf(e);
    if (!started.has(ctx)) {
      return;
    }
    started.delete(ctx);
    inflight = Math.max(0, inflight - 1);
    if (inflight === 0) {
      setBar(false);
    }
    if (!owned(ctx)) {
      unmarkBusy(ctx.sourceElement);
    }
  });
  document.addEventListener("htmx:response:error", function(e) {
    report(e, "response");
  });
  document.addEventListener("htmx:error", function(e) {
    report(e, "network");
  });
})(window);
