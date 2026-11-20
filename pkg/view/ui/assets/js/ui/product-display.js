// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
(function(global) {
  "use strict";
  var WBUI = global.WBUI || (global.WBUI = {});
  function formatSpec(values, attributes) {
    var source = values || {};
    var parts = [], used = /* @__PURE__ */ new Set();
    (attributes || []).forEach(function(attribute) {
      if (!Object.prototype.hasOwnProperty.call(source, attribute.key)) return;
      used.add(attribute.key);
      var value = (attribute.values || []).find(function(item) {
        return item.key === source[attribute.key];
      });
      parts.push(attribute.name + " " + (value ? value.label : source[attribute.key]));
    });
    Object.keys(source).filter(function(key) {
      return !used.has(key);
    }).sort().forEach(function(key) {
      parts.push(key + " " + source[key]);
    });
    return parts.join(" · ") || "—";
  }
  var api = global.WBProductDisplay = { formatSpec, attributes: [] };
  function specValuesOf(source) {
    var out = {};
    if (!source || typeof source !== "object") {
      return out;
    }
    Object.keys(source).forEach(function(key) {
      var value = source[key];
      if (typeof value === "string") {
        out[key] = value;
      }
    });
    return out;
  }
  function attributesOf(source) {
    if (!Array.isArray(source)) {
      return [];
    }
    var out = [];
    source.forEach(function(raw) {
      if (!raw || typeof raw !== "object") {
        return;
      }
      var record = raw;
      if (typeof record["key"] !== "string" || typeof record["name"] !== "string") {
        return;
      }
      var values = [];
      if (Array.isArray(record["values"])) {
        record["values"].forEach(function(value) {
          if (!value || typeof value !== "object") {
            return;
          }
          var pair = value;
          if (typeof pair["key"] === "string" && typeof pair["label"] === "string") {
            values.push({ key: pair["key"], label: pair["label"] });
          }
        });
      }
      out.push({ key: record["key"], name: record["name"], values });
    });
    return out;
  }
  function variantsOf(source) {
    if (!Array.isArray(source)) {
      return [];
    }
    var out = [];
    source.forEach(function(raw) {
      if (!raw || typeof raw !== "object") {
        return;
      }
      var record = raw;
      if (typeof record["id"] !== "string") {
        return;
      }
      out.push({ id: record["id"], optionValues: specValuesOf(record["optionValues"]) });
    });
    return out;
  }
  function init() {
    global.document.querySelectorAll("[data-product-rating]").forEach(function(node) {
      var score = Number(node.dataset.productRating);
      if (Number.isFinite(score)) node.textContent = score.toFixed(2);
    });
    var source = global.document.getElementById("product-display-data");
    if (!source || !WBUI.markOnce(source, "ProductDisplay")) return;
    var raw = JSON.parse(String(source.textContent));
    var product = raw && typeof raw === "object" ? raw : {};
    api.attributes = attributesOf(product["attributes"]);
    var description = product["description"];
    var input = global.document.getElementById("rich-descriptionHtml-product");
    if (input instanceof HTMLInputElement) {
      var html = typeof description === "string" ? description : description && typeof description === "object" && typeof description.html === "string" ? description.html : "";
      input.value = html;
      var editor = global.document.querySelector('trix-editor[input="' + input.id + '"]');
      if (editor) {
        var trix = editor.editor;
        if (trix) trix.loadHTML(html);
      }
    }
    var variants = new Map(variantsOf(product["variants"]).map(function(variant) {
      return [variant.id, variant];
    }));
    global.document.querySelectorAll("[data-product-spec]").forEach(function(node) {
      var variant = variants.get(node.dataset.productSpec || "");
      if (variant) node.textContent = formatSpec(variant.optionValues, api.attributes);
    });
  }
  WBUI.register(init);
})(window);
