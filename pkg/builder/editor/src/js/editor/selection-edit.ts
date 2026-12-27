import type { ComponentNode, EditorDocument } from './contracts.ts';
import type { EditorInstance } from './instance.ts';
import { alignKeyOf } from './catalog.js';
import { contains, height, locate, synchronize } from './geometry-transaction.js';
import { MAX_NEST_DEPTH } from './geometry.js';
import { reclaimColumns } from './layout-edit.js';
import { wbText } from './i18n.js';

function reject(self: EditorInstance): void {
    self.feedback?.fail('layout', wbText('wbLayReject', '无法调整布局，请检查锁定、层级、定位或所选组件。'));
}

function locked(node: ComponentNode): boolean {
    return !!node.locked || node.type === 'core.layoutSlot' || !!node.children?.some(locked);
}

// 以文档顺序确定选区。父子同时入选时只搬运一次子树，任何一个锁定项都会阻止整批操作。
function roots(doc: EditorDocument, ids: string[]): ComponentNode[] {
    const selected = new Set(ids);
    const result: ComponentNode[] = [];
    function walk(list: ComponentNode[], blocked: boolean, included: boolean): boolean {
        for (const node of list) {
            const chosen = selected.delete(node.id);
            if (chosen && !included) {
                if (blocked || locked(node)) return false;
                result.push(node);
            }
            if (node.children && !walk(node.children, blocked || !!node.locked || node.type === 'core.layoutSlot', included || chosen)) return false;
        }
        return true;
    }
    return walk(doc.root, false, false) && !selected.size ? result : [];
}

function selection(self: EditorInstance, anchor = self.selectedId): string[] {
    return self.selectedIds?.includes(anchor) ? self.selectedIds : [anchor];
}

function commit(self: EditorInstance, next: EditorDocument, nodes: ComponentNode[], primary: string): void {
    if (next.root.some(node => height(node) > MAX_NEST_DEPTH)) return reject(self);
    if (JSON.stringify(next.root) === JSON.stringify(self.doc.root)) return;
    self.feedback?.clear('layout');
    self.snapshot();
    self.doc = next;
    self.selectedIds = nodes.map(n => n.id);
    self.selectedId = primary;
    self._pendingScrollNodeId = primary;
    self.saveState = 'dirty';
    self.backupDoc();
    self.invalidateInspector();
    self.renderTree();
    self.syncInspector();
    self.refreshCanvas();
    self.renderUI();
}

export function copySelection(self: EditorInstance, mode: 'copy' | 'cut'): void {
    if (!self.selectedId) return;
    const nodes = roots(self.doc, selection(self));
    if (!nodes.length) return reject(self);
    self.clipboard = {mode, nodes: structuredClone(nodes), primary: self.selectedId};
    self.copyStyle();
}

function insert(parent: ComponentNode | null, siblings: ComponentNode[], index: number, nodes: ComponentNode[]): boolean {
    for (const node of nodes) {
        siblings.splice(index, 0, node);
        if (!synchronize(parent, {op: 'insert', index})) return false;
        index++;
    }
    return true;
}

// 全部副本共用一次 ID 和入口映射，选区内部的触发器、锚点与弹窗跟随副本，外部引用保持不变。
function copies(self: EditorInstance, nodes: ComponentNode[]): ComponentNode[] {
    const items = nodes.map(node => self.deepCopyStripMeta(node));
    self.prepareInsertedNodes(items);
    return items;
}

