// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
function productFormText(fields, key) {
  var value = fields.get(key);
  return typeof value === "string" ? value : null;
}
(function(global) {
  "use strict";
  var ui = global.WBUI;
  if (!ui || !ui.writeBase) return;
  ui.writeBase.registerPayloadBuilder("product-edit", function(form) {
    var fields = new FormData(form);
    var payload = {
      id: productFormText(fields, "id") || "",
      projectId: productFormText(fields, "projectId") || "",
      name: productFormText(fields, "name"),
      subtitle: productFormText(fields, "subtitle"),
      status: productFormText(fields, "status"),
      unit: productFormText(fields, "unit"),
      defaultImage: productFormText(fields, "defaultImage"),
      brandId: productFormText(fields, "brandId"),
      primaryCategoryId: productFormText(fields, "primaryCategoryId"),
      description: { html: productFormText(fields, "descriptionHtml") || "" },
      attributeIds: fields.getAll("attributeIds").filter(function(v) {
        return typeof v === "string";
      }),
      categoryIds: fields.getAll("categoryIds").filter(function(v) {
        return typeof v === "string";
      }),
      tagIds: fields.getAll("tagIds").filter(function(v) {
        return typeof v === "string";
      }),
      images: [],
      imageAlts: []
    };
    var sku = productFormText(fields, "sku");
    if (typeof sku === "string" && sku.trim()) payload.sku = sku;
    var slug = productFormText(fields, "slug");
    if (typeof slug === "string" && slug.trim()) payload.slug = slug;
    var price = form.elements.namedItem("defaultPrice");
    var weight = form.elements.namedItem("weight");
    if (price.value === "") payload.clearDefaultPrice = true;
    else payload.defaultPrice = price.valueAsNumber;
    if (weight.value === "") payload.clearWeight = true;
    else payload.weight = weight.valueAsNumber;
    if (price.value !== "" && !Number.isFinite(payload.defaultPrice) || weight.value !== "" && !Number.isFinite(payload.weight)) {
      throw new Error(price.validationMessage || weight.validationMessage);
    }
    form.querySelectorAll("[data-media-gallery] [data-gallery-url]").forEach(function(cell) {
      payload.images.push(cell.getAttribute("data-gallery-url") || "");
      payload.imageAlts.push(cell.querySelector("[data-gallery-alt]").value);
    });
    return payload;
  });
})(window);
(function(global) {
  "use strict";
  var ui = global.WBUI;
  if (!ui || !ui.writeBase) return;
  ui.writeBase.registerPayloadBuilder("product-tag", function(form) {
    var fields = new FormData(form);
    var payload = {
      projectId: productFormText(fields, "projectId") || "",
      name: productFormText(fields, "name") || "",
      slug: productFormText(fields, "slug") || "",
      kind: productFormText(fields, "kind") || "manual",
      ruleType: productFormText(fields, "ruleType") || "",
      sort: Number(productFormText(fields, "sort") || 0),
      ruleParams: {}
    };
    var id = productFormText(fields, "id");
    if (id) payload.id = id;
    var params = {};
    ["days", "minPrice", "maxPrice"].forEach(function(name) {
      var value = fields.get(name);
      if (value !== null && String(value).trim() !== "") params[name] = String(value).trim();
    });
    payload.ruleParams = payload.kind === "rule" ? params : {};
    return payload;
  });
  ui.writeBase.registerPayloadBuilder("product-bulk-pricing", function(form) {
    var fields = new FormData(form);
    var scope = document.querySelector("[data-list-bulk]");
    var ids = [];
    var checked = scope ? scope.querySelectorAll('input[name="ids"]:checked') : [];
    checked.forEach(function(node) {
      ids.push(node.value);
    });
    return {
      projectId: productFormText(fields, "projectId") || "",
      ids,
      note: productFormText(fields, "note") || "",
      ruleType: productFormText(fields, "ruleType") || "",
      multiplier: productFormText(fields, "multiplier") || "",
      amount: productFormText(fields, "amount") || "",
      margin: productFormText(fields, "margin") || "",
      rounding: productFormText(fields, "rounding") || ""
    };
  });
})(window);
(function(global) {
  "use strict";
  var ui = global.WBUI;
  if (!ui || !ui.writeBase) return;
  ui.writeBase.registerPayloadBuilder("product-category", function(form) {
    var fields = new FormData(form);
    var payload = {
      projectId: productFormText(fields, "projectId") || "",
      name: productFormText(fields, "name") || "",
      slug: productFormText(fields, "slug") || "",
      parentId: productFormText(fields, "parentId") || "",
      sort: Number(productFormText(fields, "sort") || 0),
      image: productFormText(fields, "image") || "",
      description: productFormText(fields, "description") || ""
    };
    var id = productFormText(fields, "id");
    if (id) payload.id = id;
    return payload;
  });
})(window);
