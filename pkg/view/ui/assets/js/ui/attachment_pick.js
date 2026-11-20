// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
(function(global) {
  "use strict";
  var WBUI = global.WBUI || (global.WBUI = {});
  function elementOf(target) {
    return target instanceof Element ? target : null;
  }
  function cellsOf(root) {
    var grid = root.querySelector("[data-attach-grid]");
    return grid ? Array.prototype.slice.call(grid.querySelectorAll("[data-attach-cell]")) : [];
  }
  function syncInputs(root) {
    var box = root.querySelector("[data-attach-values]");
    if (!box) {
      return;
    }
    var valuesBox = box;
    var name = valuesBox.getAttribute("data-attach-name") || "attachmentIds";
    valuesBox.innerHTML = "";
    cellsOf(root).forEach(function(cell) {
      var id = cell.getAttribute("data-id");
      if (!id) {
        return;
      }
      var input = document.createElement("input");
      input.type = "hidden";
      input.name = name;
      input.value = id;
      valuesBox.appendChild(input);
    });
  }
  function syncEmpty(root) {
    var empty = root.querySelector("[data-attach-empty]");
    if (empty) {
      empty.hidden = cellsOf(root).length > 0;
    }
  }
  function addCell(root, id, url, label, size) {
    if (cellsOf(root).some(function(c) {
      return c.getAttribute("data-id") === id;
    })) {
      return;
    }
    var grid = root.querySelector("[data-attach-grid]");
    if (!grid) {
      return;
    }
    var cell = document.createElement("figure");
    cell.className = "attach-cell";
    cell.setAttribute("data-attach-cell", "");
    cell.setAttribute("data-id", id);
    var link = document.createElement("a");
    link.href = url || "#";
    link.target = "_blank";
    link.rel = "noopener";
    var isImage = /\.(png|jpe?g|webp|gif|avif|bmp)$/i.test(url || "");
    if (isImage) {
      var img = document.createElement("img");
      img.alt = label || "";
      img.loading = "lazy";
      img.src = url;
      link.appendChild(img);
    } else {
      var tip = document.createElement("span");
      tip.className = "attach-file";
      tip.textContent = label || url || id;
      link.appendChild(tip);
    }
    cell.appendChild(link);
    var meta = document.createElement("figcaption");
    meta.className = "attach-meta";
    meta.textContent = isImage ? label || "" : "";
    if (size) {
      meta.textContent = (meta.textContent ? meta.textContent + " · " : "") + size;
    }
    cell.appendChild(meta);
    var del = document.createElement("button");
    del.type = "button";
    del.className = "btn btn-sm btn-ghost attach-del";
    del.setAttribute("data-attach-remove", "");
    del.setAttribute("aria-label", label ? "移除 " + label : "移除");
    del.textContent = "×";
    cell.appendChild(del);
    grid.appendChild(cell);
  }
  function sizeText(bytes) {
    if (!bytes || bytes <= 0) {
      return "";
    }
    if (bytes < 1024) {
      return bytes + " B";
    }
    if (bytes < 1024 * 1024) {
      return Math.round(bytes / 1024) + " KB";
    }
    return (bytes / 1024 / 1024).toFixed(1) + " MB";
  }
  WBUI.register(function(scope) {
    WBUI.$$("[data-attach-pick]", scope).forEach(function(root) {
      if (!WBUI.markOnce(root, "AttachPick")) {
        return;
      }
      var add = root.querySelector("[data-attach-add]");
      if (add) {
        add.addEventListener("click", function() {
          if (typeof WBUI.openMediaPickerMulti !== "function") {
            return;
          }
          WBUI.openMediaPickerMulti(function(urls, items) {
            var picked = items && items.length ? items : (urls || []).map(function(u) {
              return { url: u };
            });
            picked.forEach(function(it) {
              if (!it || !it.id) {
                return;
              }
              addCell(root, String(it.id), it.url, it.file_name || it.name || "", sizeText(it.file_size));
            });
            syncInputs(root);
            syncEmpty(root);
          }, { fileType: "all" });
        });
      }
      root.addEventListener("click", function(e) {
        var target = elementOf(e.target);
        var del = target && target.closest ? target.closest("[data-attach-remove]") : null;
        if (!del) {
          return;
        }
        var cell = del.closest("[data-attach-cell]");
        if (cell) {
          cell.remove();
        }
        syncInputs(root);
        syncEmpty(root);
      });
      syncEmpty(root);
    });
  });
})(window);
