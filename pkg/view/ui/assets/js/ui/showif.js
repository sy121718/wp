// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
(function(global) {
  "use strict";
  var WBUI = global.WBUI || (global.WBUI = {});
  global.WBUI = WBUI;
  function isDisableable(el) {
    return el instanceof HTMLInputElement || el instanceof HTMLSelectElement || el instanceof HTMLTextAreaElement || el instanceof HTMLButtonElement || el instanceof HTMLFieldSetElement;
  }
  function setDisabled(box, disabled) {
    WBUI.each(WBUI.$$("input, select, textarea, button", box), function(input) {
      if (!isDisableable(input)) {
        return;
      }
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
  function controlOf(el) {
    if (el instanceof HTMLInputElement) {
      return { name: el.name, type: el.type, value: el.value, checked: el.checked, disabled: el.disabled };
    }
    if (el instanceof HTMLSelectElement || el instanceof HTMLTextAreaElement || el instanceof HTMLButtonElement) {
      return { name: el.name, type: el.type, value: el.value || "", checked: false, disabled: el.disabled };
    }
    return null;
  }
  function evaluate(form) {
    var fields = /* @__PURE__ */ new Map();
    WBUI.each(Array.from(form.elements), function(el) {
      var control = controlOf(el);
      if (!control || !control.name) {
        return;
      }
      if (control.disabled && el.getAttribute("data-showif-lock") !== "0") {
        return;
      }
      var field = fields.get(control.name);
      if (!field) {
        field = { value: "", box: el.closest("[data-show-if-field]") };
        fields.set(control.name, field);
      }
      if (control.type !== "radio" && control.type !== "checkbox" || control.checked) {
        field.value = control.value;
      }
    });
    function enabled(start) {
      var box = start;
      for (var depth = 0; box; depth++) {
        var source = fields.get(box.getAttribute("data-show-if-field") || "");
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
    var forms = /* @__PURE__ */ new Map();
    WBUI.each(WBUI.$$("[data-show-if-field]", scope || document), function(box) {
      var form = box.closest("form");
      if (form) {
        if (!form.__showifKey) {
          form.__showifKey = "f" + Math.random().toString(36).slice(2);
        }
        forms.set(form.__showifKey, form);
      }
    });
    forms.forEach(function(form) {
      enhance(form);
    });
  });
})(window);
