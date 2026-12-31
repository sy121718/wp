const test = require("node:test");
const assert = require("node:assert/strict");
const fs = require("node:fs");
const { registerHooks } = require("node:module");
// 映射源码依赖，不写正式构建产物。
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
const measured = [];
const canvas = {
  clientWidth: 1280,
  clientHeight: 700,
  dataset: {},
  contentDocument: { documentElement: { clientWidth: 1280 } },
};
function dom() {
  global.document = {
    getElementById(id) {
      return id === "wb-canvas" ? canvas : null;
    },
    querySelector() {
      return null;
    },
    body: { append() {} },
    createElement() {
      const f = {
        style: {},
        setAttribute() {},
        remove() {},
        contentDocument: {
          fonts: { ready: Promise.resolve() },
          images: [],
          querySelectorAll() {
            return [];
          },
          body: {
            children: [],
            querySelectorAll() {
              return [];
            },
            getBoundingClientRect() {
              return { bottom: 700 };
            },
          },
          documentElement: { clientHeight: 700 },
        },
      };
      Object.defineProperty(f, "srcdoc", {
        set(html) {
          measured.push({ width: f.style.width, height: f.style.height });
          if (html.includes("OVERFLOW")) {
            const d = f.contentDocument;
            const root = {
              classList: ["sky-c-a"],
              ownerDocument: d,
              parentElement: null,
              offsetWidth: 2000,
              offsetHeight: 40,
              offsetParent: null,
              childNodes: [],
              querySelectorAll() {
                return [];
              },
              closest() {
                return null;
              },
              getBoundingClientRect() {
                return {
                  x: 0,
                  y: 0,
                  left: 0,
                  top: 0,
                  right: 2000,
                  bottom: 40,
                  width: 2000,
                  height: 40,
                };
              },
            };
            d.defaultView = {
              getComputedStyle() {
                return {
                  visibility: "visible",
                  display: "block",
                  opacity: "1",
                  overflowX: "visible",
                  overflowY: "visible",
                  position: "static",
                  left: "0px",
                  top: "0px",
                };
              },
            };
            d.querySelectorAll = () => [root];
            Object.assign(d.documentElement, {
              clientWidth: 1280,
              getBoundingClientRect() {
                return { left: 0, top: 0 };
              },
              clientLeft: 0,
              clientTop: 0,
            });
          }
          queueMicrotask(() => f.onload());
        },
      });
      return f;
    },
  };
  global.DOMParser = class {
    parseFromString(html) {
      return {
        querySelectorAll() {
          return [];
        },
        documentElement: { outerHTML: html },
      };
    }
  };
  global.window = {};
}
async function setup() {
  dom();
  const journal = await import("./src/js/editor/geometry-journal.ts");
  const inspector = await import("./src/js/editor/geometry-inspector.ts");
  const state = await import("./src/js/editor/methods/state.ts");
  const core = await import("./src/js/editor/core.ts");
  const api = await import("./src/js/editor/methods/api.ts");
  const epoch = await import("./src/js/editor/geometry-epoch.ts");
  const requests = [];
  const self = {
    doc: {
      root: [{ id: "a", type: "core.faq", props: { answer: "初始" } }],
      settings: {},
    },
    device: "desktop",
    selectedId: "a",
    undoStack: [],
    redoStack: [],
    notice: "",
    busy: false,
    draftVersion: 1,
    renderTree() {},
    syncInspector() {},
    renderUI() {},
    backupDoc() {},
    clearBackup() {},
    flushCanvas() {},
    patchCanvas() {},
    setNotice(t) {
      this.notice = t;
    },
    findNode(id) {
      return this.doc.root.find((n) => n.id === id);
    },
    findParent() {
      return null;
    },
    snapshot() {
      journal.observeGeometrySnapshot(this);
      this.undoStack.push(JSON.stringify(this.doc));
      epoch.invalidateGeometry(this);
    },
    async fetchCanvasHTML() {
      const doc = structuredClone(this.doc);
      requests.push(doc);
      if (doc.root[0]?.props.answer === "")
        throw Object.assign(new Error("422"), {
          status: 422,
          documentFingerprint: JSON.stringify(doc),
        });
      return "<html></html>";
    },
  };
  Object.assign(self, api.apiMethods);
  inspector.initializeGeometry(self);
  return { journal, inspector, state, core, self, requests };
}
test("真实hooks从可靠anchor补全且200后测量三端", async () => {
  const { inspector, self, requests } = await setup();
  measured.length = 0;
  await inspector.commitGeometryEdit(self, self.findNode("a"), {
    "props.answer": "",
  });
  assert.equal(await inspector.flushGeometryEdits(self), false);
  await inspector.commitGeometryEdit(self, self.findNode("a"), {
    "props.answer": "完整",
  });
  assert.equal(await inspector.flushGeometryEdits(self), true);
  assert.equal(self.undoStack.length, 2);
  assert.equal(requests.at(-2).root[0].props.answer, "初始");
  for (const w of [1280, 768, 375])
    assert.ok(measured.some((s) => s.width === w + "px" && s.height === canvas.clientHeight + "px"));
});
test("真实setDevice ABA使挂起200/422/规范化证明失效", async () => {
  for (const outcome of ["200", "422", "normalized"]) {
    const { journal, state, self } = await setup();
    let release;
    const gate = new Promise((r) => (release = r));
    let calls = 0;
    const epoch = await import("./src/js/editor/geometry-epoch.ts");
    const hooks = {
      deviceOf: () => self.device,
      tokenOf: () => self.device + ":" + epoch.geometryEpoch(self),
      async validate(before, after) {
        if (++calls === 1) {
          await gate;
          if (outcome === "422")
            throw Object.assign(new Error("迟到422"), {
              status: 422,
              documentFingerprint: JSON.stringify(after),
            });
          if (outcome === "normalized") {
            after.root[0].props.answer = "旧规范化";
            return { doc: after, notice: "旧提示" };
          }
        }
      },
      present() {},
      cancel() {},
    };
    journal.resetGeometryJournal(self);
    journal.submitGeometry(
      self,
      (d) => {
        const n = structuredClone(d);
        n.root[0].props.answer = "新";
        return n;
      },
      hooks,
    );
    const saving = journal.flushGeometryJournal(self);
    self.selectedId = "";
    state.stateMethods.setDevice.call(self, "mobile");
    state.stateMethods.setDevice.call(self, "desktop");
    release();
    assert.equal(await saving, false);
    assert.equal(self.doc.root[0].props.answer, "新");
    assert.notEqual(self.notice, "旧提示");
    assert.equal(await journal.flushGeometryJournal(self), true);
  }
});
test("真实saveDraft/publishFlow等待恢复并向宿主提交精确JSON", async () => {
  const { inspector, core, self } = await setup();
  const saved = [],
    published = [];
  core.configureHost({
    save(wb, json) {
      saved.push(json);
      return Promise.resolve({ version: 2 });
    },
    afterSave() {},
    onSaved() {},
    publish(wb) {
      published.push(JSON.stringify(wb.doc));
      return true;
    },
  });
  await inspector.commitGeometryEdit(self, self.findNode("a"), {
    "props.answer": "",
  });
  // 几何日志未收敛不再阻断保存（改造任务书 P0-1）：照常落库并交宿主。
  assert.equal(await self.saveDraft(), true);
  assert.equal(await self.publishFlow(), true);
  await inspector.commitGeometryEdit(self, self.findNode("a"), {
    "props.answer": "完整",
  });
  const saving = self.saveDraft();
  await inspector.commitGeometryEdit(self, self.findNode("a"), {
    "props.question": "继续输入",
  });
  assert.equal(await saving, true);
  // 第一次几何未收敛时的点击也已落库（P0-1：一次点击必落库），随后是最新文档。
  assert.equal(saved.length, 2);
  assert.equal(saved[1], JSON.stringify(self.doc));
  assert.equal(await self.publishFlow(), true);
  // 同上：第一次未收敛时的调用也已交宿主，随后是最新文档快照。
  assert.equal(published.length, 2);
  assert.equal(published[1], JSON.stringify(self.doc));
});

