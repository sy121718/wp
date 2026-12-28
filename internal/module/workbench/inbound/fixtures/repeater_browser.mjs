import { inspectorMethods } from "/qa-static/js/editor/methods/inspector.js";
import { treeMethods } from "/qa-static/js/editor/methods/tree.js";
import { stateMethods } from "/qa-static/js/editor/methods/state.js";
import { historyChain } from "/qa-static/js/editor/history-patch.js";
import { bindRepeaterPanel } from "/qa-static/js/editor/methods/controls/repeater.js";
import {
  paletteItems,
  buildInsertNode,
  alignKeyOf,
  configureCatalog,
} from "/qa-static/js/editor/catalog.js";
import {
  paletteSpec,
  alignedRepeaters,
} from "/qa-static/js/editor-app/generated-contracts.js";
configureCatalog({ items: paletteSpec.items || {}, alignedRepeaters });
import { field } from "/qa-static/js/editor/methods/controls/base.js";
import { shortcutsMethods } from "/qa-static/js/editor/methods/shortcuts.js";
import { configureHost } from "/qa-static/js/editor/core.js";
import { rebaseGeometryJournal } from "/qa-static/js/editor/geometry-journal.js";
import { flushGeometryEdits } from "/qa-static/js/editor/geometry-inspector.js";
import { createEditorHost } from "/qa-static/js/editor-app/host.js";
configureHost(createEditorHost({ meta: {}, csrfHeaders: (h) => h }));
const visit = (list, id) => {
  for (const n of list) {
    if (n.id === id) return n;
    const child = visit(n.children || [], id);
    if (child) return child;
  }
  return null;
};

let seq = 0;
let compileSeq = 0;
const status = document.getElementById("qa-status");
const error = document.getElementById("qa-error");
window.addEventListener("error", (e) => {
  error.textContent = e.message;
});
window.addEventListener("unhandledrejection", (e) => {
  error.textContent = String(e.reason);
});
const wb = Object.assign({}, inspectorMethods, {
  toggleLocked: treeMethods.toggleLocked,
  snapshot: stateMethods.snapshot,
  commitPendingHistory: stateMethods.commitPendingHistory,
  undo: stateMethods.undo,
  redo: stateMethods.redo,
  undoStack: [],
  redoStack: [],
  tab: "content",
  device: "desktop",
  findNode(id) {
    return visit(this.doc.root, id);
  },
  findParent(id) {
    const scan = (list) => {
      for (const n of list) {
        if ((n.children || []).some((c) => c.id === id)) return n;
        const p = scan(n.children || []);
        if (p) return p;
      }
      return null;
    };
    return scan(this.doc.root);
  },
  flushCanvas() {},
  async fetchCanvasHTML() {
    const r = await fetch("/qa/compile", {
      method: "POST",
      body: JSON.stringify(this.doc),
    });
    if (!r.ok) throw Error(await r.text());
    return (await r.json()).html;
  },
  makeIdAllocator() {
    return (base) => base + "-qa-" + ++seq;
  },
  backupDoc() {},
  renderTree() {},
  copyNode() {},
  pasteStyle() {},
  duplicate() {},
  copyStyle() {},
  deleteSelected() {},
  refreshFieldHints() {},
  renderUI() {
    document.getElementById("qa-document").textContent = JSON.stringify(
      this.doc,
      null,
      2,
    );
  },
  async patchCanvas() {
    this.commitPendingHistory();
    this.renderUI();
    const at = ++compileSeq;
    const r = await fetch("/qa/compile", {
      method: "POST",
      body: JSON.stringify(this.doc),
    });
    const result = await r.text();
    if (at !== compileSeq) return;
    const n = this.findNode(this.selectedId);
    status.textContent = `${r.ok ? "编译成功" : "编译失败"}；条目 ${n.props[alignKeyOf(n.type)].length}；面板 ${n.children.length}；撤销栈 ${this.undoStack.length}`;
    error.textContent = r.ok ? "" : result;
  },
  refreshCanvas() {
    return this.patchCanvas();
  },
});
function select(type) {
  const n = buildInsertNode(
    paletteItems.find((p) => p.type === type),
    wb.makeIdAllocator(),
  );
  wb.doc = { settings: { layout: { mode: "full" } }, root: [n] };
  wb.selectedId = n.id;
  wb.undoStack = [];
  wb.redoStack = [];
  wb.tab = "content";
  rebaseGeometryJournal(wb);
  wb.syncInspector();
  wb.patchCanvas();
}
document.getElementById("tabs").onclick = () => select("core.tabs");
document.getElementById("accordion").onclick = () => select("core.accordion");
document.getElementById("content").onclick = () => {
  wb.tab = "content";
  wb.syncInspector();
};
document.getElementById("style").onclick = () => {
  wb.tab = "style";
  wb.syncInspector();
};
document.getElementById("rebind").onclick = () =>
  bindRepeaterPanel({
    panel: document.getElementById("inspector-panel"),
    node: wb.doc.root[0],
    self: wb,
  });
