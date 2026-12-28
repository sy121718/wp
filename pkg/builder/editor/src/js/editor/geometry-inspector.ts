import {
  submitGeometry,
  initializeGeometryJournal,
  difference,
  flushGeometryJournal,
  geometryJournalReady,
  GeometryBoundaryError,
} from "./geometry-journal.js";
import { prepareGeometry } from "./geometry-transaction.js";
import type { GeometryCommit } from "./geometry-transaction.ts";
import { cancelGeometry } from "./geometry-canvas.js";
import { flowHeight } from "./geometry-flow.js";
import { visibleOverflow } from "./geometry-visibility.js";
import { geometryEpoch, invalidateGeometry } from "./geometry-epoch.js";
import type { EditorInstance } from "./instance.ts";
import type { ComponentNode, EditorDocument } from "./contracts.ts";
import { presentGeometry } from "./geometry-canvas.js";
import { effective, override, round } from "./geometry.js";
import { wbText, wbFormat } from "./i18n.js";
import { canvasFrameElement } from "./canvas-frame.js";
import { requestCanvas } from "./bridge-channel.js";
import { patchFields, type HistoryStep } from "./history-patch.js";
import { componentSchemas } from "./core.js";
const fits = new WeakMap<object, Set<Promise<void>>>();
const validationOwners = new WeakMap<HTMLIFrameElement, object>();
function assign(node: ComponentNode, path: string, value: unknown): void {
  const keys = path.split(".");
  let p = node as unknown as Record<string, unknown>;
  for (const key of keys.slice(0, -1)) {
    if (!p[key] || typeof p[key] !== "object") p[key] = {};
    p = p[key] as Record<string, unknown>;
  }
  p[keys.at(-1)!] = value;
}
function find(nodes: ComponentNode[], id: string): ComponentNode | undefined {
  for (const n of nodes) {
    if (n.id === id) return n;
    const child = find(n.children || [], id);
    if (child) return child;
  }
  return undefined;
}
interface MeasurementBox {
  x: number;
  y: number;
  width: number;
  height: number;
  scaleX: number;
  scaleY: number;
  basisWidth: number;
  basisHeight: number;
  parentX: number;
  parentY: number;
  offsetX: number;
  offsetY: number;
  position: string;
}
async function measure(
  html: string,
  width: number,
  height: number,
  phase = "",
): Promise<{
  values: Map<string, number[]>;
  boxes: Map<string, MeasurementBox>;
  height: number;
}> {
  const canvas = document.getElementById("wb-canvas");
  const stage = (value: string) => {
    if (canvas) canvas.dataset.geometryMeasure = phase + ":" + value;
  };
  stage("load");
  const frame = document.createElement("iframe");
  // 离屏测量 iframe：只保留同源读取文档的能力，不授予脚本执行（srcdoc 已剥离 script）。
  frame.setAttribute("sandbox", "allow-same-origin");
  frame.setAttribute("aria-hidden", "true");
  frame.style.cssText =
    "position:fixed;left:-100000px;top:0;visibility:hidden;pointer-events:none;border:0;width:" +
    width +
    "px;height:" +
    height +
    "px";
  const parsed = new DOMParser().parseFromString(html, "text/html");
  parsed.querySelectorAll("script").forEach((s) => s.remove());
  parsed.querySelectorAll("img").forEach((img) => {
    img.loading = "eager";
  });
  document.body.append(frame);
  try {
    await new Promise<void>((resolve, reject) => {
      frame.onload = () => resolve();
      frame.onerror = () => reject(Error(wbText('wbGeo065', '几何测量加载失败')));
      frame.srcdoc = parsed.documentElement.outerHTML;
    });
    const d = frame.contentDocument!;
    stage("fonts");
    await d.fonts.ready;
    stage("images");
    await Promise.all(
      Array.from(d.images).map(async (img) => {
        if (!img.complete)
          await new Promise<void>((resolve) => {
            img.onload = () => resolve();
            img.onerror = () => resolve();
            setTimeout(resolve, 3000);
          });
        if (img.complete && img.naturalWidth)
          await img.decode().catch(() => {});
      }),
    );
    stage("rects");
    const canvasHeight = flowHeight(d);
    const values = new Map<string, number[]>();
    const boxes = new Map<string, MeasurementBox>();
    for (const el of Array.from(d.querySelectorAll("[class]"))) {
      const id = Array.from(el.classList).find((c) => c.startsWith("sky-c-"));
      if (id) {
        const v = visibleOverflow(el, width, canvasHeight);
        values.set(id, v);
        const root = el as HTMLElement,
          r = root.getBoundingClientRect(),
          cs = d.defaultView!.getComputedStyle(root),
          parent = (root.offsetParent as HTMLElement) || d.documentElement;
        boxes.set(id, {
          x: r.x,
          y: r.y,
          width: r.width,
          height: r.height,
          scaleX: r.width / root.offsetWidth || 1,
          scaleY: r.height / root.offsetHeight || 1,
          basisWidth: parent.clientWidth,
          basisHeight: parent.clientHeight,
          parentX: parent.getBoundingClientRect().left + parent.clientLeft,
          parentY: parent.getBoundingClientRect().top + parent.clientTop,
          offsetX: parseFloat(cs.left) || 0,
          offsetY: parseFloat(cs.top) || 0,
          position: cs.position,
        });
      }
    }
    return { values, boxes, height: canvasHeight };
  } finally {
    frame.remove();
  }
}
// 只有列表取数变更可以按内容校验。声明在 collection 区的筛选、排序和分页
// 同样会改变后台结果；混入尺寸、图片、结构等其它修改时仍执行完整测量。
function listDataChange(doc: EditorDocument, step: HistoryStep): boolean {
  if (step.structural || !step.changes.length) return false;
  return step.changes.every(change => {
    const node = find(doc.root, change.nodeId);
    if (node?.type !== 'core.productList' && node?.type !== 'core.articleList') return false;
    return patchFields(change).every(path =>
      path === 'props.dataMode' || path === 'props.collectionSource' ||
      componentSchemas[node.type]?.some(field => field.section === 'collection' && path === 'props.' + field.key)
    );
  });
}
/** 日志保留逐笔输入；完整三端测量证明决定保存放行，编译中的辅助状态不改文档。 */
function hooks(self: EditorInstance, present: () => void) {
  return {
    requireBaseline: true,
    deviceOf: () => self.device,
    tokenOf: () => self.device + ":" + geometryEpoch(self),
    validate: async (
      before: EditorDocument,
      after: EditorDocument,
      device = self.device,
      observedStep?: HistoryStep,
    ) => {
      // 切换数据源、选择商品等普通内容操作仍须通过编译。由数据自然撑宽的
      // 内容不能反向改写布局或撤销选择；下一次几何操作会重新测量这个基线。
      if (observedStep && listDataChange(after, observedStep)) {
        await Object.assign(Object.create(self), { doc: after, device }).fetchCanvasHTML();
        return;
      }
      const frame = document.getElementById(
        "wb-canvas",
      ) as HTMLIFrameElement | null;
      const owner = {};
      if (frame) {
        validationOwners.set(frame, owner);
        frame.dataset.geometryValidating = "true";
      }
      try {
        return await validateGeometryCandidate(
          Object.assign(Object.create(self), { doc: before, device }),
          after,
        );
      } finally {
        if (frame && validationOwners.get(frame) === owner) {
          validationOwners.delete(frame);
          delete frame.dataset.geometryValidating;
        }
      }
    },
    present,
    rollback: () => self.flushCanvas(),
    cancel: () => cancelGeometry(self),
  };
}
export function initializeGeometry(self: EditorInstance): void {
  // 画布桥内不建几何日志：提交经 __wbRemoteCommit 回父页，由父页的日志/校验/落地执行。
  if (typeof (self as unknown as { __wbRemoteCommit?: unknown }).__wbRemoteCommit === "function") return;
  initializeGeometryJournal(
    self,
    hooks(self, () => self.flushCanvas()),
  );
}
export function submitGeometryCommit(
  self: EditorInstance,
  commit: GeometryCommit,
  expected: EditorDocument,
  frame: HTMLIFrameElement,
): boolean {
  const remoteCommit = (self as unknown as { __wbRemoteCommit?: (kind: string, payload: Record<string, unknown>) => void }).__wbRemoteCommit;
  if (typeof remoteCommit === "function") {
    remoteCommit("commit-geometry", { commit: commit });
    return true;
  }
  if (self.doc !== expected || self.device !== commit.device) return false;
  return submitGeometry(
    self,
    (doc) => prepareGeometry(doc, commit),
    hooks(self, () => presentGeometry(self, frame)),
  );
}
// 普通字段和布局字段共用锁定规则。允许直接解锁当前节点，锁定祖先下的子树仍只读。
export function canEditInspectorFields(
  self: EditorInstance,
  current: ComponentNode,
  paths: string[],
): boolean {
  const metadata = paths.every((p) =>
    ["locked", "name", "hidden"].includes(p),
  );
  for (let n: ComponentNode | null = current; n; n = self.findParent(n.id)) {
    if (
      n.type === "core.layoutSlot" ||
      (n.locked && !(n === current && metadata))
    ) {
      if (n.locked) self.feedback?.reject('locked');
      else self.feedback?.fail('layout', wbText('wbLayReject', '无法调整布局，请检查锁定、层级、定位或所选组件。'));
      return false;
    }
  }
  return true;
}

