const test = require("node:test");
const assert = require("node:assert/strict");
const fs = require("node:fs");
const { registerHooks } = require("node:module");

registerHooks({
  resolve(specifier, context, next) {
    if (specifier.endsWith(".js") && context.parentURL?.includes("/src/js/")) {
      const url = new URL(specifier, context.parentURL);
      const ts = url.pathname.slice(0, -3) + ".ts";
      if (fs.existsSync(ts)) return next(new URL("file://" + ts).href, context);
    }
    return next(specifier, context);
  },
});

global.document = {
  getElementById() { return null; },
  querySelector() { return null; },
  querySelectorAll() { return []; },
};

function seed() {
  return {
    settings: {},
    root: [
      { id: "p", type: "core.container", props: {}, children: [
        { id: "a", type: "core.heading", props: { text: "A" } },
        { id: "b", type: "core.heading", props: { text: "B" } },
        { id: "c", type: "core.heading", props: { text: "C" } },
      ] },
      { id: "tabs", type: "core.tabs", props: { tabs: [] }, children: [] },
    ],
  };
}

async function makeEditor() {
  const { nodesMethods } = await import("./src/js/editor/methods/nodes.ts");
  const { canvasMethods } = await import("./src/js/editor/methods/canvas.ts");
  const wb = Object.assign({
    doc: seed(),
    device: "desktop",
    selectedId: "",
    selectedIds: [],
    selectedSlot: null,
    pendingInsertTarget: null,
    undoStack: [],
    redoStack: [],
    snapshots: 0,
    renders: 0,
    alignments: 0,
    snapshot() { this.snapshots++; },
    renderTree() { this.renders++; },
    refreshCanvas() { this.renders++; },
    syncInspector() { this.renders++; },
    renderUI() { this.renders++; },
    markTreeSelection() {},
    highlightInCanvas() {},
    showEdit() {},
    showLibrary() {},
    invalidateInspector() {},
    setNotice(text) { this.notice = text; },
    backupDoc() {},
  }, nodesMethods, canvasMethods);
  return wb;
}

test("selectedIds 多选、主选兼容与 Esc 退出多选", async () => {
  const wb = await makeEditor();
  wb.select("a");
  assert.deepEqual(wb.selectedIds, ["a"]);
  wb.select("b", { additive: true });
  assert.equal(wb.selectedId, "b");
  assert.deepEqual(wb.selectedIds, ["a", "b"]);
  wb.select("c", { additive: true });
  assert.deepEqual(wb.selectedIds, ["a", "b", "c"]);
  assert.equal(wb.exitMultiSelection(), true);
  assert.deepEqual(wb.selectedIds, ["c"]);
  assert.equal(wb.selectedId, "c");
});

test("统一 isInsideTarget 容纳 tabs/slider/dialog/collectionLoop/slot", async () => {
  const wb = await makeEditor();
  for (const type of ["core.container", "core.tabs", "core.accordion", "core.slider", "core.dialog", "core.collectionLoop", "core.slot"]) {
    assert.equal(wb.isInsideTarget({ id: "x", type, props: {} }), true, type);
  }
  assert.equal(wb.isInsideTarget({ id: "h", type: "core.heading", props: {} }), false);
});

