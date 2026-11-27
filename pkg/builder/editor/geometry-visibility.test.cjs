const test = require("node:test");
const assert = require("node:assert/strict");
const file = "./src/js/editor/geometry-visibility.ts";
const rect = (left, top, right, bottom) => ({ left, top, right, bottom });
test("后代按单轴裁剪，visible保留真正越界", async () => {
  const { clipRect } = require(file);
  assert.deepEqual(
    clipRect(rect(-30, -20, 130, 120), [
      { rect: rect(0, 0, 100, 100), x: true, y: false },
    ]),
    rect(0, -20, 100, 120),
  );
  assert.deepEqual(
    clipRect(rect(-30, -20, 130, 120), [
      { rect: rect(0, 0, 100, 100), x: false, y: false },
    ]),
    rect(-30, -20, 130, 120),
  );
});
test("文本部分裁剪与完全裁剪空盒", async () => {
  const { clipRect } = require(file);
  const clips = [{ rect: rect(0, 0, 100, 100), x: true, y: true }];
  assert.deepEqual(clipRect(rect(-5, 10, 20, 30), clips), rect(0, 10, 20, 30));
  assert.equal(clipRect(rect(-50, 10, -1, 30), clips), null);
});
test("缩放祖先client盒不把边框当可见窗口", async () => {
  const { clientRect } = require(file);
  assert.deepEqual(
    clientRect({
      getBoundingClientRect: () => ({
        left: 10,
        top: 20,
        width: 220,
        height: 120,
      }),
      offsetWidth: 110,
      offsetHeight: 60,
      clientLeft: 5,
      clientTop: 5,
      clientWidth: 100,
      clientHeight: 50,
    }),
    rect(20, 30, 220, 130),
  );
});
