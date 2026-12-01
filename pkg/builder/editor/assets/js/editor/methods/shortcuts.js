// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
import { requestTextPanelFocus } from "./inspector.js";
const shortcutsMethods = {
  // ---------------- 快捷键体系（§5.2） ----------------
  onKeydown(e) {
    var mod = e.ctrlKey || e.metaKey;
    if (e.key === "Escape" && document.querySelector(".wbs.is-open")) {
      window.WBUI.select.closeAll();
      e.preventDefault();
      return;
    }
    var ae = document.activeElement;
    var inField = ae && (ae.tagName === "INPUT" || ae.tagName === "TEXTAREA" || ae.tagName === "SELECT" || ae.isContentEditable || ae.closest && ae.closest(".wbs"));
    if (inField) return;
    if (!mod) {
      if (e.key === "Delete" || e.key === "Backspace") {
        this.deleteSelected();
        e.preventDefault();
      }
      if (e.key === "Escape") {
        var parent = this.findParent(this.selectedId);
        if (parent) this.select(parent.id);
      }
      return;
    }
    switch (e.key.toLowerCase()) {
      case "s":
        this.saveDraft();
        e.preventDefault();
        break;
      // 存草稿
      case "p":
        this.toggleImmersive();
        e.preventDefault();
        break;
      // 聚焦模式
      case "z":
        e.shiftKey ? this.redo() : this.undo();
        e.preventDefault();
        break;
      case "y":
        this.redo();
        e.preventDefault();
        break;
      case "d":
        this.duplicate();
        e.preventDefault();
        break;
      case "c":
        this.copyNode();
        break;
      case "x":
        this.cutNode();
        break;
      case "v":
        if (e.shiftKey) this.pasteStyle();
        else this.pasteInto("");
        break;
    }
  },
  init() {
    var self = this;
    window.__wb = this;
    this.registerPluginPalette();
    this.initWorkspace();
    this.setDevice(this.device);
    this.initPreviewControls();
    this.renderPalette();
    this.renderTree();
    this.renderUI();
    this.maybeOfferBackup();
    if (this.loadMediaList) this.loadMediaList();
    document.addEventListener("keydown", function(e) {
      self.onKeydown(e);
    });
    window.addEventListener("message", function(ev) {
      var canvas = document.getElementById("wb-canvas");
      if (ev.origin !== window.location.origin || !canvas || ev.source !== canvas.contentWindow || !ev.data || self.immersive) return;
      if (ev.data.type === "wb-select" && ev.data.id) {
        self.select(ev.data.id, { scroll: false });
        return;
      }
      if (ev.data.type === "wb-slot-select") {
        self.selectSlotFrame(ev.data);
        return;
      }
      if (ev.data.type === "wb-insert-here" && ev.data.id) {
        var node = self.findNode(ev.data.id);
        self.pendingInsertTarget = {
          id: ev.data.id,
          placement: node && node.type === "core.container" ? "inside" : "after"
        };
        self.showLibrary();
        return;
      }
      if (ev.data.type === "wb-canvas-drop" && ev.data.nodeID) {
        var t = ev.data.targetID ? self.findNode(ev.data.targetID) : null;
        var placement = ev.data.placement;
        if (t && t.type === "core.container" && ev.data.inMiddle) placement = "inside";
        if (!t) return;
        self.moveNode(ev.data.nodeID, ev.data.targetID, placement);
      }
      if (ev.data.type === "wb-open-text-panel" && typeof ev.data.id === "string") {
        var textNode = self.findNode(ev.data.id);
        if (!textNode || textNode.type !== "core.text" || textNode.locked || self.selectedSlot) return;
        self.tab = "content";
        requestTextPanelFocus(self, textNode);
        self.select(textNode.id, { scroll: false });
        return;
      }
      if (ev.data.type === "wb-edit-text" && ev.data.id) {
        var node = self.findNode(ev.data.id);
        if (!node || node.type === "core.text" || typeof ev.data.text !== "string") return;
        var textField = self.textFieldOf(node.type);
        if (textField) {
          self.snapshot();
          node.props = node.props || {};
          node.props[textField] = ev.data.text.slice(0, 2e3);
          self.saveState = "dirty";
          self.backupDoc();
          self.invalidateInspector();
          self.showEditPanel();
          self.renderTree();
          self.refreshCanvas();
          self.renderUI();
        }
      }
      if (ev.data.type === "wb-edit-field" && ev.data.id && typeof ev.data.field === "string") {
        if (typeof ev.data.value !== "string") return;
        self.applyCanvasField(ev.data.id, ev.data.field, ev.data.value);
        return;
      }
      if (ev.data.type === "wb-ctx" && ev.data.id) {
        self.handleCanvasCtx(ev.data.id, ev.data.op, ev.data.value);
      }
    });
    var search = document.querySelector("#wb-navigator .wb-search");
    if (search) search.addEventListener("input", function() {
      self.filter = search.value;
      self.renderTree();
    });
    var treeSearch = document.querySelector("[data-wb-tree-search]");
    var treeToggle = treeSearch ? treeSearch.querySelector(".wb-tree-search-toggle") : null;
    if (treeSearch && treeToggle && search) {
      var setTreeSearchOpen = function(open) {
        treeSearch.classList.toggle("is-open", open);
        treeToggle.setAttribute("aria-expanded", open ? "true" : "false");
        if (open) {
          search.focus();
        }
      };
      treeToggle.addEventListener("click", function() {
        setTreeSearchOpen(!treeSearch.classList.contains("is-open"));
      });
      search.addEventListener("keydown", function(e) {
        if (e.key === "Escape") {
          if (search.value) {
            search.value = "";
            self.filter = "";
            self.renderTree();
          } else {
            setTreeSearchOpen(false);
          }
          e.stopPropagation();
        }
      });
      search.addEventListener("blur", function() {
        if (!search.value) {
          setTreeSearchOpen(false);
        }
      });
      document.addEventListener("keydown", function(e) {
        if (e.key !== "/" || e.ctrlKey || e.metaKey || e.altKey) return;
        var ae = document.activeElement;
        var inField = ae && (ae.tagName === "INPUT" || ae.tagName === "TEXTAREA" || ae.tagName === "SELECT" || ae.isContentEditable || ae.closest && ae.closest(".wbs"));
        if (inField) return;
        if (treeSearch.closest(".is-hidden")) {
          self.toggleNavigator(true);
        }
        setTreeSearchOpen(true);
        e.preventDefault();
      });
    }
    var tabButtons = document.querySelectorAll(".wb-tabs [data-tab]");
    tabButtons.forEach(function(button) {
      button.addEventListener("click", function() {
        self.tab = button.dataset.tab;
        self.syncInspector();
        if (self.tab === "motion") self.replayCanvasMotion();
      });
    });
    var back = document.getElementById("wb-back-library");
    if (back) back.addEventListener("click", function() {
      self.showLibrary();
    });
    var libSearch = document.getElementById("wb-library-search");
    if (libSearch) libSearch.addEventListener("input", function() {
      self.libraryFilter = libSearch.value;
      self.renderPalette();
    });
    document.querySelectorAll(".wb-lib-tabs button").forEach(function(btn) {
      btn.addEventListener("click", function() {
        document.querySelectorAll(".wb-lib-tabs button").forEach(function(b) {
          b.classList.toggle("is-active", b === btn);
        });
        var tab = btn.dataset.libtab;
        var p1 = document.getElementById("wb-palette");
        var p2 = document.getElementById("wb-palette-blocks");
        var p3 = document.getElementById("wb-palette-seo");
        if (p1) p1.hidden = tab !== "components";
        if (p2) p2.hidden = tab !== "blocks";
        if (p3) p3.hidden = tab !== "seo";
      });
    });
    if (this.initMediaPicker) this.initMediaPicker();
    var controls = {
      "wb-device-desktop": function() {
        self.setDevice("desktop");
      },
      "wb-device-tablet": function() {
        self.setDevice("tablet");
      },
      "wb-device-mobile": function() {
        self.setDevice("mobile");
      },
      "wb-save-draft": function() {
        self.saveDraft();
      },
      "wb-publish": function() {
        self.buildAndPublish();
      },
      "wb-undo": function() {
        self.undo();
        self.renderUI();
      },
      "wb-redo": function() {
        self.redo();
        self.renderUI();
      }
    };
    Object.keys(controls).forEach(function(id) {
      var button = document.getElementById(id);
      if (button) button.addEventListener("click", controls[id]);
    });
    var frame = document.getElementById("wb-canvas");
    if (frame instanceof HTMLIFrameElement) {
      const loaded = () => {
        delete frame.dataset.canvasLoading;
        self.bindCanvasDrop();
        self.syncPreviewControls();
        self.markTreeSelection();
        self.syncCanvasState();
      };
      frame.addEventListener("load", loaded);
      if (frame.contentDocument?.readyState === "complete") loaded();
    }
    this.syncCanvasState();
  },
  toggleImmersive() {
    this.setPreviewMode(!this.immersive);
  }
};
export {
  shortcutsMethods
};
