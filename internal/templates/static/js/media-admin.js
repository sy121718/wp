// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
(function() {
  "use strict";
  var lib = window.MediaLib;
  if (!lib) return;
  const M = lib;
  var state = {
    page: 1,
    limit: 24,
    type: "all",
    categoryId: 0,
    categoryName: "全部",
    search: "",
    view: "grid",
    tree: [],
    collapsed: {},
    // 分类折叠状态（id -> true）
    selected: null,
    // 详情侧栏附件
    checked: {},
    // 仅当前列表页的勾选集合（id -> true）
    items: [],
    requestId: 0,
    counts: {}
    // 分类 → 附件数（后续可按需扩展）
  };
  function byId(id) {
    return document.getElementById(id);
  }
  function notify(message, opts) {
    if (window.WBUI && WBUI.toast) {
      WBUI.toast(message, opts);
      return;
    }
    window.alert(message);
  }
  function notifyError(message) {
    if (window.WBUI && WBUI.alert) {
      WBUI.alert(message, { title: "操作失败" });
      return;
    }
    window.alert(message);
  }
  function busy(btn, opts) {
    if (window.WBUI && WBUI.busy) {
      return WBUI.busy(btn, opts);
    }
    btn.disabled = true;
    return function() {
      btn.disabled = false;
    };
  }
  function ask(message, onOk, opts) {
    if (window.WBUI && WBUI.confirm) {
      WBUI.confirm(message, onOk, opts);
      return;
    }
    if (window.confirm(message)) {
      onOk();
    }
  }
  function loadTree() {
    M.api("category/tree").then(function(tree) {
      state.tree = tree || [];
      renderTree();
      renderCatOptions();
    }).catch(function(err) {
      console.error(err);
    });
  }
  function renderTree() {
    var box = document.getElementById("ml-tree");
    if (!box) return;
    var kw = document.getElementById("ml-tree-search")?.value || "";
    var tree = M.filterTree(state.tree, kw.trim().toLowerCase());
    var allRow = document.createElement("div");
    allRow.className = "media-tree-node is-root" + (state.categoryId === 0 ? " is-selected" : "");
    var allLabel = document.createElement("span");
    allLabel.className = "media-tree-label";
    allLabel.textContent = "全部";
    allLabel.addEventListener("click", function() {
      selectCategory(0, "全部");
    });
    allRow.appendChild(allLabel);
    box.innerHTML = "";
    box.appendChild(allRow);
    var ul = document.createElement("ul");
    ul.className = "media-tree-children";
    M.renderTree(ul, tree, {
      selectedId: state.categoryId,
      collapsed: state.collapsed,
      manage: true,
      onToggle: function(id, caret) {
        state.collapsed[id] = !state.collapsed[id];
        caret.classList.toggle("is-collapsed", state.collapsed[id]);
        var sub = caret.parentElement.nextElementSibling;
        if (sub) sub.classList.toggle("is-collapsed", state.collapsed[id]);
      },
      onSelect: selectCategory,
      onAdd: function(parentId) {
        openCatModal(null, parentId);
      },
      onEdit: function(node) {
        openCatModal(node);
      },
      onDelete: function(node) {
        ask("删除分类「" + (node.category_name || node.name) + "」？该分类下的附件将移入未分类。", function() {
          M.api("category/delete", { method: "POST", body: { id: node.id } }).then(function() {
            if (state.categoryId === node.id) selectCategory(0, "全部");
            loadTree();
          }).catch(function(err) {
            notifyError(err.message);
          });
        }, { title: "删除分类", ok: "删除", danger: true });
      }
    });
    box.appendChild(ul);
  }
  function selectCategory(id, name) {
    state.categoryId = id;
    state.categoryName = name || "全部";
    state.page = 1;
    clearSelection();
    renderTree();
    loadList();
  }
  function loadList() {
    var requestId = ++state.requestId;
    var grid = document.getElementById("ml-grid");
    var tableBody = document.getElementById("ml-table-body");
    var empty = document.getElementById("ml-empty");
    if (grid) grid.innerHTML = '<p class="media-empty">加载中…</p>';
    M.list({
      page: state.page,
      limit: state.limit,
      type: state.type,
      categoryId: state.categoryId,
      search: state.search
    }).then(function(res) {
      if (requestId !== state.requestId) return;
      var list = res.list || [];
      var total = res.total || 0;
      state.items = list;
      var visibleIds = new Set(list.map(function(item) {
        return String(item.id);
      }));
      Object.keys(state.checked).forEach(function(id) {
        if (!visibleIds.has(id)) delete state.checked[id];
      });
      renderGrid(list);
      renderTable(list);
      refreshSelection();
      var has = list.length > 0;
      if (grid) grid.hidden = !has || state.view !== "grid";
      if (tableBody) tableBody.closest(".media-table-wrap").hidden = !has || state.view !== "list";
      if (empty) empty.hidden = has;
      document.querySelector(".media-grid-select").hidden = !has || state.view !== "grid";
      renderPager(total);
    }).catch(function(err) {
      if (requestId !== state.requestId) return;
      state.items = [];
      clearSelection();
      if (grid) {
        grid.textContent = "加载失败：" + err.message;
        grid.hidden = state.view !== "grid";
      }
      if (tableBody) tableBody.closest(".media-table-wrap").hidden = true;
      if (empty) empty.hidden = true;
      document.querySelector(".media-grid-select").hidden = true;
      document.getElementById("ml-pager").hidden = true;
    });
  }
  function renderGrid(list) {
    const grid = document.getElementById("ml-grid");
    if (!grid) return;
    grid.innerHTML = "";
    list.forEach(function(item) {
      var card = document.createElement("div");
      card.className = "media-card";
      var check = document.createElement("input");
      check.type = "checkbox";
      check.className = "media-card-check";
      check.dataset.mlCheckItem = String(item.id);
      check.setAttribute("aria-label", "选择 " + (item.file_name || "附件"));
      check.checked = !!state.checked[String(item.id)];
      card.appendChild(check);
      var thumb = document.createElement("div");
      thumb.className = "media-card-thumb";
      var imgUrl = M.thumbUrl(item);
      if (imgUrl) {
        var img = document.createElement("img");
        img.loading = "lazy";
        img.decoding = "async";
        img.src = imgUrl;
        img.alt = item.file_name || "";
        thumb.appendChild(img);
      } else {
        thumb.innerHTML = '<span class="media-card-type">' + M.typeLabel(item.file_type) + "</span>";
      }
      var name = document.createElement("div");
      name.className = "media-card-name";
      name.textContent = item.file_name || "";
      card.appendChild(thumb);
      card.appendChild(name);
      card.addEventListener("click", function(e) {
        if (e.target !== check) openDetail(item);
      });
      grid.appendChild(card);
    });
  }
  function renderTable(list) {
    const body = document.getElementById("ml-table-body");
    if (!body) return;
    body.innerHTML = "";
    list.forEach(function(item) {
      var tr = document.createElement("tr");
      var tdCheck = document.createElement("td");
      var check = document.createElement("input");
      check.type = "checkbox";
      check.dataset.mlCheckItem = String(item.id);
      check.setAttribute("aria-label", "选择 " + (item.file_name || "附件"));
      check.checked = !!state.checked[String(item.id)];
      tdCheck.appendChild(check);
      tr.appendChild(tdCheck);
      var tdFile = document.createElement("td");
      tdFile.textContent = item.file_name || "";
      var tdCat = document.createElement("td");
      tdCat.textContent = catName(item.category_id);
      var tdType = document.createElement("td");
      tdType.textContent = M.typeLabel(item.file_type);
      var tdSize = document.createElement("td");
      tdSize.textContent = M.formatSize(item.file_size);
      var tdTime = document.createElement("td");
      tdTime.textContent = M.formatTime(item.create_time);
      var tdOps = document.createElement("td");
      var btn = document.createElement("button");
      btn.type = "button";
      btn.className = "btn btn-sm";
      btn.textContent = "详情";
      btn.addEventListener("click", function() {
        openDetail(item);
      });
      tdOps.className = "col-actions";
      tdOps.appendChild(btn);
      tr.classList.toggle("is-selected", !!state.checked[String(item.id)]);
      tr.appendChild(tdFile);
      tr.appendChild(tdCat);
      tr.appendChild(tdType);
      tr.appendChild(tdSize);
      tr.appendChild(tdTime);
      tr.appendChild(tdOps);
      body.appendChild(tr);
    });
  }
  function catName(id) {
    function find(nodes) {
      for (var i = 0; i < nodes.length; i++) {
        if (nodes[i].id === id) return nodes[i].category_name || nodes[i].name || null;
        var hit = find(nodes[i].children || []);
        if (hit) return hit;
      }
      return null;
    }
    return find(state.tree) || "未分类";
  }
  function renderPager(total) {
    var pager = document.getElementById("ml-pager");
    if (!pager) return;
    var pages = Math.max(1, Math.ceil(total / state.limit));
    pager.hidden = pages <= 1;
    byId("ml-page-info").textContent = "第 " + state.page + " / " + pages + " 页 · 共 " + total + " 项";
    byId("ml-prev").disabled = state.page <= 1;
    byId("ml-next").disabled = state.page >= pages;
  }
  function mkBaseControl(tag, baseClass) {
    var el = document.createElement(tag);
    el.className = baseClass;
    return el;
  }
  function openDetail(item) {
    state.selected = item;
    const panel = document.getElementById("ml-detail");
    const body = document.getElementById("ml-detail-body");
    if (!panel || !body) return;
    panel.hidden = false;
    var extra = M.parseExtra(item);
    var imgUrl = M.thumbUrl(item);
    body.innerHTML = "";
    if (imgUrl) {
      var img = document.createElement("img");
      img.className = "media-detail-img";
      img.src = imgUrl;
      img.alt = item.file_name || "";
      body.appendChild(img);
    }
    var fields = [
      { key: "file_name", label: "文件名", type: "text", value: item.file_name || "" },
      { key: "category_id", label: "分类", type: "category", value: item.category_id || 0 },
      { key: "alt", label: "替代文本 (alt)", type: "text", value: extra.alt },
      { key: "title", label: "标题", type: "text", value: extra.title },
      { key: "description", label: "说明", type: "textarea", value: extra.description }
    ];
    var form = document.createElement("div");
    var inputs = {};
    fields.forEach(function(f) {
      var wrap = document.createElement("div");
      wrap.className = "media-detail-field";
      var label = document.createElement("label");
      label.textContent = f.label;
      wrap.appendChild(label);
      var input;
      if (f.type === "textarea") {
        input = mkBaseControl("textarea", "form-textarea");
        input.rows = 3;
      } else if (f.type === "category") {
        input = mkBaseControl("select", "form-select");
        var optAll = document.createElement("option");
        optAll.value = "0";
        optAll.textContent = "未分类";
        input.appendChild(optAll);
        (function fill(nodes, depth) {
          nodes.forEach(function(n) {
            var o = document.createElement("option");
            o.value = String(n.id);
            o.textContent = (depth ? "　".repeat(depth) : "") + (n.category_name || n.name || "");
            input.appendChild(o);
            fill(n.children || [], depth + 1);
          });
        })(state.tree, 0);
        input.value = String(f.value || 0);
      } else {
        input = mkBaseControl("input", "form-input");
        input.type = "text";
      }
      input.value = f.value == null ? "" : String(f.value);
      inputs[f.key] = input;
      wrap.appendChild(input);
      form.appendChild(wrap);
    });
    body.appendChild(form);
    var meta = document.createElement("div");
    meta.className = "media-detail-meta";
    var metaType = document.createElement("div");
    metaType.textContent = "类型：" + M.typeLabel(item.file_type || "") + (item.mime_type ? "（" + item.mime_type + "）" : "");
    var metaSize = document.createElement("div");
    metaSize.textContent = "大小：" + M.formatSize(item.file_size);
    var metaTime = document.createElement("div");
    metaTime.textContent = "上传时间：" + M.formatTime(item.create_time);
    meta.appendChild(metaType);
    meta.appendChild(metaSize);
    meta.appendChild(metaTime);
    var variantRow = document.createElement("div");
    variantRow.className = "media-variant-badges";
    meta.appendChild(variantRow);
    function renderVariantBadges(variants) {
      variantRow.innerHTML = "";
      var labels = { thumb: "缩略图", medium: "medium", webp: "webp" };
      var texts = { pending: "排队中", processing: "生成中", ready: "就绪", failed: "失败" };
      (variants || []).forEach(function(v) {
        var b = document.createElement("span");
        b.className = "media-variant-badge is-" + (v.status || "pending");
        b.title = (v.width && v.height ? v.width + "×" + v.height + " " : "") + M.formatSize(v.file_size);
        b.textContent = (labels[v.variant_type || ""] || v.variant_type) + "·" + (texts[v.status || ""] || v.status);
        variantRow.appendChild(b);
      });
    }
    M.api("detail?id=" + item.id).then(function(fresh) {
      item.variants = fresh && fresh.variants || [];
      renderVariantBadges(item.variants);
    }).catch(function() {
    });
    var urlRow = document.createElement("div");
    urlRow.className = "media-detail-url";
    const urlInput = mkBaseControl("input", "form-input");
    urlInput.type = "text";
    urlInput.readOnly = true;
    urlInput.value = item.url || "";
    var copyBtn = document.createElement("button");
    copyBtn.type = "button";
    copyBtn.className = "btn btn-sm";
    copyBtn.textContent = "复制";
    copyBtn.addEventListener("click", function() {
      urlInput.select();
      document.execCommand("copy");
      notify("已复制 URL");
    });
    urlRow.appendChild(urlInput);
    urlRow.appendChild(copyBtn);
    body.appendChild(meta);
    body.appendChild(urlRow);
    var actions = document.createElement("div");
    actions.className = "media-detail-actions";
    var saveBtn = document.createElement("button");
    saveBtn.type = "button";
    saveBtn.className = "btn btn-primary";
    saveBtn.textContent = "保存";
    saveBtn.addEventListener("click", function() {
      var body2 = {
        id: item.id,
        file_name: inputs.file_name.value.trim(),
        category_id: Number(inputs.category_id.value || 0),
        alt: inputs.alt.value.trim(),
        title: inputs.title.value.trim(),
        description: inputs.description.value.trim()
      };
      M.api("update", { method: "POST", body: body2 }).then(function() {
        notify("已保存");
        state.selected = null;
        panel.hidden = true;
        loadList();
      }).catch(function(err) {
        notifyError(err.message);
      });
    });
    var delBtn = document.createElement("button");
    delBtn.type = "button";
    delBtn.className = "btn btn-danger";
    delBtn.textContent = "删除";
    delBtn.addEventListener("click", function() {
      ask("确定删除「" + (item.file_name || "") + "」？", function() {
        M.api("delete", { method: "POST", body: { id: item.id } }).then(function() {
          state.selected = null;
          panel.hidden = true;
          delete state.checked[String(item.id)];
          loadList();
        }).catch(function(err) {
          notifyError(err.message);
        });
      }, { title: "删除附件", ok: "删除", danger: true });
    });
    actions.appendChild(saveBtn);
    actions.appendChild(delBtn);
    body.appendChild(actions);
    var varActions = document.createElement("div");
    varActions.className = "media-detail-actions";
    var dlBtn = document.createElement("button");
    dlBtn.type = "button";
    dlBtn.className = "btn btn-secondary";
    dlBtn.textContent = "下载资源包";
    dlBtn.title = "原图 + webp + 缩略图 + medium 打包 zip 下载";
    dlBtn.addEventListener("click", function() {
      window.open("/api/media/download?id=" + item.id, "_blank");
    });
    var regenBtn = document.createElement("button");
    regenBtn.type = "button";
    regenBtn.className = "btn";
    regenBtn.textContent = "重新生成变体";
    regenBtn.addEventListener("click", function() {
      var done = busy(regenBtn, { label: "生成中…" });
      M.api("variants/generate", { method: "POST", body: { id: item.id } }).then(function(variants) {
        notify("变体生成完成");
        renderVariantBadges(variants || []);
        loadList();
      }).catch(function(err) {
        notifyError(err.message);
      }).finally(done);
    });
    varActions.appendChild(dlBtn);
    varActions.appendChild(regenBtn);
    body.appendChild(varActions);
  }
  async function uploadFiles(files, categoryID) {
    var list = document.getElementById("ml-upload-list");
    var saved = false;
    for (var file of Array.from(files || [])) {
      var form = new FormData();
      form.append("file", file);
      if (categoryID) form.append("category_id", String(categoryID));
      var row = document.createElement("div");
      row.setAttribute("role", "status");
      row.textContent = file.name + "：上传中…";
      list.appendChild(row);
      try {
        var r = await fetch("/api/media/upload", { method: "POST", headers: M.apiHeaders({}), body: form });
        var receipt = await r.json();
        if (!r.ok || receipt.code !== 200) throw new Error(receipt.message || "上传未成功");
        var data = receipt.data;
        if (!data || !data.id) throw new Error("未收到附件记录");
        row.textContent = file.name + "：上传完成";
        saved = true;
      } catch (err) {
        row.textContent = file.name + "：上传失败：" + err.message;
      }
    }
    if (saved) {
      loadTree();
      loadList();
    }
  }
  function openUpload() {
    byId("ml-upload-list").replaceChildren();
    renderCatOptions(byId("ml-upload-category"));
    openModal("ml-upload-modal");
  }
  function closeUpload() {
    closeModal("ml-upload-modal");
  }
  function openCatModal(node, defaultParent) {
    if (!document.getElementById("ml-cat-modal")) return;
    byId("ml-cat-title").textContent = node ? "编辑分类" : "新建分类";
    byId("ml-cat-id").value = node ? String(node.id) : "";
    renderCatOptions(byId("ml-cat-parent"), node ? node.parent_id : defaultParent || 0, node ? node.id : 0);
    byId("ml-cat-name").value = node ? node.category_name || node.name || "" : "";
    openModal("ml-cat-modal");
  }
  function closeCatModal() {
    closeModal("ml-cat-modal");
  }
  function openModal(id) {
    var dlg = document.getElementById(id);
    if (!dlg) return;
    if (window.WBUI && WBUI.modal) {
      WBUI.modal.open(dlg);
      return;
    }
    if (dlg.showModal) {
      dlg.showModal();
    } else {
      dlg.setAttribute("open", "");
    }
  }
  function closeModal(id) {
    var dlg = document.getElementById(id);
    if (!dlg) return;
    if (window.WBUI && WBUI.modal) {
      WBUI.modal.close(dlg);
      return;
    }
    if (dlg.close) {
      dlg.close();
    } else {
      dlg.removeAttribute("open");
    }
  }
  function renderCatOptions(select, selected, excludeId) {
    if (!select) return;
    var keep = select === document.getElementById("ml-upload-category");
    select.innerHTML = "";
    var optRoot = document.createElement("option");
    optRoot.value = keep ? "0" : "0";
    optRoot.textContent = keep ? "未分类" : "（顶级分类）";
    select.appendChild(optRoot);
    (function fill(nodes, depth) {
      nodes.forEach(function(n) {
        if (excludeId && n.id === excludeId) return;
        var o = document.createElement("option");
        o.value = String(n.id);
        o.textContent = (depth ? "　".repeat(depth) : "") + (n.category_name || n.name || "");
        select.appendChild(o);
        fill(n.children || [], depth + 1);
      });
    })(state.tree, 0);
    select.value = String(selected || 0);
  }
  function saveCategory() {
    var id = Number(byId("ml-cat-id").value || 0);
    var name = byId("ml-cat-name").value.trim();
    var parentId = Number(byId("ml-cat-parent").value || 0);
    if (!name) {
      notify("请输入分类名称", { type: "error" });
      return;
    }
    var req = id ? M.api("category/update", { method: "POST", body: { id, category_name: name, parent_id: parentId } }) : M.api("category/create", { method: "POST", body: { parent_id: parentId, category_name: name } });
    req.then(function() {
      closeCatModal();
      loadTree();
    }).catch(function(err) {
      notifyError(err.message);
    });
  }
  function bind() {
    var searchInput = byId("ml-search");
    var searchTimer = null;
    searchInput.addEventListener("input", function() {
      clearTimeout(searchTimer ?? void 0);
      searchTimer = setTimeout(function() {
        state.search = searchInput.value.trim();
        state.page = 1;
        clearSelection();
        loadList();
      }, 300);
    });
    byId("ml-tree-search").addEventListener("input", function() {
      renderTree();
    });
    byId("ml-prev").addEventListener("click", function() {
      if (state.page > 1) {
        state.page--;
        clearSelection();
        loadList();
      }
    });
    byId("ml-next").addEventListener("click", function() {
      state.page++;
      clearSelection();
      loadList();
    });
    byId("ml-view-grid").addEventListener("click", function() {
      state.view = "grid";
      refreshView();
    });
    byId("ml-view-list").addEventListener("click", function() {
      state.view = "list";
      refreshView();
    });
    var library = byId("media-lib");
    library.addEventListener("change", function(e) {
      var check = e.target;
      if (check.dataset.mlCheckItem) {
        if (check.checked) state.checked[check.dataset.mlCheckItem] = true;
        else delete state.checked[check.dataset.mlCheckItem];
      } else if (check.id === "ml-check-all-grid" || check.id === "ml-check-all-table") {
        state.items.forEach(function(item) {
          if (check.checked) state.checked[String(item.id)] = true;
          else delete state.checked[String(item.id)];
        });
      } else return;
      refreshSelection();
    });
    byId("ml-batch-download").addEventListener("click", function() {
      var ids = selectedIds();
      if (!ids.length) return;
      var unsupported = state.items.filter(function(item) {
        return state.checked[String(item.id)] && item.storage_type !== "local";
      });
      if (unsupported.length) {
        notifyError("选中项包含非本地存储附件，资源包下载只支持本地存储");
        return;
      }
      window.open("/api/media/download/batch?ids=" + ids.join(","), "_blank");
    });
    byId("ml-batch-delete").addEventListener("click", deleteSelected);
    byId("ml-upload-btn").addEventListener("click", openUpload);
    var fileInput = byId("ml-file-input");
    var drop = byId("ml-drop");
    drop.addEventListener("click", function() {
      fileInput.click();
    });
    drop.addEventListener("keydown", function(e) {
      if (e.key === "Enter" || e.key === " " || e.key === "Spacebar") {
        e.preventDefault();
        fileInput.click();
      }
    });
    fileInput.addEventListener("change", function() {
      uploadFiles(fileInput.files, Number(byId("ml-upload-category").value || 0));
      fileInput.value = "";
    });
    byId("ml-drop").addEventListener("dragover", function(e) {
      e.preventDefault();
    });
    byId("ml-drop").addEventListener("drop", function(e) {
      e.preventDefault();
      uploadFiles(e.dataTransfer.files, Number(byId("ml-upload-category").value || 0));
    });
    byId("ml-category-add").addEventListener("click", function() {
      openCatModal(null, 0);
    });
    byId("ml-cat-save").addEventListener("click", saveCategory);
    byId("ml-detail-close").addEventListener("click", function() {
      byId("ml-detail").hidden = true;
      state.selected = null;
    });
  }
  function refreshView() {
    byId("ml-view-grid").classList.toggle("is-active", state.view === "grid");
    byId("ml-view-list").classList.toggle("is-active", state.view === "list");
    byId("ml-view-grid").setAttribute("aria-pressed", String(state.view === "grid"));
    byId("ml-view-list").setAttribute("aria-pressed", String(state.view === "list"));
    document.querySelector(".media-grid-select").hidden = state.view !== "grid" || !state.items.length;
    loadList();
  }
  function refreshSelection() {
    var ids = state.items.map(function(item) {
      return String(item.id);
    });
    var count = ids.filter(function(id) {
      return !!state.checked[id];
    }).length;
    document.querySelectorAll("#media-lib [data-ml-check-item]").forEach(function(check) {
      check.checked = !!state.checked[check.dataset.mlCheckItem || ""];
      var row = check.closest("tr, .media-card");
      if (row) row.classList.toggle("is-selected", check.checked);
    });
    ["ml-check-all-grid", "ml-check-all-table"].forEach(function(id) {
      var box = byId(id);
      box.checked = ids.length > 0 && count === ids.length;
      box.indeterminate = count > 0 && count < ids.length;
      box.disabled = ids.length === 0;
    });
    byId("ml-bulk-bar").hidden = count === 0;
    byId("ml-bulk-count").textContent = "已选 " + count + " 项";
  }
  function clearSelection() {
    state.checked = {};
    refreshSelection();
  }
  function selectedIds() {
    return state.items.map(function(item) {
      return String(item.id);
    }).filter(function(id) {
      return !!state.checked[id];
    });
  }
  function buttonBusy() {
    return byId("ml-batch-delete").disabled;
  }
  function deleteSelected() {
    var ids = selectedIds();
    if (!ids.length || buttonBusy()) return;
    var requestId = state.requestId;
    ask("删除选中的 " + ids.length + " 个附件？被页面引用的附件会保留。", function() {
      if (requestId !== state.requestId || ids.join(",") !== selectedIds().join(",") || buttonBusy()) {
        notifyError("列表或选择已变化，请重新选择后再删除");
        return;
      }
      var button = byId("ml-batch-delete");
      var done = busy(button, { label: "删除中…" });
      var success = 0;
      var failed = [];
      var failedIds = [];
      ids.reduce(function(chain, id) {
        return chain.then(function() {
          return M.api("delete", { method: "POST", body: { id: Number(id) } }).then(function() {
            success++;
          }).catch(function(err) {
            failedIds.push(id);
            failed.push(id + "：" + err.message);
          });
        });
      }, Promise.resolve()).then(function() {
        clearSelection();
        if (state.selected && ids.indexOf(String(state.selected.id)) !== -1 && failedIds.indexOf(String(state.selected.id)) === -1) {
          byId("ml-detail").hidden = true;
          state.selected = null;
        }
        loadList();
        if (failed.length) notifyError("已删除 " + success + " 项，跳过 " + failed.length + " 项：" + failed.join("；"));
        else notify("已删除 " + success + " 项");
      }).finally(done);
    }, { title: "批量删除附件", ok: "删除", danger: true });
  }
  function init() {
    bind();
    loadTree();
    loadList();
  }
  function safeInit() {
    try {
      init();
    } catch (e) {
      window.__mediaInitError = String(e?.stack || e);
    }
  }
  if (document.readyState === "loading") document.addEventListener("DOMContentLoaded", safeInit);
  else safeInit();
})();
