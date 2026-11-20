// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
(function(global) {
  "use strict";
  var WBUI = global.WBUI || (global.WBUI = {});
  global.WBUI = WBUI;
  WBUI.controls = WBUI.controls || [];
  function init(scope) {
    WBUI.each(WBUI.$$("[data-tree-table]", scope), function(table) {
      if (!WBUI.markOnce(table, "TreeTable")) {
        return;
      }
      var rows = Array.prototype.slice.call(table.querySelectorAll("[data-tree-id]"));
      if (!rows.length) {
        return;
      }
      function depthOf(row) {
        return Number(row.getAttribute("data-tree-depth")) || 0;
      }
      function idOf(row) {
        return row.getAttribute("data-tree-id");
      }
      var collapsed = /* @__PURE__ */ Object.create(null);
      rows.forEach(function(row) {
        var btn = row.querySelector("[data-tree-toggle]");
        if (btn && btn.getAttribute("aria-expanded") === "false") {
          collapsed[idOf(row)] = true;
        }
      });
      function uncheckRow(row) {
        WBUI.each(row.querySelectorAll('input[type="checkbox"]'), function(box) {
          if (!box.checked || box.disabled) {
            return;
          }
          box.checked = false;
          box.dispatchEvent(new Event("change", { bubbles: true }));
        });
      }
      function apply() {
        var hidden = /* @__PURE__ */ Object.create(null);
        rows.forEach(function(row, i) {
          if (!collapsed[idOf(row)]) {
            return;
          }
          var depth = depthOf(row);
          for (var j = i + 1; j < rows.length; j++) {
            if (depthOf(rows[j]) <= depth) {
              break;
            }
            hidden[idOf(rows[j])] = true;
          }
        });
        rows.forEach(function(row) {
          var hide = !!hidden[idOf(row)];
          if (hide && !row.hidden) {
            uncheckRow(row);
          }
          row.hidden = hide;
        });
      }
      function setCollapsed(row, on) {
        var btn = row.querySelector("[data-tree-toggle]");
        if (!btn) {
          return;
        }
        collapsed[idOf(row)] = on;
        btn.setAttribute("aria-expanded", on ? "false" : "true");
        row.classList.toggle("is-collapsed", on);
      }
      table.addEventListener("click", function(e) {
        var target = e.target instanceof Element ? e.target : null;
        var btn = target && target.closest ? target.closest("[data-tree-toggle]") : null;
        if (!btn) {
          return;
        }
        var row = btn.closest("[data-tree-id]");
        if (!row) {
          return;
        }
        setCollapsed(row, !collapsed[idOf(row)]);
        apply();
      });
      [["[data-tree-expand-all]", false], ["[data-tree-collapse-all]", true]].forEach(function(pair) {
        WBUI.each(WBUI.$$(pair[0], document), function(el) {
          if (!WBUI.markOnce(el, "TreeTableAll")) {
            return;
          }
          el.addEventListener("click", function() {
            rows.forEach(function(row) {
              setCollapsed(row, pair[1]);
            });
            apply();
          });
        });
      });
      apply();
    });
  }
  WBUI.register(init);
})(window);
