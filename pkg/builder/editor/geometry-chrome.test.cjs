const { test } = require("node:test");
const assert = require("node:assert/strict");
const g = require("./src/js/editor/geometry-chrome.ts");
test("四边翻转与铺满视口安全带共用定位函数", () => {
  const viewport = { x: 100, y: 100, width: 800, height: 600 },
    size = { width: 260, height: 30 },
    safe = { x: 100, y: 50, width: 800, height: 40 };
  for (const target of [
    { x: 100, y: 100, width: 100, height: 80 },
    { x: 790, y: 100, width: 110, height: 80 },
    { x: 100, y: 620, width: 100, height: 80 },
    { x: 790, y: 620, width: 110, height: 80 },
  ]) {
    const r = g.chromePlacement(target, size, viewport, safe);
    assert.equal(r.placement, "outside");
    assert.ok(
      !(
        r.x < target.x + target.width &&
        r.x + r.width > target.x &&
        r.y < target.y + target.height &&
        r.y + r.height > target.y
      ),
    );
  }
  assert.equal(
    g.chromePlacement(
      viewport,
      size,
      { x: 0, y: 0, width: 1000, height: 800 },
      safe,
    ).placement,
    "outside",
  );
  assert.equal(
    g.chromePlacement(viewport, size, viewport, safe).placement,
    "safe",
  );
});
test("手柄视觉内缩不改变真实锚点；父坐标只作一次转换", () => {
  assert.deepEqual(g.handlePosition("se", 200, 100), {
    size: 10,
    x: 190,
    y: 90,
  });
  assert.deepEqual(g.handlePosition("nw", 200, 100), { size: 10, x: 0, y: 0 });
  assert.deepEqual(
    g.framePoint(
      { x: 140, y: 220 },
      { x: 40, y: 20, width: 400, height: 300 },
      800,
      600,
    ),
    { x: 200, y: 400 },
  );
});
test("极小组件四角仍分别可命中", () => {
  const ps = ["nw", "ne", "se", "sw"].map((h) => g.handlePosition(h, 20, 20));
  assert.equal(new Set(ps.map((p) => p.x + ":" + p.y)).size, 4);
  assert.equal(g.handlePosition("se", 6, 6).size, 1.5);
});
