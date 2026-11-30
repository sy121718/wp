import { stateMethods } from '../../../../../pkg/builder/editor/assets/js/editor/methods/state.js';
// 事件委托契约探针：属性来自真实 HTTP 响应，操作来自真实工作台模块。
// 此适配器只覆盖绑定与文档变更，不声称覆盖浏览器渲染、触屏和焦点。
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { bindRepeaterPanel } from "../../../../../pkg/builder/editor/assets/js/editor/methods/controls/repeater.js";
import {
  alignKeyOf,
  configureCatalog,
} from "../../../../../pkg/builder/editor/assets/js/editor/catalog.js";
import {
  paletteSpec,
  alignedRepeaters,
} from "../../../../templates/static/js/editor-app/generated-contracts.js";

configureCatalog({ items: paletteSpec.items || {}, alignedRepeaters });

// 迁移后的控件用 instanceof 收窄事件目标（浏览器里这些构造函数恒存在）。
// 探针的 DOM 适配器必须提供同名构造链，桩也要挂上去，否则合法桩会被当成
// 「不是元素」而整段跳过。
class DomNode {}
class DomElement extends DomNode {}
class DomHTMLElement extends DomElement {}
globalThis.Node = DomNode;
globalThis.Element = DomElement;
globalThis.HTMLElement = DomHTMLElement;

const input = JSON.parse(readFileSync(0, "utf8"));
const copy = (value) => JSON.parse(JSON.stringify(value));
let node = input.node;
globalThis.document = {
  getElementById() {
    return null;
  },
};
const key = alignKeyOf(node.type);
const field = input.root["data-wb-rep-field"];
assert.ok(key && field);
const snapshots = [];
const results = [];
let sequence = 0;
const elements = input.elements.map((attrs) =>
  Object.setPrototypeOf(
    {
      attrs,
      value: attrs.value || "",
      getAttribute(name) {
        return Object.hasOwn(this.attrs, name) ? this.attrs[name] : null;
      },
      // 与真实 DOM 一致：选择器不匹配必须返回 null。曾经恒返回自身，
      // 新增的行内图标/媒体按钮会把「添加/删除」点击误判成图标按钮。
      closest(selector) {
        const m = /^\[([\w-]+)(?:="([^"]*)")?\]$/.exec(String(selector));
        if (!m) throw new Error("探针不支持的 closest 选择器: " + selector);
        const name = m[1];
        const val = m[2];
        if (!Object.hasOwn(this.attrs, name)) return null;
        if (val !== undefined && this.attrs[name] !== val) return null;
        return this;
      },
    },
    DomHTMLElement.prototype,
  ),
);
const root = {
  attrs: input.root,
  listeners: {},
  getAttribute(name) {
    return this.attrs[name] ?? null;
  },
  contains(element) {
    return elements.includes(element);
  },
  // 行内下拉的条件显隐会遍历行元素；探针的 DOM 适配器没有可用行时返回空即可
  //（tabs/accordion 面板不含下拉字段）。
  querySelectorAll() {
    return [];
  },
  addEventListener(type, fn) {
    (this.listeners[type] ||= []).push(fn);
  },
  dispatch(type, target) {
    for (const fn of this.listeners[type] || []) fn({ target });
    this["on" + type]?.({ target });
    node = ctx.self.findNode(node.id);
  },
};
const ctx = {
  node,
  panel: {
    querySelector() {
      return root;
    },
  },
  self: {
    doc: { settings: {}, root: [node] },
    selectedId: node.id,
    device: "desktop",
    undoStack: [],
    redoStack: [],
    findNode(id) {
      const visit = (list) => {
        for (const n of list) {
          if (n.id === id) return n;
          const found = visit(n.children || []);
          if (found) return found;
        }
        return null;
      };
      return visit(this.doc.root);
    },
    findParent(id) {const visit=list=>{for(const n of list){if((n.children||[]).some(c=>c.id===id))return n;const found=visit(n.children||[]);if(found)return found;}return null;};return visit(this.doc.root);},
    invalidateInspector(){}, refreshCanvas(){},
    snapshot() {
      snapshots.push(copy(this.findNode(node.id)));
    },
    backupDoc() {},
    flushCanvas() {},
    fetchCanvasHTML() {
      return Promise.reject(
        new Error("该事件探针不提供浏览器布局测量，几何由真实浏览器测试覆盖"),
      );
    },
    renderTree() {},
    renderUI() {},
    syncInspector() {},
    patchCanvas() {},
    makeIdAllocator() {
      return (base) => base + "-probe-" + ++sequence;
    },
  },
};
const record = (name) => results.push({ name, node: copy(node) });
const find = (name, value) => {
  const el = elements.find((el) => el.attrs[name] === value);
  assert.ok(el, "HTTP 片段缺少 " + name + "=" + value);
  return el;
};

