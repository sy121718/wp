// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
import { meta, initialDoc, hostBlocks } from "./core.js";
import { stateMethods } from "./methods/state.js";
import { canvasMethods } from "./methods/canvas.js";
import { nodesMethods } from "./methods/nodes.js";
import { treeMethods } from "./methods/tree.js";
import { inspectorMethods } from "./methods/inspector.js";
import { apiMethods } from "./methods/api.js";
import { workspaceMethods } from "./methods/workspace.js";
import { panelsMethods } from "./methods/panels.js";
import { shortcutsMethods } from "./methods/shortcuts.js";
import { previewMethods } from "./preview.js";
function workbench(extraMethods) {
  var core = {
    pageId: meta.pageId,
    draftVersion: meta.version,
    doc: initialDoc,
    device: "desktop",
    previewState: "default",
    tab: "content",
    view: "library",
    paletteOpen: { basic: true },
    libraryFilter: "",
    pendingInsertTarget: null,
    immersive: false,
    navigatorOpen: false,
    libraryCategory: "basic",
    filter: "",
    busy: false,
    saveState: "",
    selectedId: "",
    selectedSlot: null,
    notice: "",
    clipboard: null,
    styleClipboard: null,
    undoStack: [],
    redoStack: [],
    meta,
    componentSchemas: {},
    _noticeTimer: void 0,
    _canvasTimer: void 0,
    _backupTimer: void 0,
    _patchSeq: 0,
    _treeRequest: 0,
    _inspectorReq: 0,
    _inspectorNode: null,
    _previewStates: [],
    _pluginPaletteRegistered: false,
    blocks() {
      return hostBlocks();
    },
    get canUndo() {
      return this.undoStack.length > 0;
    },
    get canRedo() {
      return this.redoStack.length > 0;
    },
    statusText() {
      if (this.busy) return "处理中…";
      if (this.notice) return this.notice;
      if (this.saveState === "saved") return "已保存";
      if (this.saveState === "dirty") return "有未保存修改";
      if (this.saveState === "error") return "操作失败";
      return "就绪";
    },
    setNotice(text) {
      var self = this;
      this.notice = text || "";
      this.renderUI();
      clearTimeout(this._noticeTimer);
      if (this.notice) {
        this._noticeTimer = setTimeout(function() {
          self.notice = "";
          self.renderUI();
        }, 6e3);
      }
    }
  };
  return Object.assign(
    core,
    stateMethods,
    canvasMethods,
    nodesMethods,
    treeMethods,
    inspectorMethods,
    apiMethods,
    workspaceMethods,
    panelsMethods,
    shortcutsMethods,
    previewMethods,
    extraMethods || {}
  );
}
function mount(extraMethods) {
  if (window.__wb) return window.__wb;
  var wb = workbench(extraMethods);
  try {
    wb.init();
  } catch (error) {
    wb._initError = error && error.stack || String(error);
    throw error;
  }
  window.__wb = wb;
  window.__wbOpLog = () => {
    try {
      return JSON.parse(localStorage.getItem("go_wp:oplog:v1") || "[]");
    } catch {
      return [];
    }
  };
  window.__wbOpLogClear = () => {
    try {
      localStorage.removeItem("go_wp:oplog:v1");
    } catch {
    }
  };
  wb.meta = meta;
  window.workbench = workbench;
  return wb;
}
export {
  mount,
  workbench
};
