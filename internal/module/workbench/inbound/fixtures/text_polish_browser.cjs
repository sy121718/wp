const assert = require('node:assert/strict');
const fs = require('node:fs');
const { launch } = require('./puppeteer.cjs');
(async () => {
 const browser = await launch({headless:true,args:['--no-sandbox','--disable-gpu']});
 const page = await browser.newPage(), base = process.argv[2];
 const out = process.env.GOWP_TEXT_SCREENSHOTS || '/tmp/gowp-text-polish'; fs.mkdirSync(out,{recursive:true});
 let previewLoads=0, nodePreviews=0;
 page.on('request', req => {
  const path = new URL(req.url()).pathname;
  if (path === '/workbench/preview' && req.method() === 'GET') previewLoads++;
  if (path === '/workbench/preview/node' && req.method() === 'POST') nodePreviews++;
 });
 const errors = [], records = [];page.on('pageerror',e=>errors.push(e.message));page.on('console',m=>{if(m.type()==='error')errors.push(m.text());});page.on('requestfailed',r=>errors.push(r.url()+': '+r.failure()?.errorText));page.on('response',r=>{if(r.status()>=400)errors.push(r.status()+' '+r.url());});
 const fixture = (path) => page.evaluate(async path=>{const r=await fetch(path,{method:'POST'});await r.text();return r.status;},path);
 const props = () => page.evaluate(()=>structuredClone(window.__wb.findNode('text').props));
 const settled = async () => {await page.waitForNetworkIdle({idleTime:180, timeout: 3000}).catch(()=>{});await page.waitForFunction(()=>!document.querySelector('#wb-canvas')?.dataset.geometryValidating&&!window.__wb?._geometryPendingPatch&&!window.__wb?._canvasTimer);};
 const canvas = async () => {const frame=await (await page.waitForSelector("#wb-canvas")).contentFrame(); await frame.waitForSelector('[data-sky-id="text"]');await frame.waitForFunction(()=>document.readyState==="complete");return frame;};
 const state = () => page.evaluate(()=>({html:window.__wb.findNode('text').props.text,undo:window.__wb.undoStack.length}));
 async function reset(kind='complex') {assert.equal((await fetch(base+'/fixture/reset?case='+kind,{method:'POST'})).status,204);const before=previewLoads;await page.goto(base+'/editor');await canvas();await settled();assert.equal(previewLoads-before,1,'初始化视口只加载一次画布');}
 async function saveReopen() {assert.equal(await page.evaluate(()=>window.__wb.saveDraft()),true);await settled();const doc=await page.evaluate(()=>JSON.stringify(window.__wb.doc));await canvas();const before=previewLoads;await page.reload();await canvas();await settled();assert.equal(previewLoads-before,1,'保存重开只加载一次画布');assert.equal(await page.evaluate(()=>JSON.stringify(window.__wb.doc)),doc,'保存重开文档一致');}
 async function published(expected) {assert.equal(await fixture('/fixture/publish'),204);const response=await page.goto(base+'/published');assert.equal(response.status(),200);assert.equal(response.headers()['x-compile-delta'],'0');await page.waitForNetworkIdle({idleTime:180, timeout: 3000}).catch(()=>{});assert.equal(await page.$$eval('[contenteditable],[data-wb-field],[data-wb-bridge],#wb-inspector',a=>a.length),0);if(expected)assert.equal(await page.$eval('.sky-c-text',e=>e.textContent),expected);}
 async function scrollArea(selector,width) {
  const box=await page.$eval(selector,e=>{e.scrollLeft=0;const r=e.getBoundingClientRect();return {x:r.x+Math.min(120,r.width/2),y:r.y+Math.min(80,r.height/2)};});
  await page.focus(selector);await page.keyboard.press('ArrowRight');await page.waitForFunction(s=>document.querySelector(s).scrollLeft>0,{},selector);const key=await page.$eval(selector,e=>e.scrollLeft);
  await page.$eval(selector,e=>e.scrollLeft=0);await page.mouse.move(box.x,box.y);await page.mouse.wheel({deltaX:150});await page.waitForFunction(s=>document.querySelector(s).scrollLeft>0,{},selector);const wheel=await page.$eval(selector,e=>e.scrollLeft);
  if(width===375){await page.$eval(selector,e=>e.scrollLeft=0);const cdp=await page.createCDPSession();await cdp.send('Input.dispatchTouchEvent',{type:'touchStart',touchPoints:[{x:Math.min(330,box.x+140),y:box.y}]});await cdp.send('Input.dispatchTouchEvent',{type:'touchMove',touchPoints:[{x:40,y:box.y}]});await cdp.send('Input.dispatchTouchEvent',{type:'touchEnd',touchPoints:[]});await page.waitForFunction(s=>document.querySelector(s).scrollLeft>0,{},selector);await cdp.detach();}
  console.log('SCROLL '+width+' '+selector+' '+JSON.stringify({key,wheel,touch:width===375}));
 }
 async function layouts() {
  for(const width of [1440,768,375])for(const kind of ['word','url','plain','chinese','short','long','pre']) {
   await page.goto("about:blank");await page.setViewport({width,height:1000,isMobile:width===375,hasTouch:width===375});const response=await page.goto(base+'/fixture/layout?case='+kind);assert.equal(response.status(),200);assert.equal(response.headers()['x-compile-delta'],'0');
   const s=await page.evaluate(()=>{const root=document.querySelector('.sky-c-text');const box=root.getBoundingClientRect();const range=document.createRange();range.selectNodeContents(root);const cells=[...root.querySelectorAll('th,td')].map(e=>{const range=document.createRange();range.selectNodeContents(e);const rects=[...range.getClientRects()].filter(r=>r.width>0);const b=e.getBoundingClientRect();return {text:e.textContent,lines:new Set(rects.map(r=>Math.round(r.y))).size,width:b.width,clipped:rects.some(r=>r.left<b.left-1||r.right>b.right+1),font:getComputedStyle(e).fontSize};});const area=root.querySelector('.sky-text-table,pre');return {page:document.documentElement.scrollWidth,viewport:innerWidth,box:{left:box.left,right:box.right,width:box.width},text:root.textContent,range:[...range.getClientRects()].map(r=>({x:r.x,right:r.right,y:r.y,width:r.width})),wrap:getComputedStyle(root).overflowWrap,area:area?{scroll:area.scrollWidth,client:area.clientWidth,overflow:getComputedStyle(area).overflowX}:null,cells};});
   records.push({width,kind,...s});assert.ok(s.page<=width,'页面不得横溢 '+width+' '+kind+' '+s.page);assert.ok(s.box.right<=width+1);
   if(['word','plain','url','chinese'].includes(kind)){assert.equal(s.wrap,'anywhere');assert.ok(s.range.every(r=>r.right<=s.box.right+1),'普通正文不裁切');if(kind==='word'||kind==='plain')assert.equal(s.text,'Abcdef123456'.repeat(45));if(kind==='url')assert.equal(s.text,'https://example.test/'+'Abcdef123456'.repeat(45));}
   if(kind==='short'){assert.equal(s.area.scroll,s.area.client,'短表无额外横滚');for(const cell of s.cells)assert.equal(cell.lines,1);}
   if(kind==='long'){assert.equal(s.cells[6].text,'中文说明保留完整。'.repeat(55)+'Abcdef123456'.repeat(45));for(const i of [0,1,2,3,4,5,7,8,9])assert.equal(s.cells[i].lines,1,'中文短语/日期保持一行');for(const cell of s.cells){assert.equal(cell.clipped,false);assert.equal(cell.font,'16px');}if(width===375){assert.ok(s.area.scroll>s.area.client);await scrollArea('.sky-text-table',width);}}
   if(kind==='pre'){assert.ok(s.area.scroll>s.area.client);assert.equal(s.text,'Abcdef123456'.repeat(45));await scrollArea('pre',width);}
   await page.screenshot({path:out+'/layout-'+kind+'-'+width+'.png'});console.log('LAYOUT '+width+' '+kind+' '+JSON.stringify({page:s.page,box:s.box,area:s.area}));
  }
 }
 try {
  if(process.env.GOWP_TEXT_COMPLEX_EDIT!=='1' && process.env.GOWP_TEXT_HOST_ONLY!=='1')await layouts();
  if(process.env.GOWP_TEXT_LAYOUT_ONLY==='1'){assert.deepEqual(errors,[]);console.log('TEXT-POLISH-OK');return;}
  for(const width of process.env.GOWP_TEXT_WIDTH?[Number(process.env.GOWP_TEXT_WIDTH)]:process.env.GOWP_TEXT_COMPLEX_EDIT==='1'?[1440]:[1440,768,375]){
   await page.goto("about:blank");await page.setViewport({width,height:1000,isMobile:width===375,hasTouch:width===375});await reset();const before=await state();
   let frame=await canvas();const hit=await frame.$eval('[data-sky-id="text"] p',e=>{const r=e.getBoundingClientRect();return document.elementFromPoint(r.x+20,r.y+10)?.closest('[data-sky-id]')?.dataset.skyId;});assert.equal(hit,'text');await frame.click('[data-sky-id="text"] p',{count:2,offset:{x:20,y:10}});
   await page.waitForFunction(()=>document.activeElement?.tagName==='TRIX-EDITOR');await settled();assert.deepEqual(await state(),before,'双击仅打开，HTML逐字不变且history0');
   await page.screenshot({path:out+'/editor-'+width+'.png',fullPage:true});
   if(process.env.GOWP_TEXT_COMPLEX_EDIT==='1'){await page.keyboard.press('End');await page.keyboard.type('旁边新增');await settled();await page.waitForFunction(()=>window.__wb.findNode('text').props.text.includes('旁边新增'),{timeout:3000});const after=await props();assert.match(after.text,/<table>/,'用户只编辑旁边文字时保留表格');assert.match(after.text,/<caption>交付清单<\/caption>/);assert.match(after.text,/alt="测试图片"/);return;}
   await page.evaluate(()=>window.__wb.setMobilePanel(false));await page.evaluate(()=>Promise.all(document.getAnimations().filter(a=>a.effect?.getTiming().iterations!==Infinity).map(a=>a.finished.catch(()=>{}))));await settled();frame=await canvas();await frame.click('[data-sky-id="text"] p',{offset:{x:20,y:10}});await settled();await page.evaluate(()=>window.__wb.setMobilePanel(false));await page.evaluate(()=>Promise.all(document.getAnimations().filter(a=>a.effect?.getTiming().iterations!==Infinity).map(a=>a.finished.catch(()=>{}))));frame=await canvas();if(width===375){
     await frame.$eval('[data-sky-id="text"] p',el=>el.dispatchEvent(new MouseEvent('contextmenu',{bubbles:true,cancelable:true,clientX:35,clientY:45})));
   }else {
     const paragraph = '[data-sky-id="text"] p';
     const x=await frame.$eval(paragraph,p=>{
       const r=p.getBoundingClientRect();
       for (let n=Math.floor(r.width/2);n>5;n-=15) if (document.elementFromPoint(r.left+n,r.top+10)?.closest('p')===p) return n;
       throw Error('正文被画布工具遮挡');
     });
     await frame.click(paragraph,{button:'right',offset:{x,y:10}});
   }
   await frame.waitForSelector('.wb-ctx-menu button');if(width===375){await frame.focus('.wb-ctx-menu button');await page.keyboard.press('Enter');}else await frame.click('.wb-ctx-menu button');await page.waitForFunction(()=>document.activeElement?.tagName==='TRIX-EDITOR');await settled();assert.deepEqual(await state(),before,'菜单仅打开不改HTML/history');
   assert.equal(await frame.$$eval('[contenteditable]',e=>e.length),0,'画布没有纯文本直改');
    const priorPreviews=nodePreviews;await page.focus('trix-editor');await page.keyboard.down('Control');await page.keyboard.press('Home');await page.keyboard.up('Control');await page.keyboard.type('旁边新增');await page.keyboard.press('Tab');await settled();await page.waitForFunction(()=>window.__wb.findNode('text').props.text.includes('旁边新增'),{timeout:3000});const beside=await props();assert.match(beside.text,/<table>/);assert.ok(beside.text.includes("<caption>交付清单</caption>"));assert.match(beside.text,/alt="测试图片"/);assert.ok(beside.text.includes("<pre>保留代码</pre>"));
    // 正文与表格同属 text 字段，等上一笔离开 500ms 历史合并窗口后再开始独立操作。
    await page.waitForFunction(()=>Date.now()-window.__wb.undoStack.at(-1)?.at>500,{timeout:3000});
    await page.click('trix-editor .sre-table-preview td');await page.waitForSelector('dialog[open] .sre-table-scroll');const cancelState=await state();await page.click('dialog[open] .btn-ghost');assert.deepEqual(await state(),cancelState,'取消表格不写history');
    await page.click('trix-editor .sre-table-preview td');await page.waitForSelector('dialog[open] .sre-table-scroll');await page.click('dialog[open] tbody td:nth-child(2)');await page.keyboard.press('End');await page.keyboard.type('单元新增');await page.screenshot({path:out+'/table-dialog-'+width+'.png'});await page.click('dialog[open] button[type=submit]');await page.waitForSelector('dialog[open]',{hidden:true});await settled();await page.waitForFunction(()=>window.__wb.findNode("text").props.text.includes("单元新增"),{timeout:3000});const cell=await props();assert.match(cell.text,/完整说明单元新增/);assert.equal((cell.text.match(/<table>/g)||[]).length,1,'替换表格不复制');
    await settled();assert.equal(nodePreviews-priorPreviews,2,'正文与表格各一次节点预览');await page.click('#wb-undo');await settled();assert.deepEqual(await props(),beside,'表格独立撤销');await page.click('#wb-redo');await settled();assert.deepEqual(await props(),cell,'表格独立重做');await saveReopen();assert.equal((await props()).text,cell.text);await published();assert.equal(await page.$$eval('table',e=>e.length),1);assert.equal(await page.$eval('caption',e=>e.textContent),'交付清单');assert.equal(await page.$eval('img',e=>e.alt),'测试图片');assert.equal(await page.$eval('pre',e=>e.textContent),'保留代码');console.log('COMPLEX-OPEN-SAVE-PUBLISH '+width);
  }
  await page.goto("about:blank");await page.setViewport({width:1440,height:1000});await reset('simple');await (await canvas()).click('[data-sky-id="text"] p',{count:2,offset:{x:20,y:10}});await page.waitForFunction(()=>document.activeElement?.tagName==='TRIX-EDITOR');await settled();
  const before=await props();await page.keyboard.press('End');await page.keyboard.type('第一笔');await page.keyboard.press('Tab');await settled();await page.waitForFunction(()=>window.__wb.findNode('text').props.text.includes('第一笔'),{timeout:3000});const after=await props();assert.notDeepEqual(after,before);assert.equal(await page.evaluate(()=>window.__wb.saveDraft()),true);await settled();
  await page.click('#wb-undo');await settled();assert.deepEqual(await props(),before,'逐笔撤销');await page.click('#wb-redo');await settled();assert.deepEqual(await props(),after,'逐笔重做');await saveReopen();assert.deepEqual(await props(),after);await published('简单正文第一笔');console.log('SIMPLE-EDIT-HISTORY-SAVE-PUBLISH');
  assert.deepEqual(errors,[]);console.log('NETWORK-ERRORS []');console.log('TEXT-POLISH-OK');
 } catch(e) {await page.screenshot({path:out+'/failure.png',fullPage:true});console.log('ERRORS '+JSON.stringify(errors));throw e;} finally {fs.writeFileSync(out+'/records.json',JSON.stringify(records,null,2));await browser.close();}
})().catch(e=>{console.error(e);process.exit(1);});
