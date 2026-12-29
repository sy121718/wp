// 撤销栈增量补丁、500ms 同字段合并、redo 先落定 pending、孤儿节点修复与空闲自动保存。
const test = require("node:test");
const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const { registerHooks } = require("node:module");

registerHooks({
  resolve(specifier, context, next) {
    if (specifier.endsWith(".js") && context.parentURL && context.parentURL.includes("/src/js/")) {
      const url = new URL(specifier, context.parentURL);
      const ts = url.pathname.slice(0, -3) + ".ts";
      if (fs.existsSync(ts)) return next(new URL("file://" + ts).href, context);
    }
    return next(specifier, context);
  },
});

// 最小 DOM / 浏览器全局桩：仅满足导入期与 render 回调的空操作。
function installDomStubs() {
  const el = () => ({
    style: {}, dataset: {}, hidden: false, textContent: "", innerHTML: "",
    setAttribute() {}, getAttribute() { return ""; }, appendChild() {}, remove() {},
    addEventListener() {}, querySelector() { return null; }, querySelectorAll() { return []; },
    classList: { toggle() {}, add() {}, remove() {} },
  });
  globalThis.document = {
    getElementById() { return null; }, querySelector() { return null; }, querySelectorAll() { return []; },
    createElement: el, body: { appendChild() {} }, addEventListener() {},
  };
  globalThis.window = {
    location: { href: "http://localhost/", origin: "http://localhost" },
    addEventListener() {}, matchMedia() { return { matches: false }; },
  };
  globalThis.localStorage = { getItem() { return null; }, setItem() {}, removeItem() {} };
}

const hp = require("./src/js/editor/history-patch.ts");

function sampleDoc() {
  return {
    settings: { seo: { title: "T" } },
    root: [
      { id: "a", type: "core.heading", props: { text: "A" }, children: [] },
      { id: "b", type: "core.text", props: { text: "B" }, children: [] },
    ],
  };
}

test("增量补丁只包含脏节点且 undo/redo 往返一致", () => {
  const base = sampleDoc();
  const capture = hp.captureDocument(base);
  const next = structuredClone(base);
  next.root[0].props.text = "A2";
  const step = hp.makeHistoryStepFromCapture(capture, next);
  assert.ok(step);
  assert.equal(step.changes.length, 1);
  assert.equal(step.changes[0].nodeId, "a");
  assert.deepEqual(step.changes[0].fields, ["props.text"]);
  assert.equal(step.docBefore, undefined, "顶层设置未变时不应整文档序列化");
  assert.equal(step.structural, undefined);
  const undone = hp.applyHistoryStep(next, step, -1);
  assert.deepEqual(undone, base);
  const redone = hp.applyHistoryStep(undone, step, 1);
  assert.deepEqual(redone, next);
});

test("同节点同字段 500ms 内合并，不同字段或超时不合并", () => {
  const base = sampleDoc();
  const capture = hp.captureDocument(base);
  const mid = structuredClone(base);
  mid.root[0].props.text = "A2";
  const first = hp.makeHistoryStepFromCapture(capture, mid);
  const mid2 = structuredClone(mid);
  mid2.root[0].props.text = "A3";
  const second = hp.makeHistoryStepFromCapture(hp.captureDocument(mid), mid2);
  assert.equal(hp.mergeHistoryStep(first, second), true);
  assert.equal(first.changes.length, 1);
  assert.equal(JSON.parse(first.changes[0].afterPatch).props.text, "A3");

  const otherField = structuredClone(mid2);
  otherField.root[0].props.color = "#f00";
  const third = hp.makeHistoryStepFromCapture(hp.captureDocument(mid2), otherField);
  assert.equal(hp.mergeHistoryStep(first, third), false);

  first.at = Date.now() - 600;
  const fourth = hp.makeHistoryStepFromCapture(hp.captureDocument(otherField), otherField);
  const late = hp.makeHistoryStepFromCapture(hp.captureDocument(sampleDoc()), mid);
  assert.equal(hp.mergeHistoryStep(first, late || fourth), false);
});

