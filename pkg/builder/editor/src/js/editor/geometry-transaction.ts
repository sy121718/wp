import type { ComponentNode, EditorDocument } from "./contracts.ts";
import type { Device, EditorInstance } from "./instance.ts";
import { alignKeyOf, alignFromChildren } from "./catalog.js";
import { MAX_NEST_DEPTH, override } from "./geometry.js";
// 提交校验和重置操作共用同一组几何字段。
export const geometryFields: readonly string[] = [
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
  "aspectRatio",
];
const allowedGeometryFields = new Set(geometryFields);

export interface GeometryCommit {
  id: string;
  device: Device;
  parentId: string;
  values: Record<string, string>;
  containers?: Array<{ id: string; values: Record<string, string> }>;
  gridTracks?: { id: string; device: Device; value: string };
}
interface Located {
  node: ComponentNode;
  parent: ComponentNode | null;
  siblings: ComponentNode[];
  index: number;
  depth: number;
  locked: boolean;
}
function locate(
  list: ComponentNode[],
  id: string,
  parent: ComponentNode | null = null,
  depth = 1,
  locked = false,
): Located | null {
  for (let i = 0; i < list.length; i++) {
    const node = list[i],
      guard = locked || !!node.locked || node.type === "core.layoutslot";
    if (node.id === id)
      return { node, parent, siblings: list, index: i, depth, locked: guard };
    const found = locate(node.children || [], id, node, depth + 1, guard);
    if (found) return found;
  }
  return null;
}
function height(n: ComponentNode): number {
  return 1 + Math.max(0, ...(n.children || []).map(height));
}
function contains(n: ComponentNode, id: string): boolean {
  return n.id === id || (n.children || []).some((c) => contains(c, id));
}
function synchronize(
  parent: ComponentNode | null,
  action: { op: "insert" | "remove"; index: number },
): boolean {
  if (!parent) return true;
  const key = alignKeyOf(parent.type);
  if (!key) return true;
  const props = parent.props || {};
  const next = alignFromChildren(
    parent.type,
    props[key],
    parent.children,
    action,
  );
  if (!next) return false;
  parent.props = { ...props, [next.key]: next.list };
  return true;
}
export function prepareGeometry(
  doc: EditorDocument,
  commit: GeometryCommit,
): EditorDocument | null {
  const next = structuredClone(doc),
    source = locate(next.root, commit.id);
  if (!source || source.locked || source.node.type === "core.layoutslot")
    return null;
  const currentParent = source.parent?.id || "";
  if (commit.parentId !== currentParent) {
    const target = commit.parentId ? locate(next.root, commit.parentId) : null;
    if (
      commit.parentId &&
      (!target ||
        target.locked ||
        (target.node.type !== "core.container" &&
          !alignKeyOf(target.node.type)) ||
        contains(source.node, commit.parentId))
    )
      return null;
    if ((target?.depth || 0) + height(source.node) > MAX_NEST_DEPTH) return null;
    source.siblings.splice(source.index, 1);
    if (!synchronize(source.parent, { op: "remove", index: source.index }))
      return null;
    const dest = target
      ? target.node.children || (target.node.children = [])
      : next.root;
    const index = dest.length;
    dest.push(source.node);
    if (!synchronize(target?.node || null, { op: "insert", index }))
      return null;
  }
  const props = source.node.props || (source.node.props = {});
  const advanced = { ...((props.advanced as Record<string, unknown>) || {}) };
  for (const [key, value] of Object.entries(commit.values)) {
    if (!allowedGeometryFields.has(key) || typeof value !== "string" || value.length > 32)
      return null;
    advanced[key] = override(advanced[key], commit.device, value);
  }
  props.advanced = advanced;
  for (const adjustment of commit.containers || []) {
    const container = locate(next.root, adjustment.id);
    if (
      !container ||
      container.locked ||
      container.node.id === source.node.id ||
      ![currentParent, commit.parentId].includes(adjustment.id)
    )
      return null;
    const props = container.node.props || (container.node.props = {});
    const geometry = { ...((props.advanced as Record<string, unknown>) || {}) };
    for (const [key, value] of Object.entries(adjustment.values)) {
      if (!allowedGeometryFields.has(key) || typeof value !== "string" || value.length > 32) return null;
      geometry[key] = override(geometry[key], commit.device, value);
    }
    props.advanced = geometry;
  }
  if (commit.gridTracks) {
    const gt = commit.gridTracks;
    const container = locate(next.root, gt.id);
    if (
      !container ||
      container.locked ||
      container.node.type !== "core.container" ||
      gt.id !== (commit.parentId || currentParent) ||
      typeof gt.value !== "string" ||
      gt.value.length === 0 ||
      gt.value.length > 240
    )
      return null;
    const props = container.node.props || (container.node.props = {});
    const layout = { ...((props.layout as Record<string, unknown>) || {}) };
    const grid = { ...((layout.grid as Record<string, unknown>) || {}) };
    grid.tracks = override(grid.tracks, gt.device, gt.value);
    layout.grid = grid;
    props.layout = layout;
  }
  return next;
}
export function commitGeometry(
  self: EditorInstance,
  commit: GeometryCommit,
  expected: EditorDocument,
  present = true,
): boolean {
  if (self.doc !== expected || self.device !== commit.device) return false;
  const next = prepareGeometry(self.doc, commit);
  if (!next || JSON.stringify(next) === JSON.stringify(self.doc)) return false;
  self.snapshot();
  self.doc = next;
  self.saveState = "dirty";
  self.backupDoc();
  self.renderTree();
  self.syncInspector();
  if (present) self.patchCanvas(commit.id);
  self.renderUI();
  return true;
}