test("初始非法稿以正式空根测量恢复，不写空根历史", async () => {
  const { journal, inspector, self, requests } = await setup();
  journal.resetGeometryJournal(self);
  self.doc.root[0].props.answer = "";
  const original = JSON.stringify(self.doc);
  inspector.initializeGeometry(self);
  assert.equal(await inspector.flushGeometryEdits(self), false);
  assert.equal(JSON.stringify(self.doc), original);
  await inspector.commitGeometryEdit(self, self.findNode("a"), {
    "props.answer": "完整",
  });
  assert.equal(await inspector.flushGeometryEdits(self), true);
  assert.equal(self.undoStack.length, 1);
  assert.ok(self.undoStack[0].nodeId && self.undoStack[0].beforePatch);
  assert.ok(requests.some((d) => d.root.length === 0));
  const hp = await import("./src/js/editor/history-patch.ts");
  self.doc = hp.applyHistoryStep(self.doc, self.undoStack.pop(), -1);
  journal.rebaseGeometryJournal(self);
  assert.equal(await inspector.flushGeometryEdits(self), false);
});
test("保守空根编译失败与网络失败仍保留输入阻保存", async () => {
  for (const status of [422, 500]) {
    const { journal, inspector, self } = await setup();
    journal.resetGeometryJournal(self);
    self.doc.root[0].props.answer = "";
    self.doc.settings = { template: "真实约束" };
    const original = JSON.stringify(self.doc);
    self.fetchCanvasHTML = async function () {
      throw Object.assign(new Error("基线失败"), {
        status,
        documentFingerprint: JSON.stringify(this.doc),
      });
    };
    inspector.initializeGeometry(self);
    assert.equal(await inspector.flushGeometryEdits(self), false);
    assert.equal(JSON.stringify(self.doc), original);
    assert.equal(self.undoStack.length, 0);
  }
});

