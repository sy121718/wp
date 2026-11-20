// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
import { outletsOf, isTerminal } from "./state.js";
var NODE_W = 180;
var NODE_H = 64;
var HTML_ESCAPE_RE = /[&<>"']/g;
var HTML_ESCAPE_MAP = { "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" };
function escapeHTML(s) {
  return String(s === void 0 || s === null ? "" : s).replace(HTML_ESCAPE_RE, function(c) {
    return HTML_ESCAPE_MAP[c];
  });
}
function nodeLabel(state, type) {
  for (var i = 0; i < state.nodeTypes.length; i++) {
    if (state.nodeTypes[i].value === type) {
      return state.nodeTypes[i].label || type;
    }
  }
  return type;
}
function nodeParamText(node) {
  var p = node.params || {};
  if (node.type === "delay") {
    return p.minutes ? p.minutes + " min" : "";
  }
  if (node.type === "email") {
    return String(p.template_key || "");
  }
  if (node.type === "tag") {
    return joinList(p.add) + (joinList(p.remove) ? " / -" + joinList(p.remove) : "");
  }
  if (node.type === "filter") {
    var conds = Array.isArray(p.conditions) ? p.conditions : [];
    return (p.mode === "any" ? "any: " : "") + conds.map(conditionText).join(" & ");
  }
  if (node.type === "list_status_branch") {
    return "status";
  }
  if (node.type === "ab_test") {
    var vs = Array.isArray(p.variants) ? p.variants : [];
    return vs.map(function(v) {
      return v.id + "=" + v.weight + "%";
    }).join(" ");
  }
  if (node.type === "webhook") {
    return String(p.url || "");
  }
  return "";
}
function joinList(v) {
  if (Object.prototype.toString.call(v) === "[object Array]") {
    return v.join(", ");
  }
  return "";
}
function conditionText(c) {
  if (typeof c === "string") {
    return c;
  }
  if (c && typeof c === "object") {
    var cond = c;
    return String(cond.field || "") + " " + String(cond.op || "") + " " + String(cond.value === void 0 ? "" : cond.value);
  }
  return "";
}
function renderNodes(state, opts) {
  var o = opts || {};
  var doc = o.document || (typeof document !== "undefined" ? document : null);
  if (!doc) {
    return null;
  }
  var frag = doc.createDocumentFragment();
  for (var i = 0; i < state.nodes.length; i++) {
    var n = state.nodes[i];
    var el = doc.createElement("div");
    el.className = "auto-node";
    el.setAttribute("data-key", n.key);
    el.setAttribute("data-type", n.type);
    el.setAttribute("tabindex", "0");
    el.setAttribute("role", "button");
    el.style.left = (n.x || 0) + "px";
    el.style.top = (n.y || 0) + "px";
    el.style.width = NODE_W + "px";
    if (n.key === o.selected) {
      el.setAttribute("data-selected", "1");
    }
    if (o.disabledTypes && o.disabledTypes[n.type]) {
      el.setAttribute("data-disabled", "1");
    }
    el.setAttribute("aria-label", ariaOf(state, n, n.key === (o.entry || state.entry)));
    var entryMark = n.key === (o.entry || state.entry) ? '<span class="auto-node-entry">' + escapeHTML(o.entryLabel || "entry") + "</span>" : "";
    var param = nodeParamText(n);
    el.innerHTML = entryMark + '<div class="auto-node-key">' + escapeHTML(n.key) + '</div><div class="auto-node-type">' + escapeHTML(nodeLabel(state, n.type)) + "</div>" + (param ? '<div class="auto-node-param">' + escapeHTML(param) + "</div>" : "");
    frag.appendChild(el);
  }
  return frag;
}
function ariaOf(state, n, isEntry) {
  var parts = [n.key, nodeLabel(state, n.type)];
  if (isEntry) {
    parts.push("entry");
  }
  var p = nodeParamText(n);
  if (p) {
    parts.push(p);
  }
  return parts.join(", ");
}
function renderPorts(state, opts) {
  var o = opts || {};
  var doc = o.document || (typeof document !== "undefined" ? document : null);
  if (!doc) {
    return null;
  }
  var frag = doc.createDocumentFragment();
  for (var i = 0; i < state.nodes.length; i++) {
    var n = state.nodes[i];
    if (isTerminal(n.type)) {
      continue;
    }
    var names = outletsOf(state, n.type);
    for (var j = 0; j < names.length; j++) {
      var name = names[j];
      if (n.out[name]) {
        continue;
      }
      var btn = doc.createElement("button");
      btn.type = "button";
      btn.className = "auto-port";
      btn.setAttribute("data-from", n.key);
      btn.setAttribute("data-outlet", name);
      btn.setAttribute("aria-label", "add node after " + name);
      btn.textContent = "+";
      btn.style.left = (n.x || 0) + NODE_W + "px";
      btn.style.top = (n.y || 0) + portOffset(state, n, j, names.length) + "px";
      frag.appendChild(btn);
    }
  }
  return frag;
}
function portOffset(state, node, index, total) {
  if (total <= 1) {
    return NODE_H / 2 - 12;
  }
  var span = NODE_H - 24;
  return 12 + span * index / (total - 1);
}
function renderEdges(state, opts) {
  var o = opts || {};
  var byKey = {};
  var nodes = state.nodes;
  for (var i = 0; i < nodes.length; i++) {
    byKey[nodes[i].key] = nodes[i];
  }
  var html = '<defs><marker id="autoArrow" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="7" markerHeight="7" orient="auto-start-reverse"><path d="M 0 0 L 10 5 L 0 10 z"></path></marker></defs>';
  for (var k = 0; k < nodes.length; k++) {
    var n = nodes[k];
    var names = Object.keys(n.out || {});
    for (var e = 0; e < names.length; e++) {
      var outlet = names[e];
      var to = n.out[outlet];
      var target = byKey[to];
      if (!target) {
        continue;
      }
      var d = edgePath(n, target);
      var cls = "edge" + (outlet === "yes" ? " edge-yes" : outlet === "no" ? " edge-no" : "");
      html += '<g class="auto-edge" data-from="' + escapeHTML(n.key) + '" data-outlet="' + escapeHTML(outlet) + '"><path class="' + cls + '" d="' + d + '" marker-end="url(#autoArrow)"></path><path class="edge-hit" d="' + d + '"></path></g>';
    }
  }
  return html;
}
function edgePath(from, to) {
  var x1 = (from.x || 0) + NODE_W;
  var y1 = (from.y || 0) + NODE_H / 2;
  var x2 = to.x || 0;
  var y2 = (to.y || 0) + NODE_H / 2;
  if (x2 < x1) {
    x1 = from.x || 0;
    x2 = (to.x || 0) + NODE_W;
  }
  var dx = Math.max(40, Math.abs(x2 - x1) / 2);
  return "M " + x1 + " " + y1 + " C " + (x1 + dx) + " " + y1 + ", " + (x2 - dx) + " " + y2 + ", " + x2 + " " + y2;
}
function renderMiniMap(state, opts) {
  var o = opts || {};
  var w = o.width || 160;
  var h = o.height || 100;
  var nodes = state.nodes || [];
  if (!nodes.length) {
    return "";
  }
  var minX = Infinity, minY = Infinity, maxX = -Infinity, maxY = -Infinity;
  for (var i = 0; i < nodes.length; i++) {
    var n = nodes[i];
    minX = Math.min(minX, n.x || 0);
    minY = Math.min(minY, n.y || 0);
    maxX = Math.max(maxX, (n.x || 0) + NODE_W);
    maxY = Math.max(maxY, (n.y || 0) + NODE_H);
  }
  var pad = 20;
  var spanX = Math.max(1, maxX - minX + pad * 2);
  var spanY = Math.max(1, maxY - minY + pad * 2);
  var scale = Math.min(w / spanX, h / spanY);
  var offsetX = (w - spanX * scale) / 2;
  var offsetY = (h - spanY * scale) / 2;
  var box = "";
  for (var j = 0; j < nodes.length; j++) {
    var m = nodes[j];
    var rx = offsetX + ((m.x || 0) - minX + pad) * scale;
    var ry = offsetY + ((m.y || 0) - minY + pad) * scale;
    var cls = m.key === o.selected ? "mini-node mini-selected" : "mini-node";
    box += '<rect class="' + cls + '" x="' + rx.toFixed(1) + '" y="' + ry.toFixed(1) + '" width="' + (NODE_W * scale).toFixed(1) + '" height="' + (NODE_H * scale).toFixed(1) + '" rx="2"></rect>';
  }
  return '<svg class="auto-mini-svg" viewBox="0 0 ' + w + " " + h + '" width="' + w + '" height="' + h + '" aria-hidden="true">' + box + "</svg>";
}
function edgeMidpoint(from, to) {
  var x1 = (from.x || 0) + NODE_W;
  var y1 = (from.y || 0) + NODE_H / 2;
  var x2 = to.x || 0;
  var y2 = (to.y || 0) + NODE_H / 2;
  if (x2 < x1) {
    x1 = from.x || 0;
    x2 = (to.x || 0) + NODE_W;
  }
  return { x: (x1 + x2) / 2, y: (y1 + y2) / 2 };
}
export {
  NODE_H,
  NODE_W,
  edgeMidpoint,
  edgePath,
  escapeHTML,
  nodeLabel,
  nodeParamText,
  renderEdges,
  renderMiniMap,
  renderNodes,
  renderPorts
};
