// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
import { readJSON, parseParam, PARAM_HINT_FALLBACK } from "./graph.js";
import {
  createState,
  nodeByKey,
  outletsOf,
  isTerminal,
  addNode,
  removeNode,
  moveNode,
  connect,
  disconnect,
  insertOnEdge,
  setParams,
  undo,
  redo,
  canUndo,
  canRedo,
  toDefinition,
  snapshot
} from "./state.js";
import { layout, COL_W } from "./layout.js";
import {
  renderNodes,
  renderPorts,
  renderEdges,
  renderMiniMap,
  nodeLabel,
  NODE_W,
  NODE_H
} from "./render.js";
import { openPalette, openEdgeMenu } from "./menu.js";
var rawNodes = readJSON("autoNodes", []) || [];
var meta = readJSON("autoMeta", {});
function targetOf(ev) {
  return ev.target instanceof Element ? ev.target : null;
}
var canvasEl = document.getElementById("autoCanvas");
if (!canvasEl) {
  canvasEl = document.createElement("div");
  canvasEl.className = "auto-canvas";
  canvasEl.id = "autoCanvas";
  document.body.appendChild(canvasEl);
}
var svgEl = document.getElementById("autoEdges");
if (!svgEl) {
  svgEl = document.createElementNS("http://www.w3.org/2000/svg", "svg");
  svgEl.setAttribute("id", "autoEdges");
  canvasEl.appendChild(svgEl);
}
var stageEl = document.getElementById("autoStage");
if (!stageEl) {
  stageEl = document.createElement("div");
  stageEl.id = "autoStage";
  stageEl.className = "auto-stage";
  canvasEl.appendChild(stageEl);
}
if (!svgEl.parentNode || svgEl.parentNode !== stageEl) {
  stageEl.insertBefore(svgEl, stageEl.firstChild);
}
var nodesLayer = document.getElementById("autoNodesLayer");
if (!nodesLayer) {
  nodesLayer = document.createElement("div");
  nodesLayer.id = "autoNodesLayer";
  nodesLayer.className = "auto-nodes-layer";
  stageEl.appendChild(nodesLayer);
}
var portsLayer = document.getElementById("autoPortsLayer");
if (!portsLayer) {
  portsLayer = document.createElement("div");
  portsLayer.id = "autoPortsLayer";
  portsLayer.className = "auto-ports-layer";
  stageEl.appendChild(portsLayer);
}
var statusEl = document.getElementById("autoStatus");
var sideEl = document.getElementById("autoSide");
var sideHint = document.getElementById("autoSideHint");
var propForm = document.getElementById("autoNodeForm");
var miniMapEl = document.getElementById("autoMiniMap");
var undoBtn = document.getElementById("autoUndo");
var redoBtn = document.getElementById("autoRedo");
var fitBtn = document.getElementById("autoFit");
var nameEl = document.getElementById("autoName");
var triggerEl = document.getElementById("autoTrigger");
var saveBarBtn = document.getElementById("autoSave");
var state = createState({
  entry: meta.entry,
  nodes: rawNodes,
  nodeTypes: (meta.nodeTypes || []).map(function(node) {
    return { ...node, outlets: node.outlets || [] };
  })
});
var savedDef = snapshot(state);
var selected = null;
var dirty = false;
var disabledTypes = {};
(meta.nodeTypes || []).forEach(function(t) {
  if (t.disabled) {
    disabledTypes[t.value] = t.disabledReason || true;
  }
});
function setStatus(msg) {
  if (statusEl) {
    statusEl.textContent = msg || "";
  }
}
function markDirty() {
  dirty = true;
  setStatus("有未保存的改动（Ctrl+S 保存）");
}
function draw() {
  var pos = layout(state.nodes, state.entry, existingPositions());
  state.nodes.forEach(function(n) {
    var p = pos[n.key];
    if (p) {
      n.x = p.x;
      n.y = p.y;
    }
  });
  var frag = renderNodes(state, { selected, entry: state.entry, disabledTypes });
  if (frag) {
    nodesLayer.innerHTML = "";
    nodesLayer.appendChild(frag);
  }
  var ports = renderPorts(state, {});
  if (ports) {
    portsLayer.innerHTML = "";
    portsLayer.appendChild(ports);
  }
  svgEl.innerHTML = renderEdges(state, {});
  var w = 0, h = 0;
  state.nodes.forEach(function(n) {
    w = Math.max(w, (n.x || 0) + NODE_W + 60);
    h = Math.max(h, (n.y || 0) + NODE_H + 60);
  });
  stageEl.style.width = Math.max(600, w) + "px";
  stageEl.style.height = Math.max(400, h) + "px";
  svgEl.setAttribute("width", String(Math.max(600, w)));
  svgEl.setAttribute("height", String(Math.max(400, h)));
  if (miniMapEl) {
    miniMapEl.innerHTML = renderMiniMap(state, { selected });
  }
  if (undoBtn) {
    undoBtn.disabled = !canUndo(state);
  }
  if (redoBtn) {
    redoBtn.disabled = !canRedo(state);
  }
  fillSidePanel();
}
function existingPositions() {
  var keep = {};
  state.nodes.forEach(function(n) {
    if (typeof n.x === "number" && typeof n.y === "number") {
      keep[n.key] = { x: n.x, y: n.y };
    }
  });
  return keep;
}
function nodeEl(key) {
  return nodesLayer.querySelector('.auto-node[data-key="' + cssEscape(key) + '"]');
}
var CSS_ESCAPE_RE = /(["\\])/g;
function cssEscape(s) {
  return String(s).replace(CSS_ESCAPE_RE, "\\$1");
}
function fillSidePanel() {
  if (!propForm) {
    return;
  }
  var locked = meta.structureEditable === false;
  if (!selected) {
    propForm.hidden = true;
    if (sideHint) {
      sideHint.hidden = false;
    }
    return;
  }
  const n = nodeByKey(state, selected);
  if (!n) {
    selected = null;
    propForm.hidden = true;
    return;
  }
  propForm.hidden = false;
  if (sideHint) {
    sideHint.hidden = true;
  }
  var kEl = document.getElementById("fKey");
  var tEl = document.getElementById("fType");
  var pEl = document.getElementById("fParam");
  var pHint = document.getElementById("fParamHint");
  if (kEl) {
    kEl.value = n.key;
  }
  if (tEl) {
    tEl.value = nodeLabel(state, n.type);
  }
  if (pEl) {
    pEl.value = paramInputText(n);
    pEl.disabled = locked;
  }
  if (pHint) {
    pHint.textContent = PARAM_HINT_FALLBACK[n.type] || "";
  }
  const outletBox = document.getElementById("fOutlets");
  if (outletBox) {
    outletBox.innerHTML = "";
    var names = outletsOf(state, n.type);
    names.forEach(function(name) {
      var row = document.createElement("p");
      row.className = "auto-outlet-row";
      var label = document.createElement("label");
      label.textContent = name;
      const sel = document.createElement("select");
      sel.className = "form-select";
      sel.setAttribute("data-outlet", name);
      sel.disabled = locked;
      var none = document.createElement("option");
      none.value = "";
      none.textContent = "—";
      sel.appendChild(none);
      state.nodes.forEach(function(other) {
        if (other.key === n.key) {
          return;
        }
        var opt = document.createElement("option");
        opt.value = other.key;
        opt.textContent = other.key;
        if (n.out[name] === other.key) {
          opt.selected = true;
        }
        sel.appendChild(opt);
      });
      sel.addEventListener("change", function() {
        if (sel.value) {
          apply(connect(state, n.key, name, sel.value));
        } else {
          apply(disconnect(state, n.key, name));
        }
      });
      label.appendChild(sel);
      row.appendChild(label);
      outletBox.appendChild(row);
    });
  }
  var delBtn = document.getElementById("autoDeleteNode");
  if (delBtn) {
    delBtn.hidden = locked || isTerminal(n.type) === false && n.key === state.entry;
  }
  if (delBtn) {
    delBtn.disabled = locked || n.key === state.entry;
  }
}
function paramInputText(n) {
  var p = n.params || {};
  if (n.type === "delay") {
    return p.minutes ? String(p.minutes) : "";
  }
  if (n.type === "email") {
    return String(p.template_key || "");
  }
  if (n.type === "tag") {
    var add = Array.isArray(p.add) ? p.add : [];
    var remove = Array.isArray(p.remove) ? p.remove : [];
    return add.join(", ") + (remove.length ? " - " + remove.join(", ") : "");
  }
  if (n.type === "filter") {
    var conds = Array.isArray(p.conditions) ? p.conditions : [];
    return conds.map(function(c) {
      if (typeof c === "string") {
        return c;
      }
      return c.field + " " + c.op + " " + c.value;
    }).join(", ");
  }
  if (n.type === "webhook") {
    return String(p.url || "");
  }
  return "";
}
function apply(next) {
  if (next === state) {
    return;
  }
  state = next;
  markDirty();
  draw();
}
function select(key) {
  selected = key;
  draw();
}
function paletteTypes() {
  return (meta.nodeTypes || []).map(function(t) {
    return {
      value: t.value,
      label: t.label,
      hint: t.hint,
      disabled: !!disabledTypes[t.value],
      disabledReason: typeof disabledTypes[t.value] === "string" ? disabledTypes[t.value] : ""
    };
  });
}
function viewportCenter() {
  var rect = canvasEl.getBoundingClientRect();
  return {
    x: canvasEl.scrollLeft + rect.width / 2 - NODE_W / 2,
    y: canvasEl.scrollTop + rect.height / 2 - NODE_H / 2
  };
}
function addAt(type, at, fromOutlet) {
  if (disabledTypes[type]) {
    setStatus("该节点类型当前不可用：" + (typeof disabledTypes[type] === "string" ? disabledTypes[type] : "未配置"));
    return;
  }
  var res = addNode(state, type, at, fromOutlet);
  state = res.state;
  selected = res.key;
  markDirty();
  draw();
}
function openPaletteAt(x, y, fromOutlet, anchor) {
  openPalette({
    types: paletteTypes(),
    x,
    y,
    anchor,
    title: fromOutlet ? "连接出口 " + fromOutlet.outlet : "添加节点",
    onPick: function(type) {
      var at = fromOutlet ? null : viewportCenter();
      if (fromOutlet) {
        var src = nodeByKey(state, fromOutlet.from);
        at = src ? { x: (src.x || 0) + COL_W, y: src.y || 0 } : viewportCenter();
      }
      addAt(type, at, fromOutlet);
    }
  });
}
document.addEventListener("click", function(ev) {
  var target = targetOf(ev);
  var btn = target && target.closest ? target.closest("[data-palette-type]") : null;
  if (!btn) {
    return;
  }
  ev.preventDefault();
  addAt(btn.getAttribute("data-palette-type") || "", viewportCenter(), null);
});
portsLayer.addEventListener("click", function(ev) {
  var target = targetOf(ev);
  var btn = target && target.closest ? target.closest(".auto-port") : null;
  if (!btn) {
    return;
  }
  ev.preventDefault();
  ev.stopPropagation();
  var rect = btn.getBoundingClientRect();
  openPaletteAt(rect.left, rect.bottom + 4, {
    from: btn.getAttribute("data-from") || "",
    outlet: btn.getAttribute("data-outlet") || ""
  }, btn);
});
var edgeHot = null;
svgEl.addEventListener("pointermove", function(ev) {
  var target = targetOf(ev);
  var g = target && target.closest ? target.closest(".auto-edge") : null;
  if (!g) {
    return;
  }
  edgeHot = { from: g.getAttribute("data-from") || "", outlet: g.getAttribute("data-outlet") || "" };
  if (edgeMenuOpen) {
    return;
  }
  var rect = canvasEl.getBoundingClientRect();
  showEdgeMenu(edgeHot, {
    x: Math.min(ev.clientX + 8, rect.right - 60),
    y: Math.min(ev.clientY + 8, rect.bottom - 44)
  });
});
var edgeMenuOpen = null;
function showEdgeMenu(edge, at) {
  var from = nodeByKey(state, edge.from);
  if (!from) {
    return;
  }
  edgeMenuOpen = openEdgeMenu({
    x: at.x,
    y: at.y,
    insertTitle: "在这条边中间插入节点",
    deleteTitle: "断开这条边",
    onInsert: function() {
      edgeMenuOpen = null;
      openPalette({
        types: paletteTypes(),
        x: at.x,
        y: at.y,
        title: "插入节点",
        onPick: function(type) {
          var res = insertOnEdge(state, edge.from, edge.outlet, type);
          if (res.state === state) {
            return;
          }
          state = res.state;
          selected = res.key || null;
          markDirty();
          draw();
        }
      });
    },
    onDelete: function() {
      edgeMenuOpen = null;
      apply(disconnect(state, edge.from, edge.outlet));
    }
  });
}
var drag = null;
nodesLayer.addEventListener("pointerdown", function(ev) {
  var target = targetOf(ev);
  var el = target && target.closest ? target.closest(".auto-node") : null;
  if (!el) {
    return;
  }
  if (meta.structureEditable === false) {
    select(el.getAttribute("data-key"));
    return;
  }
  var n = nodeByKey(state, el.getAttribute("data-key"));
  if (!n) {
    return;
  }
  drag = { key: n.key, el, startX: ev.clientX, startY: ev.clientY, origX: n.x, origY: n.y, moved: false };
  el.setAttribute("data-dragging", "1");
  if (el.setPointerCapture) {
    try {
      el.setPointerCapture(ev.pointerId);
    } catch (e) {
    }
  }
  select(n.key);
});
nodesLayer.addEventListener("pointermove", function(ev) {
  if (!drag) {
    return;
  }
  var dx = ev.clientX - drag.startX;
  var dy = ev.clientY - drag.startY;
  if (!drag.moved && Math.abs(dx) < 3 && Math.abs(dy) < 3) {
    return;
  }
  drag.moved = true;
  state = moveNode(state, drag.key, drag.origX + dx, drag.origY + dy);
  var n = nodeByKey(state, drag.key);
  if (n) {
    drag.el.style.left = n.x + "px";
    drag.el.style.top = n.y + "px";
  }
  svgEl.innerHTML = renderEdges(state, {});
  var ports = renderPorts(state, {});
  if (ports) {
    portsLayer.innerHTML = "";
    portsLayer.appendChild(ports);
  }
  ev.preventDefault();
});
function endDrag() {
  if (!drag) {
    return;
  }
  drag.el.removeAttribute("data-dragging");
  var moved = drag.moved;
  drag = null;
  if (moved) {
    markDirty();
  }
  draw();
}
nodesLayer.addEventListener("pointerup", endDrag);
nodesLayer.addEventListener("pointercancel", endDrag);
document.addEventListener("keydown", function(ev) {
  if ((ev.ctrlKey || ev.metaKey) && (ev.key === "s" || ev.key === "S")) {
    ev.preventDefault();
    saveStructure();
    return;
  }
  if ((ev.ctrlKey || ev.metaKey) && (ev.key === "z" || ev.key === "Z")) {
    ev.preventDefault();
    if (ev.shiftKey) {
      doRedo();
    } else {
      doUndo();
    }
    return;
  }
  if ((ev.ctrlKey || ev.metaKey) && (ev.key === "y" || ev.key === "Y")) {
    ev.preventDefault();
    doRedo();
    return;
  }
  var target = targetOf(ev);
  var tag = target && target.tagName || "";
  if (tag === "INPUT" || tag === "SELECT" || tag === "TEXTAREA") {
    return;
  }
  if ((ev.key === "Delete" || ev.key === "Backspace") && selected) {
    ev.preventDefault();
    deleteSelected();
    return;
  }
  if (!selected) {
    return;
  }
  var step = ev.shiftKey ? 40 : 8;
  var dx = 0, dy = 0;
  if (ev.key === "ArrowLeft") {
    dx = -step;
  } else if (ev.key === "ArrowRight") {
    dx = step;
  } else if (ev.key === "ArrowUp") {
    dy = -step;
  } else if (ev.key === "ArrowDown") {
    dy = step;
  } else {
    return;
  }
  ev.preventDefault();
  var n = nodeByKey(state, selected);
  if (!n) {
    return;
  }
  state = moveNode(state, n.key, n.x + dx, n.y + dy);
  markDirty();
  draw();
});
function deleteSelected() {
  if (!selected) {
    return;
  }
  if (meta.structureEditable === false) {
    setStatus("流程启用中，结构不可改。先暂停流程再改。");
    return;
  }
  var n = nodeByKey(state, selected);
  if (!n) {
    return;
  }
  if (n.key === state.entry) {
    setStatus("入口节点不能删除（换个入口再删它）。");
    return;
  }
  state = removeNode(state, selected);
  selected = null;
  markDirty();
  draw();
}
function doUndo() {
  var next = undo(state);
  if (next === state) {
    return;
  }
  state = next;
  if (selected && !nodeByKey(state, selected)) {
    selected = null;
  }
  markDirty();
  draw();
}
function doRedo() {
  var next = redo(state);
  if (next === state) {
    return;
  }
  state = next;
  if (selected && !nodeByKey(state, selected)) {
    selected = null;
  }
  markDirty();
  draw();
}
if (undoBtn) {
  undoBtn.addEventListener("click", doUndo);
}
if (redoBtn) {
  redoBtn.addEventListener("click", doRedo);
}
if (fitBtn) {
  fitBtn.addEventListener("click", function() {
    canvasEl.scrollTo(0, 0);
    var pos = layout(state.nodes, state.entry, {});
    state.nodes.forEach(function(n) {
      if (pos[n.key]) {
        n.x = pos[n.key].x;
        n.y = pos[n.key].y;
      }
    });
    markDirty();
    draw();
  });
}
if (miniMapEl) {
  miniMapEl.addEventListener("click", function(ev) {
    var rect = miniMapEl.getBoundingClientRect();
    var fx = Math.max(0, Math.min(1, (ev.clientX - rect.left) / rect.width));
    var fy = Math.max(0, Math.min(1, (ev.clientY - rect.top) / rect.height));
    var maxX = 0, maxY = 0;
    state.nodes.forEach(function(n) {
      maxX = Math.max(maxX, (n.x || 0) + NODE_W);
      maxY = Math.max(maxY, (n.y || 0) + NODE_H);
    });
    canvasEl.scrollTo(
      Math.max(0, fx * maxX - canvasEl.clientWidth / 2),
      Math.max(0, fy * maxY - canvasEl.clientHeight / 2)
    );
  });
}
function csrf() {
  var m = document.querySelector('meta[name="csrf-token"]');
  return m ? m.getAttribute("content") || "" : "";
}
function foldSidePanel() {
  if (!selected || !propForm) {
    return true;
  }
  var n = nodeByKey(state, selected);
  if (!n) {
    return true;
  }
  var pEl = document.getElementById("fParam");
  if (!pEl || pEl.disabled) {
    return true;
  }
  var parsed = parseParam(n.type, pEl.value);
  if (!parsed.ok) {
    setStatus("参数有问题：" + parsed.error);
    return false;
  }
  var changed = JSON.stringify(n.params) !== JSON.stringify(parsed.params);
  if (changed) {
    state = setParams(state, n.key, parsed.params);
  }
  return true;
}
function saveStructure() {
  if (meta.structureEditable === false) {
    setStatus("流程启用中，结构不可改。先暂停流程再保存 —— 改图会让正在跑的人走岔。");
    return;
  }
  if (!foldSidePanel()) {
    return;
  }
  var name = nameEl ? String(nameEl.value || "").trim() : meta.name || "";
  if (!name) {
    setStatus("请先填流程名称");
    if (nameEl) {
      nameEl.focus();
    }
    return;
  }
  var triggerType = triggerEl && triggerEl.value || meta.triggerType || "manual";
  var freqEl = document.getElementById("autoFrequency");
  var exitEl = document.getElementById("autoExitOnReply");
  void freqEl;
  void exitEl;
  setStatus("保存中…");
  fetch("/api/mail/automation/save", {
    method: "POST",
    headers: { "Content-Type": "application/json", "X-CSRF-Token": csrf() },
    credentials: "same-origin",
    body: JSON.stringify({
      id: meta.automationId || 0,
      name,
      description: meta.description || "",
      triggerType,
      // 触发条件**只在触发方式没变时**回传：它是流程级配置，不属于图。
      // 触发方式一改，旧条件就是错的（tag_added 的 {tag:vip} 留在 contact_created
      // 上会让 triggerParamsMatch 恒为 false —— 该流程此后永不触发）。
      triggerParams: triggerType === (meta.triggerType || "manual") ? meta.triggerParams || {} : {},
      definition: toDefinition(state)
    })
  }).then(function(r) {
    return r.json().catch(function() {
      return null;
    });
  }).then(function(body) {
    if (body && body.code === 200) {
      adoptSaved(body.data || {});
      dirty = false;
      setStatus("已保存" + (body.data && body.data.version ? "（版本 " + body.data.version + "）" : ""));
    } else {
      setStatus("保存失败：" + (body && body.message || "未知错误"));
    }
  })["catch"](function() {
    setStatus("保存失败：网络错误");
  });
}
function adoptSaved(item) {
  if (item.id) {
    meta.automationId = item.id;
    if (typeof window.history !== "undefined" && window.history.replaceState) {
      var url = new URL(window.location.href);
      url.searchParams.set("id", String(item.id));
      window.history.replaceState({}, "", url.toString());
    }
  }
  if (item.version) {
    meta.version = item.version;
  }
  if (item.status) {
    meta.status = item.status;
  }
  if (item.name) {
    meta.name = item.name;
  }
  if (item.triggerType) {
    meta.triggerType = item.triggerType;
  }
  var badge = document.getElementById("autoVersionBadge");
  if (badge) {
    badge.textContent = "v" + (item.version || 1) + " · " + (item.status || "draft");
  }
  savedDef = snapshot(state);
}
if (saveBarBtn) {
  saveBarBtn.addEventListener("click", saveStructure);
}
var savePosBtn = document.getElementById("autoSavePos");
if (savePosBtn) {
  savePosBtn.addEventListener("click", function() {
    var id = meta.automationId || 0;
    if (!id) {
      setStatus("流程还没保存过，先按「保存结构」建出流程。");
      return;
    }
    savePosBtn.disabled = true;
    setStatus("保存中…");
    var positions = {};
    state.nodes.forEach(function(n) {
      positions[n.key] = { x: n.x, y: n.y };
    });
    fetch("/api/mail/automation/layout", {
      method: "POST",
      headers: { "Content-Type": "application/json", "X-CSRF-Token": csrf() },
      credentials: "same-origin",
      body: JSON.stringify({ id, positions })
    }).then(function(r) {
      return r.json().catch(function() {
        return null;
      });
    }).then(function(body) {
      savePosBtn.disabled = false;
      if (body && body.code === 200) {
        setStatus("位置已保存（版本号不变）");
      } else {
        setStatus("保存失败：" + (body && body.message || "未知错误"));
      }
    })["catch"](function() {
      savePosBtn.disabled = false;
      setStatus("保存失败：网络错误");
    });
  });
}
if (propForm) {
  propForm.addEventListener("submit", function(ev) {
    ev.preventDefault();
    saveStructure();
  });
}
window.addEventListener("beforeunload", function(ev) {
  if (!dirty) {
    return;
  }
  ev.preventDefault();
  ev.returnValue = "";
});
draw();
if (meta.isNew || !state.nodes.length) {
  setStatus("按左栏添加节点，或点节点右侧的 + 连下一步。");
}
