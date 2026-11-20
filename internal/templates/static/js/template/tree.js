// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
import { BLOCK_SPEC, BLOCK_ORDER, accepts } from "./state.js";
function renderTree(tree, opts) {
  var o = opts || {};
  var doc = o.document || document;
  var frag = doc.createDocumentFragment();
  walkInto(frag, doc, tree.root, 0, o);
  return frag;
}
function walkInto(frag, doc, node, depth, opts) {
  if (node.type !== "body") {
    frag.appendChild(rowOf(doc, node, depth, opts));
  }
  for (var i = 0; i < node.children.length; i++) {
    walkInto(frag, doc, node.children[i], node.type === "body" ? 0 : depth + 1, opts);
  }
}
function rowOf(doc, node, depth, opts) {
  var spec = BLOCK_SPEC[node.type] || { label: node.type };
  var row = doc.createElement("div");
  row.className = "tpl-tree-row";
  row.setAttribute("data-key", node.key);
  row.setAttribute("data-depth", String(depth));
  row.style.paddingLeft = depth * 14 + 6 + "px";
  if (node.key === opts.selected) {
    row.setAttribute("data-selected", "1");
  }
  row.setAttribute("role", "treeitem");
  row.setAttribute("tabindex", "0");
  var label = doc.createElement("span");
  label.className = "tpl-tree-label";
  label.textContent = spec.label || node.type;
  row.appendChild(label);
  if (spec.hasText && node.text) {
    var brief = doc.createElement("span");
    brief.className = "tpl-tree-brief";
    brief.textContent = node.text.length > 24 ? node.text.slice(0, 24) + "…" : node.text;
    row.appendChild(brief);
  }
  var actions = doc.createElement("span");
  actions.className = "tpl-tree-actions";
  if (accepts(node.type).length) {
    actions.appendChild(actionBtn(doc, "+", "add child block", function() {
      if (opts.onAdd) {
        opts.onAdd(node.key);
      }
    }));
  }
  actions.appendChild(actionBtn(doc, "↑", "move up", function() {
    if (opts.onMove) {
      opts.onMove(node.key, -1);
    }
  }));
  actions.appendChild(actionBtn(doc, "↓", "move down", function() {
    if (opts.onMove) {
      opts.onMove(node.key, 1);
    }
  }));
  actions.appendChild(actionBtn(doc, "×", "delete block", function() {
    if (opts.onDelete) {
      opts.onDelete(node.key);
    }
  }));
  row.appendChild(actions);
  row.addEventListener("click", function(ev) {
    var target = ev.target;
    if (target.closest && target.closest(".tpl-tree-actions")) {
      return;
    }
    if (opts.onSelect) {
      opts.onSelect(node.key);
    }
  });
  row.addEventListener("keydown", function(ev) {
    if (ev.key === "Enter" || ev.key === " ") {
      ev.preventDefault();
      if (opts.onSelect) {
        opts.onSelect(node.key);
      }
    }
  });
  return row;
}
function actionBtn(doc, text, label, fn) {
  var b = doc.createElement("button");
  b.type = "button";
  b.className = "tpl-tree-btn";
  b.textContent = text;
  b.setAttribute("aria-label", label);
  b.title = label;
  b.addEventListener("click", function(ev) {
    ev.stopPropagation();
    fn();
  });
  return b;
}
function addableTypes(parentType) {
  var allowed = accepts(parentType);
  return BLOCK_ORDER.filter(function(t) {
    return allowed.indexOf(t) >= 0;
  });
}
export {
  addableTypes,
  renderTree
};
