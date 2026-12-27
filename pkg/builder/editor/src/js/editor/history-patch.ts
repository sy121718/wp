import type { EditorDocument } from './contracts.ts';

/** 单个节点的增量补丁：节点自身浅属性 + 直接子节点 ID 列表，不复制整棵祖先子树。 */
export interface NodePatch {
    nodeId: string;
    beforePatch: string | null;
    afterPatch: string | null;
    childrenBefore?: string[];
    childrenAfter?: string[];
    /** 该补丁改到的字段路径（如 props.text），仅用于 500ms 内同字段合并。 */
    fields?: string[];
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
    /** 提交时间戳（毫秒），用于同节点同字段连续编辑合并。 */
    at?: number;
    /** 是否包含结构变化（增删节点、children/根顺序或顶层设置变化）。 */
    structural?: boolean;
}

type AnyNode = { id?: string; children?: AnyNode[]; [key: string]: unknown };
type Shallow = Record<string, unknown>;

/**
 * 快照捕获结果：按节点保存浅属性深拷贝与 children ID 列表，不整文档序列化。
 * 快照之后对 this.doc 的任何就地修改都不会污染这里保存的基线。
 */
export interface DocumentCapture {
    nodes: Map<string, Shallow>;
    children: Map<string, string[]>;
    root: string[];
    extra: Record<string, unknown>;
}

function clonePlain<T>(value: T): T {
    if (value === null || typeof value !== 'object') return value;
    if (Array.isArray(value)) return value.map((item) => clonePlain(item)) as unknown as T;
    const out: Record<string, unknown> = {};
    for (const key of Object.keys(value as Record<string, unknown>)) {
        out[key] = clonePlain((value as Record<string, unknown>)[key]);
    }
    return out as T;
}

function deepEqual(a: unknown, b: unknown): boolean {
    if (a === b) return true;
    if (a === null || b === null || typeof a !== 'object' || typeof b !== 'object') return false;
    if (Array.isArray(a) !== Array.isArray(b)) return false;
    if (Array.isArray(a)) {
        const bArr = b as unknown[];
        if (a.length !== bArr.length) return false;
        for (let i = 0; i < a.length; i++) if (!deepEqual(a[i], bArr[i])) return false;
        return true;
    }
    const aRec = a as Record<string, unknown>, bRec = b as Record<string, unknown>;
    const aKeys = Object.keys(aRec), bKeys = Object.keys(bRec);
    if (aKeys.length !== bKeys.length) return false;
    for (const key of aKeys) {
        if (!(key in bRec) || !deepEqual(aRec[key], bRec[key])) return false;
    }
    return true;
}

function shallowOf(node: AnyNode): Shallow {
    const out: Shallow = {};
    for (const key of Object.keys(node)) {
        if (key !== 'children') out[key] = clonePlain((node as Shallow)[key]);
    }
    return out;
}

function childIdsOf(node: AnyNode): string[] {
    return (node.children || []).map((c) => String(c?.id || '')).filter(Boolean);
}

function walkNodes(list: AnyNode[] | undefined, visit: (node: AnyNode, parentId: string | null) => void, parentId: string | null = null): void {
    (list || []).forEach((node) => {
        if (!node || typeof node.id !== 'string') return;
        visit(node, parentId);
        walkNodes(node.children, visit, node.id);
    });
}

/** captureDocument 抓取当前文档的轻量基线：逐节点浅拷贝，避免整文档 JSON.stringify。 */
export function captureDocument(doc: EditorDocument): DocumentCapture {
    const nodes = new Map<string, Shallow>();
    const children = new Map<string, string[]>();
    const root: string[] = [];
    walkNodes(doc.root as AnyNode[], (node, parentId) => {
        const id = String(node.id);
        nodes.set(id, shallowOf(node));
        if (Array.isArray(node.children)) children.set(id, childIdsOf(node));
        if (parentId === null) root.push(id);
    });
    const extra: Record<string, unknown> = {};
    const docRec = doc as unknown as Record<string, unknown>;
    for (const key of Object.keys(docRec)) {
        if (key !== 'root') extra[key] = clonePlain(docRec[key]);
    }
    return { nodes, children, root, extra };
}

/** changedPaths 找出两个浅属性对象的叶子差异路径；用于判断「同一字段」。 */
function changedPaths(a: unknown, b: unknown, prefix: string, out: string[]): void {
    if (deepEqual(a, b)) return;
    const aObj = a !== null && typeof a === 'object' && !Array.isArray(a);
    const bObj = b !== null && typeof b === 'object' && !Array.isArray(b);
    if (aObj && bObj) {
        const aRec = a as Record<string, unknown>, bRec = b as Record<string, unknown>;
        const keys = new Set([...Object.keys(aRec), ...Object.keys(bRec)]);
        for (const key of keys) changedPaths(aRec[key], bRec[key], prefix ? prefix + '.' + key : key, out);
        return;
    }
    out.push(prefix);
}