test("批量显隐/锁定/删除/成组各只产生一次快照", async () => {
  const batch = await import("./src/js/editor/geometry-batch.ts");
  const wb = await makeEditor();
  wb.selectMany(["a", "b"]);
  const before = wb.snapshots;
  batch.batchToggleSelectionHidden(wb);
  assert.equal(wb.snapshots, before + 1);
  assert.equal(wb.findNode("a").hidden, true);
  assert.equal(wb.findNode("b").hidden, true);
  assert.equal(wb.findNode("c").hidden, undefined);

  batch.batchToggleSelectionLocked(wb);
  assert.equal(wb.snapshots, before + 2);
  assert.equal(wb.findNode("a").locked, true);

  wb.selectMany(["a", "b"]);
  batch.groupSelection(wb);
  assert.equal(wb.snapshots, before + 3);
  const p = wb.findNode("p");
  assert.equal(p.children.length, 2);
  const group = p.children[0];
  assert.equal(group.type, "core.container");
  assert.deepEqual(group.children.map((n) => n.id), ["a", "b"]);
  assert.deepEqual(wb.selectedIds, [group.id]);

  const delBefore = wb.snapshots;
  wb.selectMany(["c", group.id]);
  wb.deleteSelected();
  assert.equal(wb.snapshots, delBefore + 1);
  assert.equal(wb.findNode("c"), null);
  assert.equal(wb.findNode(group.id), null);
  assert.deepEqual(wb.selectedIds, []);
});

test("编辑器层级上限与后端一致，并在拖入或插为同级时拒绝超深子树", async () => {
  const geometry = await import("./src/js/editor/geometry.ts");
  const {join} = require("node:path");
  const contract = fs.readFileSync(join(__dirname, "../builder.go"), "utf8");
  assert.equal(geometry.MAX_NEST_DEPTH, Number(contract.match(/const MaxNodeDepth = (\d+)/)[1]));
  const wb = await makeEditor();
  let leaf = wb.doc.root[0];
  for (let i=2; i<=geometry.MAX_NEST_DEPTH; i++) {
    const n = { id:"level-"+i, type:"core.container", props:{}, children:[] };
    leaf.children = [n];
    leaf = n;
  }
  const before = JSON.stringify(wb.doc);
  wb.moveNode("tabs",leaf.id,"inside");
  assert.equal(JSON.stringify(wb.doc),before);
  wb.doc.root[1].children = [{ id:"desc", type:"core.heading", props:{text:"末端"} }];
  const siblings = JSON.stringify(wb.doc);
  wb.moveNode("tabs",leaf.id,"after");
  assert.equal(JSON.stringify(wb.doc),siblings);
  assert.equal(wb.snapshots,0);
});

test("拖拽求解保留比例与画布约束，提交值按现有单位规则推导", async () => {
  const { solveDragRect, geometryCommitValues } = await import("./src/js/editor/geometry-resize.ts");
  const solved = solveDragRect({
    start: { x: 20, y: 30, width: 100, height: 50 },
    delta: { x: 30, y: 20 },
    handle: "se",
    limits: { minWidth: 20, minHeight: 20, maxWidth: 400, maxHeight: 300 },
    bounds: { x: 0, y: 0, width: 300, height: 300 },
    guides: [{ id: "guide-1", axis: "x", position: 150 }],
    tolerance: 4,
    ratio: 0,
    snapEnabled: true,
    gridActive: true,
    gridStep: 10,
    guideX: [150],
    guideY: [],
    guideTolerance: 14,
    tickTolerance: 6,
  });
  assert.equal(solved.rect.x + solved.rect.width, 150);
  assert.equal(solved.gridSnapped, true);
  const values = geometryCommitValues({
    handle: "se",
    originalPosition: "static",
    position: "absolute",
    device: "desktop",
    rect: solved.rect,
    advanced: {},
    widthUnit: "auto",
    gridSnapped: true,
    targetChanged: false,
    basisWidth: 300,
    basisHeight: 300,
    targetWidth: 300,
    targetHeight: 300,
    definite: true,
    targetDefinite: true,
    marginX: 0,
    marginY: 0,
  });
  assert.equal(values.position, undefined, "正常流仅缩放保持原定位");
  assert.equal(values.width.endsWith("px"), true);
  assert.equal(values.width, "130px");

  const crossCardImageMove = geometryCommitValues({
    handle: "move",
    originalPosition: "static",
    position: "absolute",
    device: "desktop",
    rect: { x: 10, y: 12, width: 390, height: 200 },
    advanced: {
      width: { desktop: "100%" },
      height: { desktop: "200px" },
    },
    widthUnit: "auto",
    gridSnapped: true,
    targetChanged: true,
    basisWidth: 450,
    basisHeight: 400,
    targetWidth: 410,
    targetHeight: 400,
    definite: false,
    targetDefinite: false,
    marginX: 0,
    marginY: 0,
  });
  assert.equal(
    crossCardImageMove.width,
    "100%",
    "跨容器拖放吸附标尺时仍保留原有百分比宽度，不强转 px",
  );
  assert.equal(
    crossCardImageMove.height,
    "200px",
    "跨容器拖放不因 gridSnapped 覆盖原高度单位",
  );
});