test("结构变化（children 列表）标记 structural", () => {
  const base = sampleDoc();
  const capture = hp.captureDocument(base);
  const next = structuredClone(base);
  next.root[0].children.push({ id: "c", type: "core.text", props: { text: "C" }, children: [] });
  const step = hp.makeHistoryStepFromCapture(capture, next);
  assert.equal(step.structural, true);
  const undone = hp.applyHistoryStep(next, step, -1);
  assert.deepEqual(undone.root[0].children || [], []);
});

test("redo 前先提交 pending 历史步", async () => {
  installDomStubs();
  const { stateMethods } = await import("./src/js/editor/methods/state.ts");
  const doc = sampleDoc();
  const redoDoc = structuredClone(doc);
  redoDoc.root[1].props.text = "B-redo";
  const redoStep = hp.makeHistoryStep(doc, redoDoc);
  const self = {
    doc: structuredClone(doc),
    undoStack: [],
    redoStack: [redoStep],
    saveState: "",
    notice: "",
    selectedId: "",
    busy: false,
    draftVersion: 1,
    backupDoc() {},
    renderTree() {},
    refreshCanvas() {},
    syncInspector() {},
    renderUI() {},
    invalidateInspector() {},
    scheduleAutoSave() {},
    statusText() { return ""; },
    saveDraft() { return Promise.resolve(true); },
  };
  // 模拟 snapshot：留下待提交的编辑快照（未提交前直接触发 redo）。
  stateMethods.snapshot.call(self);
  self.doc.root[0].props.text = "A-pending";
  // fresh snapshot 会清空 redoStack；这里重新放入待重做步以验证「先提交 pending 再 redo」。
  self.redoStack = [redoStep];
  stateMethods.redo.call(self);
  // pending 已落成一步，且 redo 已应用。
  assert.equal(self.doc.root[1].props.text, "B-redo");
  assert.equal(self.undoStack.length, 2);
  assert.notEqual(self.undoStack[0].nodeId, "$pending");
  assert.equal(self.undoStack[0].changes[0].nodeId, "a");
});

test("孤儿节点修复补齐内容数组与 children 并返回未修复清单", async () => {
  const catalog = await import("./src/js/editor/catalog.ts");
  catalog.configureCatalog({
    items: {
      "core.tabs": {
        type: "core.tabs",
        label: "页签",
        hint: "",
        category: "basic",
        defaultProps: { tabs: [{ label: "默认" }] },
      },
    },
    alignedRepeaters: { "core.tabs": { alignKey: "tabs", field: "label", noun: "页签", label: "标签" } },
  });
  let seq = 0;
  const alloc = (base) => base + "-" + ++seq;
  const doc = {
    settings: {},
    root: [
      {
        id: "t1",
        type: "core.tabs",
        props: { tabs: [{ label: "一" }] },
        children: [
          { id: "p1", type: "core.text", props: { text: "1" }, children: [] },
          { id: "p2", type: "core.text", props: { text: "2" }, children: [] },
        ],
      },
      {
        id: "t2",
        type: "core.tabs",
        props: { tabs: [{ label: "一" }, { label: "二" }] },
        children: [{ id: "q1", type: "core.text", props: { text: "1" }, children: [] }],
      },
    ],
  };
  const result = catalog.repairOrphanNodes(doc, alloc);
  assert.deepEqual(result.repaired.sort(), ["t1", "t2"]);
  assert.equal(result.skipped.length, 0);
  assert.equal(result.doc.root[0].props.tabs.length, 2);
  assert.equal(result.doc.root[1].props.tabs.length, 2);
  assert.equal(result.doc.root[1].children.length, 2);
  // 原文档不被就地修改
  assert.equal(doc.root[0].props.tabs.length, 1);
  assert.equal(doc.root[1].children.length, 1);
});

