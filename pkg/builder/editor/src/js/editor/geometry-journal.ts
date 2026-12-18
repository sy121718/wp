import type { EditorDocument } from "./contracts.ts";
import type { EditorInstance } from "./instance.ts";
import { makeHistoryStep, historyChain, type HistoryStep } from "./history-patch.js";
import { wbText } from "./i18n.js";
export type GeometryOperation = (doc: EditorDocument) => EditorDocument | null;
export interface JournalHooks {
  validate(
    before: EditorDocument,
    after: EditorDocument,
    device?: string,
  ): Promise<void | { doc: EditorDocument; notice: string }>;
  deviceOf?(): string;
  tokenOf?(): string;
  requireBaseline?: boolean;
  present(): void;
  rollback?(): void;
  cancel(): void;
}
interface Entry {
  apply: GeometryOperation;
  before: EditorDocument;
  after: EditorDocument;
  valid: boolean;
  deferred?: boolean;
  covered?: boolean;
  hooks?: JournalHooks;
}
interface Journal {
  generation: number;
  checkpoints?: Map<string, EditorDocument>;
  anchor?: EditorDocument;
  proof?: { fingerprint: string; token: string };
  entries: Entry[];
  base: EditorDocument;
  history: HistoryStep[];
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
  while (j.entries.length > 100) {
    const old = j.entries.shift()!;
    j.base = clone(old.after);
  }
  const entrySteps: HistoryStep[] = [];
  for (const e of j.entries) {
    const step = makeHistoryStep(e.before, e.after);
    if (step) entrySteps.push(step);
  }
  // 旧逻辑由 undoStack 记录每一步「变更前文档」；Patch 栈在同一位置保存逆操作步。
  self.undoStack = [
    ...j.history.filter((s) => s.nodeId !== "$pending"),
    ...entrySteps,
  ].slice(-100);
  self.redoStack = [];
  (self as unknown as { _historyPending?: unknown; _historyCapture?: unknown })._historyPending = null;
  (self as unknown as { _historyCapture?: unknown })._historyCapture = null;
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
function fingerprint(doc: EditorDocument): string {
  return JSON.stringify(doc);
}
function deviceOf(j: Journal): string {
  return j.hooks.deviceOf?.() || "";
}
function tokenOf(j: Journal): string {
  return j.hooks.tokenOf?.() || deviceOf(j);
}
function keyOf(doc: EditorDocument, device: string): string {
  return device + ":" + fingerprint(doc);
}
/** 仅正式422且身份等于本次候选才属于可修正文档；网络和旧响应仍走重试。 */
export function isDocumentCompileError(
  error: unknown,
  doc: EditorDocument,
): boolean {
  const e = error as { status?: number; documentFingerprint?: string };
  return e?.status === 422 && e.documentFingerprint === fingerprint(doc);
}
function pruneCheckpoints(j: Journal): void {
  const documents = [
    j.anchor!,
    j.base,
    ...j.entries.flatMap((e) => [e.before, e.after]),
  ];
  const retained = new Set(documents.map(fingerprint));
  for (const [key, doc] of j.checkpoints || [])
    if (!retained.has(fingerprint(doc))) j.checkpoints!.delete(key);
}
function run(self: EditorInstance, j: Journal): void {
  if (j.running) return;
  const device = deviceOf(j),
    token = tokenOf(j);
  j.anchor ||= clone(j.base);
  j.checkpoints ||= new Map();
  if (!j.hooks.requireBaseline && !j.checkpoints.size)
    j.checkpoints.set(keyOf(j.base, device), clone(j.base));
  if (
    !j.entries.some((e) => !e.valid && !e.covered) &&
    j.proof?.fingerprint === fingerprint(self.doc) &&
    j.proof.token === token
  )
    return;
  j.running = true;
  const generation = j.generation;
  const fresh = () =>
    journals.get(self) === j &&
    j.generation === generation &&
    tokenOf(j) === token &&
    deviceOf(j) === device;
  j.tail = (async () => {
    try {
      if (!j.checkpoints!.has(keyOf(j.anchor!, device))) {
        try {
          await j.hooks.validate(clone(j.anchor!), clone(j.anchor!), device);
        } catch (error) {
          if (!fresh()) return;
          if (isDocumentCompileError(error, j.anchor!)) {
            const empty = { ...clone(j.anchor!), root: [] };
            try {
              await j.hooks.validate(clone(empty), clone(empty), device);
            } catch (failure) {
              if (fresh()) {
                j.error = true;
                self.notice =
                  failure instanceof Error ? failure.message : wbText('wbGeo075', '初始稿校验失败');
                self.renderUI();
              }
              return;
            }
            if (!fresh()) return;
            j.anchor = empty;
          } else {
            j.error = true;
            self.notice =
              error instanceof Error ? error.message : wbText('wbGeo075', '初始稿校验失败');
            self.renderUI();
            return;
          }
        }
        if (!fresh()) return;
        j.checkpoints!.set(keyOf(j.anchor!, device), clone(j.anchor!));
      }
      while (fresh()) {
        absorb(self, j);
        let index = j.entries.findIndex((e) => !e.valid && !e.covered);
        if (
          index < 0 &&
          j.entries.length &&
          (j.proof?.token !== token ||
            !j.checkpoints!.has(keyOf(current(j), device)))
        )
          index = j.entries.length - 1;
        if (index < 0) {
          const doc = current(j);
          if (
            !j.checkpoints!.has(keyOf(doc, device)) ||
            j.proof?.token !== token
          ) {
            const anchor = j.anchor!;
            try {
              await j.hooks.validate(clone(anchor), clone(doc), device);
            } catch (error) {
              if (fresh()) {
                j.error = true;
                self.notice =
                  error instanceof Error ? error.message : wbText('wbGeo076', '文档校验失败');
                self.renderUI();
              }
              return;
            }
            if (!fresh()) return;
            j.checkpoints!.set(keyOf(doc, device), clone(doc));
          }
          j.proof = { fingerprint: fingerprint(doc), token };
          j.error = false;
          break;
        }
        const first = j.entries[index];
        const recovering =
          !!first.deferred || !j.checkpoints!.has(keyOf(first.before, device));
        const targetIndex = recovering ? j.entries.length - 1 : index;
        const e = j.entries[targetIndex];
        let anchor = first.before;
        if (recovering) {
          anchor = j.anchor!;
          for (let i = 0; i < index; i++)
            if (j.checkpoints!.has(keyOf(j.entries[i].after, device)))
              anchor = j.entries[i].after;
          if (!j.checkpoints!.has(keyOf(anchor, device))) {
            j.error = true;
            self.notice = wbText('wbGeo077', '缺少可靠校验基线，请恢复有效稿后重试。');
            self.renderUI();
            return;
          }
        }
        try {
          const outcome = await (e.hooks || j.hooks).validate(
            clone(anchor),
            clone(e.after),
            device,
          );
          if (!fresh()) return;
          if (!j.entries.includes(e)) continue;
          if (outcome && !same(outcome.doc, e.after)) {
            absorb(self, j);
            e.after = clone(outcome.doc);
            e.apply = difference(e.before, e.after);
            let seed = clone(e.after);
            for (let i = targetIndex + 1; i < j.entries.length;) {
              const item = j.entries[i],
                next = item.apply(seed);
              if (!next) {
                j.entries.splice(i, 1);
                continue;
              }
              item.before = clone(seed);
              item.after = clone(next);
              item.valid = false;
              item.covered = false;
              item.deferred = false;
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
          if (recovering)
            for (let i = index; i <= targetIndex; i++)
              j.entries[i].covered = true;
          else e.valid = true;
          j.checkpoints!.set(keyOf(e.after, device), clone(e.after));
          j.proof = { fingerprint: fingerprint(e.after), token };
          j.error = false;
          pruneCheckpoints(j);
          while (
            j.entries.length > 100 &&
            (j.entries[0].valid || j.entries[0].covered)
          ) {
            const item = j.entries.shift()!;
            // 唯一可靠anchor不能被无效历史的容量淘汰覆盖；压缩为增量 Patch 步。
            j.base = clone(item.after);
            const dropped = makeHistoryStep(item.before, item.after);
            if (dropped) j.history = [...j.history, dropped].slice(-100);
          }
        } catch (error) {
          if (!fresh()) return;
          if (!j.entries.includes(e)) continue;
          if (isDocumentCompileError(error, e.after)) {
            first.deferred = true;
            e.deferred = true;
            j.error = true;
            self.notice = wbText('wbGeo078', '当前稿尚未完整，请补齐内容后保存。');
            self.renderUI();
            absorb(self, j);
            if (targetIndex < j.entries.length - 1) continue;
            return;
          }
          if (!(error instanceof GeometryBoundaryError) || recovering) {
            j.error = true;
            self.notice =
              recovering && error instanceof GeometryBoundaryError
                ? wbText('wbGeo079', '补全后的内容超出画布，请调整后保存；输入和撤销历史已保留。')
                : error instanceof Error
                  ? error.message
                  : wbText('wbGeo080', '几何编译失败，请重试。');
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
            item.covered = false;
            item.deferred = false;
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
      if (
        journals.get(self) === j &&
        j.generation === generation &&
        tokenOf(j) !== token
      )
        queueMicrotask(() => run(self, j));
    }
  })();
}
export class GeometryBoundaryError extends Error {}
export function initializeGeometryJournal(
  self: EditorInstance,
  hooks: JournalHooks,
): void {
  if (!journals.has(self)) {
    if (typeof self.commitPendingHistory === "function")
      self.commitPendingHistory();
    journals.set(self, {
      generation: 0,
      entries: [],
      base: clone(self.doc),
      history: [...self.undoStack.filter((s) => s.nodeId !== "$pending")],
      tail: Promise.resolve(),
      running: false,
      error: false,
      own: false,
      hooks,
    });
  }
}
export function submitGeometry(
  self: EditorInstance,
  apply: GeometryOperation,
  hooks: JournalHooks,
): boolean {
  let j = journals.get(self);
  if (!j) {
    if (typeof self.commitPendingHistory === "function")
      self.commitPendingHistory();
    j = {
      generation: 0,
      entries: [],
      base: clone(self.doc),
      history: [...self.undoStack.filter((s) => s.nodeId !== "$pending")],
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
  const chain = historyChain(clone(self.doc), self.undoStack.slice(-100));
  const verified = new Set([
    ...Array.from(old.checkpoints?.values() || []).map(fingerprint),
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
      valid: previous?.valid ?? false,
      deferred: previous?.deferred,
      covered: verified.has(JSON.stringify(after)),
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
    proof: undefined,
  };
  journals.set(self, next);
  run(self, next);
}
/** 供同一次保存等待的外层在恢复执行时再次核对，不复用迟到证明。 */
export function geometryJournalReady(self: EditorInstance): boolean {
  const j = journals.get(self);
  return (
    !j ||
    (!j.running &&
      !j.error &&
      j.proof?.fingerprint === fingerprint(self.doc) &&
      j.proof.token === tokenOf(j))
  );
}
export async function flushGeometryJournal(
  self: EditorInstance,
): Promise<boolean> {
  const j = journals.get(self);
  if (!j) return true;
  let token = tokenOf(j),
    start = fingerprint(self.doc);
  for (;;) {
    absorb(self, j);
    run(self, j);
    const tail = j.tail;
    await tail;
    if (journals.get(self) !== j) return false;
    if (tokenOf(j) !== token) {
      if (fingerprint(self.doc) === start) return false;
      token = tokenOf(j);
      start = fingerprint(self.doc);
      continue;
    }
    absorb(self, j);
    if (j.error) return false;
    if (
      !j.entries.some((e) => !e.valid && !e.covered) &&
      tail === j.tail &&
      j.proof?.fingerprint === fingerprint(self.doc) &&
      j.proof.token === tokenOf(j)
    )
      return true;
  }
}
