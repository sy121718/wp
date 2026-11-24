// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
(function(global) {
  "use strict";
  var WBUI = global.WBUI || (global.WBUI = {});
  global.WBUI = WBUI;
  WBUI.controls = WBUI.controls || [];
  function srcOf(value) {
    var v = String(value == null ? "" : value).trim();
    if (!v) {
      return "";
    }
    if (/^https?:\/\//i.test(v) || v.charAt(0) === "/" || /^data:/i.test(v)) {
      return v;
    }
    return "";
  }
  function renderPreview(root) {
    var input = root.querySelector("[data-media-input]");
    var img = root.querySelector("[data-media-img]");
    var tip = root.querySelector("[data-media-tip]");
    var urlText = root.querySelector("[data-media-url]");
    var clear = root.querySelector("[data-media-clear]");
    var value = input ? String(input.value || "").trim() : "";
    var src = srcOf(value);
    if (img) {
      if (src) {
        img.src = src;
        img.hidden = false;
      } else {
        img.removeAttribute("src");
        img.hidden = true;
      }
    }
    if (tip) {
      tip.hidden = !!src;
    }
    if (urlText) {
      urlText.textContent = value;
      urlText.hidden = !value;
    }
    if (clear) {
      clear.hidden = !value;
    }
    root.classList.toggle("is-filled", !!src);
  }
  function applyValue(root, value, item) {
    var input = root.querySelector("[data-media-input]");
    if (!input) {
      return;
    }
    input.value = value;
    var alt = root.closest("[data-media-with-alt]")?.querySelector("[data-media-alt]");
    if (alt) {
      var extra;
      try {
        extra = JSON.parse(item?.extra_info || "{}");
      } catch (_) {
        extra = null;
      }
      alt.value = typeof extra?.alt === "string" ? extra.alt : "";
      alt.dispatchEvent(new Event("input", { bubbles: true }));
    }
    renderPreview(root);
    input.dispatchEvent(new Event("input", { bubbles: true }));
    input.dispatchEvent(new Event("change", { bubbles: true }));
  }
  var modal = null;
  var tree = null;
  var pickHandler = null;
  var state = { page: 1, search: "", total: 0, limit: 48 };
  var pickedItems = {};
  function buildModal() {
    var wrap = document.createElement("div");
    wrap.className = "media-pick-mask";
    wrap.hidden = true;
    wrap.setAttribute("role", "dialog");
    wrap.setAttribute("aria-modal", "true");
    wrap.innerHTML = [
      '<div class="media-pick-panel">',
      '  <header class="media-pick-head">',
      '    <input type="search" class="form-input media-pick-search" data-pick-search placeholder="搜索媒体" aria-label="搜索媒体">',
      '    <button type="button" class="btn btn-sm" data-pick-close aria-label="关闭">×</button>',
      "  </header>",
      '  <div class="media-pick-body" data-pick-body>',
      '    <aside class="media-pick-tree" data-pick-tree-panel>',
      '      <input type="search" class="form-input media-pick-tree-search" data-pick-tree-search placeholder="搜索分类" aria-label="搜索分类">',
      '      <div class="media-pick-tree-box" data-pick-tree></div>',
      "    </aside>",
      '    <div class="media-pick-main">',
      '      <div class="media-pick-grid" data-pick-grid></div>',
      '      <footer class="media-pick-foot">',
      "        <span data-pick-info></span>",
      '        <span class="media-pick-spacer"></span>',
      '        <button type="button" class="btn btn-sm" data-pick-prev>‹</button>',
      '        <button type="button" class="btn btn-sm" data-pick-next>›</button>',
      '        <span class="media-pick-multi" data-pick-multi hidden>',
      '          <span class="media-pick-count">已选 <b data-pick-count>0</b> 张</span>',
      '          <button type="button" class="btn btn-sm btn-primary" data-pick-confirm disabled>确定</button>',
      "        </span>",
      "      </footer>",
      "    </div>",
      '    <aside class="media-pick-detail" data-pick-detail hidden>',
      "      <div data-pick-detail-body></div>",
      "    </aside>",
      "  </div>",
      "</div>"
    ].join("");
    document.body.appendChild(wrap);
    var treeSearch = wrap.querySelector("[data-pick-tree-search]");
    if (treeSearch) {
      treeSearch.addEventListener("input", renderTreeBox);
    }
    var confirm = wrap.querySelector("[data-pick-confirm]");
    if (confirm) {
      confirm.addEventListener("click", function() {
        if (!state.multi || !state.picked.length) {
          return;
        }
        var picked = state.picked.slice();
        var handler = pickHandler;
        var items = picked.map(function(url) {
          return pickedItems[url] || {};
        });
        closeModal();
        if (handler) {
          handler(picked, items);
        }
      });
    }
    wrap.addEventListener("click", function(e) {
      if (e.target === wrap) {
        closeModal();
      }
    });
    wrap.querySelector("[data-pick-close]").addEventListener("click", closeModal);
    wrap.querySelector("[data-pick-prev]").addEventListener("click", function() {
      if (state.page > 1) {
        state.page -= 1;
        loadGrid();
      }
    });
    wrap.querySelector("[data-pick-next]").addEventListener("click", function() {
      if (state.page * state.limit < state.total) {
        state.page += 1;
        loadGrid();
      }
    });
    var search = wrap.querySelector("[data-pick-search]");
    var timer;
    search.addEventListener("input", function() {
      clearTimeout(timer);
      timer = setTimeout(function() {
        state.search = search.value.trim();
        state.page = 1;
        loadGrid();
      }, 250);
    });
    document.addEventListener("keydown", function(e) {
      if (e.key === "Escape" && modal && !modal.hidden) {
        closeModal();
      }
    });
    return wrap;
  }
  function openModal(onPick, opts) {
    if (!modal) {
      modal = buildModal();
    }
    pickHandler = onPick;
    state.multi = !!(opts && opts.multi);
    state.fileType = opts && opts.fileType || "image";
    state.picked = [];
    pickedItems = {};
    state.categoryId = state.categoryId || 0;
    modal.hidden = false;
    state.page = 1;
    var search = modal.querySelector("[data-pick-search]");
    if (search) {
      search.value = "";
      state.search = "";
    }
    syncMultiBar();
    renderDetail(null);
    loadTree();
    loadGrid();
  }
  function syncMultiBar() {
    if (!modal) {
      return;
    }
    var bar = modal.querySelector("[data-pick-multi]");
    if (!bar) {
      return;
    }
    bar.hidden = !state.multi;
    if (!state.multi) {
      return;
    }
    var count = bar.querySelector("[data-pick-count]");
    if (count) {
      count.textContent = String(state.picked.length);
    }
    var confirm = bar.querySelector("[data-pick-confirm]");
    if (confirm) {
      confirm.disabled = state.picked.length === 0;
    }
  }
  function closeModal() {
    if (modal) {
      modal.hidden = true;
    }
    renderDetail(null);
    pickHandler = null;
  }
  function loadGrid() {
    if (!modal) {
      return;
    }
    var grid = modal.querySelector("[data-pick-grid]");
    var info = modal.querySelector("[data-pick-info]");
    grid.innerHTML = '<p class="media-pick-empty">…</p>';
    var qs = "page=" + state.page + "&limit=" + state.limit;
    if (state.fileType && state.fileType !== "all") {
      qs += "&file_type=" + encodeURIComponent(state.fileType);
    }
    if (state.search) {
      qs += "&search=" + encodeURIComponent(state.search);
    }
    if (state.categoryId) {
      qs += "&category_id=" + state.categoryId;
    }
    fetch("/api/media/list?" + qs, { credentials: "same-origin" }).then(function(r) {
      return r.json();
    }).then(function(j) {
      var data = j && j.data || {};
      var list = data.list || [];
      state.total = data.total || 0;
      grid.innerHTML = "";
      if (!list.length) {
        grid.innerHTML = '<p class="media-pick-empty">没有匹配的图片</p>';
      }
      list.forEach(function(item) {
        var cell = document.createElement("button");
        cell.type = "button";
        cell.className = "media-pick-cell";
        cell.title = item.file_name || "";
        var img = document.createElement("img");
        img.alt = item.file_name || "";
        img.loading = "lazy";
        img.src = item.url;
        cell.appendChild(img);
        var name = document.createElement("span");
        name.className = "media-pick-name";
        name.textContent = item.file_name || "";
        name.title = item.file_name || "";
        cell.appendChild(name);
        if (state.picked.indexOf(item.url) >= 0) {
          cell.classList.add("is-picked");
        }
        cell.setAttribute("data-pick-url", item.url);
        cell.addEventListener("click", function() {
          var at = state.picked.indexOf(item.url);
          if (state.multi) {
            if (at >= 0) {
              state.picked.splice(at, 1);
              delete pickedItems[item.url];
            } else {
              state.picked.push(item.url);
              pickedItems[item.url] = item;
            }
          } else {
            state.picked = at >= 0 ? [] : [item.url];
            pickedItems = {};
            if (at < 0) {
              pickedItems[item.url] = item;
            }
          }
          syncPickedCells();
          syncMultiBar();
          renderDetail(at >= 0 && !state.multi ? null : item);
        });
        grid.appendChild(cell);
      });
      var pages = Math.max(1, Math.ceil(state.total / state.limit));
      info.textContent = state.total + " 张 · 第 " + state.page + "/" + pages + " 页";
    }).catch(function() {
      grid.innerHTML = '<p class="media-pick-empty">媒体库加载失败</p>';
    });
  }
  function loadTree() {
    if (!modal) {
      return;
    }
    var box = modal.querySelector("[data-pick-tree]");
    if (!box) {
      return;
    }
    fetch("/api/media/category/tree", { credentials: "same-origin" }).then(function(r) {
      if (!r.ok) {
        throw new Error("tree " + r.status);
      }
      return r.json();
    }).then(function(j) {
      var nodes = j && j.data ? j.data : j || [];
      tree = nodes;
      if (!nodes.length) {
        hideTreePanel();
        return;
      }
      try {
        renderTreeBox();
      } catch (err) {
        console.error("[media-pick] 分类树渲染失败", err);
        hideTreePanel();
      }
    }).catch(function(err) {
      console.error("[media-pick] 分类树加载失败", err);
      hideTreePanel();
    });
  }
  function hideTreePanel() {
    if (!modal) {
      return;
    }
    var panel = modal.querySelector("[data-pick-tree-panel]");
    if (panel) {
      panel.hidden = true;
    }
    var body = modal.querySelector("[data-pick-body]");
    if (body) {
      body.classList.add("is-no-tree");
    }
  }
  function renderTreeBox() {
    if (!modal) {
      return;
    }
    var box = modal.querySelector("[data-pick-tree]");
    if (!box) {
      return;
    }
    var boxEl = box;
    var search = modal.querySelector("[data-pick-tree-search]");
    var kw = (search && search.value ? search.value : "").trim().toLowerCase();
    boxEl.innerHTML = "";
    var all = document.createElement("button");
    all.type = "button";
    all.className = "media-pick-tree-node" + (state.categoryId ? "" : " is-selected");
    all.textContent = "全部";
    all.addEventListener("click", function() {
      selectCategory(0);
    });
    boxEl.appendChild(all);
    (tree || []).forEach(function(node) {
      var name = node.category_name || node.name || "";
      if (kw && name.toLowerCase().indexOf(kw) < 0) {
        return;
      }
      var btn = document.createElement("button");
      btn.type = "button";
      btn.className = "media-pick-tree-node" + (state.categoryId === node.id ? " is-selected" : "");
      btn.textContent = name;
      btn.addEventListener("click", function() {
        selectCategory(node.id);
      });
      boxEl.appendChild(btn);
    });
  }
  function selectCategory(id) {
    state.categoryId = id || 0;
    state.page = 1;
    renderTreeBox();
    loadGrid();
  }
  function fmtSize(bytes) {
    var n = Number(bytes || 0);
    if (!n) {
      return "—";
    }
    if (n < 1024) {
      return n + " B";
    }
    if (n < 1024 * 1024) {
      return (n / 1024).toFixed(1) + " KB";
    }
    return (n / 1024 / 1024).toFixed(1) + " MB";
  }
  function renderDetail(item) {
    if (!modal) {
      return;
    }
    var panel = modal.querySelector("[data-pick-detail]");
    var body = modal.querySelector("[data-pick-detail-body]");
    if (!panel || !body) {
      return;
    }
    if (!item) {
      panel.hidden = true;
      body.innerHTML = "";
      return;
    }
    panel.hidden = false;
    body.innerHTML = "";
    var img = document.createElement("img");
    img.className = "media-pick-detail-img";
    img.src = item.url;
    img.alt = item.file_name || "";
    body.appendChild(img);
    var kv = [
      ["文件名", item.file_name || ""],
      ["类型", item.mime_type || ""],
      ["尺寸", "—"],
      ["体积", fmtSize(item.file_size)]
    ];
    var dl = document.createElement("dl");
    dl.className = "media-pick-detail-kv";
    var sizeDD = null;
    kv.forEach(function(pair) {
      var dt = document.createElement("dt");
      dt.textContent = pair[0];
      var dd = document.createElement("dd");
      dd.textContent = pair[1] || "—";
      if (pair[0] === "尺寸") {
        sizeDD = dd;
      }
      dl.appendChild(dt);
      dl.appendChild(dd);
    });
    body.appendChild(dl);
    img.addEventListener("load", function() {
      if (sizeDD && img.naturalWidth) {
        sizeDD.textContent = img.naturalWidth + " × " + img.naturalHeight;
      }
    });
    var act = document.createElement("button");
    act.type = "button";
    act.className = "btn btn-primary media-pick-detail-act";
    act.textContent = state.multi ? "加入选择" : "选用这张";
    act.addEventListener("click", function() {
      if (state.multi) {
        if (state.picked.indexOf(item.url) < 0) {
          state.picked.push(item.url);
        }
        syncPickedCells();
        syncMultiBar();
        return;
      }
      if (pickHandler) {
        pickHandler(item.url, item);
      }
      closeModal();
    });
    body.appendChild(act);
  }
  function syncPickedCells() {
    if (!modal) {
      return;
    }
    var cells = modal.querySelectorAll("[data-pick-url]");
    Array.prototype.forEach.call(cells, function(cell) {
      var url = cell.getAttribute("data-pick-url");
      if (state.picked.indexOf(url) >= 0) {
        cell.classList.add("is-picked");
      } else {
        cell.classList.remove("is-picked");
      }
    });
  }
  WBUI.openMediaPicker = function(onPick, opts) {
    openModal(onPick, opts || {});
  };
  WBUI.openMediaPickerMulti = function(onPick, opts) {
    var merged = opts || {};
    merged.multi = true;
    openModal(onPick, merged);
  };
  WBUI.register(function(scope) {
    WBUI.$$("[data-media-field]", scope).forEach(function(root) {
      if (!WBUI.markOnce(root, "MediaField")) {
        return;
      }
      var pick = root.querySelector("[data-media-pick]");
      var clear = root.querySelector("[data-media-clear]");
      var input = root.querySelector("[data-media-input]");
      if (pick) {
        pick.addEventListener("click", function() {
          openModal(function(url, item) {
            applyValue(root, url, item);
          });
        });
      }
      if (clear) {
        clear.addEventListener("click", function() {
          applyValue(root, "");
        });
      }
      if (input) {
        input.addEventListener("change", function() {
          renderPreview(root);
        });
        input.addEventListener("blur", function() {
          renderPreview(root);
        });
      }
      renderPreview(root);
    });
  });
})(window);