test('分栏统一替换当前端的预设与手调栏宽，保留另一端和所有内容', async () => {
  const wb = await makeEditor();
  const parent = wb.doc.root[0];
  parent.props.layout = {engine:'grid', grid: {preset:{desktop:'2-1',tablet:'1-2'},tracks:{desktop:'1fr 2fr'},columns:{mobile:1}}};
  wb.handleCanvasCtx('p','split','3');
  const grid = wb.doc.root[0].props.layout.grid;
  assert.equal(grid.columns.desktop, 3);
  assert.equal(grid.preset.desktop,undefined);
  assert.equal(grid.preset.tablet,'1-2');
  assert.equal(grid.tracks?.desktop,undefined);
  assert.equal(grid.columns.mobile,1);
  assert.deepEqual(wb.doc.root[0].children.map(c=>c.children[0].id),['a','b','c']);
  assert.equal(wb.snapshots,1);
});

test("商品与文章使用真实子树，共享卡片只创建一次且尊重锁定", async () => {
  const { editCardTemplate } = await import("./src/js/editor/methods/controls/card-template.ts");
  for (const product of [true, false]) {
    const wb = await makeEditor();
    wb.newId = prefix => "new_" + prefix;
    const list = {id:"list",type:product?"core.productList":"core.articleList",props:{pageSize:12,display:"paged"}};
    wb.doc.root[0].children.push(list);
    wb.doc.root[0].locked = true;
    editCardTemplate(wb,list.id);
    assert.equal(list.children,undefined);
    wb.doc.root[0].locked = false;
    editCardTemplate(wb,list.id);
    const [card] = list.children;
    assert.equal(wb.selectedId,card.id);
    assert.equal(card.type,"core.container");
    if (product) {
      assert.equal(card.children[0].props.objectFit,"contain");
      assert.equal(card.children[0].props.advanced.aspectRatio.desktop,"4/3");
    }
    assert.equal(card.children[1].bindings.text.field,product?"product.name":"article.title");
    assert.equal(card.children[3].bindings.value.field,product?"product.url":"item.url");
    card.children[3].props.text="自定义文字";
    editCardTemplate(wb,card.children[1].id);
    assert.equal(wb.snapshots,1);
    assert.equal(list.children[0].children[3].props.text,"自定义文字");
    assert.equal(list.props.pageSize,12);
  }
});

test('侧拖形成等宽行，百分比铺满分栏，固定宽度和独立断点不变，移出或删除收回空栏', async()=>{
  const {dropBeside}=await import('./src/js/editor/layout-edit.ts');
  const wb=await makeEditor();
  wb.findNode('a').props.advanced={width:{desktop:'30%',tablet:'50%',mobile:'140px'}};
  wb.findNode('c').props.advanced={width:{desktop:'120px'}};
  dropBeside(wb,'a','right','b');
  const row=wb.selectedId;
  dropBeside(wb,'b','right','c');
  const getRow=()=>wb.findNode(row);
  assert.equal(getRow().props.layout.grid.columns.desktop,3);
  assert.equal(getRow().props.advanced.padding.desktop.left,'0px');
  assert.equal(getRow().children[1].props.advanced.padding.desktop.right,'0px');
  assert.deepEqual(wb.findNode('a').props.advanced.width,{desktop:'100%',tablet:'50%',mobile:'140px'});
  assert.equal(wb.findNode('c').props.advanced.width.desktop,'120px');
  dropBeside(wb,'c','right','b');
  assert.deepEqual(getRow().children.map(col=>col.children[0].id),['a','c','b']);
  wb.moveNode('b','p','inside');
  assert.equal(getRow().children.length,2);
  assert.equal(getRow().props.layout.grid.columns.desktop,2);
  wb.select('a');
  wb.deleteSelected();
  assert.equal(getRow().children.length,1);
  assert.equal(getRow().props.layout.grid.columns.desktop,1);
  assert.equal(getRow().children[0].children[0].id,'c');
});

