import type { EditorDocument } from './contracts.ts';

/** 单个节点的增量补丁：节点自身浅属性 + 直接子节点 ID 列表，不复制整棵祖先子树。 */
export interface NodePatch {
    nodeId: string;
    beforePatch: string | null;
    afterPatch: string | null;
    childrenBefore?: string[];
    childrenAfter?: string[];
}

/** 一步可撤销/重做事务。首变更提升为顶层字段，便于诊断。 */
export interface HistoryStep {
    nodeId: string;
    beforePatch: string | null;
    afterPatch: string | null;
    changes: NodePatch[];
    docBefore?: string;
    docAfter?: string;
    rootBefore?: string[];
    rootAfter?: string[];
}

type AnyNode = { id?: string; children?: AnyNode[]; [key: string]: unknown };
type Shallow = Record<string, unknown>;
type Indexed = {
    nodes: Map<string, AnyNode>;
    shallow: Map<string, Shallow>;
    children: Map<string, string[]>;
    parents: Map<string, string | null>;
};

function indexDoc(doc: EditorDocument): Indexed {
    const nodes = new Map<string, AnyNode>();
    const shallow = new Map<string, Shallow>();
    const children = new Map<string, string[]>();
    const parents = new Map<string, string | null>();
    const walk = (list: AnyNode[] | undefined, parentId: string | null): void => {
        (list || []).forEach((node) => {
            if (!node || typeof node.id !== 'string') return;
            nodes.set(node.id, node);
            parents.set(node.id, parentId);
            const sh: Shallow = { ...(node as unknown as Shallow) };
            delete sh.children;
            shallow.set(node.id, sh);
            const ids = (node.children || []).map((c) => String(c?.id || '')).filter(Boolean);
            children.set(node.id, ids);
            walk(node.children, node.id);
        });
    };
    walk(doc.root as AnyNode[], null);
    return { nodes, shallow, children, parents };
}

export function makeHistoryStep(before: EditorDocument, after: EditorDocument): HistoryStep | null {
    if (JSON.stringify(before) === JSON.stringify(after)) return null;
    const a = indexDoc(before), b = indexDoc(after);
    const ids = new Set([...a.nodes.keys(), ...b.nodes.keys()]);
    const changes: NodePatch[] = [];
    for (const id of ids) {
        const aSh = a.shallow.get(id), bSh = b.shallow.get(id);
        const aCh = a.children.get(id) || [], bCh = b.children.get(id) || [];
        const hasA = a.nodes.has(id), hasB = b.nodes.has(id);
        const shallowChanged = JSON.stringify(aSh) !== JSON.stringify(bSh);
        const childrenChanged = JSON.stringify(aCh) !== JSON.stringify(bCh);
        if (!shallowChanged && !childrenChanged) continue;
        if (!hasA || !hasB) {
            changes.push({
                nodeId: id,
                beforePatch: hasA && aSh ? JSON.stringify(aSh) : null,
                afterPatch: hasB && bSh ? JSON.stringify(bSh) : null,
                ...(aCh.length ? { childrenBefore: aCh } : {}),
                ...(bCh.length ? { childrenAfter: bCh } : {}),
            });
            continue;
        }
        changes.push({
            nodeId: id,
            beforePatch: JSON.stringify(aSh || {}),
            afterPatch: JSON.stringify(bSh || {}),
            ...(childrenChanged ? { childrenBefore: aCh, childrenAfter: bCh } : {}),
        });
    }
    const docA: Record<string, unknown> = { ...(before as unknown as Record<string, unknown>) };
    const docB: Record<string, unknown> = { ...(after as unknown as Record<string, unknown>) };
    delete docA.root; delete docB.root;
    const docBefore = JSON.stringify(docA), docAfter = JSON.stringify(docB);
    const rootBefore = (before.root || []).map((n) => String(n?.id || '')).filter(Boolean);
    const rootAfter = (after.root || []).map((n) => String(n?.id || '')).filter(Boolean);
    const rootChanged = JSON.stringify(rootBefore) !== JSON.stringify(rootAfter);
    const step: HistoryStep = {
        nodeId: changes.length ? changes[0].nodeId : '$doc',
        beforePatch: changes.length ? changes[0].beforePatch : (docBefore !== docAfter ? docBefore : JSON.stringify(rootBefore)),
        afterPatch: changes.length ? changes[0].afterPatch : (docBefore !== docAfter ? docAfter : JSON.stringify(rootAfter)),
        changes,
    };
    if (docBefore !== docAfter) { step.docBefore = docBefore; step.docAfter = docAfter; }
    if (rootChanged) { step.rootBefore = rootBefore; step.rootAfter = rootAfter; }
    if (!changes.length && docBefore === docAfter && !rootChanged) return null;
    return step;
}