export function commitGeometryEdit(
  self: EditorInstance,
  node: ComponentNode,
  changes: Record<string, unknown>,
  prepare?: (node: ComponentNode, proxy: EditorInstance) => void,
): Promise<void> {
  const remoteCommit = (self as unknown as { __wbRemoteCommit?: (kind: string, payload: Record<string, unknown>) => void }).__wbRemoteCommit;
  if (typeof remoteCommit === "function") {
    remoteCommit("commit-edit", { id: node.id, changes: changes });
    return Promise.resolve();
  }
  const current = self.findNode(node.id);
  if (!current) return Promise.resolve();
  if (!canEditInspectorFields(self, current, Object.keys(changes))) return Promise.resolve();
  const before = structuredClone(self.doc),
    next = structuredClone(before),
    target = find(next.root, node.id)!;
  for (const [path, value] of Object.entries(changes))
    assign(target, path, value);
  const proxy = Object.assign(Object.create(self), {
    doc: next,
    selectedId: target.id,
  }) as EditorInstance;
  prepare?.(target, proxy);
  const apply = difference(before, next),
    frame = canvasFrameElement();
  submitGeometry(
    self,
    apply,
    hooks(self, () => {
      if (
        frame &&
        Object.keys(changes).every((p) =>
          /^props\.advanced\.(?:width|height|minWidth|minHeight|maxWidth|maxHeight|aspectRatio|position|offsetX|offsetY|offsetXDir|offsetYDir|margin|padding)(?:\.|$)/.test(
            p,
          ),
        )
      )
        presentGeometry(self, frame);
      else self.patchCanvas(node.id);
    }),
  );
  return Promise.resolve();
}
// 只有真实影响盒模型/布局的字段才触发隐藏 iframe 的多断点几何测量；
// 普通文案、颜色、链接、业务属性直接走局部 patchCanvas。
const geometryFieldPattern =
  /^props\.(?:advanced\.(?:width|height|minWidth|minHeight|maxWidth|maxHeight|aspectRatio|position|offsetX|offsetY|offsetXDir|offsetYDir|margin|padding|display|grid|flex|alignSelf|colSpan|rowSpan|order|flexGrow|zIndex|opacity|hideOn)(?:\.|$)|layout\.|(?:rowGap|columnGap|gap|columns|rows)$)/;

