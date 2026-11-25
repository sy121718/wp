// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
(function(global) {
  "use strict";
  var ui = global.WBUI;
  function variantListBody() {
    return global.document.querySelector("[data-variant-list]");
  }
  function variantRowEls() {
    return Array.from(global.document.querySelectorAll("[data-variant-row]"));
  }
  function stocksRowOf(tr) {
    var next = tr ? tr.nextElementSibling : null;
    return next instanceof HTMLElement && next.hasAttribute("data-variant-stocks-row") ? next : null;
  }
  function variantListOptionValues() {
    var out = [];
    variantRowEls().forEach(function(tr) {
      var raw = tr.getAttribute("data-option-values");
      if (raw) {
        out.push(raw);
      }
    });
    return out;
  }
  function catalogOptions() {
    var tpl = global.document.querySelector("[data-stock-catalog]");
    if (!tpl || !tpl.content) {
      return [];
    }
    return Array.from(tpl.content.querySelectorAll("optgroup"));
  }
  function fillStockSelect(panel) {
    var sel = panel.querySelector("[data-stock-add-select]");
    if (!sel || sel.getAttribute("data-filled") === "1") {
      return;
    }
    var groups = catalogOptions();
    if (!groups.length) {
      return;
    }
    groups.forEach(function(g) {
      sel.appendChild(g.cloneNode(true));
    });
    sel.setAttribute("data-filled", "1");
  }
  function stockPanelOf(tr) {
    var row = stocksRowOf(tr);
    return row ? row.querySelector("[data-stock-panel]") : null;
  }
  function stockRowHTML(opt, i18n) {
    var tracked = opt.getAttribute("data-track") === "1";
    var qty = tracked ? opt.getAttribute("data-quantity") || "0" : "";
    var name = opt.getAttribute("data-name") || opt.getAttribute("data-sku-code") || "";
    var image = opt.getAttribute("data-image") || "";
    var row = global.document.createElement("div");
    row.className = "stock-row";
    row.setAttribute("data-stock-row", "");
    row.setAttribute("data-stock-id", opt.getAttribute("data-stock-id") || "");
    row.setAttribute("data-warehouse-id", opt.getAttribute("data-warehouse-id") || "");
    row.setAttribute("data-sku-code", opt.getAttribute("data-sku-code") || "");
    if (image) {
      var thumbnail = global.document.createElement("img");
      thumbnail.className = "stock-thumb";
      thumbnail.src = image;
      thumbnail.alt = "";
      thumbnail.loading = "lazy";
      row.appendChild(thumbnail);
    }
    var nameNode = global.document.createElement("span");
    nameNode.className = "stock-name";
    nameNode.textContent = name;
    row.appendChild(nameNode);
    var code = global.document.createElement("span");
    code.className = "stock-code";
    code.textContent = opt.getAttribute("data-sku-code") || "";
    row.appendChild(code);
    var quantity = global.document.createElement("input");
    quantity.type = "number";
    quantity.className = "form-input stock-qty";
    quantity.min = "0";
    quantity.step = "1";
    quantity.setAttribute("inputmode", "numeric");
    quantity.setAttribute("data-stock-qty", "");
    quantity.value = qty;
    quantity.setAttribute("aria-label", i18n.qtyLabel || "");
    if (!tracked) {
      quantity.placeholder = i18n.unlimited || "";
      quantity.title = i18n.untracked || "";
    }
    row.appendChild(quantity);
    var remove = global.document.createElement("button");
    remove.type = "button";
    remove.className = "btn btn-sm btn-ghost";
    remove.textContent = "×";
    remove.setAttribute("data-stock-remove", "");
    remove.setAttribute("aria-label", i18n.remove || "");
    row.appendChild(remove);
    return row;
  }
  function ensureStockGroup(panel, opt) {
    var groups = panel.querySelector("[data-stock-groups]");
    if (!groups) {
      return null;
    }
    var warehouseID = opt.getAttribute("data-warehouse-id") || "";
    var found = groups.querySelector('[data-stock-group][data-warehouse-id="' + warehouseID + '"]');
    if (found) {
      return found;
    }
    var group = global.document.createElement("div");
    group.className = "stock-group";
    group.setAttribute("data-stock-group", "");
    group.setAttribute("data-warehouse-id", warehouseID);
    group.setAttribute("data-warehouse-code", opt.getAttribute("data-warehouse-code") || "");
    var head = global.document.createElement("div");
    head.className = "stock-group-head";
    var label = "";
    var og = opt.closest("optgroup");
    if (og && og.getAttribute("label")) {
      label = og.getAttribute("label") || "";
    }
    var name = global.document.createElement("span");
    name.className = "stock-group-name";
    name.textContent = label || warehouseID;
    head.appendChild(name);
    var rows = global.document.createElement("div");
    rows.className = "stock-rows";
    rows.setAttribute("data-stock-rows", "");
    group.appendChild(head);
    group.appendChild(rows);
    groups.appendChild(group);
    return group;
  }
  function toggleStockEmpty(panel) {
    var empty = panel.querySelector("[data-stock-empty]");
    if (!empty) {
      return;
    }
    empty.hidden = !!panel.querySelector("[data-stock-row]");
  }
  function stocksI18n(panel) {
    return {
      qtyLabel: panel.getAttribute("data-i18n-qty") || "",
      untracked: panel.getAttribute("data-i18n-untracked") || "",
      unlimited: panel.getAttribute("data-i18n-unlimited") || "",
      remove: panel.getAttribute("data-i18n-remove") || "",
      duplicate: panel.getAttribute("data-i18n-duplicate") || ""
    };
  }
  function addStockRow(panel, opt) {
    var group = ensureStockGroup(panel, opt);
    if (!group) {
      return;
    }
    var rows = group.querySelector("[data-stock-rows]");
    var warehouseID = opt.getAttribute("data-warehouse-id") || "";
    var sku = opt.getAttribute("data-sku-code") || "";
    var duplicated = Array.from(panel.querySelectorAll("[data-stock-row]")).some(function(el) {
      return el.getAttribute("data-warehouse-id") === warehouseID && el.getAttribute("data-sku-code") === sku;
    });
    if (duplicated) {
      var tip = stocksI18n(panel).duplicate;
      if (tip && ui && ui.toast) {
        ui.toast(tip, { type: "error" });
      }
      return;
    }
    if (rows) {
      rows.appendChild(stockRowHTML(opt, stocksI18n(panel)));
    }
    toggleStockEmpty(panel);
  }
  function stocksOf(tr) {
    var row = stocksRowOf(tr);
    if (!row) {
      return null;
    }
    var panel = row.querySelector("[data-stock-panel]");
    if (!panel || panel.getAttribute("data-stocks-known") !== "1") {
      return null;
    }
    var out = [];
    Array.from(panel.querySelectorAll("[data-stock-row]")).forEach(function(el) {
      var qty = el.querySelector("[data-stock-qty]");
      var raw = qty ? String(qty.value).trim() : "";
      out.push({
        stockId: el.getAttribute("data-stock-id") || "",
        warehouseId: el.getAttribute("data-warehouse-id") || "",
        skuCode: el.getAttribute("data-sku-code") || "",
        quantity: raw === "" ? 0 : parseInt(raw, 10) || 0
      });
    });
    return out;
  }
  function variantRows() {
    var rows = [];
    variantRowEls().forEach(function(tr) {
      var sku = tr.querySelector("[data-variant-sku]");
      var opts = {};
      try {
        opts = JSON.parse(tr.getAttribute("data-option-values") || "{}") || {};
      } catch (err) {
        opts = {};
      }
      var row = {
        variantId: tr.getAttribute("data-variant-id") || "",
        skuCode: sku ? sku.value : "",
        optionValues: opts
      };
      var stocks = stocksOf(tr);
      if (stocks) {
        row.stocks = stocks;
      }
      rows.push(row);
    });
    return rows;
  }
  function appendVariantRows(rows) {
    const body = variantListBody();
    const tpl = global.document.querySelector("[data-variant-row-tpl]");
    if (!body || !tpl) {
      return;
    }
    rows.forEach(function(row) {
      if (!row) return;
      var frag = tpl.content.cloneNode(true);
      var tr = frag.querySelector("tr");
      if (!tr) {
        return;
      }
      var options = row.optionValues;
      var values = options && typeof options === "object" ? Object.fromEntries(Object.entries(options).filter((pair) => typeof pair[1] === "string")) : {};
      tr.setAttribute("data-option-values", JSON.stringify(values));
      var spec = tr.querySelector("[data-cell-spec]");
      var display = global.WBProductDisplay;
      if (spec && display) {
        spec.textContent = display.formatSpec(values, display.attributes);
      }
      var sku = tr.querySelector("[data-variant-sku]");
      if (sku) {
        sku.value = row.skuCode || "";
      }
      body.appendChild(frag);
      var added = body.lastElementChild;
      if (added) {
        enhanceStocksRow(added);
      }
    });
    hideVariantEmptyRow();
  }
  function hideVariantEmptyRow() {
    var body = variantListBody();
    if (!body) {
      return;
    }
    var empty = body.querySelector("[data-variant-empty]");
    if (!empty) {
      return;
    }
    var hasRow = !!body.querySelector("[data-variant-row]");
    if (hasRow) {
      empty.hidden = true;
      empty.style.display = "none";
    } else {
      empty.hidden = false;
      empty.style.display = "";
    }
  }
  function setGenerateStatus(text) {
    global.document.querySelectorAll("[data-generate-status]").forEach(function(box) {
      box.textContent = text || "";
    });
  }
  global.document.addEventListener("click", function(e) {
    var target = e.target;
    if (!(target instanceof Element)) {
      return;
    }
    var remove = target.closest("[data-variant-remove]");
    if (remove) {
      var tr = remove.closest("[data-variant-row]");
      if (tr) {
        var stocksRow = stocksRowOf(tr);
        if (stocksRow) {
          stocksRow.remove();
        }
        tr.remove();
      }
      hideVariantEmptyRow();
      return;
    }
    var toggle = target.closest("[data-variant-stocks-toggle]");
    if (toggle) {
      var owner = toggle.closest("[data-variant-row]");
      var row = stocksRowOf(owner);
      if (!row) {
        return;
      }
      row.hidden = !row.hidden;
      toggle.setAttribute("aria-expanded", row.hidden ? "false" : "true");
      if (!row.hidden) {
        var panel = row.querySelector("[data-stock-panel]");
        if (panel) {
          fillStockSelect(panel);
          toggleStockEmpty(panel);
        }
      }
      return;
    }
    var addStock = target.closest("[data-stock-add]");
    if (addStock) {
      var stockPanel = addStock.closest("[data-stock-panel]");
      var sel = stockPanel ? stockPanel.querySelector("[data-stock-add-select]") : null;
      var opt = sel && sel.selectedIndex >= 0 ? sel.options[sel.selectedIndex] : null;
      if (!opt || !opt.value) {
        return;
      }
      if (stockPanel) {
        addStockRow(stockPanel, opt);
      }
      sel.selectedIndex = 0;
      return;
    }
    var removeStock = target.closest("[data-stock-remove]");
    if (removeStock) {
      var el = removeStock.closest("[data-stock-row]");
      var group = el ? el.closest("[data-stock-group]") : null;
      if (el) {
        el.remove();
      }
      if (group && !group.querySelector("[data-stock-row]")) {
        group.remove();
      }
      var ownerPanel = removeStock.closest("[data-stock-panel]");
      if (ownerPanel) {
        toggleStockEmpty(ownerPanel);
      }
      return;
    }
    var trigger = target.closest("[data-generate-selected], [data-generate-all]");
    if (!trigger) {
      return;
    }
    const box = trigger.closest("[data-variant-generate]");
    if (!box) {
      return;
    }
    var fd = new FormData();
    fd.append("projectId", box.getAttribute("data-project") || "");
    fd.append("productId", box.getAttribute("data-product") || "");
    var warehouse = box.querySelector("[data-generate-warehouse]");
    fd.append("warehouseId", warehouse ? warehouse.value : "");
    if (!trigger.hasAttribute("data-generate-all")) {
      box.querySelectorAll('input[type=checkbox][name^="attr:"]:checked').forEach(function(cb) {
        fd.append(cb.name, cb.value);
      });
    }
    variantListOptionValues().forEach(function(raw) {
      fd.append("optionValues", raw);
    });
    setGenerateStatus("");
    fetch(box.getAttribute("data-preview-url") || "", {
      method: "POST",
      headers: { "X-CSRF-Token": box.getAttribute("data-csrf") || "" },
      body: fd
    }).then(function(res) {
      return res.json().catch(function() {
        return null;
      });
    }).then(function(data) {
      if (!data || data.code !== 200) {
        var reason = data && data.message ? data.message : "";
        setGenerateStatus((box.getAttribute("data-msg-failed") || "") + reason);
        return;
      }
      var rows = data.data && data.data.rows || [];
      appendVariantRows(rows);
      if (rows.length) {
        setGenerateStatus((box.getAttribute("data-msg-added") || "").replace("%d", String(rows.length)));
      } else {
        setGenerateStatus(box.getAttribute("data-msg-none") || "");
      }
    }).catch(function() {
      setGenerateStatus(box.getAttribute("data-msg-failed") || "");
    });
  });
  function enhanceStocksRow(tr) {
    var row = stocksRowOf(tr);
    if (!row) {
      return;
    }
    var panel = row.querySelector("[data-stock-panel]");
    if (panel) {
      toggleStockEmpty(panel);
    }
  }
  const runtime = ui;
  if (runtime && runtime.register) {
    runtime.register(function(scope) {
      (scope || global.document).querySelectorAll("[data-variant-row]").forEach(function(tr) {
        if (!runtime.markOnce(tr, "VariantStocks")) {
          return;
        }
        enhanceStocksRow(tr);
      });
    });
  }
  function variantRowsBuilder(_form, _submitter, payload) {
    payload.rows = variantRows();
    return payload;
  }
  ui.writeBase.registerPayloadBuilder("product-variant-rows", variantRowsBuilder);
})(window);
