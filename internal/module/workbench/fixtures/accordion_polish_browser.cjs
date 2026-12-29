const assert = require("node:assert/strict");
const fs = require("node:fs");
const { launch } = require('./puppeteer.cjs');

(async () => {
  const browser = await launch({headless:true,args:["--no-sandbox","--disable-gpu"]});
  const page = await browser.newPage();
  const base = process.argv[2];
  const out = process.env.GOWP_ACCORDION_SCREENSHOTS || "/tmp/gowp-accordion-polish";
  fs.mkdirSync(out,{recursive:true});
  page.setDefaultTimeout(10000);
  const errors = [], network = [];
  page.on("pageerror",e=>errors.push(e.message));
  page.on("console",m=>{if(m.type()==="error")errors.push(m.text());});
  page.on("requestfailed",r=>errors.push(r.url()+" "+r.failure()?.errorText));
  page.on("response",r=>network.push({status:r.status(),url:r.url().replace(base,"")}));
  const item = (id,index=0) => ".sky-c-"+id+" > .sky-accordion-item:nth-child("+(index+1)+")";
  const head = (id,index=0) => item(id,index)+" > .sky-accordion-head";
  const settled = async () => {
    // 画布会用长连接/轮询维持活动，「网络空闲」永远等不到；这里只做 0.8s 顺手等待，真判据是下面的几何闸门。
    await page.waitForNetworkIdle({idleTime:250,timeout: 800}).catch(()=>{});
    try { await page.waitForFunction(()=>!document.querySelector("#wb-canvas")?.dataset.geometryValidating&&!window.__wb?._geometryPendingPatch); } catch(e) { console.log("WAIT-GEOMETRY-FAIL "+JSON.stringify(await page.evaluate(()=>({pending:window.__wb?._geometryPendingPatch,canvas:document.querySelector("#wb-canvas")?.dataset,errors:window.__wb?.error})))); throw e; }
  };
  const stable = async () => {
    await page.mouse.move(0,999);
    await page.waitForFunction(()=>document.getAnimations().every(a=>a.playState!=="running"));
  };
  const open = async (id,index=0) => page.$eval(item(id,index),e=>e.open);
  async function toggle(id,index=0) {
    await page.click(head(id,index));
    await stable();
  }
  async function styleState(id) {
    return page.$eval(head(id),e=>{
      const s=getComputedStyle(e), svg=e.querySelector("svg"), body=e.nextElementSibling, b=getComputedStyle(body);
      return {open:e.parentElement.open,transform:getComputedStyle(svg).transform,bg:s.backgroundColor,font:s.fontSize,align:s.justifyContent,padding:s.paddingLeft,border:s.borderLeftWidth,bodyPadding:b.paddingLeft,bodyBorder:b.borderLeftWidth};
    });
  }
  async function layout(variant,width) {
    assert.equal((await page.goto(base+"/fixture/layout?variant="+variant,{waitUntil:"networkidle0"})).status(),200);
    await stable();
    const outer=await styleState("outer"), inner=await styleState("inner");
    const reverse=variant==="reverse", outerBare=variant==="outer-borderless", innerBare=variant==="inner-borderless";
    assert.equal(outer.open,true,"OneOpen 保留首个默认展开");
    assert.equal(await open("outer",1),false,"OneOpen 归一第二个默认展开");
    assert.equal(inner.open,false,"子项初始关闭");
    assert.equal(inner.transform,"none","父展开不能旋转关闭子项箭头");
    assert.equal(outer.bg,reverse?"rgb(0, 0, 255)":"rgb(255, 0, 0)");
    assert.equal(inner.bg,reverse?"rgb(255, 255, 0)":"rgb(0, 255, 0)","子项保留自己的底色");
    assert.equal(outer.font,reverse?"18px":"24px");
    assert.equal(inner.font,reverse?"24px":"18px","子项保留自己的字号");
    // 同一引擎可能将 flex-end 序列化为 flow-end，用独立声明读取它的计算值。
    const end=await page.evaluate(()=>{
      const probe=document.createElement('div');
      probe.style.cssText='display:flex;justify-content:flex-end';
      document.body.appendChild(probe);
      const result=getComputedStyle(probe).justifyContent;
      probe.remove();
      return result;
    });
    assert.equal(outer.align,reverse?end:"center");
    assert.equal(inner.align,reverse?"center":end,"子项保留自己的对齐");
    for(const [state,bare] of [[outer,outerBare],[inner,innerBare]]) {
      assert.equal(state.padding,bare?"0px":"18px");
      assert.equal(state.border,bare?"0px":"1px");
      assert.equal(state.bodyPadding,bare?"0px":"18px");
      assert.equal(state.bodyBorder,bare?"0px":"1px");
    }
    const readable=await page.$eval(head("inner"),e=>{
      const title=e.querySelector("span"),range=document.createRange();range.selectNodeContents(title);
      const box=e.getBoundingClientRect(), rects=[...range.getClientRects()];
      return {page:document.documentElement.scrollWidth,width:innerWidth,text:title.textContent,lines:new Set(rects.map(r=>Math.round(r.top))).size,clipped:rects.some(r=>r.left<box.left-1||r.right>box.right+1),scrollClipped:e.scrollWidth>e.clientWidth+1};
    });
    assert.ok(readable.page<=width,"页面不得横溢");
    assert.equal(readable.clipped,false,"标题文字不得超出标题框");
    assert.equal(readable.scrollClipped,false,"标题不得被裁切");
    if(variant==="long")assert.equal(readable.text,"长标题折叠内容需要完整阅读".repeat(8));
    console.log("LAYOUT "+variant+" "+width+" "+JSON.stringify({outer,inner,readable}));
    await page.screenshot({path:out+"/layout-"+variant+"-"+width+".png",fullPage:true});
  }
  async function nativeInteractions(width) {
    await page.focus(head("inner"));
    await page.keyboard.press("Enter");await stable();
    assert.equal(await open("inner"),true);
    assert.equal((await styleState("inner")).transform,"matrix(-1, 0, 0, -1, 0, 0)");
    await page.keyboard.press("Space");await stable();
    assert.equal(await open("inner"),false);
    assert.equal((await styleState("inner")).transform,"none");
    assert.equal(await page.$eval(head("inner"),e=>e===document.activeElement),true,"Space 保留焦点");
    await page.keyboard.press("Tab");
    assert.equal(await page.$eval(head("inner",1),e=>e===document.activeElement),true,"Tab 到同层下一项");
    assert.equal(await page.$eval(head("inner",1),e=>e.matches(":focus-visible")),true);
    assert.notEqual(await page.$eval(head("inner",1),e=>getComputedStyle(e).outlineStyle),"none");
    await page.keyboard.press("Enter");await stable();
    assert.equal(await open("inner",1),true);
    await toggle("inner");
    assert.equal(await open("inner"),true);assert.equal(await open("inner",1),false,"子层 OneOpen 同层互斥");
    assert.equal(await open("outer"),true,"子层开关不关闭父层");
    assert.equal(await open("peer"),true,"子层不影响独立实例");
    await toggle("outer",1);
    assert.equal(await open("outer"),false);assert.equal(await open("outer",1),true);
    assert.equal(await open("inner"),true,"父层折叠保留子层状态");
    await toggle("outer");
    assert.equal(await open("outer",1),false);
    assert.equal(await open("inner"),true);
    console.log("NATIVE-KEYBOARD-ONEOPEN-OK "+width);
  }
  const node = async () => page.evaluate(()=>structuredClone(window.__wb.findNode("outer")));
  const flush = async () => {assert.equal(await page.evaluate(()=>window.__wb.saveDraft()),true);await settled();};
  const canvas = async () => {
    const frame=await (await page.waitForSelector('#wb-canvas')).contentFrame();
    await frame.waitForSelector('[data-sky-id="outer"]');
    return frame;
  };
  async function history(before,after,label) {
    await flush();assert.deepEqual(await node(),after,label+" 应用");
    await page.click("#wb-undo");await settled();assert.deepEqual(await node(),before,label+" undo");
    await page.click("#wb-redo");await settled();assert.deepEqual(await node(),after,label+" redo");
    console.log("HISTORY-OK "+label);
  }
  try {
    for(const width of [1440,768,375]) {
      await page.setViewport({width,height:1000});
      for(const variant of ["default","reverse","outer-borderless","inner-borderless","long"])await layout(variant,width);
      await nativeInteractions(width);
    }
    await page.goto(base+"/fixture/layout?variant=multi",{waitUntil:"networkidle0"});
    assert.equal(await open("outer"),true);assert.equal(await open("outer",1),true,"非互斥模式保留两项展开");
    await toggle("inner");await toggle("inner",1);
    assert.equal(await open("inner"),true);assert.equal(await open("inner",1),true);
    console.log("MULTI-OPEN-OK");
    await page.setViewport({width:375,height:1000,isMobile:true,hasTouch:true});
    await page.goto(base+"/fixture/layout",{waitUntil:"networkidle0"});
    await page.touchscreen.tap(...await page.$eval(head("inner"),e=>{const r=e.getBoundingClientRect();return [r.x+r.width/2,r.y+r.height/2];}));
    await stable();assert.equal(await open("inner"),true);
    await page.touchscreen.tap(...await page.$eval(head("inner"),e=>{const r=e.getBoundingClientRect();return [r.x+r.width/2,r.y+r.height/2];}));
    await stable();assert.equal(await open("inner"),false);console.log("TOUCH-OK");
    await page.setViewport({width:1440,height:1000,isMobile:false,hasTouch:false});
    assert.equal((await page.goto(base+"/editor",{waitUntil:"networkidle0"})).status(),200);
    await page.waitForFunction(()=>window.__wb?.doc.root.length===2);await canvas();
    console.log("EDITOR-LOADED");await page.evaluate(()=>window.__wb.select("outer"));await settled();console.log("EDITOR-SELECTED");
    const input='[data-wb-rep-input="0"]';
    console.log("TITLE-BEGIN");const beforeTitle=await node();await page.click(input,{count:3});
    await page.keyboard.down("Control");await page.keyboard.press("A");await page.keyboard.up("Control");
    await page.keyboard.type("保存后的折叠标题");await page.keyboard.press("Tab");await settled();
    const afterTitle=await node();assert.equal(afterTitle.props.items[0].title,"保存后的折叠标题");
    await history(beforeTitle,afterTitle,"修改标题");
    for(const [op,index,to] of [["add",null,null],["move",0,1],["remove",2,null]]) {
      const before=await node();
      const selector='[data-wb-rep-op="'+op+'"]'+(index===null?'':'[data-wb-rep-index="'+index+'"]')+(to===null?'':'[data-wb-rep-to="'+to+'"]');
      await page.click(selector);await settled();const after=await node();
      if(op==="add"){assert.equal(after.props.items.length,before.props.items.length+1);assert.equal(after.children.length,before.children.length+1);}
      if(op==="move"){assert.deepEqual(after.props.items[1],before.props.items[0]);assert.deepEqual(after.children[1],before.children[0]);}
      if(op==="remove"){assert.equal(after.props.items.length,before.props.items.length-1);assert.equal(after.children.length,before.children.length-1);}
      await history(before,after,op);
    }
    // 将含嵌套内容的项移回首位，发布后继续复验同一嵌套结构。
    await page.click('[data-wb-rep-op="move"][data-wb-rep-index="1"][data-wb-rep-to="-1"]');await settled();
    await flush();const beforeSave=await page.evaluate(()=>JSON.stringify(window.__wb.doc));
    const saving=page.waitForResponse(r=>r.url().endsWith("/api/page/draft/save"));
    await page.click("#wb-save-draft");assert.equal((await saving).status(),200);await settled();
    await page.reload({waitUntil:"networkidle0"});await page.waitForFunction(()=>window.__wb?.doc.root.length===2);
    assert.equal(await page.evaluate(()=>JSON.stringify(window.__wb.doc)),beforeSave);console.log("SAVE-REOPEN-OK");
    for(const width of [1440,768,375]) {
      await page.setViewport({width,height:1000});await page.evaluate(()=>window.__wb.select("outer"));await settled();
      const cf=await canvas();assert.equal(await cf.$eval('[data-sky-id="outer"]',e=>e.ownerDocument.documentElement.scrollWidth<=e.ownerDocument.documentElement.clientWidth),true);
      await page.screenshot({path:out+"/editor-"+width+".png",fullPage:true});
    }
    assert.equal(await page.evaluate(async()=>{const r=await fetch("/fixture/publish",{method:"POST"});await r.arrayBuffer();return r.status;}),204);
    await page.waitForNetworkIdle({idleTime:250,timeout: 800}).catch(()=>{});
    assert.equal((await page.goto(base+"/published",{waitUntil:"networkidle0"})).status(),200);
    assert.equal(await page.$$eval('[contenteditable],[data-wb-field],[data-wb-geometry],[data-wb-bridge],#wb-inspector',e=>e.length),0);
    assert.equal(await page.$eval(head("outer")+" > span",e=>e.textContent),"保存后的折叠标题");
    for(const width of [1440,768,375]) {
      await page.setViewport({width,height:1000});await stable();
      const child=await styleState("inner");assert.equal(child.bg,"rgb(0, 255, 0)");assert.equal(child.transform,"none");
      await nativeInteractions(width);
      // 每个视口重置原生状态，保证静态文档与交互状态分别验收。
      await page.reload({waitUntil:"networkidle0"});await stable();
      assert.ok(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth));
      await page.screenshot({path:out+"/published-"+width+".png",fullPage:true});
    }
    assert.deepEqual(errors,[]);assert.deepEqual(network.filter(r=>r.status>=400),[]);
    console.log("NETWORK-ERRORS []");console.log("SCREENSHOTS "+out);console.log("ACCORDION-POLISH-OK");
  } catch(e) {
    await page.screenshot({path:out+"/failure.png",fullPage:true});
    console.log("ERRORS "+JSON.stringify(errors));console.log("NETWORK-TAIL "+JSON.stringify(network.slice(-15)));console.log("FAIL-DOM "+await page.evaluate(()=>document.querySelector("#wb-inspector")?.innerText));throw e;
  } finally { await browser.close(); }
})().catch(e=>{console.error(e);process.exitCode=1;});