test('收栏只折叠新增的空白投放区，保留其他端与用户修改，锁定时整体拒绝',async()=>{
  const wb=await makeEditor();
  wb.doc.root[0].children=[];
  const split=n=>wb.handleCanvasCtx('p','split',String(n));
  split(3);
  const node=()=>wb.findNode('p');
  const retained=node().children[2].id;
  node().children[2].props.advanced.color={desktop:'#000'};
  split(2);
  assert.equal(node().children.length,2);
  assert.ok(wb.findNode(retained));
  split(1);
  assert.equal(node().children.length,1);
  assert.equal(node().children[0].id,retained);
  wb.device='mobile';
  split(2);
  wb.device='desktop';
  split(1);
  assert.equal(node().children.length,2);
  node().children[1].locked=true;
  const old=structuredClone(wb.doc),snapshots=wb.snapshots;
  split(4);
  assert.deepEqual(wb.doc,old);
  assert.equal(wb.snapshots,snapshots);
});

test('动效与外观可分别多选粘贴，拒绝拷贝绑定、工作流、锚点、链接和布局',async()=>{
  const wb=await makeEditor();
  const {captureStyle,applyStyle}=await import('./src/js/editor/style-clipboard.ts');
  const source=wb.findNode('a'),target=wb.findNode('b');
  source.props={text:'A',anchorId:'source',value:'/source',layout:{grid:{split:'manual'}},advanced:{
    fontSize:{desktop:'18px'},lineHeight:{desktop:'1.5'},interaction:{entrance:'fade',cursorText:'private'},
    workflow:{actions:[{}]},syncGroup:'private',position:{desktop:'absolute'}
  }};
  target.props={text:'B',anchorId:'keep',advanced:{workflow:{keep:true},interaction:{sticky:true}}};
  target.bindings={text:{field:'article.title'}};
  wb.handleCanvasCtx('a','copy-style','');
  assert.deepEqual(wb.styleClipboard.props,{advanced:{fontSize:{desktop:'18px'},lineHeight:{desktop:'1.5'}}});
  wb.selectMany(['b','c']);
  wb.handleCanvasCtx('b','paste-style','');
  assert.equal(wb.snapshots,1);
  assert.equal(wb.findNode('c').props.advanced.fontSize.desktop,'18px');
  assert.equal(target.props.advanced.interaction.entrance,undefined);
  const motion=captureStyle(source,'motion');
  assert.deepEqual(motion.props,{advanced:{interaction:{entrance:'fade'}}});
  assert.equal(applyStyle(target,motion),true);
  assert.equal(applyStyle(target,motion),false);
  assert.equal(target.props.advanced.interaction.sticky,true);
  assert.deepEqual(target.props.advanced.workflow,{keep:true});
  assert.equal(target.props.anchorId,'keep');
  assert.equal(target.bindings.text.field,'article.title');
});

