// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
(function(global) {
  "use strict";
  var WBUI = global.WBUI || (global.WBUI = {});
  var VIEWPORT = 1440;
  var dialog = null;
  var observer = null;
  var returnFocus = null;
  var prevOverflow = "";
  function finish() {
    if (!dialog) {
      return;
    }
    var current = dialog;
    dialog = null;
    if (observer) {
      observer.disconnect();
      observer = null;
    }
    if (current.parentNode) {
      current.parentNode.removeChild(current);
    }
    document.body.style.overflow = prevOverflow;
    prevOverflow = "";
    if (returnFocus && returnFocus.isConnected && returnFocus.focus) {
      returnFocus.focus();
    }
    returnFocus = null;
  }
  function close() {
    if (!dialog) {
      return;
    }
    if (typeof dialog.close === "function" && dialog.open) {
      dialog.close();
    }
    finish();
  }
  function fitScale(box) {
    var viewport = parseFloat(box.getAttribute("data-preview-viewport")) || VIEWPORT;
    var avail = box.clientWidth;
    if (!avail || viewport <= 0) {
      return 1;
    }
    return Math.min(1, avail / viewport);
  }
  function open(src, title, srcdoc, failed, opener) {
    close();
    var dlg = document.createElement("dialog");
    dlg.className = "preview-zoom";
    dlg.setAttribute("aria-label", title || "预览");
    var box = document.createElement("div");
    box.className = "preview-zoom-box";
    box.setAttribute("data-preview-viewport", String(VIEWPORT));
    var bar = document.createElement("div");
    bar.className = "preview-zoom-bar";
    var label = document.createElement("span");
    label.textContent = title || "";
    var full = document.createElement("a");
    full.className = "btn btn-ghost";
    full.href = srcdoc ? "#" : src;
    if (srcdoc) full.addEventListener("click", function(event) {
      event.preventDefault();
      var shown = WBUI.productPreview && WBUI.productPreview.showDocument(WBUI.productPreview.openWindow(), srcdoc, title);
      if (!shown && WBUI.toast) WBUI.toast(failed, { type: "error" });
    });
    full.target = "_blank";
    full.rel = "noopener";
    full.textContent = "新标签打开（1:1）";
    var shut = document.createElement("button");
    shut.type = "button";
    shut.className = "btn btn-ghost";
    shut.textContent = "关闭（Esc）";
    shut.addEventListener("click", close);
    bar.appendChild(label);
    bar.appendChild(full);
    bar.appendChild(shut);
    var frame = document.createElement("iframe");
    frame.className = "preview-zoom-frame";
    frame.setAttribute("sandbox", srcdoc ? "allow-scripts" : "");
    if (srcdoc) frame.srcdoc = srcdoc;
    else frame.src = src;
    box.appendChild(bar);
    box.appendChild(frame);
    dlg.appendChild(box);
    returnFocus = opener && opener.focus ? opener : document.activeElement && document.activeElement !== document.body ? document.activeElement : null;
    dlg.addEventListener("close", function() {
      if (dialog === dlg) {
        finish();
      }
    });
    dlg.addEventListener("cancel", function(event) {
      event.preventDefault();
      close();
    });
    dlg.addEventListener("keydown", function(event) {
      if (event.key === "Escape") {
        event.preventDefault();
        event.stopPropagation();
        close();
      }
    });
    dlg.addEventListener("click", function(event) {
      if (event.target === dlg) {
        close();
      }
    });
    document.body.appendChild(dlg);
    dialog = dlg;
    prevOverflow = document.body.style.overflow;
    document.body.style.overflow = "hidden";
    if (typeof dlg.showModal === "function") {
      dlg.showModal();
    } else {
      dlg.setAttribute("open", "");
    }
    var apply = function() {
      if (!dialog) {
        return;
      }
      box.style.setProperty("--preview-scale", String(fitScale(box)));
    };
    apply();
    if (typeof ResizeObserver === "function") {
      observer = new ResizeObserver(apply);
      observer.observe(box);
    }
    shut.focus();
  }
  WBUI.register(function(scope) {
    WBUI.$$("[data-preview-zoom]", scope).forEach(function(root) {
      var frame = root.querySelector("iframe");
      if (!frame) {
        return;
      }
      var frameEl = frame;
      if (!WBUI.markOnce(frameEl, "PreviewZoom")) {
        return;
      }
      var trigger = function() {
        if (frameEl.hidden || !frameEl.getAttribute("src") && !frameEl.getAttribute("srcdoc")) return;
        var host = root.closest("[data-product-preview]");
        open(frameEl.getAttribute("src"), root.getAttribute("data-preview-zoom") || "", frameEl.getAttribute("srcdoc"), host && host.getAttribute("data-preview-failed") || "", root);
      };
      root.addEventListener("click", trigger);
      root.addEventListener("keydown", function(e) {
        if (e.key === "Enter" || e.key === " " || e.key === "Spacebar") {
          e.preventDefault();
          trigger();
        }
      });
      root.classList.add("is-zoomable");
    });
  });
})(window);
