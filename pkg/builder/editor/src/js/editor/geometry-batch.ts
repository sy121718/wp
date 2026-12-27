// 多选批量操作与浮动工具栏：只改当前文档一次，撤销仍是一步。
import type { EditorInstance, BatchAlign, Device } from "./instance.ts";
import type { ComponentNode } from "./contracts.ts";
import { override, round } from "./geometry.js";
import { alignKeyOf } from "./catalog.js";
import { wbText } from "./i18n.js";
import { requestCanvas } from "./bridge-channel.js";

export interface BatchSelectionContext {
  nodes: ComponentNode[];
  parentId: string;
}

interface Box {
  x: number;
  y: number;
  width: number;
  height: number;
}

/** 选出当前有效、且同父的多选节点；不满足条件时返回 null。 */
export function batchSelectionContext(self: EditorInstance): BatchSelectionContext | null {
  const ids = self.normalizeSelection ? self.normalizeSelection() : [];
  if (ids.length < 2) return null;
  const nodes = ids.map((id) => self.findNode(id)).filter((n): n is ComponentNode => !!n);
  if (nodes.length < 2) return null;
  const parents = new Set(nodes.map((n) => self.findParent(n.id)?.id || ""));
  if (parents.size !== 1) return null;
  return { nodes, parentId: Array.from(parents)[0] || "" };
}

function advance(node: ComponentNode, device: Device, key: string, value: string): void {
  const props = node.props || (node.props = {});
  const advanced = (props.advanced as Record<string, unknown>) || (props.advanced = {});
  advanced[key] = override(advanced[key], device, value);
}

function finish(self: EditorInstance): void {
  self.saveState = "dirty";
  self.invalidateInspector();
  self.renderTree();
  self.refreshCanvas();
  self.syncInspector();
  self.renderUI();
}

function commitBatch(self: EditorInstance, mutate: () => void): void {
  const before = JSON.stringify(self.doc);
  self.snapshot();
  mutate();
  if (JSON.stringify(self.doc) === before) return;
  finish(self);
}

interface BatchMeasureResult {
  items: Array<{ id: string; rect: Box }>;
  origin: { x: number; y: number };
  parentStatic: boolean;
}

function remoteBatch(self: EditorInstance, op: string, payload: Record<string, unknown>): boolean {
  const remote = (self as unknown as { __wbRemoteBatch?: (op: string, payload: Record<string, unknown>) => void }).__wbRemoteBatch;
  if (typeof remote === "function") {
    remote(op, payload);
    return true;
  }
  return false;
}

