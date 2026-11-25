// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
(function(global) {
  "use strict";
  function elementOf(target) {
    return target instanceof Element ? target : null;
  }
  document.addEventListener("click", function(event) {
    var target = elementOf(event.target);
    if (!target) return;
    var add = target.closest("[data-attribute-add]");
    if (add) {
      var host = add.closest("[data-attribute-values]");
      var fragment = host.querySelector("[data-attribute-prototype]").content.cloneNode(true);
      var list = host.querySelector("[data-attribute-value-list]");
      list.appendChild(fragment);
      list.lastElementChild.querySelector('[data-attribute-field="label"]').focus();
      return;
    }
    var remove = target.closest("[data-attribute-remove]");
    if (remove) remove.closest("[data-attribute-value-row]").remove();
  });
  var ui = global.WBUI;
  if (!ui || !ui.writeBase) return;
  ui.writeBase.registerPayloadBuilder("product-attribute-values", function(form) {
    var fields = new FormData(form);
    var values = [];
    form.querySelectorAll("[data-attribute-value-row]").forEach(function(row) {
      var item = { id: "", key: "", label: "", sort: 0, enabled: true };
      row.querySelectorAll("[data-attribute-field]").forEach(function(node) {
        var name = node.getAttribute("data-attribute-field");
        if (name === "enabled") item.enabled = !!node.checked;
        else if (name === "sort") item.sort = Number(node.value || 0);
        else if (name === "id" || name === "key" || name === "label") item[name] = node.value;
      });
      values.push(item);
    });
    return { projectId: String(fields.get("projectId") || ""), id: String(fields.get("id") || ""), values };
  });
  ui.writeBase.registerPayloadBuilder("product-attribute-group", function(form) {
    var fields = new FormData(form);
    var values = [];
    form.querySelectorAll("[data-attribute-value-row]").forEach(function(row) {
      var item = { id: "", key: "", label: "", sort: 0, enabled: true };
      row.querySelectorAll("[data-attribute-field]").forEach(function(node) {
        var name = node.getAttribute("data-attribute-field");
        if (name === "enabled") item.enabled = !!node.checked;
        else if (name === "sort") item.sort = Number(node.value || 0);
        else if (name === "id" || name === "key" || name === "label") item[name] = node.value;
      });
      values.push(item);
    });
    var payload = {
      projectId: String(fields.get("projectId") || ""),
      key: String(fields.get("key") || ""),
      name: String(fields.get("name") || ""),
      sort: Number(fields.get("sort") || 0),
      isVariation: fields.get("isVariation") === "1"
    };
    if (fields.get("id")) payload.id = String(fields.get("id"));
    if (values.length > 0) payload.values = values;
    return payload;
  });
})(window);