test("空闲自动保存复用 saveDraft 并在 5 秒后触发", async () => {
  installDomStubs();
  const { apiMethods, AUTO_SAVE_IDLE_MS } = await import("./src/js/editor/methods/api.ts");
  assert.equal(AUTO_SAVE_IDLE_MS, 5000);
  const timers = [];
  const origSet = globalThis.setTimeout;
  const origClear = globalThis.clearTimeout;
  globalThis.setTimeout = (fn, ms) => { timers.push({ fn, ms, cleared: false }); return timers.length; };
  globalThis.clearTimeout = (id) => { if (timers[id - 1]) timers[id - 1].cleared = true; };
  try {
    let saves = 0;
    const self = {
      saveState: "dirty",
      busy: false,
      saveDraft() { saves++; return Promise.resolve(true); },
    };
    apiMethods.scheduleAutoSave.call(self);
    assert.equal(timers.length, 1);
    assert.equal(timers[0].ms, 5000);
    timers[0].fn();
    assert.equal(saves, 1);
    // 已保存状态不再排程
    self.saveState = "saved";
    apiMethods.scheduleAutoSave.call(self);
    assert.equal(timers.length, 1);
  } finally {
    globalThis.setTimeout = origSet;
    globalThis.clearTimeout = origClear;
  }
});

test("未提交 snapshot 后立即 submitGeometry 不丢失前一次撤销步", async () => {
  installDomStubs();
  const { stateMethods } = await import("./src/js/editor/methods/state.ts");
  const { submitGeometry } = await import("./src/js/editor/geometry-journal.ts");
  const doc = sampleDoc();
  const self = {
    doc: structuredClone(doc),
    undoStack: [],
    redoStack: [],
    saveState: "",
    notice: "",
    selectedId: "",
    selectedIds: [],
    busy: false,
    draftVersion: 1,
    findNode(id) { return this.doc.root.find((n) => n.id === id) || null; },
    backupDoc() {},
    renderTree() {},
    refreshCanvas() {},
    syncInspector() {},
    renderUI() {},
    invalidateInspector() {},
    scheduleAutoSave() {},
    statusText() { return ""; },
    saveDraft() { return Promise.resolve(true); },
  };
  self.snapshot = stateMethods.snapshot;
  self.commitPendingHistory = stateMethods.commitPendingHistory;
  self.undo = stateMethods.undo;

  // 第一步：普通编辑留待提交快照（未落定）
  stateMethods.snapshot.call(self);
  self.doc.root[0].props.text = "A-edited";

  // 第二步：立刻提交几何修改（触发首次创建 Journal）
  const hooks = {
    validate: async () => {},
    present() {},
    cancel() {},
    deviceOf: () => "desktop",
    tokenOf: () => "desktop:0",
  };
  submitGeometry(
    self,
    (d) => {
      const next = structuredClone(d);
      next.root[1].props.text = "B-dragged";
      return next;
    },
    hooks,
  );

  assert.equal(self.undoStack.length, 2);
  assert.equal(self.undoStack.some((s) => s.nodeId === "$pending"), false);

  stateMethods.undo.call(self);
  assert.equal(self.doc.root[1].props.text, "B");
  assert.equal(self.doc.root[0].props.text, "A-edited");

  stateMethods.undo.call(self);
  assert.equal(self.doc.root[0].props.text, "A");
});

