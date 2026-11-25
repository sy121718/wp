// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
(function(global) {
  "use strict";
  var WBUI = global.WBUI || (global.WBUI = {});
  var ROW_HTML = [
    '<div class="transfer-line" data-transfer-line>',
    '  <select class="form-select" data-line-stock></select>',
    '  <input class="form-input" type="number" min="1" step="1" inputmode="numeric" data-line-qty>',
    '  <button type="button" class="btn btn-sm btn-ghost" data-line-remove aria-label="remove">×</button>',
    "</div>"
  ].join("");
  function elementOf(target) {
    return target instanceof Element ? target : null;
  }
  function lineEls(root) {
    var body = root.querySelector("[data-transfer-lines-body]");
    return body ? Array.prototype.slice.call(body.querySelectorAll("[data-transfer-line]")) : [];
  }
  function ensureIndex(root) {
    var name = root.getAttribute("data-transfer-lines-name") || "lines";
    lineEls(root).forEach(function(line, i) {
      var sel = line.querySelector("[data-line-stock]");
      var qty = line.querySelector("[data-line-qty]");
      if (sel) {
        sel.name = name + "[" + i + "].stockId";
      }
      if (qty) {
        qty.name = name + "[" + i + "].quantity";
      }
    });
  }
  function fillOptions(root, options) {
    root._options = options || [];
    lineEls(root).forEach(function(line) {
      var sel = line.querySelector("[data-line-stock]");
      if (!sel) {
        return;
      }
      var select = sel;
      var keep = select.value;
      select.innerHTML = '<option value="">选择货品</option>';
      var cached = root._options;
      cached.forEach(function(o) {
        var opt = document.createElement("option");
        opt.value = o.stockId;
        opt.textContent = (o.name ? o.name + " · " : "") + o.skuCode + "（可售 " + o.availableQuantity + "）";
        if (o.stockId === keep) {
          opt.selected = true;
        }
        select.appendChild(opt);
      });
    });
  }
  function loadOptions(root, warehouseId) {
    if (!warehouseId) {
      fillOptions(root, []);
      return;
    }
    var url = root.getAttribute("data-transfer-options-url");
    if (!url) {
      return;
    }
    var sep = url.indexOf("?") >= 0 ? "&" : "?";
    fetch(url + sep + "warehouseId=" + encodeURIComponent(warehouseId), { credentials: "same-origin" }).then(function(r) {
      return r.json();
    }).then(function(j) {
      var data = Array.isArray(j?.data) ? j.data : [];
      fillOptions(root, data);
      if (!data.length) {
        var empty = root.querySelector("[data-transfer-lines-empty]");
        if (empty) {
          empty.hidden = false;
        }
      }
    }).catch(function() {
      fillOptions(root, []);
      var empty = root.querySelector("[data-transfer-lines-empty]");
      if (empty) {
        empty.hidden = false;
        empty.textContent = "可调货品载入失败，请刷新页面重试";
      }
    });
  }
  function addLine(root) {
    var body = root.querySelector("[data-transfer-lines-body]");
    if (!body) {
      return;
    }
    var wrap = document.createElement("div");
    wrap.innerHTML = ROW_HTML;
    var line = wrap.firstElementChild;
    body.appendChild(line);
    var sel = line.querySelector("[data-line-stock]");
    if (sel && root._options) {
      var select = sel;
      var cached = root._options;
      select.innerHTML = '<option value="">选择货品</option>';
      cached.forEach(function(o) {
        var opt = document.createElement("option");
        opt.value = o.stockId;
        opt.textContent = (o.name ? o.name + " · " : "") + o.skuCode + "（可售 " + o.availableQuantity + "）";
        select.appendChild(opt);
      });
    }
    ensureIndex(root);
  }
  WBUI.register(function(scope) {
    WBUI.$$("[data-transfer-lines]", scope).forEach(function(root) {
      if (!WBUI.markOnce(root, "TransferLines")) {
        return;
      }
      var add = root.querySelector("[data-transfer-line-add]");
      if (add) {
        add.addEventListener("click", function() {
          addLine(root);
        });
      }
      root.addEventListener("click", function(e) {
        var target = elementOf(e.target);
        var rm = target && target.closest ? target.closest("[data-line-remove]") : null;
        if (!rm) {
          return;
        }
        var line = rm.closest("[data-transfer-line]");
        if (line) {
          line.remove();
        }
        if (!lineEls(root).length) {
          addLine(root);
        }
        ensureIndex(root);
      });
      var form = root.closest("form");
      var from = form ? form.querySelector("[data-transfer-from]") : null;
      if (from) {
        var fromEl = from;
        fromEl.addEventListener("change", function() {
          var body = root.querySelector("[data-transfer-lines-body]");
          if (body) {
            body.innerHTML = "";
          }
          var empty = root.querySelector("[data-transfer-lines-empty]");
          if (empty) {
            empty.hidden = true;
          }
          addLine(root);
          loadOptions(root, fromEl.value);
        });
      }
      ensureIndex(root);
    });
  });
})(window);
