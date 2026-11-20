// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
(function(global) {
  "use strict";
  var WBUI = global.WBUI || (global.WBUI = {});
  global.WBUI = WBUI;
  WBUI.controls = WBUI.controls || [];
  function colorizable(v) {
    var s = String(v == null ? "" : v).trim();
    if (!s) {
      return "";
    }
    if (/^#([0-9a-f]{3}|[0-9a-f]{6})$/i.test(s)) {
      return s;
    }
    if (/^(rgb|hsl)a?\(/i.test(s)) {
      var probe = document.createElement("span");
      probe.style.color = "";
      probe.style.color = s;
      return probe.style.color ? s : "";
    }
    return "";
  }
  function toHex(v) {
    var s = String(v == null ? "" : v).trim();
    if (/^#[0-9a-f]{6}$/i.test(s)) {
      return s.toLowerCase();
    }
    if (/^#([0-9a-f]{3})$/i.test(s)) {
      return ("#" + s[1] + s[1] + s[2] + s[2] + s[3] + s[3]).toLowerCase();
    }
    var m = s.match(/(\d+)\s*,\s*(\d+)\s*,\s*(\d+)/);
    if (m) {
      var h = function(n) {
        var x = Math.max(0, Math.min(255, parseInt(n, 10))).toString(16);
        return x.length === 1 ? "0" + x : x;
      };
      return ("#" + h(m[1]) + h(m[2]) + h(m[3])).toLowerCase();
    }
    return "#000000";
  }
  function enhance(el) {
    if (!WBUI.markOnce(el, "ColorField")) {
      return;
    }
    var wrap = document.createElement("span");
    wrap.className = "wbc";
    el.parentNode?.insertBefore(wrap, el);
    wrap.appendChild(el);
    var swatch = document.createElement("button");
    swatch.type = "button";
    swatch.className = "wbc-swatch";
    swatch.setAttribute("aria-label", "选择颜色");
    wrap.appendChild(swatch);
    var native = document.createElement("input");
    native.type = "color";
    native.className = "wbc-native";
    native.tabIndex = -1;
    native.setAttribute("aria-hidden", "true");
    wrap.appendChild(native);
    function sync() {
      var raw = String(el.value || "").trim();
      var css = colorizable(raw);
      swatch.style.backgroundColor = css || "";
      wrap.style.setProperty("--wbc-color", css || "transparent");
      wrap.classList.toggle("is-empty", !css);
      swatch.title = css ? raw : raw ? "当前值不是具体颜色（" + raw + "），点击可从取色器选一个" : "未设置（跟随内置默认），点击取色";
      native.value = toHex(css || raw);
    }
    el.addEventListener("input", sync);
    el.addEventListener("change", sync);
    swatch.addEventListener("click", function() {
      native.click();
    });
    function apply() {
      if (el.value === native.value) {
        return;
      }
      el.value = native.value;
      sync();
      el.dispatchEvent(new Event("input", { bubbles: true }));
      el.dispatchEvent(new Event("change", { bubbles: true }));
    }
    native.addEventListener("input", apply);
    native.addEventListener("change", apply);
    sync();
    global.setTimeout(sync, 0);
  }
  WBUI.register(function(scope) {
    WBUI.each(WBUI.$$("input[data-color-field]", scope), enhance);
  });
})(window);
