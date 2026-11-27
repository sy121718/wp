// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
import { wbFieldHints } from "../../core.js";
import { refreshConditionalFields } from "./condition.js";
function upgradeNativeSelects(ctx) {
  var panel = ctx.panel;
  if (!panel) return;
  if (!window.WBUI || typeof window.WBUI.scan !== "function") {
    throw new Error("工作台缺少控件基座：请通过 partials/ui_scripts.html 加载");
  }
  panel.querySelectorAll("select[data-wb-path]").forEach(function(sel) {
    sel.dataset.uiKey = sel.dataset.wbPath;
  });
  if (window.WBUI.scan(panel).length) {
    throw new Error("工作台控件初始化失败，详情见 WBUI 错误日志");
  }
}
function refreshFieldHints(ctx) {
  var panel = ctx.panel;
  if (!panel || !panel.querySelectorAll) return;
  Array.prototype.forEach.call(panel.querySelectorAll(".wb-field-hint"), function(el) {
    if (el.parentNode) el.parentNode.removeChild(el);
  });
  refreshConditionalFields(ctx);
  renderFieldHints(ctx);
}
function renderFieldHints(ctx) {
  var found = ctx.panel;
  if (!found) return;
  const panel = found;
  wbFieldHints(ctx.node).forEach(function(h) {
    var key = String(h.path).replace(/^props\./, "");
    var el = panel.querySelector('[data-wb-path="' + key.replace(/"/g, "") + '"]');
    var wrap = el && el.closest ? el.closest(".wb-field") : null;
    if (!wrap) return;
    var p = document.createElement("p");
    p.className = "wb-field-hint";
    p.textContent = h.text;
    wrap.appendChild(p);
  });
}
export {
  refreshFieldHints,
  renderFieldHints,
  upgradeNativeSelects
};
