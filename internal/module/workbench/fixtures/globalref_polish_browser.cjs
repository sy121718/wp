const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');

if (process.argv[2] === '--contracts') {
 for (const [variable, moduleName] of [['slotEl', 'interaction'], ['slotHit', 'menu']]) {
  const source = fs.readFileSync(path.join(__dirname, '../http/scripts/bridge', moduleName + '.ts'), 'utf8');
  const start = source.indexOf("send('wb-slot-select', {", source.indexOf('if (' + variable + ')'));
  const end = source.indexOf('});',start);
  assert.ok(start>=0&&end>start);const block=source.slice(start,end+3);
  for (const reason of ['', 'ref_unavailable', 'ref_empty']) {
   let message, name;
   const attrs = {'data-sky-slot':'header','data-sky-ref':'__structure_template__missing','data-sky-slot-ref-kind':'template','data-sky-id':'__layout_header','data-sky-degrade':reason};
   new Function(variable, 'send', block)({getAttribute:key=>attrs[key]||null},(type,payload)=>{message=payload;name=type;});
   assert.equal(name,'wb-slot-select');
   assert.equal(message.ref,'__structure_template__missing');
   assert.equal(message.refKind,'template');
   assert.equal(message.degrade,reason,variable+' 应传递降级原因');
  }
 }
 console.log('GLOBALREF-CONTRACTS-OK');
}
else {
 const { launch } = require('./puppeteer.cjs');
 (async()=>{
 const browser=await launch({headless:true,args:['--no-sandbox','--disable-gpu']});
 const page=await browser.newPage(),base=process.argv[2],out=process.env.GOWP_GLOBALREF_SCREENSHOTS||'/tmp/gowp-globalref-polish';fs.mkdirSync(out,{recursive:true});
 const errors=[],consoleErrors=[],network=[],failed=[];
 page.on('requestfailed',r=>failed.push({url:r.url().replace(base,''),error:r.failure()?.errorText}));page.on('pageerror',e=>errors.push(e.message));page.on('console',m=>{if(m.type()==='error')consoleErrors.push(m.text())});page.on('response',r=>network.push({status:r.status(),url:r.url().replace(base,'')}));
 async function settled(){await page.waitForNetworkIdle({idleTime:150, timeout: 3000}).catch(()=>{});await page.waitForFunction(()=>!document.querySelector('#wb-canvas')?.dataset.geometryValidating&&!window.__wb._geometryPendingPatch)}
 async function frame(){return await (await page.$('#wb-canvas')).contentFrame()}
 async function open(scenario){await page.goto(base+'/editor?scenario='+scenario,{waitUntil:'networkidle0'});await page.waitForFunction(()=>window.__wb?.doc.root.length===3);await settled();await page.evaluate(()=>{window.__slotMessages=[];window.addEventListener('message',e=>{if(e.data?.type==='wb-slot-select')window.__slotMessages.push({data:e.data,origin:e.origin,source:e.source===document.querySelector('#wb-canvas').contentWindow})})})}
 async function choose(scenario,kind,degrade,width){
 const f=await frame(),slot=await f.$('[data-sky-slot="header"]');assert.ok(slot,'真实编译槽位存在');console.log('SLOT-RECT '+scenario+' '+JSON.stringify(await slot.evaluate(e=>({rect:e.getBoundingClientRect().toJSON(),html:e.outerHTML,display:getComputedStyle(e).display,minHeight:getComputedStyle(e).minHeight}))));
 await page.evaluate(()=>{window.__wb.selectedSlot=null;window.__slotMessages=[]});await slot.click();await page.waitForFunction(()=>window.__wb.selectedSlot?.slot==='header'&&window.__slotMessages.length>0);await settled();
 let state=await page.evaluate(()=>({slot:window.__wb.selectedSlot,messages:window.__slotMessages,panel:document.querySelector('#wb-inspector').innerText,links:[...document.querySelectorAll('#wb-inspector a')].map(a=>a.href)}));
 await page.evaluate(()=>{const current=JSON.stringify(window.__wb.selectedSlot),f=document.querySelector('#wb-canvas');const data={...window.__slotMessages[0].data,slot:'footer',ref:'forged'};dispatchEvent(new MessageEvent('message',{data,origin:location.origin,source:window}));if(JSON.stringify(window.__wb.selectedSlot)!==current)throw Error('异源窗口消息被接受');dispatchEvent(new MessageEvent('message',{data:{...data,token:'forged'},origin:'null',source:f.contentWindow}));if(JSON.stringify(window.__wb.selectedSlot)!==current)throw Error('异站消息被接受')});
 assert.equal(state.slot.refKind,kind);assert.equal(state.slot.degradable,degrade);assert.ok(state.messages.length>0);for(const m of state.messages){assert.equal(m.origin,'null');assert.equal(m.data.wb,'editor-bridge');assert.equal(m.data.v,1);assert.ok(m.data.token);assert.equal(m.source,true);assert.equal(m.data.refKind,kind);assert.equal(Boolean(m.data.degrade),degrade)}
 if(degrade){assert.ok(await slot.evaluate(e=>e.getBoundingClientRect().height>=44),'降级槽位至少44px点击高度');assert.ok(state.panel.includes('没能展开'));assert.equal(state.links.length,0)}else{assert.equal(state.links.length,1);assert.equal(await slot.evaluate(e=>e.getBoundingClientRect().height),35,'正常槽位尺寸不变')}
 await page.evaluate(()=>{window.__wb.selectedSlot=null;window.__slotMessages=[]});await slot.click({button:'right'});await page.waitForFunction(()=>window.__slotMessages.length>0);assert.equal(await page.evaluate(()=>window.__wb.selectedSlot.degradable),degrade);
 if(width===375){await page.evaluate(()=>{window.__wb.selectedSlot=null;window.__slotMessages=[]});await slot.tap();await page.waitForFunction(()=>window.__slotMessages.length>0);const touch=await page.evaluate(()=>({slot:window.__wb.selectedSlot,message:window.__slotMessages[0]}));assert.equal(touch.slot.refKind,kind);assert.equal(touch.slot.degradable,degrade);assert.equal(touch.message.origin,'null');assert.ok(touch.message.data.token);assert.equal(touch.message.source,true);assert.equal(touch.message.data.refKind,kind);assert.equal(Boolean(touch.message.data.degrade),degrade)}
 await settled();
 if(!degrade){const link=await page.$('#wb-inspector a');await link.focus();assert.equal(await link.evaluate(e=>document.activeElement===e),true);await page.keyboard.press('Tab');}
 console.log('SLOT '+JSON.stringify({scenario,width,...state}));
 }
 try{
 await page.setViewport({width:2200,height:1100,hasTouch:true});

 for(const scenario of ['block','template','empty','missing','missing-template']){
 await open(scenario);
 for(const [width,device] of [[1440,'desktop'],[768,'tablet'],[375,'mobile']]){
 await page.setViewport({width:2200,height:1100,hasTouch:true});await page.evaluate(({device,width})=>{window.__wb.setDevice(device);document.querySelector('#wb-canvas-frame').style.width=width+'px'}, {device,width});await settled();
 await choose(scenario,scenario.includes('template')?'template':'block',!['block','template'].includes(scenario),width);
 const f=await frame();const dom=await f.evaluate(()=>({width:innerWidth,contentWidth:document.body.clientWidth,scrollWidth:document.documentElement.scrollWidth,slots:[...document.querySelectorAll('[data-sky-slot]')].map(e=>({ref:e.dataset.skySlotRef||e.dataset.skyRef,kind:e.dataset.skySlotRefKind,reason:e.dataset.skyDegrade,height:e.getBoundingClientRect().height,display:getComputedStyle(e).display})),headings:[...document.querySelectorAll('.sky-c-first-b-title, .sky-c-second-b-title, .sky-c-plain-b-title')].map(e=>({text:e.textContent,id:e.closest('[data-sky-id]').dataset.skyId,font:getComputedStyle(e).fontSize}))}));
 assert.equal(dom.width,width,'画布实际三端宽度');assert.equal(dom.scrollWidth,dom.contentWidth,'画布无横向溢出');assert.deepEqual(dom.headings.map(h=>h.text),['实例甲','实例乙','主块标题']);assert.equal(new Set(dom.headings.map(h=>h.id)).size,3);console.log('EDITOR-DOM '+width+' '+JSON.stringify(dom));
 await page.screenshot({path:out+'/editor-'+scenario+'-'+width+'.png',fullPage:true});
 }
 if(scenario==='template'){
 const href=await page.$eval('#wb-inspector a',e=>e.getAttribute('href'));assert.equal(new URL(href,base).searchParams.get('template'),'tpl-header');
 const nav=page.waitForNavigation({waitUntil:'networkidle0'});await page.click('#wb-inspector a');await nav;assert.equal(new URL(page.url()).searchParams.get('template'),'tpl-header');await page.waitForFunction(()=>window.__wb?.doc.root[0]?.props.text==='结构模板页眉');console.log('PRODUCTION-TEMPLATE-NAVIGATION-OK');
 }
 }
 // 工具条留白仍然选中槽位，编辑按钮独立进入该槽位的模板。
 await open('template');
 const toolFrame=await frame();
 await toolFrame.hover('[data-sky-slot="header"]');
 await toolFrame.waitForSelector('.wb-slot-bar',{visible:true});
 await toolFrame.click('.wb-slot-bar',{offset:{x:3,y:10}});
 await page.waitForFunction(()=>window.__wb.selectedSlot?.slot==='header');
 assert.equal(await page.evaluate(()=>window.__wb.selectedSlot.refKind),'template');
 const editNav=page.waitForNavigation({waitUntil:'networkidle0'});
 await toolFrame.click('.wb-slot-bar-btn:not(.is-alt)');
 await editNav;
 assert.equal(new URL(page.url()).searchParams.get('template'),'tpl-header');
 await page.waitForFunction(()=>window.__wb?.doc.root[0]?.props.text==='结构模板页眉');
 console.log('SLOT-TOOLBAR-OK');
 await open('block');await page.evaluate(()=>window.__wb.select('plain'));await settled();
 const input=await page.$('#wb-inspector [data-wb-path="blockId"]');assert.ok(input,'正式全局块ID控件');await input.focus();await page.keyboard.down('Control');await page.keyboard.press('A');await page.keyboard.up('Control');await page.keyboard.type('alternate');await page.keyboard.press('Tab');await settled();assert.equal(await page.evaluate(()=>window.__wb.findNode('plain').props.blockId),'alternate');
 await page.click('#wb-undo');await settled();assert.equal(await page.evaluate(()=>window.__wb.findNode('plain').props.blockId),'shared');await page.click('#wb-redo');await settled();assert.equal(await page.evaluate(()=>window.__wb.findNode('plain').props.blockId),'alternate');console.log('EDIT-UNDO-REDO-OK');
 const snapshot=await page.evaluate(()=>JSON.stringify(window.__wb.doc));const saving=page.waitForResponse(r=>r.url().endsWith('/api/page/draft/save'));await page.click('#wb-save-draft');assert.equal((await saving).status(),200);await settled();await page.reload({waitUntil:'networkidle0'});await page.waitForFunction(()=>window.__wb?.doc.root.length===3);assert.equal(await page.evaluate(()=>JSON.stringify(window.__wb.doc)),snapshot);console.log('SAVE-REOPEN-OK');
 assert.equal(await page.evaluate(async()=>{const response=await fetch('/publish',{method:'POST'});await response.arrayBuffer();return response.status}),204);await page.goto(base+'/published',{waitUntil:'networkidle0'});
 for(const width of [1440,768,375]){await page.setViewport({width,height:1000,isMobile:width===375,hasTouch:width===375});const dom=await page.evaluate(()=>({width:innerWidth,scrollWidth:document.documentElement.scrollWidth,text:[...document.querySelectorAll('.sky-c-first-b-title, .sky-c-second-b-title, .sky-c-plain-b-title')].map(e=>e.textContent),slots:document.querySelectorAll('.sky-slot-frame,[data-sky-slot-ref-kind],[data-wb-bridge],#wb-inspector').length,headings:[...document.querySelectorAll('h2')].map(e=>({text:e.textContent,font:getComputedStyle(e).fontSize,right:e.getBoundingClientRect().right}))}));assert.deepEqual(dom.text,['实例甲','实例乙','替换主块']);assert.equal(dom.slots,0);assert.equal(await page.evaluate(()=>document.documentElement.outerHTML.includes('.wb-slot[data-sky-degrade]')),false,'发布不含桥接空槽样式');assert.equal(dom.scrollWidth,dom.width);console.log('PUBLISHED-DOM '+width+' '+JSON.stringify(dom));await page.screenshot({path:out+'/published-'+width+'.png',fullPage:true});await page.mouse.wheel({deltaY:100});await page.keyboard.press('Tab');}
 assert.deepEqual(errors,[]);assert.deepEqual(consoleErrors,[]);assert.deepEqual(failed,[]);assert.deepEqual(network.filter(r=>r.status>=400),[]);console.log('NETWORK '+JSON.stringify(network));console.log('SCREENSHOTS '+out);console.log('GLOBALREF-POLISH-OK');
 }catch(e){console.error('FAIL-ERROR',e.stack);await page.screenshot({path:out+'/failure.png',fullPage:true});console.log('FAIL-STATE '+await page.evaluate(()=>JSON.stringify({url:location.href,notice:window.__wb?.notice,slot:window.__wb?.selectedSlot,panel:document.querySelector('#wb-inspector')?.innerText})));throw e}finally{await browser.close()}
 })().catch(e=>{console.error(e);process.exit(1)});
}