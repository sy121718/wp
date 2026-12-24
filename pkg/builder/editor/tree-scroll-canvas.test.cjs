const test = require("node:test");
const assert = require("node:assert/strict");
const fs = require("node:fs");
const { registerHooks } = require("node:module");

// 直接映射 .ts 源码模块，不写正式构建产物，验证结构树选中与画布滚动联动。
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

// 桥通道模块只安装一次父页监听。每个用例模拟一次新的不透明源画布加载。
const hostWindowListeners = new Map();
const bridgeJS = fs.readFileSync(require.resolve("../../../internal/templates/static/js/workbench/editor_bridge.js"), "utf8");

async function createScrollHarness(options = {}) {
  const scrollCalls = [];
  const postMessages = [];
  const frameListeners = [];
  const hostDocListeners = new Map();

  const elements = options.elements || {};
  let scrollX = options.scrollX ?? 0;
  let scrollY = options.scrollY ?? 0;
  const viewportW = options.viewportW ?? 1200;
  const viewportH = options.viewportH ?? 800;

  const frameDoc = {
    head: { appendChild() {} },
    body: { appendChild() {} },
    getElementById() { return null; },
    createElement() {
      return { style: {}, classList: { add() {} }, addEventListener() {}, setAttribute() {}, appendChild() {} };
    },
    readyState: "loading",
    documentElement: {
      style: {},
      clientWidth: viewportW,
      clientHeight: viewportH,
      get scrollTop() {
        return scrollY;
      },
      set scrollTop(v) {
        scrollY = v;
      },
      get scrollLeft() {
        return scrollX;
      },
      set scrollLeft(v) {
        scrollX = v;
      },
    },
    querySelector(selector) {
      const m =
        selector.match(/^\[data-sky-id="(.+)"\]$/) ||
        selector.match(/^\.sky-c-(.+)$/);
      return m ? elements[m[1]] || null : null;
    },
    querySelectorAll() {
      return [];
    },
    addEventListener() {},
  };

  const frameWin = {
    addEventListener(type, fn) {
      if (type === "message") frameListeners.push(fn);
    },
    innerWidth: viewportW,
    innerHeight: viewportH,
    get scrollX() {
      return scrollX;
    },
    get scrollY() {
      return scrollY;
    },
    getComputedStyle(el) {
      return { position: el.position || "static" };
    },
    matchMedia(q) {
      return { matches: !!(options.reducedMotion && q.includes("reduce")) };
    },
    scrollTo(arg) {
      scrollCalls.push({ ...arg });
      if (typeof arg.top === "number") scrollY = arg.top;
      if (typeof arg.left === "number") scrollX = arg.left;
    },
  };
  // 父页只暴露消息入口，查询和滚动由真实的画布端桥脚本执行。
  let token;
  const parent = {
    postMessage(data) {
      if (data.type === "wb-bridge-ready") queueMicrotask(() => window.dispatchMessage(data));
      if (data.type === "wb-query-result") {
        assert.equal(data.ok, true, data.error);
        window.dispatchMessage(data);
      }
    },
  };
  const framePort = {
    postMessage(msg, origin) {
      postMessages.push({ msg, origin });
      assert.equal(origin, "*");
      if (msg.type === "wb-bridge-init") token = msg.token;
      if (msg.type === "wb-query" || msg.type === "wb-bridge-init") {
        for (const fn of frameListeners) fn({ source: parent, data: msg });
      }
    },
  };

  // 让 postMessage 校验 instanceof HTMLIFrameElement 通过。
  class FakeIFrameElement {}
  global.HTMLIFrameElement = FakeIFrameElement;
  const frame = Object.assign(new FakeIFrameElement(), {
    id: "wb-canvas",
    dataset: options.canvasLoading ? { canvasLoading: "true" } : {},
    contentWindow: framePort,
    addEventListener() {},
  });

  global.getComputedStyle = () => ({ getPropertyValue: () => "" });
  global.window = {
    setTimeout, clearTimeout,
    location: { origin: "https://cms.example.test" },
    innerWidth: 1440,
    innerHeight: 900,
    matchMedia(q) {
      return { matches: !!(options.reducedMotion && q.includes("reduce")) };
    },
    addEventListener(type, fn) {
      const list = hostWindowListeners.get(type) || [];
      list.push(fn);
      hostWindowListeners.set(type, list);
    },
    dispatchMessage(data, source = framePort) {
      for (const fn of hostWindowListeners.get("message") || []) {
        fn({ origin: "null", source, data: { wb: "editor-bridge", v: 1, token, ...data } });
      }
    },
  };

  global.document = {
    activeElement: null,
    getElementById(id) {
      if (id === "wb-canvas") return frame;
      return null;
    },
    querySelector() {
      return null;
    },
    querySelectorAll() {
      return [];
    },
    addEventListener(type, fn) {
      hostDocListeners.set(type, fn);
    },
    createElement() {
      return {
        style: {},
        classList: { add() {}, toggle() {}, remove() {} },
        appendChild() {},
        addEventListener() {},
        getBoundingClientRect() {
          return { width: 100, height: 100, left: 0, top: 0, bottom: 100 };
        },
      };
    },
    body: { appendChild() {} },
  };

  require("node:vm").runInNewContext(bridgeJS, {
    window: frameWin, document: frameDoc, parent, getComputedStyle: frameWin.getComputedStyle,
  });
  const { installBridgeChannel, sendBridgeInit } = await import("./src/js/editor/bridge-channel.ts");
  installBridgeChannel();
  sendBridgeInit();
  const { nodesMethods } = await import("./src/js/editor/methods/nodes.ts");
  const { canvasMethods } = await import("./src/js/editor/methods/canvas.ts");
  const { treeMethods } = await import("./src/js/editor/methods/tree.ts");
  const { shortcutsMethods } = await import("./src/js/editor/methods/shortcuts.ts");

  const wb = Object.assign(
    {
      doc: {
        settings: {},
        root: options.nodes || [
          { id: "hero", type: "core.heading", props: { text: "首屏" } },
          { id: "footer-cta", type: "core.button", props: { text: "底部按钮" } },
          { id: "tall-sec", type: "core.container", props: {}, children: [] },
          { id: "rich-text", type: "core.text", props: { text: "<p>正文</p>" } },
          { id: "fab", type: "core.fabmenu", props: {} },
          { id: "hidden-node", type: "core.badge", hidden: true, props: {} },
        ],
      },
      device: "desktop",
      selectedId: "",
      selectedSlot: null,
      immersive: false,
      tab: "content",
      undoStack: [],
      redoStack: [],
      registerPluginPalette() {},
      initWorkspace() {},
      setDevice() {},
      initPreviewControls() {},
      bindCanvasDrop() {},
      syncPreviewControls() {},
      renderPalette() {},
      renderTree() {},
      renderUI() {},
      maybeOfferBackup() {},
      syncCanvasState() {},
      syncInspector() {},
      showEdit() {},
      showEditPanel() {},
      showPanel() {},
      localizeTree() {},
    },
    canvasMethods,
    nodesMethods,
    treeMethods,
    shortcutsMethods,
  );

  return { wb, scrollCalls, postMessages };
}

