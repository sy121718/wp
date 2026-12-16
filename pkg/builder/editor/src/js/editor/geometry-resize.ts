// 尺寸缩放：拖拽求解（吸附 + 比例 + 画布约束）与提交值推导。
import { effective, length, solveGeometry } from "./geometry.js";
import type { Handle, Guide, Limits, Point, Rect } from "./geometry.js";
import type { Device } from "./instance.ts";
import { snapToGrid } from "./geometry-snap.js";

export interface DragSolveInput {
  start: Rect;
  delta: Point;
  handle: Handle;
  limits: Limits;
  bounds: Rect;
  guides: Guide[];
  tolerance: number;
  ratio: number;
  snapEnabled: boolean;
  gridActive: boolean;
  gridStep: number;
  guideX: number[];
  guideY: number[];
  guideTolerance: number;
  tickTolerance: number;
}

export function solveDragRect(input: DragSolveInput): {
  rect: Rect;
  lines: Guide[];
  gridSnapped: boolean;
} {
  const snapped = solveGeometry(
    input.start,
    input.delta,
    input.handle,
    input.limits,
    input.bounds,
    input.guides,
    input.tolerance,
    input.ratio,
    input.snapEnabled,
  );
  let rect = snapped.rect;
  if (input.gridActive) {
    rect = snapToGrid(
      rect,
      input.handle,
      input.bounds,
      input.guideX,
      input.guideY,
      input.guideTolerance,
      input.tickTolerance,
      input.gridStep,
    );
  }
  return { rect, lines: snapped.lines, gridSnapped: input.gridActive };
}

export interface CommitValueInput {
  handle: Handle;
  originalPosition: string;
  position: "absolute" | "fixed";
  device: Device;
  rect: Rect;
  advanced: Record<string, unknown>;
  widthUnit: "auto" | "%" | "px";
  gridSnapped: boolean;
  targetChanged: boolean;
  basisWidth: number;
  basisHeight: number;
  targetWidth: number;
  targetHeight: number;
  definite: boolean;
  targetDefinite: boolean;
  marginX: number;
  marginY: number;
}

/** 把最终矩形推导成当前端的几何覆盖值（不修改节点）。 */
export function geometryCommitValues(input: CommitValueInput): Record<string, string> {
  const {
    handle,
    rect: r,
    advanced: adv,
    device,
    basisWidth: basisWidth,
    basisHeight: basisHeight,
    targetWidth: w,
    targetHeight: h,
  } = input;
  const xdir = effective(adv.offsetXDir, device) || "left",
    ydir = effective(adv.offsetYDir, device) || "top";
  const moves = handle === "move";
  const growsX = moves || handle.includes("e") || handle.includes("w");
  const growsY = moves || handle.includes("n") || handle.includes("s");
  const keepFlow =
    !moves &&
    (input.originalPosition === "static" || input.originalPosition === "relative");
  const values: Record<string, string> = {};
  if (!keepFlow) values.position = input.position;
  if (growsX && !keepFlow) {
    values.offsetXDir = xdir;
    values.offsetX = length(
      xdir === "right" ? w - r.x - r.width - input.marginX : r.x,
      effective(adv.offsetX, device),
      w,
    );
  }
  if (growsY && !keepFlow) {
    values.offsetYDir = ydir;
    values.offsetY = length(
      ydir === "bottom" ? h - r.y - r.height - input.marginY : r.y,
      effective(adv.offsetY, device),
      h,
      input.targetChanged ? input.targetDefinite : input.definite,
    );
  }
  if (handle !== "move" || input.targetChanged) {
    if (growsX)
      values.width = length(
        r.width,
        input.gridSnapped
          ? "px"
          : input.widthUnit === "auto"
            ? effective(adv.width, device) || "%"
            : input.widthUnit === "%"
              ? "%"
              : "px",
        w,
      );
    if (growsY)
      values.height = length(
        r.height,
        input.gridSnapped ? "px" : effective(adv.height, device),
        h,
        input.targetChanged ? input.targetDefinite : input.definite,
      );
  } else if (!effective(adv.width, device))
    values.width = length(r.width, input.widthUnit === "px" ? "px" : "%", w);
  return values;
}
