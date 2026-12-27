import {
  chromePlacement,
  framePoint,
} from "./geometry-chrome.js";
import { spacingPopover } from "./geometry-spacing.js";
import { layoutLabels } from "./grid-layout.js";
import { visibleOverflow } from "./geometry-visibility.js";
import { invalidateGeometry } from "./geometry-epoch.js";
import { provisional, presentGeometry } from "./geometry-present.js";
export { presentGeometry };
import {
  fitGeometry,
  commitGeometryEdit,
  submitGeometryCommit,
  initializeGeometry,
} from "./geometry-inspector.js";
import { wbText, wbFormat } from "./i18n.js";
import { canvasFrameElement } from "./canvas-frame.js";
import { postToCanvas } from "./bridge-channel.js";
import type { EditorInstance, Device } from "./instance.ts";
import type { EditorDocument, ComponentNode } from "./contracts.ts";
import {
  effective,
  override,
  round,
  toLocal,
} from "./geometry.js";
import type { Rect, Point, Handle, Guide, Limits } from "./geometry.ts";
import { commitGeometry, prepareGeometry, geometryFields } from "./geometry-transaction.js";
import type { GeometryCommit } from "./geometry-transaction.js";
import { createHandleLayer } from "./geometry-handles.js";
import { buildSnapTargets } from "./geometry-snap.js";
import { solveDragRect, geometryCommitValues } from "./geometry-resize.js";
import { mountBatchToolbar } from "./geometry-batch.js";
import { createMarquee } from "./geometry-marquee.js";
interface Controller {
  cancel(): void;
  refresh(): void;
  destroy(): void;
}
const controllers = new WeakMap<object, Controller>();
const OP_LOG_KEY = "go_wp:oplog:v1";
interface OpLogEntry {
  t: number;
  page: string;
  node: string;
  handle: string;
  device: string;
  start: Rect;
  end: Rect;
  values: Record<string, string>;
  overflow: number[];
  rejected: boolean;
}
function opLogPush(entry: OpLogEntry): void {
  try {
    const raw = localStorage.getItem(OP_LOG_KEY);
    const list = raw ? (JSON.parse(raw) as OpLogEntry[]) : [];
    list.push(entry);
    localStorage.setItem(OP_LOG_KEY, JSON.stringify(list.slice(-300)));
    const w = window as Window & {
      __wbOpLog?: () => OpLogEntry[];
      __wbOpLogClear?: () => void;
    };
    w.__wbOpLog = () => {
      try {
        return JSON.parse(localStorage.getItem(OP_LOG_KEY) || "[]");
      } catch {
        return [];
      }
    };
    w.__wbOpLogClear = () => localStorage.removeItem(OP_LOG_KEY);
  } catch {
    /* 隐私模式或配额不足时静默 */
  }
}
/**
 * 跨 frame 读取的兜底：iframe 重载或跨域时，innerWidth 等属性访问会抛
 * SecurityError/TypeError。统一走这里，失败时退回宿主 window 的尺寸 / 0 滚动，
 * 保证选中与保存不被几何层挡住。
 */
