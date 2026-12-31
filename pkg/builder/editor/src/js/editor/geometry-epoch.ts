import type { EditorInstance } from "./instance.ts";

const epochs = new WeakMap<object, number>();
export function geometryEpoch(self: object): number {
  return epochs.get(self) || 0;
}
export function invalidateGeometry(self: object): number {
  const n = geometryEpoch(self) + 1;
  epochs.set(self, n);
  return n;
}

// 几何校验在候选文档上运行，校验令牌独立于下方已提交文档的画布回写序号。

type PatchState = Pick<EditorInstance, "_patchSeq" | "_geometryPendingPatch" | "_canvasPatches">;

function nextEpoch(self: PatchState): number {
  return self._patchSeq = (self._patchSeq || 0) + 1;
}

// 整页、设备、撤销与手势切换是画布边界。旧 Promise 只能持有已失效的序号。
export function invalidateCanvas(self: PatchState): number {
  self._canvasPatches?.clear();
  self._geometryPendingPatch = undefined;
  return nextEpoch(self);
}

export function beginGeometryPresentation(self: PatchState): number {
  const epoch = invalidateCanvas(self);
  self._geometryPendingPatch = epoch;
  return epoch;
}

// 单调序号全实例唯一，按节点保存仍可落地的序号，互不覆盖兄弟节点。
export function beginNodePatch(self: PatchState, id: string): number {
  const epoch = nextEpoch(self);
  (self._canvasPatches ??= new Map()).set(id, epoch);
  self._geometryPendingPatch = epoch;
  return epoch;
}

export function finishNodePatch(self: PatchState, id: string, epoch: number): boolean {
  const active = self._canvasPatches;
  if (active?.get(id) !== epoch) return false;
  active.delete(id);
  self._geometryPendingPatch = active.values().next().value;
  return true;
}
