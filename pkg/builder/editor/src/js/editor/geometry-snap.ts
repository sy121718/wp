// 拖拽吸附：参考线/兄弟边目标收集 + 网格/参考线优先级吸附。
import type { Guide, Handle, Point, Rect } from "./geometry.js";

export interface SnapTargetInput {
  parent: HTMLElement;
  element: HTMLElement;
  others: Element[];
  scaleX: number;
  scaleY: number;
  box: (el: Element) => Rect;
  localPoint: (el: HTMLElement, client: Point) => Point;
  guides: Guide[];
  scrollX: number;
  scrollY: number;
}

/** 收集父级边/中线、兄弟节点三线、用户参考线作为吸附目标。 */
export function buildSnapTargets(input: SnapTargetInput): Guide[] {
  const { parent, element, scaleX, scaleY } = input;
  const targets: Guide[] = [
    { id: "parent-left", axis: "x", position: 0 },
    { id: "parent-top", axis: "y", position: 0 },
    { id: "parent-right", axis: "x", position: parent.clientWidth },
    { id: "parent-bottom", axis: "y", position: parent.clientHeight },
    { id: "parent-center-x", axis: "x", position: parent.clientWidth / 2 },
    { id: "parent-center-y", axis: "y", position: parent.clientHeight / 2 },
  ];
  for (const other of input.others) {
    if (other === element || element.contains(other) || other.closest("[data-sky-slot]"))
      continue;
    const q = input.box(other);
    const v = input.localPoint(parent, { x: q.x, y: q.y });
    for (const x of [v.x, v.x + q.width / scaleX / 2, v.x + q.width / scaleX])
      targets.push({ id: "edge", axis: "x", position: x });
    for (const y of [v.y, v.y + q.height / scaleY / 2, v.y + q.height / scaleY])
      targets.push({ id: "edge", axis: "y", position: y });
  }
  for (const guide of input.guides) {
    const v = input.localPoint(parent, {
      x: guide.axis === "x" ? guide.position - input.scrollX : 0,
      y: guide.axis === "y" ? guide.position - input.scrollY : 0,
    });
    targets.push({ ...guide, position: v[guide.axis] });
  }
  return targets;
}

/** 参考线优先、刻度次之；Alt 由调用方关闭吸附。 */
export function snapToGrid(
  rect: Rect,
  handle: Handle,
  bounds: Rect,
  guideX: number[],
  guideY: number[],
  guideTolerance: number,
  tickTolerance: number,
  gridStep: number,
): Rect {
  const step = Math.max(1, Math.round(gridStep));
  const nearTick = (value: number) => Math.round(value / step) * step;
  const up = (value: number) => Math.ceil(value / step) * step;
  const down = (value: number) => Math.floor(value / step) * step;
  const minX = bounds.x,
    maxX = bounds.x + bounds.width;
  const guideDelta = (edges: number[], positions: number[]) => {
    let best: number | null = null;
    for (const gp of positions)
      for (const edge of edges) {
        const d = gp - edge;
        if (
          Math.abs(d) <= guideTolerance &&
          (best === null || Math.abs(d) < Math.abs(best))
        )
          best = d;
      }
    return best;
  };
  const settle = (value: number, positions: number[]) => {
    const gd = guideDelta([value], positions);
    if (gd !== null) return value + gd;
    const tick = nearTick(value);
    return Math.abs(tick - value) <= tickTolerance ? tick : value;
  };
  if (handle === "move") {
    const dx = guideDelta(
      [rect.x, rect.x + rect.width / 2, rect.x + rect.width],
      guideX,
    );
    let x = dx !== null ? rect.x + dx : settle(rect.x, []);
    if (dx === null && rect.width > bounds.width + 0.001) x = rect.x;
    if (dx === null && rect.width <= bounds.width + 0.001) {
      if (x < minX - 0.001) x = up(minX);
      if (x + rect.width > maxX + 0.001) x = down(maxX - rect.width);
      if (x < minX - 0.001) x = rect.x;
    }
    const dy = guideDelta(
      [rect.y, rect.y + rect.height / 2, rect.y + rect.height],
      guideY,
    );
    const y = dy !== null ? rect.y + dy : settle(rect.y, []);
    return { ...rect, x, y };
  }
  let left = settle(rect.x, guideX),
    right = settle(rect.x + rect.width, guideX),
    top = settle(rect.y, guideY),
    bottom = settle(rect.y + rect.height, guideY);
  if (left < minX - 0.001) left = up(minX);
  if (right > maxX + 0.001) right = down(maxX);
  if (right - left < 8 || bottom - top < 8) {
    left = rect.x;
    right = rect.x + rect.width;
    top = rect.y;
    bottom = rect.y + rect.height;
  }
  return { x: left, y: top, width: right - left, height: bottom - top };
}
