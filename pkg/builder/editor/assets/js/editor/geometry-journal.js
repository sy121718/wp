// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
const journals = /* @__PURE__ */ new WeakMap();
const clone = (doc) => structuredClone(doc);
const same = (a, b) => JSON.stringify(a) === JSON.stringify(b);
function current(j) {
  return j.entries.at(-1)?.after || j.base;
}
function rebuildHistory(self, j) {
  while (j.entries.length > 100) {
    const old = j.entries.shift();
    j.base = clone(old.after);
    j.history = [...j.history, JSON.stringify(old.before)].slice(-100);
  }
  self.undoStack = [
    ...j.history,
    ...j.entries.map((e) => JSON.stringify(e.before))
  ].slice(-100);
  self.redoStack = [];
}
function notify(self) {
  self.saveState = "dirty";
  self.backupDoc();
  self.renderTree();
  self.syncInspector();
  self.renderUI();
}
function difference(before, after) {
  const changes = [];
  const walk = (a, b, path, id) => {
    if (JSON.stringify(a) === JSON.stringify(b)) return;
    if (b && typeof b === "object" && !Array.isArray(b) && (!a || typeof a === "object" && !Array.isArray(a))) {
      for (const key of /* @__PURE__ */ new Set([...Object.keys(a || {}), ...Object.keys(b)]))
        walk(
          (a || {})[key],
          b[key],
          [...path, key],
          id
        );
    } else
      changes.push({
        id,
        path,
        value: structuredClone(b),
        remove: b === void 0
      });
  };
  const nodes = (doc) => {
    const out = /* @__PURE__ */ new Map();
    const visit = (list) => list.forEach((n) => {
      out.set(n.id, n);
      visit(n.children || []);
    });
    visit(doc.root);
    return out;
  };
  const old = nodes(before), next = nodes(after);
  const rootOrder = after.root.map((n) => n.id), rootChanged = JSON.stringify(before.root.map((n) => n.id)) !== JSON.stringify(rootOrder);
  if (old.size !== next.size || [...old.keys()].some((id) => !next.has(id)))
    return (doc) => same(doc, before) ? clone(after) : null;
  for (const [id, n] of next) {
    const a = { ...old.get(id) }, b = { ...n };
    delete a.children;
    delete b.children;
    walk(a, b, [], id);
    if (JSON.stringify((old.get(id).children || []).map((c) => c.id)) !== JSON.stringify((n.children || []).map((c) => c.id)))
      return (doc) => same(doc, before) ? clone(after) : null;
  }
  for (const key of Object.keys(after).filter((k) => k !== "root"))
    walk(before[key], after[key], [key]);
  return (doc) => {
    const result = clone(doc), index = nodes(result);
    if (rootChanged) {
      const roots = new Map(result.root.map((n) => [n.id, n]));
      if (rootOrder.some((id) => !roots.has(id))) return null;
      result.root = [
        ...rootOrder.map((id) => roots.get(id)),
        ...result.root.filter((n) => !rootOrder.includes(n.id))
      ];
    }
    for (const c of changes) {
      let target = c.id ? index.get(c.id) : result;
      if (!target) return null;
      for (const key2 of c.path.slice(0, -1)) {
        if (!target[key2] || typeof target[key2] !== "object") target[key2] = {};
        target = target[key2];
      }
      const key = c.path.at(-1);
      if (c.remove) delete target[key];
      else target[key] = structuredClone(c.value);
    }
    return result;
  };
}
function absorb(self, j) {
  if (same(current(j), self.doc)) return;
  const before = clone(current(j)), after = clone(self.doc);
  j.entries.push({
    apply: difference(before, after),
    before,
    after,
    valid: false
  });
  rebuildHistory(self, j);
}
function fingerprint(doc) {
  return JSON.stringify(doc);
}
function deviceOf(j) {
  return j.hooks.deviceOf?.() || "";
}
function tokenOf(j) {
  return j.hooks.tokenOf?.() || deviceOf(j);
}
function keyOf(doc, device) {
  return device + ":" + fingerprint(doc);
}
function isDocumentCompileError(error, doc) {
  const e = error;
  return e?.status === 422 && e.documentFingerprint === fingerprint(doc);
}
function pruneCheckpoints(j) {
  const documents = [
    j.anchor,
    j.base,
    ...j.entries.flatMap((e) => [e.before, e.after])
  ];
  const retained = new Set(documents.map(fingerprint));
  for (const [key, doc] of j.checkpoints || [])
    if (!retained.has(fingerprint(doc))) j.checkpoints.delete(key);
}
function run(self, j) {
  if (j.running) return;
  const device = deviceOf(j), token = tokenOf(j);
  j.anchor ||= clone(j.base);
  j.checkpoints ||= /* @__PURE__ */ new Map();
  if (!j.hooks.requireBaseline && !j.checkpoints.size)
    j.checkpoints.set(keyOf(j.base, device), clone(j.base));
  if (!j.entries.some((e) => !e.valid && !e.covered) && j.proof?.fingerprint === fingerprint(self.doc) && j.proof.token === token)
    return;
  j.running = true;
  const generation = j.generation;
  const fresh = () => journals.get(self) === j && j.generation === generation && tokenOf(j) === token && deviceOf(j) === device;
  j.tail = (async () => {
    try {
      if (!j.checkpoints.has(keyOf(j.anchor, device))) {
        try {
          await j.hooks.validate(clone(j.anchor), clone(j.anchor), device);
        } catch (error) {
          if (!fresh()) return;
          if (isDocumentCompileError(error, j.anchor)) {
            const empty = { ...clone(j.anchor), root: [] };
            try {
              await j.hooks.validate(clone(empty), clone(empty), device);
            } catch (failure) {
              if (fresh()) {
                j.error = true;
                self.notice = failure instanceof Error ? failure.message : "初始稿校验失败";
                self.renderUI();
              }
              return;
            }
            if (!fresh()) return;
            j.anchor = empty;
          } else {
            j.error = true;
            self.notice = error instanceof Error ? error.message : "初始稿校验失败";
            self.renderUI();
            return;
          }
        }
        if (!fresh()) return;
        j.checkpoints.set(keyOf(j.anchor, device), clone(j.anchor));
      }
      while (fresh()) {
        absorb(self, j);
        let index = j.entries.findIndex((e2) => !e2.valid && !e2.covered);
        if (index < 0 && j.entries.length && (j.proof?.token !== token || !j.checkpoints.has(keyOf(current(j), device))))
          index = j.entries.length - 1;
        if (index < 0) {
          const doc = current(j);
          if (!j.checkpoints.has(keyOf(doc, device)) || j.proof?.token !== token) {
            const anchor2 = j.anchor;
            try {
              await j.hooks.validate(clone(anchor2), clone(doc), device);
            } catch (error) {
              if (fresh()) {
                j.error = true;
                self.notice = error instanceof Error ? error.message : "文档校验失败";
                self.renderUI();
              }
              return;
            }
            if (!fresh()) return;
            j.checkpoints.set(keyOf(doc, device), clone(doc));
          }
          j.proof = { fingerprint: fingerprint(doc), token };
          j.error = false;
          break;
        }
        const first = j.entries[index];
        const recovering = !!first.deferred || !j.checkpoints.has(keyOf(first.before, device));
        const targetIndex = recovering ? j.entries.length - 1 : index;
        const e = j.entries[targetIndex];
        let anchor = first.before;
        if (recovering) {
          anchor = j.anchor;
          for (let i = 0; i < index; i++)
            if (j.checkpoints.has(keyOf(j.entries[i].after, device)))
              anchor = j.entries[i].after;
          if (!j.checkpoints.has(keyOf(anchor, device))) {
            j.error = true;
            self.notice = "缺少可靠校验基线，请恢复有效稿后重试。";
            self.renderUI();
            return;
          }
        }
        try {
          const outcome = await (e.hooks || j.hooks).validate(
            clone(anchor),
            clone(e.after),
            device
          );
          if (!fresh()) return;
          if (!j.entries.includes(e)) continue;
          if (outcome && !same(outcome.doc, e.after)) {
            absorb(self, j);
            e.after = clone(outcome.doc);
            e.apply = difference(e.before, e.after);
            let seed = clone(e.after);
            for (let i = targetIndex + 1; i < j.entries.length; ) {
              const item = j.entries[i], next = item.apply(seed);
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
          j.checkpoints.set(keyOf(e.after, device), clone(e.after));
          j.proof = { fingerprint: fingerprint(e.after), token };
          j.error = false;
          pruneCheckpoints(j);
          while (j.entries.length > 100 && (j.entries[0].valid || j.entries[0].covered)) {
            const item = j.entries.shift();
            j.base = clone(item.after);
            j.history = [...j.history, JSON.stringify(item.before)].slice(-100);
          }
        } catch (error) {
          if (!fresh()) return;
          if (!j.entries.includes(e)) continue;
          if (isDocumentCompileError(error, e.after)) {
            first.deferred = true;
            e.deferred = true;
            j.error = true;
            self.notice = "当前稿尚未完整，请补齐内容后保存。";
            self.renderUI();
            absorb(self, j);
            if (targetIndex < j.entries.length - 1) continue;
            return;
          }
          if (!(error instanceof GeometryBoundaryError) || recovering) {
            j.error = true;
            self.notice = recovering && error instanceof GeometryBoundaryError ? "补全后的内容超出画布，请调整后保存；输入和撤销历史已保留。" : error instanceof Error ? error.message : "几何编译失败，请重试。";
            self.renderUI();
            return;
          }
          absorb(self, j);
          j.hooks.cancel();
          j.entries.splice(index, 1);
          let seed = index ? clone(j.entries[index - 1].after) : clone(j.base);
          for (let i = index; i < j.entries.length; ) {
            const item = j.entries[i], next = item.apply(seed);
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
      if (journals.get(self) === j && j.generation === generation && tokenOf(j) !== token)
        queueMicrotask(() => run(self, j));
    }
  })();
}
class GeometryBoundaryError extends Error {
}
function initializeGeometryJournal(self, hooks) {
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
      hooks
    });
}
function submitGeometry(self, apply, hooks) {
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
      hooks
    };
    journals.set(self, j);
  }
  j.hooks = hooks;
  absorb(self, j);
  const before = clone(self.doc), after = apply(before);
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
function observeGeometrySnapshot(self) {
  const j = journals.get(self);
  if (!j || j.own) return;
  absorb(self, j);
  queueMicrotask(() => {
    if (journals.get(self) !== j) return;
    absorb(self, j);
    run(self, j);
  });
}
function resetGeometryJournal(self) {
  const j = journals.get(self);
  if (j) j.generation++;
  journals.delete(self);
}
function rebaseGeometryJournal(self) {
  const old = journals.get(self);
  if (!old) return;
  old.generation++;
  const snapshots = self.undoStack.slice(-100).map((value) => JSON.parse(value));
  const chain = [...snapshots, clone(self.doc)];
  const verified = /* @__PURE__ */ new Set([
    ...Array.from(old.checkpoints?.values() || []).map(fingerprint),
    ...old.entries.filter((entry) => entry.valid).map((entry) => JSON.stringify(entry.after))
  ]);
  const entries = chain.slice(1).map((after, index) => {
    const before = chain[index];
    const previous = old.entries.find(
      (entry) => same(entry.before, before) && same(entry.after, after)
    );
    return {
      apply: previous?.apply || difference(before, after),
      before: clone(before),
      after: clone(after),
      valid: previous?.valid ?? false,
      deferred: previous?.deferred,
      covered: verified.has(JSON.stringify(after)),
      hooks: previous?.hooks
    };
  });
  const next = {
    ...old,
    generation: old.generation,
    base: clone(chain[0]),
    history: [],
    entries,
    tail: Promise.resolve(),
    running: false,
    error: false,
    own: false,
    proof: void 0
  };
  journals.set(self, next);
  run(self, next);
}
function geometryJournalReady(self) {
  const j = journals.get(self);
  return !j || !j.running && !j.error && j.proof?.fingerprint === fingerprint(self.doc) && j.proof.token === tokenOf(j);
}
async function flushGeometryJournal(self) {
  const j = journals.get(self);
  if (!j) return true;
  let token = tokenOf(j), start = fingerprint(self.doc);
  for (; ; ) {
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
    if (!j.entries.some((e) => !e.valid && !e.covered) && tail === j.tail && j.proof?.fingerprint === fingerprint(self.doc) && j.proof.token === tokenOf(j))
      return true;
  }
}
export {
  GeometryBoundaryError,
  difference,
  flushGeometryJournal,
  geometryJournalReady,
  initializeGeometryJournal,
  isDocumentCompileError,
  observeGeometrySnapshot,
  rebaseGeometryJournal,
  resetGeometryJournal,
  submitGeometry
};