test("卡片绑定仅对公开商品目录限制字段，隐藏已由内层组件控制的预设", async () => {
  const { editCardTemplate, inPublicCatalog, removePresetControls } = await import("./src/js/editor/methods/controls/card-template.ts");
  const wb = await makeEditor();
  let idx=0;
  wb.newId = prefix => prefix + (++idx);
  const list = {id:"list", type:"core.productList", props:{dataMode:"collection",showBrand:true,titleLines:2,priceColor:"#fff",objectFit:"cover",imageRatio:"3/4"}};
  wb.doc.root.push(list);
  editCardTemplate(wb,list.id);
  const [card] = list.children;
  const [image,title,price] = card.children;
  assert.equal(image.props.objectFit,"cover");
  assert.equal(image.props.advanced.aspectRatio.desktop,"3/4");
  assert.equal(inPublicCatalog(wb,title),true);
  assert.equal(title.props.lineClamp,2);
  assert.equal(price.props.advanced.color.desktop,"#fff");
  assert.ok(!card.children.some(child=>child.bindings.text?.field==="product.brandName"));
  list.props.dataMode = "static";
  assert.equal(inPublicCatalog(wb,title),false);
  const removed = [];
  const fields = ["imageField","imageAltField","titleField","priceField","comparePriceField","tagsField","linkField"];
  const panel = {querySelectorAll:()=>["titleLines","showBrand","imageRatio","objectFit",...fields,"pageSize","quickView"].map(wbSlot=>({dataset:{wbSlot},remove(){removed.push(wbSlot);}}))};
  removePresetControls({panel,node:list});
  assert.deepEqual(removed,["titleLines","showBrand","imageRatio","objectFit",...fields]);
});

test("单选、多选、右键样式分别只同步一次当前属性页签", async () => {
  const wb = await makeEditor();
  const {panelsMethods} = await import("./src/js/editor/methods/panels.ts");
  const reads = [];
  Object.assign(wb, panelsMethods, {
    tab:"content", setMobilePanel(){}, setPreviewMode(){},
    syncInspector(){reads.push([this.selectedId, this.tab]);},
  });
  wb.select("a");
  wb.selectMany(["b","c"]);
  wb.handleCanvasCtx("c", "style");
  assert.deepEqual(reads,[["a","content"],["b","content"],["c","style"]]);
});

test("空白页首次插入列表或按钮立即预览，退出槽位并进入内容页签", async () => {
  const {panelsMethods} = await import("./src/js/editor/methods/panels.ts");
  for (const type of ["core.productList","core.articleList","core.button"]) {
    const wb = await makeEditor();
    const events = [];
    Object.assign(wb, panelsMethods, {
      doc:{root:[]}, view:"library", selectedSlot:"header", tab:"motion",
      setMobilePanel(){},setPreviewMode(){},slotRoleOf(){return "";},
      syncInspector(){events.push(this.tab);},flushCanvas(){events.push("flush");},
      refreshCanvas(){events.push("delay");},
    });
    wb.insertComponent({type,label:type,props:{}});
    assert.deepEqual(events,["content","flush"]);
    assert.equal(wb.view,"edit");
    assert.equal(wb.selectedSlot,null);
    assert.equal(wb.selectedId,wb.doc.root[0].id);
    assert.equal(wb.snapshots,1);
    wb.insertComponent({type,label:type,props:{}});
    assert.deepEqual(events.slice(2),["content","delay"]);
  }
});

test("空白页引导随首次插入、撤销、重做与保存忙态显隐", async t => {
  const wb = await makeEditor();
  const {stateMethods} = await import("./src/js/editor/methods/state.ts");
  const empty = {hidden:true};
  t.mock.method(document, "getElementById", id => id === "wb-empty-canvas" ? empty : null);
  Object.assign(wb, stateMethods, {
    doc:{root:[],settings:{}}, busy:false, backupDoc(){}, slotRoleOf(){return "";},
    renderInsertPlacement(){},renderOrphanDiagnostics(){},submitCanvas(){},refreshCanvas(){},
  });
  wb.renderUI();
  assert.equal(empty.hidden,false);
  wb.busy = true;
  wb.renderUI();
  assert.equal(empty.hidden,true);
  wb.busy = false;
  wb.insertComponent({type:"core.button",label:"按钮",props:{}});
  assert.equal(empty.hidden,true);
  assert.equal(wb.saveState,"dirty");
  assert.equal(wb.undoStack.length,1);
  wb.undo();
  assert.equal(wb.doc.root.length,0);
  assert.equal(empty.hidden,false);
  wb.redo();
  assert.equal(wb.doc.root.length,1);
  assert.equal(empty.hidden,true);
});

