// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
var COL_W = 220;
var ROW_H = 120;
var START_X = 40;
var START_Y = 40;
function layout(nodes, entry, existing) {
  var pos = {};
  var keep = existing || {};
  var list = nodes || [];
  var byKey = {};
  for (var i = 0; i < list.length; i++) {
    byKey[list[i].key] = list[i];
  }
  var depth = {};
  var queue = [];
  if (entry && byKey[entry]) {
    depth[entry] = 0;
    queue.push(entry);
  }
  while (queue.length) {
    var cur = queue.shift();
    var targets = edgesOf(byKey[cur]);
    for (var t = 0; t < targets.length; t++) {
      var to = targets[t];
      if (!byKey[to] || depth[to] !== void 0) {
        continue;
      }
      depth[to] = depth[cur] + 1;
      queue.push(to);
    }
  }
  var maxDepth = 0;
  for (var k in depth) {
    if (depth[k] > maxDepth) {
      maxDepth = depth[k];
    }
  }
  for (var j = 0; j < list.length; j++) {
    if (depth[list[j].key] === void 0) {
      depth[list[j].key] = maxDepth + 1;
    }
  }
  var keys = Object.keys(depth).sort(function(a, b) {
    if (depth[a] !== depth[b]) {
      return depth[a] - depth[b];
    }
    return a < b ? -1 : a > b ? 1 : 0;
  });
  var rowInLayer = {};
  for (var s = 0; s < keys.length; s++) {
    var key = keys[s];
    var layer = depth[key];
    var row = rowInLayer[layer] || 0;
    rowInLayer[layer] = row + 1;
    if (keep[key] && typeof keep[key].x === "number" && typeof keep[key].y === "number") {
      pos[key] = { x: keep[key].x, y: keep[key].y };
      continue;
    }
    pos[key] = { x: START_X + layer * COL_W, y: START_Y + row * ROW_H };
  }
  return pos;
}
function edgesOf(node) {
  if (!node) {
    return [];
  }
  var out = [];
  if (node.out && typeof node.out === "object") {
    Object.keys(node.out).forEach(function(k) {
      if (node.out[k]) {
        out.push(node.out[k]);
      }
    });
  }
  if (!out.length) {
    if (node.next) {
      out.push(node.next);
    }
    if (node.yes) {
      out.push(node.yes);
    }
    if (node.no) {
      out.push(node.no);
    }
  }
  return out;
}
export {
  COL_W,
  ROW_H,
  START_X,
  START_Y,
  layout
};
