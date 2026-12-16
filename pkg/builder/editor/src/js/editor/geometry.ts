import type { Device } from "./instance.ts";
export interface Rect {
  x: number;
  y: number;
  width: number;
  height: number;
}
export interface Point {
  x: number;
  y: number;
}
export type Handle = "move" | "n" | "ne" | "e" | "se" | "s" | "sw" | "w" | "nw";
export interface Guide {
  id: string;
  axis: "x" | "y";
  position: number;
}
export interface Limits {
  minWidth: number;
  minHeight: number;
  maxWidth: number;
  maxHeight: number;
}
export type Responsive = Partial<Record<Device, string>>;
export const devices: Device[] = ["desktop", "tablet", "mobile"];
/** 与后端 pkg/builder.MaxNodeDepth 同一个上限（含节点自身）。 */
export const MAX_NEST_DEPTH = 10;
/** 命中值与来源端：source 为空串表示该端没有可继承的值。 */
export interface EffectiveValue {
  value: string;
  source: Device | "";
}
export function effectiveWithSource(
  value: unknown,
  device: Device,
): EffectiveValue {
  if (!value || typeof value !== "object") return { value: "", source: "" };
  const r = value as Responsive;
  for (let i = devices.indexOf(device); i >= 0; i--) {
    const v = r[devices[i]];
    if (v) return { value: v, source: devices[i] };
  }
  return { value: "", source: "" };
}
export function effective(value: unknown, device: Device): string {
  return effectiveWithSource(value, device).value;
}
export function override(
  value: unknown,
  device: Device,
  text: string,
): Responsive {
  const next: Responsive = {};
  if (value && typeof value === "object")
    for (const d of devices) {
      const v = (value as Responsive)[d];
      if (typeof v === "string" && v) next[d] = v;
    }
  if (text) next[device] = text;
  else delete next[device];
  return next;
}
export function round(n: number): number {
  return Math.round(n * 1000) / 1000;
}
export function length(
  px: number,
  original: string,
  basis: number,
  definite = true,
): string {
  if (original.endsWith("%") && definite && basis > 0)
    return round((px / basis) * 100) + "%";
  return round(px) + "px";
}
export function resize(
  start: Rect,
  delta: Point,
  handle: Handle,
  limits: Limits,
  ratio = 0,
): Rect {
  if (handle === "move")
    return { ...start, x: start.x + delta.x, y: start.y + delta.y };
  const west = handle.includes("w"),
    north = handle.includes("n");
  let width =
      start.width + (west ? -delta.x : handle.includes("e") ? delta.x : 0),
    height =
      start.height + (north ? -delta.y : handle.includes("s") ? delta.y : 0);
  if (ratio > 0) {
    if (handle === "n" || handle === "s") width = height * ratio;
    else if (handle === "e" || handle === "w") height = width / ratio;
    else if (
      Math.abs(width - start.width) > Math.abs((height - start.height) * ratio)
    )
      height = width / ratio;
    else width = height * ratio;
    const min = Math.max(limits.minWidth, limits.minHeight * ratio),
      max = Math.min(limits.maxWidth, limits.maxHeight * ratio);
    // 比例和尺寸边界无交集时保持原框，手势不落越界几何。
    if (min > max) return { ...start };
    width = Math.max(min, Math.min(max, width));
    height = width / ratio;
  } else {
    width = Math.max(limits.minWidth, Math.min(limits.maxWidth, width));
    height = Math.max(limits.minHeight, Math.min(limits.maxHeight, height));
  }
  return {
    x: west ? start.x + start.width - width : start.x,
    y: north ? start.y + start.height - height : start.y,
    width,
    height,
  };
}
export function snap(
  rect: Rect,
  handle: Handle,
  targets: Guide[],
  tolerance: number,
): { rect: Rect; lines: Guide[] } {
  let out = { ...rect };
  const lines: Guide[] = [];
  for (const axis of ["x", "y"] as const) {
    const size = axis === "x" ? "width" : "height";
    const reverse = axis === "x" ? "w" : "n",
      forward = axis === "x" ? "e" : "s";
    const points =
      handle === "move"
        ? [out[axis], out[axis] + out[size] / 2, out[axis] + out[size]]
        : handle.includes(reverse)
          ? [out[axis]]
          : handle.includes(forward)
            ? [out[axis] + out[size]]
            : [];
    let best: Guide | undefined,
      correction = tolerance + 1;
    for (const target of targets) {
      if (target.axis !== axis || !Number.isFinite(target.position)) continue;
      for (const p of points) {
        const d = target.position - p;
        if (Math.abs(d) < Math.abs(correction)) {
          correction = d;
          best = target;
        }
      }
    }
    if (best && Math.abs(correction) <= tolerance) {
      if (handle === "move") out[axis] += correction;
      else if (handle.includes(reverse)) {
        out[axis] += correction;
        out[size] -= correction;
      } else out[size] += correction;
      lines.push(best);
    }
  }
  return { rect: out, lines };
}
export function snapResize(
  start: Rect, rect: Rect, handle: Handle, targets: Guide[], tolerance: number, limits: Limits, ratio = 0,
): { rect: Rect; lines: Guide[] } {
  if (handle === "move") return snap(rect, handle, targets, tolerance);
  if (!ratio) {
    const result = snap(rect, handle, targets, tolerance);
    const r = result.rect;
    return r.width >= limits.minWidth && r.width <= limits.maxWidth && r.height >= limits.minHeight && r.height <= limits.maxHeight ? result : { rect, lines: [] };
  }
  let best = { rect, lines: [] as Guide[] }, distance = tolerance + 1;
  for (const guide of targets) {
    const horizontal = guide.axis === "x";
    const reverse = horizontal ? "w" : "n", forward = horizontal ? "e" : "s";
    if (!handle.includes(reverse) && !handle.includes(forward)) continue;
    const edge = horizontal ? (handle.includes(reverse) ? rect.x : rect.x + rect.width) : (handle.includes(reverse) ? rect.y : rect.y + rect.height);
    const correction = guide.position - edge;
    if (!Number.isFinite(correction) || Math.abs(correction) > tolerance || Math.abs(correction) >= distance) continue;
    const width = horizontal ? rect.width + (handle.includes(reverse) ? -correction : correction) : (rect.height + (handle.includes(reverse) ? -correction : correction)) * ratio;
    const height = width / ratio;
    if (width < limits.minWidth || width > limits.maxWidth || height < limits.minHeight || height > limits.maxHeight) continue;
    best = { rect: { x: handle.includes("w") ? start.x + start.width - width : start.x, y: handle.includes("n") ? start.y + start.height - height : start.y, width, height }, lines: [guide] };
    distance = Math.abs(correction);
  }
  return best;
}
export function toLocal(
  client: Point,
  parent: Rect,
  scroll: Point,
  border: Point,
  scale: Point,
): Point {
  return {
    x: (client.x - parent.x) / scale.x + scroll.x - border.x,
    y: (client.y - parent.y) / scale.y + scroll.y - border.y,
  };
}

