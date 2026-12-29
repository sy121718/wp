const { canvasReady } = require('./canvas-frame.cjs');
const assert = require("node:assert/strict");
const fs = require("node:fs");
const { launch } = require('./puppeteer.cjs');
(async () => {
 const browser=await launch({headless:true,args:["--no-sandbox","--disable-gpu"]});
 const page=await browser.newPage(),base=process.argv[2],out=process.env.GOWP_FAQ_SCREENSHOTS||"/tmp/gowp-faq-polish";
 fs.mkdirSync(out,{recursive:true});page.setDefaultTimeout(12000);
 const crypto=require('node:crypto'),requests=new WeakMap(),previewEvidence=[],responseTasks=[];
 const errors=[],resourceErrors=[],network=[];let requestSeq=0,saveRequests=0,invalidSave;
 const fingerprint=raw=>crypto.createHash('sha256').update(raw).digest('hex').slice(0,16);
 page.on('pageerror',e=>errors.push(e.message));
 page.on('console',m=>{if(m.type()==='error')resourceErrors.push({text:m.text(),url:m.location().url||''})});
 page.on('requestfailed',r=>errors.push(r.url()+' '+r.failure()?.errorText));
 page.on('request',r=>{
  if(r.url().endsWith('/api/page/draft/save')){
   saveRequests++;
   const doc=JSON.parse(r.postData()).draftDocument;
   if(doc.root.find(n=>n.id==='faq')?.props.items[3]?.question==='')invalidSave=r;
  }
  if(!r.url().includes('/workbench/preview'))return;
  const raw=new URLSearchParams(r.postData()||'').get('draftDocument')||'';
  let items;try{items=JSON.parse(raw).root.find(n=>n.id==='faq')?.props?.items}catch{}
  requests.set(r,{id:++requestSeq,hash:fingerprint(raw),items,invalid:Array.isArray(items)&&items.some(x=>!x.question?.trim()||x.answer==='')});
 });
 page.on('response',r=>{
  const request=requests.get(r.request()),expected=r.status()===422&&(r.request()===invalidSave || r.url().endsWith('/workbench/preview')&&request?.invalid===true);
  network.push({status:r.status(),url:r.url().replace(base,''),expected});
  if(!request)return;
  responseTasks.push((async()=>{
   const body=r.status()===422?await r.text():undefined;
   const current=await page.evaluate(()=>({raw:JSON.stringify(window.__wb?.doc),pending:!!window.__wb?._geometryPendingPatch,validating:document.querySelector('#wb-canvas')?.dataset.geometryValidating,notice:window.__wb?.notice}));
   previewEvidence.push({...request,status:r.status(),expected,body,current:{hash:fingerprint(current.raw||''),pending:current.pending,validating:current.validating,notice:current.notice}});
   if(expected)assert.match(body,/第 [0-9]+ 条缺少(?:答案|问题)/);
  })().catch(e=>errors.push('预览证据: '+e.message)));
 });
 const verifyNetwork=async()=>{
  await Promise.all(responseTasks);
  fs.writeFileSync(out+'/preview-evidence.json',JSON.stringify(previewEvidence,null,2));
  const expected=network.filter(r=>r.expected),actualResource=resourceErrors.filter(x=>x.text==='Failed to load resource: the server responded with a status of 422 (Unprocessable Entity)'&&(x.url.startsWith(base+'/workbench/preview')||x.url===base+'/api/page/draft/save'));
  assert.deepEqual(resourceErrors.filter(x=>!actualResource.includes(x)),[]);
  assert.equal(actualResource.length,expected.length,'每条预期资源错误均有对应的无效请求422');
  assert.deepEqual(network.filter(r=>r.status>=400&&!r.expected),[]);assert.deepEqual(errors,[]);
  const invalidSaves=expected.filter(r=>r.url==='/api/page/draft/save').length;
  assert.equal(invalidSaves,process.env.GOWP_FAQ_LAYOUT_ONLY==='1'?0:1);
  console.log('NETWORK-OK '+JSON.stringify({expectedInvalidPreview:expected.length-invalidSaves,expectedInvalidSave:invalidSaves,otherErrors:0}));
 };
 const settled=async()=>{await page.waitForNetworkIdle({idleTime:250, timeout: 3000}).catch(()=>{});await page.waitForFunction(()=>!document.querySelector("#wb-canvas")?.dataset.geometryValidating&&!window.__wb?._geometryPendingPatch)};
 const stable=async()=>{await page.mouse.move(0,999);await page.waitForFunction(()=>document.getAnimations().every(a=>a.playState!=="running"))};
 const head=i=>'.sky-c-faq > details:nth-child('+(i+1)+') > summary';
 const open=i=>page.$eval(head(i),e=>e.parentElement.open);
 async function layout(width,variant){
  assert.equal((await page.goto(base+"/fixture/layout?variant="+variant,{waitUntil:"networkidle0"})).status(),200);await stable();
  const state=await page.evaluate(()=>{
   const root=document.querySelector('.sky-c-faq'),q=root.querySelector('.sky-faq-question'),answer=root.querySelector('.sky-faq-answer'),arrow=root.querySelector('svg'),r=arrow.getBoundingClientRect(),range=document.createRange();range.selectNodeContents(q);
   const qr=[...range.getClientRects()].map(r=>({left:r.left,right:r.right,top:r.top,bottom:r.bottom}));range.selectNodeContents(answer);const ar=[...range.getClientRects()].map(r=>({left:r.left,right:r.right}));
   const doc=document.documentElement;return {client:doc.clientWidth,scroll:doc.scrollWidth,q:q.textContent,answer:answer.textContent,questionWrap:getComputedStyle(q).overflowWrap,answerWrap:getComputedStyle(answer).overflowWrap,qr,ar,arrow:{left:r.left,right:r.right,hit:arrow.contains(document.elementFromPoint(r.x+r.width/2,r.y+r.height/2))},items:root.querySelectorAll(':scope > details').length,entities:[...document.querySelectorAll('script[type="application/ld+json"]')].map(e=>JSON.parse(e.textContent)).filter(x=>x['@type']==='FAQPage').flatMap(x=>x.mainEntity)};
  });
  console.log('LAYOUT '+JSON.stringify({width,variant,...state}));
  await page.screenshot({path:out+'/'+variant+'-'+width+'.png',fullPage:true});
  assert.ok(state.scroll<=state.client,'文档不产生横向溢出');
  assert.ok(state.arrow.left>=0&&state.arrow.right<=state.client&&state.arrow.hit,'箭头可见且命中');
  if(variant==='long'){assert.equal(state.q,'W'.repeat(180));assert.equal(state.answer,'LongURLToken'.repeat(100));assert.ok(state.qr.length>1);assert.ok(state.ar.every(r=>r.right<=state.client&&r.left>=0));}
  assert.equal(state.entities.length,state.items);
  assert.ok(state.entities.every(x=>x['@type']==='Question'&&x.name&&x.acceptedAnswer['@type']==='Answer'&&x.acceptedAnswer.text));
  const cdp=await page.createCDPSession();try{const ax=await cdp.send('Accessibility.getFullAXTree');assert.ok(ax.nodes.some(n=>n.role?.value==='DisclosureTriangle'&&n.name?.value===state.q),'原生折叠具有完整问题名称')}finally{await cdp.detach()}
 }
 async function interactions(width){
  await page.goto(base+'/fixture/layout',{waitUntil:'networkidle0'});assert.equal(await open(0),true);
  await page.click(head(0));await stable();assert.equal(await open(0),false);
  await page.focus(head(0));await page.keyboard.press('Enter');await stable();assert.equal(await open(0),true);
  await page.keyboard.press('Space');await stable();assert.equal(await open(0),false);
  await page.keyboard.press('Tab');assert.equal(await page.$eval(head(1),e=>e===document.activeElement&&e.matches(':focus-visible')),true);
  assert.notEqual(await page.$eval(head(1),e=>getComputedStyle(e).outlineStyle),'none');
  await page.keyboard.press('Enter');await stable();await page.click(head(2));await stable();assert.equal(await open(1),true);assert.equal(await open(2),true);
  if(width===375){await page.touchscreen.tap(...await page.$eval(head(0),e=>{const r=e.getBoundingClientRect();return[r.x+r.width/2,r.y+r.height/2]}));await stable();assert.equal(await open(0),true);}
  console.log('NATIVE-INTERACTIONS-OK '+width);
 }
 const node=()=>page.evaluate(()=>structuredClone(window.__wb.findNode('faq')));
 const flush=async()=>{assert.equal(await page.evaluate(()=>window.__wb.saveDraft()),true);await settled()};
 const canvas=async()=>canvasReady(page,'[data-sky-id="faq"]');
 async function history(before,after,label,persist=true){
  if(persist)await flush();else await settled();assert.deepEqual(await node(),after,label+' apply');
  await page.click('#wb-undo');await settled();assert.deepEqual(await node(),before,label+' undo');
  await page.click('#wb-redo');await settled();assert.deepEqual(await node(),after,label+' redo');
  console.log('HISTORY-OK '+label);
 }
 try{
  if(process.env.GOWP_FAQ_EDITOR_ONLY!=='1')for(const width of [1440,768,375]){await page.setViewport({width,height:1000,isMobile:width===375,hasTouch:width===375});for(const variant of ['long','default','many'])await layout(width,variant);await interactions(width)}
  if(process.env.GOWP_FAQ_LAYOUT_ONLY==='1'){await verifyNetwork();console.log('FAQ-POLISH-OK');return;}
  await page.setViewport({width:1440,height:1000,isMobile:false,hasTouch:false});await page.goto(base+'/editor',{waitUntil:'networkidle0'});await canvas();await page.evaluate(()=>window.__wb.select('faq'));await settled();
  const input='#wb-inspector input[placeholder="问题1"]';const before=await node();await page.click(input,{count:3});await page.keyboard.down('Control');await page.keyboard.press('A');await page.keyboard.up('Control');await page.keyboard.type('保存后的常见问题？');await page.keyboard.press('Tab');await settled();let after=await node();assert.equal(after.props.items[0].question,'保存后的常见问题？');await history(before,after,'question');
  {const before=await node();await page.click('#wb-inspector .wb-faq-answer-field trix-editor');await page.keyboard.down('Control');await page.keyboard.press('A');await page.keyboard.up('Control');await page.keyboard.sendCharacter('编辑后的富文本答案');await page.waitForFunction(()=>window.__wb.findNode('faq').props.items[0].answer.includes('编辑后的富文本答案'));await page.keyboard.press('Tab');await settled();const after=await node();assert.ok(after.props.items[0].answer.includes('编辑后的富文本答案'));await history(before,after,'answer');}
  {const before=await node();await page.click('#wb-inspector .wb-repeater-row input[type="checkbox"]');await settled();const after=await node();assert.equal(after.props.items[0].open,!before.props.items[0].open);await history(before,after,'default-open');}
  {const before=await node();await page.click('#wb-inspector .wb-repeater-add');const after=await node();assert.equal(after.props.items.length,before.props.items.length+1);await history(before,after,'add',false);}
  {const before=await node();await page.click('#wb-inspector input[placeholder="问题4"]',{count:3});await page.keyboard.down('Control');await page.keyboard.press('A');await page.keyboard.up('Control');await page.keyboard.sendCharacter('新增保留的问题？');await page.keyboard.press('Tab');await settled();const after=await node();assert.equal(after.props.items[3].question,'新增保留的问题？');await history(before,after,'added-question',false);}
  {const before=await node();const fields=await page.$$('#wb-inspector .wb-faq-answer-field trix-editor');await fields.at(-1).click();await page.keyboard.down('Control');await page.keyboard.press('a');await page.keyboard.up('Control');await page.keyboard.sendCharacter('新增条目的完整答案');await page.waitForFunction(()=>window.__wb.findNode('faq').props.items[3].answer.includes('新增条目的完整答案'));await page.keyboard.press('Tab');await settled();const after=await node();console.log('VALID-ADDED-DRAFT '+JSON.stringify(after));assert.ok(after.props.items[3].answer.includes('新增条目的完整答案'));assert.ok(before.props.items[3].answer);await history(before,after,'added-answer');}
  // 新增条目已有默认答案。显式清空问题，再独立修正，撤销后应保留未完成的草稿。
  {
   const input='#wb-inspector input[placeholder="问题4"]';
   const valid=await node();
   await page.click(input);await page.keyboard.down('Control');await page.keyboard.press('a');await page.keyboard.up('Control');
   await page.keyboard.press('Backspace');await page.keyboard.press('Tab');
   await page.waitForFunction(()=>window.__wb.findNode('faq').props.items[3].question==='');
   await settled();
   const incomplete=await node();
   await page.evaluate(()=>window.__wb.commitPendingHistory());
   await page.waitForFunction(()=>Date.now()-(window.__wb.undoStack.at(-1)?.at || 0)>500);
   await page.click(input);await page.keyboard.sendCharacter(valid.props.items[3].question);await page.keyboard.press('Tab');
   await settled();assert.deepEqual(await node(),valid);
   await page.click('#wb-undo');await settled();assert.deepEqual(await node(),incomplete);
   const count=saveRequests,doc=await page.evaluate(()=>JSON.stringify(window.__wb.doc));
   const rejected=page.waitForResponse(r=>r.url().endsWith('/api/page/draft/save'));
   assert.equal(await page.evaluate(()=>window.__wb.saveDraft()),false);
   const error=await rejected;assert.equal(error.status(),422);
   assert.match(await page.$eval('#wb-alert[data-scope=save]:not([hidden]) [role=alert]',el=>el.textContent),/第 4 条缺少问题/);
   assert.equal(saveRequests,count+1);assert.equal(await page.evaluate(()=>JSON.stringify(window.__wb.doc)),doc);
   assert.equal(await page.$eval(input,el=>el.value),'');
   console.log('INVALID-UNDO-SAVE-BLOCKED');
   await page.click('#wb-redo');await settled();assert.deepEqual(await node(),valid);await flush();
   assert.equal(await page.$('#wb-alert[data-scope=save]:not([hidden])'),null);
   console.log('VALID-REDO-SAVE-RESTORED');
  }
  await flush();
  {const before=await node();const buttons=await page.$$('#wb-inspector .wb-repeater-row .wb-icon-btn');await buttons[2].click();await settled();const after=await node();assert.equal(after.props.items.length,before.props.items.length-1);assert.equal(after.props.items.at(-1).question,'新增保留的问题？');await history(before,after,'remove');}
  await flush();const beforeSave=await page.evaluate(()=>JSON.stringify(window.__wb.doc));const saving=page.waitForResponse(r=>r.url().endsWith('/api/page/draft/save'));await page.click('#wb-save-draft');assert.equal((await saving).status(),200);await settled();await page.reload({waitUntil:'networkidle0'});await canvas();assert.equal(await page.evaluate(()=>JSON.stringify(window.__wb.doc)),beforeSave);assert.equal((await node()).props.items.at(-1).question,'新增保留的问题？');assert.ok((await node()).props.items.at(-1).answer.includes('新增条目的完整答案'));console.log('SAVE-REOPEN-OK');
  const expectedItems=(await node()).props.items;
  for(const[device,width]of[['desktop',1440],['tablet',768],['mobile',375]]){
   await page.click('#wb-device-'+device);await settled();const frame=await canvas();
   const state=await frame.evaluate(()=>({client:document.documentElement.clientWidth,scroll:document.documentElement.scrollWidth,questions:[...document.querySelectorAll('.sky-faq-question')].map(e=>e.textContent)}));
   assert.ok(state.scroll<=state.client,'编辑画布不横溢出');if(device!=='desktop')assert.equal(state.client,width);assert.deepEqual(state.questions,expectedItems.map(x=>x.question));
   console.log('EDITOR-DEVICE '+JSON.stringify({device,...state}));await page.screenshot({path:out+'/editor-'+width+'.png',fullPage:true});
  }
  assert.equal(await page.evaluate(async()=>{const r=await fetch('/fixture/publish',{method:'POST'});await r.arrayBuffer();return r.status}),204);await page.goto(base+'/published',{waitUntil:'networkidle0'});
  assert.equal(await page.$$eval('[contenteditable],[data-wb-field],[data-wb-geometry],[data-wb-bridge],#wb-inspector',e=>e.length),0);assert.equal(await page.$eval('.sky-c-faq > details:first-child .sky-faq-question',e=>e.textContent),'保存后的常见问题？');
  for(const width of [1440,768,375]){
   await page.setViewport({width,height:1000,isMobile:width===375,hasTouch:width===375});await stable();
   const state=await page.evaluate(items=>{
    const text=html=>{const el=document.createElement('div');el.innerHTML=html;return el.textContent};
    return{client:document.documentElement.clientWidth,scroll:document.documentElement.scrollWidth,actual:[...document.querySelectorAll('.sky-c-faq > details')].map(e=>({question:e.querySelector('.sky-faq-question').textContent,answer:e.querySelector('.sky-faq-answer').textContent,open:e.open})),expected:items.map(x=>({question:x.question,answer:text(x.answer),open:!!x.open})),entities:[...document.querySelectorAll('script[type="application/ld+json"]')].map(e=>JSON.parse(e.textContent)).filter(x=>x['@type']==='FAQPage').flatMap(x=>x.mainEntity)};
   },expectedItems);
   assert.ok(state.scroll<=state.client);assert.deepEqual(state.actual,state.expected,'静态产物保留完整保存条目与答案');assert.equal(state.entities.length,expectedItems.length);assert.ok(state.entities.some(x=>x.name==='新增保留的问题？'&&x.acceptedAnswer.text==='新增条目的完整答案'));
   console.log('PUBLISHED '+JSON.stringify({width,...state}));await page.screenshot({path:out+'/published-'+width+'.png',fullPage:true});
  }
  await verifyNetwork();console.log('FAQ-POLISH-OK');
 }catch(e){await Promise.all(responseTasks);fs.writeFileSync(out+'/preview-evidence.json',JSON.stringify(previewEvidence,null,2));await page.screenshot({path:out+'/failure.png',fullPage:true});console.log('ERRORS '+JSON.stringify(errors));console.log('NETWORK '+JSON.stringify(network.slice(-15)));console.log('DRAFT '+await page.evaluate(()=>JSON.stringify(window.__wb?.doc)));console.log('INSPECTOR '+await page.evaluate(()=>document.querySelector('#wb-inspector')?.innerText));throw e}finally{await browser.close()}
})().catch(e=>{console.error(e);process.exitCode=1});
