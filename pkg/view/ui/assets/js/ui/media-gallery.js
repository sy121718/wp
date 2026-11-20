// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
(function(global) {
  "use strict";
  var WBUI = global.WBUI || (global.WBUI = {});
  function lines(value) {
    return String(value || "").split("\n").map(function(s) {
      return s.trim();
    }).filter(Boolean);
  }
  function itemsOf(root) {
    var values = root.querySelector("[data-gallery-values]");
    var alts = root.querySelector("[data-gallery-alts]");
    var urls = lines(values ? values.value : "");
    var altList = String(alts ? alts.value : "").split("\n");
    return urls.map(function(url, i) {
      return { url, alt: altList[i] || "" };
    });
  }
  function writeItems(root, items) {
    var values = root.querySelector("[data-gallery-values]");
    var alts = root.querySelector("[data-gallery-alts]");
    if (values) {
      values.value = items.map(function(it) {
        return it.url;
      }).join("\n");
    }
    if (alts) {
      alts.value = items.map(function(it) {
        return it.alt || "";
      }).join("\n");
    }
  }
  function appendAddBox(root, grid) {
    var existing = root.querySelector("[data-gallery-addbox]");
    var box = existing;
    if (!box) {
      box = document.createElement("button");
      box.type = "button";
      box.className = "media-gallery-addbox";
      box.setAttribute("data-gallery-addbox", "");
      box.textContent = "＋";
    }
    grid.appendChild(box);
  }
  function render(root) {
    var grid = root.querySelector("[data-gallery-grid]");
    var empty = root.querySelector("[data-gallery-empty]");
    if (!grid) {
      return;
    }
    var gridEl = grid;
    var items = itemsOf(root);
    grid.innerHTML = "";
    if (empty) {
      empty.hidden = items.length > 0;
    }
    items.forEach(function(item, index) {
      var cell = document.createElement("figure");
      cell.className = "media-gallery-cell";
      cell.setAttribute("data-gallery-url", item.url);
      var handle = document.createElement("span");
      handle.className = "media-gallery-handle";
      handle.setAttribute("data-gallery-drag", "");
      handle.setAttribute("title", "拖动排序");
      handle.setAttribute("aria-hidden", "true");
      handle.textContent = "⠿";
      cell.appendChild(handle);
      var img = document.createElement("img");
      img.alt = item.alt || "";
      img.loading = "lazy";
      img.src = item.url;
      cell.appendChild(img);
      var alt = document.createElement("input");
      alt.type = "text";
      alt.className = "form-input media-gallery-alt";
      alt.value = item.alt || "";
      alt.setAttribute("data-gallery-alt", "");
      alt.addEventListener("input", function() {
        var all = itemsOf(root);
        if (all[index]) {
          all[index].alt = alt.value;
          writeItems(root, all);
        }
      });
      cell.appendChild(alt);
      var row = document.createElement("div");
      row.className = "media-gallery-cell-actions";
      var left = document.createElement("button");
      left.type = "button";
      left.className = "btn btn-sm";
      left.textContent = "←";
      left.setAttribute("aria-label", "前移一位");
      left.addEventListener("click", function() {
        moveCell(cell, -1);
      });
      row.appendChild(left);
      var right = document.createElement("button");
      right.type = "button";
      right.className = "btn btn-sm";
      right.textContent = "→";
      right.setAttribute("aria-label", "后移一位");
      right.addEventListener("click", function() {
        moveCell(cell, 1);
      });
      row.appendChild(right);
      var del = document.createElement("button");
      del.type = "button";
      del.className = "btn btn-sm media-gallery-del";
      del.textContent = "移除";
      del.addEventListener("click", function() {
        cell.remove();
        syncFromDOM(root);
        render(root);
      });
      row.appendChild(del);
      cell.appendChild(row);
      attachDrag(root, cell);
      gridEl.appendChild(cell);
    });
    appendAddBox(root, grid);
  }
  function syncFromDOM(root) {
    var cells = Array.prototype.slice.call(root.querySelectorAll(".media-gallery-cell"));
    var items = cells.map(function(cell) {
      var alt = cell.querySelector("[data-gallery-alt]");
      return { url: cell.getAttribute("data-gallery-url") || "", alt: alt ? alt.value : "" };
    });
    writeItems(root, items);
    var empty = root.querySelector("[data-gallery-empty]");
    if (empty) {
      empty.hidden = items.length > 0;
    }
  }
  function moveCell(cell, delta) {
    var root = cell.closest ? cell.closest("[data-media-gallery]") : null;
    if (!root) {
      return;
    }
    if (delta < 0 && cell.previousElementSibling) {
      cell.parentNode.insertBefore(cell, cell.previousElementSibling);
    } else if (delta > 0 && cell.nextElementSibling) {
      cell.parentNode.insertBefore(cell.nextElementSibling, cell);
    }
    syncFromDOM(root);
  }
  function nearestCell(root, x, y) {
    var cells = Array.prototype.slice.call(root.querySelectorAll(".media-gallery-cell"));
    var best = null;
    var bestDist = Infinity;
    cells.forEach(function(cell) {
      var r = cell.getBoundingClientRect();
      var dx = Math.max(r.left - x, 0, x - r.right);
      var dy = Math.max(r.top - y, 0, y - r.bottom);
      var d = dx * dx + dy * dy;
      if (d < bestDist) {
        bestDist = d;
        best = cell;
      }
    });
    return best;
  }
  function attachDrag(root, cell) {
    var handle = cell.querySelector("[data-gallery-drag]");
    if (!handle || !handle.setPointerCapture) {
      return;
    }
    var dragHandle = handle;
    handle.addEventListener("pointerdown", function(e) {
      e.preventDefault();
      try {
        dragHandle.setPointerCapture(e.pointerId);
      } catch (err) {
      }
      cell.classList.add("is-dragging");
      var onMove = function(ev) {
        var target = nearestCell(root, ev.clientX, ev.clientY);
        if (!target || target === cell) {
          return;
        }
        var rect = target.getBoundingClientRect();
        if (ev.clientX < rect.left + rect.width / 2) {
          target.parentNode.insertBefore(cell, target);
        } else {
          target.parentNode.insertBefore(cell, target.nextElementSibling);
        }
      };
      var onUp = function() {
        dragHandle.removeEventListener("pointermove", onMove);
        dragHandle.removeEventListener("pointerup", onUp);
        dragHandle.removeEventListener("pointercancel", onUp);
        cell.classList.remove("is-dragging");
        syncFromDOM(root);
      };
      dragHandle.addEventListener("pointermove", onMove);
      dragHandle.addEventListener("pointerup", onUp);
      dragHandle.addEventListener("pointercancel", onUp);
    });
  }
  WBUI.register(function(scope) {
    WBUI.$$("[data-media-gallery]", scope).forEach(function(root) {
      if (!WBUI.markOnce(root, "MediaGallery")) {
        return;
      }
      render(root);
      var addTo = function() {
        if (typeof WBUI.openMediaPickerMulti !== "function") {
          return;
        }
        WBUI.openMediaPickerMulti(function(urls) {
          var items = itemsOf(root);
          (urls || []).forEach(function(url) {
            var dup = items.some(function(it) {
              return it.url === url;
            });
            if (!dup) {
              items.push({ url, alt: "" });
            }
          });
          writeItems(root, items);
          render(root);
        });
      };
      root.addEventListener("click", function(e) {
        var t = e.target instanceof Element ? e.target : null;
        if (!t) {
          return;
        }
        if (t.closest("[data-gallery-addbox]")) {
          addTo();
        }
      });
    });
  });
})(window);
