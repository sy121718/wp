const { test } = require("node:test");
const assert = require("node:assert/strict");
const g = require("./src/js/editor/geometry.ts");
const limits = { minWidth: 10, minHeight: 10, maxWidth: 1000, maxHeight: 1000 };
test("八手柄保持相反锚点与最小尺寸", () => {
  for (const h of ["n", "ne", "e", "se", "s", "sw", "w", "nw"]) {
    const r = g.resize(
      { x: 10, y: 20, width: 100, height: 50 },
      { x: 20, y: 10 },
      h,
      limits,
    );
    if (h.includes("w")) assert.equal(r.x + r.width, 110);
    if (h.includes("n")) assert.equal(r.y + r.height, 70);
    assert.ok(r.width >= 10 && r.height >= 10);
  }
});
test("比例及屏幕容差吸附", () => {
  const r = g.resize(
    { x: 0, y: 0, width: 100, height: 50 },
    { x: 30, y: 3 },
    "se",
    limits,
    2,
  );
  assert.equal(r.width / r.height, 2);
  assert.equal(
    g.snap(
      { x: 8, y: 0, width: 10, height: 10 },
      "move",
      [{ id: "a", axis: "x", position: 10 }],
      3,
    ).rect.x,
    10,
  );
});
test("比例吸附保持锚点并过滤越过最大尺寸的候选", () => {
 const start={x:10,y:20,width:100,height:50};
 const rect=g.resize(start,{x:-28,y:-14},"nw",limits,2);
 const result=g.snapResize(start,rect,"nw",[{id:"edge",axis:"x",position:-20}],4,limits,2);
 assert.equal(result.rect.width/result.rect.height,2);
 assert.equal(result.rect.x+result.rect.width,110);
 assert.equal(result.rect.y+result.rect.height,70);
 assert.equal(result.rect.x,-20);
 assert.equal(result.lines.length,1);
 assert.equal(g.snapResize(start,rect,"nw",[{id:"edge",axis:"x",position:-20}],4,{...limits,maxWidth:129},2).lines.length,0);
});
test("不可满足比例保持合法原框", () => {
 const start={x:0,y:0,width:100,height:100};
 const bound={minWidth:100,minHeight:100,maxWidth:100,maxHeight:100};
 const rect=g.resize(start,{x:0,y:0},"se",bound,2);
 assert.deepEqual(rect,start);
 assert.deepEqual(g.snapResize(start,rect,"se",[],6,bound,2).rect,start);
});
test("继承值带来源端", () => {
  // 移动端只写着「继承值」时作者不知道该去改哪一端，所以来源端要和值一起给出。
  assert.deepEqual(g.effectiveWithSource({ desktop: "10px", tablet: "20px" }, "mobile"), {
    value: "20px",
    source: "tablet",
  });
  assert.deepEqual(g.effectiveWithSource({ desktop: "10px" }, "mobile"), {
    value: "10px",
    source: "desktop",
  });
  // 本端自己写了值就不算继承，来源端为空。
  assert.deepEqual(g.effectiveWithSource({ desktop: "10px", mobile: "4px" }, "mobile"), {
    value: "4px",
    source: "mobile",
  });
  assert.deepEqual(g.effectiveWithSource({}, "tablet"), { value: "", source: "" });
  assert.deepEqual(g.effectiveWithSource("10px", "tablet"), { value: "", source: "" });
});
test("三端继承清空及单位", () => {
  assert.equal(
    g.effective({ desktop: "10px", tablet: "20px" }, "mobile"),
    "20px",
  );
  assert.deepEqual(
    g.override({ desktop: "10px", mobile: "5px" }, "mobile", ""),
    { desktop: "10px" },
  );
  assert.equal(g.length(50, "20%", 200), "25%");
  assert.equal(g.length(50, "20%", 200, false), "50px");
  assert.deepEqual(
    g.toLocal(
      { x: 120, y: 90 },
      { x: 20, y: 10, width: 0, height: 0 },
      { x: 10, y: 20 },
      { x: 2, y: 3 },
      { x: 2, y: 2 },
    ),
    { x: 58, y: 57 },
  );
});
test("画布可向下扩展，向上缩放不能把顶部拖出可见范围", () => {
  const bounds = { x: 0, y: 0, width: 300, height: 200 };
  const start = { x: 20, y: 20, width: 100, height: 50 };
  const drag = (rect, handle, y) =>
    g.solveGeometry(rect, { x: 0, y }, handle, limits, bounds, [], 6).rect;
  const tall = drag(start, "s", 400);
  assert.deepEqual(tall, { ...start, height: 450 });
  assert.deepEqual(drag(drag(tall, "s", -400), "s", 400), tall);
  assert.deepEqual(drag(start, "n", -1000), { ...start, y: 0, height: 70 });
  const above = { ...start, y: -30 };
  assert.deepEqual(drag(above, "n", -1000), above);
});

test("画布统一求解保持左右、顶部和比例，移动不越底",()=>{
const start={x:20,y:20,width:100,height:50},bounds={x:0,y:0,width:300,height:200};
for(const handle of ["move","nw","ne","se","sw"])for(const delta of [{x:-1000,y:-1000},{x:1000,y:1000}]){
const result=g.solveGeometry(start,delta,handle,limits,bounds,[],6,handle==="move"?0:2);
assert.ok(result.rect.x>=0&&result.rect.y>=0);
assert.ok(result.rect.x+result.rect.width<=300.001);
if(handle==="move")assert.ok(result.rect.y+result.rect.height<=200.001);
else assert.ok(result.rect.height<=limits.maxHeight);
if(handle!=="move")assert.equal(result.rect.width/result.rect.height,2);
}
assert.deepEqual(g.solveGeometry(start,{x:1,y:0},"move",limits,bounds,[{id:"near",axis:"x",position:25}],6,0,false).rect,{...start,x:21});
});
test("存量越界逐步修复且首位移连续",()=>{
const b={x:0,y:0,width:300,height:200};
for(const start of [{x:-20,y:20,width:100,height:50},{x:250,y:20,width:100,height:50},{x:0,y:0,width:400,height:50}]){
const overflow=r=>[Math.max(0,-r.x),Math.max(0,-r.y),Math.max(0,r.x+r.width-300),Math.max(0,r.y+r.height-200)];
for(const h of ["move","e","w","nw","se"])for(const d of [{x:1,y:0},{x:-10,y:-10},{x:1000,y:1000}]){
 const r=g.solveGeometry(start,d,h,limits,b,[],6,0,false).rect;
 overflow(r).forEach((v,i)=>{
   if (i===3 && h!=="move") assert.ok(r.height<=limits.maxHeight);
   else assert.ok(v<=overflow(start)[i]+.001);
 });
}
}
assert.equal(g.solveGeometry({x:-20,y:20,width:100,height:50},{x:1,y:0},"move",limits,b,[],6,0,false).rect.x,-19);
});
