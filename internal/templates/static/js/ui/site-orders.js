// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
(function(global) {
  "use strict";
  var siteData = global.WPSiteData;
  if (global.WPSiteOrdersReady || !siteData) return;
  global.WPSiteOrdersReady = true;
  var document = global.document;
  function owner(node) {
    return node?.closest?.("[data-site-orders]") || null;
  }
  function part(root, name) {
    return root.querySelector('[data-orders-panel="' + name + '"]');
  }
  function label(root, key) {
    return root.getAttribute("data-label-" + key.toLowerCase()) || "";
  }
  function text(root, selector, value) {
    var el = root.querySelector(selector);
    if (el) el.textContent = value == null ? "" : String(value);
  }
  function money(value, currency) {
    var cents = Number(value);
    return (currency || "") + " " + (Number.isFinite(cents) ? (cents / 100).toFixed(2) : "—");
  }
  function time(value) {
    if (value == null) return "";
    var date = new Date(value);
    return Number.isFinite(date.getTime()) ? date.toLocaleString() : "";
  }
  function status(root, value, isReturn) {
    var key = isReturn && (value === "completed" || value === "cancelled") ? "return" + value : value;
    return label(root, key || "") || value || "";
  }
  function formOf(root) {
    return root.querySelector("form[data-order-return]");
  }
  function canApply(root) {
    return !!root._ordersReady && !!root._ordersDetail && !!root._ordersReturnable?.canRequest;
  }
  function enableFields(root) {
    var fields = formOf(root).querySelector("[data-orders-fields]");
    fields.disabled = root.getAttribute("data-orders-active") !== "return" || !canApply(root) || !global.WPSiteSession?.csrfToken || !global.WBUI?.writeBase || !!global.WPSitePreview?.active;
  }
  function show(root, name, focus) {
    if (!root._ordersReady) name = "";
    else if (name !== "list" && !root._ordersSelected) name = "list";
    else if (name === "return" && !canApply(root) || name === "result" && !root._ordersCompleted) name = "detail";
    var panel = name && part(root, name);
    root.setAttribute("data-orders-active", name);
    root.querySelectorAll("[data-orders-panel]").forEach(function(section) {
      section.hidden = section !== panel;
    });
    enableFields(root);
    if (focus && panel) panel.focus();
  }
  function clearStatus(root) {
    text(root, "[data-site-status]", "");
    var retry = root.querySelector("[data-orders-retry]");
    if (retry) retry.hidden = true;
  }
  function refresh(root) {
    if (root.hasAttribute("data-site-orders") && !root.hasAttribute("data-site-read")) root = root.querySelector("[data-orders-session]");
    var work = siteData.refresh(root);
    if (root.hasAttribute("data-site-orders")) root._ordersListRead = work;
    else if (root.hasAttribute("data-order-read")) root._ordersRead = work;
    return work;
  }
  function read(root, name, orderID, afterWrite) {
    var host = root.querySelector('[data-order-read="' + name + '"]');
    if (!host) return;
    if (afterWrite && host.hasAttribute("aria-busy")) {
      Promise.resolve(host._ordersRead).then(function() {
        if (root._ordersSelected === orderID) read(root, name, orderID);
      });
      return;
    }
    var url = new URL(root.getAttribute("data-orders-" + name + "-url") || "", document.baseURI || global.location.href);
    url.searchParams.set("orderId", orderID || "");
    host.setAttribute("data-site-read", url.pathname + url.search);
    refresh(host);
  }
  function renderList(root, data) {
    var list = root.querySelector("[data-orders-list]"), template = root.querySelector("template[data-orders-row]");
    if (!root._ordersAuthenticated && !global.WPSitePreview?.active || root._ordersChecking || !Array.isArray(data?.list)) return;
    root._ordersReady = true;
    list.replaceChildren();
    var items = data && data.list || [];
    items.forEach(function(item) {
      if (!item) return;
      var row = template.content.firstElementChild.cloneNode(true);
      text(row, "[data-order-number]", item.orderNo);
      text(row, "[data-order-time]", time(item.createTime));
      text(row, "[data-order-status]", status(root, item.status));
      text(row, "[data-order-total]", money(item.total, item.currency));
      row.querySelector("[data-order-open]").setAttribute("data-order-id", item.id);
      list.appendChild(row);
    });
    var url = new URL(root.getAttribute("data-site-read") || "", document.baseURI || global.location.href), offset = Number(url.searchParams.get("offset") || 0), limit = Number(url.searchParams.get("limit") || 10);
    root.querySelector("[data-orders-empty]").hidden = items.length !== 0;
    root.querySelector("[data-orders-prev]").disabled = offset === 0;
    root.querySelector("[data-orders-next]").disabled = offset + items.length >= Number(data && data.total || 0);
    text(root, "[data-orders-count]", data && data.total || 0);
    var wasGuest = !root.querySelector("[data-orders-guest]").hidden;
    root.querySelector("[data-orders-guest]").hidden = true;
    clearStatus(root);
    if (wasGuest || !root.getAttribute("data-orders-active")) show(root, "list", false);
    root._ordersLimit = limit;
  }
  function renderDetail(host, data) {
    const root = owner(host);
    if (!root || !data || !data.head) return;
    if (!root._ordersReady || data.head.id !== root._ordersSelected) return;
    root._ordersDetail = data;
    var head2 = data.head;
    if (root._ordersReturnable) root.querySelector("[data-orders-apply]").disabled = !root._ordersReturnable.canRequest;
    text(host, "[data-detail-number]", head2.orderNo);
    text(host, "[data-detail-time]", time(head2.createTime));
    text(host, "[data-detail-status]", status(root, head2.status));
    var fields = { subtotal: "subtotal", discount: "discountTotal", shipping: "shippingTotal", tax: "taxTotal", total: "total" };
    Object.entries(fields).forEach(function([name, field]) {
      text(host, "[data-detail-" + name + "]", money(head2[field], head2.currency));
    });
    text(host, "[data-detail-address]", [head2.shipName, head2.shipPhone, [head2.shipCountry, head2.shipProvince, head2.shipCity, head2.shipDistrict, head2.shipAddress, head2.shipZip].filter(Boolean).join(" ")].filter(Boolean).join("\n"));
    text(host, "[data-detail-payment]", head2.paymentMethodTitle || head2.paymentMethod || "—");
    text(host, "[data-detail-remark]", head2.remark || "—");
    var list = host.querySelector("[data-detail-items]"), template = host.querySelector("template[data-order-item-row]");
    list.replaceChildren();
    (data.items || []).forEach(function(item) {
      if (!item) return;
      var row = template.content.firstElementChild.cloneNode(true);
      text(row, "[data-item-name]", item.productName);
      text(row, "[data-item-variant]", item.variantLabel || item.sku);
      text(row, "[data-item-quantity]", "× " + item.quantity);
      text(row, "[data-item-total]", money(item.lineTotal, head2.currency));
      list.appendChild(row);
    });
    var history = host.querySelector("[data-detail-history]"), logTemplate = host.querySelector("template[data-order-log-row]");
    history.replaceChildren();
    (data.logs || []).forEach(function(log) {
      if (!log) return;
      var row = logTemplate.content.firstElementChild.cloneNode(true);
      text(row, "[data-log-status]", status(root, log.toStatus));
      text(row, "[data-log-time]", time(log.createTime));
      history.appendChild(row);
    });
    text(host, "[data-site-status]", "");
    if (root._ordersReturns) renderReturns(root.querySelector('[data-order-read="returns"]'), root._ordersReturns);
  }
  function renderReturnable(host, data) {
    const root = owner(host);
    if (!root?._ordersReady || !root._ordersSelected) return;
    root._ordersReturnable = data;
    enableFields(root);
    host.querySelector("[data-orders-apply]").hidden = !(data && data.canRequest);
    host.querySelector("[data-orders-apply]").disabled = !root._ordersDetail;
    host.querySelector("[data-orders-no-returnable]").hidden = !!(data && data.canRequest);
    text(host, "[data-site-status]", "");
  }
  function renderReturns(host, data) {
    const root = owner(host);
    if (!root?._ordersReady || !root._ordersSelected) return;
    root._ordersReturns = data;
    var list = host.querySelector("[data-orders-returns]"), template = host.querySelector("template[data-order-return-row]");
    list.replaceChildren();
    var currency = root._ordersDetail?.head?.currency;
    (data && data.list || []).forEach(function(item) {
      if (!item) return;
      var row = template.content.firstElementChild.cloneNode(true);
      text(row, "[data-return-number]", item.returnNo);
      text(row, "[data-return-reason]", item.reason);
      text(row, "[data-return-status]", status(root, item.status, true));
      text(row, "[data-return-amount]", money(item.refundAmount, currency));
      list.appendChild(row);
    });
    text(host, "[data-site-status]", "");
  }
  function resetOrder(root) {
    root._ordersSelected = "";
    root._ordersDetail = root._ordersReturnable = root._ordersReturns = null;
    root._ordersCompleted = false;
    root.querySelectorAll("[data-order-read]").forEach(function(host) {
      host.removeAttribute("data-site-read");
    });
    root.querySelectorAll("[data-detail-number], [data-detail-time], [data-detail-status], [data-detail-items], [data-detail-history], .sky-orders-totals dd, .sky-orders-meta p, [data-orders-returns], [data-orders-return-lines], [data-write-status]").forEach(function(node) {
      node.replaceChildren();
    });
    var form = formOf(root);
    form.reset();
    form.querySelector('[name="orderId"]').value = form.querySelector('[name="requestId"]').value = "";
    var receipt = form.querySelector("[data-orders-receipt]");
    receipt.replaceWith(receipt.cloneNode(false));
    root.querySelector("[data-orders-apply]").hidden = root.querySelector("[data-orders-no-returnable]").hidden = true;
    enableFields(root);
  }
  function forgetPrivate(root) {
    root._ordersReady = false;
    root._ordersRetryTarget = null;
    resetOrder(root);
    root.querySelector("[data-orders-list]").replaceChildren();
    text(root, "[data-orders-count]", "");
    show(root, "", false);
  }
  function openOrder(root, id) {
    if (!root._ordersReady || !id) return;
    if (root._ordersSelected !== String(id)) resetOrder(root);
    root._ordersSelected = String(id);
    show(root, "detail", true);
    ["detail", "returnable", "returns"].forEach(function(name) {
      read(root, name, id);
    });
  }
  function prepareReturn(root) {
    var data = root._ordersDetail, available = root._ordersReturnable;
    if (!canApply(root) || !data?.head) return false;
    var form = formOf(root), orderID = data.head.id;
    if (form.querySelector('[name="orderId"]').value === orderID && !root._ordersCompleted) {
      show(root, "return", true);
      return true;
    }
    form.querySelector('[name="orderId"]').value = orderID;
    form.querySelector('[name="requestId"]').value = global.WPSitePreview?.active ? "" : global.crypto.randomUUID();
    root._ordersCompleted = false;
    form.querySelector('[name="reason"]').value = "";
    var error = form.querySelector("[data-write-status]");
    if (error) {
      error.textContent = "";
      error.hidden = true;
    }
    var list = form.querySelector("[data-orders-return-lines]"), template = form.querySelector("template[data-order-return-item]");
    list.replaceChildren();
    var byID = /* @__PURE__ */ new Map();
    (available && available.items || []).forEach(function(item) {
      if (item) byID.set(item.orderItemId, item);
    });
    (data.items || []).forEach(function(item) {
      if (!item) return;
      var fact = byID.get(item.id);
      if (!fact || fact.returnable <= 0) return;
      var row = template.content.firstElementChild.cloneNode(true);
      text(row, "[data-return-item-name]", item.productName);
      text(row, "[data-return-item-variant]", item.variantLabel || item.sku);
      text(row, "[data-return-item-max]", fact.returnable);
      row.querySelector('[name="orderItemId"]').value = item.id;
      row.querySelector('[name="quantity"]').max = String(fact.returnable);
      list.appendChild(row);
    });
    show(root, "return", true);
    return true;
  }
  function confirmSession(root, data) {
    var token = global.WPSiteSession?.csrfToken;
    var authenticated = !!token && data?.authenticated === true;
    if (root._ordersAuthenticated === authenticated && root._ordersToken === token) return;
    root._ordersAuthenticated = authenticated;
    root._ordersToken = token;
    var check = root._ordersChecking = {};
    var old = root._ordersListRead;
    forgetPrivate(root);
    root.removeAttribute("data-site-read");
    root.querySelector("[data-orders-guest]").hidden = authenticated;
    if (!authenticated) clearStatus(root);
    Promise.resolve(old).then(function() {
      if (root._ordersChecking !== check) return;
      root._ordersChecking = null;
      if (authenticated) {
        root.setAttribute("data-site-read", root.getAttribute("data-orders-list-url") || "");
        refresh(root);
      }
    });
  }
  siteData.register("ordersSession", function(host, data) {
    if (!data || typeof data !== "object" || !("authenticated" in data) || typeof data.authenticated !== "boolean") return;
    confirmSession(owner(host), { authenticated: data.authenticated });
  });
  siteData.register("ordersList", function(root, data) {
    if (data && typeof data === "object" && "list" in data && Array.isArray(data.list)) renderList(root, data);
  });
  siteData.register("orderDetail", function(root, data) {
    if (data && typeof data === "object" && "head" in data) renderDetail(root, data);
  });
  siteData.register("orderReturnable", function(root, data) {
    renderReturnable(root, data && typeof data === "object" && "canRequest" in data ? data : null);
  });
  siteData.register("orderReturns", function(root, data) {
    renderReturns(root, data && typeof data === "object" && "list" in data ? data : null);
  });
  document.addEventListener("write:success", function(event) {
    const form = event.target, root = owner(form);
    if (!root?._ordersReady || form !== formOf(root) || !form.querySelector("[data-order-return-receipt]")) return;
    root._ordersCompleted = true;
    if (root.getAttribute("data-orders-active") === "return") show(root, "result", true);
    document.querySelectorAll("[data-site-orders]").forEach(function(other) {
      if (other._ordersSelected !== root._ordersSelected) return;
      other._ordersReturnable = null;
      other.querySelector("[data-orders-apply]").disabled = true;
      enableFields(other);
      read(other, "returnable", other._ordersSelected, true);
      read(other, "returns", other._ordersSelected, true);
    });
  });
  document.addEventListener("click", function(event) {
    var trigger = event.target.closest("[data-order-open], [data-orders-show], [data-orders-apply], [data-orders-prev], [data-orders-next], [data-orders-retry]");
    if (!trigger) return;
    const root = owner(trigger);
    if (!root) return;
    if (trigger.hasAttribute("data-order-open")) {
      openOrder(root, trigger.getAttribute("data-order-id"));
      return;
    }
    if (trigger.hasAttribute("data-orders-show")) {
      show(root, trigger.getAttribute("data-orders-show") || "", true);
      return;
    }
    if (trigger.hasAttribute("data-orders-apply")) {
      prepareReturn(root);
      return;
    }
    if (trigger.hasAttribute("data-orders-retry")) {
      refresh(root._ordersRetryTarget || root);
      return;
    }
    var url = new URL(root.getAttribute("data-site-read") || "", document.baseURI || global.location.href), limit = Number(url.searchParams.get("limit") || 10), offset = Number(url.searchParams.get("offset") || 0);
    url.searchParams.set("offset", String(Math.max(0, offset + (trigger.hasAttribute("data-orders-next") ? limit : -limit))));
    root.setAttribute("data-site-read", url.pathname + url.search);
    refresh(root);
  });
  document.addEventListener("change", function(event) {
    var target = event.target, root = owner(target);
    if (!root) return;
    if (target.hasAttribute("data-orders-filter")) {
      var url = new URL(root.getAttribute("data-site-read") || "", document.baseURI || global.location.href);
      url.searchParams.set("status", target.value);
      url.searchParams.delete("offset");
      root.setAttribute("data-site-read", url.pathname + url.search);
      refresh(root);
    }
    if (target.hasAttribute("data-return-select")) target.closest(".sky-orders-return-line").querySelectorAll('[name="orderItemId"], [name="quantity"]').forEach(function(input) {
      input.disabled = !target.checked;
    });
  });
  document.addEventListener("site:data:error", function(event) {
    var e = event;
    var root = owner(event.target);
    if (!root) return;
    var session = root.querySelector("[data-orders-session]"), code = e.detail?.status;
    if (event.target !== session && (root._ordersChecking || event.target !== root && !root._ordersSelected)) return;
    if (event.target === session || code === 401) {
      root._ordersAuthenticated = void 0;
      root._ordersChecking = null;
      root.removeAttribute("data-site-read");
      forgetPrivate(root);
      root.querySelector("[data-orders-guest]").hidden = code !== 401;
      text(root, "[data-site-status]", code === 401 ? "" : label(root, "Unavailable"));
      root._ordersRetryTarget = session;
    } else if (code === 404 || code === 403) {
      if (event.target === root) forgetPrivate(root);
      else {
        resetOrder(root);
        show(root, "list", false);
      }
      text(root, "[data-site-status]", label(root, code === 404 ? "NotFound" : "Forbidden"));
      root._ordersRetryTarget = root;
    } else root._ordersRetryTarget = event.target;
    root.querySelector("[data-orders-retry]").hidden = false;
  });
  document.addEventListener("site:action", function(event) {
    var e = event;
    var root = owner(event.target), detail = e.detail;
    if (!root || detail?.instanceId !== root.getAttribute("data-component-instance")) return;
    if (detail.part === "return" && prepareReturn(root)) return;
    show(root, detail.part, true);
    if (detail.part === "list") refresh(root);
  });
  document.addEventListener("site:data", function(event) {
    var e = event;
    if (!event.target.hasAttribute("data-user-form") || typeof e.detail?.data?.authenticated !== "boolean" || event.target.getAttribute("data-site-read") !== "/api/site/user/session") return;
    document.querySelectorAll("[data-site-orders]").forEach(function(root) {
      confirmSession(root, e.detail.data);
    });
  });
  if (typeof siteData.registerPreview === "function") {
    let previewList = function(rawRoot, state) {
      var root = rawRoot;
      root.setAttribute("data-site-read", root.getAttribute("data-orders-list-url") || "");
      if (state === "unauthenticated") {
        root.querySelector("[data-orders-guest]").hidden = false;
        root.querySelectorAll("[data-orders-panel]").forEach(function(panel) {
          panel.hidden = true;
        });
        clearStatus(root);
        return;
      }
      if (state === "service-error" || state === "forbidden" || state === "not-found" || state === "loading") {
        text(root, "[data-site-status]", label(root, state === "loading" ? "Loading" : state === "forbidden" ? "Forbidden" : state === "not-found" ? "NotFound" : "Unavailable"));
        return;
      }
      renderList(root, { list: state === "empty" ? [] : [head], total: state === "empty" ? 0 : 1 });
      if (state === "validation-error" || state === "submitting" || state === "success") {
        root._ordersSelected = "1001";
        renderDetail(root.querySelector('[data-order-read="detail"]'), sample);
        renderReturnable(root.querySelector('[data-order-read="returnable"]'), returnable);
        prepareReturn(root);
        if (state === "success") {
          root._ordersCompleted = true;
          text(root, "[data-orders-receipt]", label(root, "ReturnSuccess") + " · PREVIEW-RMA-001");
          show(root, "result", false);
        } else {
          var form = formOf(root);
          text(form, "[data-write-status]", label(root, state === "submitting" ? "Loading" : "ReturnPlaceholder"));
          form.querySelector("[data-write-status]").hidden = false;
        }
      }
    };
    var head = {
      id: "1001",
      orderNo: "PREVIEW-20261029",
      status: "paid",
      fulfillmentStatus: "",
      currency: "CNY",
      subtotal: 5800,
      total: 5800,
      discountTotal: 0,
      shippingTotal: 0,
      taxTotal: 0,
      createTime: 1793232e6,
      shipName: "示例收件人",
      shipAddress: "预览地址",
      shipPhone: "",
      shipProvince: "",
      shipCity: "",
      shipDistrict: "",
      shipZip: "",
      shipCountry: "",
      paymentMethod: "",
      paymentMethodTitle: "",
      paidAt: null,
      completedAt: null,
      remark: "",
      cancelReason: ""
    };
    var sample = { head, items: [{ id: "101", productName: "示例商品", variantLabel: "默认规格", sku: "", unitPrice: 2900, quantity: 2, lineTotal: 5800 }], logs: [{ fromStatus: "", toStatus: "paid", createTime: 1793232e6 }] };
    var returnable = { canRequest: true, items: [{ orderItemId: "101", returnable: 2, quantity: 2 }], returnableTotal: 2 };
    var previewStates = ["default", "unauthenticated", "service-error", "forbidden", "not-found", "loading", "empty", "validation-error", "submitting", "success"];
    siteData.registerPreview("ordersSession", function(host, state) {
      previewList(owner(host), state);
    }, previewStates);
    siteData.registerPreview("ordersList", previewList, previewStates);
    siteData.registerPreview("orderDetail", function(host) {
      renderDetail(host, sample);
    }, ["default"]);
    siteData.registerPreview("orderReturnable", function(host) {
      renderReturnable(host, returnable);
    }, ["default"]);
    siteData.registerPreview("orderReturns", function(host) {
      renderReturns(host, { list: [], total: 0 });
    }, ["default"]);
  }
})(window);
