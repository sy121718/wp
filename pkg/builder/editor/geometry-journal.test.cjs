const test = require("node:test");
const assert = require("node:assert/strict");
const hp = require("./src/js/editor/history-patch.ts");

// 测试侧文档视图：真实撤销栈保存浅节点 Patch，这里只还原断言关心的 before 文档。
function manualStep(doc) {
  return { nodeId: '$manual', beforePatch: JSON.stringify(doc), afterPatch: null, changes: [] };
}
function undoStep(self) {
  const step = self.undoStack.pop();
  if (!step) return self.doc;
  self.doc = hp.applyHistoryStep(self.doc, step, -1);
  return self.doc;
}
function docOf(step) {
  if (!step) return { root: [], settings: {} };
  if (typeof step === 'string') return JSON.parse(step);
  if (step.nodeId === '$manual') return JSON.parse(step.beforePatch);
  const out = step.docBefore ? JSON.parse(step.docBefore) : {};
  const built = { ...out, root: [] };
  const ch = step.changes && step.changes[0];
  const raw = ch && (ch.beforePatch || ch.afterPatch);
  if (raw) built.root = [JSON.parse(raw)];
  return built;
}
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
async function setup() {
  const m = await import("./src/js/editor/geometry-journal.ts");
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
      this.undoStack.push(manualStep(this.doc));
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
  assert.equal(docOf(self.undoStack[0]).root[0].props.good, undefined);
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
  assert.equal(docOf(self.undoStack.at(-1)).root[0].props.bad, undefined);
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
  self.doc = undoStep(self);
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
    docOf(self.undoStack[1]).root[0].props.advanced.width.mobile,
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
  assert.equal(docOf(self.undoStack[0]).root[0].props.advanced.offsetX, undefined);
  assert.deepEqual(
    docOf(self.undoStack[1]).root[0].props.advanced.offsetX,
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
      this.undoStack.push(manualStep(this.doc));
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
      undo: self.undoStack.map((s) => docOf(s).settings.step),
      redo: self.redoStack.map((s) => docOf(s).settings.step),
    });
  const apply = (step) => (doc) => ({
    ...structuredClone(doc),
    settings: { step },
  });
  const undo = () => {
    const step = self.undoStack.pop();
    if (!step) return;
    self.redoStack.push(step);
    self.doc = hp.applyHistoryStep(self.doc, step, -1);
    m.rebaseGeometryJournal(self);
  };
  const redo = () => {
    const step = self.redoStack.pop();
    if (!step) return;
    self.undoStack.push(step);
    self.doc = hp.applyHistoryStep(self.doc, step, 1);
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
    self.undoStack.map((s) => docOf(s).settings.step),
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
  {
    let prevDoc = { root: [], settings: { step: 0 } };
    self.undoStack = Array.from({ length: 100 }, (_, step) => {
      const nextDoc = { root: [], settings: { step: step + 1 } };
      const st = hp.makeHistoryStep(prevDoc, nextDoc);
      prevDoc = nextDoc;
      return st;
    });
  }
  const hooks = { validate: async () => {}, present() {}, cancel() {} };
  m.initializeGeometryJournal(self, hooks);
  const prev = self.undoStack.pop();
  self.redoStack.push(prev);
  self.doc = hp.applyHistoryStep(self.doc, prev, -1);
  m.rebaseGeometryJournal(self);
  await m.flushGeometryJournal(self);
  const next = self.redoStack.pop();
  self.undoStack.push(next);
  self.doc = hp.applyHistoryStep(self.doc, next, 1);
  m.rebaseGeometryJournal(self);
  await m.flushGeometryJournal(self);
  m.submitGeometry(self, (doc) => ({ ...doc, settings: { step: 101 } }), hooks);
  await m.flushGeometryJournal(self);
  assert.equal(self.undoStack.length, 100);
  assert.deepEqual(
    self.undoStack.map((s) => docOf(s).settings.step),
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

const compileRejected = (doc, status = 422) =>
  Object.assign(new Error("预览稿无效"), {
    status,
    documentFingerprint: JSON.stringify(doc),
  });
const recoveryHooks = (seen = []) => ({
  async validate(before, after) {
    seen.push([structuredClone(before), structuredClone(after)]);
    if (before.root[0].props.answer === "") throw compileRejected(before);
    if (after.root[0].props.answer === "") throw compileRejected(after);
    if (after.root[0].props.bad) throw new Error("网络暂时失败");
  },
  present() {},
  cancel() {},
});
test("无效中间稿补全后从可靠anchor验证，逐笔撤销保留", async () => {
  const { m, self } = await setup();
  const seen = [];
  const hooks = recoveryHooks(seen);
  m.initializeGeometryJournal(self, hooks);
  m.submitGeometry(self, op("answer", ""), hooks);
  assert.equal(await m.flushGeometryJournal(self), false);
  m.submitGeometry(self, op("question", "问题"), hooks);
  m.submitGeometry(self, op("answer", "<p>答案</p>"), hooks);
  assert.equal(await m.flushGeometryJournal(self), true);
  assert.equal(self.undoStack.length, 3);
  assert.equal(seen.at(-1)[0].root[0].props.answer, undefined);
  const complete = structuredClone(self.doc);
  self.doc = undoStep(self);
  m.rebaseGeometryJournal(self);
  assert.equal(await m.flushGeometryJournal(self), false);
  self.undoStack.push(manualStep(self.doc));
  self.doc = complete;
  m.rebaseGeometryJournal(self);
  assert.equal(await m.flushGeometryJournal(self), true);
});
test("请求身份不匹配422与5xx不能作为无效内容略过", async () => {
  for (const kind of ["mismatch", "server"]) {
    const { m, self } = await setup();
    let fail = true;
    const hooks = {
      async validate(before, after) {
        if (fail)
          throw compileRejected(
            kind === "mismatch" ? before : after,
            kind === "server" ? 503 : 422,
          );
      },
      present() {},
      cancel() {},
    };
    m.submitGeometry(self, op("answer", ""), hooks);
    assert.equal(await m.flushGeometryJournal(self), false);
    m.submitGeometry(self, op("answer", "完整"), hooks);
    assert.equal(await m.flushGeometryJournal(self), false);
    fail = false;
    assert.equal(await m.flushGeometryJournal(self), true);
  }
});
test("跨无效区间Boundary保输入历史并阻保存", async () => {
  const { m, self } = await setup();
  const hooks = {
    ...recoveryHooks(),
    async validate(before, after) {
      if (after.root[0].props.answer === "") throw compileRejected(after);
      throw new m.GeometryBoundaryError("真实越界");
    },
  };
  m.submitGeometry(self, op("answer", ""), hooks);
  await m.flushGeometryJournal(self);
  m.submitGeometry(self, op("answer", "完整"), hooks);
  assert.equal(await m.flushGeometryJournal(self), false);
  assert.equal(self.doc.root[0].props.answer, "完整");
  assert.equal(self.undoStack.length, 2);
});

test("多段无效到有效checkpoint保持完整逐步历史", async () => {
  const { m, self } = await setup();
  const seen = [];
  const hooks = recoveryHooks(seen);
  m.initializeGeometryJournal(self, hooks);
  const states = [structuredClone(self.doc)];
  for (const answer of ["", "B", "", "C"]) {
    m.submitGeometry(self, op("answer", answer), hooks);
    states.push(structuredClone(self.doc));
    assert.equal(await m.flushGeometryJournal(self), answer !== "");
  }
  for (let i = 3; i >= 0; i--) {
    self.doc = undoStep(self);
    m.rebaseGeometryJournal(self);
    assert.deepEqual(self.doc, states[i]);
    assert.equal(
      await m.flushGeometryJournal(self),
      i === 0 || states[i].root[0].props.answer !== "",
    );
  }
  for (let i = 1; i < states.length; i++) {
    const step = hp.makeHistoryStep(self.doc, states[i]);
    if (step) self.undoStack.push(step);
    self.doc = structuredClone(states[i]);
    m.rebaseGeometryJournal(self);
    assert.equal(
      await m.flushGeometryJournal(self),
      states[i].root[0].props.answer !== "",
    );
  }
});
test("99到101条跨无效历史保留唯一anchor及100条撤销", async () => {
  const { m, self } = await setup();
  const hooks = recoveryHooks();
  m.initializeGeometryJournal(self, hooks);
  for (let i = 0; i < 101; i++)
    m.submitGeometry(
      self,
      (d) => {
        const n = op("answer", i === 100 ? "完整" : "")(d);
        n.root[0].props.question = "问题" + i;
        return n;
      },
      hooks,
    );
  assert.equal(await m.flushGeometryJournal(self), true);
  assert.equal(self.undoStack.length, 100);
  self.doc = undoStep(self);
  m.rebaseGeometryJournal(self);
  assert.equal(await m.flushGeometryJournal(self), false);
});
test("网络和500无新增输入可重新请求且不吞内容", async () => {
  for (const status of [undefined, 500]) {
    const { m, self } = await setup();
    let calls = 0;
    const hooks = {
      async validate(before, after) {
        if (++calls === 1)
          throw Object.assign(new Error("暂时失败"), {
            status,
            documentFingerprint: JSON.stringify(after),
          });
      },
      present() {},
      cancel() {},
    };
    m.submitGeometry(self, op("answer", "完整"), hooks);
    assert.equal(await m.flushGeometryJournal(self), false);
    assert.equal(await m.flushGeometryJournal(self), true);
    assert.equal(calls, 2);
    assert.equal(self.undoStack.length, 1);
  }
});

test("容量淘汰的迟到Boundary不误删新历史", async () => {
  const { m, self } = await setup();
  let reject;
  let calls = 0;
  const gate = new Promise((_, r) => (reject = r));
  const hooks = {
    async validate() {
      if (++calls === 1) await gate;
    },
    present() {},
    cancel() {},
  };
  m.submitGeometry(self, op("n", 0), hooks);
  for (let n = 1; n <= 101; n++) m.submitGeometry(self, op("n", n), hooks);
  reject(new m.GeometryBoundaryError("旧失败"));
  assert.equal(await m.flushGeometryJournal(self), true);
  assert.equal(self.doc.root[0].props.n, 101);
  assert.equal(self.undoStack.length, 100);
  assert.equal(docOf(self.undoStack[0]).root[0].props.n, 1);
});
test("消除跨无效区间后普通单步Boundary仍拒绝并重放", async () => {
  const { m, self } = await setup();
  const hooks = {
    ...recoveryHooks(),
    async validate(before, after) {
      if (after.root[0].props.answer === "") throw compileRejected(after);
      if (after.root[0].props.bad) throw new m.GeometryBoundaryError("越界");
    },
  };
  m.submitGeometry(self, op("answer", ""), hooks);
  await m.flushGeometryJournal(self);
  m.submitGeometry(self, op("answer", "完整"), hooks);
  assert.equal(await m.flushGeometryJournal(self), true);
  m.submitGeometry(self, op("bad", true), hooks);
  assert.equal(await m.flushGeometryJournal(self), true);
  assert.equal(self.doc.root[0].props.bad, undefined);
  assert.equal(self.doc.root[0].props.answer, "完整");
  assert.equal(self.undoStack.length, 2);
});

test("文档替换rebase使迟到200和422均失效", async () => {
  for (const status of [200, 422]) {
    const { m, self } = await setup();
    let release;
    const gate = new Promise((r) => (release = r));
    let first = true;
    const hooks = {
      async validate(before, after) {
        if (first) {
          first = false;
          await gate;
          if (status === 422) throw compileRejected(after);
        }
      },
      present() {},
      cancel() {},
    };
    m.submitGeometry(self, op("answer", "旧"), hooks);
    const waiting = m.flushGeometryJournal(self);
    self.doc = {
      root: [{ id: "a", type: "core.heading", props: { answer: "替换" } }],
      settings: {},
    };
    self.undoStack = [];
    m.rebaseGeometryJournal(self);
    release();
    assert.equal(await waiting, false);
    assert.equal(await m.flushGeometryJournal(self), true);
    assert.equal(self.doc.root[0].props.answer, "替换");
  }
});

test("无效区间规范化仍只改原entry且不增加撤销步", async () => {
  const { m, self } = await setup();
  const hooks = {
    async validate(before, after) {
      if (after.root[0].props.answer === "") throw compileRejected(after);
      if (
        after.root[0].props.answer === "完整" &&
        !after.root[0].props.normalized
      ) {
        const doc = structuredClone(after);
        doc.root[0].props.normalized = true;
        return { doc, notice: "规范化" };
      }
    },
    present() {},
    cancel() {},
  };
  m.submitGeometry(self, op("answer", ""), hooks);
  await m.flushGeometryJournal(self);
  m.submitGeometry(self, op("answer", "完整"), hooks);
  assert.equal(await m.flushGeometryJournal(self), true);
  assert.equal(self.undoStack.length, 2);
  assert.equal(self.doc.root[0].props.normalized, true);
  assert.equal(docOf(self.undoStack.at(-1)).root[0].props.answer, "");
  self.doc = undoStep(self);
  m.rebaseGeometryJournal(self);
  assert.equal(await m.flushGeometryJournal(self), false);
});

test('几何回退在前稿重验、普通输入和保存后保留，下一次有效几何提交才消除', async () => {
  const { m, self } = await setup();
  const issues = new Map();
  self.feedback = { fail: (scope, reason) => issues.set(scope, reason), clear: scope => issues.delete(scope) };
  let token = 0;
  const hooks = {
    tokenOf: () => String(token),
    validate: async (_, candidate) => {
      if (candidate.root[0].props.size > 1000) throw new m.GeometryBoundaryError('超出画布');
    },
    rollback() { token++; },
    present() {},
    cancel() {},
  };
  const submit = async width => {
    assert.equal(m.submitGeometry(self, op('size', width), hooks), true);
    assert.equal(await m.flushGeometryJournal(self), true);
  };
  await submit(165);
  for (const width of [1800, 1900]) {
    await submit(width);
    assert.equal(self.doc.root[0].props.size, 165);
    assert.equal(issues.get('geometry'), '超出画布');
    token++;
    assert.equal(await m.flushGeometryJournal(self), true);
    assert.equal(issues.get('geometry'), '超出画布');
  }
  self.snapshot();
  self.doc.root[0].props.text = '继续写入';
  assert.equal(await m.flushGeometryJournal(self), true);
  assert.equal(issues.get('geometry'), '超出画布');
  await submit(170);
  assert.equal(issues.size, 0);
});