export function geometryField(path: string): boolean {
  return path === "hidden" || geometryFieldPattern.test(path);
}
export async function flushGeometryEdits(
  self: EditorInstance,
): Promise<boolean> {
  for (;;) {
    const pending = fits.get(self);
    while (pending?.size) await Promise.all([...pending]);
    if (!(await flushGeometryJournal(self))) return false;
    if (!fits.get(self)?.size && geometryJournalReady(self)) return true;
  }
}
/** 以真实内容收紧根盒，不更改字号、内容、内距、边框。 */
export function fitGeometry(self: EditorInstance, id: string): Promise<void> {
  let pending = fits.get(self);
  if (!pending) {
    pending = new Set();
    fits.set(self, pending);
  }
  const task = fitContent(self, id);
  pending.add(task);
  void task.finally(() => pending!.delete(task));
  return task;
}
async function fitContent(self: EditorInstance, id: string): Promise<void> {
  const model = self.doc,
    device = self.device,
    fingerprint = JSON.stringify(self.doc),
    epoch = invalidateGeometry(self);
  const node = self.findNode(id),
    frame = canvasFrameElement();
  const doc = frame?.contentDocument,
    el = doc?.querySelector<HTMLElement>(".sky-c-" + id);
  if (!node || !el || !frame || !doc) return;
  const fresh = () =>
    self.doc === model &&
    self.device === device &&
    geometryEpoch(self) === epoch &&
    JSON.stringify(self.doc) === fingerprint &&
    frame.contentDocument === doc &&
    el.isConnected &&
    doc.querySelector(".sky-c-" + id) === el;
  await doc.fonts.ready;
  if (!fresh()) return;

  if (!fresh() || !el.parentElement) return;
  const clone = el.cloneNode(true) as HTMLElement;
  clone.style.cssText +=
    ";position:absolute!important;visibility:hidden!important;left:0!important;top:0!important;transform:none!important;transition:none!important;animation:none!important;width:max-content!important;height:auto!important;max-width:" +
    Math.min(
      doc.documentElement.clientWidth - el.getBoundingClientRect().left,
      el.parentElement!.clientWidth,
    ) +
    "px!important";
  // core.widthCap 把正像素宽编译为 min(100%, Npx)，在临时 clone 的 width: max-content
  // 非确定包含块下会回落为文本固有宽；测量阶段在克隆节点上还原设计像素宽，避免容器收紧时压扁定宽子元素。
  const restoreClonePixelWidths = (children: typeof node.children) => {
    for (const child of children || []) {
      const advanced = child.props?.advanced as
        | Record<string, unknown>
        | undefined;
      const childEl = clone.querySelector<HTMLElement>(".sky-c-" + child.id);
      if (childEl && advanced) {
        for (const [key, cssProp] of [
          ["width", "width"],
          ["minWidth", "min-width"],
        ] as const) {
          const v = effective(advanced[key], self.device).trim();
          if (/^\d+(?:\.\d+)?px$/i.test(v) && parseFloat(v) > 0) {
            childEl.style.setProperty(cssProp, v, "important");
          }
        }
      }
      if (child.children?.length) restoreClonePixelWidths(child.children);
    }
  };
  restoreClonePixelWidths(node.children);
  clone.querySelectorAll("img").forEach((img) => {
    img.loading = "eager";
  });
  el.parentElement!.append(clone);
  await Promise.all(
    Array.from(clone.querySelectorAll("img")).map((img) =>
      img.decode().catch(() => {}),
    ),
  );
  if (!fresh()) {
    clone.remove();
    return;
  }
  const r = clone.getBoundingClientRect();
  const scaleX = r.width / clone.offsetWidth || 1,
    scaleY = r.height / clone.offsetHeight || 1;
  let width = r.width / scaleX,
    height = r.height / scaleY;
  if (node.type === "core.container" && clone.children.length) {
    const cs = doc.defaultView!.getComputedStyle(clone);
    const rects = (node.children || [])
      .map((n) => clone.querySelector<HTMLElement>(".sky-c-" + n.id))
      .filter((c): c is HTMLElement => !!c)
      .map((c) => c.getBoundingClientRect());
    if (!rects.length) {
      clone.remove();
      return;
    }
    width =
      (Math.max(...rects.map((c) => c.right)) -
        Math.min(...rects.map((c) => c.left))) /
        scaleX +
      parseFloat(cs.paddingLeft) +
      parseFloat(cs.paddingRight) +
      parseFloat(cs.borderLeftWidth) +
      parseFloat(cs.borderRightWidth);
    height =
      (Math.max(...rects.map((c) => c.bottom)) - r.top) / scaleY +
      parseFloat(cs.paddingBottom) +
      parseFloat(cs.borderBottomWidth);
  }
  clone.remove();
  if (!width || !height) {
    self.feedback?.reject('measuring');
    self.renderUI();
    return;
  }
  const cs = doc.defaultView!.getComputedStyle(el),
    ratio = effective(
      (node.props?.advanced as Record<string, unknown>)?.aspectRatio,
      self.device,
    )
      .split("/")
      .map(Number);
  const pixels = (v: string, basis: number, fallback: number) =>
    v.endsWith("%")
      ? (parseFloat(v) * basis) / 100
      : Number.isFinite(parseFloat(v))
        ? parseFloat(v)
        : fallback;
  if (
    width < pixels(cs.minWidth, el.parentElement!.clientWidth, 0) ||
    height < pixels(cs.minHeight, el.parentElement!.clientHeight, 0) ||
    width > pixels(cs.maxWidth, el.parentElement!.clientWidth, Infinity) ||
    height > pixels(cs.maxHeight, el.parentElement!.clientHeight, Infinity) ||
    (ratio.length === 2 &&
      Math.abs(width / height - ratio[0] / ratio[1]) > 0.02)
  ) {
    self.feedback?.reject('constraints');
    self.renderUI();
    return;
  }
  if (
    self.doc !== model ||
    self.device !== device ||
    geometryEpoch(self) !== epoch ||
    JSON.stringify(self.doc) !== fingerprint ||
    self.findNode(id) !== node
  )
    return;
  const a = (node.props?.advanced as Record<string, unknown>) || {};
  await commitGeometryEdit(self, node, {
    "props.advanced.width": override(a.width, self.device, round(width) + "px"),
    "props.advanced.height": override(
      a.height,
      self.device,
      round(height) + "px",
    ),
  });
}