function frameNumber(view: Window, key: 'innerWidth' | 'innerHeight', fallback: number): number {
  try {
    const value = view[key];
    return Number.isFinite(value) ? value : fallback;
  } catch (error) {
    console.warn('几何层读取画布 ' + key + ' 失败，回退宿主尺寸', error);
    return fallback;
  }
}
function frameScroll(view: Window, key: 'scrollX' | 'scrollY'): number {
  try {
    const value = view[key];
    return Number.isFinite(value) ? value : 0;
  } catch (error) {
    console.warn('几何层读取画布 ' + key + ' 失败，回退到 0', error);
    return 0;
  }
}
/** defaultView 可能为 null（文档已卸载），此时滚动按 0 处理。 */
function frameScrollSafe(view: Window | null): number {
  return view ? frameScroll(view, 'scrollY') : 0;
}
function frameStyle(view: Window, el: Element): CSSStyleDeclaration {
  try {
    return view.getComputedStyle(el);
  } catch (error) {
    console.warn('几何层读取画布计算样式失败，回退宿主样式', error);
    try {
      return window.getComputedStyle(el);
    } catch (fallbackError) {
      console.warn('宿主样式也不可用，跳过本次几何计算', fallbackError);
      // 返回空声明：调用方只读属性，缺失值即视为 auto/static。
      return { position: 'static', height: 'auto' } as CSSStyleDeclaration;
    }
  }
}
function currentController(self: object): Controller | undefined {
  const frame = canvasFrameElement() as
    (HTMLIFrameElement & { __wbGeometryController?: Controller }) | null;
  return frame?.__wbGeometryController || controllers.get(self);
}
export function cancelGeometry(self: object): void {
  invalidateGeometry(self);
  const ctrl = currentController(self);
  if (ctrl) { ctrl.cancel(); return; }
  // 父页没有安装控制器（控制器在沙箱画布桥内）：经消息通知桥侧取消当前手势。
  if (typeof document !== "undefined" && document.getElementById("wb-canvas")) postToCanvas("wb-geometry-cancel");
}
export function refreshGeometry(self: object): void {
  const ctrl = currentController(self);
  if (ctrl) { ctrl.refresh(); return; }
  if (typeof document !== "undefined" && document.getElementById("wb-canvas")) postToCanvas("wb-geometry-refresh");
}
function editable(self: EditorInstance, node: ComponentNode): boolean {
  let n: ComponentNode | null = node;
  while (n) {
    if (n.locked || n.type === "core.layoutslot") return false;
    n = self.findParent(n.id);
  }
  return true;
}
function contentOverflow(
  root: HTMLElement,
  width: number,
  height: number,
): number[] {
  return visibleOverflow(
    root,
    width,
    height,
    frameScrollSafe(root.ownerDocument.defaultView),
  );
}
function box(el: Element): Rect {
  const r = el.getBoundingClientRect();
  return { x: r.left, y: r.top, width: r.width, height: r.height };
}
function cssPixels(raw: string, basis: number, fallback: number): number {
  if (raw.endsWith("%")) return (numeric(raw, fallback) * basis) / 100;
  return raw.endsWith("px") || raw === "0" ? numeric(raw, fallback) : fallback;
}
function numeric(raw: string, fallback: number): number {
  const n = parseFloat(raw);
  return Number.isFinite(n) ? n : fallback;
}
function definiteHeight(el: HTMLElement, win: Window): boolean {
  // Typed OM 保留 auto 与百分比，避免把布局后的非零像素误认作确定高度。
  const typed =
    (
      el as HTMLElement & {
        computedStyleMap?: () => Map<string, { toString(): string }>;
      }
    )
      .computedStyleMap?.()
      .get("height")
      ?.toString() || "";
  if (typed === "auto" || typed.endsWith("%") || !typed) return false;
  return (
    /^[-0-9.]+px$/.test(typed) ||
    (/^calc/.test(typed) && frameStyle(win, el).height !== "auto")
  );
}
function localPoint(el: HTMLElement, client: Point): Point {
  const r = box(el);
  return toLocal(
    client,
    r,
    { x: el.scrollLeft, y: el.scrollTop },
    { x: el.clientLeft, y: el.clientTop },
    { x: r.width / el.offsetWidth || 1, y: r.height / el.offsetHeight || 1 },
  );
}
export function installGeometry(
  self: EditorInstance,
  frame: HTMLIFrameElement,
  labels = layoutLabels(),
  selectedInstance?: (id:string)=>HTMLElement|null,
): void {
  const ownedFrame = frame as HTMLIFrameElement & {
    __wbGeometryController?: Controller;
  };
  ownedFrame.__wbGeometryController?.destroy();
  controllers.get(self)?.destroy();
  const frameDoc = frame.contentDocument,
    frameWin = frame.contentWindow;
  if (!frameDoc || !frameWin) return;
  initializeGeometry(self);
  const outer = frame.ownerDocument;
  const doc: Document = frameDoc,
    win: Window = frameWin;
  // sandbox 模式下 outer.body === doc.body（outer 为桥脚本虚拟宿主），HUD 必须压过站点组件层级，
  // 避免吸顶导航栏盖到刻度尺/参考线/选框之上穿模；父页宿主模式下保持 0+ 不压过工作台弹层。
  const inFrame = outer.body === doc.body,
    docZBase = 100000,
    outerZBase = inFrame ? docZBase : 0;
  const abort = new AbortController(),
    signal = abort.signal;
  let active: Gesture | null = null,
    ratio = false,
    mode = true,
    gridStep = 10,
    raf = 0;
  let moveRaf = 0;
  let pendingMove: PointerEvent | null = null;
  let lastMoveEvent: PointerEvent | null = null;
  let lastPointer: Point | null = null;
  let autoScrollRaf = 0;
  let marquee: {
    id: number;
    capture: HTMLElement;
    start: Point;
    abort: AbortController;
    moved: boolean;
  } | null = null;
  let marqueeCtl: ReturnType<typeof createMarquee> | null = null;
  let suppressClick = false;
  let safeKey = "";
  let safeLocked = false;
  let lastGuideTap: { id: string; time: number } | null = null;
  let cancelGuide: (() => void) | null = null;
  let rulerGuide: {
    id: string;
    axis: "x" | "y";
    model: EditorDocument;
    device: Device;
    value: number;
  } | null = null;
  interface Gesture {
    node: ComponentNode;
    model: EditorDocument;
    device: Device;
    element: HTMLElement;
    parent: HTMLElement;
    parentId: string;
    handle: Handle;
    start: Rect;
    screenStart: Rect;
    current: Rect;
    pointer: Point;
    startScroll: Point;
    style: string | null;
    parentStyle: string | null;
    limits: Limits;
    target: HTMLElement;
    changed: boolean;
    id: number;
    guides: Guide[];
    pending: boolean;
    parentValues: Record<string, string>;
    baseTransform: string;
    basisWidth: number;
    basisHeight: number;
    definite: boolean;
    marginX: number;
    marginY: number;
    capture: HTMLElement;
    viewport: boolean;
    position: "absolute" | "fixed";
    originalPosition: string;
    gridSnapped: boolean;
    bounds: Rect;
    overflow: number[];
    canvasWidth: number;
    canvasHeight: number;
    extension?: HTMLElement;
    gridResize?: {
      device: Device;
      tracks: number[];
      currentTracks: number[];
      col: number;
      neighbor: number;
      gap: number;
      total: number;
      minTrack: number;
    };
  }
  function detectGridResize(
    parent: HTMLElement,
    el: HTMLElement,
    handle: Handle,
    cs: CSSStyleDeclaration,
    ps: CSSStyleDeclaration,
    win: Window,
    parentNode: ComponentNode | null | undefined,
    canvasWidth: number,
  ): Gesture["gridResize"] {
    if (handle === "move" || (!handle.includes("e") && !handle.includes("w"))) return undefined;
    if (cs.position !== "static" && cs.position !== "relative") return undefined;
    if (ps.display !== "grid") return undefined;
    const layout = parentNode?.props?.layout as { engine?: string } | undefined;
    if (parentNode?.type !== "core.container" || layout?.engine !== "grid") return undefined;
    const colEnd = (cs.gridColumnEnd || "").trim();
    if (colEnd === "-1" || /^span\s+([2-9]|\d{2,})$/i.test(colEnd)) return undefined;
    const tracks = (ps.gridTemplateColumns || "")
      .trim()
      .split(/\s+/)
      .map((s) => parseFloat(s))
      .filter((n) => Number.isFinite(n) && n > 0);
    if (tracks.length < 2) return undefined;
    const gap = numeric(ps.columnGap, 0);
    const parentRect = parent.getBoundingClientRect();
    const contentLeft = parentRect.left + parent.clientLeft + numeric(ps.paddingLeft, 0);
    const relLeft = el.getBoundingClientRect().left - contentLeft;
    let col = 0;
    let acc = 0;
    let bestDist = Number.POSITIVE_INFINITY;
    for (let i = 0; i < tracks.length; i++) {
      const dist = Math.abs(relLeft - acc);
      if (dist < bestDist) {
        bestDist = dist;
        col = i;
      }
      acc += tracks[i] + gap;
    }
    const neighbor = handle.includes("e")
      ? (col + 1 < tracks.length ? col + 1 : col - 1)
      : (col - 1 >= 0 ? col - 1 : col + 1);
    if (neighbor < 0 || neighbor >= tracks.length || neighbor === col) return undefined;
    const device: Device = self.device;
    const total = tracks.reduce((s, n) => s + n, 0);
    if (total <= 0) return undefined;
    const minTrack = Math.min((tracks[col]+tracks[neighbor])/3, Math.max(24, total * 0.06));
    return {
      device,
      tracks,
      currentTracks: tracks.slice(),
      col,
      neighbor,
      gap,
      total,
      minTrack,
    };
  }
  const overlay = doc.createElement("div");
  overlay.dataset.wbGeometry = "";
  overlay.setAttribute("aria-label", wbText('wbGeo027', '组件几何编辑'));
  overlay.style.cssText =
    "position:fixed;z-index:30;pointer-events:none;border:1px solid var(--wb-line,#08633e);box-sizing:border-box;display:none;";
  const helperHost = doc.createElement("div");
  helperHost.dataset.wbGeometryLayer = "";
  helperHost.style.cssText =
    `position:fixed;inset:0;overflow:clip;pointer-events:none;z-index:${docZBase + 20};transform:translateZ(0)`;
  doc.body.append(helperHost);
  helperHost.append(overlay);
  const bar = outer.createElement("div");
  bar.style.cssText =
    `position:fixed;z-index:${outerZBase + 40};display:flex;flex-wrap:wrap;width:max-content;max-width:calc(100vw - 36px);gap:2px;pointer-events:auto;white-space:nowrap;background:var(--wb-action,#161617);color:var(--wb-contrast,#fff);font:12px system-ui;box-shadow:0 2px 8px #0003;border-radius:5px;padding:2px;box-sizing:border-box;`;
  bar.dataset.wbGeometryToolbar = "";
  bar.setAttribute("role", "toolbar");
  bar.setAttribute("aria-label",labels.tools);
  bar.style.paddingLeft = "32px";
  bar.style.borderRadius = "8px";
  outer.body.append(bar);
  const moveBadge = outer.createElement("button");
  moveBadge.type = "button";
  moveBadge.dataset.wbGeometryMoveBadge = "";
  moveBadge.setAttribute("aria-label", labels.moving);
  moveBadge.title = labels.moving;
  moveBadge.innerHTML =
    '<svg viewBox="0 0 24 24" width="14" height="14" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M12 2v20M2 12h20M12 2l-3 3M12 2l3 3M12 22l-3-3M12 22l3-3M2 12l3-3M2 12l3 3M22 12l-3-3M22 12l-3 3"/></svg>';
  moveBadge.style.cssText =
    `position:fixed;z-index:${outerZBase + 40};display:none;width:26px;height:26px;padding:0;border:1px solid var(--wb-line,#08633e);border-radius:50%;background:var(--wb-surface,#fff);color:var(--wb-line,#08633e);box-shadow:0 2px 8px #0003;cursor:move;touch-action:none;place-items:center;`;
  moveBadge.addEventListener("pointerdown", (e) => begin(e, "move"), { signal });
  outer.body.append(moveBadge);
  const readout = doc.createElement("output");
  readout.dataset.wbGeometryReadout = "";
  readout.style.cssText =
    `position:fixed;z-index:${docZBase + 40};pointer-events:none;background:var(--wb-action,#161617);color:var(--wb-contrast,#fff);font:12px system-ui;padding:6px;white-space:pre-wrap;max-width:calc(100vw - 36px);box-sizing:border-box;display:none`;
  doc.body.append(readout);
  let buttonGroup = outer.createElement("div");
  function group(): void {
    buttonGroup = outer.createElement("div");
    buttonGroup.style.cssText =
      "display:flex;gap:2px;border-left:1px solid #ffffff33;padding-left:3px";
    bar.append(buttonGroup);
  }
  group();
  function button(
    label: string,
    title: string,
    action: () => void,
  ): HTMLButtonElement {
    const b = outer.createElement("button");
    b.type = "button";
    b.textContent = label;
    b.title = title;
    b.setAttribute("aria-label", title);
    b.style.cssText =
      "color:inherit;background:transparent;border:0;padding:5px;cursor:pointer;";
    b.addEventListener(
      "click",
      (e) => {
        e.stopPropagation();
        action();
      },
      { signal },
    );
    buttonGroup.append(b);
    return b;
  }
  const modeButton = button(labels.free, labels.mode, () => {
    cancel();
    mode = !mode;
    modeButton.textContent = mode ? labels.free : labels.order;
    refresh();
  });
  let widthUnit: "auto" | "%" | "px" = "auto";
  // 单位、比例和对齐命令由右键菜单触发。
  window.addEventListener(
    "wb-geometry-command",
    (ev) => {
      const detail = (ev as CustomEvent<{ op?: string; id?: string }>).detail || {};
      if (detail.op === "geometry-mode") {
        cancel();
        mode = !mode;
        modeButton.textContent = mode ? labels.free : labels.order;
        self.notice = mode
          ? wbText('wbGeo039', '自由移动模式：拖动只调整位置')
          : wbText('wbGeo040', '排序模式：拖动组件到目标前后调整结构');
        self.renderUI();
        doc.documentElement.classList.toggle("wb-geometry-sort", !mode);
        refresh();
      } else if (detail.op === "geometry-unit") {
        widthUnit = widthUnit === "auto" ? "%" : widthUnit === "%" ? "px" : "auto";
      } else if (detail.op === "geometry-ratio") {
        ratio = !ratio;
      } else if (detail.op === "ruler-toggle") {
        rulerHost.rulerVisible = rulerHost.rulerVisible === false;
        try { localStorage.setItem("go_wp:ruler-visible", String(rulerHost.rulerVisible)); } catch (_) { /* 隐私模式忽略 */ }
        syncRulers();
      } else if (detail.op === "ruler-step") {
        var step = Math.max(1, Math.min(200, Math.round(Number((detail as { value?: unknown }).value) || 10)));
        gridStep = step;
        try { localStorage.setItem("go_wp:ruler-step", String(step)); } catch (_) { /* 隐私模式忽略 */ }
        renderRulers();
      } else if (detail.op === "ruler-drag") {
        rulerGuideCommand((detail as { value?: unknown }).value);
      } else if (detail.op === "reset-geometry") {
        const node = self.findNode(detail.id || self.selectedId);
        if (!node || !editable(self, node)) return;
        cancel();
        const advanced = (node.props?.advanced || {}) as Record<string, unknown>;
        const changes: Record<string, unknown> = {};
        for (const k of geometryFields)
          changes["props.advanced." + k] = override(advanced[k], self.device, "");
        void commitGeometryEdit(self, node, changes);
      } else if (detail.op === "fit-full-width") {
        const node = self.findNode(detail.id || self.selectedId);
        if (!node || !editable(self, node)) return;
        cancel();
        const advanced = (node.props?.advanced || {}) as Record<string, unknown>;
        const changes: Record<string, unknown> = {
          "props.advanced.width": override(advanced.width, self.device, "100%"),
          "props.advanced.height": override(
            advanced.height,
            self.device,
            self.device !== "desktop" && effective(advanced.height, "desktop")
              ? "auto"
              : "",
          ),
        };
        if (effective(advanced.offsetX, self.device)) {
          changes["props.advanced.offsetX"] = override(
            advanced.offsetX,
            self.device,
            self.device !== "desktop" && effective(advanced.offsetX, "desktop")
              ? "0px"
              : "",
          );
          changes["props.advanced.offsetXDir"] = override(
            advanced.offsetXDir,
            self.device,
            "",
          );
        }
        const curMargin = (
          advanced.margin as Record<string, Record<string, string>> | undefined
        )?.[self.device];
        if (curMargin?.left === "auto") {
          changes["props.advanced.margin." + self.device + ".left"] = "";
        }
        if (curMargin?.right === "auto") {
          changes["props.advanced.margin." + self.device + ".right"] = "";
        }
        self.notice = wbText('wbGeo041', '已切换为适应全宽（100%），可撤销。');
        self.renderUI();
        void commitGeometryEdit(self, node, changes);
      } else if (
        detail.op === "align-left" ||
        detail.op === "align-center" ||
        detail.op === "align-right"
      ) {
        const node = self.findNode(detail.id || self.selectedId);
        if (!node || !editable(self, node)) return;
        cancel();
        const advanced = (node.props?.advanced || {}) as Record<string, unknown>;
        const pos = effective(advanced.position, self.device);
        const leftVal = detail.op === "align-left" ? "0px" : "auto";
        const rightVal = detail.op === "align-right" ? "0px" : "auto";
        const changes: Record<string, unknown> = {};
        changes["props.advanced.margin." + self.device + ".left"] = leftVal;
        changes["props.advanced.margin." + self.device + ".right"] = rightVal;
        if (pos === "absolute" || pos === "fixed") {
          changes["props.advanced.offsetXDir"] = override(
            advanced.offsetXDir,
            self.device,
            detail.op === "align-left"
              ? "left"
              : detail.op === "align-center"
                ? "both"
                : "right",
          );
          changes["props.advanced.offsetX"] = override(
            advanced.offsetX,
            self.device,
            "0px",
          );
        } else if (effective(advanced.offsetX, self.device)) {
          changes["props.advanced.offsetX"] = override(
            advanced.offsetX,
            self.device,
            self.device !== "desktop" && effective(advanced.offsetX, "desktop")
              ? "0px"
              : "",
          );
          changes["props.advanced.offsetXDir"] = override(
            advanced.offsetXDir,
            self.device,
            "",
          );
        }
        const label =
          detail.op === "align-left"
            ? wbText('wbGeo042', '靠左')
            : detail.op === "align-center"
              ? wbText('wbGeo008', '水平居中')
              : wbText('wbGeo043', '靠右');
        self.notice = wbFormat(wbText('wbGeo044', '已{label}对齐，可撤销。'), { label: label });
        self.renderUI();
        void commitGeometryEdit(self, node, changes);
      }
    },
    { signal },
  );
  group();
  // 编辑组件内容与双击共享同一入口。
  const editButton = button(labels.edit, labels.editTitle, () => {
    const el = findElement(self.selectedId);
    if (el) el.dispatchEvent(new MouseEvent("dblclick", { bubbles: true }));
  });
  button(labels.style, labels.style, () => {
    self.tab = "style";
    self.showEditPanel();
  });
  button(labels.motion, labels.motion, () => {
    self.tab = "motion";
    self.showEditPanel();
  });
  const spacingButton = button(labels.spacing,labels.adjust,()=>spacing.open());
  spacingButton.dataset.wbSpacingOpen = "";
  const spacing = spacingPopover(self, spacingButton, labels, () => findElement(self.selectedId), signal);
  button("•••", labels.more, () => {
    const el = findElement(self.selectedId);
    const r = bar.getBoundingClientRect();
    el?.dispatchEvent(new MouseEvent("contextmenu", {bubbles:true,cancelable:true,clientX:r.right,clientY:r.bottom}));
  });
  const handleLayer = createHandleLayer(
    doc,
    overlay,
    (e, h) => begin(e, h),
    signal,
  );
  try {
    handleLayer.setCoarse(win.matchMedia("(pointer: coarse)").matches);
  } catch {
    /* 无媒体查询环境按鼠标热区 */
  }
  // 标尺与角块由父页画布外侧的留白承载（沙箱桥内不能操作父页 DOM）：
  // 这里只计算刻度状态经 wb-ruler-state 交给父页，并从父页接收拖参考线坐标。
  const rulerHost = self as EditorInstance & { rulerVisible?: boolean };
  try {
    const savedStep = Number(localStorage.getItem("go_wp:ruler-step"));
    if (Number.isFinite(savedStep) && savedStep >= 1 && savedStep <= 200)
      gridStep = Math.round(savedStep);
  } catch {
    /* 隐私模式忽略 */
  }
  try {
    const saved = localStorage.getItem("go_wp:ruler-visible");
    if (saved !== null) rulerHost.rulerVisible = saved !== "false";
  } catch {
    /* 隐私模式忽略 */
  }
  let lastRulerState = "";
  function publishRulerState(force = false): void {
    const enabled = rulerHost.rulerVisible !== false;
    const visible = enabled && !self.immersive;
    const step = Math.max(1, Math.round(gridStep));
    const scrollX = frameScroll(win, "scrollX");
    const scrollY = frameScroll(win, "scrollY");
    const width = frameNumber(win, "innerWidth", window.innerWidth);
    const height = frameNumber(win, "innerHeight", window.innerHeight);
    const key = [
      visible ? 1 : 0,
      enabled ? 1 : 0,
      step,
      scrollX,
      scrollY,
      width,
      height,
    ].join(":");
    if (!force && key === lastRulerState) return;
    lastRulerState = key;
    window.dispatchEvent(
      new CustomEvent("wb-ruler-state", {
        detail: { visible, enabled, step, scrollX, scrollY, width, height },
      }),
    );
  }
  const syncRulers = (): void => {
    publishRulerState();
  };
  function renderRulers(): void {
    publishRulerState();
  }
  syncRulers();
  function eventPoint(e: MouseEvent): Point {
    const target = e.target as Node | null;
    if (target?.ownerDocument === doc) return { x: e.clientX, y: e.clientY };
    return framePoint(
      { x: e.clientX, y: e.clientY },
      box(frame),
      frameNumber(win, 'innerWidth', window.innerWidth),
      frameNumber(win, 'innerHeight', window.innerHeight),
    );
  }
  const guideLayer = outer.createElement("div");
  guideLayer.dataset.wbGuides = "";
  guideLayer.style.cssText =
    `position:fixed;inset:0;pointer-events:none;z-index:${outerZBase + 18};`;
  outer.body.append(guideLayer);
  function guides(): Guide[] {
    return ((self.doc.editor?.guides?.[self.device] || []) as Guide[]).filter(
      (g) => Number.isFinite(g.position),
    );
  }
  function renderGuides(extra: Guide[] = []): void {
    const f = box(frame),
      sx = f.width / frameNumber(win, 'innerWidth', window.innerWidth) || 1,
      sy = f.height / frameNumber(win, 'innerHeight', window.innerHeight) || 1;
    const current = [
      ...guides().filter((g) => !extra.some((v) => v.id === g.id)),
      ...extra,
    ];
    for (const child of Array.from(guideLayer.children))
      if (!current.some((g) => g.id === (child as HTMLElement).dataset.wbGuide))
        child.remove();
    for (const g of current) {
      let l = Array.from(guideLayer.children).find(
        (child) => (child as HTMLElement).dataset.wbGuide === g.id,
      ) as HTMLElement | undefined;
      const fresh = !l;
      if (!l) l = outer.createElement("div");
      l.dataset.wbGuide = g.id;
      const auto = g.id.startsWith("auto-");
      l.dataset.state = auto
        ? (g as Guide & { hit?: boolean }).hit
          ? "hit"
          : "near"
        : "user";
      l.style.cssText =
        "position:absolute;pointer-events:" +
        (auto ? "none" : "auto") +
        ";touch-action:none;background:" +
        (auto
          ? l.dataset.state === "hit"
            ? "var(--wb-line,#08633e)"
            : "var(--wb-muted,#59595e)"
          : "var(--wb-guide,#704e00)") +
        ";opacity:" +
        (l.dataset.state === "near" ? ".5" : "1") +
        ";";
      if (g.axis === "x") {
        l.style.left = f.x + (g.position - frameScroll(win, 'scrollX')) * sx + "px";
        l.style.top = f.y + "px";
        l.style.width = "1px";
        l.style.height = f.height + "px";
        l.style.cursor = "ew-resize";
      } else {
        l.style.top = f.y + (g.position - frameScroll(win, 'scrollY')) * sy + "px";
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
            signal,
          },
        );
      if (fresh)
        l.addEventListener(
          "dblclick",
          (e) => {
            e.stopPropagation();
            saveGuides(guides().filter((v) => v.id !== g.id));
          },
          { signal },
        );
      if (fresh) guideLayer.append(l);
    }
  }
  function saveGuides(next: Guide[]): void {
    if (self.busy || self.immersive) return;
    if (next.length > 100 || JSON.stringify(next) === JSON.stringify(guides()))
      return;
    self.snapshot();
    self.doc.editor = {
      ...self.doc.editor,
      guides: { ...self.doc.editor?.guides, [self.device]: next },
    };
    self.backupDoc();
    self.renderUI();
    renderGuides();
  }
  function rulerGuidePoint(raw: unknown): {
    phase: string;
    axis: "x" | "y";
    x: number;
    y: number;
  } | null {
    if (!raw || typeof raw !== "object") return null;
    const value = raw as Record<string, unknown>;
    const phase = typeof value.phase === "string" ? value.phase : "";
    const axis = value.axis === "x" || value.axis === "y" ? value.axis : null;
    const x = Number(value.x),
      y = Number(value.y);
    if (!phase || !axis || !Number.isFinite(x) || !Number.isFinite(y))
      return null;
    return { phase, axis, x, y };
  }
  function rulerGuideCommand(raw: unknown): void {
    const cmd = rulerGuidePoint(raw);
    if (!cmd) return;
    if (cmd.phase === "start") {
      if (self.immersive || self.busy) return;
      cancel();
      const value =
        cmd.axis === "x"
          ? cmd.x + frameScroll(win, "scrollX")
          : cmd.y + frameScroll(win, "scrollY");
      rulerGuide = {
        id: "guide-" + crypto.randomUUID(),
        axis: cmd.axis,
        model: self.doc,
        device: self.device,
        value,
      };
      renderGuides([{ id: rulerGuide.id, axis: cmd.axis, position: value }]);
      return;
    }
    const drag = rulerGuide;
    if (!drag) return;
    if (
      cmd.phase === "cancel" ||
      self.doc !== drag.model ||
      self.device !== drag.device
    ) {
      rulerGuide = null;
      renderGuides();
      return;
    }
    if (cmd.phase === "move") {
      drag.value =
        drag.axis === "x"
          ? cmd.x + frameScroll(win, "scrollX")
          : cmd.y + frameScroll(win, "scrollY");
      renderGuides([{ id: drag.id, axis: drag.axis, position: drag.value }]);
      return;
    }
    if (cmd.phase === "end") {
      rulerGuide = null;
      const screen = drag.axis === "x" ? cmd.x : cmd.y;
      const limit =
        drag.axis === "x"
          ? frameNumber(win, "innerWidth", window.innerWidth)
          : frameNumber(win, "innerHeight", window.innerHeight);
      if (screen >= 0 && screen < limit) {
        const next = guides().filter((g) => g.id !== drag.id);
        next.push({ id: drag.id, axis: drag.axis, position: round(drag.value) });
        saveGuides(next);
      }
      renderGuides();
    }
  }
  function guideDrag(e: PointerEvent, axis: "x" | "y", original?: Guide): void {
    if (e.button !== 0 || self.immersive || self.busy) return;
    cancel();
    e.preventDefault();
    e.stopImmediatePropagation();
    if (
      original &&
      lastGuideTap?.id === original.id &&
      performance.now() - lastGuideTap.time < 500
    ) {
      lastGuideTap = null;
      saveGuides(guides().filter((g) => g.id !== original.id));
      return;
    }
    const initial = eventPoint(e);
    const initialPoint = axis === "x" ? initial.x : initial.y;
    const capture = e.currentTarget as HTMLElement;
    capture.setPointerCapture(e.pointerId);
    const pointerId = e.pointerId;
    const model = self.doc,
      device = self.device;
    let value = original?.position || 0;
    const id = original?.id || "guide-" + crypto.randomUUID();
    const dragAbort = new AbortController();
    cancelGuide = () => {
      dragAbort.abort();
      if (capture.hasPointerCapture(pointerId))
        capture.releasePointerCapture(pointerId);
      renderGuides();
    };
    const end = (ev: PointerEvent, cancelled = false) => {
      if (ev.pointerId !== pointerId) return;
      cancelGuide = null;
      dragAbort.abort();
      if (capture.hasPointerCapture(pointerId))
        capture.releasePointerCapture(pointerId);
      if (!cancelled && self.doc === model && self.device === device) {
        const point = eventPoint(ev);
        const screen = axis === "x" ? point.x : point.y;
        const next = guides().filter((g) => g.id !== id);
        if (
          screen >= 0 &&
          screen < (axis === "x" ? frameNumber(win, 'innerWidth', window.innerWidth) : frameNumber(win, 'innerHeight', window.innerHeight))
        )
          next.push({ id, axis, position: round(value) });
        saveGuides(next);
        lastGuideTap =
          original && Math.abs(screen - initialPoint) < 3
            ? { id, time: performance.now() }
            : null;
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
        value = axis === "x" ? point.x + frameScroll(win, 'scrollX') : point.y + frameScroll(win, 'scrollY');
        renderGuides([{ id, axis, position: value }]);
      },
      { signal: dragAbort.signal },
    );
    outer.addEventListener("pointerup", end, {
      once: true,
      signal: dragAbort.signal,
    });
    outer.addEventListener("pointercancel", (ev) => end(ev, true), {
      once: true,
      signal: dragAbort.signal,
    });
    outer.addEventListener(
      "keydown",
      (ev) => {
        if (ev.key === "Escape") cancel();
      },
      { signal: dragAbort.signal },
    );
  }
  let elementMap = new Map<string, HTMLElement>();
  let elementList: HTMLElement[] = [];
  let elementDirty = true;
  function rebuildElements(): void {
    elementMap = new Map();
    elementList = Array.from(doc.querySelectorAll<HTMLElement>("[data-sky-id]"));
    for (const el of elementList) {
      const id = el.dataset.skyId || "";
      if (id && !elementMap.has(id)) elementMap.set(id, el);
    }
    elementDirty = false;
  }
  function cachedElements(): HTMLElement[] {
    if (elementDirty) rebuildElements();
    return elementList;
  }
  function findElement(id: string): HTMLElement | null {
    if (!id) return null;
    const clicked = selectedInstance?.(id);
    if (clicked) return clicked;
    if (elementDirty) rebuildElements();
    const cached = elementMap.get(id);
    if (cached && cached.isConnected) return cached;
    rebuildElements();
    return elementMap.get(id) || null;
  }
  function toolbarViewport(): Rect | null {
    const viewport = box(frame);
    const inspector = outer.querySelector<HTMLElement>("#wb-inspector");
    if (!inspector || !inspector.getClientRects().length) return viewport;
    const style = window.getComputedStyle(inspector);
    if (style.visibility !== "visible" || Number(style.opacity) === 0)
      return viewport;
    const f = frame.getBoundingClientRect(),
      p = inspector.getBoundingClientRect();
    const left = Math.max(f.left, p.left),
      top = Math.max(f.top, p.top),
      right = Math.min(f.right, p.right),
      bottom = Math.min(f.bottom, p.bottom);
    if (right <= left || bottom <= top) return viewport;
    const previous = bar.style.display;
    bar.style.display = "flex";
    bar.style.maxWidth = Math.max(100, frame.clientWidth) + "px";
    const width = bar.offsetWidth,
      height = bar.offsetHeight;
    bar.style.display = previous;
    // 只考虑面板之外可容纳完整工具条的矩形，不挤窄 iframe 内容。
    return (
      [
        { x: f.left, y: f.top, width: left - f.left, height: f.height },
        { x: right, y: f.top, width: f.right - right, height: f.height },
        { x: f.left, y: f.top, width: f.width, height: top - f.top },
        { x: f.left, y: bottom, width: f.width, height: f.bottom - bottom },
      ].find((space) => space.width >= width && space.height >= height) || null
    );
  }
  function hintOrderMismatch(id: string): void {
    if (!self.findNode(id)) return;
    const parent = self.findParent(id);
    const siblings = parent ? parent.children || [] : self.doc.root;
    if (siblings.length < 2) return;
    const boxOf = (nodeId: string) => {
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
    const visuals = siblings
      .map((sibling) => ({ id: sibling.id, rect: boxOf(sibling.id) }))
      .filter((item): item is { id: string; rect: DOMRect } => !!item.rect)
      .sort((a, b) => a.rect.top - b.rect.top || a.rect.left - b.rect.left)
      .map((item) => item.id);
    const ast = siblings.map((sibling) => sibling.id);
    if (visuals.join("/") === ast.join("/")) return;
    self.notice = wbText('wbGeo062', '视觉顺序与结构顺序不一致，可右键「按视觉整理顺序」');
    self.renderUI();
  }
  function refresh(): void {
    // 预览导航完成到新控制器接管之间，旧文档已失去窗口，不能再测量。
    if (signal.aborted || !doc.defaultView || frame.contentDocument !== doc) return;
    doc.documentElement.classList.toggle("wb-geometry-sort", !mode);
    const available = toolbarViewport(),
      occluded = !available;
    if (occluded) cancel();
    renderRulers();
    batchToolbar.update();
    if (active) {
      if (
        self.doc !== active.model ||
        self.device !== active.device ||
        !active.element.isConnected
      ) {
        cancel();
      } else return;
    }
    const n = self.findNode(self.selectedId),
      el = n && findElement(n.id);
    const shown =
      !!n &&
      !!el &&
      !self.immersive &&
      editable(self, n) &&
      !el.closest("[data-sky-slot]");
    overlay.style.display = shown && !occluded ? "block" : "none";
    const toolsVisible = shown && !occluded && !self.busy && (self.selectedIds?.length || 0) < 2;
    editButton.hidden = !n || !["core.articleList","core.productList","core.text","core.heading"].includes(n.type) && !el?.querySelector("[data-wb-field]");
    bar.style.display = toolsVisible ? "flex" : "none";
    if (!toolsVisible) spacing.close();
    moveBadge.style.display = shown && !occluded ? "grid" : "none";
    syncRulers();
    guideLayer.hidden = !!self.immersive;
    if (!shown) {
      safeKey = "";
      safeLocked = false;
      frame.parentElement!.style.marginTop = "";
      renderRulers();
      renderGuides();
      return;
    }
    overlay.dataset.node = n!.id;
    if (occluded) {
      safeKey = "";
      safeLocked = false;
      frame.parentElement!.style.marginTop = "";
      renderGuides();
      return;
    }
    const r = box(el!);
    overlay.style.left = r.x + "px";
    overlay.style.top = r.y + "px";
    overlay.style.width = r.width + "px";
    overlay.style.height = r.height + "px";
    handleLayer.update(r);
    bar.style.maxWidth = Math.max(100, frame.clientWidth) + "px";
    const f = box(frame),
      sx = f.width / frameNumber(win, 'innerWidth', window.innerWidth) || 1,
      sy = f.height / frameNumber(win, 'innerHeight', window.innerHeight) || 1;
    const target = {
      x: f.x + r.x * sx,
      y: f.y + r.y * sy,
      width: r.width * sx,
      height: r.height * sy,
    };
    const key =
      n!.id +
      ":" +
      self.device +
      ":" +
      f.width +
      ":" +
      f.height +
      ":" +
      window.innerWidth +
      ":" +
      window.innerHeight +
      ":" +
      JSON.stringify([available!.x - f.x, available!.y - f.y, available!.width, available!.height]);
    if (safeKey !== key) {
      safeKey = key;
      safeLocked = false;
    }
    const clipped =
      available!.x !== f.x ||
      available!.y !== f.y ||
      available!.width !== f.width ||
      available!.height !== f.height;
    const placement = chromePlacement(
      target,
      { width: bar.offsetWidth, height: bar.offsetHeight },
      available!,
      {
        x: available!.x,
        y: clipped ? available!.y : f.y - 18 - bar.offsetHeight - 6,
        width: available!.width,
        height: bar.offsetHeight,
      },
      safeLocked,
    );
    if (placement.placement === "safe") safeLocked = true;
    // 占满整个视口时收起快捷条，保留单独的移动把手和右键菜单。
    frame.parentElement!.style.marginTop = "";
    bar.dataset.node = n!.id;
    bar.title = wbFormat(wbText('wbGeo063', '组件：{name} · {id}'), { name: n!.name || n!.type, id: n!.id });
    bar.dataset.placement = placement.placement;
    bar.style.top = placement.y + "px";
    bar.style.left = placement.x + "px";
    if (placement.placement === "safe" && inFrame) bar.style.display = "none";
    spacing.refresh();
    // 选中框上的小移动标志：按住直接拖动；默认在元素上方居中，
    // 上方放不下时由 chromePlacement 自动换到左右或下方。
    const badgeSize = 26;
    const badge = chromePlacement(
      {
        x: target.x + target.width / 2 - badgeSize / 2,
        y: target.y,
        width: badgeSize,
        height: badgeSize,
      },
      { width: badgeSize, height: badgeSize },
      available!,
      {
        x: available!.x,
        y: available!.y,
        width: available!.width,
        height: badgeSize,
      },
      safeLocked,
    );
    const docked = bar.style.display !== "none";
    moveBadge.style.left = (docked ? placement.x + 2 : badge.x) + "px";
    moveBadge.style.top = (docked ? placement.y + (bar.offsetHeight-badgeSize)/2 : badge.y) + "px";
    renderGuides();
  }
  function restoreStyle(element: HTMLElement, style: string | null): void {
    // 先在关闭过渡的状态下恢复几何值并使布局生效，避免撤销拖动触发作者的 transform 过渡。
    element.style.cssText = style || "";
    element.style.setProperty("transition", "none", "important");
    element.getBoundingClientRect();
    if (style === null) element.removeAttribute("style");
    else element.style.cssText = style;
  }
  function cancel(keep = false): void {
    stopAutoScroll();
    if (moveRaf) cancelAnimationFrame(moveRaf);
    moveRaf = 0;
    pendingMove = null;
    lastMoveEvent = null;
    lastPointer = null;
    if (marqueeCtl) marqueeCtl.cancel();
    rulerGuide = null;
    if (cancelGuide) {
      const stop = cancelGuide;
      cancelGuide = null;
      stop();
    }
    if (active) {
      const g = active;
      suppressClick = true;
      active = null;
      g.extension?.remove();
      if (g.capture.hasPointerCapture(g.id))
        g.capture.releasePointerCapture(g.id);
      if (keep) {
        if (!provisional.has(g.element)) provisional.set(g.element, g.style);
        if (g.gridResize && !provisional.has(g.parent))
          provisional.set(g.parent, g.parentStyle);
      } else {
        if (g.gridResize) restoreStyle(g.parent, g.parentStyle);
        restoreStyle(g.element, g.style);
        if (
          (frameScroll(win, "scrollX") !== g.startScroll.x ||
            frameScroll(win, "scrollY") !== g.startScroll.y) &&
          typeof win.scrollTo === "function"
        ) {
          try {
            win.scrollTo({
              left: g.startScroll.x,
              top: g.startScroll.y,
              behavior: "instant" as ScrollBehavior,
            });
          } catch {
            /* 忽略 */
          }
        }
      }
      g.target.removeAttribute("data-wb-geometry-drop");
      if (!keep) {
        safeKey = "";
        requestAnimationFrame(() => {
          if (signal.aborted || active) return;
          refresh();
          doc.dispatchEvent(new CustomEvent("wb-geometry-restored"));
        });
      }
      const remoteGesture = (self as unknown as { __wbRemoteGesture?: (phase: "begin" | "cancel", keep?: boolean) => void }).__wbRemoteGesture;
      if (typeof remoteGesture === "function") remoteGesture("cancel", keep);
      else if (!keep && g.pending && self.doc === g.model) self.refreshCanvas();
    }
    readout.style.display = "none";
    renderGuides();
  }
  function begin(e: PointerEvent, handle: Handle): void {
    if (
      e.button !== 0 ||
      !mode ||
      self.immersive ||
      self.busy ||
      frame.dataset.canvasLoading ||
      !toolbarViewport()
    )
      return;
    const node = self.findNode(self.selectedId),
      el = node && findElement(node.id);
    if (!node || !el || !editable(self, node) || el.closest("[data-sky-slot]"))
      return;
    invalidateGeometry(self);
    cancel();
    const pending = !!self._canvasTimer || !!self._geometryPendingPatch;
    self._geometryPendingPatch = undefined;
    self._patchSeq++;
    if (self._canvasTimer) {
      clearTimeout(self._canvasTimer);
      self._canvasTimer = undefined;
    }
    const remoteGesture = (self as unknown as { __wbRemoteGesture?: (phase: "begin" | "cancel", keep?: boolean) => void }).__wbRemoteGesture;
    if (typeof remoteGesture === "function") remoteGesture("begin");
    e.preventDefault();
    e.stopImmediatePropagation();
    // 阻止了 pointerdown 默认行为后，浏览器不会把键盘焦点切进沙箱 iframe；
    // 显式聚焦画布窗口，确保手势中按 Escape 能同步命中画布内的 keydown 取消手势。
    try {
      if (typeof win.focus === "function") win.focus();
    } catch {
      /* 忽略 */
    }
    const capture =
      e.currentTarget === doc ? el : (e.currentTarget as HTMLElement);
    capture.setPointerCapture(e.pointerId);
    const parentId = self.findParent(node.id)?.id || "";
    const cs = frameStyle(win, el);
    const position = cs.position === "fixed" ? "fixed" : "absolute";
    let parent: HTMLElement | null = parentId
      ? findElement(parentId)
      : doc.documentElement;
    if (position === "fixed") {
      parent = doc.documentElement;
      for (
        let ancestor = el.parentElement;
        ancestor && ancestor !== doc.documentElement;
        ancestor = ancestor.parentElement
      ) {
        const style = frameStyle(win, ancestor);
        if (
          style.transform !== "none" ||
          style.perspective !== "none" ||
          style.filter !== "none" ||
          /paint|layout|strict|content/.test(style.contain) ||
          /transform|perspective|filter/.test(style.willChange)
        ) {
          parent = ancestor;
          break;
        }
      }
    } else if (!parentId) {
      parent = (el.offsetParent as HTMLElement) || doc.documentElement;
      if (
        parent === doc.body &&
        frameStyle(win, parent).position === "static"
      )
        parent = doc.documentElement;
    }
    const viewport = parent === doc.documentElement;
    if (!parent) return;
    const b = box(el),
      p = viewport
        ? {
            x: b.x + (position === "fixed" ? 0 : frameScroll(win, 'scrollX')),
            y: b.y + (position === "fixed" ? 0 : frameScroll(win, 'scrollY')),
          }
        : localPoint(parent, { x: b.x, y: b.y });
    const ps = frameStyle(win, parent);
    const sx = viewport ? 1 : box(parent).width / parent.offsetWidth || 1,
      sy = viewport ? 1 : box(parent).height / parent.offsetHeight || 1;
    const start = {
      x: p.x - numeric(cs.marginLeft, 0),
      y: p.y - numeric(cs.marginTop, 0),
      width: b.width / sx,
      height: b.height / sy,
    };
    const targets: Guide[] = buildSnapTargets({
      parent,
      element: el,
      others: cachedElements(),
      scaleX: sx,
      scaleY: sy,
      box,
      localPoint,
      guides: guides(),
      scrollX: frameScroll(win, "scrollX"),
      scrollY: frameScroll(win, "scrollY"),
    });
    // 常态完全使用访客文档的滚动范围。只有触底继续拖动时才扩展，不写入页面样式。
    const canvasHeight = doc.documentElement.scrollHeight;
    const origin = viewport
      ? {
          x: position === "fixed" ? -frameScroll(win, 'scrollX') : 0,
          y: position === "fixed" ? -frameScroll(win, 'scrollY') : 0,
        }
      : localPoint(parent, { x: -frameScroll(win, 'scrollX'), y: -frameScroll(win, 'scrollY') });
    const bounds = {
      x: origin.x - numeric(cs.marginLeft, 0),
      y: origin.y - numeric(cs.marginTop, 0),
      width: doc.documentElement.clientWidth / sx,
      height: canvasHeight / sy,
    };
    targets.push(
      { id: "canvas-left", axis: "x", position: bounds.x },
      { id: "canvas-right", axis: "x", position: bounds.x + bounds.width },
      { id: "canvas-top", axis: "y", position: bounds.y },
      { id: "canvas-bottom", axis: "y", position: bounds.y + bounds.height },
    );
    const canvasW = doc.documentElement.clientWidth;
    const gridResize = detectGridResize(
      parent,
      el,
      handle,
      cs,
      ps,
      win,
      parentId ? self.findNode(parentId) : null,
      canvasW,
    );
    const parentValues: Record<string, string> = {};
    if (!gridResize && position !== "fixed" && parentId && ps.position === "static")
      parentValues.position = "relative";
    if (
      !gridResize &&
      position !== "fixed" &&
      parentId &&
      cs.position !== "absolute" &&
      cs.position !== "fixed" &&
      !definiteHeight(parent, win)
    )
      parentValues.minHeight =
        round(parent.getBoundingClientRect().height / sy) + "px";
    const originalStyle = el.style.cssText,
      baseTransform = cs.transform === "none" ? "" : cs.transform;
    if (baseTransform) el.style.transform = baseTransform;
    el.style.transition = "none";
    el.style.animation = "none";
    active = {
      gridResize,
      parentValues,
      bounds,
      overflow: contentOverflow(
        el,
        canvasW,
        canvasHeight,
      ),
      canvasWidth: canvasW,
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
      startScroll: {
        x: frameScroll(win, "scrollX"),
        y: frameScroll(win, "scrollY"),
      },
      style: originalStyle,
      parentStyle: parent.style.cssText,
      limits: {
        minWidth: Math.max(8, cssPixels(cs.minWidth, parent.clientWidth, 8)),
        minHeight: Math.max(8, cssPixels(cs.minHeight, parent.clientHeight, 8)),
        maxWidth: cssPixels(cs.maxWidth, parent.clientWidth, 100000),
        maxHeight: cssPixels(cs.maxHeight, parent.clientHeight, 100000),
      },
      target: parent,
      changed: false,
      id: e.pointerId,
      guides: targets,
      basisWidth: viewport
        ? (position === "fixed"
            ? frameNumber(win, 'innerWidth', window.innerWidth)
            : ((el.offsetParent as HTMLElement | null)?.clientWidth ||
               doc.documentElement.clientWidth ||
               frameNumber(win, 'innerWidth', window.innerWidth)))
        : parent.clientWidth,
      basisHeight: viewport
        ? (position === "fixed"
            ? frameNumber(win, 'innerHeight', window.innerHeight)
            : doc.documentElement.clientHeight || frameNumber(win, 'innerHeight', window.innerHeight))
        : parent.clientHeight,
      definite: viewport || definiteHeight(parent, win!),
    };
  }
  function queueUpdate(e: PointerEvent): void {
    if (!active || e.pointerId !== active.id) return;
    pendingMove = e;
    lastMoveEvent = e;
    if (!moveRaf) {
      moveRaf = requestAnimationFrame(() => {
        moveRaf = 0;
        const ev = pendingMove;
        pendingMove = null;
        if (ev) update(ev);
      });
    }
  }
  function stopAutoScroll(): void {
    if (autoScrollRaf) cancelAnimationFrame(autoScrollRaf);
    autoScrollRaf = 0;
  }
  // 仅当拖动到文档最下方、没有可用的自然滚动空间时，临时提供下一段落点。
  // 绝对定位的占位点不改变父容器高度和百分比布局，松手或中断时由 cancel 统一移除。
  function extendDragArea(g: Gesture, bottom: number): void {
    if (!g.extension) {
      const marker = doc.createElement("div");
      marker.dataset.wbLayoutTool = "extension";
      marker.setAttribute("aria-hidden", "true");
      marker.style.cssText = "position:absolute;top:0;left:0;width:1px;height:1px;visibility:hidden;pointer-events:none;";
      doc.body.append(marker);
      g.extension = marker;
    }
    const marker = g.extension;
    const offset = marker.getBoundingClientRect().bottom + frameScroll(win, "scrollY");
    marker.style.top = (marker.offsetTop + Math.ceil(bottom - offset)) + "px";
  }
  function ensureAutoScroll(): void {
    if (autoScrollRaf) return;
    const tick = (): void => {
      const g = active;
      if (!g || !lastPointer || g.position === "fixed") {
        autoScrollRaf = 0;
        return;
      }
      const height = frameNumber(win, "innerHeight", window.innerHeight);
      const edge = 44;
      let dy = 0;
      if (lastPointer.y < edge) dy = -Math.ceil((edge - lastPointer.y) / 3);
      else if (lastPointer.y > height - edge)
        dy = Math.ceil((lastPointer.y - (height - edge)) / 3);
      if (!dy) {
        autoScrollRaf = 0;
        return;
      }
      const before = frameScroll(win, "scrollY");
      const root = doc.documentElement;
      if (dy > 0 && g.changed && lastPointer.y > g.pointer.y &&
          (g.handle === "move" || g.handle.includes("s")) &&
          before + root.clientHeight + dy > root.scrollHeight) {
        extendDragArea(g, before + root.clientHeight + Math.max(dy, root.clientHeight / 2));
      }
      try {
        if (typeof win.scrollBy === "function") win.scrollBy(0, dy);
        else win.scrollTo(frameScroll(win, "scrollX"), before + dy);
      } catch {
        /* iframe 卸载瞬间忽略 */
      }
      const after = frameScroll(win, "scrollY");
      if (after !== before) {
        const ev = pendingMove || lastMoveEvent;
        pendingMove = null;
        if (ev) update(ev);
      }
      if (active && after !== before) autoScrollRaf = requestAnimationFrame(tick);
      else autoScrollRaf = 0;
    };
    autoScrollRaf = requestAnimationFrame(tick);
  }
  function update(e: PointerEvent): void {
    const g = active;
    if (!g || e.pointerId !== g.id) return;
    if (
      self.doc !== g.model ||
      self.device !== g.device ||
      !g.element.isConnected
    ) {
      cancel();
      return;
    }
    e.preventDefault();
    const pr = box(g.parent),
      sx = g.viewport ? 1 : pr.width / g.parent.offsetWidth || 1,
      sy = g.viewport ? 1 : pr.height / g.parent.offsetHeight || 1;
    const point = eventPoint(e);
    lastPointer = point;
    const currentScroll = {
      x: frameScroll(win, "scrollX"),
      y: frameScroll(win, "scrollY"),
    };
    const scrollDelta =
      g.position === "fixed"
        ? { x: 0, y: 0 }
        : {
            x: currentScroll.x - g.startScroll.x,
            y: currentScroll.y - g.startScroll.y,
          };
    // 首次出现原生滚动条时，可用宽度和百分比基准可能改变。以当前实际边界求解，
    // 高度只随视口向下滚动而扩展，避免把预览中的 transform 溢出反复算入拖动范围。
    const root = doc.documentElement;
    const availableHeight = Math.max(g.canvasHeight, root.clientHeight + currentScroll.y);
    if (root.clientWidth !== g.canvasWidth || availableHeight !== g.canvasHeight) {
      if (root.clientWidth !== g.canvasWidth && g.position !== "fixed") {
        g.basisWidth = g.viewport ? root.clientWidth : g.parent.clientWidth;
        if (g.handle === "move") {
          g.start.width = g.current.width = g.element.getBoundingClientRect().width / sx;
          g.screenStart.width = g.start.width * sx;
        }
      }
      g.canvasWidth = root.clientWidth;
      g.canvasHeight = availableHeight;
      g.bounds.width = g.canvasWidth / sx;
      g.bounds.height = availableHeight / sy;
      for (const line of g.guides) {
        if (line.id === "canvas-right") line.position = g.bounds.x + g.bounds.width;
        if (line.id === "canvas-bottom") line.position = g.bounds.y + g.bounds.height;
      }
    }
    const delta = {
      x: (point.x + scrollDelta.x - g.pointer.x) / sx,
      y: (point.y + scrollDelta.y - g.pointer.y) / sy,
    };
    ensureAutoScroll();
    if (Math.abs(delta.x) + Math.abs(delta.y) > 2) g.changed = true;
    if (Math.abs(delta.x) + Math.abs(delta.y) < 0.001) return;
    const author = effective(
      (g.node.props?.advanced as Record<string, unknown>)?.aspectRatio,
      g.device,
    )
      .split("/")
      .map(Number);
    const ratioValue =
      author.length === 2 && author[0] > 0 && author[1] > 0
        ? author[0] / author[1]
        : ratio || e.shiftKey
          ? g.start.width / g.start.height
          : 0;
    const gridActive =
      !e.altKey &&
      rulerHost.rulerVisible !== false &&
      !self.immersive &&
      ratioValue === 0 &&
      Math.hypot(delta.x, delta.y) >= 4;
    const userGuides = g.guides.filter((line) =>
      String(line.id || "").startsWith("guide-"),
    );
    const solved = solveDragRect({
      start: g.start,
      delta,
      handle: g.handle,
      limits: g.limits,
      bounds: g.bounds,
      guides: g.guides,
      tolerance: 6 / Math.max(sx, sy),
      ratio: ratioValue,
      snapEnabled: !e.altKey && Math.hypot(delta.x, delta.y) >= 4,
      gridActive,
      gridStep,
      guideX: userGuides
        .filter((line) => line.axis === "x")
        .map((line) => line.position),
      guideY: userGuides
        .filter((line) => line.axis === "y")
        .map((line) => line.position),
      guideTolerance: 14 / Math.max(sx, sy),
      tickTolerance: 6 / Math.max(sx, sy),
    });
    const snapped = { lines: solved.lines };
    const current = solved.rect;
    g.gridSnapped = solved.gridSnapped;
    g.current = current;
    // 先完成本帧全部读取（命中测试、屏幕坐标），再集中写 DOM，避免写完即回读触发强制回流。
    const origin = g.screenStart;
    const leftSource =
      point.x < origin.x - 30 ||
      point.x > origin.x + origin.width + 30 ||
      point.y < origin.y - 30 ||
      point.y > origin.y + origin.height + 30;
    let nextTarget: HTMLElement = g.parent;
    if (g.position !== "fixed" && g.handle === "move" && leftSource) {
      for (const hit of doc!.elementsFromPoint(point.x, point.y)) {
        const candidate = hit.closest<HTMLElement>("[data-sky-id]");
        if (
          !candidate ||
          candidate === g.element ||
          g.element.contains(candidate) ||
          candidate.closest("[data-sky-slot]")
        )
          continue;
        const n = self.findNode(candidate.dataset.skyId || "");
        if (n && editable(self, n) && self.isInsideTarget(n)) {
          nextTarget = candidate;
          break;
        }
      }
    }
    const scaleX = g.start.width ? g.screenStart.width / g.start.width : 1;
    const scaleY = g.start.height ? g.screenStart.height / g.start.height : 1;
    let b = {
      x: g.screenStart.x + (current.x - g.start.x) * scaleX - scrollDelta.x,
      y: g.screenStart.y + (current.y - g.start.y) * scaleY - scrollDelta.y,
      width: g.handle === "move" ? g.screenStart.width : current.width * scaleX,
      height: g.handle === "move" ? g.screenStart.height : current.height * scaleY,
    };
    g.target.removeAttribute("data-wb-geometry-drop");
    g.target = nextTarget;
    if (g.target !== g.parent)
      g.target.setAttribute("data-wb-geometry-drop", "true");
    if (g.gridResize) {
      const gr = g.gridResize;
      const pairSum = gr.tracks[gr.col] + gr.tracks[gr.neighbor];
      const grow = g.handle.includes("e") ? delta.x : -delta.x;
      const nextCol = Math.max(
        gr.minTrack,
        Math.min(pairSum - gr.minTrack, gr.tracks[gr.col] + grow),
      );
      const nextNeighbor = pairSum - nextCol;
      gr.currentTracks = gr.tracks.slice();
      gr.currentTracks[gr.col] = nextCol;
      gr.currentTracks[gr.neighbor] = nextNeighbor;
      const avg = gr.total / gr.tracks.length;
      g.parent.style.gridTemplateColumns = gr.currentTracks
        .map((px) => "minmax(0, " + round(px / avg) + "fr)")
        .join(" ");
      g.element.style.width = "auto";
      if (g.handle.includes("n") || g.handle.includes("s")) {
        g.element.style.boxSizing = "border-box";
        g.element.style.height = current.height + "px";
      }
      b = box(g.element);
      handleLayer.update(b);
      current.x = b.x;
      current.y = b.y;
      current.width = b.width / scaleX;
      current.height = b.height / scaleY;
    } else {
      g.element.style.transform =
        "translate(" +
        (current.x - g.start.x) +
        "px," +
        (current.y - g.start.y) +
        "px) " +
        g.baseTransform;
      if (g.handle !== "move") {
        g.element.style.boxSizing = "border-box";
        g.element.style.width = current.width + "px";
        g.element.style.height = current.height + "px";
      }
    }
    const percent = (v: number, basis: number) =>
      basis > 0 ? " / " + round((v / basis) * 100) + "%" : "";
    readout.style.display = "block";
    readout.style.left = "18px";
    readout.style.right = "18px";
    readout.style.top =
      Math.max(20, Math.min(b.y + b.height + 8, frameNumber(win, 'innerHeight', window.innerHeight) - 80)) + "px";
    readout.textContent =
      g.device +
      "  X " +
      round(current.x) +
      "px" +
      percent(current.x, g.basisWidth) +
      "  Y " +
      round(current.y) +
      "px" +
      (g.definite ? percent(current.y, g.basisHeight) : "") +
      "\nW " +
      round(current.width) +
      "px" +
      percent(current.width, g.basisWidth) +
      "  H " +
      round(current.height) +
      "px" +
      (g.definite ? percent(current.height, g.basisHeight) : "") +
      "\nΔX " +
      round(current.x - g.start.x) +
      "px  ΔY " +
      round(current.y - g.start.y) +
      "px  ΔW " +
      round(current.width - g.start.width) +
      "px  ΔH " +
      round(current.height - g.start.height) +
      "px";
    overlay.style.left = b.x + "px";
    overlay.style.top = b.y + "px";
    overlay.style.width = b.width + "px";
    overlay.style.height = b.height + "px";
    const near = g.guides
      .filter((t) => {
        const edges =
          t.axis === "x"
            ? [
                current.x,
                current.x + current.width / 2,
                current.x + current.width,
              ]
            : [
                current.y,
                current.y + current.height / 2,
                current.y + current.height,
              ];
        return edges.some(
          (v) => Math.abs(v - t.position) * Math.max(sx, sy) <= 18,
        );
      })
      .map((t, i) => ({
        ...t,
        id: "auto-" + i,
        hit: snapped.lines.some(
          (l) => l.axis === t.axis && Math.abs(l.position - t.position) < 0.01,
        ),
      }));
    renderGuides(
      near.map((l) => {
        const pos =
          l.axis === "x"
            ? pr.x +
              (l.position - g.parent.scrollLeft + g.parent.clientLeft) * sx +
              frameScroll(win, 'scrollX')
            : pr.y +
              (l.position - g.parent.scrollTop + g.parent.clientTop) * sy +
              frameScroll(win, 'scrollY');
        return { ...l, position: pos };
      }),
    );
  }
  async function finish(e: PointerEvent): Promise<void> {
    if (active && e.pointerId === active.id && pendingMove) {
      const pending = pendingMove;
      pendingMove = null;
      if (moveRaf) {
        cancelAnimationFrame(moveRaf);
        moveRaf = 0;
      }
      update(pending);
    }
    const g = active;
    if (!g || g.id !== e.pointerId) return;
    stopAutoScroll();
    pendingMove = null;
    lastMoveEvent = null;
    lastPointer = null;
    const fresh =
      self.doc === g.model &&
      self.device === g.device &&
      g.element.isConnected &&
      self.findNode(g.node.id) === g.node &&
      self.findParent(g.node.id)?.id === (g.parentId || undefined);
    const target = g.target;
    const finalBox = box(g.element);
    let r = g.current;
    let parentId = g.parentId;
    if (target !== g.parent) {
      parentId = target.dataset.skyId || "";
      const q = localPoint(target, { x: finalBox.x, y: finalBox.y });
      const ts = frameStyle(win, g.element);
      const scaleX = box(target).width / target.offsetWidth || 1,
        scaleY = box(target).height / target.offsetHeight || 1;
      const targetInnerW = target.clientWidth;
      const nextWidth = finalBox.width / scaleX;
      const maxX = Math.max(0, targetInnerW - nextWidth);
      r = {
        ...r,
        x: Math.max(0, Math.min(maxX, q.x - numeric(ts.marginLeft, 0))),
        y: Math.max(0, q.y - numeric(ts.marginTop, 0)),
        width: nextWidth,
        height: finalBox.height / scaleY,
      };
    }
    cancel(fresh && g.changed);
    if (!fresh || !g.changed) {
      suppressClick = false;
      if (fresh && g.handle === "move" && !self.immersive) {
        if ((self as { view?: string }).view !== "edit" && typeof self.showEdit === "function") {
          self.showEdit();
        }
      }
      refresh();
      return;
    }
    const adv = (g.node.props?.advanced || {}) as Record<string, unknown>;
    const targetChanged = target !== g.parent;
    const values = geometryCommitValues({
      handle: g.handle,
      originalPosition: g.originalPosition,
      position: g.position,
      device: g.device,
      rect: r,
      advanced: adv,
      widthUnit,
      gridSnapped: g.gridSnapped,
      targetChanged,
      basisWidth: g.basisWidth,
      basisHeight: g.basisHeight,
      targetWidth: targetChanged ? target.clientWidth : g.basisWidth,
      targetHeight: targetChanged ? target.clientHeight : g.basisHeight,
      definite: g.definite,
      targetDefinite: targetChanged ? definiteHeight(target, win!) : g.definite,
      marginX: g.marginX,
      marginY: g.marginY,
    });
    const containers: Array<{ id: string; values: Record<string, string> }> =
      [];
    if (g.parentId && Object.keys(g.parentValues).length)
      containers.push({ id: g.parentId, values: g.parentValues });
    if (
      parentId &&
      target !== g.parent &&
      frameStyle(win, target).position === "static"
    )
      containers.push({ id: parentId, values: { position: "relative" } });
    const commit: GeometryCommit = {
      id: g.node.id,
      parentId,
      device: g.device,
      values,
      containers,
    };
    if (g.gridResize) {
      const gr = g.gridResize;
      const avg = gr.total / gr.tracks.length;
      const tracksCSS = gr.currentTracks
        .map((px) => "minmax(0, " + round(px / avg) + "fr)")
        .join(" ");
      delete values.width;
      const curWidth = effective(adv.width, g.device);
      if (curWidth && curWidth !== "auto" && curWidth !== "100%") {
        const ownDeviceW =
          adv.width && typeof adv.width === "object"
            ? (adv.width as Record<string, string>)[g.device]
            : undefined;
        values.width = g.device === "desktop" || ownDeviceW ? "" : "auto";
      }
      if (!g.handle.includes("n") && !g.handle.includes("s")) {
        delete values.height;
      }
      commit.gridTracks = {
        id: g.parentId,
        device: gr.device,
        value: tracksCSS,
      };
    }
    const overflow = contentOverflow(g.element, g.canvasWidth, g.canvasHeight);
    // 向下移动允许画布扩展；左右与顶部越界仍拒绝，避免把内容拖出可视区域。
    const rejected =
      g.handle === "move" &&
      overflow.some((v, i) => i !== 3 && v > g.overflow[i] + 1);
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
      rejected,
    });
    if (rejected) {
      frame.dataset.geometryRejected = JSON.stringify({
        overflow,
        before: g.overflow,
        height: g.canvasHeight,
        width: g.canvasWidth,
      });
      restoreStyle(g.element, g.style);
      provisional.delete(g.element);
      if (g.gridResize) {
        restoreStyle(g.parent, g.parentStyle);
        provisional.delete(g.parent);
      }
      self.feedback?.reject('overflow');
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
  const batchToolbar = mountBatchToolbar(outer, self, frame, signal);
  marqueeCtl = createMarquee(doc, outer, {
    point: eventPoint,
    box,
    elements: cachedElements,
    editable: (node) => editable(self, node),
    findNode: (id) => self.findNode(id),
    selectMany: (ids, primary) => {
      if (typeof self.selectMany === "function") self.selectMany(ids, primary);
    },
    suppressClick: () => {
      suppressClick = true;
    },
  });
  const beginMarquee = (e: PointerEvent): void => {
    if (active || !mode || self.immersive || self.busy) return;
    marqueeCtl?.begin(e);
  };
  const suppressSyntheticClick = (e: MouseEvent) => {
    if (!suppressClick) return;
    suppressClick = false;
    e.preventDefault();
    e.stopImmediatePropagation();
  };
  for (const host of [win, window]) {
    host.addEventListener("click", suppressSyntheticClick, {
      capture: true,
      signal,
    });
    host.addEventListener(
      "pointerdown",
      () => {
        suppressClick = false;
      },
      { capture: true, signal },
    );
  }
  doc.addEventListener(
    "wb-fit-content",
    (e) => {
      void fitGeometry(self, (e as CustomEvent<{ id: string }>).detail.id);
    },
    { signal },
  );
  doc.addEventListener(
    "pointerdown",
    (e) => {
      const target = e.target as Element;
      if (
        !target?.closest ||
        ("isContentEditable" in target && target.isContentEditable === true) ||
        target.closest(
          'button,a,input,select,textarea,label,summary,[role="switch"],[role="tab"],[role="radio"],[role="checkbox"],[role="slider"],[role="button"],[data-prev],[data-next],[data-goto],[data-slide-to],.gallery-prev,.gallery-next,.gallery-dot,.sky-slider-dot,.sky-ifc-dot,[data-wb-field],[data-wb-geometry],[data-wb-layout-tool],[data-wb-ruler],[data-wb-guides]',
        )
      )
        return;
      const el = target.closest<HTMLElement>("[data-sky-id]");
      if (el?.dataset.skyId === self.selectedId && e.detail < 2 && !e.shiftKey && !e.ctrlKey && !e.metaKey) {
        begin(e, "move");
        return;
      }
      if (!el) beginMarquee(e);
    },
    { capture: true, signal },
  );
  outer.addEventListener("pointermove", queueUpdate, { capture: true, signal });
  outer.addEventListener("pointerup", finish, { capture: true, signal });
  outer.addEventListener("pointercancel", () => cancel(), {
    capture: true,
    signal,
  });
  window.addEventListener(
    "scroll",
    () => {
      // 自动滚屏也会触发 scroll；用户滚轮由 wheel 取消，这里只刷新叠层。
      refresh();
    },
    { capture: true, signal },
  );
  window.addEventListener(
    "resize",
    () => {
      cancel();
      refresh();
    },
    { signal },
  );
  doc.addEventListener("pointermove", queueUpdate, { capture: true, signal });
  doc.addEventListener("pointerup", finish, { capture: true, signal });
  doc.addEventListener("pointercancel", () => cancel(), {
    capture: true,
    signal,
  });
  for (const host of [win, window]) {
    host.addEventListener("wheel", () => { if (active) cancel(); }, {
      capture: true,
      passive: true,
      signal,
    });
  }
  window.addEventListener(
    "keydown",
    (e) => {
      if (e.key === "Escape" && (active || marqueeCtl?.active())) {
        e.preventDefault();
        e.stopImmediatePropagation();
        cancel();
        refresh();
      }
    },
    { capture: true, signal },
  );
  doc.addEventListener(
    "keydown",
    (e) => {
      const target = e.target as Element | null;
      const inEditable = !!(
        target?.closest &&
        target.closest(
          "input,textarea,select,[contenteditable='true'],[contenteditable='plaintext-only'],trix-editor",
        )
      );
      const mod = e.ctrlKey || e.metaKey;
      const key = (e.key || "").toLowerCase();
      if (mod && key === "s" && typeof self.onKeydown === "function") {
        e.preventDefault();
        self.onKeydown(e as unknown as KeyboardEvent);
        return;
      }
      if (inEditable) return;
      if (e.key === "Escape" && (active || marqueeCtl?.active())) {
        cancel();
        refresh();
        return;
      }
      if (typeof self.onKeydown !== "function") return;
      if (mod && (key === "z" || key === "y" || key === "d" || key === "p")) {
        if ((key === "z" || key === "y") && (active || marqueeCtl?.active())) {
          cancel();
          refresh();
        }
        e.preventDefault();
        self.onKeydown(e as unknown as KeyboardEvent);
        return;
      }
      if (mod && (key === "c" || key === "x" || key === "v")) {
        if (!win.getSelection()?.toString()) {
          self.onKeydown(e as unknown as KeyboardEvent);
        }
        return;
      }
      if (
        !mod &&
        (e.key === "ArrowUp" ||
          e.key === "ArrowDown" ||
          e.key === "Escape" ||
          e.key === "Delete" ||
          e.key === "Backspace")
      ) {
        if (e.key === "Delete" || e.key === "Backspace") e.preventDefault();
        self.onKeydown(e as unknown as KeyboardEvent);
      }
    },
    { capture: true, signal },
  );
  doc.addEventListener(
    "dragstart",
    (e) => {
      if (active) {
        e.preventDefault();
        e.stopImmediatePropagation();
      }
    },
    { capture: true, signal },
  );
  win.addEventListener(
    "message",
    (e) => {
      if (
        e.origin === location.origin &&
        e.source === window &&
        e.data?.type === "wb-patch"
      )
        cancel();
    },
    { capture: true, signal },
  );
  win.addEventListener(
    "scroll",
    () => {
      refresh();
    },
    { capture: true, signal },
  );
  win.addEventListener(
    "resize",
    () => {
      cancel();
      refresh();
    },
    { signal },
  );
  win.addEventListener(
    "blur",
    () => {
      cancel();
      refresh();
    },
    { signal },
  );
  const observer = new MutationObserver((records) => {
    if (
      !records.some((record) => {
        const target = record.target as Element;
        return (
          target.nodeType === 1 &&
          !helperHost.contains(target) &&
          !guideLayer.contains(target) &&
          !readout.contains(target)
        );
      })
    )
      return;
    elementDirty = true;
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
    attributeFilter: ["data-wb-selected", "data-sky-id"],
  });
  const shellObserver = new MutationObserver(() => refresh());
  for (const element of [
    outer.querySelector(".wb-main"),
    outer.querySelector("#wb-inspector"),
  ]) {
    if (element)
      shellObserver.observe(element, {
        attributes: true,
        attributeFilter: ["class", "hidden", "style"],
      });
  }
  const controller: Controller = {
    cancel,
    refresh,
    destroy() {
      cancel();
      abort.abort();
      observer.disconnect();
      shellObserver.disconnect();
      if (raf) cancelAnimationFrame(raf);
      if (moveRaf) cancelAnimationFrame(moveRaf);
      stopAutoScroll();
      batchToolbar.destroy();
      marqueeCtl?.destroy();
      overlay.remove();
      helperHost.remove();
      bar.remove();
      moveBadge.remove();
      guideLayer.remove();
      readout.remove();
      frame.parentElement!.style.marginTop = "";
    },
  };
  controllers.set(self, controller);
  ownedFrame.__wbGeometryController = controller;
  refresh();
}
