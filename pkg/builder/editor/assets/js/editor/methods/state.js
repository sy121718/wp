// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
import { observeGeometrySnapshot, rebaseGeometryJournal } from "../geometry-journal.js";
import { invalidateGeometry } from "../geometry-epoch.js";
import { cancelGeometry, refreshGeometry } from "../geometry-canvas.js";
import { meta, paletteItems, paletteGroups } from "../core.js";
import { alignKeyOf, alignIsPlain } from "../catalog.js";
const stateMethods = {
  // ---------------- 视图动作 ----------------
  // 设备预设：画布宽度 → iframe 视口宽度，媒体查询自动命中对应断点。
  // bp 仅用于画布外框样式（desktop/tablet/mobile 三档真实断点）。
  setDevice(d) {
    cancelGeometry(this);
    this.device = d;
    refreshGeometry(this);
    var DEF = {
      desktop: { w: 0, bp: "desktop" },
      tablet: { w: 768, bp: "tablet" },
      mobile: { w: 375, bp: "mobile" }
    };
    var cfg = DEF[d] || DEF.desktop;
    var frame = document.getElementById("wb-canvas-frame");
    if (frame) {
      frame.className = "wb-canvas-frame is-" + cfg.bp;
      frame.style.width = cfg.w ? cfg.w + "px" : "";
    }
    Object.keys(DEF).forEach(function(k) {
      var button = document.getElementById("wb-device-" + k);
      if (button) {
        button.classList.toggle("is-active", k === d);
        button.setAttribute("aria-pressed", k === d ? "true" : "false");
      }
    });
    var label = document.getElementById("wb-device-label");
    if (label) label.textContent = { desktop: "响应式", tablet: "平板 · 768 px", mobile: "手机 · 375 px" }[d] || "响应式";
    if (this.selectedId && document.getElementById("inspector-panel") && this.syncInspector) {
      this.syncInspector();
    }
  },
  renderUI() {
    var status = document.getElementById("wb-status");
    if (status) {
      status.textContent = this.statusText();
      status.dataset.state = this.busy ? "busy" : this.saveState;
    }
    var undo = document.getElementById("wb-undo");
    if (undo) undo.disabled = !this.canUndo;
    var redo = document.getElementById("wb-redo");
    if (redo) redo.disabled = !this.canRedo;
    var busy = this.busy;
    ["wb-save-draft", "wb-publish"].forEach(function(id) {
      var button = document.getElementById(id);
      if (button) button.disabled = !!busy;
    });
    this.renderInsertPlacement();
    this.renderOrphanDiagnostics();
    if (this.syncCanvasState) this.syncCanvasState();
  },
  // 在组件库提示行旁渲染落点选择器：默认根级，显式可选内部/前后。
  // 用 select 而非自造控件，键盘与辅助技术都可直接操作。
  renderInsertPlacement() {
    var hint = document.getElementById("wb-library-hint");
    if (!hint) return;
    var self = this;
    var select = document.getElementById("wb-insert-placement");
    if (!select) {
      select = document.createElement("select");
      select.id = "wb-insert-placement";
      select.className = "wb-insert-placement";
      select.setAttribute("aria-label", "插入位置");
      [
        ["root", "插到根级"],
        ["inside", "插到选中节点内部"],
        ["before", "插到选中节点之前"],
        ["after", "插到选中节点之后"]
      ].forEach(function(pair) {
        var option = document.createElement("option");
        option.value = pair[0];
        option.textContent = pair[1];
        select.appendChild(option);
      });
      select.addEventListener("change", function() {
        self.setInsertPlacement(select.value);
        self.showLibraryPanel();
      });
      hint.parentNode.insertBefore(select, hint.nextSibling);
    }
    select.value = this.getInsertPlacement();
    var selected = !!this.selectedId && !!this.findNode(this.selectedId);
    Array.from(select.options).forEach(function(option) {
      if (option.value !== "root") option.disabled = !selected;
    });
  },
  // 游离节点诊断：结构型组件的 props 数组与 children 数量不一致时，
  // 多出来的子节点保存后会被丢弃（即「游离节点」）。列出 id 与修复动作，
  // 不自动改文档，避免误伤。
  renderOrphanDiagnostics() {
    var panel = document.getElementById("wb-diagnostics-body");
    if (!panel) return;
    var box = document.getElementById("wb-orphan-diagnostics");
    if (!box) {
      box = document.createElement("div");
      box.id = "wb-orphan-diagnostics";
      panel.parentNode.insertBefore(box, panel.nextSibling);
    }
    var orphans = [];
    var scan = function(node) {
      var key = alignKeyOf(node.type);
      var list = key && !alignIsPlain(node.type) ? node.props && node.props[key] : null;
      if (Array.isArray(list)) {
        var kids = node.children || [];
        if (list.length !== kids.length) orphans.push(node.id);
      }
      (node.children || []).forEach(function(child) {
        scan(child);
      });
    };
    (this.doc.root || []).forEach(function(node) {
      scan(node);
    });
    if (!orphans.length) {
      box.textContent = "";
      box.hidden = true;
      return;
    }
    box.hidden = false;
    box.textContent = "游离节点（children 与内容数组不一致，保存会丢失）：" + orphans.join("、") + "。修复动作：选中该组件，在检查器中补齐/删除对应项后重新保存。";
  },
  // ---------------- 组件库与插入 ----------------
  // 插入落点：默认「根级」，不再隐式跟随选中容器。可选 root/inside/before/after。
  // 落在选中节点前后时目标若不存在（已删除）自动回退根级，避免游离节点。
  setInsertPlacement(placement) {
    this.insertPlacement = placement;
    this.renderUI();
  },
  // getInsertPlacement 读取当前落点；实例工厂未初始化时按默认根级，
  // 避免改动 index.ts 也能得到确定的默认行为。
  getInsertPlacement() {
    return this.insertPlacement || "root";
  },
  // registerPluginPalette 把启用插件组件注入组件库（docs/06 §5）：
  // meta.plugins = [{type,label,hint,props}]，转成 paletteItems 项 +
  // 「插件组件」分组（types 动态），init 时调用一次（幂等防重复注册）。
  registerPluginPalette() {
    if (this._pluginPaletteRegistered) return;
    this._pluginPaletteRegistered = true;
    var plugins = meta.plugins;
    if (plugins && plugins.length && paletteGroups.every(function(g) {
      return g.key !== "plugins";
    })) {
      var types = paletteItems.filter(function(item) {
        return String(item.type).indexOf("core.") !== 0;
      }).map(function(item) {
        return item.type;
      });
      if (types.length) paletteGroups.push({ key: "plugins", title: "插件组件", types });
    }
  },
  // ---------------- 快照与提交 ----------------
  snapshot() {
    observeGeometrySnapshot(this);
    invalidateGeometry(this);
    this.undoStack.push(JSON.stringify(this.doc));
    if (this.undoStack.length > 100) this.undoStack.shift();
    this.redoStack.length = 0;
    this.saveState = "dirty";
    this.notice = "";
    this.backupDoc();
  },
  undo() {
    cancelGeometry(this);
    var prev = this.undoStack.pop();
    if (!prev) return;
    this.invalidateInspector();
    this.redoStack.push(JSON.stringify(this.doc));
    this.doc = JSON.parse(prev);
    rebaseGeometryJournal(this);
    this.renderTree();
    this.refreshCanvas();
    this.syncInspector();
    this.saveState = "dirty";
    this.notice = "";
    this.backupDoc();
    this.renderUI();
  },
  redo() {
    cancelGeometry(this);
    var next = this.redoStack.pop();
    if (!next) return;
    this.invalidateInspector();
    this.undoStack.push(JSON.stringify(this.doc));
    this.doc = JSON.parse(next);
    rebaseGeometryJournal(this);
    this.renderTree();
    this.refreshCanvas();
    this.syncInspector();
    this.saveState = "dirty";
    this.notice = "";
    this.backupDoc();
    this.renderUI();
  },
  // ---------------- 本地草稿备份（崩溃恢复） ----------------
  // 每次 AST 变更（snapshot/undo/redo）后节流写入 localStorage：
  // 页面误关/崩溃/刷新丢失时可在下次打开时恢复。保存成功即清除。
  backupKey() {
    return "wb-backup-" + meta.pageId + "-" + (meta.saveBase || "page");
  },
  backupDoc() {
    var self = this;
    if (this._backupTimer) return;
    this._backupTimer = setTimeout(function() {
      self._backupTimer = null;
      try {
        localStorage.setItem(self.backupKey(), JSON.stringify({
          doc: self.doc,
          version: self.draftVersion,
          savedAt: Date.now()
        }));
      } catch (e) {
      }
    }, 500);
  },
  clearBackup() {
    if (this._backupTimer) {
      clearTimeout(this._backupTimer);
      this._backupTimer = null;
    }
    try {
      localStorage.removeItem(this.backupKey());
    } catch (e) {
    }
  },
  // maybeOfferBackup 打开编辑器时检测备份：存在且与当前文档不同则浮层提示恢复。
  maybeOfferBackup() {
    var self = this;
    var raw = null;
    try {
      raw = localStorage.getItem(this.backupKey());
    } catch (e) {
      return;
    }
    if (!raw) return;
    var backup = null;
    try {
      backup = JSON.parse(raw);
    } catch (e) {
      return;
    }
    if (!backup || !backup.doc || !Array.isArray(backup.doc.root)) return;
    if (JSON.stringify(backup.doc) === JSON.stringify(this.doc)) return;
    var savedAt = backup.savedAt ? new Date(backup.savedAt).toLocaleString() : "未知时间";
    var banner = document.createElement("div");
    banner.className = "wb-backup-banner";
    var msg = document.createElement("span");
    msg.textContent = "检测到未保存的草稿备份（" + savedAt + "）";
    banner.appendChild(msg);
    var restore = document.createElement("button");
    restore.type = "button";
    restore.className = "wb-btn wb-btn-primary wb-btn-sm";
    restore.textContent = "恢复备份";
    restore.addEventListener("click", function() {
      self.doc = backup.doc;
      rebaseGeometryJournal(self);
      self.draftVersion = backup.version || self.draftVersion;
      self.selectedId = null;
      self.saveState = "dirty";
      self.renderTree();
      self.flushCanvas();
      self.syncInspector();
      self.renderUI();
      banner.remove();
    });
    var discard = document.createElement("button");
    discard.type = "button";
    discard.className = "wb-btn wb-btn-ghost wb-btn-sm";
    discard.textContent = "丢弃";
    discard.addEventListener("click", function() {
      self.clearBackup();
      banner.remove();
    });
    banner.appendChild(restore);
    banner.appendChild(discard);
    document.body.appendChild(banner);
  }
};
export {
  stateMethods
};