/** 所有候选在同一可行域中求解，吸附后仍须符合画布、比例及尺寸约束。 */
export function solveGeometry(start: Rect, delta: Point, handle: Handle, limits: Limits, bounds: Rect, targets: Guide[], tolerance: number, ratio=0, snapEnabled=true): {rect:Rect;lines:Guide[]} {
 bounds={x:Math.min(bounds.x,start.x),y:Math.min(bounds.y,start.y),width:Math.max(bounds.x+bounds.width,start.x+start.width)-Math.min(bounds.x,start.x),height:Math.max(bounds.y+bounds.height,start.y+start.height)-Math.min(bounds.y,start.y)};
 const right=bounds.x+bounds.width,bottom=bounds.y+bounds.height;
 const west=handle.includes('w'),north=handle.includes('n');
 const constrained={...limits};
 if(handle!=='move'){
 // 画布可向下扩展以恢复高于视口的元素，但不能向上拉出可见范围。
 // bounds 已包含存量越界部分，允许逐步拖回而不强制跳到原点。
 constrained.maxWidth=Math.min(limits.maxWidth,west?start.x+start.width-bounds.x:right-start.x);
 if(north)constrained.maxHeight=Math.min(limits.maxHeight,start.y+start.height-bounds.y);
 if(constrained.maxWidth<limits.minWidth||constrained.maxHeight<limits.minHeight)return {rect:{...start},lines:[]};
 }
 let rect=resize(start,delta,handle,constrained,ratio);
 const fit=(r:Rect)=>r.x>=bounds.x-.001&&r.y>=bounds.y-.001&&r.x+r.width<=right+.001&&r.y+r.height<=bottom+.001;
 if(handle==='move'){
 // 超大存量保尺寸，移动不增加各边越界量。
 const minX=Math.min(bounds.x,start.x),maxX=Math.max(right-start.width,start.x);
 const minY=Math.min(bounds.y,start.y),maxY=Math.max(bottom-start.height,start.y);
 rect.x=Math.max(minX,Math.min(maxX,rect.x));rect.y=Math.max(minY,Math.min(maxY,rect.y));
 if(start.width<=bounds.width)rect.x=Math.max(bounds.x,Math.min(right-start.width,rect.x));
 if(start.height<=bounds.height)rect.y=Math.max(bounds.y,Math.min(bottom-start.height,rect.y));
 }
 if(!snapEnabled)return {rect,lines:[]};
 const snapped=snapResize(start,rect,handle,targets,tolerance,constrained,ratio);
 return fit(snapped.rect)?snapped:{rect,lines:[]};
}