/** fieldsOf 返回补丁改动的叶子字段路径列表。 */
export function patchFields(patch: NodePatch): string[] {
    if (patch.fields) return patch.fields;
    if (patch.beforePatch === null || patch.afterPatch === null) return ['$node'];
    const before = JSON.parse(patch.beforePatch) as Shallow;
    const after = JSON.parse(patch.afterPatch) as Shallow;
    const out: string[] = [];
    changedPaths(before, after, '', out);
    return out.sort();
}

function indexAfter(doc: EditorDocument): { nodes: Map<string, AnyNode>; children: Map<string, string[]>; root: string[] } {
    const nodes = new Map<string, AnyNode>();
    const children = new Map<string, string[]>();
    const root: string[] = [];
    walkNodes(doc.root as AnyNode[], (node, parentId) => {
        const id = String(node.id);
        nodes.set(id, node);
        if (Array.isArray(node.children)) children.set(id, childIdsOf(node));
        if (parentId === null) root.push(id);
    });
    return { nodes, children, root };
}

function listEqual(a: string[], b: string[]): boolean {
    return a.length === b.length && a.every((id, i) => id === b[i]);
}

/** makeHistoryStepFromCapture 用快照基线与当前文档生成增量步骤，只序列化脏节点。 */
export function makeHistoryStepFromCapture(capture: DocumentCapture | null, after: EditorDocument): HistoryStep | null {
    if (!capture) return makeHistoryStep(after, after);
    const b = indexAfter(after);
    const ids = new Set([...capture.nodes.keys(), ...b.nodes.keys()]);
    const changes: NodePatch[] = [];
    let structural = false;
    for (const id of ids) {
        const beforeSh = capture.nodes.get(id);
        const afterNode = b.nodes.get(id);
        const afterSh = afterNode ? shallowOf(afterNode) : null;
        const beforeCh = capture.children.get(id);
        const afterCh = b.children.get(id);
        const hasBefore = beforeSh !== undefined, hasAfter = afterSh !== null;
        const shallowChanged = !deepEqual(beforeSh, afterSh);
        // 区分从未声明的 children 与显式空数组，撤销首次插入时原样恢复文档。
        const childrenChanged = beforeCh && afterCh ? !listEqual(beforeCh, afterCh) : beforeCh !== afterCh;
        if (!shallowChanged && !childrenChanged) continue;
        if (!hasBefore || !hasAfter) {
            structural = true;
            changes.push({
                nodeId: id,
                beforePatch: hasBefore ? JSON.stringify(beforeSh) : null,
                afterPatch: hasAfter ? JSON.stringify(afterSh) : null,
                ...(beforeCh ? { childrenBefore: beforeCh } : {}),
                ...(afterCh ? { childrenAfter: afterCh } : {}),
                fields: ['$node'],
            });
            continue;
        }
        if (childrenChanged) structural = true;
        const fields: string[] = [];
        if (shallowChanged) changedPaths(beforeSh, afterSh, '', fields);
        fields.sort();
        changes.push({
            nodeId: id,
            beforePatch: JSON.stringify(beforeSh),
            afterPatch: JSON.stringify(afterSh),
            ...(childrenChanged ? { childrenBefore: beforeCh, childrenAfter: afterCh } : {}),
            fields,
        });
    }
    const docRec = after as unknown as Record<string, unknown>;
    const extraAfter: Record<string, unknown> = {};
    for (const key of Object.keys(docRec)) {
        if (key !== 'root') extraAfter[key] = clonePlain(docRec[key]);
    }
    const extraChanged = !deepEqual(capture.extra, extraAfter);
    const docBefore = extraChanged ? JSON.stringify(capture.extra) : undefined;
    const docAfter = extraChanged ? JSON.stringify(extraAfter) : undefined;
    if (extraChanged) structural = true;
    const rootChanged = !listEqual(capture.root, b.root);
    if (rootChanged) structural = true;
    const step: HistoryStep = {
        nodeId: changes.length ? changes[0].nodeId : '$doc',
        beforePatch: changes.length ? changes[0].beforePatch : (extraChanged ? docBefore! : JSON.stringify(capture.root)),
        afterPatch: changes.length ? changes[0].afterPatch : (extraChanged ? docAfter! : JSON.stringify(b.root)),
        changes,
        at: Date.now(),
        ...(structural ? { structural: true } : {}),
    };
    if (docBefore !== undefined && docAfter !== undefined) { step.docBefore = docBefore; step.docAfter = docAfter; }
    if (rootChanged) { step.rootBefore = capture.root; step.rootAfter = b.root; }
    if (!changes.length && !extraChanged && !rootChanged) return null;
    return step;
}

/** makeHistoryStep 按前后两份文档生成增量步骤；对外保持旧签名。 */
export function makeHistoryStep(before: EditorDocument, after: EditorDocument): HistoryStep | null {
    return makeHistoryStepFromCapture(captureDocument(before), after);
}

