// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
(function(global) {
  "use strict";
  if (global.__wpSiteCommerceReady) return;
  global.__wpSiteCommerceReady = true;
  var views = {}, handled = /* @__PURE__ */ new WeakSet(), refreshing = /* @__PURE__ */ new Map();
  function isSnapshot(data) {
    return !!data && typeof data === "object" && "items" in data && Array.isArray(data.items) && "itemCount" in data && typeof data.itemCount === "number" && "total" in data && typeof data.total === "number" && "empty" in data && typeof data.empty === "boolean" && "currency" in data && typeof data.currency === "string";
  }
  function registerView(name, renderer) {
    views[name] = renderer;
    global.WPSiteData.register(name, function(root, data) {
      if (!isSnapshot(data)) throw new Error("无效的购物车数据");
      renderer(root, data);
    });
  }
  function text(root, selector, value) {
    var node = root.querySelector(selector);
    if (node) node.textContent = value == null ? "" : String(value);
  }
  function money(cents, currency) {
    if (!Number.isSafeInteger(cents)) return "";
    var digits = String(Math.abs(cents)).padStart(3, "0");
    return (currency || "") + " " + (cents < 0 ? "-" : "") + digits.slice(0, -2) + "." + digits.slice(-2);
  }
  function label(root, name) {
    return root.getAttribute("data-label-" + name) || "";
  }
  function visible(root, selector, show) {
    root.querySelectorAll(selector).forEach(function(node) {
      node.hidden = !show;
    });
  }
  function stock(root, item) {
    if (item.missing) return label(root, "off-shelf");
    if (item.available === null || item.available === void 0 || !Number.isSafeInteger(item.available)) return label(root, "unknown");
    if (item.available <= 0) return label(root, "out");
    if (item.available <= 5 || item.available < item.quantity) return label(root, "low").replace("%d", String(item.available));
    return label(root, "in");
  }
  function simulated() {
    return !!global.WPSitePreview?.active;
  }
  function enableWrites(root) {
    if (!simulated() && !global.WPSiteSession?.csrfToken) throw new Error("访客会话尚未就绪，请刷新页面重试");
    root.querySelectorAll("[data-cart-submit]").forEach(function(button) {
      var form = button.form;
      if (form && !form.hasAttribute("aria-busy")) button.disabled = false;
    });
  }
  registerView("cartState", function(root) {
    var key = root.querySelector('[name="requestId"]');
    if (key && !key.value) key.value = global.crypto.randomUUID();
    enableWrites(root);
    visible(root, "[data-cart-submit]", true);
    text(root, "[data-site-status]", "");
  });
  registerView("cartCount", function(root, data) {
    root.textContent = String(data.itemCount);
  });
  registerView("cart", function(root, data) {
    var host = root.querySelector("[data-cart-items]");
    const template = root.querySelector("template[data-cart-row]");
    if (!host || !template || !Array.isArray(data.items)) return;
    var old = /* @__PURE__ */ new Map();
    host.querySelectorAll("[data-variant-id]").forEach(function(row) {
      old.set(row.getAttribute("data-variant-id") || "", row);
    });
    data.items.forEach(function(item) {
      if (!item) return;
      var row = old.get(item.variantId);
      if (!row) {
        row = template.content.firstElementChild.cloneNode(true);
        row.setAttribute("data-variant-id", item.variantId);
        row.querySelectorAll('[name="variantId"]').forEach(function(field) {
          field.value = item.variantId;
        });
        host.appendChild(row);
        global.document.dispatchEvent(new CustomEvent("wb:rescan", { detail: { el: row } }));
      }
      old.delete(item.variantId);
      row.classList.toggle("is-missing", !!item.missing);
      text(row, "[data-cart-name]", item.productName || (item.missing ? label(root, "off-shelf") : ""));
      text(row, "[data-cart-variant]", item.variantLabel);
      text(row, "[data-cart-unit]", item.missing ? "—" : money(item.unitPrice, data.currency));
      text(row, "[data-cart-line]", item.missing ? "—" : money(item.lineTotal, data.currency));
      text(row, "[data-cart-stock]", stock(root, item));
      var quantity = row.querySelector(".sky-cart-qty-input");
      if (quantity) {
        if (global.document.activeElement !== quantity && !quantity.hasAttribute("data-cart-dirty")) quantity.value = String(item.quantity);
        quantity.max = String(item.maxQuantity);
        quantity.disabled = !!item.missing;
      }
      var update = row.querySelector("[data-cart-update]");
      if (update) update.hidden = !!item.missing;
    });
    old.forEach(function(row) {
      row.remove();
    });
    visible(root, "[data-cart-empty]", !!data.empty);
    visible(root, "[data-cart-total-wrap], [data-cart-clear], [data-cart-checkout]", !data.empty);
    text(root, "[data-cart-total]", money(data.total, data.currency));
    enableWrites(root);
    text(root, "[data-site-status]", "");
  });
  function refreshCarts(project) {
    var work = (refreshing.get(project) || Promise.resolve()).then(function() {
      var reads = [];
      global.document.querySelectorAll("[data-site-cart][data-site-read]").forEach(function(node) {
        if (node.getAttribute("data-project-id") === project && node.getAttribute("data-site-view") !== "cartState") reads.push(global.WPSiteData.refresh(node));
      });
      return Promise.all(reads);
    });
    refreshing.set(project, work);
    work.finally(function() {
      if (refreshing.get(project) === work) refreshing.delete(project);
    });
  }
  global.document.addEventListener("input", function(event) {
    var input = event.target;
    if (input instanceof Element && input.matches(".sky-cart-qty-input")) input.setAttribute("data-cart-dirty", "");
  });
  global.document.addEventListener("submit", function(event) {
    var form = event.target;
    if (form instanceof HTMLFormElement && form.matches("form[data-cart-update]") && !form.hasAttribute("aria-busy")) {
      var input = form.querySelector(".sky-cart-qty-input");
      form._cartSentQuantity = input ? input.value : "";
    }
  }, true);
  global.document.addEventListener("write:success", function(event) {
    var form = event.target;
    if (!(form instanceof HTMLFormElement)) return;
    if (simulated() || !form.matches("form[data-cart-operation]")) return;
    var op = form.getAttribute("data-cart-operation"), result = form.querySelector("[data-cart-result]");
    var receipt = result?.firstElementChild;
    if (!result || result.childElementCount !== 1 || !receipt || !receipt.matches('[role="status"][data-cart-receipt]') || receipt.getAttribute("data-cart-receipt") !== op || handled.has(receipt)) return;
    handled.add(receipt);
    var quantity = form.querySelector(".sky-cart-qty-input");
    if (quantity && quantity.value === form._cartSentQuantity) quantity.removeAttribute("data-cart-dirty");
    if (op === "checkout") {
      var fields = form.querySelector('[data-component-part="checkout"]');
      if (fields) {
        fields.disabled = true;
        fields.hidden = true;
      }
      result.hidden = false;
      global.WPSiteActions?.run(form, "success");
    }
    var cart = form.closest("[data-site-cart]");
    if (cart) refreshCarts(cart.getAttribute("data-project-id") || "");
  });
  if (typeof global.WPSiteData.registerPreview === "function") {
    let previewSnapshot = function(state) {
      if (state === "empty") return { items: [], lineCount: 0, total: 0, itemCount: 0, currency: "CNY", empty: true };
      return {
        items: [{
          variantId: "preview-item",
          productId: "preview-product",
          sku: "",
          productName: "预览商品 · 亚麻手提包",
          variantLabel: "自然色 · 标准款",
          unitPrice: 4900,
          lineTotal: 9800,
          quantity: 2,
          available: state === "out-of-stock" ? 0 : null,
          maxQuantity: state === "out-of-stock" ? 0 : 99,
          missing: false
        }],
        lineCount: 1,
        total: 9800,
        itemCount: 2,
        currency: "CNY",
        empty: false
      };
    };
    var cartPreviewStates = ["default", "loading", "empty", "service-error", "validation-error", "submitting", "out-of-stock"];
    var checkoutPreviewStates = ["default", "success", "validation-error", "service-error", "variant-required", "submitting"];
    global.WPSiteData.registerPreview("cart", function(root, state) {
      views.cart(root, previewSnapshot(state));
      var status = {
        loading: "正在加载购物车…",
        "service-error": "预览：购物车暂时无法读取，请重试。",
        "validation-error": "预览：请填写有效数量。",
        submitting: "正在更新购物车…"
      };
      if (status[state]) text(root, "[data-site-status]", status[state]);
      if (state === "loading") visible(root, "[data-cart-items], [data-cart-total-wrap], [data-cart-clear], [data-cart-checkout]", false);
    }, cartPreviewStates);
    global.WPSiteData.registerPreview("cartCount", function(root, state) {
      views.cartCount(root, previewSnapshot(state));
    }, ["default", "empty"]);
    global.WPSiteData.registerPreview("cartState", function(root, state) {
      enableWrites(root);
      visible(root, "[data-cart-submit]", true);
      var message = {
        "validation-error": "预览：请检查必填信息。",
        "service-error": "预览：服务暂时不可用，填写内容已保留。",
        "variant-required": "预览：请选择商品规格。",
        submitting: "预览：正在提交…"
      };
      if (message[state]) {
        text(root, "[data-write-status]", message[state]);
        visible(root, "[data-write-status]", true);
      }
      if (state === "success" && root.querySelector("[data-checkout-result]")) {
        text(root, "[data-checkout-result]", "预览：示例订单 PREVIEW-ORDER 已付款，合计 CNY 98.00。");
        visible(root, "[data-checkout-result]", true);
      }
    }, checkoutPreviewStates);
  }
})(window);
