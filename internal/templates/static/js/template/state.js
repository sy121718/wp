// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
var BLOCK_SPEC = {
  body: {
    label: "正文",
    accepts: ["wrapper", "section", "raw"],
    attrs: []
  },
  wrapper: {
    label: "外层容器",
    accepts: ["section", "raw"],
    attrs: ["background-color", "padding"]
  },
  section: {
    label: "区块",
    accepts: ["column", "group", "raw"],
    attrs: ["background-color", "padding"]
  },
  column: {
    label: "列",
    accepts: ["text", "button", "image", "divider", "spacer", "social", "raw"],
    attrs: ["background-color", "padding", "width"]
  },
  group: {
    label: "组（并排多列）",
    accepts: ["column"],
    attrs: ["background-color", "padding"]
  },
  text: {
    label: "文本",
    accepts: [],
    attrs: ["color", "font-size", "line-height", "text-align", "padding"],
    hasText: true
  },
  image: {
    label: "图片",
    accepts: [],
    attrs: ["src", "alt", "width", "padding"]
  },
  button: {
    label: "按钮",
    accepts: [],
    attrs: ["href", "padding"],
    hasText: true
  },
  divider: {
    label: "分隔线",
    accepts: [],
    attrs: ["padding"]
  },
  spacer: {
    label: "留白",
    accepts: [],
    attrs: ["height"]
  },
  social: {
    label: "社交一行",
    accepts: [],
    attrs: ["padding"],
    hasText: true
  },
  raw: {
    label: "原始片段",
    accepts: [],
    attrs: [],
    hasText: true
  }
};
var BLOCK_ORDER = ["section", "column", "text", "button", "image", "divider", "spacer", "group", "social", "raw"];
function createTree() {
  return {
    schema: 1,
    root: { key: "root", type: "body", attrs: {}, children: [], text: "" }
  };
}
function normalizeTree(raw) {
  var src = raw;
  if (!src || typeof src !== "object" || !src.root) {
    return createTree();
  }
  return { schema: src.schema || 1, root: normalizeNode(src.root) };
}
function normalizeNode(n) {
  var node = n;
  return {
    key: String(node.key || ""),
    type: String(node.type || "text"),
    attrs: shallow(node.attrs),
    text: typeof node.text === "string" ? node.text : "",
    children: Array.isArray(node.children) ? node.children.map(normalizeNode) : []
  };
}
function shallow(v) {
  var dst = {};
  if (!v || typeof v !== "object") {
    return dst;
  }
  var src = v;
  Object.keys(src).forEach(function(k) {
    dst[k] = String(src[k]);
  });
  return dst;
}
function accepts(type) {
  var spec = BLOCK_SPEC[type];
  return spec && spec.accepts ? spec.accepts : [];
}
function clone(tree) {
  return JSON.parse(JSON.stringify(tree));
}
function findNode(tree, key) {
  var found = null;
  (function walk2(node, parent, index) {
    if (found) {
      return;
    }
    if (node.key === key) {
      found = { node, parent, index };
      return;
    }
    for (var i = 0; i < node.children.length; i++) {
      walk2(node.children[i], node, i);
      if (found) {
        return;
      }
    }
  })(tree.root, null, -1);
  return found;
}
var seq = 0;
function nextKey(type) {
  seq++;
  return type + "_" + Date.now().toString(36) + "_" + seq;
}
function addChild(tree, parentKey, type, position) {
  var next = clone(tree);
  var hit = findNode(next, parentKey);
  if (!hit) {
    return tree;
  }
  if (accepts(hit.node.type).indexOf(type) < 0) {
    return tree;
  }
  var node = { key: nextKey(type), type, attrs: defaultAttrs(type), text: defaultText(type), children: [] };
  if (typeof position === "number" && position >= 0 && position <= hit.node.children.length) {
    hit.node.children.splice(position, 0, node);
  } else {
    hit.node.children.push(node);
  }
  return next;
}
function defaultAttrs(type) {
  if (type === "text") {
    return { "font-size": "15px", "line-height": "1.7" };
  }
  if (type === "section" || type === "column") {
    return { padding: "16px" };
  }
  if (type === "button") {
    return { href: "https://" };
  }
  if (type === "image") {
    return { src: "", alt: "", width: "100%" };
  }
  if (type === "spacer") {
    return { height: "24" };
  }
  return {};
}
function defaultText(type) {
  if (type === "text") {
    return "在这里写正文，支持 {{.name}} 这样的变量。";
  }
  if (type === "button") {
    return "点这里";
  }
  if (type === "social") {
    return "关注我们";
  }
  if (type === "raw") {
    return "";
  }
  return "";
}
function removeNode(tree, key) {
  var next = clone(tree);
  var hit = findNode(next, key);
  if (!hit || !hit.parent) {
    return tree;
  }
  hit.parent.children.splice(hit.index, 1);
  return next;
}
function moveNode(tree, key, direction) {
  var next = clone(tree);
  var hit = findNode(next, key);
  if (!hit || !hit.parent) {
    return tree;
  }
  var target = hit.index + direction;
  if (target < 0 || target >= hit.parent.children.length) {
    return tree;
  }
  var list = hit.parent.children;
  var tmp = list[target];
  list[target] = list[hit.index];
  list[hit.index] = tmp;
  return next;
}
function setAttr(tree, key, attr, value) {
  var next = clone(tree);
  var hit = findNode(next, key);
  if (!hit) {
    return tree;
  }
  if (String(value || "").trim() === "") {
    delete hit.node.attrs[attr];
  } else {
    hit.node.attrs[attr] = String(value);
  }
  return next;
}
function setText(tree, key, text) {
  var next = clone(tree);
  var hit = findNode(next, key);
  if (!hit) {
    return tree;
  }
  hit.node.text = String(text || "");
  return next;
}
function toJSON(tree) {
  return { schema: 1, root: exportNode(tree.root) };
}
function exportNode(n) {
  var out = { key: n.key, type: n.type };
  if (n.attrs && Object.keys(n.attrs).length) {
    out.attrs = n.attrs;
  }
  if (n.text) {
    out.text = n.text;
  }
  if (n.children && n.children.length) {
    out.children = n.children.map(exportNode);
  }
  return out;
}
function walk(node, fn, depth) {
  fn(node, depth || 0);
  for (var i = 0; i < node.children.length; i++) {
    walk(node.children[i], fn, (depth || 0) + 1);
  }
}
export {
  BLOCK_ORDER,
  BLOCK_SPEC,
  accepts,
  addChild,
  clone,
  createTree,
  findNode,
  moveNode,
  nextKey,
  normalizeTree,
  removeNode,
  setAttr,
  setText,
  toJSON,
  walk
};
