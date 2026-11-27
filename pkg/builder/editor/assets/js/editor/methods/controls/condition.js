// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
import { effective } from "../../geometry.js";
import { get } from "./base.js";
import { componentSchemas } from "../../core.js";
function parseShowIf(expr) {
  var out = [];
  String(expr || "").split(";").forEach(function(part) {
    var cut = part.indexOf(":");
    if (cut < 0) {
      return;
    }
    var key = part.slice(0, cut).trim();
    var values = part.slice(cut + 1).split("|").map(function(v) {
      return v.trim();
    }).filter(function(v) {
      return v !== "";
    });
    if (key !== "" && values.length > 0) {
      out.push({ key, values });
    }
  });
  return out;
}
function schemaControl(ctx, key) {
  var list = componentSchemas[ctx.node.type] || [];
  for (var i = 0; i < list.length; i++) {
    if (list[i].key === key) {
      return list[i];
    }
  }
  return null;
}
function effectivePropValue(ctx, key) {
  var raw = get(ctx, "props." + key);
  if (raw && typeof raw === "object") return effective(raw, ctx.self.device);
  if (raw !== void 0 && raw !== null && raw !== "") {
    return String(raw);
  }
  var ctl = schemaControl(ctx, key);
  return ctl && ctl.default ? String(ctl.default) : "";
}
function showIfHolds(ctx, conds) {
  if (!conds || conds.length === 0) {
    return true;
  }
  return conds.every(function(cond) {
    var values = cond.values || [];
    return values.indexOf(effectivePropValue(ctx, cond.key)) >= 0;
  });
}
function refreshConditionalFields(ctx) {
  var panel = ctx.panel;
  if (!panel || !panel.querySelectorAll) {
    return;
  }
  Array.prototype.forEach.call(panel.querySelectorAll("[data-wb-showif]"), function(el) {
    el.hidden = !showIfHolds(ctx, parseShowIf(el.getAttribute("data-wb-showif") || ""));
  });
}
export {
  effectivePropValue,
  parseShowIf,
  refreshConditionalFields,
  showIfHolds
};
