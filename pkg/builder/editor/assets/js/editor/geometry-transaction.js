// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
import { alignKeyOf, alignFromChildren } from "./catalog.js";
import { override } from "./geometry.js";
function locate(list, id, parent = null, depth = 1, locked = false) {
  for (let i = 0; i < list.length; i++) {
    const node = list[i], guard = locked || !!node.locked || node.type === "core.layoutslot";
    if (node.id === id)
      return { node, parent, siblings: list, index: i, depth, locked: guard };
    const found = locate(node.children || [], id, node, depth + 1, guard);
    if (found) return found;
  }
  return null;
}
function height(n) {
  return 1 + Math.max(0, ...(n.children || []).map(height));
}
function contains(n, id) {
  return n.id === id || (n.children || []).some((c) => contains(c, id));
}
function synchronize(parent, action) {
  if (!parent) return true;
  const key = alignKeyOf(parent.type);
  if (!key) return true;
  const props = parent.props || {};
  const next = alignFromChildren(
    parent.type,
    props[key],
    parent.children,
    action
  );
  if (!next) return false;
  parent.props = { ...props, [next.key]: next.list };
  return true;
}
function prepareGeometry(doc, commit) {
  const next = structuredClone(doc), source = locate(next.root, commit.id);
  if (!source || source.locked || source.node.type === "core.layoutslot")
    return null;
  const currentParent = source.parent?.id || "";
  if (commit.parentId !== currentParent) {
    const target = commit.parentId ? locate(next.root, commit.parentId) : null;
    if (commit.parentId && (!target || target.locked || target.node.type !== "core.container" && !alignKeyOf(target.node.type) || contains(source.node, commit.parentId)))
      return null;
    if ((target?.depth || 0) + height(source.node) > 10) return null;
    source.siblings.splice(source.index, 1);
    if (!synchronize(source.parent, { op: "remove", index: source.index }))
      return null;
    const dest = target ? target.node.children || (target.node.children = []) : next.root;
    const index = dest.length;
    dest.push(source.node);
    if (!synchronize(target?.node || null, { op: "insert", index }))
      return null;
  }
  const props = source.node.props || (source.node.props = {});
  const advanced = { ...props.advanced || {} };
  const allowed = /* @__PURE__ */ new Set([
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
  ]);
  for (const [key, value] of Object.entries(commit.values)) {
    if (!allowed.has(key) || typeof value !== "string" || value.length > 32)
      return null;
    advanced[key] = override(advanced[key], commit.device, value);
  }
  props.advanced = advanced;
  for (const adjustment of commit.containers || []) {
    const container = locate(next.root, adjustment.id);
    if (!container || container.locked || container.node.id === source.node.id || ![currentParent, commit.parentId].includes(adjustment.id))
      return null;
    const props2 = container.node.props || (container.node.props = {});
    const geometry = { ...props2.advanced || {} };
    for (const [key, value] of Object.entries(adjustment.values)) {
      if (!allowed.has(key) || typeof value !== "string" || value.length > 32) return null;
      geometry[key] = override(geometry[key], commit.device, value);
    }
    props2.advanced = geometry;
  }
  return next;
}
function commitGeometry(self, commit, expected, present = true) {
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
export {
  commitGeometry,
  prepareGeometry
};
