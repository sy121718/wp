const test = require("node:test");
const assert = require("node:assert/strict");
const file = "./src/js/editor/geometry-visibility.ts";
const rect = (left, top, right, bottom) => ({ left, top, right, bottom });
function box(bounds, style = {}, parentElement = null) {
  const computed = {
    display: "block",
    visibility: "visible",
    opacity: "1",
    overflowX: "visible",
    overflowY: "visible",
    ...style,
  };
  return {
    tagName: "DIV",
    parentElement,
    childNodes: [],
    ownerDocument: { defaultView: { getComputedStyle: (el) => el.computed } },
    computed,
    getBoundingClientRect: () => ({
      ...bounds,
      width: bounds.right - bounds.left,
      height: bounds.bottom - bounds.top,
    }),
    offsetWidth: bounds.right - bounds.left,
    offsetHeight: bounds.bottom - bounds.top,
    clientWidth: bounds.right - bounds.left,
    clientHeight: bounds.bottom - bounds.top,
    clientLeft: 0,
    clientTop: 0,
    querySelectorAll: () => [],
    closest: () => null,
  };
}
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

test("离屏组件根受 slider 祖先滚动窗口裁剪", () => {
  const { visibleOverflow } = require(file);
  for (const width of [1096, 1025, 768, 375]) {
    const viewport = box(rect(8, 0, width - 8, 200), {
      overflowX: "auto",
      overflowY: "hidden",
    });
    const root = box(rect(width + 8, 0, width * 2 - 8, 200), {}, viewport);
    assert.deepEqual(visibleOverflow(root, width, 700), [0, 0, 0, 0]);
  }
});
test("组件根自身 overflow 和 visible 祖先不吞真实越界", () => {
  const { visibleOverflow } = require(file);
  const root = box(rect(90, 0, 140, 40), {
    overflowX: "hidden",
    overflowY: "hidden",
  });
  assert.deepEqual(visibleOverflow(root, 100, 100), [0, 0, 40, 0]);
  root.parentElement = box(rect(0, 0, 100, 100));
  assert.deepEqual(visibleOverflow(root, 100, 100), [0, 0, 40, 0]);
});
test("组件根部分裁剪保留窗口外真实可见残部", () => {
  const { visibleOverflow } = require(file);
  const parent = box(rect(80, 0, 120, 100), { overflowX: "hidden" });
  assert.deepEqual(
    visibleOverflow(box(rect(90, 0, 160, 40), {}, parent), 100, 100),
    [0, 0, 20, 0],
  );
});
test("组件根服从祖先隐藏但 visibility 子级可显式覆盖", () => {
  const { visibleOverflow } = require(file);
  for (const style of [{ display: "none" }, { opacity: "0" }]) {
    const root = box(
      rect(120, 0, 160, 40),
      {},
      box(rect(0, 0, 100, 100), style),
    );
    assert.deepEqual(visibleOverflow(root, 100, 100), [0, 0, 0, 0]);
  }
  const parent = box(rect(0, 0, 100, 100), { visibility: "hidden" });
  assert.deepEqual(
    visibleOverflow(box(rect(120, 0, 160, 40), {}, parent), 100, 100),
    [0, 0, 60, 0],
  );
});
test("根祖先保留 inline 和 contents 例外但零宽 block 仍裁空", () => {
  const { visibleOverflow } = require(file);
  for (const display of ["inline", "contents", "block"]) {
    const parent = box(rect(0, 0, 0, 40), {
      display,
      overflowX: "hidden",
      overflowY: "hidden",
    });
    const root = box(rect(150, 0, 190, 20), {}, parent);
    assert.deepEqual(
      visibleOverflow(root, 100, 100),
      display === "block" ? [0, 0, 0, 0] : [0, 0, 90, 0],
    );
  }
});
test("根按缩放祖先 client 盒裁剪且保留单轴越界", () => {
  const { visibleOverflow } = require(file);
  const parent = box(rect(10, 20, 230, 140), {
    overflowX: "hidden",
    overflowY: "visible",
  });
  Object.assign(parent, {
    offsetWidth: 110,
    offsetHeight: 60,
    clientLeft: 5,
    clientTop: 5,
    clientWidth: 100,
    clientHeight: 50,
  });
  assert.deepEqual(
    visibleOverflow(box(rect(-20, -10, 250, 80), {}, parent), 200, 100),
    [0, 10, 20, 0],
  );
});
test("首行字体高于行框不阻止隐藏上方组件，真实负偏移与水平溢出不能放过", () => {
  const { visibleOverflow } = require(file);
  function measure(top, textTop, right = 100) {
    const root = box(rect(0, top, 100, top + 38.4), {
      lineHeight: "38.4px", fontSize: "32px", writingMode: "horizontal-tb",
    });
    root.childNodes.push({ nodeType: 3, textContent: "$99.50" });
    root.ownerDocument.createRange = () => ({
      selectNodeContents() {},
      getClientRects: () => [{ ...rect(0, textTop, right, textTop + 45), height: 45 }],
    });
    return visibleOverflow(root, 375, 700);
  }
  assert.deepEqual(measure(0, -3), [0, 0, 0, 0]);
  assert.deepEqual(measure(0, -3, 382), [0, 0, 7, 0]);
  assert.deepEqual(measure(-3, -6), [0, 6, 0, 0]);
  assert.deepEqual(measure(0, -42), [0, 42, 0, 0]);
});
