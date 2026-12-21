// 画布空白拖拽框选：只负责矩形绘制与命中上报，不改文档。
import type { ComponentNode } from "./contracts.ts";
import type { Point, Rect } from "./geometry.js";

export interface MarqueeHost {
  point(e: PointerEvent | MouseEvent): Point;
  box(el: Element): Rect;
  elements(): HTMLElement[];
  editable(node: ComponentNode): boolean;
  findNode(id: string): ComponentNode | null;
  selectMany(ids: string[], primaryId?: string): void;
  suppressClick(): void;
}

export interface MarqueeController {
  begin(e: PointerEvent): void;
  cancel(): void;
  active(): boolean;
  destroy(): void;
}

export function createMarquee(
  doc: Document,
  outer: Document,
  host: MarqueeHost,
): MarqueeController {
  const el = doc.createElement("div");
  el.dataset.wbMarquee = "";
  el.style.cssText =
    "position:fixed;z-index:100034;display:none;pointer-events:none;border:1px solid var(--wb-line,#08633e);background:color-mix(in srgb,var(--wb-line,#08633e) 12%,transparent);box-sizing:border-box;";
  doc.body.append(el);
  let current: {
    id: number;
    capture: HTMLElement;
    start: Point;
    abort: AbortController;
    moved: boolean;
  } | null = null;

  const finish = (
    state: NonNullable<typeof current>,
    ev: PointerEvent | null,
    cancelled: boolean,
  ): void => {
    if (state.abort.signal.aborted) return;
    state.abort.abort();
    el.style.display = "none";
    try {
      if (state.capture.hasPointerCapture && state.capture.hasPointerCapture(state.id))
        state.capture.releasePointerCapture(state.id);
    } catch {
      /* 已释放 */
    }
    if (current === state) current = null;
    if (cancelled || !ev) return;
    if (!state.moved) {
      host.selectMany([]);
      return;
    }
    host.suppressClick();
    const end = host.point(ev);
    const x1 = Math.min(state.start.x, end.x),
      y1 = Math.min(state.start.y, end.y);
    const x2 = Math.max(state.start.x, end.x),
      y2 = Math.max(state.start.y, end.y);
    const hits: HTMLElement[] = [];
    for (const nodeEl of host.elements()) {
      if (!nodeEl.isConnected || nodeEl.closest("[data-sky-slot]")) continue;
      const node = host.findNode(nodeEl.dataset.skyId || "");
      if (!node || !host.editable(node)) continue;
      const r = host.box(nodeEl);
      if (r.width <= 0 || r.height <= 0) continue;
      if (Math.min(r.x + r.width, x2) - Math.max(r.x, x1) <= 2) continue;
      if (Math.min(r.y + r.height, y2) - Math.max(r.y, y1) <= 2) continue;
      hits.push(nodeEl);
    }
    const deepest = hits.filter(
      (nodeEl) => !hits.some((other) => other !== nodeEl && nodeEl.contains(other)),
    );
    const ids = deepest.map((nodeEl) => nodeEl.dataset.skyId || "").filter(Boolean);
    host.selectMany(ids, ids[0]);
  };

  return {
    begin(e: PointerEvent): void {
      if (current || e.button !== 0) return;
      e.preventDefault();
      const state = {
        id: e.pointerId,
        capture: (e.target as HTMLElement) || doc.body,
        start: host.point(e),
        abort: new AbortController(),
        moved: false,
      };
      current = state;
      let drawRaf = 0;
      let latest: Point | null = null;
      let endPoint = state.start;
      try {
        if (state.capture.setPointerCapture)
          state.capture.setPointerCapture(e.pointerId);
      } catch {
        /* 合成事件没有可捕获指针 */
      }
      const draw = (): void => {
        const x = Math.min(state.start.x, endPoint.x),
          y = Math.min(state.start.y, endPoint.y);
        const w = Math.abs(endPoint.x - state.start.x),
          h = Math.abs(endPoint.y - state.start.y);
        el.style.display = w > 2 || h > 2 ? "block" : "none";
        el.style.left = x + "px";
        el.style.top = y + "px";
        el.style.width = w + "px";
        el.style.height = h + "px";
      };
      const move = (ev: PointerEvent): void => {
        if (ev.pointerId !== state.id) return;
        latest = host.point(ev);
        endPoint = latest;
        if (Math.hypot(endPoint.x - state.start.x, endPoint.y - state.start.y) > 3)
          state.moved = true;
        if (!drawRaf)
          drawRaf = requestAnimationFrame(() => {
            drawRaf = 0;
            if (latest) draw();
          });
      };
      const { signal: dragSignal } = state.abort;
      doc.addEventListener("pointermove", move, { capture: true, signal: dragSignal });
      outer.addEventListener("pointermove", move, { capture: true, signal: dragSignal });
      doc.addEventListener("pointerup", (ev) => finish(state, ev, false), { capture: true, signal: dragSignal });
      outer.addEventListener("pointerup", (ev) => finish(state, ev, false), { capture: true, signal: dragSignal });
      doc.addEventListener("pointercancel", (ev) => finish(state, ev, true), { capture: true, signal: dragSignal });
      outer.addEventListener("pointercancel", (ev) => finish(state, ev, true), { capture: true, signal: dragSignal });
    },
    cancel(): void {
      if (current) finish(current, null, true);
    },
    active(): boolean {
      return !!current;
    },
    destroy(): void {
      if (current) finish(current, null, true);
      el.remove();
    },
  };
}
