// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
(function(global) {
  "use strict";
  var WBUI = global.WBUI || (global.WBUI = {});
  global.WBUI = WBUI;
  WBUI.controls = WBUI.controls || [];
  var KEY = "theme";
  function current() {
    return document.documentElement.getAttribute("data-theme") === "dark" ? "dark" : "light";
  }
  function apply(theme) {
    document.documentElement.setAttribute("data-theme", theme);
    try {
      global.localStorage.setItem(KEY, theme);
    } catch (e) {
    }
    WBUI.each(document.querySelectorAll("[data-theme-toggle]"), function(btn) {
      btn.setAttribute("aria-pressed", theme === "dark" ? "true" : "false");
    });
  }
  WBUI.register(function(scope) {
    WBUI.each(WBUI.$$("[data-theme-toggle]", scope), function(btn) {
      if (!WBUI.markOnce(btn, "ThemeToggle")) {
        return;
      }
      btn.setAttribute("aria-pressed", current() === "dark" ? "true" : "false");
      btn.addEventListener("click", function() {
        apply(current() === "dark" ? "light" : "dark");
      });
    });
  });
  WBUI.theme = { current, apply };
})(window);
