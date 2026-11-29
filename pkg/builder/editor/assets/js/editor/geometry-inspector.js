// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
import {
  submitGeometry,
  initializeGeometryJournal,
  difference,
  flushGeometryJournal,
  geometryJournalReady,
  GeometryBoundaryError
} from "./geometry-journal.js";
import { prepareGeometry } from "./geometry-transaction.js";
import { cancelGeometry } from "./geometry-canvas.js";
import { flowHeight } from "./geometry-flow.js";
import { visibleOverflow } from "./geometry-visibility.js";
import { geometryEpoch, invalidateGeometry } from "./geometry-epoch.js";
import { presentGeometry } from "./geometry-canvas.js";
import { effective, override, round } from "./geometry.js";
const fits = /* @__PURE__ */ new WeakMap();
const validationOwners = /* @__PURE__ */ new WeakMap();
function assign(node, path, value) {
  const keys = path.split(".");
  let p = node;
  for (const key of keys.slice(0, -1)) {
    if (!p[key] || typeof p[key] !== "object") p[key] = {};
    p = p[key];
  }
  p[keys.at(-1)] = value;
}
function find(nodes, id) {
  for (const n of nodes) {
    if (n.id === id) return n;
    const child = find(n.children || [], id);
    if (child) return child;
  }
  return void 0;
}
async function measure(html, width, height, phase = "") {
  const canvas = document.getElementById("wb-canvas");
  const stage = (value) => {
    if (canvas) canvas.dataset.geometryMeasure = phase + ":" + value;
  };
  stage("load");
  const frame = document.createElement("iframe");
  frame.setAttribute("aria-hidden", "true");
  frame.style.cssText = "position:fixed;left:-100000px;top:0;visibility:hidden;pointer-events:none;border:0;width:" + width + "px;height:" + height + "px";
  const parsed = new DOMParser().parseFromString(html, "text/html");
  parsed.querySelectorAll("script").forEach((s) => s.remove());
  parsed.querySelectorAll("img").forEach((img) => {
    img.loading = "eager";
  });
  document.body.append(frame);
  try {
    await new Promise((resolve, reject) => {
      frame.onload = () => resolve();
      frame.onerror = () => reject(Error("几何测量加载失败"));
      frame.srcdoc = parsed.documentElement.outerHTML;
    });
    const d = frame.contentDocument;
    stage("fonts");
    await d.fonts.ready;
    stage("images");
    await Promise.all(
      Array.from(d.images).map(async (img) => {
        if (!img.complete)
          await new Promise((resolve) => {
            img.onload = () => resolve();
            img.onerror = () => resolve();
            setTimeout(resolve, 3e3);
          });
        if (img.complete && img.naturalWidth)
          await img.decode().catch(() => {
          });
      })
    );
    stage("rects");
    const canvasHeight = flowHeight(d);
    const values = /* @__PURE__ */ new Map();
    const boxes = /* @__PURE__ */ new Map();
    for (const el of Array.from(d.querySelectorAll("[class]"))) {
      const id = Array.from(el.classList).find((c) => c.startsWith("sky-c-"));
      if (id) {
        const v = visibleOverflow(el, width, canvasHeight);
        values.set(id, v);
        const root = el, r = root.getBoundingClientRect(), cs = d.defaultView.getComputedStyle(root), parent = root.offsetParent || d.documentElement;
        boxes.set(id, {
          x: r.x,
          y: r.y,
          width: r.width,
          height: r.height,
          scaleX: r.width / root.offsetWidth || 1,
          scaleY: r.height / root.offsetHeight || 1,
          basisWidth: parent.clientWidth,
          basisHeight: parent.clientHeight,
          parentX: parent.getBoundingClientRect().left + parent.clientLeft,
          parentY: parent.getBoundingClientRect().top + parent.clientTop,
          offsetX: parseFloat(cs.left) || 0,
          offsetY: parseFloat(cs.top) || 0,
          position: cs.position
        });
      }
    }
    return { values, boxes, height: canvasHeight };
  } finally {
    frame.remove();
  }
}
function hooks(self, present) {
  return {
    requireBaseline: true,
    deviceOf: () => self.device,
    tokenOf: () => self.device + ":" + geometryEpoch(self),
    validate: async (before, after, device = self.device) => {
      const frame = document.getElementById(
        "wb-canvas"
      );
      const owner = {};
      if (frame) {
        validationOwners.set(frame, owner);
        frame.dataset.geometryValidating = "true";
      }
      try {
        return await validateGeometryCandidate(
          Object.assign(Object.create(self), { doc: before, device }),
          after
        );
      } finally {
        if (frame && validationOwners.get(frame) === owner) {
          validationOwners.delete(frame);
          delete frame.dataset.geometryValidating;
        }
      }
    },
    present,
    rollback: () => self.flushCanvas(),
    cancel: () => cancelGeometry(self)
  };
}
function initializeGeometry(self) {
  initializeGeometryJournal(
    self,
    hooks(self, () => self.flushCanvas())
  );
}
function submitGeometryCommit(self, commit, expected, frame) {
  if (self.doc !== expected || self.device !== commit.device) return false;
  return submitGeometry(
    self,
    (doc) => prepareGeometry(doc, commit),
    hooks(self, () => presentGeometry(self, frame))
  );
}
function commitGeometryEdit(self, node, changes, prepare) {
  const current = self.findNode(node.id);
  if (!current) return Promise.resolve();
  const metadata = Object.keys(changes).every(
    (p) => ["locked", "name", "hidden"].includes(p)
  );
  for (let n = current; n; n = self.findParent(n.id)) {
    if (n.type === "core.layoutslot" || n.locked && !(n === current && metadata))
      return Promise.resolve();
  }
  const before = structuredClone(self.doc), next = structuredClone(before), target = find(next.root, node.id);
  for (const [path, value] of Object.entries(changes))
    assign(target, path, value);
  const proxy = Object.assign(Object.create(self), {
    doc: next,
    selectedId: target.id
  });
  prepare?.(target, proxy);
  const apply = difference(before, next), frame = document.getElementById("wb-canvas");
  submitGeometry(
    self,
    apply,
    hooks(self, () => {
      if (frame && Object.keys(changes).every(
        (p) => /^props\.advanced\.(?:width|height|minWidth|minHeight|maxWidth|maxHeight|aspectRatio|position|offsetX|offsetY|offsetXDir|offsetYDir|margin|padding)(?:\.|$)/.test(
          p
        )
      ))
        presentGeometry(self, frame);
      else self.patchCanvas(node.id);
    })
  );
  return Promise.resolve();
}
function geometryField(path) {
  return path.startsWith("props.") || path === "name" || path === "hidden" || path === "locked";
}
async function flushGeometryEdits(self) {
  for (; ; ) {
    const pending = fits.get(self);
    while (pending?.size) await Promise.all([...pending]);
    if (!await flushGeometryJournal(self)) return false;
    if (!fits.get(self)?.size && geometryJournalReady(self)) return true;
  }
}
function fitGeometry(self, id) {
  let pending = fits.get(self);
  if (!pending) {
    pending = /* @__PURE__ */ new Set();
    fits.set(self, pending);
  }
  const task = fitContent(self, id);
  pending.add(task);
  void task.finally(() => pending.delete(task));
  return task;
}
async function fitContent(self, id) {
  const model = self.doc, device = self.device, fingerprint = JSON.stringify(self.doc), epoch = invalidateGeometry(self);
  const node = self.findNode(id), frame = document.getElementById("wb-canvas");
  const doc = frame?.contentDocument, el = doc?.querySelector(".sky-c-" + id);
  if (!node || !el || !frame || !doc) return;
  const fresh = () => self.doc === model && self.device === device && geometryEpoch(self) === epoch && JSON.stringify(self.doc) === fingerprint && frame.contentDocument === doc && el.isConnected && doc.querySelector(".sky-c-" + id) === el;
  await doc.fonts.ready;
  if (!fresh()) return;
  if (!fresh() || !el.parentElement) return;
  const clone = el.cloneNode(true);
  clone.style.cssText += ";position:absolute!important;visibility:hidden!important;left:0!important;top:0!important;transform:none!important;transition:none!important;animation:none!important;width:max-content!important;height:auto!important;max-width:" + Math.min(
    doc.documentElement.clientWidth - el.getBoundingClientRect().left,
    el.parentElement.clientWidth
  ) + "px!important";
  clone.querySelectorAll("img").forEach((img) => {
    img.loading = "eager";
  });
  el.parentElement.append(clone);
  await Promise.all(
    Array.from(clone.querySelectorAll("img")).map(
      (img) => img.decode().catch(() => {
      })
    )
  );
  if (!fresh()) {
    clone.remove();
    return;
  }
  const r = clone.getBoundingClientRect();
  const scaleX = r.width / clone.offsetWidth || 1, scaleY = r.height / clone.offsetHeight || 1;
  let width = r.width / scaleX, height = r.height / scaleY;
  if (node.type === "core.container" && clone.children.length) {
    const cs2 = doc.defaultView.getComputedStyle(clone);
    const rects = (node.children || []).map((n) => clone.querySelector(".sky-c-" + n.id)).filter((c) => !!c).map((c) => c.getBoundingClientRect());
    if (!rects.length) {
      clone.remove();
      return;
    }
    width = (Math.max(...rects.map((c) => c.right)) - Math.min(...rects.map((c) => c.left))) / scaleX + parseFloat(cs2.paddingLeft) + parseFloat(cs2.paddingRight) + parseFloat(cs2.borderLeftWidth) + parseFloat(cs2.borderRightWidth);
    height = (Math.max(...rects.map((c) => c.bottom)) - r.top) / scaleY + parseFloat(cs2.paddingBottom) + parseFloat(cs2.borderBottomWidth);
  }
  clone.remove();
  if (!width || !height) {
    self.notice = "内容尚未完成布局，请等待媒体或字体加载。";
    self.renderUI();
    return;
  }
  const cs = doc.defaultView.getComputedStyle(el), ratio = effective(
    node.props?.advanced?.aspectRatio,
    self.device
  ).split("/").map(Number);
  const pixels = (v, basis, fallback) => v.endsWith("%") ? parseFloat(v) * basis / 100 : Number.isFinite(parseFloat(v)) ? parseFloat(v) : fallback;
  if (width < pixels(cs.minWidth, el.parentElement.clientWidth, 0) || height < pixels(cs.minHeight, el.parentElement.clientHeight, 0) || width > pixels(cs.maxWidth, el.parentElement.clientWidth, Infinity) || height > pixels(cs.maxHeight, el.parentElement.clientHeight, Infinity) || ratio.length === 2 && Math.abs(width / height - ratio[0] / ratio[1]) > 0.02) {
    self.notice = "内容尺寸与 min/max 或作者比例冲突，请先调整约束。";
    self.renderUI();
    return;
  }
  if (self.doc !== model || self.device !== device || geometryEpoch(self) !== epoch || JSON.stringify(self.doc) !== fingerprint || self.findNode(id) !== node)
    return;
  const a = node.props?.advanced || {};
  await commitGeometryEdit(self, node, {
    "props.advanced.width": override(a.width, self.device, round(width) + "px"),
    "props.advanced.height": override(
      a.height,
      self.device,
      round(height) + "px"
    )
  });
}
async function validateGeometryCandidate(self, next) {
  const frame = document.getElementById(
    "wb-canvas"
  );
  const desktop = Math.max(1025, frame?.clientWidth || 1280), height = frame?.clientHeight || 700;
  const actual = frame?.contentDocument?.documentElement.clientWidth || desktop;
  const widthOf = (device) => device === "mobile" ? 375 : device === "tablet" ? 768 : desktop;
  const widths = [
    .../* @__PURE__ */ new Set([
      self.device === "desktop" ? actual : widthOf(self.device),
      desktop,
      768,
      375,
      actual
    ])
  ];
  const oldHTML = await self.fetchCanvasHTML();
  const before = /* @__PURE__ */ new Map();
  for (const width of widths)
    before.set(width, await measure(oldHTML, width, height, width + ":before"));
  const normalized = structuredClone(next), adjustments = [];
  const nodeIndex = /* @__PURE__ */ new Map();
  const visit = (nodes, depth = 0) => {
    for (const node of nodes) {
      nodeIndex.set("sky-c-" + node.id, { node, depth });
      visit(node.children || [], depth + 1);
    }
  };
  visit(normalized.root);
  const generated = /* @__PURE__ */ new Set();
  for (let attempt = 0; attempt < 5; attempt++) {
    const html = await Object.assign(Object.create(self), {
      doc: normalized
    }).fetchCanvasHTML();
    let changed = false, unresolved = false;
    for (const width of widths) {
      const device = width > 1024 ? "desktop" : width > 767 ? "tablet" : "mobile";
      const measured = await measure(html, width, height, width + ":after"), previous = before.get(width);
      const failures = [...measured.values].filter(([id, v]) => {
        const before2 = previous.values.get(id) || [0, 0, 0, 0];
        return v[0] > before2[0] + 1 || v[1] > before2[1] + 1 || v[2] > before2[2] + 1;
      });
      if (!failures.length) continue;
      unresolved = true;
      if (device === self.device) {
        if (frame)
          frame.dataset.geometryBoundary = JSON.stringify({
            width,
            device,
            failures: failures.slice(0, 20).map(([id, v]) => ({
              id,
              overflow: v,
              before: previous.values.get(id) || [0, 0, 0, 0]
            }))
          });
        throw new GeometryBoundaryError(
          "内容将超出当前画布，请减小尺寸或调整定位。"
        );
      }
      for (const [id, v] of failures.sort(
        (a, b) => (nodeIndex.get(b[0])?.depth || 0) - (nodeIndex.get(a[0])?.depth || 0)
      )) {
        const found = nodeIndex.get(id), b = measured.boxes.get(id);
        if (!found || !b) continue;
        const node = found.node;
        node.props ||= {};
        const advanced = node.props.advanced || {};
        const previousOverflow = previous.values.get(id) || [0, 0, 0, 0];
        const horizontal = v[0] > previousOverflow[0] + 1 || v[2] > previousOverflow[2] + 1;
        const vertical = v[1] > previousOverflow[1] + 1 || v[3] > previousOverflow[3] + 1;
        const put = (key, value) => {
          const raw = advanced[key];
          if (raw?.[device] && !generated.has(id + ":" + device + ":" + key))
            throw new GeometryBoundaryError(
              "请调整" + (device === "mobile" ? "手机端" : device === "tablet" ? "平板端" : "桌面端") + "已设置的 " + key + "，当前操作会使该端越界。"
            );
          const old = effective(raw, device), next2 = round(value) + "px";
          if (old === next2) return;
          advanced[key] = override(raw, device, next2);
          node.props.advanced = advanced;
          generated.add(id + ":" + device + ":" + key);
          adjustments.push(
            (device === "mobile" ? "手机端" : device === "tablet" ? "平板端" : "桌面端") + " " + node.id + "." + key + "：" + (old || "自动") + " → " + next2
          );
          changed = true;
        };
        let w = b.width;
        const sourceWidth = effective(advanced.width, device);
        if (horizontal && /^-?\d+(?:\.\d+)?px$/.test(sourceWidth) && w > Math.min(width, b.basisWidth * b.scaleX) + 1) {
          const cap = Math.max(
            1,
            Math.min((width - Math.max(0, b.parentX)) / b.scaleX, b.basisWidth)
          );
          put("width", cap);
          w = cap * b.scaleX;
        }
        if ((b.position === "absolute" || b.position === "fixed" || b.position === "relative") && horizontal) {
          const left = Math.max(0, b.parentX), right = Math.min(width, b.parentX + b.basisWidth * b.scaleX);
          const delta = Math.max(left, Math.min(b.x, Math.max(left, right - w))) - b.x;
          const old = effective(advanced.offsetX, device);
          if (Math.abs(delta) > 1 && !old.endsWith("%")) {
            const reverse = effective(advanced.offsetXDir, device) === "right";
            const offset = old.endsWith("px") ? parseFloat(old) : b.offsetX;
            put(
              "offsetX",
              Math.max(0, offset + (reverse ? -delta : delta) / b.scaleX)
            );
          }
        }
        if ((b.position === "absolute" || b.position === "fixed" || b.position === "relative") && vertical) {
          const top = Math.max(0, b.parentY), bottom = Math.min(
            measured.height,
            b.parentY + b.basisHeight * b.scaleY
          );
          const delta = Math.max(top, Math.min(b.y, Math.max(top, bottom - b.height))) - b.y;
          const old = effective(advanced.offsetY, device);
          if (Math.abs(delta) > 1 && !old.endsWith("%")) {
            const reverse = effective(advanced.offsetYDir, device) === "bottom";
            const offset = old.endsWith("px") ? parseFloat(old) : b.offsetY;
            put(
              "offsetY",
              Math.max(0, offset + (reverse ? -delta : delta) / b.scaleY)
            );
          }
        }
      }
    }
    if (!changed) {
      if (unresolved)
        throw new GeometryBoundaryError(
          "继承布局仍超出画布，请调整对应端的尺寸或定位。"
        );
      return adjustments.length ? {
        doc: normalized,
        notice: "已自动调整继承值：" + adjustments.join("；")
      } : void 0;
    }
  }
  throw new GeometryBoundaryError(
    "继承布局仍超出画布，请调整对应端的尺寸或定位。"
  );
}
export {
  commitGeometryEdit,
  fitGeometry,
  flushGeometryEdits,
  geometryField,
  initializeGeometry,
  submitGeometryCommit,
  validateGeometryCandidate
};
