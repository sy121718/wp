// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
(function(global) {
  "use strict";
  var ui = global.WBUI;
  if (!ui || !ui.writeBase || typeof ui.writeBase.registerPayloadBuilder !== "function") {
    return;
  }
  if (ui.aiModels) {
    return;
  }
  var ROW_TPL = "tpl-ai-model-row";
  var HOST_SEL = "[data-ai-models-host]";
  function byId(id) {
    return document.getElementById(id);
  }
  function str(v) {
    return v === void 0 || v === null ? "" : String(v);
  }
  function setField(root, name, value) {
    var nodes = root.querySelectorAll('[data-field="' + name + '"]');
    for (var i = 0; i < nodes.length; i++) {
      var node = nodes[i];
      if (node.tagName === "INPUT" || node.tagName === "SELECT" || node.tagName === "TEXTAREA") {
        node.value = str(value);
      } else {
        node.textContent = str(value);
      }
    }
  }
  function setChecked(root, name, on) {
    var nodes = root.querySelectorAll('[data-check="' + name + '"]');
    for (var i = 0; i < nodes.length; i++) {
      nodes[i].checked = !!on;
    }
  }
  function buildRow(row, index) {
    var tpl = byId(ROW_TPL);
    if (!tpl) {
      return null;
    }
    var node = tpl.content.cloneNode(true).firstElementChild;
    if (!node) {
      return null;
    }
    setField(node, "id", row.id);
    setField(node, "displayName", row.displayName);
    setField(node, "contextWindow", row.contextWindow);
    setField(node, "maxOutputTokens", row.maxOutputTokens);
    var types = Array.isArray(row.inputTypes) ? row.inputTypes : [];
    setChecked(node, "text", types.indexOf("text") >= 0);
    setChecked(node, "image", types.indexOf("image") >= 0);
    reindex(node, index);
    return node;
  }
  function reindex(node, index) {
    var inputs = node.querySelectorAll("[data-index-name]");
    for (var i = 0; i < inputs.length; i++) {
      var base = inputs[i].getAttribute("data-index-name");
      inputs[i].setAttribute("name", base + "_" + index);
    }
  }
  function reindexAll(rowsHost) {
    var rows = rowsHost.querySelectorAll(":scope > .ai-model-row");
    for (var i = 0; i < rows.length; i++) {
      reindex(rows[i], i);
    }
  }
  function syncEmpty(host) {
    var rowsHost = host.querySelector("[data-models-rows]");
    var empty = host.querySelector("[data-models-empty]");
    if (!rowsHost || !empty) {
      return;
    }
    var count = rowsHost.querySelectorAll(":scope > .ai-model-row").length;
    if (count === 0) {
      empty.removeAttribute("hidden");
    } else {
      empty.setAttribute("hidden", "");
    }
  }
  function addRow(host) {
    var rowsHost = host.querySelector("[data-models-rows]");
    if (!rowsHost) {
      return false;
    }
    var node = buildRow(
      { id: "", displayName: "", contextWindow: "", maxOutputTokens: "", inputTypes: [] },
      rowsHost.querySelectorAll(":scope > .ai-model-row").length
    );
    if (!node) {
      return false;
    }
    rowsHost.appendChild(node);
    syncEmpty(host);
    return true;
  }
  function removeRow(button) {
    var row = button && button.closest ? button.closest(".ai-model-row") : null;
    if (!row || !row.parentNode) {
      return false;
    }
    var host = button.closest(HOST_SEL);
    var rowsHost = row.parentNode;
    rowsHost.removeChild(row);
    reindexAll(rowsHost);
    if (host) {
      syncEmpty(host);
    }
    return true;
  }
  function collectModels(form) {
    var rowsHost = form.querySelector("[data-models-rows]");
    if (!rowsHost) {
      return [];
    }
    var rows = rowsHost.querySelectorAll(":scope > .ai-model-row");
    var out = [];
    for (var i = 0; i < rows.length; i++) {
      var row = rows[i];
      var id = valueOf(row, '[name="modelId"]');
      if (id === "") {
        continue;
      }
      var types = [];
      if (checkedOf(row, '[data-check="text"]')) {
        types.push("text");
      }
      if (checkedOf(row, '[data-check="image"]')) {
        types.push("image");
      }
      out.push({
        id,
        displayName: valueOf(row, '[name="modelDisplayName"]'),
        contextWindow: numOf(row, '[name="modelContextWindow"]'),
        maxOutputTokens: numOf(row, '[name="modelMaxOutputTokens"]'),
        inputTypes: types
      });
    }
    return out;
  }
  function valueOf(row, sel) {
    var node = row.querySelector(sel);
    return node ? str(node.value).trim() : "";
  }
  function numOf(row, sel) {
    var raw = valueOf(row, sel);
    if (raw === "") {
      return 0;
    }
    var n = Number(raw);
    return isFinite(n) ? n : 0;
  }
  function checkedOf(row, sel) {
    var node = row.querySelector(sel);
    return !!(node && node.checked);
  }
  document.addEventListener("click", function(event) {
    var target = event.target instanceof Element ? event.target : null;
    if (!target) {
      return;
    }
    var remove = target.closest("[data-row-remove]");
    if (remove) {
      event.preventDefault();
      removeRow(remove);
      return;
    }
    var add = target.closest("[data-row-add]");
    if (add) {
      event.preventDefault();
      var host = add.closest(HOST_SEL);
      if (host) {
        addRow(host);
      }
    }
  });
  ui.writeBase.registerPayloadBuilder("ai-provider-models", function(form) {
    return {
      providerId: numOf(form, '[name="providerId"]'),
      version: numOf(form, '[name="version"]'),
      models: collectModels(form)
    };
  });
  ui.aiModels = {
    addRow,
    removeRow,
    collectModels
  };
})(window);
