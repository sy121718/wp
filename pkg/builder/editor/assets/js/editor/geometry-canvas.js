// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
import {
  chromePlacement,
  framePoint,
  handlePosition
} from "./geometry-chrome.js";
import { flowHeight } from "./geometry-flow.js";
import { visibleOverflow } from "./geometry-visibility.js";
import { geometryEpoch, invalidateGeometry } from "./geometry-epoch.js";
import {
  fitGeometry,
  commitGeometryEdit,
  submitGeometryCommit,
  initializeGeometry
} from "./geometry-inspector.js";
import {
  effective,
  override,
  solveGeometry,
  length,
  round,
  toLocal
} from "./geometry.js";
import { alignKeyOf } from "./catalog.js";
const provisional = /* @__PURE__ */ new WeakMap();
const controllers = /* @__PURE__ */ new WeakMap();
const OP_LOG_KEY = "go_wp:oplog:v1";
function opLogPush(entry) {
  try {
    const raw = localStorage.getItem(OP_LOG_KEY);
    const list = raw ? JSON.parse(raw) : [];
    list.push(entry);
    localStorage.setItem(OP_LOG_KEY, JSON.stringify(list.slice(-300)));
    const w = window;
    w.__wbOpLog = () => {
      try {
        return JSON.parse(localStorage.getItem(OP_LOG_KEY) || "[]");
      } catch {
        return [];
      }
    };
    w.__wbOpLogClear = () => localStorage.removeItem(OP_LOG_KEY);
  } catch {
  }
}
function frameNumber(view, key, fallback) {
  try {
    const value = view[key];
    return Number.isFinite(value) ? value : fallback;
  } catch (error) {
    console.warn("几何层读取画布 " + key + " 失败，回退宿主尺寸", error);
    return fallback;
  }
}
function frameScroll(view, key) {
  try {
    const value = view[key];
    return Number.isFinite(value) ? value : 0;
  } catch (error) {
    console.warn("几何层读取画布 " + key + " 失败，回退到 0", error);
    return 0;
  }
}
function frameScrollSafe(view) {
  return view ? frameScroll(view, "scrollY") : 0;
}
function frameStyle(view, el) {
  try {
    return view.getComputedStyle(el);
  } catch (error) {
    console.warn("几何层读取画布计算样式失败，回退宿主样式", error);
    try {
      return window.getComputedStyle(el);
    } catch (fallbackError) {
      console.warn("宿主样式也不可用，跳过本次几何计算", fallbackError);
      return { position: "static", height: "auto" };
    }
  }
}
function currentController(self) {
  const frame = document.getElementById("wb-canvas");
  return frame?.__wbGeometryController || controllers.get(self);
}
function cancelGeometry(self) {
  invalidateGeometry(self);
  currentController(self)?.cancel();
}
function refreshGeometry(self) {
  currentController(self)?.refresh();
}
function editable(self, node) {
  let n = node;
  while (n) {
    if (n.locked || n.type === "core.layoutslot") return false;
    n = self.findParent(n.id);
  }
  return true;
}
function contentOverflow(root, width, height) {
  return visibleOverflow(
    root,
    width,
    height,
    frameScrollSafe(root.ownerDocument.defaultView)
  );
}
function box(el) {
  const r = el.getBoundingClientRect();
  return { x: r.left, y: r.top, width: r.width, height: r.height };
}
function cssPixels(raw, basis, fallback) {
  if (raw.endsWith("%")) return numeric(raw, fallback) * basis / 100;
  return raw.endsWith("px") || raw === "0" ? numeric(raw, fallback) : fallback;
}
function numeric(raw, fallback) {
  const n = parseFloat(raw);
  return Number.isFinite(n) ? n : fallback;
}
function definiteHeight(el, win) {
  const typed = el.computedStyleMap?.().get("height")?.toString() || "";
  if (typed === "auto" || typed.endsWith("%") || !typed) return false;
  return /^[-0-9.]+px$/.test(typed) || /^calc/.test(typed) && frameStyle(win, el).height !== "auto";
}
function localPoint(el, client) {
  const r = box(el);
  return toLocal(
    client,
    r,
    { x: el.scrollLeft, y: el.scrollTop },
    { x: el.clientLeft, y: el.clientTop },
    { x: r.width / el.offsetWidth || 1, y: r.height / el.offsetHeight || 1 }
  );
}
function installGeometry(self, frame) {
  const ownedFrame = frame;
  ownedFrame.__wbGeometryController?.destroy();
  controllers.get(self)?.destroy();
  const frameDoc = frame.contentDocument, frameWin = frame.contentWindow;
  if (!frameDoc || !frameWin) return;
  initializeGeometry(self);
  const outer = frame.ownerDocument;
  const doc = frameDoc, win = frameWin;
  doc.documentElement.style.scrollbarGutter = "stable";
  const abort = new AbortController(), signal = abort.signal;
  let active = null, ratio = false, mode = true, gridStep = 10, raf = 0;
  let suppressClick = false;
  let safeKey = "";
  let safeLocked = false;
  let lastGuideTap = null;
  let cancelGuide = null;
  const overlay = doc.createElement("div");
  overlay.dataset.wbGeometry = "";
  overlay.setAttribute("aria-label", "组件几何编辑");
  overlay.style.cssText = "position:fixed;z-index:30;pointer-events:none;border:1px solid var(--wb-accent,#3b82f6);box-sizing:border-box;display:none;";
  const helperHost = doc.createElement("div");
  helperHost.dataset.wbGeometryLayer = "";
  helperHost.style.cssText = "position:fixed;inset:0;overflow:clip;pointer-events:none;z-index:20;transform:translateZ(0)";
  doc.body.append(helperHost);
  helperHost.append(overlay);
  const bar = outer.createElement("div");
  bar.style.cssText = "position:fixed;z-index:40;display:flex;flex-wrap:wrap;width:max-content;max-width:calc(100vw - 36px);gap:2px;pointer-events:auto;white-space:nowrap;background:var(--wb-toolbar-bg,#202c40);color:white;font:12px system-ui;box-shadow:0 2px 8px #0003;border-radius:5px;padding:2px;box-sizing:border-box;";
  bar.dataset.wbGeometryToolbar = "";
  outer.body.append(bar);
  const moveBadge = outer.createElement("button");
  moveBadge.type = "button";
  moveBadge.dataset.wbGeometryMoveBadge = "";
  moveBadge.setAttribute("aria-label", "拖动移动组件");
  moveBadge.title = "拖动移动组件";
  moveBadge.innerHTML = '<svg viewBox="0 0 24 24" width="14" height="14" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M12 2v20M2 12h20M12 2l-3 3M12 2l3 3M12 22l-3-3M12 22l3-3M2 12l3-3M2 12l3 3M22 12l-3-3M22 12l-3 3"/></svg>';
  moveBadge.style.cssText = "position:fixed;z-index:40;display:none;width:26px;height:26px;padding:0;border:1px solid var(--wb-accent,#3b82f6);border-radius:50%;background:#fff;color:var(--wb-accent,#3b82f6);box-shadow:0 2px 8px #0003;cursor:move;touch-action:none;place-items:center;";
  moveBadge.addEventListener("pointerdown", (e) => begin(e, "move"), { signal });
  outer.body.append(moveBadge);
  const owner = outer.createElement("span");
  owner.dataset.wbGeometryOwner = "";
  owner.style.cssText = "padding:5px;max-width:110px;overflow:hidden;text-overflow:ellipsis";
  bar.append(owner);
  const readout = doc.createElement("output");
  readout.dataset.wbGeometryReadout = "";
  readout.style.cssText = "position:fixed;z-index:40;pointer-events:none;background:var(--wb-toolbar-bg,#202c40);color:white;font:12px system-ui;padding:6px;white-space:pre-wrap;max-width:calc(100vw - 36px);box-sizing:border-box;display:none";
  doc.body.append(readout);
  let buttonGroup = outer.createElement("div");
  function group() {
    buttonGroup = outer.createElement("div");
    buttonGroup.style.cssText = "display:flex;gap:2px;border-left:1px solid #ffffff33;padding-left:3px";
    bar.append(buttonGroup);
  }
  group();
  function button(label, title, action) {
    const b = outer.createElement("button");
    b.type = "button";
    b.textContent = label;
    b.title = title;
    b.setAttribute("aria-label", title);
    b.style.cssText = "color:inherit;background:transparent;border:0;padding:5px;cursor:pointer;";
    b.addEventListener(
      "click",
      (e) => {
        e.stopPropagation();
        action();
      },
      { signal }
    );
    buttonGroup.append(b);
    return b;
  }
  const move = button("移动", "拖动自由移动；排序使用原拖放入口", () => {
  });
  move.dataset.wbGeometryMove = "";
  move.style.cursor = "move";
  const modeButton = button("自由", "切换自由移动或原有排序", () => {
    cancel();
    mode = !mode;
    modeButton.textContent = mode ? "自由" : "排序";
    refresh();
  });
  let widthUnit = "auto";
  const unitButton = button("宽自动", "切换宽度单位，保持当前视觉尺寸", () => {
    widthUnit = widthUnit === "auto" ? "%" : widthUnit === "%" ? "px" : "auto";
    unitButton.textContent = widthUnit === "auto" ? "宽自动" : "宽" + widthUnit;
  });
  unitButton.dataset.wbGeometryUnit = "";
  const ratioButton = button("比例", "锁定本次缩放比例；Shift 临时锁定", () => {
    ratio = !ratio;
    ratioButton.setAttribute("aria-pressed", String(ratio));
  });
  ratioButton.setAttribute("aria-pressed", "false");
  window.addEventListener(
    "wb-geometry-command",
    (ev) => {
      const detail = ev.detail || {};
      if (detail.op === "geometry-mode") {
        cancel();
        mode = !mode;
        modeButton.textContent = mode ? "自由" : "排序";
        self.notice = mode ? "自由移动模式：拖动只调整位置" : "排序模式：拖动组件到目标前后调整结构";
        self.renderUI();
        doc.documentElement.classList.toggle("wb-geometry-sort", !mode);
        refresh();
      } else if (detail.op === "geometry-unit") {
        widthUnit = widthUnit === "auto" ? "%" : widthUnit === "%" ? "px" : "auto";
        unitButton.textContent = widthUnit === "auto" ? "宽自动" : "宽" + widthUnit;
      } else if (detail.op === "geometry-ratio") {
        ratio = !ratio;
        ratioButton.setAttribute("aria-pressed", String(ratio));
      } else if (detail.op === "reset-geometry") {
        const node = self.findNode(detail.id || self.selectedId);
        if (!node || !editable(self, node)) return;
        cancel();
        const advanced = node.props?.advanced || {};
        const changes = {};
        for (const k of [
          "position",
          "offsetXDir",
          "offsetX",
          "offsetYDir",
          "offsetY",
          "width",
          "height",
          "minWidth",
          "minHeight",
          "maxWidth",
          "maxHeight",
          "aspectRatio"
        ])
          changes["props.advanced." + k] = override(advanced[k], self.device, "");
        void commitGeometryEdit(self, node, changes);
      }
    },
    { signal }
  );
  group();
  button("编辑", "编辑组件内容", () => {
    const el = findElement(self.selectedId);
    if (el) el.dispatchEvent(new MouseEvent("dblclick", { bubbles: true }));
  });
  button("样式", "编辑组件样式", () => {
    self.tab = "style";
    self.showEditPanel();
  });
  button("副本", "创建副本", () => self.duplicate());
  button("删除", "删除组件", () => self.deleteSelected());
  group();
  button("父级", "选择父容器", () => {
    const p = self.findParent(self.selectedId);
    if (p) self.select(p.id);
    refresh();
  });
  button("内部", "选择第一个内部组件", () => {
    const n = self.findNode(self.selectedId);
    const child = n?.children?.find((c) => !c.locked);
    if (child) self.select(child.id);
    refresh();
  });
  button("继承", "清除当前端几何覆盖", () => {
    cancel();
    const n = self.findNode(self.selectedId);
    if (!n || !editable(self, n)) return;
    const values = {};
    for (const k of [
      "position",
      "offsetXDir",
      "offsetX",
      "offsetYDir",
      "offsetY",
      "width",
      "height",
      "minWidth",
      "minHeight",
      "maxWidth",
      "maxHeight",
      "aspectRatio"
    ])
      values[k] = "";
    const advanced = n.props?.advanced || {};
    const changes = {};
    for (const k of Object.keys(values))
      changes["props.advanced." + k] = override(advanced[k], self.device, "");
    void commitGeometryEdit(self, n, changes);
  });
  const handles = ["nw", "n", "ne", "e", "se", "s", "sw", "w"];
  for (const h of handles) {
    const handle = doc.createElement("button");
    handle.type = "button";
    handle.dataset.wbGeometryHandle = h;
    handle.setAttribute("aria-label", "缩放 " + h);
    handle.style.cssText = "position:absolute;width:10px;height:10px;padding:0;border:1px solid #2384ff;background:white;pointer-events:auto;touch-action:none;";
    handle.style.cursor = h + "-resize";
    handle.style.zIndex = h.length === 2 ? "2" : "1";
    handle.addEventListener("pointerdown", (e) => begin(e, h), { signal });
    overlay.append(handle);
  }
  move.addEventListener("pointerdown", (e) => begin(e, "move"), { signal });
  const rulerX = outer.createElement("div"), rulerY = outer.createElement("div");
  rulerX.dataset.wbRuler = "x";
  rulerY.dataset.wbRuler = "y";
  for (const [r, a] of [
    [rulerX, "x"],
    [rulerY, "y"]
  ]) {
    r.style.cssText = "position:fixed;z-index:15;background:#e7edf6;color:#42526b;touch-action:none;font:9px monospace;";
    r.style.cssText += "overflow:hidden;";
    r.setAttribute(
      "aria-label",
      a === "x" ? "水平标尺，拖出水平参考线" : "垂直标尺，拖出垂直参考线"
    );
    r.addEventListener(
      "pointerdown",
      (e) => guideDrag(e, a === "x" ? "y" : "x"),
      { signal }
    );
    outer.body.append(r);
  }
  const rulerHost = self;
  const rulerToggle = outer.querySelector(
    "#wb-ruler-toggle"
  );
  const rulerStepWrap = outer.querySelector(
    "#wb-ruler-step-wrap"
  );
  const rulerStepInput = outer.querySelector(
    "#wb-ruler-step"
  );
  try {
    const savedStep = Number(localStorage.getItem("go_wp:ruler-step"));
    if (Number.isFinite(savedStep) && savedStep >= 1 && savedStep <= 200)
      gridStep = Math.round(savedStep);
  } catch {
  }
  if (rulerStepInput) {
    rulerStepInput.value = String(gridStep);
    rulerStepInput.addEventListener(
      "change",
      () => {
        const next = Math.max(
          1,
          Math.min(200, Math.round(Number(rulerStepInput.value) || 10))
        );
        gridStep = next;
        rulerStepInput.value = String(next);
        try {
          localStorage.setItem("go_wp:ruler-step", String(next));
        } catch {
        }
        renderRulers();
      },
      { signal }
    );
  }
  const syncRulers = () => {
    const visible = rulerHost.rulerVisible !== false;
    if (rulerToggle) {
      rulerToggle.setAttribute("aria-pressed", String(visible));
      rulerToggle.setAttribute(
        "aria-label",
        visible ? "隐藏刻度线" : "显示刻度线"
      );
      rulerToggle.title = visible ? "隐藏刻度线" : "显示刻度线";
    }
    if (rulerStepWrap)
      rulerStepWrap.hidden = !visible || !!self.immersive;
    rulerX.hidden = rulerY.hidden = !visible || !!self.immersive;
    const canvasWrap = outer.querySelector(".wb-canvas-wrap");
    if (canvasWrap)
      canvasWrap.classList.toggle(
        "is-ruler-hidden",
        !visible || !!self.immersive
      );
  };
  try {
    const saved = localStorage.getItem("go_wp:ruler-visible");
    if (saved !== null) rulerHost.rulerVisible = saved !== "false";
  } catch {
  }
  if (rulerToggle) {
    rulerToggle.onclick = () => {
      rulerHost.rulerVisible = rulerHost.rulerVisible === false;
      try {
        localStorage.setItem(
          "go_wp:ruler-visible",
          String(rulerHost.rulerVisible)
        );
      } catch {
      }
      syncRulers();
    };
  }
  syncRulers();
  function eventPoint(e) {
    const target = e.target;
    if (target?.ownerDocument === doc) return { x: e.clientX, y: e.clientY };
    return framePoint(
      { x: e.clientX, y: e.clientY },
      box(frame),
      frameNumber(win, "innerWidth", window.innerWidth),
      frameNumber(win, "innerHeight", window.innerHeight)
    );
  }
  function renderRulers() {
    const f = box(frame), sx = f.width / frameNumber(win, "innerWidth", window.innerWidth) || 1, sy = f.height / frameNumber(win, "innerHeight", window.innerHeight) || 1;
    rulerX.style.left = f.x + "px";
    rulerX.style.top = f.y - 18 + "px";
    rulerX.style.width = f.width + "px";
    rulerX.style.height = "18px";
    rulerY.style.left = f.x - 18 + "px";
    rulerY.style.top = f.y + "px";
    rulerY.style.height = f.height + "px";
    rulerY.style.width = "18px";
    for (const [r, axis] of [
      [rulerX, "x"],
      [rulerY, "y"]
    ]) {
      const scroll = axis === "x" ? frameScroll(win, "scrollX") : frameScroll(win, "scrollY"), size = axis === "x" ? frameNumber(win, "innerWidth", window.innerWidth) : frameNumber(win, "innerHeight", window.innerHeight);
      const scale = axis === "x" ? sx : sy;
      const step = Math.max(1, Math.round(gridStep));
      const majorEvery = step * 10;
      const mediumEvery = step * 5;
      const key = scroll + ":" + size + ":" + scale + ":" + step;
      if (r.dataset.origin === key) continue;
      r.dataset.origin = key;
      const fragment = doc.createDocumentFragment();
      const first = Math.floor(scroll / step) * step;
      for (let value = first, count = 0; value <= scroll + size && count < 1200; value += step, count++) {
        const tick = doc.createElement("span"), major = value % majorEvery === 0, medium = value % mediumEvery === 0, position = (value - scroll) * scale;
        tick.dataset.wbRulerTick = String(value);
        tick.style.cssText = "position:absolute;pointer-events:none;box-sizing:border-box;";
        if (axis === "x")
          tick.style.cssText += "left:" + position + "px;bottom:0;height:" + (major ? 10 : medium ? 7 : 4) + "px;border-left:1px solid #738197;";
        else
          tick.style.cssText += "top:" + position + "px;right:0;width:" + (major ? 10 : medium ? 7 : 4) + "px;border-top:1px solid #738197;";
        if (major) {
          const label = doc.createElement("span");
          label.textContent = String(value);
          label.style.cssText = "position:absolute;pointer-events:none;" + (axis === "x" ? "left:2px;top:-8px;" : "left:-7px;top:2px;writing-mode:vertical-rl;");
          tick.append(label);
        }
        fragment.append(tick);
      }
      r.replaceChildren(fragment);
    }
  }
  const guideLayer = outer.createElement("div");
  guideLayer.dataset.wbGuides = "";
  guideLayer.style.cssText = "position:fixed;inset:0;pointer-events:none;z-index:18;";
  outer.body.append(guideLayer);
  function guides() {
    return (self.doc.editor?.guides?.[self.device] || []).filter(
      (g) => Number.isFinite(g.position)
    );
  }
  function renderGuides(extra = []) {
    const f = box(frame), sx = f.width / frameNumber(win, "innerWidth", window.innerWidth) || 1, sy = f.height / frameNumber(win, "innerHeight", window.innerHeight) || 1;
    const current = [
      ...guides().filter((g) => !extra.some((v) => v.id === g.id)),
      ...extra
    ];
    for (const child of Array.from(guideLayer.children))
      if (!current.some((g) => g.id === child.dataset.wbGuide))
        child.remove();
    for (const g of current) {
      let l = Array.from(guideLayer.children).find(
        (child) => child.dataset.wbGuide === g.id
      );
      const fresh = !l;
      if (!l) l = outer.createElement("div");
      l.dataset.wbGuide = g.id;
      const auto = g.id.startsWith("auto-");
      l.dataset.state = auto ? g.hit ? "hit" : "near" : "user";
      l.style.cssText = "position:absolute;pointer-events:" + (auto ? "none" : "auto") + ";touch-action:none;background:" + (auto ? l.dataset.state === "hit" ? "#24a57a" : "#7b9db8" : "#e34eb0") + ";opacity:" + (l.dataset.state === "near" ? ".5" : "1") + ";";
      if (g.axis === "x") {
        l.style.left = f.x + (g.position - frameScroll(win, "scrollX")) * sx + "px";
        l.style.top = f.y + "px";
        l.style.width = "1px";
        l.style.height = f.height + "px";
        l.style.cursor = "ew-resize";
      } else {
        l.style.top = f.y + (g.position - frameScroll(win, "scrollY")) * sy + "px";
        l.style.left = f.x + "px";
        l.style.height = "1px";
        l.style.width = f.width + "px";
        l.style.cursor = "ns-resize";
      }
      if (fresh)
        l.addEventListener(
          "pointerdown",
          (e) => {
            const now = guides().find((v) => v.id === g.id);
            if (now) guideDrag(e, now.axis, now);
          },
          {
            signal
          }
        );
      if (fresh)
        l.addEventListener(
          "dblclick",
          (e) => {
            e.stopPropagation();
            saveGuides(guides().filter((v) => v.id !== g.id));
          },
          { signal }
        );
      if (fresh) guideLayer.append(l);
    }
  }
  function saveGuides(next) {
    if (self.busy || self.immersive) return;
    if (next.length > 100 || JSON.stringify(next) === JSON.stringify(guides()))
      return;
    self.snapshot();
    self.doc.editor = {
      ...self.doc.editor,
      guides: { ...self.doc.editor?.guides, [self.device]: next }
    };
    self.backupDoc();
    self.renderUI();
    renderGuides();
  }
  function guideDrag(e, axis, original) {
    if (e.button !== 0 || self.immersive || self.busy) return;
    cancel();
    e.preventDefault();
    e.stopImmediatePropagation();
    if (original && lastGuideTap?.id === original.id && performance.now() - lastGuideTap.time < 500) {
      lastGuideTap = null;
      saveGuides(guides().filter((g) => g.id !== original.id));
      return;
    }
    const initial = eventPoint(e);
    const initialPoint = axis === "x" ? initial.x : initial.y;
    const capture = e.currentTarget;
    capture.setPointerCapture(e.pointerId);
    const pointerId = e.pointerId;
    const model = self.doc, device = self.device;
    let value = original?.position || 0;
    const id = original?.id || "guide-" + crypto.randomUUID();
    const dragAbort = new AbortController();
    cancelGuide = () => {
      dragAbort.abort();
      if (capture.hasPointerCapture(pointerId))
        capture.releasePointerCapture(pointerId);
      renderGuides();
    };
    const end = (ev, cancelled = false) => {
      if (ev.pointerId !== pointerId) return;
      cancelGuide = null;
      dragAbort.abort();
      if (capture.hasPointerCapture(pointerId))
        capture.releasePointerCapture(pointerId);
      if (!cancelled && self.doc === model && self.device === device) {
        const point = eventPoint(ev);
        const screen = axis === "x" ? point.x : point.y;
        const next = guides().filter((g) => g.id !== id);
        if (screen >= 0 && screen < (axis === "x" ? frameNumber(win, "innerWidth", window.innerWidth) : frameNumber(win, "innerHeight", window.innerHeight)))
          next.push({ id, axis, position: round(value) });
        saveGuides(next);
        lastGuideTap = original && Math.abs(screen - initialPoint) < 3 ? { id, time: performance.now() } : null;
      }
      renderGuides();
    };
    outer.addEventListener(
      "pointermove",
      (ev) => {
        if (ev.pointerId !== pointerId) return;
        if (self.doc !== model || self.device !== device) {
          cancel();
          return;
        }
        const point = eventPoint(ev);
        value = axis === "x" ? point.x + frameScroll(win, "scrollX") : point.y + frameScroll(win, "scrollY");
        renderGuides([{ id, axis, position: value }]);
      },
      { signal: dragAbort.signal }
    );
    outer.addEventListener("pointerup", end, {
      once: true,
      signal: dragAbort.signal
    });
    outer.addEventListener("pointercancel", (ev) => end(ev, true), {
      once: true,
      signal: dragAbort.signal
    });
    outer.addEventListener(
      "keydown",
      (ev) => {
        if (ev.key === "Escape") cancel();
      },
      { signal: dragAbort.signal }
    );
  }
  function findElement(id) {
    return Array.from(doc.querySelectorAll("[data-sky-id]")).find(
      (el) => el.dataset.skyId === id
    ) || null;
  }
  function toolbarViewport() {
    const viewport = box(frame);
    const inspector = outer.querySelector("#wb-inspector");
    if (!inspector || !inspector.getClientRects().length) return viewport;
    const style = window.getComputedStyle(inspector);
    if (style.visibility !== "visible" || Number(style.opacity) === 0)
      return viewport;
    const f = frame.getBoundingClientRect(), p = inspector.getBoundingClientRect();
    const left = Math.max(f.left, p.left), top = Math.max(f.top, p.top), right = Math.min(f.right, p.right), bottom = Math.min(f.bottom, p.bottom);
    if (right <= left || bottom <= top) return viewport;
    const previous = bar.style.display;
    bar.style.display = "flex";
    bar.style.maxWidth = Math.max(100, frame.clientWidth) + "px";
    const width = bar.offsetWidth, height = bar.offsetHeight;
    bar.style.display = previous;
    return [
      { x: f.left, y: f.top, width: left - f.left, height: f.height },
      { x: right, y: f.top, width: f.right - right, height: f.height },
      { x: f.left, y: f.top, width: f.width, height: top - f.top },
      { x: f.left, y: bottom, width: f.width, height: f.bottom - bottom }
    ].find((space) => space.width >= width && space.height >= height) || null;
  }
  function hintOrderMismatch(id) {
    if (!self.findNode(id)) return;
    const parent = self.findParent(id);
    const siblings = parent ? parent.children || [] : self.doc.root;
    if (siblings.length < 2) return;
    const boxOf = (nodeId) => {
      const el = findElement(nodeId);
      return el ? el.getBoundingClientRect() : null;
    };
    const own = boxOf(id);
    if (!own) return;
    for (const sibling of siblings) {
      if (sibling.id === id) continue;
      const r = boxOf(sibling.id);
      if (!r) continue;
      const w = Math.min(own.right, r.right) - Math.max(own.left, r.left);
      const h = Math.min(own.bottom, r.bottom) - Math.max(own.top, r.top);
      if (w > 4 && h > 4) return;
    }
    const visuals = siblings.map((sibling) => ({ id: sibling.id, rect: boxOf(sibling.id) })).filter((item) => !!item.rect).sort((a, b) => a.rect.top - b.rect.top || a.rect.left - b.rect.left).map((item) => item.id);
    const ast = siblings.map((sibling) => sibling.id);
    if (visuals.join("/") === ast.join("/")) return;
    self.notice = "视觉顺序与结构顺序不一致，可右键「按视觉整理顺序」";
    self.renderUI();
  }
  function refresh() {
    const flow = flowHeight(doc);
    const minHeight = Math.max(doc.documentElement.clientHeight, flow + 200) + "px";
    if (doc.body.style.minHeight !== minHeight)
      doc.body.style.minHeight = minHeight;
    doc.documentElement.classList.toggle("wb-geometry-sort", !mode);
    const available = toolbarViewport(), occluded = !available;
    if (occluded) cancel();
    renderRulers();
    if (active) {
      if (self.doc !== active.model || self.device !== active.device || !active.element.isConnected) {
        cancel();
      } else return;
    }
    const n = self.findNode(self.selectedId), el = n && findElement(n.id);
    const shown = !!n && !!el && !self.immersive && editable(self, n) && !el.closest("[data-sky-slot]");
    overlay.style.display = shown && !occluded ? "block" : "none";
    bar.style.display = "none";
    moveBadge.style.display = shown && !occluded ? "grid" : "none";
    syncRulers();
    guideLayer.hidden = !!self.immersive;
    if (!shown) {
      safeKey = "";
      safeLocked = false;
      frame.parentElement.style.marginTop = "";
      renderRulers();
      renderGuides();
      return;
    }
    overlay.dataset.node = n.id;
    if (occluded) {
      safeKey = "";
      safeLocked = false;
      frame.parentElement.style.marginTop = "";
      renderGuides();
      return;
    }
    const r = box(el);
    overlay.style.left = r.x + "px";
    overlay.style.top = r.y + "px";
    overlay.style.width = r.width + "px";
    overlay.style.height = r.height + "px";
    for (const handle of overlay.querySelectorAll(
      "[data-wb-geometry-handle]"
    )) {
      const p = handlePosition(
        handle.dataset.wbGeometryHandle || "",
        r.width,
        r.height
      );
      const extra = Math.max(0, 8 - p.size), h = handle.dataset.wbGeometryHandle || "";
      handle.style.left = p.x - (h.includes("w") ? extra : 0) + "px";
      handle.style.top = p.y - (h.includes("n") ? extra : 0) + "px";
      handle.style.width = Math.max(8, p.size) + "px";
      handle.style.height = Math.max(8, p.size) + "px";
    }
    owner.textContent = n.name || n.type.replace("core.", "");
    bar.style.maxWidth = Math.max(100, frame.clientWidth) + "px";
    const f = box(frame), sx = f.width / frameNumber(win, "innerWidth", window.innerWidth) || 1, sy = f.height / frameNumber(win, "innerHeight", window.innerHeight) || 1;
    const target = {
      x: f.x + r.x * sx,
      y: f.y + r.y * sy,
      width: r.width * sx,
      height: r.height * sy
    };
    const key = n.id + ":" + self.device + ":" + f.width + ":" + f.height + ":" + window.innerWidth + ":" + window.innerHeight + ":" + JSON.stringify([available.x - f.x, available.y - f.y, available.width, available.height]);
    if (safeKey !== key) {
      safeKey = key;
      safeLocked = false;
    }
    const clipped = available.x !== f.x || available.y !== f.y || available.width !== f.width || available.height !== f.height;
    const placement = chromePlacement(
      target,
      { width: bar.offsetWidth, height: bar.offsetHeight },
      available,
      {
        x: available.x,
        y: clipped ? available.y : f.y - 18 - bar.offsetHeight - 6,
        width: available.width,
        height: bar.offsetHeight
      },
      safeLocked
    );
    if (placement.placement === "safe") safeLocked = true;
    frame.parentElement.style.marginTop = "";
    bar.dataset.node = n.id;
    bar.title = "组件：" + (n.name || n.type) + " · " + n.id;
    bar.dataset.placement = placement.placement;
    bar.style.top = placement.y + "px";
    bar.style.left = placement.x + "px";
    move.hidden = !mode;
    const badgeSize = 26;
    const badge = chromePlacement(
      {
        x: target.x + target.width / 2 - badgeSize / 2,
        y: target.y,
        width: badgeSize,
        height: badgeSize
      },
      { width: badgeSize, height: badgeSize },
      available,
      {
        x: available.x,
        y: available.y,
        width: available.width,
        height: badgeSize
      },
      safeLocked
    );
    moveBadge.style.left = badge.x + "px";
    moveBadge.style.top = badge.y + "px";
    renderGuides();
  }
  function cancel(keep = false) {
    if (cancelGuide) {
      const stop = cancelGuide;
      cancelGuide = null;
      stop();
    }
    if (active) {
      const g = active;
      suppressClick = true;
      active = null;
      if (g.capture.hasPointerCapture(g.id))
        g.capture.releasePointerCapture(g.id);
      if (keep) {
        if (!provisional.has(g.element)) provisional.set(g.element, g.style);
      } else {
        if (g.style === null) g.element.removeAttribute("style");
        else g.element.setAttribute("style", g.style);
        if (g.parentStyle === null) g.parent.removeAttribute("style");
        else g.parent.setAttribute("style", g.parentStyle);
      }
      g.target.removeAttribute("data-wb-geometry-drop");
      if (!keep && g.pending && self.doc === g.model) self.refreshCanvas();
    }
    readout.style.display = "none";
    renderGuides();
  }
  function begin(e, handle) {
    if (e.button !== 0 || !mode || self.immersive || self.busy || frame.dataset.canvasLoading || !toolbarViewport())
      return;
    const node = self.findNode(self.selectedId), el = node && findElement(node.id);
    if (!node || !el || !editable(self, node) || el.closest("[data-sky-slot]"))
      return;
    invalidateGeometry(self);
    cancel();
    const pending = !!self._canvasTimer || !!self._geometryPendingPatch;
    self._geometryPendingPatch = void 0;
    self._patchSeq++;
    if (self._canvasTimer) {
      clearTimeout(self._canvasTimer);
      self._canvasTimer = void 0;
    }
    e.preventDefault();
    e.stopImmediatePropagation();
    const capture = e.currentTarget === doc ? el : e.currentTarget;
    capture.setPointerCapture(e.pointerId);
    const parentId = self.findParent(node.id)?.id || "";
    const cs = frameStyle(win, el);
    const position = cs.position === "fixed" ? "fixed" : "absolute";
    let parent = parentId ? findElement(parentId) : doc.documentElement;
    if (position === "fixed") {
      parent = doc.documentElement;
      for (let ancestor = el.parentElement; ancestor && ancestor !== doc.documentElement; ancestor = ancestor.parentElement) {
        const style = frameStyle(win, ancestor);
        if (style.transform !== "none" || style.perspective !== "none" || style.filter !== "none" || /paint|layout|strict|content/.test(style.contain) || /transform|perspective|filter/.test(style.willChange)) {
          parent = ancestor;
          break;
        }
      }
    } else if (!parentId) {
      parent = el.offsetParent || doc.documentElement;
      if (parent === doc.body && frameStyle(win, parent).position === "static")
        parent = doc.documentElement;
    }
    const viewport = parent === doc.documentElement;
    if (!parent) return;
    const b = box(el), p = viewport ? {
      x: b.x + (position === "fixed" ? 0 : frameScroll(win, "scrollX")),
      y: b.y + (position === "fixed" ? 0 : frameScroll(win, "scrollY"))
    } : localPoint(parent, { x: b.x, y: b.y });
    const ps = frameStyle(win, parent);
    const sx = viewport ? 1 : box(parent).width / parent.offsetWidth || 1, sy = viewport ? 1 : box(parent).height / parent.offsetHeight || 1;
    const start = {
      x: p.x - numeric(cs.marginLeft, 0),
      y: p.y - numeric(cs.marginTop, 0),
      width: b.width / sx,
      height: b.height / sy
    };
    const targets = [
      { id: "parent-left", axis: "x", position: 0 },
      { id: "parent-top", axis: "y", position: 0 },
      { id: "parent-right", axis: "x", position: parent.clientWidth },
      { id: "parent-bottom", axis: "y", position: parent.clientHeight },
      { id: "parent-center-x", axis: "x", position: parent.clientWidth / 2 },
      { id: "parent-center-y", axis: "y", position: parent.clientHeight / 2 }
    ];
    for (const other of Array.from(
      parent.querySelectorAll("[data-sky-id]")
    )) {
      if (other === el || el.contains(other) || other.closest("[data-sky-slot]"))
        continue;
      const q = box(other), v = localPoint(parent, { x: q.x, y: q.y });
      for (const x of [v.x, v.x + q.width / sx / 2, v.x + q.width / sx])
        targets.push({ id: "edge", axis: "x", position: x });
      for (const y of [v.y, v.y + q.height / sy / 2, v.y + q.height / sy])
        targets.push({ id: "edge", axis: "y", position: y });
    }
    for (const guide of guides()) {
      const v = localPoint(parent, {
        x: guide.axis === "x" ? guide.position - frameScroll(win, "scrollX") : 0,
        y: guide.axis === "y" ? guide.position - frameScroll(win, "scrollY") : 0
      });
      targets.push({ ...guide, position: v[guide.axis] });
    }
    const canvasHeight = Math.max(
      flowHeight(doc),
      start.y + start.height + 400
    );
    const origin = viewport ? {
      x: position === "fixed" ? -frameScroll(win, "scrollX") : 0,
      y: position === "fixed" ? -frameScroll(win, "scrollY") : 0
    } : localPoint(parent, { x: -frameScroll(win, "scrollX"), y: -frameScroll(win, "scrollY") });
    const bounds = {
      x: origin.x - numeric(cs.marginLeft, 0),
      y: origin.y - numeric(cs.marginTop, 0),
      width: doc.documentElement.clientWidth / sx,
      height: canvasHeight / sy
    };
    targets.push(
      { id: "canvas-left", axis: "x", position: bounds.x },
      { id: "canvas-right", axis: "x", position: bounds.x + bounds.width },
      { id: "canvas-top", axis: "y", position: bounds.y },
      { id: "canvas-bottom", axis: "y", position: bounds.y + bounds.height }
    );
    const parentValues = {};
    if (position !== "fixed" && parentId && ps.position === "static")
      parentValues.position = "relative";
    if (position !== "fixed" && parentId && cs.position !== "absolute" && cs.position !== "fixed" && !definiteHeight(parent, win))
      parentValues.minHeight = round(parent.getBoundingClientRect().height / sy) + "px";
    const originalStyle = el.getAttribute("style"), baseTransform = cs.transform === "none" ? "" : cs.transform;
    if (baseTransform) el.style.transform = baseTransform;
    el.style.transition = "none";
    el.style.animation = "none";
    active = {
      parentValues,
      bounds,
      overflow: contentOverflow(
        el,
        doc.documentElement.clientWidth,
        canvasHeight
      ),
      canvasWidth: doc.documentElement.clientWidth,
      canvasHeight,
      capture,
      viewport,
      position,
      originalPosition: cs.position,
      gridSnapped: false,
      marginX: numeric(cs.marginLeft, 0) + numeric(cs.marginRight, 0),
      marginY: numeric(cs.marginTop, 0) + numeric(cs.marginBottom, 0),
      pending,
      baseTransform,
      node,
      model: self.doc,
      device: self.device,
      element: el,
      parent,
      parentId,
      handle,
      start,
      screenStart: b,
      current: start,
      pointer: eventPoint(e),
      style: originalStyle,
      parentStyle: parent.getAttribute("style"),
      limits: {
        minWidth: Math.max(8, cssPixels(cs.minWidth, parent.clientWidth, 8)),
        minHeight: Math.max(8, cssPixels(cs.minHeight, parent.clientHeight, 8)),
        maxWidth: cssPixels(cs.maxWidth, parent.clientWidth, 1e5),
        maxHeight: cssPixels(cs.maxHeight, parent.clientHeight, 1e5)
      },
      target: parent,
      changed: false,
      id: e.pointerId,
      guides: targets,
      basisWidth: viewport ? frameNumber(win, "innerWidth", window.innerWidth) : parent.clientWidth,
      basisHeight: viewport ? frameNumber(win, "innerHeight", window.innerHeight) : parent.clientHeight,
      definite: viewport || definiteHeight(parent, win)
    };
  }
  function snapToGrid(rect, handle, bounds, guideX, guideY, guideTolerance, tickTolerance) {
    const step = Math.max(1, Math.round(gridStep));
    const nearTick = (value) => Math.round(value / step) * step;
    const up = (value) => Math.ceil(value / step) * step;
    const down = (value) => Math.floor(value / step) * step;
    const minX = bounds.x, maxX = bounds.x + bounds.width;
    const guideDelta = (edges, positions) => {
      let best = null;
      for (const gp of positions)
        for (const edge of edges) {
          const d = gp - edge;
          if (Math.abs(d) <= guideTolerance && (best === null || Math.abs(d) < Math.abs(best)))
            best = d;
        }
      return best;
    };
    const settle = (value, positions) => {
      const gd = guideDelta([value], positions);
      if (gd !== null) return value + gd;
      const tick = nearTick(value);
      return Math.abs(tick - value) <= tickTolerance ? tick : value;
    };
    if (handle === "move") {
      const dx = guideDelta(
        [rect.x, rect.x + rect.width / 2, rect.x + rect.width],
        guideX
      );
      let x = dx !== null ? rect.x + dx : settle(rect.x, []);
      if (dx === null && rect.width > bounds.width + 1e-3) x = rect.x;
      if (dx === null && rect.width <= bounds.width + 1e-3) {
        if (x < minX - 1e-3) x = up(minX);
        if (x + rect.width > maxX + 1e-3) x = down(maxX - rect.width);
        if (x < minX - 1e-3) x = rect.x;
      }
      const dy = guideDelta(
        [rect.y, rect.y + rect.height / 2, rect.y + rect.height],
        guideY
      );
      const y = dy !== null ? rect.y + dy : settle(rect.y, []);
      return { ...rect, x, y };
    }
    let left = settle(rect.x, guideX), right = settle(rect.x + rect.width, guideX), top = settle(rect.y, guideY), bottom = settle(rect.y + rect.height, guideY);
    if (left < minX - 1e-3) left = up(minX);
    if (right > maxX + 1e-3) right = down(maxX);
    if (right - left < 8 || bottom - top < 8) {
      left = rect.x;
      right = rect.x + rect.width;
      top = rect.y;
      bottom = rect.y + rect.height;
    }
    return { x: left, y: top, width: right - left, height: bottom - top };
  }
  function update(e) {
    const g = active;
    if (!g || e.pointerId !== g.id) return;
    if (self.doc !== g.model || self.device !== g.device || !g.element.isConnected) {
      cancel();
      return;
    }
    e.preventDefault();
    const pr = box(g.parent), sx = g.viewport ? 1 : pr.width / g.parent.offsetWidth || 1, sy = g.viewport ? 1 : pr.height / g.parent.offsetHeight || 1;
    const point = eventPoint(e);
    const delta = {
      x: (point.x - g.pointer.x) / sx,
      y: (point.y - g.pointer.y) / sy
    };
    if (Math.abs(delta.x) + Math.abs(delta.y) > 2) g.changed = true;
    if (Math.abs(delta.x) + Math.abs(delta.y) < 1e-3) return;
    const author = effective(
      g.node.props?.advanced?.aspectRatio,
      g.device
    ).split("/").map(Number);
    const ratioValue = author.length === 2 && author[0] > 0 && author[1] > 0 ? author[0] / author[1] : ratio || e.shiftKey ? g.start.width / g.start.height : 0;
    const snapped = solveGeometry(
      g.start,
      delta,
      g.handle,
      g.limits,
      g.bounds,
      g.guides,
      6 / Math.max(sx, sy),
      ratioValue,
      !e.altKey && Math.hypot(delta.x, delta.y) >= 4
    );
    let current = snapped.rect;
    const gridActive = !e.altKey && rulerHost.rulerVisible !== false && !self.immersive && ratioValue === 0 && Math.hypot(delta.x, delta.y) >= 4;
    if (gridActive) {
      const userGuides = g.guides.filter(
        (line) => String(line.id || "").startsWith("guide-")
      );
      const guideX = userGuides.filter((line) => line.axis === "x").map((line) => line.position), guideY = userGuides.filter((line) => line.axis === "y").map((line) => line.position);
      current = snapToGrid(
        current,
        g.handle,
        g.bounds,
        guideX,
        guideY,
        14 / Math.max(sx, sy),
        6 / Math.max(sx, sy)
      );
    }
    g.gridSnapped = gridActive;
    g.current = current;
    g.element.style.transform = "translate(" + (current.x - g.start.x) + "px," + (current.y - g.start.y) + "px) " + g.baseTransform;
    if (g.handle !== "move") {
      g.element.style.boxSizing = "border-box";
      g.element.style.width = current.width + "px";
      g.element.style.height = current.height + "px";
    }
    g.target.removeAttribute("data-wb-geometry-drop");
    g.target = g.parent;
    const origin = g.screenStart;
    const leftSource = point.x < origin.x - 30 || point.x > origin.x + origin.width + 30 || point.y < origin.y - 30 || point.y > origin.y + origin.height + 30;
    if (g.position !== "fixed" && g.handle === "move" && leftSource) {
      for (const hit of doc.elementsFromPoint(point.x, point.y)) {
        const candidate = hit.closest("[data-sky-id]");
        if (!candidate || candidate === g.element || g.element.contains(candidate) || candidate.closest("[data-sky-slot]"))
          continue;
        const n = self.findNode(candidate.dataset.skyId || "");
        if (n && editable(self, n) && (n.type === "core.container" || alignKeyOf(n.type))) {
          g.target = candidate;
          break;
        }
      }
      if (g.target !== g.parent)
        g.target.setAttribute("data-wb-geometry-drop", "true");
    }
    const b = box(g.element);
    const percent = (v, basis) => basis > 0 ? " / " + round(v / basis * 100) + "%" : "";
    readout.style.display = "block";
    readout.style.left = "18px";
    readout.style.right = "18px";
    readout.style.top = Math.max(20, Math.min(b.y + b.height + 8, frameNumber(win, "innerHeight", window.innerHeight) - 80)) + "px";
    readout.textContent = g.device + "  X " + round(current.x) + "px" + percent(current.x, g.basisWidth) + "  Y " + round(current.y) + "px" + (g.definite ? percent(current.y, g.basisHeight) : "") + "\nW " + round(current.width) + "px" + percent(current.width, g.basisWidth) + "  H " + round(current.height) + "px" + (g.definite ? percent(current.height, g.basisHeight) : "") + "\nΔX " + round(current.x - g.start.x) + "px  ΔY " + round(current.y - g.start.y) + "px  ΔW " + round(current.width - g.start.width) + "px  ΔH " + round(current.height - g.start.height) + "px";
    overlay.style.left = b.x + "px";
    overlay.style.top = b.y + "px";
    overlay.style.width = b.width + "px";
    overlay.style.height = b.height + "px";
    const near = g.guides.filter((t) => {
      const edges = t.axis === "x" ? [
        current.x,
        current.x + current.width / 2,
        current.x + current.width
      ] : [
        current.y,
        current.y + current.height / 2,
        current.y + current.height
      ];
      return edges.some(
        (v) => Math.abs(v - t.position) * Math.max(sx, sy) <= 18
      );
    }).map((t, i) => ({
      ...t,
      id: "auto-" + i,
      hit: snapped.lines.some(
        (l) => l.axis === t.axis && Math.abs(l.position - t.position) < 0.01
      )
    }));
    renderGuides(
      near.map((l) => {
        const pos = l.axis === "x" ? pr.x + (l.position - g.parent.scrollLeft + g.parent.clientLeft) * sx + frameScroll(win, "scrollX") : pr.y + (l.position - g.parent.scrollTop + g.parent.clientTop) * sy + frameScroll(win, "scrollY");
        return { ...l, position: pos };
      })
    );
  }
  async function finish(e) {
    const g = active;
    if (!g || g.id !== e.pointerId) return;
    const fresh = self.doc === g.model && self.device === g.device && g.element.isConnected && self.findNode(g.node.id) === g.node && self.findParent(g.node.id)?.id === (g.parentId || void 0);
    const target = g.target;
    const finalBox = box(g.element);
    let r = g.current;
    let parentId = g.parentId;
    if (target !== g.parent) {
      parentId = target.dataset.skyId || "";
      const q = localPoint(target, { x: finalBox.x, y: finalBox.y });
      const ts = frameStyle(win, g.element);
      const scaleX = box(target).width / target.offsetWidth || 1, scaleY = box(target).height / target.offsetHeight || 1;
      r = {
        ...r,
        x: q.x - numeric(ts.marginLeft, 0),
        y: q.y - numeric(ts.marginTop, 0),
        width: finalBox.width / scaleX,
        height: finalBox.height / scaleY
      };
    }
    cancel(fresh && g.changed);
    if (!fresh || !g.changed) {
      refresh();
      return;
    }
    const adv = g.node.props?.advanced || {};
    const w = target === g.parent ? g.basisWidth : target.clientWidth, h = target === g.parent ? g.basisHeight : target.clientHeight;
    const xdir = effective(adv.offsetXDir, g.device) || "left", ydir = effective(adv.offsetYDir, g.device) || "top";
    const moves = g.handle === "move";
    const growsX = moves || g.handle.includes("e") || g.handle.includes("w");
    const growsY = moves || g.handle.includes("n") || g.handle.includes("s");
    const keepFlow = !moves && (g.originalPosition === "static" || g.originalPosition === "relative");
    const values = {};
    if (!keepFlow) values.position = g.position;
    if (growsX && !keepFlow) {
      values.offsetXDir = xdir;
      values.offsetX = length(
        xdir === "right" ? w - r.x - r.width - g.marginX : r.x,
        effective(adv.offsetX, g.device),
        w
      );
    }
    if (growsY && !keepFlow) {
      values.offsetYDir = ydir;
      values.offsetY = length(
        ydir === "bottom" ? h - r.y - r.height - g.marginY : r.y,
        effective(adv.offsetY, g.device),
        h,
        target === g.parent ? g.definite : definiteHeight(target, win)
      );
    }
    if (g.handle !== "move" || target !== g.parent) {
      if (growsX)
        values.width = length(
          r.width,
          g.gridSnapped ? "px" : widthUnit === "auto" ? effective(adv.width, g.device) || "%" : widthUnit === "%" ? "%" : "px",
          w
        );
      if (growsY)
        values.height = length(
          r.height,
          g.gridSnapped ? "px" : effective(adv.height, g.device),
          h,
          target === g.parent ? g.definite : definiteHeight(target, win)
        );
    } else if (!effective(adv.width, g.device))
      values.width = length(r.width, widthUnit === "px" ? "px" : "%", w);
    const containers = [];
    if (g.parentId && Object.keys(g.parentValues).length)
      containers.push({ id: g.parentId, values: g.parentValues });
    if (parentId && target !== g.parent && frameStyle(win, target).position === "static")
      containers.push({ id: parentId, values: { position: "relative" } });
    const commit = {
      id: g.node.id,
      parentId,
      device: g.device,
      values,
      containers
    };
    const overflow = contentOverflow(g.element, g.canvasWidth, g.canvasHeight);
    const rejected = g.handle === "move" && overflow.some((v, i) => i !== 3 && v > g.overflow[i] + 1);
    opLogPush({
      t: Date.now(),
      page: doc.URL || location.href,
      node: g.node.id,
      handle: g.handle,
      device: g.device,
      start: g.start,
      end: r,
      values,
      overflow,
      rejected
    });
    if (rejected) {
      frame.dataset.geometryRejected = JSON.stringify({
        overflow,
        before: g.overflow,
        height: g.canvasHeight,
        width: g.canvasWidth
      });
      if (g.style === null) g.element.removeAttribute("style");
      else g.element.setAttribute("style", g.style);
      provisional.delete(g.element);
      self.notice = "内容将超出画布，请减小尺寸或调整定位。";
      self.renderUI();
    } else {
      submitGeometryCommit(self, commit, g.model, frame);
      if (g.handle === "move") {
        const movedId = g.node.id;
        win.setTimeout(() => hintOrderMismatch(movedId), 250);
      }
    }
    refresh();
  }
  const suppressSyntheticClick = (e) => {
    if (!suppressClick) return;
    suppressClick = false;
    e.preventDefault();
    e.stopImmediatePropagation();
  };
  for (const host of [win, window]) {
    host.addEventListener("click", suppressSyntheticClick, {
      capture: true,
      signal
    });
    host.addEventListener(
      "pointerdown",
      () => {
        suppressClick = false;
      },
      { capture: true, signal }
    );
  }
  doc.addEventListener(
    "wb-fit-content",
    (e) => {
      void fitGeometry(self, e.detail.id);
    },
    { signal }
  );
  doc.addEventListener(
    "pointerdown",
    (e) => {
      const target = e.target;
      if (!target?.closest || "isContentEditable" in target && target.isContentEditable === true || target.closest(
        "button,a,input,select,textarea,.sky-tabs > .sky-tabs-nav > label,.sky-accordion > .sky-accordion-item > summary,[data-wb-field],[data-wb-geometry],[data-wb-ruler],[data-wb-guides]"
      ))
        return;
      const el = target.closest("[data-sky-id]");
      if (el?.dataset.skyId === self.selectedId && e.detail < 2)
        begin(e, "move");
    },
    { capture: true, signal }
  );
  outer.addEventListener("pointermove", update, { capture: true, signal });
  outer.addEventListener("pointerup", finish, { capture: true, signal });
  outer.addEventListener("pointercancel", () => cancel(), {
    capture: true,
    signal
  });
  window.addEventListener(
    "scroll",
    () => {
      if (active) cancel();
      refresh();
    },
    { capture: true, signal }
  );
  window.addEventListener(
    "resize",
    () => {
      cancel();
      refresh();
    },
    { signal }
  );
  doc.addEventListener("pointermove", update, { capture: true, signal });
  doc.addEventListener("pointerup", finish, { capture: true, signal });
  doc.addEventListener("pointercancel", () => cancel(), {
    capture: true,
    signal
  });
  window.addEventListener(
    "keydown",
    (e) => {
      if (e.key === "Escape" && active) {
        e.preventDefault();
        e.stopImmediatePropagation();
        cancel();
        refresh();
      }
    },
    { capture: true, signal }
  );
  doc.addEventListener(
    "keydown",
    (e) => {
      if (e.key === "Escape") {
        cancel();
        refresh();
      }
    },
    { capture: true, signal }
  );
  doc.addEventListener(
    "dragstart",
    (e) => {
      if (active) {
        e.preventDefault();
        e.stopImmediatePropagation();
      }
    },
    { capture: true, signal }
  );
  win.addEventListener(
    "message",
    (e) => {
      if (e.origin === location.origin && e.source === window && e.data?.type === "wb-patch")
        cancel();
    },
    { capture: true, signal }
  );
  win.addEventListener(
    "scroll",
    () => {
      if (active) {
        cancel();
      }
      refresh();
    },
    { capture: true, signal }
  );
  win.addEventListener(
    "resize",
    () => {
      cancel();
      refresh();
    },
    { signal }
  );
  win.addEventListener(
    "blur",
    () => {
      cancel();
      refresh();
    },
    { signal }
  );
  const observer = new MutationObserver((records) => {
    if (!records.some((record) => {
      const target = record.target;
      return target.nodeType === 1 && !helperHost.contains(target) && !guideLayer.contains(target) && !readout.contains(target) && !rulerX.contains(target) && !rulerY.contains(target);
    }))
      return;
    if (!raf)
      raf = requestAnimationFrame(() => {
        raf = 0;
        refresh();
      });
  });
  observer.observe(doc.body, {
    subtree: true,
    childList: true,
    attributes: true,
    attributeFilter: ["data-wb-selected", "data-sky-id"]
  });
  const shellObserver = new MutationObserver(() => refresh());
  for (const element of [
    outer.querySelector(".wb-main"),
    outer.querySelector("#wb-inspector")
  ]) {
    if (element)
      shellObserver.observe(element, {
        attributes: true,
        attributeFilter: ["class", "hidden", "style"]
      });
  }
  const controller = {
    cancel,
    refresh,
    destroy() {
      cancel();
      abort.abort();
      observer.disconnect();
      shellObserver.disconnect();
      if (raf) cancelAnimationFrame(raf);
      overlay.remove();
      helperHost.remove();
      bar.remove();
      moveBadge.remove();
      rulerX.remove();
      rulerY.remove();
      guideLayer.remove();
      readout.remove();
      frame.parentElement.style.marginTop = "";
    }
  };
  controllers.set(self, controller);
  ownedFrame.__wbGeometryController = controller;
  refresh();
}
function presentGeometry(self, frame) {
  const model = self.doc, device = self.device, seq = ++self._patchSeq, oldDoc = frame.contentDocument, fingerprint = JSON.stringify(self.doc), epoch = geometryEpoch(self);
  if (self._canvasTimer) {
    clearTimeout(self._canvasTimer);
    self._canvasTimer = void 0;
  }
  self._geometryPendingPatch = seq;
  const started = performance.now();
  self.fetchCanvasHTML().then((html) => {
    if (self.doc !== model || JSON.stringify(self.doc) !== fingerprint || self.device !== device || self._patchSeq !== seq || frame.contentDocument !== oldDoc || !oldDoc)
      return;
    const compiled = new DOMParser().parseFromString(html, "text/html");
    const nodes = [];
    const collect = (list) => {
      for (const n of list) {
        nodes.push(n);
        collect(n.children || []);
      }
    };
    collect(model.root);
    const live = /* @__PURE__ */ new Map();
    for (const n of nodes) {
      const el = oldDoc.querySelector(".sky-c-" + n.id);
      if (!el || !compiled.querySelector(".sky-c-" + n.id))
        throw Error("几何预览缺少组件根:" + n.id);
      live.set(n.id, el);
    }
    for (const n of nodes) {
      if (n.type !== "core.tabs" && n.type !== "core.accordion") continue;
      const el = live.get(n.id);
      const tabs = n.type === "core.tabs";
      const wrappers = Array.from(
        el.querySelectorAll(
          tabs ? ":scope > .sky-tab-panel" : ":scope > .sky-accordion-item"
        )
      );
      const ids = wrappers.map(
        (wrapper) => wrapper.querySelector("[data-sky-id]")?.dataset.skyId || ""
      );
      const children = n.children || [];
      if (JSON.stringify(ids) === JSON.stringify(children.map((child) => child.id)))
        continue;
      const active = new Set(
        ids.filter(
          (_, index) => tabs ? !!el.querySelectorAll(
            ":scope > .sky-tabs-nav > input"
          )[index]?.checked : wrappers[index].hasAttribute("open")
        )
      );
      const shell = compiled.querySelector(".sky-c-" + n.id).cloneNode(true);
      for (const child of children) {
        const placeholder = shell.querySelector(".sky-c-" + child.id);
        if (!placeholder) throw Error("几何预览缺少结构槽位:" + child.id);
        placeholder.replaceWith(live.get(child.id));
      }
      el.replaceChildren(...Array.from(shell.childNodes));
      if (tabs) {
        const radios = Array.from(
          el.querySelectorAll(
            ":scope > .sky-tabs-nav > input"
          )
        );
        const selected = children.findIndex((child) => active.has(child.id));
        radios.forEach((radio, index) => {
          radio.checked = index === (selected < 0 ? 0 : selected);
        });
      } else {
        const details = el.querySelectorAll(
          ":scope > .sky-accordion-item"
        );
        children.forEach((child, index) => {
          if (ids.includes(child.id))
            details[index].open = active.has(child.id);
        });
      }
    }
    for (const n of nodes) {
      const next = compiled.querySelector(".sky-c-" + n.id);
      const el = live.get(n.id);
      let ancestor = next.parentElement;
      const path = [];
      while (ancestor && !Array.from(ancestor.classList).some((c) => c.startsWith("sky-c-"))) {
        path.unshift(
          Array.from(ancestor.parentElement?.children || []).indexOf(
            ancestor
          )
        );
        ancestor = ancestor.parentElement;
      }
      if (ancestor) {
        const id = Array.from(ancestor.classList).find((c) => c.startsWith("sky-c-")).slice(6);
        let target = live.get(id);
        for (const index of path) target = target?.children[index];
        if (target && el.parentElement !== target) target.append(el);
      }
    }
    const style = compiled.querySelector("style");
    if (style) {
      let css = oldDoc.getElementById("wb-live-css");
      if (!css) {
        css = oldDoc.createElement("style");
        css.id = "wb-live-css";
        oldDoc.head.append(css);
      }
      css.textContent = style.textContent;
    }
    for (const el of live.values()) {
      if (provisional.has(el)) {
        const original = provisional.get(el);
        if (original === null) el.removeAttribute("style");
        else el.setAttribute("style", original);
        provisional.delete(el);
      }
    }
    frame.dataset.geometryDocument = JSON.stringify(model);
    self._geometryPendingPatch = void 0;
    frame.contentWindow?.postMessage(
      { type: "wb-editor-refresh" },
      location.origin
    );
    self.syncCanvasState();
    self.markTreeSelection();
    refreshGeometry(self);
    frame.dataset.geometryTiming = JSON.stringify({
      request: started,
      response: performance.now(),
      present: performance.now()
    });
  }).catch((error) => {
    if (self._patchSeq === seq) {
      frame.dataset.geometryPresentError = error instanceof Error ? error.message : String(error);
      self._geometryPendingPatch = void 0;
      self.flushCanvas();
    }
  });
}
export {
  cancelGeometry,
  installGeometry,
  presentGeometry,
  refreshGeometry
};