test("初始非法恢复的200候选仍执行真实三端Boundary并保输入", async () => {
  const { journal, inspector, self } = await setup();
  journal.resetGeometryJournal(self);
  const issues = new Map();
  self.feedback = { fail: (scope, message) => issues.set(scope, message), clear: scope => issues.delete(scope) };
  self.doc.root[0].props.answer = "";
  self.fetchCanvasHTML = async function () {
    if (this.doc.root[0]?.props.answer === "")
      throw Object.assign(new Error("422"), {
        status: 422,
        documentFingerprint: JSON.stringify(this.doc),
      });
    return this.doc.root.length ? "OVERFLOW" : "<html></html>";
  };
  inspector.initializeGeometry(self);
  await inspector.flushGeometryEdits(self);
  await inspector.commitGeometryEdit(self, self.findNode("a"), {
    "props.answer": "完整但越界",
  });
  assert.equal(await inspector.flushGeometryEdits(self), false);
  assert.equal(self.doc.root[0].props.answer, "完整但越界");
  assert.equal(self.undoStack.length, 1);
  assert.match(issues.get("check"), /超出画布/);
  assert.equal(issues.has("geometry"), false);
});
test("并发save与publish等待新输入证明，宿主JSON和证明完全一致", async () => {
  const { inspector, core, self } = await setup();
  let release;
  const gate = new Promise((r) => (release = r));
  const compile = self.fetchCanvasHTML;
  let gated = false;
  self.fetchCanvasHTML = async function () {
    if (this.doc.root[0]?.props.answer === "完整" && !gated) {
      gated = true;
      await gate;
    }
    return compile.call(this);
  };
  const saved = [],
    published = [];
  core.configureHost({
    save(wb, json) {
      saved.push(json);
      return Promise.resolve({ version: 2 });
    },
    afterSave() {},
    onSaved() {},
    publish(wb) {
      published.push(JSON.stringify(wb.doc));
      return true;
    },
  });
  await inspector.commitGeometryEdit(self, self.findNode("a"), {
    "props.answer": "",
  });
  await inspector.flushGeometryEdits(self);
  await inspector.commitGeometryEdit(self, self.findNode("a"), {
    "props.answer": "完整",
  });
  const save = self.saveDraft(),
    publish = self.publishFlow();
  await inspector.commitGeometryEdit(self, self.findNode("a"), {
    "props.question": "并发输入",
  });
  release();
  await Promise.all([save, publish]);
  assert.ok(saved.length + published.length >= 1);
  for (const json of [...saved, ...published])
    assert.equal(json, JSON.stringify(self.doc));
  assert.equal(await self.publishFlow(), true);
  assert.equal(published.at(-1), JSON.stringify(self.doc));
});

