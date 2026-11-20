// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
import { controlLabel, getHost } from "../core.js";
const treeMethods = {
  // ---- 结构树 HTMX 路径（docs/09 §3）----
  // 树 HTML 由服务端渲染（fragments/outline_tree），客户端只做一次事件委托：
  // 选中/右键/双击重命名/caret 折叠/拖拽排序（含组件库拖入）。
  renderTreeHtmx(rootUl) {
    var self = this;
    var sequence = this._treeRequest = (this._treeRequest || 0) + 1;
    var fetchOutline = getHost().fetchOutline;
    if (!fetchOutline) throw new Error("编辑器宿主未实现操作：fetchOutline");
    Promise.resolve(fetchOutline(this)).then(function(html) {
      if (sequence !== self._treeRequest) return;
      var collapsed = new Set(Array.from(rootUl.querySelectorAll("li.is-collapsed > .wb-node")).map(function(row) {
        return row.getAttribute("data-id") || "";
      }));
      rootUl.innerHTML = html;
      rootUl.querySelectorAll(".wb-node").forEach(function(row) {
        var rowEl = row;
        if (!collapsed.has(rowEl.getAttribute("data-id") || "")) return;
        rowEl.closest("li").classList.add("is-collapsed");
        var caret = rowEl.querySelector(".wb-caret");
        if (caret) caret.textContent = "▸";
      });
      self.bindTreeHtmx(rootUl);
      self.renderThemeStructure(rootUl);
    }).catch(function() {
      if (sequence !== self._treeRequest) return;
      rootUl.innerHTML = '<li class="wb-empty">结构树加载失败</li>';
    });
  },
  bindTreeHtmx(rootUl) {
    if (rootUl.dataset["wbBound"] === "1") {
      this.localizeTree(rootUl);
      return;
    }
    rootUl.dataset["wbBound"] = "1";
    var self = this;
    rootUl.addEventListener("click", function(e) {
      var ev = e;
      var targetEl = ev.target;
      var caret = targetEl.closest(".wb-caret");
      if (caret) {
        var li = caret.closest("li");
        if (li) {
          li.classList.toggle("is-collapsed");
          caret.textContent = li.classList.contains("is-collapsed") ? "▸" : "▾";
        }
        ev.stopPropagation();
        return;
      }
      var act = targetEl.closest(".wb-node-action");
      if (act) {
        ev.stopPropagation();
        var arow = act.closest(".wb-node");
        var aid = arow && arow.getAttribute("data-id");
        if (!aid) return;
        var op = act.getAttribute("data-wb-op");
        if (op === "up") {
          self.moveNodeOrder(aid, -1);
        } else if (op === "down") {
          self.moveNodeOrder(aid, 1);
        } else if (op === "dup") {
          self.selectedId = aid;
          self.duplicate();
        } else if (op === "del") {
          self.selectedId = aid;
          self.deleteSelected();
        }
        return;
      }
      var row = targetEl.closest(".wb-node");
      var rowId = row && row.getAttribute("data-id");
      if (rowId) self.select(rowId);
    });
    rootUl.addEventListener("dblclick", function(e) {
      var row = e.target.closest(".wb-node");
      var rowId = row && row.getAttribute("data-id");
      if (rowId) self.renameNode(rowId);
    });
    rootUl.addEventListener("contextmenu", function(e) {
      var ev = e;
      var row = ev.target.closest(".wb-node");
      var rowId = row && row.getAttribute("data-id");
      if (!rowId) return;
      ev.preventDefault();
      ev.stopPropagation();
      self.select(rowId);
      var n = self.findNode(rowId);
      if (n) self.showNodeMenu(ev.clientX, ev.clientY, n);
    });
    rootUl.addEventListener("dragstart", function(e) {
      var ev = e;
      var row = ev.target.closest(".wb-node");
      var rowId = row && row.getAttribute("data-id");
      if (!rowId) return;
      var dt = ev.dataTransfer;
      if (!dt) return;
      dt.effectAllowed = "move";
      dt.setData("application/x-wb-node", rowId);
    });
    rootUl.addEventListener("dragover", function(e) {
      var ev = e;
      var row = ev.target.closest(".wb-node");
      if (!row || !ev.dataTransfer || !ev.dataTransfer.types.length) return;
      ev.preventDefault();
      var bounds = row.getBoundingClientRect();
      var offset = ev.clientY - bounds.top;
      var isContainer = row.getAttribute("data-type") === "core.container";
      var placement = isContainer && offset > bounds.height * 0.25 && offset < bounds.height * 0.75 ? "inside" : offset < bounds.height / 2 ? "before" : "after";
      row.setAttribute("data-drop-placement", placement);
      row.classList.add("is-drop-target", "is-drop-" + placement);
    });
    rootUl.addEventListener("dragleave", function(e) {
      var row = e.target.closest(".wb-node");
      if (!row) return;
      row.classList.remove("is-drop-target", "is-drop-before", "is-drop-after", "is-drop-inside");
      row.removeAttribute("data-drop-placement");
    });
    rootUl.addEventListener("drop", function(e) {
      var ev = e;
      var row = ev.target.closest(".wb-node");
      if (!row || !row.getAttribute("data-id")) return;
      ev.preventDefault();
      var isContainer = row.getAttribute("data-type") === "core.container";
      var placement = row.getAttribute("data-drop-placement") || (isContainer ? "inside" : "after");
      row.classList.remove("is-drop-target", "is-drop-before", "is-drop-after", "is-drop-inside");
      row.removeAttribute("data-drop-placement");
      var dt = ev.dataTransfer;
      if (!dt) return;
      var type = dt.getData("application/x-wb-component");
      var nodeID = dt.getData("application/x-wb-node");
      var rowId = row.getAttribute("data-id") || "";
      if (type) {
        var item = self.resolveDropItem(type, dt);
        if (item) self.insertComponent(item, rowId, placement === "inside" ? "inside" : placement === "before" ? "before" : "after");
      } else if (nodeID) {
        self.moveNode(nodeID, rowId, placement === "inside" ? "inside" : placement === "before" ? "before" : "after");
      }
    });
    rootUl.addEventListener("keydown", function(e) {
      var ev = e;
      var row = ev.target.closest ? ev.target.closest(".wb-node") : null;
      if (!row || ev.target !== row || !rootUl.contains(row)) return;
      var rows = Array.prototype.filter.call(rootUl.querySelectorAll(".wb-node"), function(el) {
        return el.offsetParent !== null;
      });
      var idx = rows.indexOf(row);
      if (ev.key === "ArrowDown" || ev.key === "ArrowUp") {
        ev.preventDefault();
        var next = rows[idx + (ev.key === "ArrowDown" ? 1 : -1)];
        if (next) next.focus();
        return;
      }
      if (ev.key === "Enter") {
        ev.preventDefault();
        var enterId = row.getAttribute("data-id");
        if (enterId) self.select(enterId);
        return;
      }
      if (ev.key === " " || ev.key === "Spacebar") {
        ev.preventDefault();
        var caret = row.querySelector(".wb-caret");
        if (caret && caret.textContent) caret.click();
        return;
      }
      if (ev.key === "ArrowRight" || ev.key === "ArrowLeft") {
        var li = row.closest("li");
        var caret2 = row.querySelector(".wb-caret");
        if (!li || !caret2 || !caret2.textContent) return;
        ev.preventDefault();
        var collapsed = li.classList.contains("is-collapsed");
        if (ev.key === "ArrowRight" && collapsed) caret2.click();
        if (ev.key === "ArrowLeft" && !collapsed) caret2.click();
        return;
      }
      if (ev.key === "ContextMenu" || ev.shiftKey && ev.key === "F10") {
        ev.preventDefault();
        var ctxId = row.getAttribute("data-id");
        if (!ctxId) return;
        self.select(ctxId);
        var n = self.findNode(ctxId);
        if (n) {
          var rect = row.getBoundingClientRect();
          self.showNodeMenu(rect.left + 12, rect.bottom, n);
        }
      }
    });
    this.localizeTree(rootUl);
  },
  // localizeTree 服务端不知道组件中文名（映射表在前端），按 data-type 覆盖未命名节点显示名。
  localizeTree(rootUl) {
    Array.prototype.forEach.call(rootUl.querySelectorAll(".wb-node"), function(row) {
      var nameEl = row.querySelector(".wb-node-name");
      if (!nameEl || nameEl.getAttribute("data-named") === "1") return;
      var t = row.getAttribute("data-type") || "";
      var zh = controlLabel(t.replace("core.", ""));
      if (zh) nameEl.textContent = zh;
    });
  },
  // renderThemeStructure 结构面板底部的「主题结构」分组（页眉/页脚）。
  //
  // 页眉/页脚是主题级结构（settings.structure 的块引用），不属于页面文档节点树，
  // 因此不出现在上面的节点树里。这里单独列出，点击**在新标签页打开块编辑**
  //（对标 Elementor：编辑全局部件不离开当前页面，避免丢失未保存的编辑状态）。
  renderThemeStructure(rootUl) {
    var self = this;
    var structureSlots = getHost().structureSlots;
    var slots = structureSlots ? structureSlots() || [] : [];
    if (!slots.length) return;
    var head = document.createElement("li");
    head.className = "wb-tree-section";
    head.textContent = "主题结构";
    rootUl.appendChild(head);
    var openBlockEditor = getHost().openBlockEditor;
    slots.forEach(function(it) {
      var li = document.createElement("li");
      var row = document.createElement("div");
      row.className = "wb-node wb-node-slot";
      row.title = "在新标签页编辑「" + it.name + "」（" + it.label + "块）";
      var tag = document.createElement("span");
      tag.className = "wb-slot-tag";
      tag.textContent = it.label;
      var nm = document.createElement("span");
      nm.className = "wb-node-name";
      nm.textContent = it.name;
      var ext = document.createElement("span");
      ext.className = "wb-slot-ext";
      ext.textContent = "↗";
      row.appendChild(tag);
      row.appendChild(nm);
      row.appendChild(ext);
      row.addEventListener("click", function() {
        if (openBlockEditor) openBlockEditor(it.id);
      });
      li.appendChild(row);
      rootUl.appendChild(li);
    });
    void self;
  },
  markTreeSelection() {
    var picked = { el: null };
    var selected = window.__wb && window.__wb.selectedId || this.selectedId;
    document.querySelectorAll("#wb-tree .wb-node").forEach(function(el) {
      var hit = el.getAttribute("data-id") === selected;
      el.classList.toggle("is-selected", hit);
      if (hit) picked.el = el;
    });
    if (picked.el) {
      var hitEl = picked.el;
      var scroller = hitEl.closest(".wb-tree-scroll") || document.getElementById("wb-tree");
      if (scroller) {
        var er = hitEl.getBoundingClientRect();
        var sr = scroller.getBoundingClientRect();
        if (er.top < sr.top || er.bottom > sr.bottom) {
          scroller.scrollTop += er.top - sr.top - (sr.height - er.height) / 2;
        }
      }
    }
  },
  renderTree() {
    var rootUl = document.getElementById("wb-tree");
    if (!rootUl) return;
    this.renderTreeHtmx(rootUl);
  },
  renameNode(id) {
    var node = this.findNode(id);
    if (!node) return;
    var name = prompt("节点显示名", node.name || "");
    if (name === null) return;
    this.snapshot();
    node.name = name.slice(0, 100);
    this.renderTree();
    this.saveState = "dirty";
  },
  toggleHidden(id) {
    var node = this.findNode(id);
    if (!node) return;
    this.snapshot();
    node.hidden = !node.hidden;
    this.renderTree();
    this.refreshCanvas();
    this.renderUI();
  },
  toggleLocked(id) {
    var node = this.findNode(id);
    if (!node) return;
    this.snapshot();
    node.locked = !node.locked;
    this.renderTree();
    this.renderUI();
  }
};
export {
  treeMethods
};
