// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
import { commit, get } from "./base.js";
var STORE_PATTERN = /^(\d{4}-\d{2}-\d{2})[ T](\d{2}):(\d{2})(?::(\d{2}))?/;
var PICKER_PATTERN = /^(\d{4}-\d{2}-\d{2})T(\d{2}):(\d{2})(?::(\d{2}))?$/;
function storeToInput(value) {
  var m = STORE_PATTERN.exec(String(value == null ? "" : value).trim());
  if (!m) {
    return "";
  }
  return m[1] + "T" + m[2] + ":" + m[3];
}
function inputToStore(value) {
  var m = PICKER_PATTERN.exec(String(value || "").trim());
  if (!m) {
    return "";
  }
  return m[1] + " " + m[2] + ":" + m[3] + ":" + (m[4] || "00");
}
function datetimeControl(ctx, label, path, ctl) {
  var wrap = document.createElement("div");
  wrap.className = "wb-field";
  var caption = document.createElement("label");
  caption.textContent = label;
  wrap.appendChild(caption);
  var input = document.createElement("input");
  input.type = "datetime-local";
  input.step = "60";
  if (ctl.placeholder) {
    input.placeholder = ctl.placeholder;
  }
  input.value = storeToInput(get(ctx, path));
  var hint = document.createElement("div");
  hint.className = "wb-field-hint is-help";
  wrap.appendChild(input);
  wrap.appendChild(hint);
  var refreshHint = function() {
    var raw = String(get(ctx, path) == null ? "" : get(ctx, path));
    if (raw !== "" && storeToInput(raw) === "") {
      hint.textContent = "无法识别的目标时间：" + raw + "（请在上方重新选择）";
      hint.style.color = "var(--sky-c-danger, #dc2626)";
      return;
    }
    hint.textContent = ctl.help || "";
    hint.style.color = "";
  };
  refreshHint();
  input.addEventListener("change", function() {
    commit(ctx, path, inputToStore(input.value), null);
    refreshHint();
  });
  ctx.panel.appendChild(wrap);
}
export {
  datetimeControl,
  inputToStore,
  storeToInput
};
