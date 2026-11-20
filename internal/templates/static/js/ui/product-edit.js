// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
(function(global) {
  "use strict";
  var ui = global.WBUI;
  if (!ui || !ui.writeBase) return;
  ui.writeBase.registerPayloadBuilder("product-edit", function(form) {
    var fields = new FormData(form);
    var payload = {
      id: fields.get("id"),
      projectId: fields.get("projectId"),
      name: fields.get("name"),
      subtitle: fields.get("subtitle"),
      status: fields.get("status"),
      unit: fields.get("unit"),
      defaultImage: fields.get("defaultImage"),
      brandId: fields.get("brandId"),
      primaryCategoryId: fields.get("primaryCategoryId"),
      description: { html: fields.get("descriptionHtml") || "" },
      attributeIds: fields.getAll("attributeIds"),
      categoryIds: fields.getAll("categoryIds"),
      tagIds: fields.getAll("tagIds"),
      images: [],
      imageAlts: []
    };
    var sku = fields.get("sku");
    if (typeof sku === "string" && sku.trim()) payload.sku = sku;
    var slug = fields.get("slug");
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
      payload.images.push(cell.getAttribute("data-gallery-url"));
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
      projectId: fields.get("projectId") || "",
      name: fields.get("name") || "",
      slug: fields.get("slug") || "",
      kind: fields.get("kind") || "manual",
      ruleType: fields.get("ruleType") || "",
      sort: Number(fields.get("sort") || 0)
    };
    if (fields.get("id")) payload.id = fields.get("id");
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
      projectId: fields.get("projectId") || "",
      ids,
      note: fields.get("note") || "",
      ruleType: fields.get("ruleType") || "",
      multiplier: fields.get("multiplier") || "",
      amount: fields.get("amount") || "",
      margin: fields.get("margin") || "",
      rounding: fields.get("rounding") || ""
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
      projectId: fields.get("projectId") || "",
      name: fields.get("name") || "",
      slug: fields.get("slug") || "",
      parentId: fields.get("parentId") || "",
      sort: Number(fields.get("sort") || 0),
      image: fields.get("image") || "",
      description: fields.get("description") || ""
    };
    if (fields.get("id")) payload.id = fields.get("id");
    return payload;
  });
})(window);