/** mergeHistoryStep 同节点、同字段、500ms 内的连续单字段编辑合并成一步。 */
export function mergeHistoryStep(prev: HistoryStep | null | undefined, next: HistoryStep, windowMs = 500): boolean {
    if (!prev || prev.nodeId === '$pending' || prev.nodeId === '$doc') return false;
    if (prev.structural || next.structural) return false;
    if (prev.docBefore !== undefined || next.docBefore !== undefined) return false;
    if (prev.rootBefore || next.rootBefore) return false;
    if (prev.changes.length !== 1 || next.changes.length !== 1) return false;
    const a = prev.changes[0], b = next.changes[0];
    if (a.nodeId !== b.nodeId) return false;
    if (a.childrenBefore || b.childrenBefore || a.childrenAfter || b.childrenAfter) return false;
    const fa = patchFields(a), fb = patchFields(b);
    if (fa.length !== 1 || fb.length !== 1 || fa[0] !== fb[0]) return false;
    const at = prev.at || 0;
    if (!at || Date.now() - at > windowMs) return false;
    a.afterPatch = b.afterPatch;
    a.fields = fb;
    delete a.childrenAfter;
    prev.afterPatch = b.afterPatch;
    prev.at = Date.now();
    return true;
}

function collectNodes(root: AnyNode[]): Map<string, AnyNode> {
    const map = new Map<string, AnyNode>();
    walkNodes(root, (node) => { map.set(String(node.id), node); });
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
    const next = clonePlain(doc) as EditorDocument;
    const rec = next as unknown as Record<string, unknown> & { root: AnyNode[] };

    if (step.docBefore !== undefined && step.docAfter !== undefined) {
        const wanted = JSON.parse(direction < 0 ? step.docBefore : step.docAfter) as Record<string, unknown>;
        const unwanted = JSON.parse(direction < 0 ? step.docAfter : step.docBefore) as Record<string, unknown>;
        Object.keys(unwanted).forEach((k) => { if (!(k in wanted)) delete rec[k]; });
        Object.keys(wanted).forEach((k) => { rec[k] = wanted[k]; });
    }

    const nodes = collectNodes(rec.root);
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
        nodes.set(patch.nodeId, created);
    }
    // 3) 按补丁里的 children 列表重建受影响父节点的直接子数组（顺序/归属一次到位）。
    for (const patch of step.changes) {
        if (!patch.childrenBefore && !patch.childrenAfter) continue;
        const listIds = direction < 0 ? patch.childrenBefore : patch.childrenAfter;
        const parent = nodes.get(patch.nodeId);
        if (!parent) continue;
        if (!listIds) { delete parent.children; continue; }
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
    let cur = clonePlain(current) as EditorDocument;
    for (let i = undoStack.length - 1; i >= 0; i--) {
        cur = applyHistoryStep(cur, undoStack[i], -1);
        out.unshift(clonePlain(cur) as EditorDocument);
    }
    out.push(clonePlain(current) as EditorDocument);
    return out;
}

/** replayStepOntoLatest 把本地编辑步骤重放到最新服务端文档上（冲突「重放我的修改」）。
 *  仅重放可定位的节点浅属性与 children 变更；目标节点在最新文档中不存在时跳过该节点。 */
export function replayStepOntoLatest(latest: EditorDocument, localDoc: EditorDocument, capture: DocumentCapture | null): EditorDocument {
    const step = makeHistoryStepFromCapture(capture, localDoc);
    if (!step) return clonePlain(latest) as EditorDocument;
    const next = clonePlain(latest) as EditorDocument;
    const rec = next as unknown as Record<string, unknown> & { root: AnyNode[] };
    if (step.docBefore !== undefined && step.docAfter !== undefined) {
        const extra = JSON.parse(step.docAfter) as Record<string, unknown>;
        Object.keys(extra).forEach((k) => { rec[k] = extra[k]; });
    }
    const nodes = collectNodes(rec.root);
    for (const patch of step.changes) {
        const after = patch.afterPatch;
        if (after === null) {
            const removeId = (list: AnyNode[]): void => {
                for (let i = list.length - 1; i >= 0; i--) {
                    const n = list[i];
                    if (n && n.id === patch.nodeId) { list.splice(i, 1); continue; }
                    if (n && n.children) removeId(n.children);
                }
            };
            removeId(rec.root);
            nodes.delete(patch.nodeId);
            continue;
        }
        const shallow = JSON.parse(after) as Shallow;
        const existing = nodes.get(patch.nodeId);
        if (existing) { replaceShallow(existing, shallow); continue; }
        if (patch.beforePatch === null) {
            const created: AnyNode = { ...shallow } as AnyNode;
            created.id = patch.nodeId;
            nodes.set(patch.nodeId, created);
            if (capture && capture.root.indexOf(patch.nodeId) !== -1) rec.root.push(created);
        }
    }
    // 保留尚未挂到父节点的新子树，重新扫描根列表会丢失它们。
    for (const patch of step.changes) {
        if (!patch.childrenBefore && !patch.childrenAfter) continue;
        const parent = nodes.get(patch.nodeId);
        if (!parent) continue;
        if (!patch.childrenAfter) { delete parent.children; continue; }
        parent.children = patch.childrenAfter.map((id) => nodes.get(id)).filter((n): n is AnyNode => !!n);
    }
    return next;
}