document.getElementById("undo").onclick = () => wb.undo();
document.getElementById("redo").onclick = () => wb.redo();
document.getElementById("toast").onclick = () =>
  WBUI.toast("控件已就绪", { type: "success", duration: 3000 });
window.__repeater = {
  wb,
  select,
  settle: () => flushGeometryEdits(wb),
  state: () => {
    const n = wb.findNode(wb.selectedId);
    return {
      node: n,
      key: alignKeyOf(n.type),
      field: alignedRepeaters[n.type].field,
      undo: historyChain(wb.doc, wb.undoStack).slice(0, -1),
      notice: wb.notice || "",
      inputs: [...document.querySelectorAll("[data-wb-rep-input]")].map(
        (e) => e.value,
      ),
    };
  },
  lockAncestor() {
    const n = wb.findNode(wb.selectedId);
    wb.doc.root = [
      {
        id: "locked-parent",
        type: "core.container",
        locked: true,
        props: {},
        children: [n],
      },
    ];
    rebaseGeometryJournal(wb);
  },
  ui: () => ({ changes, deleted, value: choiceNode().props.choice }),
};
select("core.tabs");

// 真实复杂字段入口 + 原生表单入口共享控件。输出只记录交互结果，不复刻控件逻辑。
const uiForm = document.getElementById("qa-ui-form");
const dynamic = document.getElementById("qa-dynamic");
const sampleNode = {
  id: "dynamic-heading",
  type: "core.heading",
  props: { text: "动态字段", choice: "a" },
};
let changes = 0,
  deleted = 0;
const dynamicState = Object.assign(Object.create(wb), {
  doc: { settings: { layout: { mode: "full" } }, root: [sampleNode] },
  selectedId: sampleNode.id,
  undoStack: [],
  redoStack: [],
  snapshot() {
    changes++;
    stateMethods.snapshot.call(this);
  },
  syncInspector() {},
  renderUI() {
    uiStatus();
  },
  patchCanvas() {
    uiStatus();
  },
});
const choiceNode = () => dynamicState.findNode(sampleNode.id);
function uiStatus() {
  document.getElementById("qa-ui-status").textContent =
    `原生 ${uiForm.elements.choice.value}；动态 ${choiceNode().props.choice}；变更 ${changes}；误删 ${deleted}`;
}
function dynamicField() {
  dynamic.replaceChildren();
  field(
    { panel: dynamic, node: choiceNode(), self: dynamicState },
    "动态字段",
    "props.choice",
    "select",
    [
      ["a", "选项 A"],
      ["b", "选项 B"],
      ["c", "选项 C"],
      ["d", "选项 D"],
      ["e", "选项 E"],
      ["z", "选项 Z"],
    ],
  );
}
dynamicField();
uiStatus();
uiForm.addEventListener("change", (e) => {
  if (e.target.id === "qa-native") changes++;
  uiStatus();
});
uiForm.addEventListener("reset", () => setTimeout(uiStatus, 0));
document.getElementById("qa-replace").onclick = () => {
  const keys = WBUI.select.openKeys(document.getElementById("qa-ui"));
  const old = uiForm.elements.choice;
  const replacement = old.closest(".wbs").cloneNode(true);
  old.closest(".wbs").replaceWith(replacement);
  dynamicField();
  WBUI.scan(uiForm);
  WBUI.select.restoreOpen(document.getElementById("qa-ui"), keys);
  uiStatus();
};
document.getElementById("qa-options").onclick = () => {
  for (let i = 1; i <= 20; i++)
    uiForm.elements.choice.add(new Option(`附加选项 ${i}`, `extra-${i}`));
};
document.getElementById("qa-disable").onclick = () => {
  uiForm.elements.choice.disabled = !uiForm.elements.choice.disabled;
};
document.getElementById("qa-set").onclick = () => {
  choiceNode().props.choice = "z";
  rebaseGeometryJournal(dynamicState);
  dynamicField();
  uiStatus();
};
document.addEventListener("keydown", (e) =>
  shortcutsMethods.onKeydown.call(
    {
      deleteSelected() {
        deleted++;
        uiStatus();
      },
      findParent() {
        return null;
      },
    },
    e,
  ),
);
