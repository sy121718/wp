const assert = require('node:assert/strict');
const fs = require('node:fs');
const puppeteer = require(process.env.GOWP_PUPPETEER_MODULE || '/home/sky/.dsh/profiles/desktop/node_modules/puppeteer-core');
(async () => {
 const browser = await puppeteer.launch({executablePath:process.env.GOWP_CHROME || '/usr/bin/google-chrome',headless:true,args:['--no-sandbox','--disable-background-networking']});
 const page=await browser.newPage(),base=process.argv[2],out=process.env.GOWP_LIST_SCREENSHOTS || '/tmp/gowp-list-polish';
 fs.mkdirSync(out,{recursive:true});page.setDefaultTimeout(15000);
 const errors=[],network=[],evidence=[];
 page.on('pageerror',e=>errors.push(e.message));page.on('console',m=>{if(m.type()==='error')errors.push(m.text())});
 page.on('response',r=>{if(r.status()>=400)network.push({url:r.url(),status:r.status()})});
 page.on('requestfailed',r=>network.push({url:r.url(),error:r.failure()?.errorText}));
 async function audit(label,editor=false){
  const result=await page.evaluate(editor=>{
   const d=editor?document.querySelector('#wb-canvas').contentDocument:document;
   const rect=e=>{const r=e.getBoundingClientRect();return {x:r.x,y:r.y,w:r.width,h:r.height,right:r.right,bottom:r.bottom}};
   return {width:d.documentElement.clientWidth,scroll:d.documentElement.scrollWidth,overflow:editor?Array.from(d.querySelectorAll("body *")).filter(e=>e.getBoundingClientRect().right>d.documentElement.clientWidth+1).map(e=>({tag:e.tagName,id:e.id,cls:e.className,rect:rect(e)})):[],lists:Array.from(d.querySelectorAll('.sky-list')).map(a=>({id:a.className,rect:rect(a),display:getComputedStyle(a).display,font:getComputedStyle(a).fontSize,align:getComputedStyle(a).alignItems,rows:Array.from(a.querySelectorAll('.sky-list-item')).map(li=>{
    const marker=li.querySelector('.sky-list-marker'),text=li.querySelector('.sky-list-text'),range=d.createRange();range.selectNodeContents(text);
    return {rect:rect(li),marker:rect(marker),text:rect(text),content:text.textContent,tag:text.tagName,href:text.getAttribute('href'),font:getComputedStyle(text).fontSize,wrap:getComputedStyle(text).overflowWrap,scroll:li.scrollWidth,client:li.clientWidth,scrollLeft:li.scrollLeft,ranges:Array.from(range.getClientRects(),r=>({x:r.x,right:r.right,y:r.y,bottom:r.bottom}))};
   })}))};
  },editor);
  evidence.push({label,...result});console.log('LIST-LAYOUT '+label+' '+JSON.stringify(result));
  assert.equal(result.lists.length,editor||label.startsWith('published')||label.startsWith('no-js')?1:11,'正式列表数量');
  if(!editor)assert.ok(result.scroll<=result.width,'整页无横溢 '+label);
  for(const list of result.lists){
   assert.equal(list.display,'flex');
   if(list.id.includes('empty'))assert.equal(list.rows.length,0,'空列表合法');
   if(list.id.includes('many'))assert.equal(list.rows.length,120,'多条完整保留');
   for(const row of list.rows){
    assert.ok(row.rect.x>=list.rect.x-1&&row.rect.right<=list.rect.right+1,'条目完整位于列表 '+label);
    assert.equal(row.scrollLeft,0,'初始无横向隐式滚动');assert.ok(row.scroll<=row.client+1,'条目不横溢');
    assert.ok(Math.abs(row.text.x-row.marker.right-10)<1,'图标与文本保持10px相邻');
    assert.equal(row.wrap,'anywhere');assert.equal(row.font,list.font,'不通过缩字容纳长文本');
    for(const r of row.ranges)assert.ok(r.x>=list.rect.x-1&&r.right<=list.rect.right+1,'全部Range完整换行');
    if(list.align==='center')assert.ok(Math.abs((row.rect.x+row.rect.right-list.rect.x-list.rect.right)/2)<1,'整条居中');
    if(list.align==='flex-start')assert.ok(Math.abs(row.rect.x-list.rect.x)<1,'整条左对齐');
    if(list.align==='flex-end')assert.ok(Math.abs(row.rect.right-list.rect.right)<1,'整条右对齐');
    if(row.content.startsWith('LongUnbrokenToken')){assert.equal(row.content,'LongUnbrokenToken'.repeat(25));assert.ok(row.ranges.length>1,'425字符完整换行');}
   }
  }
  if(!editor){
   for(const selector of await page.$$eval('.sky-list:not(.sky-c-many) a',all=>all.map(e=>'.'+e.closest('.sky-list').className.split(' ').join('.')+' .sky-list-item:nth-child('+(Array.from(e.closest('.sky-list').children).indexOf(e.parentElement)+1)+') a'))){
    await page.$eval(selector,e=>e.scrollIntoView({block:'center'}));
    assert.equal(await page.$eval(selector,e=>{const r=e.getBoundingClientRect();return document.elementFromPoint(r.x+Math.min(r.width/2,20),r.y+Math.min(r.height/2,6))===e}),true,'链接初始真实命中');
   }
  }
  await page.evaluate(()=>scrollTo(0,0));await page.screenshot({path:out+'/'+label+'.png'});
 }
 const settled=async()=>{await page.waitForFunction(()=>!!document.querySelector('#wb-canvas')?.contentDocument?.querySelector('.sky-c-editable')&&!document.querySelector('#wb-canvas')?.dataset.geometryValidating&&!window.__wb._geometryPendingPatch);await page.evaluate(()=>new Promise(requestAnimationFrame));};
 const state=()=>page.evaluate(()=>structuredClone(window.__wb.findNode('editable')));
 async function select(tab='content'){await page.evaluate(tab=>{window.__wb.select('editable');window.__wb.tab=tab;window.__wb.syncInspector();},tab);await settled();await page.waitForSelector('#wb-inspector input');}
 async function history(before,after,name){assert.notDeepEqual(after,before,name+' 有变化');assert.equal(await page.evaluate(()=>window.__wb.saveDraft()),true);await settled();await page.click('#wb-undo');await settled();assert.deepEqual(await state(),before,name+' undo');await page.click('#wb-redo');await settled();assert.deepEqual(await state(),after,name+' redo');console.log('HISTORY-OK '+name);}
 async function typeInput(selector,value){const input=await page.$(selector);assert.ok(input,selector);await input.click();await input.focus();await page.keyboard.down('Control');await page.keyboard.press('A');await page.keyboard.up('Control');await page.keyboard.sendCharacter(value);await page.keyboard.press('Tab');await settled();}
 async function field(label,value,tab='content'){await select(tab);const h=await page.evaluateHandle(label=>{const row=Array.from(document.querySelectorAll('#wb-inspector .wb-field')).find(e=>Array.from(e.querySelectorAll('label')).some(l=>l.textContent===label));if(!row)throw Error('缺字段 '+label);return row.querySelector('textarea,input:not([type=hidden]),select');},label);const input=h.asElement();assert.ok(input,label);if(await input.evaluate(e=>e.tagName)==='SELECT'){await input.select(value);}else{await input.click();await input.focus();await page.keyboard.down('Control');await page.keyboard.press('A');await page.keyboard.up('Control');await page.keyboard.sendCharacter(value);await page.keyboard.press('Tab');}await settled();}
 try{
  if(process.env.GOWP_LIST_EDITOR_ONLY!=='1')for(const mode of ['preview','default','compact'])for(const width of [1440,768,375]){
   await page.setViewport({width,height:1000,hasTouch:width===375});assert.equal((await page.goto(base+'/fixture/layout?mode='+mode,{waitUntil:'networkidle0'})).status(),200);await audit(mode+'-'+width);if(mode==='default'&&width===375)for(const style of ['number','dot']){await page.$eval('.sky-c-'+style+'-left',e=>e.scrollIntoView({block:'start'}));await page.screenshot({path:out+'/'+style+'-375.png'});}
   await page.goto(base+'/fixture/layout?mode='+mode,{waitUntil:'networkidle0'});await page.keyboard.press('Tab');assert.equal(await page.evaluate(()=>document.activeElement.textContent),'Same short label');assert.equal(await page.$eval('a:focus',e=>e.matches(':focus-visible')),true);await page.keyboard.press('Enter');assert.equal(await page.evaluate(()=>location.hash),'#destination');
   await page.goto(base+'/fixture/layout?mode='+mode,{waitUntil:'networkidle0'});if(width===375)await page.tap('.sky-c-icon-left a');else await page.click('.sky-c-icon-left a');assert.equal(await page.evaluate(()=>location.hash),'#destination');
  }
  console.log('LIST-LAYOUT-MATRIX-OK');
  if(process.env.GOWP_LIST_LAYOUT_ONLY==='1'){assert.deepEqual(errors,[]);assert.deepEqual(network,[]);console.log('LIST-POLISH-OK');return;}
  await page.setViewport({width:1440,height:1000,hasTouch:false});await page.goto(base+'/editor',{waitUntil:'networkidle0'});await page.waitForFunction(()=>window.__wb?.doc.root.length===1);await select();console.log('EDITOR-READY');
  for(const [placeholder,value,key] of [['列表项文本','保存后的列表项','text'],['链接（可选）','#published-destination','link']]){
   await select();const before=await state();await typeInput('#wb-inspector input[placeholder="'+placeholder+'"]',value);const after=await state();assert.equal(after.props.items[0][key],value);await history(before,after,key);
  }
  await select();const iconBefore=await state();await page.click('#wb-inspector .wb-icon-pop');await page.waitForSelector('.wb-icon-pop-menu .wb-icon-cell:nth-child(3)',{visible:true});await page.click('.wb-icon-pop-menu .wb-icon-cell:nth-child(3)');await settled();const iconAfter=await state();assert.notEqual(iconAfter.props.items[0].icon,iconBefore.props.items[0].icon);await history(iconBefore,iconAfter,'图标');
  for(const style of ['number','dot','icon']){const before=await state();await field('列表样式',style);const after=await state();assert.equal(after.props.style,style);await history(before,after,'样式 '+style);}
  await select();const addBefore=await state();await page.click('#wb-inspector .wb-repeater-add');await settled();const addAfter=await state();assert.equal(addAfter.props.items.length,3);await history(addBefore,addAfter,'新增列表项');
  await select();const delBefore=await state();const deletes=await page.$$('#wb-inspector .wb-repeater-row > .wb-icon-btn');await deletes[deletes.length-1].click();await settled();const delAfter=await state();assert.equal(delAfter.props.items.length,2);await history(delBefore,delAfter,'删除列表项');
  const alignBefore=await state();await field('对齐','right','style');const alignAfter=await state();assert.equal(alignAfter.props.align,'right');await history(alignBefore,alignAfter,'整条对齐');
  const saved=await page.evaluate(()=>JSON.stringify(window.__wb.doc));const response=page.waitForResponse(r=>r.url().endsWith('/api/page/draft/save'));await page.click('#wb-save-draft');assert.equal((await response).status(),200);await page.reload({waitUntil:'networkidle0'});await page.waitForFunction(()=>window.__wb?.doc.root.length===1);await select();assert.equal(await page.evaluate(()=>JSON.stringify(window.__wb.doc)),saved);console.log('SAVE-REOPEN-OK');
  for(const width of [1440,768,375]){await page.setViewport({width,height:1000,hasTouch:width===375});await settled();await audit('editor-'+width,true);}
  assert.equal(await page.evaluate(async()=>{const r=await fetch('/publish',{method:'POST'});await r.arrayBuffer();return r.status}),204);
  const beforeCount=await page.evaluate(async()=>await(await fetch('/fixture/compile-count')).json());assert.equal((await page.goto(base+'/published',{waitUntil:'networkidle0'})).status(),200);const afterCount=await page.evaluate(async()=>await(await fetch('/fixture/compile-count')).json());assert.deepEqual(afterCount,beforeCount,'静态GET编译增量0');console.log('STATIC-GET-COMPILE-DELTA 0');
  assert.equal(await page.$$eval('[contenteditable],[data-wb-field],[data-wb-geometry],[data-wb-bridge],#wb-inspector',all=>all.length),0,'发布不含编辑标记');
  for(const width of [1440,768,375]){await page.setViewport({width,height:1000,hasTouch:width===375});await audit('published-'+width);assert.equal(await page.$eval('.sky-list a',e=>e.textContent),'保存后的列表项');await page.focus('.sky-list a');assert.equal(await page.$eval('.sky-list a',e=>e.matches(':focus-visible')),true);await page.keyboard.press('Enter');assert.equal(await page.evaluate(()=>location.hash),'#published-destination');if(width===375)await page.tap('.sky-list a');else await page.click('.sky-list a');assert.equal(await page.evaluate(()=>location.hash),'#published-destination');}
  await page.setJavaScriptEnabled(false);await page.reload({waitUntil:'networkidle0'});await audit('no-js-375');assert.equal(await page.$eval('.sky-list a',e=>e.textContent),'保存后的列表项');assert.deepEqual(errors,[]);assert.deepEqual(network,[]);console.log('NETWORK-ERRORS []');console.log('LIST-POLISH-OK');
 }catch(e){await page.screenshot({path:out+'/failure.png',fullPage:true});console.log('FAIL-DOM '+JSON.stringify(await page.evaluate(()=>({html:document.querySelector('#wb-inspector')?.innerHTML,geometry:document.querySelector('#wb-canvas')?.dataset,pending:window.__wb?._geometryPendingPatch,notice:window.__wb?.notice}))));console.log('ERRORS '+JSON.stringify({errors,network}));throw e;
 }finally{fs.writeFileSync(out+'/evidence.json',JSON.stringify({evidence,errors,network},null,2));await browser.close();}
})().catch(e=>{console.error(e);process.exit(1)});
