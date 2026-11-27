// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
import { commit, get, set } from "./base.js";
import { normalizeAssetURL } from "../../core.js";
import { createMediaField } from "./media-field.js";
function mediaControl(ctx, label, path, ctl) {
  createMediaField(ctx, label, path, get(ctx, path), function(url) {
    commit(ctx, path, url);
  });
}
function mediaListControl(ctx, label, path, ctl) {
  var wrap = document.createElement("div");
  wrap.className = "wb-field";
  var caption = document.createElement("label");
  caption.textContent = label;
  wrap.appendChild(caption);
  var stored = get(ctx, path);
  var list = Array.isArray(stored) ? stored : [];
  var box = document.createElement("div");
  box.className = "wb-medialist";
  list.forEach(function(url, idx) {
    var row = document.createElement("div");
    row.className = "wb-medialist-row";
    var img = document.createElement("img");
    img.className = "wb-medialist-thumb";
    img.alt = "";
    img.src = normalizeAssetURL(url) || url;
    var del = document.createElement("button");
    del.type = "button";
    del.className = "wb-btn wb-btn-ghost wb-btn-sm";
    del.textContent = "移除";
    del.addEventListener("click", function() {
      var current = get(ctx, path);
      var next = (Array.isArray(current) ? current : []).slice();
      next.splice(idx, 1);
      commit(ctx, path, next);
      ctx.self.syncInspector();
    });
    row.appendChild(img);
    row.appendChild(del);
    box.appendChild(row);
  });
  var add = document.createElement("button");
  add.type = "button";
  add.className = "wb-btn wb-btn-secondary wb-btn-sm";
  add.textContent = "+ 添加图片";
  add.addEventListener("click", function() {
    ctx.self.openMediaPicker(function(u) {
      var current = get(ctx, path);
      var next = (Array.isArray(current) ? current : []).slice();
      next.push(u);
      commit(ctx, path, next);
      ctx.self.syncInspector();
    });
  });
  box.appendChild(add);
  wrap.appendChild(box);
  ctx.panel.appendChild(wrap);
}
function galleryBlankItem(url) {
  return { url, alt: "", caption: "", link: "", loading: "", fetchPriority: "" };
}
function galleryItemsPanel(ctx, itemsPath) {
  if (!Array.isArray(get(ctx, itemsPath))) set(ctx, itemsPath, []);
  var items = structuredClone(get(ctx, itemsPath));
  var selected = -1;
  var dragFrom = -1;
  function active() {
    return root.isConnected && ctx.self.selectedId === ctx.node.id;
  }
  function save() {
    if (!active()) {
      return;
    }
    commit(ctx, itemsPath, structuredClone(items));
  }
  function reload() {
    ctx.self.syncInspector();
  }
  function pick(onPick) {
    var documentAtOpen = ctx.self.doc;
    var nodeAtOpen = ctx.self.findNode(ctx.node.id);
    function accept(urls) {
      if (!active() || ctx.self.doc !== documentAtOpen || ctx.self.findNode(ctx.node.id) !== nodeAtOpen) {
        return;
      }
      onPick(urls, []);
    }
    if (typeof ctx.self.openMediaPickerMulti === "function") {
      ctx.self.openMediaPickerMulti(function(urls) {
        accept(Array.isArray(urls) ? urls : []);
      });
      return true;
    }
    if (typeof ctx.self.openMediaPicker === "function") {
      ctx.self.openMediaPicker(function(url) {
        accept(url ? [url] : []);
      });
      return true;
    }
    return false;
  }
  function append(urls) {
    var added = 0;
    urls.forEach(function(url) {
      if (!url) {
        return;
      }
      items.push(galleryBlankItem(url));
      added += 1;
    });
    if (!added) {
      return;
    }
    save();
    reload();
  }
  function removeAt(idx) {
    items.splice(idx, 1);
    if (selected === idx) {
      selected = -1;
    } else if (selected > idx) {
      selected -= 1;
    }
    save();
    reload();
  }
  function move(from, to) {
    if (from === to || from < 0 || to < 0 || from >= items.length || to >= items.length) {
      return;
    }
    var moved = items.splice(from, 1)[0];
    items.splice(to, 0, moved);
    if (selected === from) {
      selected = to;
    } else if (from < selected && to >= selected) {
      selected -= 1;
    } else if (from > selected && to <= selected) {
      selected += 1;
    }
    save();
    reload();
  }
  function head() {
    var box = document.createElement("div");
    box.className = "wb-gallery-head";
    var count = document.createElement("span");
    count.className = "wb-gallery-count";
    count.textContent = items.length ? items.length + " 张" : "还没有图片";
    box.appendChild(count);
    if (!items.length) {
      return box;
    }
    var clear = document.createElement("button");
    clear.type = "button";
    clear.className = "wb-gallery-clear";
    clear.title = "清空全部";
    clear.setAttribute("aria-label", "清空全部图片");
    clear.textContent = "🗑";
    var armed = false;
    var timer = 0;
    clear.addEventListener("click", function() {
      if (!armed) {
        armed = true;
        clear.classList.add("is-armed");
        clear.textContent = "确认清空";
        timer = window.setTimeout(function() {
          armed = false;
          clear.classList.remove("is-armed");
          clear.textContent = "🗑";
        }, 3e3);
        return;
      }
      window.clearTimeout(timer);
      items.length = 0;
      selected = -1;
      save();
      reload();
    });
    box.appendChild(clear);
    return box;
  }
  function cell(item, idx) {
    var box = document.createElement("div");
    box.className = "wb-gallery-cell";
    box.setAttribute("data-wb-gallery-idx", String(idx));
    box.setAttribute("role", "button");
    box.setAttribute("tabindex", "0");
    box.setAttribute("aria-label", "第 " + (idx + 1) + " 张" + (item.url ? "" : "（未选择）"));
    if (idx === selected) {
      box.classList.add("is-selected");
    }
    var url = normalizeAssetURL(item.url || "");
    if (url) {
      var img = document.createElement("img");
      img.src = url;
      img.alt = "";
      img.loading = "lazy";
      img.draggable = false;
      box.appendChild(img);
      box.draggable = true;
    } else {
      box.classList.add("is-empty");
      var blank = document.createElement("span");
      blank.className = "wb-gallery-ph";
      blank.textContent = "未选择";
      box.appendChild(blank);
    }
    var badge = document.createElement("span");
    badge.className = "wb-gallery-idx";
    badge.textContent = String(idx + 1);
    box.appendChild(badge);
    var del = document.createElement("button");
    del.type = "button";
    del.className = "wb-gallery-del";
    del.textContent = "✕";
    del.title = "删除这张";
    del.setAttribute("aria-label", "删除第 " + (idx + 1) + " 张");
    del.addEventListener("click", function(ev) {
      ev.stopPropagation();
      removeAt(idx);
    });
    box.appendChild(del);
    box.addEventListener("click", function() {
      selected = selected === idx ? -1 : idx;
      render();
    });
    box.addEventListener("keydown", function(ev) {
      if (ev.key === "Enter" || ev.key === " ") {
        ev.preventDefault();
        selected = selected === idx ? -1 : idx;
        render();
      }
    });
    box.addEventListener("dragstart", function(ev) {
      dragFrom = idx;
      box.classList.add("is-dragging");
      if (ev.dataTransfer) {
        ev.dataTransfer.effectAllowed = "move";
        ev.dataTransfer.setData("text/plain", String(idx));
      }
    });
    box.addEventListener("dragend", function() {
      dragFrom = -1;
      clearDragMarks();
    });
    box.addEventListener("dragover", function(ev) {
      if (dragFrom < 0 || dragFrom === idx) {
        return;
      }
      ev.preventDefault();
      box.classList.add("is-droptarget");
      if (ev.dataTransfer) {
        ev.dataTransfer.dropEffect = "move";
      }
    });
    box.addEventListener("dragleave", function() {
      box.classList.remove("is-droptarget");
    });
    box.addEventListener("drop", function(ev) {
      ev.preventDefault();
      var from = dragFrom;
      clearDragMarks();
      dragFrom = -1;
      if (from >= 0) {
        move(from, idx);
      }
    });
    return box;
  }
  function clearDragMarks() {
    root.querySelectorAll(".wb-gallery-cell").forEach(function(el) {
      el.classList.remove("is-dragging", "is-droptarget");
    });
  }
  function addCell() {
    var btn = document.createElement("button");
    btn.type = "button";
    btn.className = "wb-gallery-addcell";
    btn.title = "从媒体库选择图片";
    btn.setAttribute("aria-label", "从媒体库添加图片");
    btn.textContent = "＋";
    btn.addEventListener("click", function() {
      pick(function(urls) {
        append(urls);
      });
    });
    return btn;
  }
  function grid() {
    var box = document.createElement("div");
    box.className = "wb-gallery-grid";
    items.forEach(function(item, idx) {
      box.appendChild(cell(item, idx));
    });
    box.appendChild(addCell());
    return box;
  }
  function empty() {
    var btn = document.createElement("button");
    btn.type = "button";
    btn.className = "wb-gallery-empty";
    btn.textContent = "从媒体库选择图片";
    btn.addEventListener("click", function() {
      pick(function(urls) {
        append(urls);
      });
    });
    return btn;
  }
  function detailRow(labelText) {
    var row = document.createElement("label");
    row.className = "wb-gallery-drow";
    var cap = document.createElement("span");
    cap.className = "wb-gallery-dlabel";
    cap.textContent = labelText;
    row.appendChild(cap);
    return row;
  }
  function detailInput(labelText, type, value, placeholder, onEdit) {
    var row = detailRow(labelText);
    var input = document.createElement("input");
    input.type = type;
    input.value = value;
    input.placeholder = placeholder;
    if (labelText === "替代文字") {
      input.maxLength = 200;
    }
    input.addEventListener("change", function() {
      onEdit(input.value);
    });
    row.appendChild(input);
    return row;
  }
  function detailSelect(labelText, options, current, onEdit) {
    var row = detailRow(labelText);
    var sel = document.createElement("select");
    sel.className = "wb-unit-select";
    sel.setAttribute("data-wb-native", "");
    options.forEach(function(o) {
      var opt = document.createElement("option");
      opt.value = o[0];
      opt.textContent = o[1];
      if (current === o[0]) {
        opt.selected = true;
      }
      sel.appendChild(opt);
    });
    sel.addEventListener("change", function() {
      onEdit(sel.value);
    });
    row.appendChild(sel);
    return row;
  }
  function detail(item, idx) {
    var box = document.createElement("div");
    box.className = "wb-gallery-detail";
    if (!item.url) {
      var pickRow = document.createElement("div");
      pickRow.className = "wb-gallery-drow";
      var pickBtn = document.createElement("button");
      pickBtn.type = "button";
      pickBtn.className = "wb-btn wb-btn-secondary wb-btn-sm";
      pickBtn.textContent = "选择图片";
      pickBtn.addEventListener("click", function() {
        pick(function(urls) {
          if (!urls.length) {
            return;
          }
          item.url = urls[0];
          save();
          reload();
        });
      });
      pickRow.appendChild(pickBtn);
      box.appendChild(pickRow);
    }
    box.appendChild(detailInput("替代文字", "text", item.alt || "", "给读屏与搜索用的一句话", function(v) {
      item.alt = v;
      save();
    }));
    box.appendChild(detailInput("说明文字", "text", item.caption || "", "显示在图下方的说明", function(v) {
      item.caption = v;
      save();
    }));
    box.appendChild(detailInput("链接", "url", item.link || "", "https://", function(v) {
      item.link = v;
      save();
    }));
    box.appendChild(detailSelect("加载策略", [["", "继承组件"], ["on", "懒加载"], ["off", "立即加载"]], item.loading || "", function(v) {
      item.loading = v;
      save();
    }));
    box.appendChild(detailSelect("优先级", [["", "自动"], ["high", "高优先"], ["low", "低优先"]], item.fetchPriority || "", function(v) {
      item.fetchPriority = v;
      save();
    }));
    var rm = document.createElement("button");
    rm.type = "button";
    rm.className = "wb-btn wb-btn-ghost wb-btn-sm wb-gallery-remove";
    rm.textContent = "移除这张";
    rm.addEventListener("click", function() {
      removeAt(idx);
    });
    box.appendChild(rm);
    return box;
  }
  var root = document.createElement("div");
  root.className = "wb-gallery-panel";
  ctx.panel.appendChild(root);
  function render() {
    root.textContent = "";
    root.appendChild(head());
    root.appendChild(items.length ? grid() : empty());
    if (selected >= 0 && items[selected]) {
      root.appendChild(detail(items[selected], selected));
    }
  }
  render();
}
function carouselFirstEagerControl(ctx) {
  var label = document.createElement("label");
  label.className = "wb-field wb-field-check";
  var box = document.createElement("input");
  box.type = "checkbox";
  box.checked = !get(ctx, "props.carousel.firstEagerOff");
  box.addEventListener("change", function() {
    var existing = get(ctx, "props.carousel");
    var c = existing && typeof existing === "object" ? existing : {};
    c.firstEagerOff = !box.checked;
    commit(ctx, "props.carousel", c);
  });
  var txt = document.createElement("span");
  txt.textContent = "首图优先加载（LCP）";
  label.appendChild(box);
  label.appendChild(txt);
  ctx.panel.appendChild(label);
}
export {
  carouselFirstEagerControl,
  galleryItemsPanel,
  mediaControl,
  mediaListControl
};