test("连续编辑累加脏节点不清空且 undo 标记整页收敛", async () => {
  installDomStubs();
  const { stateMethods } = await import("./src/js/editor/methods/state.ts");
  const doc = sampleDoc();
  const self = {
    doc: structuredClone(doc),
    undoStack: [],
    redoStack: [],
    saveState: "",
    notice: "",
    selectedId: "",
    selectedIds: [],
    busy: false,
    draftVersion: 1,
    findNode(id) { return this.doc.root.find((n) => n.id === id) || null; },
    backupDoc() {},
    renderTree() {},
    refreshCanvas() {},
    syncInspector() {},
    renderUI() {},
    invalidateInspector() {},
    scheduleAutoSave() {},
    statusText() { return ""; },
    saveDraft() { return Promise.resolve(true); },
  };
  stateMethods.snapshot.call(self);
  self.doc.root[0].props.text = "A2";
  stateMethods.snapshot.call(self);
  self.doc.root[1].props.text = "B2";
  stateMethods.commitPendingHistory.call(self);

  assert.ok(self._pendingPatchIds instanceof Set);
  assert.equal(self._pendingPatchIds.has("a"), true);
  assert.equal(self._pendingPatchIds.has("b"), true);

  self._canvasNeedsFull = false;
  stateMethods.undo.call(self);
  assert.equal(self._canvasNeedsFull, true);
  assert.equal(self.doc.root[1].props.text, "B");

  self._canvasNeedsFull = false;
  stateMethods.undo.call(self);
  assert.equal(self._canvasNeedsFull, true);
  assert.equal(self.doc.root[0].props.text, "A");
});

test("首次编辑卡片撤销后精确恢复缺省 children，重做和冲突重放保留整棵模板", () => {
  for (const shape of [{}, {children:[]}]) {
    const base = {settings:{},root:[{id:"list",type:"core.articleList",props:{},...shape}]};
    const capture = hp.captureDocument(base);
    const next = structuredClone(base);
    next.root[0].children = [{id:"card",type:"core.container",children:[
      {id:"title",type:"core.heading",bindings:{text:{field:"article.title"}}},
      {id:"empty",type:"core.container",children:[]}
    ]}];
    const step = hp.makeHistoryStepFromCapture(capture,next);
    const undone = hp.applyHistoryStep(next,step,-1);
    assert.deepEqual(undone,base);
    assert.deepEqual(hp.applyHistoryStep(undone,step,1),next);
    assert.deepEqual(hp.replayStepOntoLatest(base,next,capture),next);
  }
});

test("重做后立即改同一字段，撤销只还原本次编辑",async()=>{
  installDomStubs();
  const {stateMethods}=await import("./src/js/editor/methods/state.ts");
  const self={doc:sampleDoc(),undoStack:[],redoStack:[],selectedId:"",selectedIds:[],
    backupDoc(){},invalidateInspector(){},renderTree(){},refreshCanvas(){},syncInspector(){},renderUI(){}};
  function edit(text) {
    stateMethods.snapshot.call(self);
    self.doc.root[0].props.text=text;
    stateMethods.commitPendingHistory.call(self);
  }
  edit("按钮");
  stateMethods.undo.call(self);
  stateMethods.redo.call(self);
  edit("");
  assert.equal(self.undoStack.length,2);
  stateMethods.undo.call(self);
  assert.equal(self.doc.root[0].props.text,"按钮");
});

test("实例发布和保存即返回的区块只接受手动保存，本站布局与区块的备份按实际文档隔离", async () => {
  installDomStubs();
  const { apiMethods } = await import("./src/js/editor/methods/api.ts");
  const { meta, draftBackupKey } = await import("./src/js/editor/core.ts");
  const original = { ...meta };
  const self = { saveState: "dirty", saveDraft() { assert.fail("不能自动发布或离开画布"); } };
  try {
    const template = { target: { type: "template" }, pageId: "t1", entityId: "42" };
    assert.equal(draftBackupKey(template), draftBackupKey({ ...template, entityId: "43" }));
    assert.notEqual(draftBackupKey(template), draftBackupKey({ ...template, pageId: "t2" }));
    for (const type of ["instance", "block"]) {
      Object.assign(meta, { target: { type }, pageId: "i1", entityId: "42", returnUrl: type === "block" ? "/admin/products/edit" : "" });
      apiMethods.scheduleAutoSave.call(self);
      assert.equal(self._autoSaveTimer, undefined);
      assert.notEqual(draftBackupKey(meta), draftBackupKey({ ...meta, pageId: "i2" }));
    }
  } finally {
    clearTimeout(self._autoSaveTimer);
    for (const key of Object.keys(meta)) delete meta[key];
    Object.assign(meta, original);
  }
});