function findElement(doc: Document, id: string): HTMLElement | null {
  return (
    doc.querySelector<HTMLElement>('[data-sky-id="' + id.replace(/"/g, "") + '"]') ||
    doc.querySelector(".sky-c-" + id) ||
    null
  );
}

interface MeasuredData {
  device: Device;
  parentId: string;
  parentStatic: boolean;
  origin: { x: number; y: number };
  items: Array<{ node: ComponentNode; rect: Box }>;
}

/** measured 取批量几何测量：画布在 sandbox iframe 内，rect/父原点经桥查询拿回。 */
function measured(self: EditorInstance): Promise<MeasuredData | null> {
  const parent = batchSelectionContext(self);
  if (!parent) return Promise.resolve(null);
  const ids = parent.nodes.map((node) => node.id);
  return requestCanvas<BatchMeasureResult>("batch-measure", { ids: ids, parentId: parent.parentId })
    .then(function (res) {
      if (!res || !Array.isArray(res.items) || res.items.length < 2) return null;
      const byId: Record<string, ComponentNode> = {};
      parent.nodes.forEach(function (node) { byId[node.id] = node; });
      const items: Array<{ node: ComponentNode; rect: Box }> = [];
      res.items.forEach(function (it) {
        const node = byId[it.id];
        if (node && it.rect && it.rect.width > 0 && it.rect.height > 0) items.push({ node: node, rect: it.rect });
      });
      if (items.length < 2) return null;
      return {
        device: self.device,
        parentId: parent.parentId,
        parentStatic: !!res.parentStatic,
        origin: res.origin || { x: 0, y: 0 },
        items: items,
      };
    })
    .catch(function () { return null; });
}

/** 批量对齐：以多选节点并集为基准，一次 snapshot 写回所有选中节点的当前端几何。 */
export function batchAlignSelection(self: EditorInstance, mode: BatchAlign): void {
  if (remoteBatch(self, "align", { mode: mode })) return;
  void measured(self).then(function (data) {
    if (!data) {
      self.feedback?.fail('layout', wbText('wbNeedTwo', '请选择至少两个同父且可见的组件。'));
      return;
    }
    const left = Math.min(...data.items.map((it) => it.rect.x));
    const top = Math.min(...data.items.map((it) => it.rect.y));
    const right = Math.max(...data.items.map((it) => it.rect.x + it.rect.width));
    const bottom = Math.max(...data.items.map((it) => it.rect.y + it.rect.height));
    self.feedback?.clear('layout');
    commitBatch(self, () => {
      if (data.parentStatic && data.parentId) {
        const parentNode = self.findNode(data.parentId);
        if (parentNode) advance(parentNode, data.device, "position", "relative");
      }
      data.items.forEach(({ node, rect }) => {
        let x = rect.x;
        let y = rect.y;
        if (mode === "left") x = left;
        else if (mode === "center") x = (left + right) / 2 - rect.width / 2;
        else if (mode === "right") x = right - rect.width;
        else if (mode === "top") y = top;
        else if (mode === "bottom") y = bottom - rect.height;
        advance(node, data.device, "position", "absolute");
        advance(node, data.device, "offsetXDir", "left");
        advance(node, data.device, "offsetYDir", "top");
        advance(node, data.device, "offsetX", round(x - data.origin.x) + "px");
        advance(node, data.device, "offsetY", round(y - data.origin.y) + "px");
      });
    });
  });
}

/** 等间距分布：保留首尾位置，按边距相等重排中间节点。 */
export function batchDistributeSelection(self: EditorInstance, axis: "x" | "y"): void {
  if (remoteBatch(self, "distribute", { axis: axis })) return;
  void measured(self).then(function (data) {
    if (!data || data.items.length < 3) {
      self.feedback?.fail('layout', wbText('wbGeo001', '等间距分布至少需要选择三个同父组件。'));
      return;
    }
    const horizontal = axis === "x";
    const sorted = data.items.slice().sort((a, b) =>
      horizontal ? a.rect.x - b.rect.x : a.rect.y - b.rect.y,
    );
    const total = sorted.reduce((sum, it) => sum + (horizontal ? it.rect.width : it.rect.height), 0);
    const start = horizontal ? sorted[0].rect.x : sorted[0].rect.y;
    const end = horizontal
      ? sorted[sorted.length - 1].rect.x + sorted[sorted.length - 1].rect.width
      : sorted[sorted.length - 1].rect.y + sorted[sorted.length - 1].rect.height;
    const gap = Math.max(0, (end - start - total) / (sorted.length - 1));
    const positions = new Map<string, number>();
    let cursor = start;
    sorted.forEach((it) => {
      positions.set(it.node.id, cursor);
      cursor += (horizontal ? it.rect.width : it.rect.height) + gap;
    });
    self.feedback?.clear('layout');
    commitBatch(self, () => {
      if (data.parentStatic && data.parentId) {
        const parentNode = self.findNode(data.parentId);
        if (parentNode) advance(parentNode, data.device, "position", "relative");
      }
      data.items.forEach(({ node, rect }) => {
        const pos = positions.get(node.id) ?? (horizontal ? rect.x : rect.y);
        const x = horizontal ? pos : rect.x;
        const y = horizontal ? rect.y : pos;
        advance(node, data.device, "position", "absolute");
        advance(node, data.device, "offsetXDir", "left");
        advance(node, data.device, "offsetYDir", "top");
        advance(node, data.device, "offsetX", round(x - data.origin.x) + "px");
        advance(node, data.device, "offsetY", round(y - data.origin.y) + "px");
      });
    });
  });
}

export function batchToggleSelectionHidden(self: EditorInstance): void {
  if (remoteBatch(self, "toggle-hidden", {})) return;
  const ctx = batchSelectionContext(self);
  if (!ctx) return;
  const next = !ctx.nodes.every((n) => !!n.hidden);
  commitBatch(self, () => ctx.nodes.forEach((n) => { n.hidden = next; }));
}

export function batchToggleSelectionLocked(self: EditorInstance): void {
  if (remoteBatch(self, "toggle-locked", {})) return;
  const ctx = batchSelectionContext(self);
  if (!ctx) return;
  const next = !ctx.nodes.every((n) => !!n.locked);
  commitBatch(self, () => ctx.nodes.forEach((n) => { n.locked = next; }));
  if (!next) self.feedback?.clear('locked');
}

/** 把同父多选节点按原顺序包入一个新 core.container，并插回原父级的首个选中位置。 */
export function groupSelection(self: EditorInstance): void {
  if (remoteBatch(self, "group", {})) return;
  const ctx = batchSelectionContext(self);
  if (!ctx) {
    self.feedback?.fail('layout', wbText('wbGeo002', '请选择至少两个同父组件再成组。'));
    return;
  }
  const parentNode = ctx.parentId ? self.findNode(ctx.parentId) : null;
  if (parentNode && alignKeyOf(parentNode.type)) {
    self.feedback?.fail('layout', wbText('wbGeo003', '结构型列表的子项不能直接成组。'));
    return;
  }
  const siblings = parentNode ? (parentNode.children || []) : self.doc.root;
  const selected = new Set(ctx.nodes.map((n) => n.id));
  const firstIndex = Math.min(
    ...siblings.map((n, i) => (selected.has(n.id) ? i : Number.MAX_SAFE_INTEGER)),
  );
  const ordered = siblings.filter((n) => selected.has(n.id));
  const remaining = siblings.filter((n) => !selected.has(n.id));
  if (!ordered.length) return;
  const id = self.newId("container");
  const group: ComponentNode = {
    id,
    type: "core.container",
    name: wbText('wbGeo004', '组合容器'),
    props: {
      tag: "div",
      layout: {
        engine: "flex",
        flex: { direction: { desktop: "column" }, gap: { desktop: "12px" } },
      },
      box: {},
    },
    children: ordered,
  };
  self.feedback?.clear('layout');
  commitBatch(self, () => {
    const at = Math.min(firstIndex, remaining.length);
    remaining.splice(at, 0, group);
    if (parentNode) parentNode.children = remaining;
    else self.doc.root = remaining;
    self.selectedId = id;
    self.selectedIds = [id];
  });
}

/** 浮动批量工具栏：只在多选 >=2 且同父时显示。 */
export function mountBatchToolbar(
  outer: Document,
  self: EditorInstance,
  frame: HTMLIFrameElement,
  signal: AbortSignal,
): { update(): void; destroy(): void } {
  const inFrame = outer.body === frame.contentDocument?.body;
  const bar = outer.createElement("div");
  bar.dataset.wbBatchToolbar = "";
  bar.style.cssText =
    "position:fixed;z-index:" +
    (inFrame ? 100060 : 60) +
    ";display:none;align-items:center;gap:2px;padding:4px;background:var(--wb-action,#161617);color:var(--wb-contrast,#fff);border-radius:7px;box-shadow:0 4px 16px #0004;font:12px system-ui;white-space:nowrap;";
  const actions: Array<[string, string, () => void]> = [
    [wbText('wbGeo005', '左'), wbText('wbGeo006', '左对齐'), () => batchAlignSelection(self, "left")],
    [wbText('wbGeo007', '中'), wbText('wbGeo008', '水平居中'), () => batchAlignSelection(self, "center")],
    [wbText('wbGeo009', '右'), wbText('wbGeo010', '右对齐'), () => batchAlignSelection(self, "right")],
    [wbText('wbGeo011', '顶'), wbText('wbGeo012', '顶对齐'), () => batchAlignSelection(self, "top")],
    [wbText('wbGeo013', '底'), wbText('wbGeo014', '底对齐'), () => batchAlignSelection(self, "bottom")],
    [wbText('wbGeo015', '横分布'), wbText('wbGeo016', '水平等间距分布'), () => batchDistributeSelection(self, "x")],
    [wbText('wbGeo017', '纵分布'), wbText('wbGeo018', '垂直等间距分布'), () => batchDistributeSelection(self, "y")],
    [wbText('wbGeo019', '显隐'), wbText('wbGeo020', '批量切换显示/隐藏'), () => batchToggleSelectionHidden(self)],
    [wbText('wbGeo021', '锁定'), wbText('wbGeo022', '批量切换锁定/解锁'), () => batchToggleSelectionLocked(self)],
    [wbText('wbGeo023', '成组'), wbText('wbGeo024', '包入容器成组'), () => groupSelection(self)],
    [wbText('wbGeo025', '删除'), wbText('wbGeo026', '批量删除'), () => self.deleteSelected()],
  ];
  actions.forEach(([label, title, run]) => {
    const b = outer.createElement("button");
    b.type = "button";
    b.textContent = label;
    b.title = title;
    b.setAttribute("aria-label", title);
    b.style.cssText = "color:inherit;background:transparent;border:0;padding:5px 6px;cursor:pointer;border-radius:4px;";
    b.addEventListener("pointerdown", (e) => e.stopPropagation(), { signal });
    b.addEventListener("click", (e) => {
      e.preventDefault();
      e.stopPropagation();
      run();
      update();
    }, { signal });
    bar.append(b);
  });
  outer.body.append(bar);
  function update(): void {
    const ctx = batchSelectionContext(self);
    const doc = frame.contentDocument;
    const win = frame.contentWindow;
    if (!ctx || !doc || !win || self.immersive || self.busy) {
      bar.style.display = "none";
      return;
    }
    const fr = frame.getBoundingClientRect();
    const sx = fr.width / (win.innerWidth || fr.width) || 1;
    const sy = fr.height / (win.innerHeight || fr.height) || 1;
    let left = Infinity, top = Infinity, right = -Infinity, bottom = -Infinity;
    ctx.nodes.forEach((n) => {
      const el = findElement(doc, n.id);
      if (!el || !el.isConnected) return;
      const r = el.getBoundingClientRect();
      left = Math.min(left, fr.left + r.left * sx);
      top = Math.min(top, fr.top + r.top * sy);
      right = Math.max(right, fr.left + (r.left + r.width) * sx);
      bottom = Math.max(bottom, fr.top + (r.top + r.height) * sy);
    });
    if (!Number.isFinite(left)) {
      bar.style.display = "none";
      return;
    }
    bar.style.display = "flex";
    const w = bar.offsetWidth || 420;
    const x = Math.max(8, Math.min(window.innerWidth - w - 8, (left + right) / 2 - w / 2));
    const y = Math.max(8, Math.min(window.innerHeight - 40, top - 42));
    bar.style.left = x + "px";
    bar.style.top = y + "px";
    void bottom;
  }
  update();
  return { update, destroy: () => bar.remove() };
}
