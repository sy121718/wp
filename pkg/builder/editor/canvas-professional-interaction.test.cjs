const test = require("node:test");
const assert = require("node:assert/strict");
const fs = require("node:fs");
const { registerHooks } = require("node:module");

registerHooks({
  resolve(specifier, context, next) {
    if (specifier.endsWith(".js") && context.parentURL?.includes("/src/js/")) {
      const url = new URL(specifier, context.parentURL);
      const ts = url.pathname.slice(0, -3) + ".ts";
      if (fs.existsSync(ts)) return next(new URL("file://" + ts).href, context);
    }
    return next(specifier, context);
  },
});

global.document = {
  getElementById() { return null; },
  querySelector() { return null; },
  querySelectorAll() { return []; },
};

function seed() {
  return {
    settings: {},
    root: [
      { id: "p", type: "core.container", props: {}, children: [
        { id: "a", type: "core.heading", props: { text: "A" } },
        { id: "b", type: "core.heading", props: { text: "B" } },
        { id: "c", type: "core.heading", props: { text: "C" } },
      ] },
      { id: "tabs", type: "core.tabs", props: { tabs: [] }, children: [] },
    ],
  };
}

async function makeEditor() {
  const { nodesMethods } = await import("./src/js/editor/methods/nodes.ts");
  const { canvasMethods } = await import("./src/js/editor/methods/canvas.ts");
  const wb = Object.assign({
    doc: seed(),
    device: "desktop",
    selectedId: "",
    selectedIds: [],
    selectedSlot: null,
    pendingInsertTarget: null,
    undoStack: [],
    redoStack: [],
    snapshots: 0,
    renders: 0,
    alignments: 0,
    snapshot() { this.snapshots++; },
    renderTree() { this.renders++; },
    refreshCanvas() { this.renders++; },
    syncInspector() { this.renders++; },
    renderUI() { this.renders++; },
    markTreeSelection() {},
    highlightInCanvas() {},
    showEdit() {},
    showLibrary() {},
    invalidateInspector() {},
    setNotice(text) { this.notice = text; },
    backupDoc() {},
  }, nodesMethods, canvasMethods);
  return wb;
}

test("selectedIds 多选、主选兼容与 Esc 退出多选", async () => {
  const wb = await makeEditor();
  wb.select("a");
  assert.deepEqual(wb.selectedIds, ["a"]);
  wb.select("b", { additive: true });
  assert.equal(wb.selectedId, "b");
  assert.deepEqual(wb.selectedIds, ["a", "b"]);
  wb.select("c", { additive: true });
  assert.deepEqual(wb.selectedIds, ["a", "b", "c"]);
  assert.equal(wb.exitMultiSelection(), true);
  assert.deepEqual(wb.selectedIds, ["c"]);
  assert.equal(wb.selectedId, "c");
});

test("统一 isInsideTarget 容纳 tabs/slider/dialog/collectionLoop/slot", async () => {
  const wb = await makeEditor();
  for (const type of ["core.container", "core.tabs", "core.accordion", "core.slider", "core.dialog", "core.collectionLoop", "core.slot"]) {
    assert.equal(wb.isInsideTarget({ id: "x", type, props: {} }), true, type);
  }
  assert.equal(wb.isInsideTarget({ id: "h", type: "core.heading", props: {} }), false);
});

test("批量显隐/锁定/删除/成组各只产生一次快照", async () => {
  const batch = await import("./src/js/editor/geometry-batch.ts");
  const wb = await makeEditor();
  wb.selectMany(["a", "b"]);
  const before = wb.snapshots;
  batch.batchToggleSelectionHidden(wb);
  assert.equal(wb.snapshots, before + 1);
  assert.equal(wb.findNode("a").hidden, true);
  assert.equal(wb.findNode("b").hidden, true);
  assert.equal(wb.findNode("c").hidden, undefined);

  batch.batchToggleSelectionLocked(wb);
  assert.equal(wb.snapshots, before + 2);
  assert.equal(wb.findNode("a").locked, true);

  wb.selectMany(["a", "b"]);
  batch.groupSelection(wb);
  assert.equal(wb.snapshots, before + 3);
  const p = wb.findNode("p");
  assert.equal(p.children.length, 2);
  const group = p.children[0];
  assert.equal(group.type, "core.container");
  assert.deepEqual(group.children.map((n) => n.id), ["a", "b"]);
  assert.deepEqual(wb.selectedIds, [group.id]);

  const delBefore = wb.snapshots;
  wb.selectMany(["c", group.id]);
  wb.deleteSelected();
  assert.equal(wb.snapshots, delBefore + 1);
  assert.equal(wb.findNode("c"), null);
  assert.equal(wb.findNode(group.id), null);
  assert.deepEqual(wb.selectedIds, []);
});

test("嵌套上限与后端 MaxNodeDepth 对齐为 10", async () => {
  const geometry = await import("./src/js/editor/geometry.ts");
  assert.equal(geometry.MAX_NEST_DEPTH, 10);
});

test("拖拽求解保留比例与画布约束，提交值按现有单位规则推导", async () => {
  const { solveDragRect, geometryCommitValues } = await import("./src/js/editor/geometry-resize.ts");
  const solved = solveDragRect({
    start: { x: 20, y: 30, width: 100, height: 50 },
    delta: { x: 30, y: 20 },
    handle: "se",
    limits: { minWidth: 20, minHeight: 20, maxWidth: 400, maxHeight: 300 },
    bounds: { x: 0, y: 0, width: 300, height: 300 },
    guides: [{ id: "guide-1", axis: "x", position: 150 }],
    tolerance: 4,
    ratio: 0,
    snapEnabled: true,
    gridActive: true,
    gridStep: 10,
    guideX: [150],
    guideY: [],
    guideTolerance: 14,
    tickTolerance: 6,
  });
  assert.equal(solved.rect.x + solved.rect.width, 150);
  assert.equal(solved.gridSnapped, true);
  const values = geometryCommitValues({
    handle: "se",
    originalPosition: "static",
    position: "absolute",
    device: "desktop",
    rect: solved.rect,
    advanced: {},
    widthUnit: "auto",
    gridSnapped: true,
    targetChanged: false,
    basisWidth: 300,
    basisHeight: 300,
    targetWidth: 300,
    targetHeight: 300,
    definite: true,
    targetDefinite: true,
    marginX: 0,
    marginY: 0,
  });
  assert.equal(values.position, undefined, "正常流仅缩放保持原定位");
  assert.equal(values.width.endsWith("px"), true);
  assert.equal(values.width, "130px");

  const crossCardImageMove = geometryCommitValues({
    handle: "move",
    originalPosition: "static",
    position: "absolute",
    device: "desktop",
    rect: { x: 10, y: 12, width: 390, height: 200 },
    advanced: {
      width: { desktop: "100%" },
      height: { desktop: "200px" },
    },
    widthUnit: "auto",
    gridSnapped: true,
    targetChanged: true,
    basisWidth: 450,
    basisHeight: 400,
    targetWidth: 410,
    targetHeight: 400,
    definite: false,
    targetDefinite: false,
    marginX: 0,
    marginY: 0,
  });
  assert.equal(
    crossCardImageMove.width,
    "100%",
    "跨容器拖放吸附标尺时仍保留原有百分比宽度，不强转 px",
  );
  assert.equal(
    crossCardImageMove.height,
    "200px",
    "跨容器拖放不因 gridSnapped 覆盖原高度单位",
  );
});