test("顶部预览只对未保存、保存中或失败的文档拦截旧链接，正常点击与中键一致", async t => {
  const {previewMethods} = await import("./src/js/editor/preview.ts");
  const {configureHost} = await import("./src/js/editor/core.ts");
  const events = {};
  const link = {
    href:"/workbench/template/preview?editor=1&instance=x",
    addEventListener(type, listener){events[type]=listener;},
  };
  const previous = global.window;
  t.after(() => {global.window = previous;});
  global.window = {location:{href:"https://example.org/workbench"}};
  t.mock.method(document,"getElementById",id => id === "wb-preview-link" ? link : null);
  const snapshots = [];
  configureHost({submitPreview(wb,frame){assert.equal(frame,null);snapshots.push(wb.doc.root[0].id);}});
  const wb = {...previewMethods,doc:{root:[{id:"a"}]},previewState:"empty"};
  wb.initPreviewControls();
  assert.equal(link.href,"/workbench/template/preview?instance=x&previewState=empty");
  for (const [state,running,failed,expected] of [
    ["",false,false,false],["saved",false,false,false],["saved",true,false,true],
    ["dirty",false,false,true],["error",false,true,true],["",false,true,true],
  ]) {
    Object.assign(wb,{saveState:state,_saveRunning:running,_draftFailed:failed});
    for(const button of [0,1]) {
      const before = snapshots.length;
      let prevented = false;
      events[button ? "auxclick" : "click"]({button,preventDefault(){prevented=true;}});
      assert.equal(prevented,expected);
      assert.equal(snapshots.length-before,Number(expected));
    }
  }
});

test("多选副本、粘贴按文档顺序，一次重写内部引用，保留外部引用与剪贴板", async () => {
  const wb = await makeEditor();
  const parent = wb.findNode("p");
  parent.children[0].props.anchorId = "title";
  parent.children[1] = {
    id:"b", type:"core.button", props:{action:"anchor",value:"title",advanced:{workflow:{
      rules:[{trigger:{target:"b"},actions:[{target:"a"}],otherwise:[{target:"c"}]}]
    }}},actions:{link:{kind:"instance",nodeId:"a"}}
  };
  wb.selectMany(["b","a"],"b");
  wb.handleCanvasCtx("a","copy","");
  const clip=structuredClone(wb.clipboard);
  assert.deepEqual(clip.nodes.map(n=>n.id),["a","b"]);
  wb.handleCanvasCtx("a","duplicate","");
  assert.equal(wb.snapshots,1);
  assert.deepEqual(wb.clipboard,clip);
  const check=([heading,button])=>{
    assert.equal(heading.type,"core.heading");
    assert.deepEqual(wb.selectedIds,[heading.id,button.id]);
    assert.equal(wb.selectedId,button.id);
    assert.notEqual(heading.props.anchorId,"title");
    assert.equal(button.props.value,heading.props.anchorId);
    assert.equal(button.actions.link.nodeId,heading.id);
    const rule=button.props.advanced.workflow.rules[0];
    assert.equal(rule.trigger.target,button.id);
    assert.equal(rule.actions[0].target,heading.id);
    assert.equal(rule.otherwise[0].target,"c");
  };
  check(wb.findNode("p").children.slice(2,4));
  wb.pasteInto("");
  check(wb.doc.root.slice(2));
  assert.equal(wb.snapshots,2);
  assert.equal(wb.findNode("b").props.value,"title");
});

