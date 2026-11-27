const test = require("node:test");
const assert = require("node:assert/strict");
async function setup() {
  const m = await import("./assets/js/editor/geometry-journal.js");
  const self = {
    doc: {
      root: [
        {
          id: "a",
          type: "core.heading",
          props: { advanced: { width: { desktop: "100px" } } },
        },
      ],
      settings: {},
    },
    undoStack: [],
    redoStack: [],
    snapshot() {
      m.observeGeometrySnapshot(this);
      this.undoStack.push(JSON.stringify(this.doc));
      this.redoStack = [];
    },
    backupDoc() {},
    renderTree() {},
    syncInspector() {},
    renderUI() {},
  };
  return { m, self };
}
const op = (key, value) => (doc) => {
  const next = structuredClone(doc);
  next.root[0].props[key] = value;
  return next;
};
test("迟到失败移除原操作，重放后继并重建一次撤销", async () => {
  const { m, self } = await setup();
  let reject;
  const gate = new Promise((_, r) => (reject = r));
  let calls = 0;
  const hooks = {
    validate: async (before, after) => {
      if (++calls === 1) await gate;
      if (after.root[0].props.bad) throw new m.GeometryBoundaryError("越界");
    },
    present() {},
    cancel() {},
  };
  m.submitGeometry(self, op("bad", true), hooks);
  m.submitGeometry(self, op("good", 7), hooks);
  reject(new m.GeometryBoundaryError("越界"));
  assert.equal(await m.flushGeometryJournal(self), true);
  assert.equal(self.doc.root[0].props.bad, undefined);
  assert.equal(self.doc.root[0].props.good, 7);
  assert.equal(self.undoStack.length, 1);
  assert.equal(JSON.parse(self.undoStack[0]).root[0].props.good, undefined);
});
test("撤销或加载后旧失败无回写与提示", async () => {
  const { m, self } = await setup();
  let reject;
  const gate = new Promise((_, r) => (reject = r));
  m.submitGeometry(self, op("pending", 1), {
    validate: () => gate,
    present() {},
    cancel() {},
  });
  m.resetGeometryJournal(self);
  self.doc = { root: [], settings: {} };
  reject(new m.GeometryBoundaryError("旧失败"));
  await new Promise((r) => setImmediate(r));
  assert.deepEqual(self.doc, { root: [], settings: {} });
  assert.equal(self.notice, undefined);
});
test("保存等待期间新字段及普通同步修改保留", async () => {
  const { m, self } = await setup();
  let release;
  const gate = new Promise((r) => (release = r));
  let calls = 0;
  const hooks = {
    validate: async () => {
      if (++calls === 1) await gate;
    },
    present() {},
    cancel() {},
  };
  m.submitGeometry(self, op("width", 200), hooks);
  const saving = m.flushGeometryJournal(self);
  m.submitGeometry(self, op("height", 90), hooks);
  self.snapshot();
  self.doc.root[0].name = "新名";
  release();
  assert.equal(await saving, true);
  assert.equal(self.doc.root[0].props.width, 200);
  assert.equal(self.doc.root[0].props.height, 90);
  assert.equal(self.doc.root[0].name, "新名");
  assert.equal(self.undoStack.length, 3);
});
test("响应式叶子重放不覆盖其它端", async () => {
  const { m, self } = await setup();
  const before = structuredClone(self.doc),
    after = structuredClone(before);
  after.root[0].props.advanced.width.mobile = "50%";
  const apply = m.difference(before, after);
  self.doc.root[0].props.advanced.width.tablet = "80%";
  const next = apply(self.doc);
  assert.equal(next.root[0].props.advanced.width.tablet, "80%");
  assert.equal(next.root[0].props.advanced.width.mobile, "50%");
});
test("历史达到100条后仍准确移除失败操作", async () => {
  const { m, self } = await setup();
  self.undoStack = Array.from({ length: 100 }, (_, i) =>
    JSON.stringify({ root: [], settings: { i } }),
  );
  let reject;
  const gate = new Promise((_, r) => (reject = r));
  let first = true;
  const hooks = {
    validate: async () => {
      if (first) {
        first = false;
        await gate;
      }
    },
    present() {},
    cancel() {},
  };
  m.submitGeometry(self, op("bad", 1), hooks);
  m.submitGeometry(self, op("good", 2), hooks);
  reject(new m.GeometryBoundaryError("越界"));
  assert.equal(await m.flushGeometryJournal(self), true);
  assert.equal(self.undoStack.length, 100);
  assert.equal(JSON.parse(self.undoStack.at(-1)).root[0].props.bad, undefined);
  assert.equal(self.doc.root[0].props.good, 2);
});
test("撤销后恢复的待验操作仍校验并移除", async () => {
  const { m, self } = await setup();
  let reject;
  const gate = new Promise((_, r) => (reject = r));
  let calls = 0;
  const hooks = {
    validate: async (_, after) => {
      if (++calls === 1) await gate;
      if (after.root[0].props.bad) throw new m.GeometryBoundaryError("越界");
    },
    present() {},
    cancel() {},
  };
  m.submitGeometry(self, op("bad", true), hooks);
  m.submitGeometry(self, op("good", 7), hooks);
  self.doc = JSON.parse(self.undoStack.pop());
  m.rebaseGeometryJournal(self);
  reject(new m.GeometryBoundaryError("旧失败"));
  assert.equal(await m.flushGeometryJournal(self), true);
  assert.equal(self.doc.root[0].props.bad, undefined);
  assert.equal(self.doc.root[0].props.good, undefined);
});
test("失败重放保留根排序", async () => {
  const { m, self } = await setup();
  self.doc.root.push({ id: "b", type: "core.heading", props: {} });
  let reject;
  const gate = new Promise((_, r) => (reject = r));
  let first = true;
  const hooks = {
    validate: async () => {
      if (first) {
        first = false;
        await gate;
      }
    },
    present() {},
    cancel() {},
  };
  m.submitGeometry(self, op("bad", true), hooks);
  self.snapshot();
  self.doc.root.reverse();
  reject(new m.GeometryBoundaryError("越界"));
  assert.equal(await m.flushGeometryJournal(self), true);
  assert.deepEqual(
    self.doc.root.map((n) => n.id),
    ["b", "a"],
  );
  assert.equal(self.doc.root[1].props.bad, undefined);
});

