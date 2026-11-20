// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
(function(global) {
  "use strict";
  var WBUI = global.WBUI || (global.WBUI = {});
  global.WBUI = WBUI;
  WBUI.controls = WBUI.controls || [];
  function init(scope) {
    WBUI.each(WBUI.$$("[data-perm-picker]", scope), function(picker) {
      if (!WBUI.markOnce(picker, "PermPicker")) {
        return;
      }
      var boxes = Array.prototype.slice.call(
        picker.querySelectorAll("[data-perm-picker-item]")
      );
      if (!boxes.length) {
        return;
      }
      var rows = Array.prototype.slice.call(
        picker.querySelectorAll("[data-perm-picker-row]")
      );
      var groups = Array.prototype.slice.call(
        picker.querySelectorAll("[data-perm-picker-group]")
      );
      var searchEl = picker.querySelector("[data-perm-picker-search]");
      var countEl = picker.querySelector("[data-selected-count]");
      var emptyEl = picker.querySelector("[data-perm-picker-empty]");
      function refreshCount() {
        if (!countEl) {
          return;
        }
        var n = 0;
        for (var i = 0; i < boxes.length; i++) {
          if (boxes[i].checked) {
            n++;
          }
        }
        var tpl = countEl.getAttribute("data-selected-template") || "已选 {n} 项";
        countEl.textContent = tpl.replace("{n}", String(n));
      }
      function applyFilter() {
        var query = searchEl ? (searchEl.value || "").trim().toLowerCase() : "";
        var visible = 0;
        rows.forEach(function(row) {
          var text = row.getAttribute("data-perm-picker-text") || row.textContent || "";
          var hit = !query || text.toLowerCase().indexOf(query) >= 0;
          row.hidden = !hit;
          if (hit) {
            visible++;
          }
        });
        groups.forEach(function(group) {
          var any = false;
          var groupRows = group.querySelectorAll("[data-perm-picker-row]");
          for (var i = 0; i < groupRows.length; i++) {
            if (!groupRows[i].hidden) {
              any = true;
              break;
            }
          }
          group.hidden = !any;
        });
        if (emptyEl) {
          emptyEl.hidden = visible > 0;
        }
      }
      boxes.forEach(function(box) {
        box.addEventListener("change", refreshCount);
      });
      var noneBtn = picker.querySelector("[data-perm-picker-none]");
      if (noneBtn) {
        noneBtn.addEventListener("click", function() {
          boxes.forEach(function(box) {
            box.checked = false;
          });
          refreshCount();
        });
      }
      if (searchEl) {
        searchEl.addEventListener("input", applyFilter);
      }
      refreshCount();
      applyFilter();
    });
  }
  WBUI.register(init);
})(window);
