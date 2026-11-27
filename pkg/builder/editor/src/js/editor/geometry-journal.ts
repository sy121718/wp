import type { EditorDocument } from "./contracts.js";
import type { EditorInstance } from "./instance.js";
export type GeometryOperation = (doc: EditorDocument) => EditorDocument | null;
export interface JournalHooks {
  validate(
    before: EditorDocument,
    after: EditorDocument,
  ): Promise<void | { doc: EditorDocument; notice: string }>;
  present(): void;
  rollback?(): void;
  cancel(): void;
}
interface Entry {
  apply: GeometryOperation;
  before: EditorDocument;
  after: EditorDocument;
  valid: boolean;
  hooks?: JournalHooks;
}
interface Journal {
  generation: number;
  entries: Entry[];
  base: EditorDocument;
  history: string[];
  tail: Promise<void>;
  running: boolean;
  error: boolean;
  own: boolean;
  hooks: JournalHooks;
}
const journals = new WeakMap<object, Journal>();
const clone = (doc: EditorDocument) => structuredClone(doc);
const same = (a: EditorDocument, b: EditorDocument) =>
  JSON.stringify(a) === JSON.stringify(b);
function current(j: Journal): EditorDocument {
  return j.entries.at(-1)?.after || j.base;
}
function rebuildHistory(self: EditorInstance, j: Journal): void {
  self.undoStack = [
    ...j.history,
    ...j.entries.map((e) => JSON.stringify(e.before)),
  ].slice(-100);
  self.redoStack = [];
}
function notify(self: EditorInstance): void {
  self.saveState = "dirty";
  self.backupDoc();
  self.renderTree();
  self.syncInspector();
  self.renderUI();
}
/** 非几何编辑按节点 ID 和叶子差异记录，重放时不覆盖其它节点或响应式端。 */
export function difference(
  before: EditorDocument,
  after: EditorDocument,
): GeometryOperation {
  const changes: Array<{
    id?: string;
    path: string[];
    value: unknown;
    remove: boolean;
  }> = [];
  const walk = (a: unknown, b: unknown, path: string[], id?: string) => {
    if (JSON.stringify(a) === JSON.stringify(b)) return;
    if (
      b &&
      typeof b === "object" &&
      !Array.isArray(b) &&
      (!a || (typeof a === "object" && !Array.isArray(a)))
    ) {
      for (const key of new Set([...Object.keys(a || {}), ...Object.keys(b)]))
        walk(
          ((a || {}) as Record<string, unknown>)[key],
          (b as Record<string, unknown>)[key],
          [...path, key],
          id,
        );
    } else
      changes.push({
        id,
        path,
        value: structuredClone(b),
        remove: b === undefined,
      });
  };
  const nodes = (doc: EditorDocument) => {
    const out = new Map<string, any>();
    const visit = (list: any[]) =>
      list.forEach((n) => {
        out.set(n.id, n);
        visit(n.children || []);
      });
    visit(doc.root);
    return out;
  };
  const old = nodes(before),
    next = nodes(after);
  const rootOrder = after.root.map((n) => n.id),
    rootChanged =
      JSON.stringify(before.root.map((n) => n.id)) !==
      JSON.stringify(rootOrder);
  if (old.size !== next.size || [...old.keys()].some((id) => !next.has(id)))
    return (doc) => (same(doc, before) ? clone(after) : null);
  for (const [id, n] of next) {
    const a = { ...old.get(id) },
      b = { ...n };
    delete a.children;
    delete b.children;
    walk(a, b, [], id);
    if (
      JSON.stringify((old.get(id).children || []).map((c: any) => c.id)) !==
      JSON.stringify((n.children || []).map((c: any) => c.id))
    )
      return (doc) => (same(doc, before) ? clone(after) : null);
  }
  for (const key of Object.keys(after).filter((k) => k !== "root"))
    walk((before as any)[key], (after as any)[key], [key]);
  return (doc) => {
    const result = clone(doc),
      index = nodes(result);
    if (rootChanged) {
      const roots = new Map(result.root.map((n) => [n.id, n]));
      if (rootOrder.some((id) => !roots.has(id))) return null;
      result.root = [
        ...rootOrder.map((id) => roots.get(id)!),
        ...result.root.filter((n) => !rootOrder.includes(n.id)),
      ];
    }
    for (const c of changes) {
      let target: any = c.id ? index.get(c.id) : result;
      if (!target) return null;
      for (const key of c.path.slice(0, -1)) {
        if (!target[key] || typeof target[key] !== "object") target[key] = {};
        target = target[key];
      }
      const key = c.path.at(-1)!;
      if (c.remove) delete target[key];
      else target[key] = structuredClone(c.value);
    }
    return result;
  };
}
function absorb(self: EditorInstance, j: Journal): void {
  if (same(current(j), self.doc)) return;
  const before = clone(current(j)),
    after = clone(self.doc);
  j.entries.push({
    apply: difference(before, after),
    before,
    after,
    valid: false,
  });
  rebuildHistory(self, j);
}
function run(self: EditorInstance, j: Journal): void {
  if (j.running || !j.entries.some((entry) => !entry.valid)) return;
  j.running = true;
  const generation = j.generation;
  j.tail = (async () => {
    try {
      while (j.generation === generation) {
        absorb(self, j);
        const index = j.entries.findIndex((e) => !e.valid);
        if (index < 0) break;
        const e = j.entries[index];
        try {
          const outcome = await (e.hooks || j.hooks).validate(
            clone(e.before),
            clone(e.after),
          );
          if (j.generation !== generation) return;
          if (outcome && !same(outcome.doc, e.after)) {
            absorb(self, j);
            e.after = clone(outcome.doc);
            e.apply = difference(e.before, e.after);
            let seed = clone(e.after);
            for (let i = index + 1; i < j.entries.length;) {
              const item = j.entries[i],
                next = item.apply(seed);
              if (!next) {
                j.entries.splice(i, 1);
                continue;
              }
              item.before = clone(seed);
              item.after = clone(next);
              item.valid = false;
              seed = next;
              i++;
            }
            self.doc = clone(current(j));
            rebuildHistory(self, j);
            notify(self);
            j.hooks.present();
            self.notice = outcome.notice;
            self.renderUI();
          }
          e.valid = true;
          j.error = false;
          while (j.entries.length > 100 && j.entries[0].valid) {
            const first = j.entries.shift()!;
            j.base = clone(first.after);
            j.history = [...j.history, JSON.stringify(first.before)].slice(
              -100,
            );
          }
        } catch (error) {
          if (j.generation !== generation) return;
          if (!(error instanceof GeometryBoundaryError)) {
            j.error = true;
            self.notice =
              error instanceof Error ? error.message : "几何编译失败，请重试。";
            self.renderUI();
            return;
          }
          absorb(self, j);
          j.hooks.cancel();
          j.entries.splice(index, 1);
          let seed = index ? clone(j.entries[index - 1].after) : clone(j.base);
          for (let i = index; i < j.entries.length;) {
            const item = j.entries[i],
              next = item.apply(seed);
            if (!next) {
              j.entries.splice(i, 1);
              continue;
            }
            item.before = clone(seed);
            item.after = clone(next);
            item.valid = false;
            seed = next;
            i++;
          }
          self.doc = clone(current(j));
          rebuildHistory(self, j);
          notify(self);
          (j.hooks.rollback || j.hooks.present)();
          self.notice = error.message;
          self.renderUI();
        }
      }
    } finally {
      j.running = false;
    }
  })();
}
export class GeometryBoundaryError extends Error {}
export function initializeGeometryJournal(
  self: EditorInstance,
  hooks: JournalHooks,
): void {
  if (!journals.has(self))
    journals.set(self, {
      generation: 0,
      entries: [],
      base: clone(self.doc),
      history: [...self.undoStack],
      tail: Promise.resolve(),
      running: false,
      error: false,
      own: false,
      hooks,
    });
}
export function submitGeometry(
  self: EditorInstance,
  apply: GeometryOperation,
  hooks: JournalHooks,
): boolean {
  let j = journals.get(self);
  if (!j) {
    j = {
      generation: 0,
      entries: [],
      base: clone(self.doc),
      history: [...self.undoStack],
      tail: Promise.resolve(),
      running: false,
      error: false,
      own: false,
      hooks,
    };
    journals.set(self, j);
  }
  j.hooks = hooks;
  absorb(self, j);
  const before = clone(self.doc),
    after = apply(before);
  if (!after || same(before, after)) return false;
  j.own = true;
  try {
    self.snapshot();
  } finally {
    j.own = false;
  }
  self.doc = after;
  j.entries.push({ apply, before, after: clone(after), valid: false, hooks });
  rebuildHistory(self, j);
  notify(self);
  hooks.present();
  run(self, j);
  return true;
}
export function observeGeometrySnapshot(self: EditorInstance): void {
  const j = journals.get(self);
  if (!j || j.own) return;
  absorb(self, j);
  queueMicrotask(() => {
    if (journals.get(self) !== j) return;
    absorb(self, j);
    run(self, j);
  });
}
export function resetGeometryJournal(self: EditorInstance): void {
  const j = journals.get(self);
  if (j) j.generation++;
  journals.delete(self);
}
export function rebaseGeometryJournal(self: EditorInstance): void {
  const old = journals.get(self);
  if (!old) return;
  old.generation++;
  // 撤销/重做的真实快照是历史权威；截短的旧 entries 不再能描述 redo 分支。
  const snapshots = self.undoStack
    .slice(-100)
    .map((value) => JSON.parse(value) as EditorDocument);
  const chain = [...snapshots, clone(self.doc)];
  const verified = new Set([
    JSON.stringify(old.base),
    ...old.history,
    ...old.entries
      .filter((entry) => entry.valid)
      .map((entry) => JSON.stringify(entry.after)),
  ]);
  const entries: Entry[] = chain.slice(1).map((after, index) => {
    const before = chain[index];
    const previous = old.entries.find(
      (entry) => same(entry.before, before) && same(entry.after, after),
    );
    return {
      apply: previous?.apply || difference(before, after),
      before: clone(before),
      after: clone(after),
      valid: previous?.valid ?? verified.has(JSON.stringify(after)),
      hooks: previous?.hooks,
    };
  });
  const next: Journal = {
    ...old,
    generation: old.generation,
    base: clone(chain[0]),
    history: [],
    entries,
    tail: Promise.resolve(),
    running: false,
    error: false,
    own: false,
  };
  journals.set(self, next);
  run(self, next);
}
export async function flushGeometryJournal(
  self: EditorInstance,
): Promise<boolean> {
  const j = journals.get(self);
  if (!j) return true;
  for (;;) {
    absorb(self, j);
    run(self, j);
    const tail = j.tail;
    await tail;
    if (journals.get(self) !== j) return false;
    absorb(self, j);
    if (j.error) return false;
    if (!j.entries.some((e) => !e.valid) && tail === j.tail) return true;
  }
}