export function duplicateSelection(self: EditorInstance): void {
    if (self.busy || self.immersive || !self.selectedId) return;
    const next = structuredClone(self.doc);
    const nodes = roots(next, selection(self));
    if (!nodes.length) return reject(self);
    const items = copies(self, nodes);
    // 跨父级多选按原容器分别插到该组选区之后，保留未选中项的相对位置。
    const groups = new Map<ComponentNode[], {parent: ComponentNode | null; index: number; items: ComponentNode[]}>();
    nodes.forEach((node,i) => {
        const at = locate(next.root, node.id)!;
        const group = groups.get(at.siblings) || {parent: at.parent, index: 0, items: []};
        group.index = at.index + 1;
        group.items.push(items[i]);
        groups.set(at.siblings, group);
    });
    for (const [siblings, group] of groups) {
        if (!insert(group.parent, siblings, group.index, group.items)) return reject(self);
    }
    const primary = nodes.findIndex(node => contains(node, self.selectedId));
    commit(self, next, items, items[primary].id);
}

export function pasteSelection(self: EditorInstance, target: string, after: boolean): void {
    const clip = self.clipboard;
    if (!clip || self.busy || self.immersive) return;
    const next = structuredClone(self.doc);
    const moving = clip.mode === 'cut';
    const nodes = moving ? roots(next, clip.nodes.map(n => n.id)) : clip.nodes;
    if (!nodes.length || nodes.length !== clip.nodes.length || (moving && nodes.some(n => contains(n, target)))) return reject(self);
    const items = moving ? nodes : copies(self, nodes);
    const sources = new Set<ComponentNode>();
    const entries = new Map<ComponentNode, {type: string; value: unknown}>();
    // 剪切重新验证当前树，直接移动原节点，保持未选中组件指向它们的引用。
    if (moving) {
        for (const node of nodes) {
            const at = locate(next.root, node.id)!;
            if (at.parent) {
                sources.add(at.parent);
                const list = at.parent.props?.[alignKeyOf(at.parent.type)];
                if (Array.isArray(list)) entries.set(node, {type: at.parent.type, value: list[at.index]});
            }
            at.siblings.splice(at.index, 1);
            if (!synchronize(at.parent, {op: 'remove', index: at.index})) return reject(self);
        }
    }
    const at = target ? locate(next.root, target) : null;
    if (((target || after) && !at) || at?.locked) return reject(self);
    const parent = at ? (after ? at.parent : at.node) : null;
    if (parent && !self.isInsideTarget(parent)) return reject(self);
    const siblings = parent ? (parent.children ??= []) : next.root;
    const index = after ? at!.index + 1 : siblings.length;
    if (!insert(parent, siblings, index, items)) return reject(self);
    if (parent && entries.size) {
        const list = parent.props?.[alignKeyOf(parent.type)];
        if (Array.isArray(list)) items.forEach((node,i) => {
            const entry = entries.get(node);
            if (entry?.type === parent.type) list[index + i] = entry.value;
        });
    }
    for (const source of sources) if (source !== parent) reclaimColumns(next, source, self.device);
    if (next.root.some(node => height(node) > MAX_NEST_DEPTH)) return reject(self);
    if (moving) self.clipboard = null;
    const primary = nodes.findIndex(node => contains(node, clip.primary));
    commit(self, next, items, items[primary < 0 ? 0 : primary].id);
}

export function moveSelection(self: EditorInstance, anchor: string, direction: number): void {
    if (self.busy || self.immersive || Math.abs(direction) !== 1) return;
    const next = structuredClone(self.doc);
    const nodes = roots(next, selection(self, anchor));
    if (!nodes.length) return reject(self);
    const selected = new Set(nodes);
    // 下移从最后一项开始，上移反之。只与未选中的相邻项交换，边界处不反转相对顺序。
    for (const node of direction > 0 ? [...nodes].reverse() : nodes) {
        const at = locate(next.root, node.id)!;
        const to = at.index + direction;
        const neighbor = at.siblings[to];
        if (!neighbor || selected.has(neighbor)) continue;
        if (locked(neighbor)) return reject(self);
        at.siblings[at.index] = neighbor;
        at.siblings[to] = node;
        if (!synchronize(at.parent, {op: 'move', index: at.index, to})) return reject(self);
    }
    const primary = nodes.find(n => contains(n, self.selectedId)) || nodes[0];
    commit(self, next, nodes, primary.id);
}