test("静态带内边距容器内固定宽度在手机端按 b.x 自动收窄，窄窗口桌面模式不误回滚", async () => {
  dom();
  canvas.clientWidth = 914;
  const journal = await import("./src/js/editor/geometry-journal.ts");
  const inspector = await import("./src/js/editor/geometry-inspector.ts");
  document.createElement = function () {
    const f = {
      style: {},
      setAttribute() {},
      remove() {},
      contentDocument: {
        fonts: { ready: Promise.resolve() },
        images: [],
        querySelectorAll() { return []; },
        body: {
          children: [],
          querySelectorAll() { return []; },
          getBoundingClientRect() { return { bottom: 700 }; },
        },
        documentElement: { clientHeight: 700 },
      },
    };
    Object.defineProperty(f, "srcdoc", {
      set(html) {
        assert.match(f.style.width, /^\d+px$/);
        const w = parseInt(f.style.width, 10);
        if (!html.includes("CANDIDATE")) {
          queueMicrotask(() => f.onload());
          return;
        }
        const match = html.match(/W:(\d+)/);
        const curWidth = match ? parseInt(match[1], 10) : 510;
        const paddingLeft = 32;
        const d = f.contentDocument;
        const isOverflow = paddingLeft + curWidth > w;
        const root = {
          classList: ["sky-c-a"],
          ownerDocument: d,
          parentElement: null,
          offsetWidth: curWidth,
          offsetHeight: 200,
          offsetParent: null,
          childNodes: [],
          querySelectorAll() { return []; },
          closest() { return null; },
          getBoundingClientRect() {
            return {
              x: paddingLeft,
              y: 20,
              left: paddingLeft,
              top: 20,
              right: paddingLeft + curWidth,
              bottom: 220,
              width: curWidth,
              height: 200,
            };
          },
        };
        d.defaultView = {
          getComputedStyle() {
            return {
              visibility: "visible",
              display: "block",
              opacity: "1",
              overflowX: "visible",
              overflowY: "visible",
              position: "static",
              left: "0px",
              top: "0px",
            };
          },
        };
        d.querySelectorAll = () => [root];
        Object.assign(d.documentElement, {
          clientWidth: Math.max(0, w - paddingLeft),
          getBoundingClientRect() { return { left: paddingLeft, top: 0 }; },
          clientLeft: 0,
          clientTop: 0,
        });
        if (!isOverflow) {
          root.getBoundingClientRect = () => ({
            x: paddingLeft, y: 20, left: paddingLeft, top: 20,
            right: paddingLeft + Math.min(curWidth, w - paddingLeft),
            bottom: 220, width: Math.min(curWidth, w - paddingLeft), height: 200,
          });
        }
        queueMicrotask(() => f.onload());
      },
    });
    return f;
  };
  const self = {
    doc: {
      root: [{ id: "a", type: "core.container", props: { advanced: { width: { desktop: "200px" } } } }],
      settings: {},
    },
    device: "desktop",
    selectedId: "a",
    undoStack: [],
    redoStack: [],
    notice: "",
    busy: false,
    draftVersion: 1,
    renderTree() {},
    syncInspector() {},
    renderUI() {},
    backupDoc() {},
    clearBackup() {},
    flushCanvas() {},
    patchCanvas() {},
    setNotice(t) { this.notice = t; },
    findNode(id) { return this.doc.root.find((n) => n.id === id); },
    findParent() { return null; },
    snapshot() {
      journal.observeGeometrySnapshot(this);
      this.undoStack.push(JSON.stringify(this.doc));
    },
    async fetchCanvasHTML() {
      const advW = this.doc.root[0]?.props?.advanced?.width || {};
      const w = advW.mobile || advW.tablet || advW.desktop || "200px";
      const px = parseInt(w, 10);
      return "CANDIDATE W:" + px;
    },
  };
  inspector.initializeGeometry(self);
  // 让 510px 只在 <= 768 视口触发越界，914 视口（当前工作区）不越界（例如 510 + 32 = 542 <= 914）。
  const validated = await inspector.validateGeometryCandidate(self, {
    root: [{ id: "a", type: "core.container", props: { advanced: { width: { desktop: "510px" } } } }],
    settings: {},
  });
  // validateGeometryCandidate 里会为 375px 自动收窄到 343px（375 - 32），而不应报错回滚。
  assert.ok(validated && validated.doc, "应在子断点自动收敛而非抛 GeometryBoundaryError");
  assert.equal(validated.doc.root[0].props.advanced.width.mobile, "343px");
  canvas.clientWidth = 1280;
});