function makeTreeRoot(wb, rowIds) {
  const listeners = new Map();
  const rows = rowIds.map((id) => {
    const row = {
      dataset: { id },
      offsetParent: {},
      getAttribute(name) {
        return name === "data-id" ? id : null;
      },
      closest(sel) {
        return sel === ".wb-node" ? row : null;
      },
      querySelector() {
        return null;
      },
      getBoundingClientRect() {
        return { left: 0, top: 0, bottom: 28, width: 200, height: 28 };
      },
    };
    return row;
  });
  const rootUl = {
    dataset: {},
    contains: (r) => rows.includes(r),
    querySelectorAll: () => rows,
    addEventListener: (type, fn) => listeners.set(type, fn),
  };
  wb.bindTree(rootUl);
  return {
    rows,
    click(id) {
      const row = rows.find((r) => r.dataset.id === id);
      listeners.get("click")({ target: row, stopPropagation() {} });
    },
    enter(id) {
      const row = rows.find((r) => r.dataset.id === id);
      listeners.get("keydown")({
        target: row,
        key: "Enter",
        preventDefault() {},
      });
    },
  };
}

test("结构树点击或回车选中屏外节点时，画布 iframe 滚动到使该节点居中的可见区域", async () => {
  const { wb, scrollCalls, postMessages } = await createScrollHarness({
    scrollY: 100,
    viewportH: 800,
    elements: {
      "footer-cta": {
        getBoundingClientRect: () => ({
          top: 1400,
          bottom: 1460,
          left: 120,
          right: 280,
          width: 160,
          height: 60,
        }),
      },
    },
  });
  const tree = makeTreeRoot(wb, ["hero", "footer-cta"]);
  tree.enter("footer-cta");

  assert.equal(wb.selectedId, "footer-cta");
  assert.ok(postMessages.some(({ msg }) => msg.type === "wb-mark-selected" && msg.id === "footer-cta"));
  assert.equal(postMessages.at(-1)?.msg?.op, "scroll-to-node");
  assert.equal(scrollCalls.length, 1);
  // scrollY(100) + top(1400) - (800 - 60) / 2 = 1130
  assert.deepEqual(scrollCalls[0], {
    top: 1130,
    left: 0,
    behavior: "smooth",
  });
});

