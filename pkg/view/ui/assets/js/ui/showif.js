// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
(function(global) {
  "use strict";
  var WBUI = global.WBUI || (global.WBUI = {});
  global.WBUI = WBUI;
  function setDisabled(box, disabled) {
    WBUI.each(WBUI.$$("input, select, textarea, button", box), function(input) {
      if (disabled) {
        if (!input.hasAttribute("data-showif-lock")) {
          input.setAttribute("data-showif-lock", input.disabled ? "1" : "0");
        }
        input.disabled = true;
      } else if (input.hasAttribute("data-showif-lock")) {
        input.disabled = input.getAttribute("data-showif-lock") === "1";
        input.removeAttribute("data-showif-lock");
      }
    });
  }
  function evaluate(form) {
    var fields = /* @__PURE__ */ new Map();
    WBUI.each(form.elements, function(el) {
      if (!el.name || el.disabled && el.getAttribute("data-showif-lock") !== "0") {
        return;
      }
      var field = fields.get(el.name);
      if (!field) {
        field = { value: "", box: el.closest("[data-show-if-field]") };
        fields.set(el.name, field);
      }
      if (el.type !== "radio" && el.type !== "checkbox" || el.checked) {
        field.value = el.value;
      }
    });
    function enabled(box) {
      for (var depth = 0; box; depth++) {
        var source = fields.get(box.getAttribute("data-show-if-field"));
        if (!source || depth >= fields.size || source.value !== (box.getAttribute("data-show-if-value") || "")) {
          return false;
        }
        box = source.box;
      }
      return true;
    }
    WBUI.each(WBUI.$$("[data-show-if-field]", form), function(box) {
      var hit = enabled(box);
      box.hidden = !hit;
      setDisabled(box, !hit);
    });
  }
  function enhance(form) {
    if (form.__showifBound) {
      return evaluate(form);
    }
    form.__showifBound = true;
    form.addEventListener("input", function() {
      evaluate(form);
    });
    form.addEventListener("change", function() {
      evaluate(form);
    });
    evaluate(form);
  }
  WBUI.register(function(scope) {
    var forms = {};
    WBUI.each(WBUI.$$("[data-show-if-field]", scope || document), function(box) {
      var form = box.closest("form");
      if (form) {
        forms[form.__showifKey || (form.__showifKey = "f" + Math.random().toString(36).slice(2))] = form;
      }
    });
    WBUI.each(Object.keys(forms), function(key) {
      enhance(forms[key]);
    });
  });
})(window);
