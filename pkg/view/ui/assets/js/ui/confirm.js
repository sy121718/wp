// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
(function(global) {
  "use strict";
  var WBUI = global.WBUI || (global.WBUI = {});
  global.WBUI = WBUI;
  WBUI.controls = WBUI.controls || [];
  var dlg = null, msgEl = null, titleEl = null, okBtn = null, cancelBtn = null;
  var pending = null;
  function build() {
    if (dlg) {
      return;
    }
    dlg = document.createElement("dialog");
    dlg.className = "wb-confirm";
    dlg.setAttribute("role", "alertdialog");
    dlg.innerHTML = '<form method="dialog" class="wb-confirm-inner">  <h3 class="wb-confirm-title"></h3>  <p class="wb-confirm-msg"></p>  <div class="wb-confirm-actions">    <button type="button" class="btn wb-confirm-cancel"></button>    <button type="submit" class="btn btn-primary wb-confirm-ok" value="ok"></button>  </div></form>';
    document.body.appendChild(dlg);
    titleEl = dlg.querySelector(".wb-confirm-title");
    msgEl = dlg.querySelector(".wb-confirm-msg");
    okBtn = dlg.querySelector(".wb-confirm-ok");
    cancelBtn = dlg.querySelector(".wb-confirm-cancel");
    cancelBtn.addEventListener("click", function() {
      close(false);
    });
    dlg.addEventListener("keydown", function(e) {
      if (e.key !== "Escape") {
        return;
      }
      e.preventDefault();
      e.stopPropagation();
      close(false);
    });
    dlg.addEventListener("close", function() {
      var confirmed = dlg.returnValue === "ok";
      var act = pending;
      pending = null;
      if (confirmed && act) {
        act();
      }
    });
  }
  function openDialog(o) {
    build();
    pending = o.onOk || null;
    dlg.classList.toggle("is-alert", !!o.alertOnly);
    titleEl.textContent = o.title || "请确认";
    msgEl.textContent = o.message || "确定执行该操作？";
    okBtn.textContent = o.ok || "确定";
    cancelBtn.textContent = o.cancel || "取消";
    okBtn.classList.toggle("btn-danger", !!o.danger);
    dlg.returnValue = "";
    dlg.showModal();
    okBtn.focus();
  }
  function open(el, run) {
    openDialog({
      title: el.getAttribute("data-confirm-title") || "请确认",
      message: el.getAttribute("data-confirm") || "确定执行该操作？",
      ok: el.getAttribute("data-confirm-ok") || "确定",
      cancel: el.getAttribute("data-confirm-cancel") || "取消",
      danger: el.hasAttribute("data-confirm-danger"),
      onOk: run
    });
  }
  function close(confirmed) {
    if (!dlg) {
      return;
    }
    dlg.returnValue = confirmed ? "ok" : "cancel";
    dlg.close();
  }
  document.addEventListener("submit", function(e) {
    var form = e.target;
    if (!form || !form.hasAttribute || !form.hasAttribute("data-confirm")) {
      return;
    }
    e.preventDefault();
    open(form, function() {
      submitConfirmed(form);
    });
  }, true);
  function submitConfirmed(form) {
    var saved = form.getAttribute("data-confirm");
    form.removeAttribute("data-confirm");
    try {
      if (form.requestSubmit) {
        form.requestSubmit();
        return;
      }
      form.submit();
    } finally {
      if (saved !== null) {
        form.setAttribute("data-confirm", saved);
      }
    }
  }
  document.addEventListener("click", function(e) {
    var el = e.target.closest("[data-confirm]");
    if (!el || el.tagName === "FORM") {
      return;
    }
    e.preventDefault();
    open(el, function() {
      activateConfirmed(el);
    });
  }, true);
  function activateConfirmed(el) {
    var saved = el.getAttribute("data-confirm");
    el.removeAttribute("data-confirm");
    try {
      if (el.tagName === "A" && el.href) {
        global.location.href = el.href;
        return;
      }
      if (el.form && el.form.requestSubmit) {
        el.form.requestSubmit(el);
        return;
      }
      if (el.form) {
        el.form.submit();
        return;
      }
      el.click();
    } finally {
      if (saved !== null) {
        el.setAttribute("data-confirm", saved);
      }
    }
  }
  WBUI.confirm = function(message, onOk, opts) {
    opts = opts || {};
    openDialog({
      title: opts.title || "请确认",
      message,
      ok: opts.ok || "确定",
      cancel: opts.cancel || "取消",
      danger: !!opts.danger,
      onOk
    });
  };
  WBUI.alert = function(message, opts) {
    opts = opts || {};
    openDialog({
      title: opts.title || "提示",
      message,
      ok: opts.ok || "知道了",
      danger: !!opts.danger,
      alertOnly: true,
      onOk: opts.onOk || null
    });
  };
  WBUI.register(function() {
  });
})(window);