// 重复绑定同一根节点，模拟 morph 保留 DOM 后再次增强。
bindRepeaterPanel(ctx);
bindRepeaterPanel(ctx);
const text = find("data-wb-rep-input", "0");
text.value = "修改后的标题";
root.dispatch("change", text);
assert.equal(snapshots.length, 1, "一次编辑只能记录一次快照");
assert.equal(
  snapshots[0].props[key][0][field],
  "第一项",
  "快照必须保留修改前的文案",
);
assert.equal(node.props[key][0][field], "修改后的标题");
record("编辑文案");

text.value = "第二次修改";
root.dispatch("change", text);
assert.equal(
  snapshots.at(-1).props[key][0][field],
  "修改后的标题",
  "绑定必须读取最新数组",
);
record("连续编辑");
const extra = elements.find(
  (el) =>
    el.attrs["data-wb-rep-extra"] &&
    (!el.attrs["data-wb-rep-kind"] || el.attrs["data-wb-rep-kind"] === "bool"),
);
if (extra) {
  extra.checked = true;
  root.dispatch("change", extra);
  const extraKey = extra.attrs["data-wb-rep-extra"];
  assert.equal(Boolean(snapshots.at(-1).props[key][0][extraKey]), false);
  assert.equal(node.props[key][0][extraKey], true);
  record("默认展开");
}
// 字符串类附加字段（链接/提交值）读取输入框 value，而不是 checked。
const textExtra = elements.find(
  (el) => el.attrs["data-wb-rep-kind"] === "text" || el.attrs["data-wb-rep-kind"] === "url",
);
if (textExtra) {
  textExtra.value = "/probe-link";
  root.dispatch("change", textExtra);
  assert.equal(
    node.props[key][0][textExtra.attrs["data-wb-rep-extra"]],
    "/probe-link",
    "字符串附加字段必须写入输入值",
  );
  record("编辑附加字段");
}

const beforeAdd = snapshots.length;
root.dispatch("click", find("data-wb-rep-op", "add"));
assert.equal(snapshots.length, beforeAdd + 1, "重复绑定不得造成双重添加");
assert.equal(node.props[key].length, 3);
assert.equal(node.children.length, 3);
record("添加");
const firstChild = node.children[0].id;
root.dispatch("click", find("data-wb-rep-op", "move"));
assert.equal(node.children[1].id, firstChild);
assert.equal(node.props[key][1][field], "第二次修改");
record("调序");
root.dispatch("click", find("data-wb-rep-op", "remove"));
assert.equal(node.children.length, 2);
assert.equal(node.props[key].length, 2);
record("删除");
stateMethods.undo.call(ctx.self);
node=ctx.self.findNode(node.id);
record("撤销删除");
assert.equal(node.children.length, 3);
assert.equal(node.props[key].length, 3);

const parent={id:"locked-parent",type:"core.container",locked:true,props:{},children:[node]};
ctx.self.doc.root=[parent];
const lockedDoc=JSON.stringify(ctx.self.doc),lockedHistory=ctx.self.undoStack.length;
root.dispatch("click",find("data-wb-rep-op","add"));
assert.equal(JSON.stringify(ctx.self.doc),lockedDoc);assert.equal(ctx.self.undoStack.length,lockedHistory);
// 缺骨架/旧字段名不能回退到另一套 DOM 后假装成功。
assert.throws(
  () =>
    bindRepeaterPanel({
      ...ctx,
      panel: {
        querySelector() {
          return null;
        },
      },
    }),
  /契约/,
);
input.root["data-wb-rep-field"] = "wrongField";
assert.throws(() => bindRepeaterPanel(ctx), /契约/);
console.log(JSON.stringify(results));
