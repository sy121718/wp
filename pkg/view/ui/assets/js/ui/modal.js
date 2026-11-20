// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
(function(global) {
  "use strict";
  var WBUI = global.WBUI || (global.WBUI = {});
  global.WBUI = WBUI;
  WBUI.controls = WBUI.controls || [];
  function elementOf(target) {
    return target instanceof Element ? target : null;
  }
  function get(ref) {
    if (!ref) {
      return null;
    }
    if (typeof ref === "string") {
      return document.getElementById(ref);
    }
    return ref instanceof HTMLDialogElement ? ref : null;
  }
  function emit(dlg, kind) {
    dlg.dispatchEvent(new CustomEvent("wbui:modal-" + kind, {
      bubbles: true,
      detail: { dialog: dlg, id: dlg.id || "" }
    }));
  }
  function focusFirst(dlg) {
    var sel = dlg.getAttribute("data-modal-autofocus");
    var el = sel ? dlg.querySelector(sel) : null;
    if (!el) {
      el = dlg.querySelector(".wbs-trigger");
    }
    if (!el) {
      el = dlg.querySelector('input:not([type=hidden]):not([disabled]), textarea, [href], [tabindex]:not([tabindex="-1"])');
    }
    if (!el) {
      el = dlg.querySelector("button, select");
    }
    if (el && el.focus) {
      el.focus();
    } else if (dlg.focus) {
      dlg.focus();
    }
  }
  function enhance(dlg) {
    if (!WBUI.markOnce(dlg, "Modal")) {
      return;
    }
    var triggerID = dlg.getAttribute("data-modal-trigger-id");
    var trigger = triggerID ? document.getElementById(triggerID) : null;
    if (trigger) {
      trigger.setAttribute("data-modal-open", dlg.id);
      trigger.setAttribute("aria-controls", dlg.id);
      trigger.setAttribute("aria-haspopup", "dialog");
    }
    dlg.addEventListener("click", function(e) {
      if (e.target === dlg && !dlg.hasAttribute("data-modal-static")) {
        close(dlg);
      }
    });
    dlg.addEventListener("keydown", function(e) {
      if (e.key !== "Escape" || dlg.hasAttribute("data-modal-nokeyboard")) {
        return;
      }
      e.preventDefault();
      e.stopPropagation();
      close(dlg);
    });
    dlg.addEventListener("cancel", function(e) {
      if (dlg.hasAttribute("data-modal-nokeyboard")) {
        e.preventDefault();
      }
    });
    dlg.addEventListener("close", function() {
      dlg.classList.remove("is-open");
      var opener = dlg.__wbuiOpener;
      dlg.__wbuiOpener = null;
      if (opener && opener.isConnected && opener.focus) {
        opener.focus();
      }
      emit(dlg, "close");
    });
  }
  function open(ref, opener) {
    var dlg = get(ref);
    if (!dlg) {
      return null;
    }
    enhance(dlg);
    if (dlg.hasAttribute("open")) {
      return dlg;
    }
    var active = document.activeElement;
    dlg.__wbuiOpener = opener instanceof HTMLElement ? opener : active instanceof HTMLElement && active !== document.body ? active : null;
    if (WBUI.scan) {
      WBUI.scan(dlg);
    }
    if (typeof dlg.showModal === "function") {
      dlg.showModal();
    } else {
      dlg.setAttribute("open", "");
    }
    dlg.classList.add("is-open");
    focusFirst(dlg);
    emit(dlg, "open");
    return dlg;
  }
  function close(ref) {
    var dlg = get(ref);
    if (!dlg || !dlg.hasAttribute("open")) {
      return;
    }
    if (typeof dlg.close === "function") {
      dlg.close();
      return;
    }
    dlg.removeAttribute("open");
    dlg.classList.remove("is-open");
    emit(dlg, "close");
  }
  document.addEventListener("click", function(e) {
    var target = elementOf(e.target);
    if (!target) {
      return;
    }
    var openerEl = target.closest("[data-modal-open]");
    if (openerEl) {
      e.preventDefault();
      open(openerEl.getAttribute("data-modal-open"), openerEl);
      return;
    }
    var closer = target.closest("[data-modal-close]");
    if (closer) {
      e.preventDefault();
      close(closer.closest("dialog") || closer.getAttribute("data-modal-close"));
    }
  });
  function autoOpen(dlg) {
    if (!dlg.hasAttribute("data-modal-auto-open")) {
      return;
    }
    dlg.removeAttribute("data-modal-auto-open");
    open(dlg);
  }
  WBUI.register(function(scope) {
    WBUI.each(WBUI.$$("[data-modal]", scope || document), function(el) {
      var dlg = el;
      enhance(dlg);
      autoOpen(dlg);
    });
  });
  WBUI.modal = { open, close };
})(window);
