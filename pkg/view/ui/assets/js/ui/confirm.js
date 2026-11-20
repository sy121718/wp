// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
(function(global) {
  "use strict";
  var WBUI = global.WBUI || (global.WBUI = {});
  global.WBUI = WBUI;
  WBUI.controls = WBUI.controls || [];
  var dlg = null;
  var msgEl = null;
  var titleEl = null;
  var okBtn = null;
  var cancelBtn = null;
  var pending = null;
  function elementOf(target) {
    return target instanceof Element ? target : null;
  }
  function formOf(el) {
    if (el instanceof HTMLButtonElement || el instanceof HTMLInputElement || el instanceof HTMLSelectElement || el instanceof HTMLTextAreaElement || el instanceof HTMLFieldSetElement || el instanceof HTMLObjectElement || el instanceof HTMLOutputElement) {
      return el.form;
    }
    return null;
  }
  function build() {
    if (dlg) {
      return;
    }
    var dialog = document.createElement("dialog");
    dialog.className = "wb-confirm";
    dialog.setAttribute("role", "alertdialog");
    dialog.innerHTML = '<form method="dialog" class="wb-confirm-inner">  <h3 class="wb-confirm-title"></h3>  <p class="wb-confirm-msg"></p>  <div class="wb-confirm-actions">    <button type="button" class="btn wb-confirm-cancel"></button>    <button type="submit" class="btn btn-primary wb-confirm-ok" value="ok"></button>  </div></form>';
    document.body.appendChild(dialog);
    titleEl = dialog.querySelector(".wb-confirm-title");
    msgEl = dialog.querySelector(".wb-confirm-msg");
    okBtn = dialog.querySelector(".wb-confirm-ok");
    cancelBtn = dialog.querySelector(".wb-confirm-cancel");
    dlg = dialog;
    cancelBtn?.addEventListener("click", function() {
      close(false);
    });
    okBtn?.addEventListener("click", function() {
      resolvePending();
    });
    dialog.addEventListener("keydown", function(e) {
      if (e.key !== "Escape") {
        return;
      }
      e.preventDefault();
      e.stopPropagation();
      close(false);
    });
    dialog.addEventListener("close", function() {
      if (dialog.returnValue === "ok") {
        resolvePending();
        return;
      }
      pending = null;
    });
  }
  function resolvePending() {
    var act = pending;
    pending = null;
    if (act) {
      act();
    }
  }
  function openDialog(o) {
    build();
    if (!dlg || !titleEl || !msgEl || !okBtn || !cancelBtn) {
      return;
    }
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
      alertOnly: false,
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
    if (!(form instanceof HTMLFormElement) || !form.hasAttribute("data-confirm")) {
      return;
    }
    e.preventDefault();
    var target = form;
    open(target, function() {
      submitConfirmed(target);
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
    var found = elementOf(e.target)?.closest("[data-confirm]");
    if (!found || found.tagName === "FORM") {
      return;
    }
    e.preventDefault();
    var el = found;
    open(el, function() {
      activateConfirmed(el);
    });
  }, true);
  function activateConfirmed(el) {
    var saved = el.getAttribute("data-confirm");
    el.removeAttribute("data-confirm");
    try {
      if (el instanceof HTMLAnchorElement && el.href) {
        global.location.href = el.href;
        return;
      }
      var form = formOf(el);
      if (form && form.requestSubmit) {
        if (el instanceof HTMLButtonElement || el instanceof HTMLInputElement) {
          form.requestSubmit(el);
        } else {
          form.requestSubmit();
        }
        return;
      }
      if (form) {
        form.submit();
        return;
      }
      if (el instanceof HTMLElement) {
        el.click();
      }
    } finally {
      if (saved !== null) {
        el.setAttribute("data-confirm", saved);
      }
    }
  }
  WBUI.confirm = function(message, onOk, opts) {
    var o = opts || {};
    openDialog({
      title: o.title || "请确认",
      message,
      ok: o.ok || "确定",
      cancel: o.cancel || "取消",
      danger: !!o.danger,
      alertOnly: false,
      onOk
    });
  };
  WBUI.alert = function(message, opts) {
    var o = opts || {};
    openDialog({
      title: o.title || "提示",
      message,
      ok: o.ok || "知道了",
      cancel: "取消",
      danger: !!o.danger,
      alertOnly: true,
      onOk: o.onOk || null
    });
  };
  WBUI.register(function() {
  });
})(window);
