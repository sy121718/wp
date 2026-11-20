// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
(function(global) {
  "use strict";
  var WBUI = global.WBUI || (global.WBUI = {});
  global.WBUI = WBUI;
  WBUI.controls = WBUI.controls || [];
  function retryIcons() {
    if (!WBUI.ensureIcons) {
      return;
    }
    WBUI.ensureIcons().then(function() {
      renderListIcons(document);
      initIconFields(document);
    }, function() {
    });
  }
  function markRetry(el) {
    if (!el || el.dataset.iconRetry === "1") {
      return;
    }
    el.dataset.iconRetry = "1";
    el.addEventListener("click", function() {
      if (!WBUI.iconsReady || !WBUI.iconsReady()) {
        retryIcons();
      }
    });
  }
  function renderListIcons(scope) {
    var cells = (scope || document).querySelectorAll("[data-icon-name]");
    if (!cells.length) {
      return;
    }
    if (!WBUI.ensureIcons) {
      return;
    }
    WBUI.each(cells, function(el) {
      if (el.dataset.iconDone !== "1") {
        el.setAttribute("aria-busy", "true");
      }
    });
    WBUI.ensureIcons().then(function() {
      var icons = global.WPIcons;
      WBUI.each(cells, function(el) {
        if (!el.isConnected || el.dataset.iconDone === "1") {
          return;
        }
        var name = el.getAttribute("data-icon-name");
        el.removeAttribute("aria-busy");
        el.classList.remove("is-icon-error", "is-loading");
        if (name && icons && icons.svg(name)) {
          el.innerHTML = icons.svg(name);
          el.title = icons.label(name);
          el.classList.add("has-icon");
        } else if (name) {
          el.classList.add("is-unknown");
          el.title = name + "（图标库无此项）";
        } else {
          el.classList.add("is-empty");
        }
        el.dataset.iconDone = "1";
      });
    }, function() {
      WBUI.each(cells, function(el) {
        if (!el.isConnected || el.dataset.iconDone === "1") {
          return;
        }
        el.removeAttribute("aria-busy");
        el.classList.add("is-icon-error");
        el.title = "图标库加载失败，点击重试";
        markRetry(el);
      });
    });
  }
  function initIconFields(scope) {
    var hosts = (scope || document).querySelectorAll("[data-icon-field]");
    if (!hosts.length) {
      return;
    }
    if (!WBUI.ensureIcons) {
      return;
    }
    WBUI.each(hosts, function(host) {
      if (host.dataset.iconReady === "1" || host.dataset.iconError === "1") {
        return;
      }
      if (!host.querySelector(".wb-icon-loading")) {
        var loading = document.createElement("span");
        loading.className = "wb-icon-loading";
        loading.textContent = "图标加载中…";
        host.appendChild(loading);
      }
    });
    WBUI.ensureIcons().then(function() {
      var icons = global.WPIcons;
      if (!icons || !icons.picker) {
        return;
      }
      var api = icons;
      WBUI.each(hosts, function(host) {
        if (!host.isConnected || host.dataset.iconReady === "1") {
          return;
        }
        var loading = host.querySelector(".wb-icon-loading");
        if (loading) {
          loading.remove();
        }
        host.removeAttribute("aria-busy");
        host.dataset.iconError = "";
        var wrap = host.closest(".form-group") || host.parentElement;
        var hidden = wrap ? wrap.querySelector('input[name="icon"]') : null;
        var picker = api.picker({
          value: hidden ? hidden.value : "",
          placeholder: "选择图标（可不选）",
          onPick: function(name) {
            if (hidden) {
              hidden.value = name || "";
            }
          }
        });
        host.appendChild(picker.el);
        host.dataset.iconReady = "1";
      });
    }, function() {
      WBUI.each(hosts, function(host) {
        if (!host.isConnected || host.dataset.iconReady === "1") {
          return;
        }
        host.dataset.iconError = "1";
        host.removeAttribute("aria-busy");
        host.title = "图标库加载失败，点击重试";
        markRetry(host);
      });
    });
  }
  WBUI.register(function(scope) {
    renderListIcons(scope);
    initIconFields(scope);
  });
})(window);