test("切回后台出现宽内容不丢数据，后续几何变更仍按新内容校验", async () => {
  for (const type of ["product", "article"]) {
    const { inspector, journal, self } = await setup();
    journal.resetGeometryJournal(self);
    const manual = { dataMode:"static", collectionSource:"", staticItems:[{title:"手填卡片"}] };
    self.doc.root = [{ id:"a", type:"core."+type+"List", props:structuredClone(manual) }];
    const renders = [];
    self.fetchCanvasHTML = async function () {
      const props = this.doc.root[0].props;
      renders.push(structuredClone(props));
      return props.dataMode === "collection" || props.advanced?.width ? "OVERFLOW" : "OK";
    };
    inspector.initializeGeometry(self);
    self.snapshot();
    Object.assign(self.doc.root[0].props, {dataMode:"collection",collectionSource:"content:"+type});
    assert.equal(await inspector.flushGeometryEdits(self),true);
    assert.equal(self.doc.root[0].props.dataMode,"collection");
    assert.equal(self.doc.root[0].props.collectionSource,"content:"+type);
    assert.deepEqual(self.doc.root[0].props.staticItems,manual.staticItems);
    assert.equal(self.undoStack.length,1);
    assert.ok(renders.some(p=>p.dataMode==="collection"),"仍验证后台数据能编译");
    self.snapshot();
    Object.assign(self.doc.root[0].props,manual);
    assert.equal(await inspector.flushGeometryEdits(self),true);
    await inspector.commitGeometryEdit(self,self.findNode("a"),{"props.advanced.width.desktop":"2000px"});
    assert.equal(await inspector.flushGeometryEdits(self),true);
    assert.deepEqual(self.doc.root[0].props,manual,"真正的宽度越界仍拒绝");
    assert.equal(self.undoStack.length,2);
  }
});

test("几何校验在途时换源仍保留，混入实际尺寸或其他组件图片修改继续拦截",async()=>{
  const {inspector,journal,self}=await setup();
  journal.resetGeometryJournal(self);
  self.doc.root = [
    {id:'a', type:'core.productList', props:{dataMode:'static',collectionSource:'',staticItems:[{title:'手填商品'}]}},
    {id:'img', type:'core.image', props:{src:'small.jpg'}},
  ];
  let release, started;
  const waiting = new Promise(resolve=>{started=resolve;});
  const pending = new Promise(resolve=>{release=resolve;});
  self.fetchCanvasHTML=async function(){
    const [list,image] = this.doc.root;
    if(list.props.advanced?.width?.desktop==='80px' && list.props.dataMode==='static'){
      started();
      await pending;
    }
    return list.props.dataMode==='collection' || image.props.src==='large.jpg' ? 'OVERFLOW':'OK';
  };
  inspector.initializeGeometry(self);
  await inspector.commitGeometryEdit(self,self.findNode('a'),{'props.advanced.width.desktop':'80px'});
  await waiting;
  self.snapshot();
  const apply = () => Object.assign(self.doc.root[0].props,{dataMode:'collection',collectionSource:'content:product'});
  apply();
  release();
  assert.equal(await inspector.flushGeometryEdits(self),true);
  assert.equal(self.doc.root[0].props.dataMode,'collection');
  assert.equal(self.doc.root[0].props.advanced.width.desktop,'80px');
  self.snapshot();
  Object.assign(self.doc.root[0].props,{dataMode:'static',collectionSource:''});
  assert.equal(await inspector.flushGeometryEdits(self),true);
  self.snapshot();
  self.doc.root[1].props.src='large.jpg';
  assert.equal(await inspector.flushGeometryEdits(self),true);
  assert.equal(self.doc.root[1].props.src,'small.jpg','图片修改不能绕过越界检查');
  self.snapshot();
  apply();
  self.doc.root[0].props.advanced.width.desktop='2000px';
  assert.equal(await inspector.flushGeometryEdits(self),true);
  assert.equal(self.doc.root[0].props.advanced.width.desktop,'80px','混合变更不能绕过越界检查');
  assert.equal(self.doc.root[0].props.dataMode,'static');
});