test("结构树选中已在画布可视区内的节点时，不触发多余滚动", async () => {
  const { wb, scrollCalls } = await createScrollHarness({
    scrollY: 200,
    viewportH: 800,
    elements: {
      hero: {
        getBoundingClientRect: () => ({
          top: 120,
          bottom: 200,
          left: 40,
          right: 640,
          width: 600,
          height: 80,
        }),
      },
    },
  });
  const tree = makeTreeRoot(wb, ["hero"]);
  tree.click("hero");
  tree.enter("hero");

  assert.equal(wb.selectedId, "hero");
  assert.equal(scrollCalls.length, 0);
});

test("超高容器：已占据当前视口时不跳动，完全在屏外时对齐容器顶部留白", async () => {
  let rect = {
    top: -250,
    bottom: 1150,
    left: 0,
    right: 1200,
    width: 1200,
    height: 1400,
  };
  const { wb, scrollCalls } = await createScrollHarness({
    scrollY: 400,
    viewportH: 800,
    reducedMotion: true,
    elements: {
      "tall-sec": { getBoundingClientRect: () => rect },
    },
  });
  const tree = makeTreeRoot(wb, ["tall-sec"]);

  // 当前正占满整个画布视口 → 不跳动
  tree.click("tall-sec");
  assert.equal(scrollCalls.length, 0);

  // 完全在视口下方 → 对齐顶部并留 24px 边距，且尊重 prefers-reduced-motion 使用 auto
  rect = {
    top: 950,
    bottom: 2350,
    left: 0,
    right: 1200,
    width: 1200,
    height: 1400,
  };
  tree.click("tall-sec");
  assert.equal(scrollCalls.length, 1);
  assert.deepEqual(scrollCalls[0], {
    top: 400 + 950 - 24,
    left: 0,
    behavior: "auto",
  });
});

test("画布内直接点击、双击富文本与右键样式均不触发画布滚动（防拖拽/点选跳动）", async () => {
  const { wb, scrollCalls, postMessages } = await createScrollHarness({
    scrollY: 300,
    viewportH: 800,
    elements: {
      "footer-cta": {
        // 模拟半截在视口底边外的元素：用户在画布上点它或准备拖它时绝不能自动滚走
        getBoundingClientRect: () => ({
          top: 740,
          bottom: 860,
          left: 100,
          right: 300,
          width: 200,
          height: 120,
        }),
      },
      "rich-text": {
        getBoundingClientRect: () => ({
          top: 720,
          bottom: 920,
          left: 80,
          right: 680,
          width: 600,
          height: 200,
        }),
      },
    },
  });
  wb.init();
  await Promise.resolve();
  postMessages.length = 0;

  // 1. 画布内点击元素上报 wb-select
  global.window.dispatchMessage({ type: "wb-select", id: "footer-cta" });
  assert.equal(wb.selectedId, "footer-cta");
  assert.equal(scrollCalls.length, 0);

  // 2. 画布内双击 core.text 上报 wb-open-text-panel
  global.window.dispatchMessage({ type: "wb-open-text-panel", id: "rich-text" });
  assert.equal(wb.selectedId, "rich-text");
  assert.equal(scrollCalls.length, 0);

  // 3. 画布内右键菜单「样式」上报 wb-ctx style
  global.window.dispatchMessage({
    type: "wb-ctx",
    id: "footer-cta",
    op: "style",
    value: "",
  });
  assert.equal(wb.selectedId, "footer-cta");
  assert.equal(scrollCalls.length, 0);
  assert.equal(postMessages.some(({ msg }) => msg.op === "scroll-to-node"), false);
});

test("fixed 悬浮节点与零尺寸隐藏节点不会误把画布滚回顶部", async () => {
  const { wb, scrollCalls } = await createScrollHarness({
    scrollY: 600,
    viewportH: 800,
    elements: {
      fab: {
        position: "fixed",
        getBoundingClientRect: () => ({
          top: -20,
          bottom: 36,
          left: 1120,
          right: 1176,
          width: 56,
          height: 56,
        }),
      },
      "hidden-node": {
        getBoundingClientRect: () => ({
          top: 0,
          bottom: 0,
          left: 0,
          right: 0,
          width: 0,
          height: 0,
        }),
      },
    },
  });
  const tree = makeTreeRoot(wb, ["fab", "hidden-node"]);
  tree.click("fab");
  tree.click("hidden-node");

  assert.equal(wb.selectedId, "hidden-node");
  assert.equal(scrollCalls.length, 0);
});
