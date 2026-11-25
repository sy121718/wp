// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
import { wbColorPicker } from "../../core.js";
import { commit, get } from "./base.js";
function cssPropOf(path) {
  var key = String(path || "").split(".").pop();
  key = (key || "").toLowerCase();
  if (key.indexOf("background") === 0 || key === "bg" || key === "bgcolor") return "bg";
  if (key.indexOf("border") === 0) return "border-color";
  if (key === "color" || key === "textcolor" || key === "fill" || key === "stroke") return "color";
  return "";
}
function effectiveColorOf(node, path) {
  if (!node || !node.id) return "";
  var frame = document.getElementById("wb-canvas");
  var win = frame && frame.contentWindow;
  var doc = win && win.contentDocument;
  if (!win || !doc) return "";
  var el = doc.querySelector(".sky-c-" + node.id);
  if (!el) return "";
  var kind = cssPropOf(path);
  if (!kind) return "";
  if (kind === "color") {
    var c = win.getComputedStyle(el).color;
    return c || "";
  }
  if (kind === "border-color") {
    var cur = el;
    while (cur) {
      var s = win.getComputedStyle(cur);
      if (s.borderTopWidth && parseFloat(s.borderTopWidth) > 0) {
        if (s.borderTopColor && s.borderTopColor !== "rgba(0, 0, 0, 0)") return s.borderTopColor;
      }
      cur = cur.parentElement;
    }
    return "";
  }
  var node2 = el;
  while (node2) {
    var bg = win.getComputedStyle(node2).backgroundColor;
    if (bg && bg !== "transparent" && bg !== "rgba(0, 0, 0, 0)") return bg;
    node2 = node2.parentElement;
  }
  return "";
}
function colorControl(ctx, label, path, ctl) {
  var wrap = document.createElement("div");
  wrap.className = "wb-field";
  var caption = document.createElement("label");
  caption.textContent = label;
  wrap.appendChild(caption);
  var raw = get(ctx, path);
  var empty = raw == null || String(raw).trim() === "";
  var inherited = empty ? effectiveColorOf(ctx.node, path) : "";
  var cpTimer = null;
  var options = {
    value: empty ? "" : String(raw),
    onInput: function(v, final) {
      if (cpTimer) {
        clearTimeout(cpTimer);
        cpTimer = null;
      }
      if (final) {
        commit(ctx, path, v);
        return;
      }
      cpTimer = setTimeout(function() {
        cpTimer = null;
        commit(ctx, path, v);
      }, 150);
    }
  };
  if (inherited) {
    options.placeholder = "继承 " + inherited;
    options.preview = inherited;
  }
  var picker = wbColorPicker(options);
  wrap.appendChild(picker);
  if (inherited) {
    var hint = document.createElement("div");
    hint.className = "wb-field-hint";
    hint.textContent = "当前继承自主题/页面：" + inherited + "（改动后只影响本组件）";
    wrap.appendChild(hint);
  }
  ctx.panel.appendChild(wrap);
}
export {
  colorControl
};
