// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
(function(global) {
  "use strict";
  var WBUI = global.WBUI || (global.WBUI = {});
  global.WBUI = WBUI;
  WBUI.controls = WBUI.controls || [];
  function init(scope) {
    WBUI.each(WBUI.$$("[data-perm-tree]", scope), function(tree) {
      if (!WBUI.markOnce(tree, "PermTree")) {
        return;
      }
      var form = tree.closest("form");
      if (!form) {
        return;
      }
      var rows = Array.prototype.slice.call(tree.querySelectorAll("[data-perm-row]"));
      var boxes = Array.prototype.slice.call(tree.querySelectorAll("[data-perm-node]"));
      if (!boxes.length) {
        return;
      }
      var boxById = /* @__PURE__ */ Object.create(null);
      var rowById = /* @__PURE__ */ Object.create(null);
      var childBoxes = /* @__PURE__ */ Object.create(null);
      boxes.forEach(function(box) {
        var id = box.getAttribute("data-id");
        var parent = box.getAttribute("data-parent");
        boxById[id] = box;
        (childBoxes[parent] = childBoxes[parent] || []).push(box);
      });
      rows.forEach(function(row) {
        rowById[row.getAttribute("data-perm-row")] = row;
      });
      function checkAncestors(box) {
        var parent = box.getAttribute("data-parent");
        while (parent && parent !== "0" && boxById[parent]) {
          if (!boxById[parent].disabled) {
            boxById[parent].checked = true;
          }
          parent = boxById[parent].getAttribute("data-parent");
        }
      }
      function uncheckSubtree(box) {
        if (box.disabled) {
          return;
        }
        box.checked = false;
        (childBoxes[box.getAttribute("data-id")] || []).forEach(uncheckSubtree);
      }
      function refreshPartial() {
        rows.forEach(function(row) {
          row.removeAttribute("data-partial");
        });
        rows.slice().sort(function(a, b) {
          return Number(b.getAttribute("data-depth")) - Number(a.getAttribute("data-depth"));
        }).forEach(function(row) {
          var box = row.querySelector("[data-perm-node]");
          if (!box || !box.checked) {
            return;
          }
          var kids = childBoxes[box.getAttribute("data-id")] || [];
          if (!kids.length) {
            return;
          }
          for (var i = 0; i < kids.length; i++) {
            if (!kids[i].checked) {
              row.setAttribute("data-partial", "1");
              return;
            }
          }
        });
        refreshCount();
      }
      var collapsed = /* @__PURE__ */ Object.create(null);
      var searchEl = form.querySelector("[data-perm-search]");
      var countEl = form.querySelector("[data-selected-count]");
      function refreshCount() {
        if (!countEl) {
          return;
        }
        var n = 0;
        boxes.forEach(function(box) {
          if (box.checked && !box.disabled) {
            n++;
          }
        });
        var tpl = countEl.getAttribute("data-selected-template") || "已选 {n} 项";
        countEl.textContent = tpl.replace("{n}", String(n));
      }
      function applyVisibility() {
        rows.forEach(function(row) {
          row.hidden = false;
        });
        var query = searchEl ? (searchEl.value || "").trim().toLowerCase() : "";
        if (query) {
          var keep = /* @__PURE__ */ Object.create(null);
          rows.forEach(function(row) {
            if (row.textContent.toLowerCase().indexOf(query) < 0) {
              return;
            }
            keep[row.getAttribute("data-perm-row")] = true;
            var parent = row.getAttribute("data-parent");
            while (parent && parent !== "0" && rowById[parent]) {
              keep[parent] = true;
              parent = rowById[parent].getAttribute("data-parent");
            }
          });
          rows.forEach(function(row) {
            row.hidden = !keep[row.getAttribute("data-perm-row")];
          });
          return;
        }
        rows.forEach(function(row, i) {
          if (!collapsed[row.getAttribute("data-perm-row")]) {
            return;
          }
          var depth = Number(row.getAttribute("data-depth"));
          for (var j = i + 1; j < rows.length; j++) {
            if (Number(rows[j].getAttribute("data-depth")) <= depth) {
              break;
            }
            rows[j].hidden = true;
          }
        });
      }
      boxes.forEach(function(box) {
        box.addEventListener("change", function() {
          if (box.checked) {
            checkAncestors(box);
          } else {
            uncheckSubtree(box);
          }
          refreshPartial();
        });
      });
      tree.addEventListener("click", function(e) {
        var target = e.target instanceof Element ? e.target : null;
        var btn = target && target.closest ? target.closest("[data-perm-toggle]") : null;
        if (!btn) {
          return;
        }
        var row = btn.closest("[data-perm-row]");
        if (!row) {
          return;
        }
        var id = row.getAttribute("data-perm-row");
        collapsed[id] = !collapsed[id];
        row.classList.toggle("is-collapsed", !!collapsed[id]);
        btn.setAttribute("aria-expanded", collapsed[id] ? "false" : "true");
        applyVisibility();
      });
      function setAll(checked) {
        boxes.forEach(function(box) {
          if (!box.disabled) {
            box.checked = checked;
          }
        });
        refreshPartial();
      }
      function collapseAll(on) {
        collapsed = /* @__PURE__ */ Object.create(null);
        rows.forEach(function(row) {
          var btn = row.querySelector("[data-perm-toggle]");
          if (!btn) {
            return;
          }
          var id = row.getAttribute("data-perm-row");
          collapsed[id] = on;
          row.classList.toggle("is-collapsed", on);
          btn.setAttribute("aria-expanded", on ? "false" : "true");
        });
        applyVisibility();
      }
      [
        ["[data-perm-all]", function() {
          setAll(true);
        }],
        ["[data-perm-none]", function() {
          setAll(false);
        }],
        ["[data-perm-expand]", function() {
          collapseAll(false);
        }],
        ["[data-perm-collapse]", function() {
          collapseAll(true);
        }]
      ].forEach(function(pair) {
        WBUI.each(WBUI.$$(pair[0], form), function(el) {
          el.addEventListener("click", pair[1]);
        });
      });
      if (searchEl) {
        searchEl.addEventListener("input", applyVisibility);
      }
      var topDepth = null;
      rows.forEach(function(row) {
        var d = Number(row.getAttribute("data-depth"));
        if (isNaN(d)) {
          return;
        }
        if (topDepth === null || d < topDepth) {
          topDepth = d;
        }
      });
      rows.forEach(function(row) {
        if (topDepth === null || Number(row.getAttribute("data-depth")) !== topDepth) {
          return;
        }
        var btn = row.querySelector("[data-perm-toggle]");
        if (!btn) {
          return;
        }
        var id = row.getAttribute("data-perm-row");
        collapsed[id] = true;
        row.classList.add("is-collapsed");
        btn.setAttribute("aria-expanded", "false");
      });
      applyVisibility();
      refreshPartial();
    });
  }
  WBUI.register(init);
})(window);