test("批量移动双向稳定，剪切保持原 ID，拒绝越级与锁定项并保留整批", async t => {
  const {configureCatalog}=await import("./src/js/editor/catalog.ts");
  configureCatalog({
    items:{"core.tabs":{type:"core.tabs",defaultProps:{tabs:[{label:"默认"}]}}},
    alignedRepeaters:{"core.tabs":{alignKey:"tabs",field:"label",noun:"页签",label:"标签"}}
  });
  t.after(()=>configureCatalog(null));
  const wb = await makeEditor();
  const order=()=>wb.findNode("p").children.map(n=>n.id);
  wb.selectMany(["b","a"],"a");
  wb.handleCanvasCtx("b","move-down","");
  assert.deepEqual(order(),["c","a","b"]);
  wb.moveNodeOrder("a",-1);
  assert.deepEqual(order(),["a","b","c"]);
  assert.equal(wb.snapshots,2);
  wb.cutNode();
  wb.pasteInto("a");
  wb.pasteInto("c");
  wb.findNode("p").locked=true;
  wb.duplicate();
  wb.moveNodeOrder("b",1);
  wb.pasteInto("");
  assert.equal(wb.clipboard.mode,"cut");
  assert.equal(wb.snapshots,2);
  assert.deepEqual(order(),["a","b","c"]);
  wb.findNode("p").locked=false;
  wb.pasteAfter("tabs");
  assert.equal(wb.clipboard,null);
  assert.deepEqual(order(),["c"]);
  assert.deepEqual(wb.doc.root.map(n=>n.id),["p","tabs","a","b"]);
  assert.equal(wb.snapshots,3);
  wb.selectMany(["p","c"],"c");
  wb.copyNode();
  assert.equal(wb.clipboard.nodes.length,1);
  wb.pasteInto("tabs");
  assert.equal(wb.findNode("tabs").children.length,1);
  assert.equal(wb.findNode("tabs").props.tabs.length,1);
  assert.equal(wb.snapshots,4);
});

test("调整已有分栏不覆盖区域和内容的手调宽度，跨断点相互独立", async () => {
  const {splitContainer}=await import("./src/js/editor/layout-edit.ts");
  const wb=await makeEditor();
  wb.findNode("b").props.advanced={width:{desktop:"30%",tablet:"65%",mobile:"80%"}};
  splitContainer(wb,"p","3");
  assert.equal(wb.findNode("b").props.advanced.width.desktop,"100%");
  const area=wb.findNode("p").children[1];
  area.props.advanced.width={desktop:"85%",tablet:"60%"};
  wb.findNode("b").props.advanced.width.desktop="45%";
  wb.device="tablet";
  splitContainer(wb,"p","2");
  wb.device="desktop";
  splitContainer(wb,"p","4");
  assert.deepEqual(wb.findNode("b").props.advanced.width,{desktop:"45%",tablet:"65%",mobile:"80%"});
  assert.deepEqual(wb.findNode(area.id).props.advanced.width,{desktop:"85%",tablet:"60%"});
});


test('跨组件粘贴只接受目标支持的部件，保留通用轨道与设备限制', async()=>{
  const {applyStyle,captureStyle}=await import('./src/js/editor/style-clipboard.ts');
  const {configureCatalog}=await import('./src/js/editor/catalog.ts');
  const tracks=[{name:'all'},{name:'text',target:'title',device:'tablet'},{name:'icon',target:'icon'}];
  const sample=captureStyle({type:'core.cta',props:{advanced:{interaction:{animationTracks:tracks}}}},'motion');
  const node={type:'core.card',props:{}};
  configureCatalog({items:{'core.card':{motionParts:['title']}},alignedRepeaters:{}});
  assert.equal(applyStyle(node,sample),true);
  assert.deepEqual(node.props.advanced.interaction.animationTracks,tracks.slice(0,2));
  assert.equal(applyStyle(node,sample),false);
  assert.equal(sample.props.advanced.interaction.animationTracks.length,3);
});
