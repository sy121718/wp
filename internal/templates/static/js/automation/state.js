// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
var FALLBACK_OUTLETS = {
  trigger: ["next"],
  delay: ["next"],
  email: ["next"],
  tag: ["next"],
  webhook: ["next"],
  filter: ["yes", "no"],
  list_status_branch: ["not_in_list", "active", "non_active"],
  end: []
};
var TERMINAL_TYPES = { end: true };
var HISTORY_MERGE_MS = 300;
var HISTORY_LIMIT = 100;
function createState(opts) {
  var meta = opts || {};
  return {
    entry: meta.entry || "n1",
    nodes: (meta.nodes || []).map(normalizeNode),
    nodeTypes: meta.nodeTypes || [],
    // 命令栈：past 是快照数组（含当前态之前的每一步），future 是重做栈。
    past: [],
    future: [],
    // 上一次 push 的时间戳：同类操作 300ms 内合并（拖拽会连续产生几十次 move）。
    lastStamp: 0,
    lastKind: ""
  };
}
function normalizeNode(n) {
  var out = {};
  var src = n.out || {};
  Object.keys(src).forEach(function(k) {
    out[k] = src[k];
  });
  if (!Object.keys(out).length) {
    if (n.next) {
      out.next = n.next;
    }
    if (n.yes) {
      out.yes = n.yes;
    }
    if (n.no) {
      out.no = n.no;
    }
  }
  return {
    key: String(n.key || ""),
    type: String(n.type || ""),
    params: shallow(n.params),
    out,
    x: typeof n.x === "number" ? n.x : 0,
    y: typeof n.y === "number" ? n.y : 0
  };
}
function shallow(v) {
  var dst = {};
  if (!v || typeof v !== "object") {
    return dst;
  }
  var src = v;
  Object.keys(src).forEach(function(k) {
    dst[k] = src[k];
  });
  return dst;
}
function outletsOf(state, nodeType) {
  for (var i = 0; i < state.nodeTypes.length; i++) {
    var t = state.nodeTypes[i];
    if (t.value === nodeType && t.outlets && t.outlets.length) {
      return t.outlets;
    }
  }
  return FALLBACK_OUTLETS[nodeType] || [];
}
function isTerminal(nodeType) {
  return !!TERMINAL_TYPES[nodeType];
}
function outletLabel(name) {
  return name || "";
}
function nodeByKey(state, key) {
  for (var i = 0; i < state.nodes.length; i++) {
    if (state.nodes[i].key === key) {
      return state.nodes[i];
    }
  }
  return null;
}
function snapshot(state) {
  return {
    entry: state.entry,
    nodes: state.nodes.map(function(n) {
      return {
        key: n.key,
        type: n.type,
        params: shallow(n.params),
        out: shallowOut(n.out),
        x: n.x,
        y: n.y
      };
    })
  };
}
function shallowOut(v) {
  var dst = {};
  Object.keys(v).forEach(function(k) {
    dst[k] = v[k];
  });
  return dst;
}
function pushHistory(state, kind) {
  var now = Date.now();
  if (kind && kind === state.lastKind && now - state.lastStamp < HISTORY_MERGE_MS) {
    state.lastStamp = now;
    return;
  }
  state.past.push(snapshot(state));
  if (state.past.length > HISTORY_LIMIT) {
    state.past.shift();
  }
  state.future = [];
  state.lastStamp = now;
  state.lastKind = kind || "";
}
function replaceNodes(state, nodes) {
  var next = Object.assign({}, state, { nodes });
  return next;
}
function moveNode(state, key, x, y) {
  pushHistory(state, "move");
  var next = state.nodes.map(function(n) {
    if (n.key !== key) {
      return n;
    }
    return Object.assign({}, n, {
      x: Math.max(0, Math.round(x)),
      y: Math.max(0, Math.round(y))
    });
  });
  return replaceNodes(state, next);
}
function addNode(state, type, at, fromOutlet) {
  pushHistory(state, "add");
  var key = freeKey(state, type);
  var node = {
    key,
    type,
    params: defaultParams(type),
    out: {},
    x: Math.max(0, Math.round(at && at.x || 0)),
    y: Math.max(0, Math.round(at && at.y || 0))
  };
  var nodes = state.nodes.concat([node]);
  var next = replaceNodes(state, nodes);
  if (fromOutlet && fromOutlet.from && fromOutlet.outlet) {
    next = connect(next, fromOutlet.from, fromOutlet.outlet, key);
  }
  return { state: next, key };
}
function defaultParams(type) {
  if (type === "delay") {
    return { minutes: 60 };
  }
  if (type === "filter") {
    return { mode: "all", conditions: [] };
  }
  if (type === "tag") {
    return { add: [] };
  }
  if (type === "ab_test") {
    return { variants: [{ id: "v1", name: "A", weight: 50 }, { id: "v2", name: "B", weight: 50 }] };
  }
  return {};
}
function freeKey(state, type) {
  var used = {};
  for (var i = 0; i < state.nodes.length; i++) {
    used[state.nodes[i].key] = true;
  }
  var base = type === "end" ? "end" : "n";
  for (var n = 1; n < 1e3; n++) {
    var candidate = base === "end" ? n === 1 ? "end" : "end" + n : base + n;
    if (!used[candidate]) {
      return candidate;
    }
  }
  return base + Date.now();
}
function removeNode(state, key) {
  pushHistory(state, "remove");
  var nodes = state.nodes.filter(function(n) {
    return n.key !== key;
  }).map(function(n) {
    var out = {};
    Object.keys(n.out).forEach(function(k) {
      if (n.out[k] !== key) {
        out[k] = n.out[k];
      }
    });
    return Object.assign({}, n, { out });
  });
  return replaceNodes(state, nodes);
}
function connect(state, from, outlet, to) {
  if (!from || !to || from === to) {
    return state;
  }
  var changed = false;
  var nodes = state.nodes.map(function(n) {
    if (n.key !== from) {
      return n;
    }
    changed = true;
    var out = shallowOut(n.out);
    out[outlet] = to;
    return Object.assign({}, n, { out });
  });
  if (!changed) {
    return state;
  }
  return replaceNodes(state, nodes);
}
function disconnect(state, from, outlet) {
  var changed = false;
  var nodes = state.nodes.map(function(n) {
    if (n.key !== from || !n.out[outlet]) {
      return n;
    }
    changed = true;
    var out = shallowOut(n.out);
    delete out[outlet];
    return Object.assign({}, n, { out });
  });
  if (!changed) {
    return state;
  }
  return replaceNodes(state, nodes);
}
function insertOnEdge(state, from, outlet, type) {
  var target = null;
  var src = nodeByKey(state, from);
  if (src) {
    target = src.out[outlet] || null;
  }
  if (!target) {
    return { state, key: "" };
  }
  var mid = null;
  if (src) {
    mid = { x: (src.x || 0) + 220, y: src.y || 0 };
  }
  var added = addNode(state, type, mid || { x: 0, y: 0 }, null);
  var next = connect(added.state, from, outlet, added.key);
  if (outletsOf(next, type).length) {
    next = connect(next, added.key, outletsOf(next, type)[0], target);
  }
  return { state: next, key: added.key };
}
function setParams(state, key, params) {
  pushHistory(state, "params");
  var nodes = state.nodes.map(function(n) {
    if (n.key !== key) {
      return n;
    }
    return Object.assign({}, n, { params: shallow(params) });
  });
  return replaceNodes(state, nodes);
}
function setEntry(state, key) {
  pushHistory(state, "entry");
  return Object.assign({}, state, { entry: key });
}
function undo(state) {
  if (!state.past.length) {
    return state;
  }
  var past = state.past.slice();
  var prev = past.pop();
  var future = state.future.concat([snapshot(state)]);
  var next = Object.assign({}, state, { past, future, lastKind: "", lastStamp: 0 });
  next.nodes = prev.nodes.map(normalizeNode);
  next.entry = prev.entry;
  return next;
}
function redo(state) {
  if (!state.future.length) {
    return state;
  }
  var future = state.future.slice();
  var nextSnap = future.pop();
  var past = state.past.concat([snapshot(state)]);
  var next = Object.assign({}, state, { past, future, lastKind: "", lastStamp: 0 });
  next.nodes = nextSnap.nodes.map(normalizeNode);
  next.entry = nextSnap.entry;
  return next;
}
function canUndo(state) {
  return state.past.length > 0;
}
function canRedo(state) {
  return state.future.length > 0;
}
function toDefinition(state) {
  var nodes = state.nodes.map(function(n) {
    var out = {};
    Object.keys(n.out).forEach(function(k) {
      if (n.out[k]) {
        out[k] = n.out[k];
      }
    });
    var item = { key: n.key, type: n.type, out, x: n.x, y: n.y };
    if (n.params && Object.keys(n.params).length) {
      item.params = n.params;
    }
    return item;
  });
  return { schema: 2, entry: state.entry, nodes };
}
function sameAsDefinition(state, def) {
  if (!def || !def.nodes) {
    return false;
  }
  var a = JSON.stringify(toDefinition(state));
  var b = JSON.stringify({ schema: 2, entry: def.entry, nodes: def.nodes });
  return a === b;
}
export {
  addNode,
  canRedo,
  canUndo,
  connect,
  createState,
  disconnect,
  insertOnEdge,
  isTerminal,
  moveNode,
  nodeByKey,
  outletLabel,
  outletsOf,
  redo,
  removeNode,
  sameAsDefinition,
  setEntry,
  setParams,
  snapshot,
  toDefinition,
  undo
};