test("规范化结果同条历史并重放后继字段", async () => {
  const { m, self } = await setup();
  let release;
  const gate = new Promise((r) => (release = r));
  let first = true;
  const hooks = {
    validate: async (before, after) => {
      if (first) {
        first = false;
        await gate;
        const doc = structuredClone(after);
        doc.root[0].props.advanced.width.mobile = "300px";
        return { doc, notice: "已为手机端调整 width：400px → 300px" };
      }
    },
    present() {},
    cancel() {},
  };
  m.submitGeometry(self, op("size", 400), hooks);
  m.submitGeometry(self, op("text", "后继"), hooks);
  release();
  await m.flushGeometryJournal(self);
  assert.equal(self.doc.root[0].props.advanced.width.mobile, "300px");
  assert.equal(self.doc.root[0].props.text, "后继");
  assert.equal(self.undoStack.length, 2);
  assert.equal(
    JSON.parse(self.undoStack[1]).root[0].props.advanced.width.mobile,
    "300px",
  );
  assert.match(self.notice, /手机端/);
});

test("规范化后同叶子后继按新基线重放且每次撤销独立", async () => {
  const { m, self } = await setup();
  let release,
    first = true;
  const gate = new Promise((r) => (release = r));
  const hooks = {
    validate: async (before, after) => {
      if (first) {
        first = false;
        await gate;
        const doc = structuredClone(after);
        doc.root[0].props.advanced.offsetX = {
          desktop: "330px",
          mobile: "50px",
        };
        return { doc, notice: "手机端 offsetX：330px → 50px" };
      }
    },
    present() {},
    cancel() {},
  };
  const initial = JSON.stringify(self.doc);
  m.submitGeometry(
    self,
    (doc) => {
      const next = structuredClone(doc);
      next.root[0].props.advanced.offsetX = { desktop: "330px" };
      return next;
    },
    hooks,
  );
  m.submitGeometry(
    self,
    (doc) => {
      const next = structuredClone(doc);
      next.root[0].props.advanced.offsetX.mobile = "35px";
      return next;
    },
    hooks,
  );
  release();
  assert.equal(await m.flushGeometryJournal(self), true);
  assert.deepEqual(self.doc.root[0].props.advanced.offsetX, {
    desktop: "330px",
    mobile: "35px",
  });
  assert.equal(self.undoStack.length, 2);
  assert.equal(self.undoStack[0], initial);
  assert.deepEqual(
    JSON.parse(self.undoStack[1]).root[0].props.advanced.offsetX,
    { desktop: "330px", mobile: "50px" },
  );
});
test("结构跨父后撤销重做再操作保留每一份历史", async () => {
  const m = await import("./assets/js/editor/geometry-journal.js");
  const self = {
    doc: { root: [], settings: { step: 0 } },
    undoStack: [],
    redoStack: [],
    snapshot() {
      m.observeGeometrySnapshot(this);
      this.undoStack.push(JSON.stringify(this.doc));
      this.redoStack = [];
    },
    backupDoc() {},
    renderTree() {},
    syncInspector() {},
    renderUI() {},
  };
  const hooks = { validate: async () => {}, present() {}, cancel() {} };
  const trace = [];
  const record = (label) =>
    trace.push({
      label,
      current: self.doc.settings.step,
      undo: self.undoStack.map((s) => JSON.parse(s).settings.step),
      redo: self.redoStack.map((s) => JSON.parse(s).settings.step),
    });
  const apply = (step) => (doc) => ({
    ...structuredClone(doc),
    settings: { step },
  });
  const undo = () => {
    const prev = self.undoStack.pop();
    self.redoStack.push(JSON.stringify(self.doc));
    self.doc = JSON.parse(prev);
    m.rebaseGeometryJournal(self);
  };
  const redo = () => {
    const next = self.redoStack.pop();
    self.undoStack.push(JSON.stringify(self.doc));
    self.doc = JSON.parse(next);
    m.rebaseGeometryJournal(self);
  };
  m.initializeGeometryJournal(self, hooks);
  for (let step = 1; step <= 2; step++) {
    m.submitGeometry(self, apply(step), hooks);
    assert.equal(await m.flushGeometryJournal(self), true);
    record("submit" + step);
    undo();
    assert.equal(await m.flushGeometryJournal(self), true);
    record("undo" + step);
    redo();
    assert.equal(await m.flushGeometryJournal(self), true);
    record("redo" + step);
  }
  m.submitGeometry(self, apply(3), hooks);
  assert.equal(await m.flushGeometryJournal(self), true);
  record("submit3");
  assert.deepEqual(
    self.undoStack.map((s) => JSON.parse(s).settings.step),
    [0, 1, 2],
    JSON.stringify(trace),
  );
  for (const expected of [2, 1, 0]) {
    undo();
    assert.equal(await m.flushGeometryJournal(self), true);
    assert.equal(self.doc.settings.step, expected);
  }
});
test("容量100的恢复历史再提交只淘汰最旧快照", async () => {
  const { m, self } = await setup();
  self.doc = { root: [], settings: { step: 100 } };
  self.undoStack = Array.from({ length: 100 }, (_, step) =>
    JSON.stringify({ root: [], settings: { step } }),
  );
  const hooks = { validate: async () => {}, present() {}, cancel() {} };
  m.initializeGeometryJournal(self, hooks);
  const prev = self.undoStack.pop();
  self.redoStack.push(JSON.stringify(self.doc));
  self.doc = JSON.parse(prev);
  m.rebaseGeometryJournal(self);
  await m.flushGeometryJournal(self);
  const next = self.redoStack.pop();
  self.undoStack.push(JSON.stringify(self.doc));
  self.doc = JSON.parse(next);
  m.rebaseGeometryJournal(self);
  await m.flushGeometryJournal(self);
  m.submitGeometry(self, (doc) => ({ ...doc, settings: { step: 101 } }), hooks);
  await m.flushGeometryJournal(self);
  assert.equal(self.undoStack.length, 100);
  assert.deepEqual(
    self.undoStack.map((s) => JSON.parse(s).settings.step),
    Array.from({ length: 100 }, (_, i) => i + 1),
  );
});
test("并发冲刷空日志与已验证日志及时结束", async () => {
  const { m, self } = await setup();
  const hooks = { validate: async () => {}, present() {}, cancel() {} };
  m.initializeGeometryJournal(self, hooks);
  assert.deepEqual(
    await Promise.all([
      m.flushGeometryJournal(self),
      m.flushGeometryJournal(self),
    ]),
    [true, true],
  );
  m.submitGeometry(self, op("ready", true), hooks);
  assert.deepEqual(
    await Promise.all([
      m.flushGeometryJournal(self),
      m.flushGeometryJournal(self),
    ]),
    [true, true],
  );
  assert.equal(self.undoStack.length, 1);
});
test("并发冲刷等待同一待验队列并包含后续编辑", async () => {
  const { m, self } = await setup();
  let release;
  const gate = new Promise((r) => (release = r));
  let calls = 0;
  const hooks = {
    validate: async () => {
      if (++calls === 1) await gate;
    },
    present() {},
    cancel() {},
  };
  m.submitGeometry(self, op("first", 1), hooks);
  const a = m.flushGeometryJournal(self),
    b = m.flushGeometryJournal(self);
  m.submitGeometry(self, op("second", 2), hooks);
  release();
  assert.deepEqual(await Promise.all([a, b]), [true, true]);
  assert.equal(calls, 2);
  assert.equal(self.doc.root[0].props.second, 2);
  assert.equal(self.undoStack.length, 2);
});