function collectNodes(root: AnyNode[]): Map<string, AnyNode> {
    const map = new Map<string, AnyNode>();
    const walk = (list: AnyNode[] | undefined): void => {
        (list || []).forEach((n) => {
            if (!n || typeof n.id !== 'string') return;
            map.set(n.id, n);
            walk(n.children);
        });
    };
    walk(root);
    return map;
}

function replaceShallow(node: AnyNode, shallow: Shallow): void {
    const oldChildren = node.children;
    Object.keys(node).forEach((k) => { if (k !== 'children') delete (node as Shallow)[k]; });
    Object.assign(node as Shallow, shallow);
    if (oldChildren && oldChildren.length) node.children = oldChildren;
}

/** 应用一步补丁；direction=-1 撤销，1 重做。返回新文档。 */
export function applyHistoryStep(doc: EditorDocument, step: HistoryStep, direction: 1 | -1): EditorDocument {
    const next = JSON.parse(JSON.stringify(doc)) as EditorDocument;
    const rec = next as unknown as Record<string, unknown> & { root: AnyNode[] };

    if (step.docBefore !== undefined && step.docAfter !== undefined) {
        const wanted = JSON.parse(direction < 0 ? step.docBefore : step.docAfter) as Record<string, unknown>;
        const unwanted = JSON.parse(direction < 0 ? step.docAfter : step.docBefore) as Record<string, unknown>;
        Object.keys(unwanted).forEach((k) => { if (!(k in wanted)) delete rec[k]; });
        Object.keys(wanted).forEach((k) => { rec[k] = wanted[k]; });
    }

    let nodes = collectNodes(rec.root);
    // 1) 先移除目标不存在的节点（保留子树对象在 map 里直到重建 children）。
    for (const patch of step.changes) {
        const target = direction < 0 ? patch.beforePatch : patch.afterPatch;
        if (target !== null) continue;
        const removeId = (list: AnyNode[]): void => {
            for (let i = list.length - 1; i >= 0; i--) {
                const n = list[i];
                if (n && n.id === patch.nodeId) { list.splice(i, 1); continue; }
                if (n && n.children) removeId(n.children);
            }
        };
        removeId(rec.root);
        nodes.delete(patch.nodeId);
    }
    // 2) 更新已有节点浅属性 / 新建节点（children 稍后按列表重建）。
    for (const patch of step.changes) {
        const target = direction < 0 ? patch.beforePatch : patch.afterPatch;
        if (target === null) continue;
        const shallow = JSON.parse(target) as Shallow;
        const existing = nodes.get(patch.nodeId);
        if (existing) { replaceShallow(existing, shallow); continue; }
        const created: AnyNode = { ...shallow } as AnyNode;
        created.id = patch.nodeId;
        created.children = [];
        nodes.set(patch.nodeId, created);
    }
    // 3) 按补丁里的 children 列表重建受影响父节点的直接子数组（顺序/归属一次到位）。
    for (const patch of step.changes) {
        if (!patch.childrenBefore && !patch.childrenAfter) continue;
        const listIds = direction < 0 ? patch.childrenBefore : patch.childrenAfter;
        if (!listIds) continue;
        const parent = nodes.get(patch.nodeId);
        if (!parent) continue;
        parent.children = listIds.map((id) => nodes.get(id)).filter((n): n is AnyNode => !!n);
    }
    // 4) 根列表结构变化时按 ID 顺序重建根数组。
    if (step.rootBefore && step.rootAfter) {
        const order = direction < 0 ? step.rootBefore : step.rootAfter;
        rec.root = order.map((id) => nodes.get(id)).filter((n): n is AnyNode => !!n);
    }
    return next;
}

/** 从当前文档沿 undo 栈逆向重建历史快照（几何日志 rebase 用）。 */
export function historyChain(current: EditorDocument, undoStack: HistoryStep[]): EditorDocument[] {
    const out: EditorDocument[] = [];
    let cur = JSON.parse(JSON.stringify(current)) as EditorDocument;
    for (let i = undoStack.length - 1; i >= 0; i--) {
        cur = applyHistoryStep(cur, undoStack[i], -1);
        out.unshift(JSON.parse(JSON.stringify(cur)) as EditorDocument);
    }
    out.push(JSON.parse(JSON.stringify(current)) as EditorDocument);
    return out;
}
