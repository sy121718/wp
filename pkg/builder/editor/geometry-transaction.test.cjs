const test = require("node:test");
const assert = require("node:assert/strict");
async function modules() {
  const catalog = await import("./assets/js/editor/catalog.js");
  catalog.configureCatalog({
    items: {
      "core.tabs": {
        defaultProps: { tabs: [{ label: "新页签", icon: "keep" }] },
      },
      "core.accordion": { defaultProps: { items: [{ title: "新折叠" }] } },
    },
    alignedRepeaters: {
      "core.tabs": { alignKey: "tabs", field: "label", noun: "页签" },
      "core.accordion": { alignKey: "items", field: "title", noun: "折叠" },
    },
  });
  return import("./assets/js/editor/geometry-transaction.js");
}
function document() {
  return {
    settings: {},
    root: [
      {
        id: "p",
        type: "core.container",
        props: {},
        children: [
          {
            id: "a",
            type: "core.heading",
            props: { advanced: { width: { desktop: "50%", mobile: "25%" } } },
          },
        ],
      },
      {
        id: "tabs",
        type: "core.tabs",
        props: { tabs: [{ label: "已有标签", custom: 42 }] },
        children: [{ id: "panel", type: "core.container", props: {} }],
      },
    ],
  };
}
test("跨结构型容器原子同步数组并保留原内容和源文档", async () => {
  const { prepareGeometry } = await modules();
  const doc = document(),
    before = structuredClone(doc);
  const next = prepareGeometry(doc, {
    id: "a",
    parentId: "tabs",
    device: "tablet",
    values: { position: "absolute", width: "25%" },
    containers: [{ id: "p", values: { minHeight: "100px" } }],
  });
  assert.ok(next);
  assert.deepEqual(doc, before);
  assert.ok(Array.isArray(next.root[1].props.tabs));
  assert.deepEqual(next.root[1].props.tabs[0], {
    label: "已有标签",
    custom: 42,
  });
  assert.equal(next.root[1].props.tabs.length, 2);
  assert.equal(next.root[1].children[1].id, "a");
  assert.deepEqual(next.root[1].children[1].props.advanced.width, {
    desktop: "50%",
    tablet: "25%",
    mobile: "25%",
  });
  assert.equal(next.root[0].props.advanced.minHeight.tablet, "100px");
  const back = prepareGeometry(next, {
    id: "a",
    parentId: "p",
    device: "tablet",
    values: { offsetX: "20px" },
  });
  assert.equal(back.root[1].props.tabs.length, 1);
  assert.deepEqual(back.root[1].props.tabs[0], {
    label: "已有标签",
    custom: 42,
  });
});
test("锁定、循环、深度与数组不一致均不产生半成品", async () => {
  const { prepareGeometry } = await modules();
  for (const change of [
    (d) => (d.root[0].locked = true),
    (d) => (d.root[1].locked = true),
    (d) => (d.root[1].props.tabs = []),
  ]) {
    const doc = document();
    change(doc);
    const before = structuredClone(doc);
    assert.equal(
      prepareGeometry(doc, {
        id: "a",
        parentId: "tabs",
        device: "desktop",
        values: { width: "200px" },
      }),
      null,
    );
    assert.deepEqual(doc, before);
  }
  const doc = document();
  assert.equal(
    prepareGeometry(doc, {
      id: "p",
      parentId: "a",
      device: "desktop",
      values: {},
    }),
    null,
  );
  let tip = doc.root[1];
  tip.type = "core.container";
  for (let i = 0; i < 9; i++) {
    tip.children = [{ id: "deep" + i, type: "core.container", props: {} }];
    tip = tip.children[0];
  }
  assert.equal(
    prepareGeometry(doc, {
      id: "a",
      parentId: tip.id,
      device: "desktop",
      values: {},
    }),
    null,
  );
});
test("父级补偿坏值整笔失败", async () => {
 const {prepareGeometry}=await modules();
 for(const values of [{minHeight:123},{minHeight:"x".repeat(33)},{unknown:"1px"}]) {const doc=document(), before=structuredClone(doc);assert.equal(prepareGeometry(doc,{id:"a",parentId:"p",device:"desktop",values:{width:"50%"},containers:[{id:"p",values}]}),null);assert.deepEqual(doc,before);}
});
test("一次提交仅一份撤销，过期文档设备及无变化不写", async () => {
  const { commitGeometry } = await modules();
  let snapshots = 0;
  const self = {
    doc: document(),
    device: "mobile",
    snapshot() {
      snapshots++;
    },
    backupDoc() {},
    renderTree() {},
    syncInspector() {},
    refreshCanvas() {},
    patchCanvas() {},
    renderUI() {},
  };
  const expected = self.doc;
  assert.equal(
    commitGeometry(
      self,
      { id: "a", parentId: "p", device: "mobile", values: { width: "30%" } },
      expected,
    ),
    true,
  );
  assert.equal(snapshots, 1);
  assert.equal(
    commitGeometry(
      self,
      { id: "a", parentId: "p", device: "mobile", values: { width: "35%" } },
      expected,
    ),
    false,
  );
  assert.equal(
    commitGeometry(
      self,
      { id: "a", parentId: "p", device: "tablet", values: { width: "35%" } },
      self.doc,
    ),
    false,
  );
  assert.equal(
    commitGeometry(
      self,
      { id: "a", parentId: "p", device: "mobile", values: { width: "30%" } },
      self.doc,
    ),
    false,
  );
  assert.equal(snapshots, 1);
});

test("网格子项横向缩放写入父容器 layout.grid.tracks 且非法容器被拒绝", async () => {
  const { prepareGeometry } = await modules();
  const doc = document();
  doc.root[0].props = { layout: { engine: "grid", grid: { columns: { desktop: 2 } } } };
  const next = prepareGeometry(doc, {
    id: "a",
    parentId: "p",
    device: "desktop",
    values: { width: "" },
    gridTracks: {
      id: "p",
      device: "tablet",
      value: "minmax(0, 1.3fr) minmax(0, 0.7fr)",
    },
  });
  assert.ok(next);
  assert.equal(
    next.root[0].props.layout.grid.tracks.tablet,
    "minmax(0, 1.3fr) minmax(0, 0.7fr)",
  );
  assert.equal(
    next.root[0].children[0].props.advanced.width.desktop,
    undefined,
    "桌面宽清为空串时应移除旧固定宽",
  );

  // 非父容器或非 container 类型必须拒绝
  assert.equal(
    prepareGeometry(doc, {
      id: "a",
      parentId: "p",
      device: "desktop",
      values: {},
      gridTracks: {
        id: "tabs",
        device: "desktop",
        value: "minmax(0, 1fr) minmax(0, 1fr)",
      },
    }),
    null,
  );
});
