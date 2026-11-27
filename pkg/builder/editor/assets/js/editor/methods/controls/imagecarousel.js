// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
import { commit, get, set, heading } from "./base.js";
import { normalizeAssetURL } from "../../core.js";
function carouselItemPanel(ctx, opts) {
  if (!Array.isArray(get(ctx, opts.itemsPath))) set(ctx, opts.itemsPath, []);
  var items = get(ctx, opts.itemsPath);
  var unit = opts.unit || "张";
  var emptyLabel = opts.emptyLabel || "从媒体库选择图片";
  var selected = -1;
  var dragFrom = -1;
  function save() {
    commit(ctx, opts.itemsPath, items);
  }
  function reload() {
    ctx.self.syncInspector();
  }
  function pick(onPick) {
    if (typeof ctx.self.openMediaPickerMulti === "function") {
      ctx.self.openMediaPickerMulti(function(urls) {
        onPick(Array.isArray(urls) ? urls : []);
      });
      return true;
    }
    if (typeof ctx.self.openMediaPicker === "function") {
      ctx.self.openMediaPicker(function(url) {
        onPick(url ? [url] : []);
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
      items.push(opts.blank(url));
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
  function clearDragMarks() {
    root.querySelectorAll(".wb-gallery-cell").forEach(function(el) {
      el.classList.remove("is-dragging", "is-droptarget");
    });
  }
  function head() {
    var box = document.createElement("div");
    box.className = "wb-gallery-head";
    var count = document.createElement("span");
    count.className = "wb-gallery-count";
    count.textContent = items.length ? items.length + " " + unit : "还没有内容";
    box.appendChild(count);
    if (!items.length) {
      return box;
    }
    var clear = document.createElement("button");
    clear.type = "button";
    clear.className = "wb-gallery-clear";
    clear.title = "清空全部";
    clear.setAttribute("aria-label", "清空全部条目");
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
    var face = opts.face(item, idx);
    var box = document.createElement("div");
    box.className = "wb-gallery-cell";
    if (face.tone) {
      face.tone.split(" ").forEach(function(cls) {
        if (cls) {
          box.classList.add(cls);
        }
      });
    }
    box.setAttribute("data-wb-carousel-idx", String(idx));
    box.setAttribute("role", "button");
    box.setAttribute("tabindex", "0");
    box.setAttribute("aria-label", "第 " + (idx + 1) + " 项：" + face.text);
    if (idx === selected) {
      box.classList.add("is-selected");
    }
    var url = face.img ? normalizeAssetURL(face.img) : "";
    if (url) {
      var img = document.createElement("img");
      img.src = url;
      img.alt = "";
      img.loading = "lazy";
      img.draggable = false;
      box.appendChild(img);
    } else {
      var body = document.createElement("span");
      body.className = "wb-gallery-ph";
      body.textContent = face.text || "未命名";
      box.appendChild(body);
      if (face.sub) {
        var sub = document.createElement("span");
        sub.className = "wb-gallery-ph wb-carousel-cell-sub";
        sub.textContent = face.sub;
        box.appendChild(sub);
      }
    }
    var badge = document.createElement("span");
    badge.className = "wb-gallery-idx";
    badge.textContent = String(idx + 1);
    box.appendChild(badge);
    var del = document.createElement("button");
    del.type = "button";
    del.className = "wb-gallery-del";
    del.textContent = "✕";
    del.title = "删除这一项";
    del.setAttribute("aria-label", "删除第 " + (idx + 1) + " 项");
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
    box.draggable = true;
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
  function addCell() {
    var btn = document.createElement("button");
    btn.type = "button";
    btn.className = "wb-gallery-addcell";
    btn.title = emptyLabel;
    btn.setAttribute("aria-label", emptyLabel);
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
    btn.textContent = emptyLabel;
    btn.addEventListener("click", function() {
      pick(function(urls) {
        append(urls);
      });
    });
    return btn;
  }
  var root = document.createElement("div");
  root.className = "wb-gallery-panel";
  ctx.panel.appendChild(root);
  function redraw() {
    render();
  }
  function render() {
    root.textContent = "";
    root.appendChild(head());
    root.appendChild(items.length ? grid() : empty());
    if (opts.extra) {
      root.appendChild(opts.extra({
        save,
        redraw,
        reload,
        remove: function() {
          removeAt(selected);
        },
        append: function(item2) {
          items.push(item2);
          save();
          reload();
        }
      }));
    }
    var pickIdx = selected;
    var item = selected >= 0 ? items[selected] : void 0;
    if (item) {
      root.appendChild(opts.detail(item, pickIdx, {
        save,
        redraw,
        reload,
        remove: function() {
          removeAt(pickIdx);
        }
      }));
    }
  }
  render();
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
  input.addEventListener("change", function() {
    onEdit(input.value);
  });
  row.appendChild(input);
  return row;
}
function detailTextarea(labelText, value, placeholder, rows, onEdit) {
  var row = detailRow(labelText);
  var area = document.createElement("textarea");
  area.value = value;
  area.placeholder = placeholder;
  area.rows = rows;
  area.className = "wb-carousel-textarea";
  area.addEventListener("change", function() {
    onEdit(area.value);
  });
  row.appendChild(area);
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
function detailRange(labelText, value, onEdit) {
  var row = detailRow(labelText);
  var wrap = document.createElement("div");
  wrap.className = "wb-carousel-range";
  var input = document.createElement("input");
  input.type = "range";
  input.min = "0";
  input.max = "100";
  input.step = "5";
  input.value = String(value);
  var out = document.createElement("span");
  out.className = "wb-carousel-range-value";
  out.textContent = String(value);
  input.addEventListener("input", function() {
    out.textContent = input.value;
  });
  input.addEventListener("change", function() {
    onEdit(parseInt(input.value, 10) || 0);
  });
  wrap.appendChild(input);
  wrap.appendChild(out);
  row.appendChild(wrap);
  return row;
}
function detailInputWithButton(labelText, type, value, placeholder, buttonText, onEdit, onClick) {
  var row = detailRow(labelText);
  var input = document.createElement("input");
  input.type = type;
  input.value = value;
  input.placeholder = placeholder;
  input.addEventListener("change", function() {
    onEdit(input.value);
  });
  row.appendChild(input);
  var btn = document.createElement("button");
  btn.type = "button";
  btn.className = "wb-btn wb-btn-secondary wb-btn-sm wb-carousel-pick";
  btn.textContent = buttonText;
  btn.addEventListener("click", onClick);
  row.appendChild(btn);
  return row;
}
function pickOneImage(ctx, onPick) {
  if (typeof ctx.self.openMediaPickerMulti === "function") {
    ctx.self.openMediaPickerMulti(function(urls) {
      var first = Array.isArray(urls) && urls.length ? urls[0] : "";
      if (first) {
        onPick(first);
      }
    });
    return;
  }
  if (typeof ctx.self.openMediaPicker === "function") {
    ctx.self.openMediaPicker(function(url) {
      if (url) {
        onPick(url);
      }
    });
  }
}
function pickImageButton(ctx, labelText, onPick) {
  var row = detailRow(labelText);
  var btn = document.createElement("button");
  btn.type = "button";
  btn.className = "wb-btn wb-btn-secondary wb-btn-sm";
  btn.textContent = "选择图片";
  btn.addEventListener("click", function() {
    pickOneImage(ctx, onPick);
  });
  row.appendChild(btn);
  return row;
}
function blankImageItem(url) {
  return { url, alt: "", title: "", subtitle: "", link: "", linkTarget: "", buttonText: "" };
}
function imagecarouselPanel(ctx) {
  heading(ctx, "图片列表");
  carouselItemPanel(ctx, {
    itemsPath: "props.items",
    unit: "张",
    emptyLabel: "从媒体库选择图片",
    blank: blankImageItem,
    face: function(item) {
      return {
        text: item.title || item.alt || (item.url ? "已选图片" : "未选择"),
        img: item.url || "",
        tone: item.url ? "" : "is-empty"
      };
    },
    detail: function(item, idx, api) {
      var box = document.createElement("div");
      box.className = "wb-gallery-detail";
      box.appendChild(detailInputWithButton(
        "图片地址",
        "url",
        item.url || "",
        "https://",
        "选图",
        function(v) {
          item.url = v;
          api.save();
          api.reload();
        },
        function() {
          pickOneImage(ctx, function(url) {
            item.url = url;
            api.save();
            api.reload();
          });
        }
      ));
      box.appendChild(detailInput("替代文字", "text", item.alt || "", "给读屏与搜索用的一句话", function(v) {
        item.alt = v;
        api.save();
      }));
      box.appendChild(detailInput("标题", "text", item.title || "", "图上的主标题", function(v) {
        item.title = v;
        api.save();
      }));
      box.appendChild(detailInput("副标题", "text", item.subtitle || "", "标题下方的一行小字", function(v) {
        item.subtitle = v;
        api.save();
      }));
      box.appendChild(detailInput("链接", "url", item.link || "", "https://", function(v) {
        item.link = v;
        api.save();
      }));
      box.appendChild(detailSelect("打开方式", [["", "当前窗口"], ["_blank", "新窗口"]], item.linkTarget || "", function(v) {
        item.linkTarget = v;
        api.save();
      }));
      box.appendChild(detailInput("按钮文字", "text", item.buttonText || "", "留空则不显示按钮", function(v) {
        item.buttonText = v;
        api.save();
      }));
      var rm = document.createElement("button");
      rm.type = "button";
      rm.className = "wb-btn wb-btn-ghost wb-btn-sm wb-gallery-remove";
      rm.textContent = "移除这一项";
      rm.addEventListener("click", function() {
        api.remove();
      });
      box.appendChild(rm);
      return box;
    }
  });
}
export {
  carouselItemPanel,
  detailInput,
  detailInputWithButton,
  detailRange,
  detailRow,
  detailSelect,
  detailTextarea,
  imagecarouselPanel,
  pickImageButton,
  pickOneImage
};
