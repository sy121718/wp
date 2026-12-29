const assert=require('node:assert/strict');
const fs=require('node:fs');
const { launch } = require('./puppeteer.cjs');
(async()=>{
 const browser=await launch({headless:true,args:['--no-sandbox','--disable-gpu']});
 const page=await browser.newPage(),base=process.argv[2],out=process.env.GOWP_HEADING_EDITOR_SCREENSHOTS||'/tmp/gowp-heading-editor-polish';fs.mkdirSync(out,{recursive:true});page.setDefaultTimeout(15000);
 const errors=[],network=[],records=[];
 page.on('dialog',dialog=>dialog.accept());
 page.on('pageerror',e=>errors.push(e.message));page.on('console',m=>{if(m.type()==='error')errors.push(m.text());});page.on('requestfailed',r=>network.push(r.url()+': '+r.failure()?.errorText));page.on('response',r=>{if(r.status()>=400)network.push(r.status()+' '+r.url());});
 const canvas=async()=> (await page.$('#wb-canvas')).contentFrame();
 const settled=async()=>{
  await page.waitForNetworkIdle({idleTime:300,timeout:2000}).catch(()=>{});
  await page.waitForFunction(()=>window.__wb&&!window.__wb._canvasTimer&&!window.__wb._geometryPendingPatch&&!document.querySelector('#wb-canvas')?.dataset.canvasLoading&&!document.querySelector('#wb-canvas')?.dataset.geometryValidating);
  await (await canvas()).waitForSelector('.sky-c-editable');
 };
 async function checkSize(device,width){
  await page.waitForFunction(d=>window.__wb.device===d,{},device);
  const live=await canvas();
  const actual=await live.evaluate(()=>innerWidth);
  const measured=await page.$eval('#wb-canvas',el=>el.clientWidth);
  assert.equal(actual,measured,'沙箱内外宽度一致');
  if(device==='desktop')assert.ok(actual>1024);
  else assert.equal(actual,width);
  assert.equal(await page.evaluate(()=>innerWidth),1440);
  return {device,width:actual};
 }
 let activeDevice='desktop',activeFrameWidth;
 async function checkDevice(label){
   const actual=await checkSize(activeDevice,activeFrameWidth);
   records.push({label,...actual});console.log('DEVICE '+label+' '+JSON.stringify(actual));
 }
 async function switchDevice(label){
  await page.click('#wb-device-'+activeDevice);
  await settled();await checkDevice(label);
 }
 const state=()=>page.evaluate(()=>({node:structuredClone(window.__wb.findNode('editable')),undo:window.__wb.undoStack.length}));
 async function select(tab){await page.evaluate(tab=>{window.__wb.select('editable');window.__wb.tab=tab;window.__wb.syncInspector();},tab);await settled();await checkDevice('field-'+tab);await page.waitForSelector('#wb-inspector .wb-field');}
 async function field(label,value,tab='content'){
  await select(tab);const before=await state();
  const h=await page.evaluateHandle(label=>{const key=({'文本内容':'text','语义标签':'tag','副标题':'subtitle','副标题字号':'subtitleFontSize','副标题与主标题间距':'subtitleSpacing','文本动画':'textAnim'})[label];const row=document.querySelector('#wb-inspector [data-prop-key="'+key+'"]') || [...document.querySelectorAll('#wb-inspector .wb-field')].find(e=>[...e.querySelectorAll('label')].some(l=>l.textContent===label));for(let box=row;box;box=box.parentElement){if(box.tagName==='DETAILS'&&!box.open)box.querySelector('summary').click();}return row?.querySelector('.wb-size-value')||row?.querySelector('input:not([type=hidden]):not([type=range]),select:not(.wb-unit-select),textarea');},label);const el=h.asElement();assert.ok(el,'真实字段 '+label+'，现有字段 '+JSON.stringify(await page.$$eval('#wb-inspector .wb-field label',a=>a.map(e=>e.textContent))));
  if(await el.evaluate(e=>e.tagName)==='SELECT'){const segmented=await el.evaluate(e=>e.hidden);if(segmented){const button=await page.evaluateHandle((e,value)=>e.closest('.wb-field').querySelector('[data-wb-seg-value="'+value+'"]'),el,value);assert.ok(button.asElement(),'可见单选按钮');await button.asElement().focus();await page.keyboard.press('Enter');}else await el.select(value);}else{await el.click();await el.focus();await page.keyboard.down('Control');await page.keyboard.press('A');await page.keyboard.up('Control');await page.keyboard.sendCharacter(value);await page.keyboard.press('Tab');}await settled();const after=await state();assert.notDeepEqual(after.node,before.node,label+' 修改');assert.equal(after.undo,before.undo+1,label+' 一次动作一次历史');await page.click('#wb-undo');await settled();assert.deepEqual((await state()).node,before.node,label+' undo');await page.click('#wb-redo');await settled();assert.deepEqual((await state()).node,after.node,label+' redo');records.push({field:label,before,after});console.log('HISTORY-OK '+label+' delta=1');
 }
 async function audit(label,frame=page){const s=await frame.evaluate(()=>{const rect=r=>({left:r.left,right:r.right,top:r.top,bottom:r.bottom,width:r.width,height:r.height});return {page:document.documentElement.scrollWidth,width:innerWidth,nodes:[...document.querySelectorAll('.sky-c-editable,.sky-c-control')].map(e=>{const parts=[e.querySelector('.sky-heading-main')||e,e.querySelector('.sky-heading-sub')].filter(Boolean).map(p=>{const r=document.createRange();r.selectNodeContents(p);const c=getComputedStyle(p);return {text:p.textContent,rect:rect(p.getBoundingClientRect()),ranges:[...r.getClientRects()].filter(x=>x.width>0).map(rect),font:c.fontSize,color:c.color,weight:c.fontWeight,overflow:c.overflow};});return {rect:rect(e.getBoundingClientRect()),gap:getComputedStyle(e).rowGap,parts};})};});records.push({label,...s});assert.ok(s.page<=s.width+1,label+' 页面无横溢');for(const n of s.nodes){for(const p of n.parts)assert.ok(p.ranges.every(r=>r.left>=n.rect.left-1&&r.right<=n.rect.right+1),label+' 文字完整');if(n.parts.length===2){const [a,b]=n.parts.map(x=>x.rect);assert.ok(Math.min(a.right,b.right)-Math.max(a.left,b.left)<=0.5||Math.min(a.bottom,b.bottom)-Math.max(a.top,b.top)<=0.5,label+' 主副分离');}}if(s.nodes.length===2)assert.notEqual(s.nodes[0].parts[1].font,s.nodes[1].parts[1].font,'实例字号隔离');}
 try{
  for(const [device,width,frameWidth] of [['desktop',1440,null],['tablet',768,768],['mobile',375,375]]){
  activeDevice=device;activeFrameWidth=frameWidth;
  await page.setViewport({width:1440,height:1000,isMobile:false,hasTouch:device==='mobile'});await page.goto(base+'/editor');assert.equal(await page.evaluate(async()=>{const r=await fetch('/fixture/reset',{method:'POST'});await r.arrayBuffer();return r.status;}),204);await page.reload();await settled();await switchDevice('before-edit-'+device);const initialFrame=await(await page.$('#wb-canvas')).contentFrame();await audit('before-edit-'+device,initialFrame);
  await field('文本内容','W'.repeat(500));assert.equal((await state()).node.props.text,'W'.repeat(500));
  await field('副标题','W'.repeat(200));assert.equal((await state()).node.props.subtitle,'W'.repeat(200));
  await field('语义标签','h1');assert.equal((await state()).node.props.tag,'h1');
  await select('content');const before=await state();if(width===375)await page.tap('[data-wb-grid-value="middle-left"]');else await page.click('[data-wb-grid-value="middle-left"]');await settled();const after=await state();assert.equal(after.node.props.subtitlePos,'middle-left');assert.equal(after.undo,before.undo+1);await page.click('#wb-undo');await settled();assert.deepEqual((await state()).node,before.node);await page.click('#wb-redo');await settled();assert.deepEqual((await state()).node,after.node);records.push({field:'副标题位置',before,after});console.log('HISTORY-OK 副标题位置 delta=1');
  await field('副标题字号','18','style');assert.equal((await state()).node.props.subtitleFontSize,'18px');await field('副标题与主标题间距','8','style');assert.equal((await state()).node.props.subtitleSpacing,'8px');await field('文本动画','words','motion');
  const saved=await page.evaluate(()=>JSON.stringify(window.__wb.doc));const response=page.waitForResponse(r=>r.url().endsWith('/api/page/draft/save'));await page.click('#wb-save-draft');assert.equal((await response).status(),200);await page.reload();await settled();assert.equal(await page.evaluate(()=>JSON.stringify(window.__wb.doc)),saved);await switchDevice('reopened-'+device);console.log('SAVE-REOPEN-OK '+device);
  await settled();const frame=await(await page.$('#wb-canvas')).contentFrame();await audit('editor-'+width,frame);await page.screenshot({path:out+'/editor-'+width+'.png'});
  assert.equal(await page.evaluate(async()=>{const r=await fetch('/fixture/publish',{method:'POST'});await r.text();return r.status;}),204);
  await page.setViewport({width,height:1000,isMobile:width===375,hasTouch:width===375});const r=await page.goto(base+'/published');assert.equal(r.status(),200);assert.equal(r.headers()['x-compile-delta'],'0');await page.evaluate(()=>Promise.all(document.getAnimations().map(a=>a.finished.catch(()=>{}))));await audit('published-'+width);assert.equal(await page.$eval('.sky-c-editable .sky-heading-main',e=>e.tagName),'H1');assert.equal(await page.$eval('.sky-c-editable .sky-heading-main',e=>e.textContent),'W'.repeat(500));assert.equal(await page.$$eval('[data-wb-field],[data-wb-bridge],[contenteditable],#wb-inspector',a=>a.length),0);await page.screenshot({path:out+'/published-'+width+'.png'});console.log('HEADING-EDIT-HISTORY-SAVE-PUBLISH '+width);}
  console.log('STATIC-GET-COMPILE-DELTA 0');assert.deepEqual(errors,[]);assert.deepEqual(network,[]);console.log('NETWORK-ERRORS []');console.log('HEADING-EDITOR-POLISH-OK');
 }catch(e){console.log('DEVICE-FAIL '+JSON.stringify(await page.evaluate(()=>({device:window.__wb?.device,width:document.querySelector('#wb-canvas')?.clientWidth,frame:document.querySelector('#wb-canvas-frame')?.getAttribute('style'),rect:document.querySelector('#wb-canvas')?.getBoundingClientRect().toJSON(),shell:innerWidth}))));await page.screenshot({path:out+'/failure.png',fullPage:true});console.log('FAIL-DOM '+JSON.stringify(await page.evaluate(()=>({inspector:document.querySelector('#wb-inspector')?.innerHTML,notice:window.__wb?.notice,device:window.__wb?.device,frameWidth:document.querySelector('#wb-canvas')?.clientWidth,frameRect:document.querySelector('#wb-canvas')?.getBoundingClientRect().toJSON(),frameStyle:document.querySelector('#wb-canvas')?.getAttribute('style'),shell:innerWidth}))));throw e;}finally{fs.writeFileSync(out+'/records.json',JSON.stringify({records,errors,network},null,2));await browser.close();}
})().catch(e=>{console.error(e);process.exitCode=1;});