export async function validateGeometryCandidate(
  self: EditorInstance,
  next: EditorDocument,
): Promise<void | { doc: EditorDocument; notice: string }> {
  const frame = canvasFrameElement();
  const frameW = frame?.clientWidth || 1280,
    desktop = frameW > 1024 ? frameW : 1280,
    height = frame?.clientHeight || 700;
  let actual = desktop;
  try {
    const measuredWidth = await requestCanvas<number>("viewport-width", {}, 800);
    if (typeof measuredWidth === "number" && measuredWidth > 0) actual = measuredWidth;
  } catch (_) {
    actual = frame?.clientWidth || desktop;
  }
  const widthOf = (device: string) =>
    device === "mobile" ? 375 : device === "tablet" ? 768 : desktop;
  const currentWidth = self.device === "desktop" ? actual : widthOf(self.device);
  const widths = [
    ...new Set([
      currentWidth,
      desktop,
      768,
      375,
      actual,
    ]),
  ];
  const oldHTML = await self.fetchCanvasHTML();
  const before = new Map<number, Awaited<ReturnType<typeof measure>>>();
  for (const width of widths)
    before.set(width, await measure(oldHTML, width, height, width + ":before"));
  const normalized = structuredClone(next),
    adjustments: string[] = [];
  const nodeIndex = new Map<string, { node: ComponentNode; depth: number }>();
  const visit = (nodes: ComponentNode[], depth = 0) => {
    for (const node of nodes) {
      nodeIndex.set("sky-c-" + node.id, { node, depth });
      visit(node.children || [], depth + 1);
    }
  };
  visit(normalized.root);
  const generated = new Set<string>();
  for (let attempt = 0; attempt < 5; attempt++) {
    const html = await Object.assign(Object.create(self), {
      doc: normalized,
    }).fetchCanvasHTML();
    let changed = false,
      unresolved = false;
    for (const width of widths) {
      const device =
        width > 1024 ? "desktop" : width > 767 ? "tablet" : "mobile";
      const measured = await measure(html, width, height, width + ":after"),
        previous = before.get(width)!;
      // 底部允许向下扩展画布；左/上/右越界仍拦截。
      const failures = [...measured.values].filter(([id, v]) => {
        const before = previous.values.get(id) || [0, 0, 0, 0];
        return (
          v[0] > before[0] + 1 ||
          v[1] > before[1] + 1 ||
          v[2] > before[2] + 1
        );
      });
      if (!failures.length) continue;
      unresolved = true;
      if (width === currentWidth) {
        if (frame)
          frame.dataset.geometryBoundary = JSON.stringify({
            width,
            device,
            failures: failures.slice(0, 20).map(([id, v]) => ({
              id,
              overflow: v,
              before: previous.values.get(id) || [0, 0, 0, 0],
            })),
          });
        throw new GeometryBoundaryError(
          wbText('wbGeo068', '内容将超出当前画布，请减小尺寸或调整定位。'),
        );
      }
      for (const [id, v] of failures.sort(
        (a, b) =>
          (nodeIndex.get(b[0])?.depth || 0) - (nodeIndex.get(a[0])?.depth || 0),
      )) {
        const found = nodeIndex.get(id),
          b = measured.boxes.get(id);
        if (!found || !b) continue;
        const node = found.node;
        node.props ||= {};
        const advanced = (node.props.advanced || {}) as Record<string, unknown>;
        const previousOverflow = previous.values.get(id) || [0, 0, 0, 0];
        const horizontal =
          v[0] > previousOverflow[0] + 1 || v[2] > previousOverflow[2] + 1;
        const vertical =
          v[1] > previousOverflow[1] + 1 || v[3] > previousOverflow[3] + 1;
        const put = (key: string, value: number) => {
          const raw = advanced[key] as Record<string, string> | undefined;
          // 其他端显式设置的值也允许被自动修正：桌面端加宽/缩窄导致平板
          // 或手机继承越界时，直接回滚会让作者觉得「左右拉伸不生效」。
          // 调整会写进 outcome.notice，让作者知道哪一端被改了。
          const old = effective(raw, device),
            next = round(value) + "px";
          if (old === next) return;
          advanced[key] = override(raw, device, next);
          node.props!.advanced = advanced;
          generated.add(id + ":" + device + ":" + key);
          adjustments.push(
            wbFormat(
              wbText('wbGeo094', '{device} {id}.{key}：{old} → {next}'),
              {
                device:
                  device === "mobile"
                    ? wbText('wbGeo069', '手机端')
                    : device === "tablet"
                      ? wbText('wbGeo070', '平板端')
                      : wbText('wbGeo071', '桌面端'),
                id: node.id,
                key: key,
                old: old || wbText('wbGeo072', '自动'),
                next: next,
              },
            ),
          );
          changed = true;
        };
        let w = b.width;
        const sourceWidth = effective(advanced.width, device);
        const freeOffsetX =
          b.position === "absolute" || b.position === "fixed";
        const avail = freeOffsetX
          ? Math.max(
              1,
              Math.min(
                (width - Math.max(0, b.parentX)) / b.scaleX,
                b.basisWidth,
              ),
            )
          : Math.max(
              1,
              Math.min(
                (width - Math.max(0, b.x)) / b.scaleX,
                b.basisWidth,
              ),
            );
        if (
          horizontal &&
          /^-?\d+(?:\.\d+)?px$/.test(sourceWidth) &&
          (w > avail * b.scaleX + 1 || (!freeOffsetX && b.x + w > width + 1))
        ) {
          const cap = avail;
          if (cap < parseFloat(sourceWidth) - 0.5) {
            put("width", cap);
            w = cap * b.scaleX;
          }
        }
        if (
          (b.position === "absolute" ||
            b.position === "fixed" ||
            b.position === "relative") &&
          horizontal
        ) {
          const left = Math.max(0, b.parentX),
            right = Math.min(width, b.parentX + b.basisWidth * b.scaleX);
          const delta =
            Math.max(left, Math.min(b.x, Math.max(left, right - w))) - b.x;
          const old = effective(advanced.offsetX, device);
          if (Math.abs(delta) > 1 && !old.endsWith("%")) {
            const reverse = effective(advanced.offsetXDir, device) === "right";
            const offset = old.endsWith("px") ? parseFloat(old) : b.offsetX;
            put(
              "offsetX",
              Math.max(0, offset + (reverse ? -delta : delta) / b.scaleX),
            );
          }
        }
        if (
          (b.position === "absolute" ||
            b.position === "fixed" ||
            b.position === "relative") &&
          vertical
        ) {
          const top = Math.max(0, b.parentY),
            bottom = Math.min(
              measured.height,
              b.parentY + b.basisHeight * b.scaleY,
            );
          const delta =
            Math.max(top, Math.min(b.y, Math.max(top, bottom - b.height))) -
            b.y;
          const old = effective(advanced.offsetY, device);
          if (Math.abs(delta) > 1 && !old.endsWith("%")) {
            const reverse = effective(advanced.offsetYDir, device) === "bottom";
            const offset = old.endsWith("px") ? parseFloat(old) : b.offsetY;
            put(
              "offsetY",
              Math.max(0, offset + (reverse ? -delta : delta) / b.scaleY),
            );
          }
        }
      }
    }
    if (!changed) {
      if (unresolved)
        throw new GeometryBoundaryError(
          wbText('wbGeo073', '继承布局仍超出画布，请调整对应端的尺寸或定位。'),
        );
      return adjustments.length
        ? {
            doc: normalized,
            notice: wbText('wbSys148', '已自动调整继承值：') + adjustments.join(wbText('wbGeo095', '；')),
          }
        : undefined;
    }
  }
  throw new GeometryBoundaryError(
    wbText('wbGeo073', '继承布局仍超出画布，请调整对应端的尺寸或定位。'),
  );
}
