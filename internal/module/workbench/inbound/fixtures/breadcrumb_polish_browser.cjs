const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const os = require('node:os');
const puppeteer = require(process.env.GOWP_PUPPETEER_MODULE || '/home/sky/.dsh/profiles/desktop/node_modules/puppeteer-core');
(async () => {
 const out = process.env.GOWP_BREADCRUMB_SCREENSHOTS || fs.mkdtempSync(path.join(os.tmpdir(), 'gowp-breadcrumb-polish-'));
 fs.mkdirSync(out, {recursive:true});
 const browser = await puppeteer.launch({executablePath:process.env.GOWP_CHROME || '/usr/bin/google-chrome',headless:true,args:['--no-sandbox','--disable-background-networking']});
 const page = await browser.newPage(), base = process.argv[2], errors = [], network = [], records = [];
 page.setDefaultTimeout(15000);
 page.on('pageerror', e=>errors.push(e.message));
 page.on('console', m=>{if(m.type()==='error')errors.push(m.text())});
 page.on('requestfailed', r=>network.push({url:r.url(),error:r.failure()?.errorText}));
 page.on('response', async r=>{if(r.status()>=400){const entry={url:r.url(),status:r.status(),body:await r.text()};network.push(entry);console.log('HTTP-ERROR '+JSON.stringify(entry))}});
 const state=()=>page.evaluate(async()=>{const r=await fetch('/fixture/state');if(r.status!==200)throw Error('state '+r.status);return r.json()});
 const url=(name,mode)=>base+'/fixture/layout?case='+name+'&mode='+mode;
 async function load(target, isStatic=false){const r=await page.goto(target,{waitUntil:'load'});assert.equal(r.status(),200);if(isStatic)assert.equal(r.headers()['x-compile-delta'],'0');}
 async function audit(context,label,hidden=false){
  const data=await context.evaluate(()=>{
   const rect=e=>{const r=e.getBoundingClientRect();return {x:r.x,y:r.y,right:r.right,bottom:r.bottom,width:r.width,height:r.height}};
   const nav=document.querySelector('.sky-breadcrumb');
   return {width:document.documentElement.clientWidth,scroll:document.documentElement.scrollWidth,scrollX,nav:rect(nav),display:getComputedStyle(nav).display,ariaLabel:nav.getAttribute('aria-label'),items:[...nav.querySelectorAll('.sky-breadcrumb-item')].map(li=>{
    const e=li.firstElementChild,r=document.createRange();r.selectNodeContents(e);const s=getComputedStyle(e),box=e.getBoundingClientRect();
    return {text:e.textContent,tag:e.tagName,href:e.getAttribute('href'),current:e.getAttribute('aria-current'),tabIndex:e.tabIndex,rect:rect(e),li:rect(li),ranges:[...r.getClientRects()].map(x=>({x:x.x,right:x.right,y:x.y,bottom:x.bottom,width:x.width,height:x.height})),style:{fontSize:s.fontSize,fontFamily:s.fontFamily,whiteSpace:s.whiteSpace,overflow:s.overflow,overflowWrap:s.overflowWrap,wordBreak:s.wordBreak,minWidth:s.minWidth,maxWidth:s.maxWidth},hit:e.contains(document.elementFromPoint(box.x+box.width/2,box.y+box.height/2)),open:e.open??null};
   }),separators:[...nav.querySelectorAll('.sky-breadcrumb-separator')].map(e=>({text:e.textContent,hidden:e.getAttribute('aria-hidden')})),jsonld:[...nav.parentNode.querySelectorAll('script[type="application/ld+json"]')].map(e=>JSON.parse(e.textContent))};
  });
  assert.ok(data.scroll<=data.width,label+' 页面横滚 '+JSON.stringify(data));assert.equal(data.scrollX,0);
  if(hidden){assert.equal(data.display,'none');assert.equal(data.nav.width,0);assert.equal(data.nav.height,0);assert.ok(data.items.every(e=>e.rect.width===0&&!e.hit));}
  else {
   assert.notEqual(data.display,'none');assert.ok(data.ariaLabel);assert.ok(data.nav.x>=-1&&data.nav.right<=data.width+1);
   for(const item of data.items){assert.ok(item.rect.x>=data.nav.x-1&&item.rect.right<=data.nav.right+1,label+'元素超内容边界');assert.ok(item.ranges.every(r=>r.x>=data.nav.x-1&&r.right<=data.nav.right+1),label+'文字Range超内容边界');assert.ok(item.hit,label+'初始中心命中');assert.equal(item.style.fontSize,'16px');assert.equal(item.style.overflow,'visible');}
   assert.equal(data.separators.length,Math.max(0,data.items.length-1));assert.ok(data.separators.every(e=>e.hidden==='true'));
  }
  records.push({label,hidden,...data});console.log('BREADCRUMB-DOM '+JSON.stringify({label,hidden,...data}));return data;
 }
 async function navigate(action,expected){const [r]=await Promise.all([page.waitForNavigation({waitUntil:'load'}),action()]);assert.equal(r.status(),200);assert.equal(page.url(),base+expected);}
 async function interactions(name,mode,width){
  const target=url(name,mode);await load(target,mode==='publish');
  const expected=name==='normal'?'/target/products?from=crumb&lang=zh#section':'/target/word?from=crumb#section';
  const index=1;
  await navigate(()=>page.click('.sky-breadcrumb-item:nth-of-type(3) a'),expected);
  await load(target,mode==='publish');
  for(let i=0;i<=index;i++)await page.keyboard.press('Tab');
  const before=await page.evaluate(()=>{const e=document.activeElement;return {href:e.getAttribute('href'),open:e.open??null,outline:getComputedStyle(e).outlineStyle,focus:e.matches(':focus-visible')}});
  assert.equal(before.href,expected);assert.equal(before.focus,true);assert.notEqual(before.outline,'none');
  await navigate(()=>page.keyboard.press('Enter'),expected);
  const after=await page.evaluate(()=>document.activeElement.open??null);console.log('KEYBOARD '+JSON.stringify({name,mode,width,before,openAfter:after}));
  if(width===375){await load(target,mode==='publish');await navigate(()=>page.tap('.sky-breadcrumb-item:nth-of-type(3) a'),expected);}
  if(name==='normal'){
   await load(target,mode==='publish');for(let i=0;i<3;i++)await page.keyboard.press('Tab');
   assert.equal(await page.evaluate(()=>document.activeElement.getAttribute('aria-current')),'page');await navigate(()=>page.keyboard.press('Enter'),'/target/current?from=current#section');
  }else{
   await load(target,mode==='publish');for(let i=0;i<3;i++)await page.keyboard.press('Tab');assert.equal(await page.evaluate(()=>document.activeElement.tagName),'BODY','无URL当前项不进入Tab序');
  }
 }
 const node=()=>page.evaluate(()=>structuredClone(window.__wb.findNode('breadcrumb')));
 const settled=async()=>{try{await page.waitForFunction(()=>document.querySelector('#wb-canvas')?.contentDocument?.querySelector('.sky-breadcrumb')&&!document.querySelector('#wb-canvas')?.dataset.geometryValidating&&!window.__wb?._geometryPendingPatch);await page.evaluate(()=>new Promise(r=>requestAnimationFrame(()=>requestAnimationFrame(r))))}catch(e){console.log('SETTLED-STATE '+JSON.stringify(await page.evaluate(()=>({canvasURL:document.querySelector('#wb-canvas')?.contentDocument?.URL,hasNav:!!document.querySelector('#wb-canvas')?.contentDocument?.querySelector('.sky-breadcrumb'),dataset:{...document.querySelector('#wb-canvas')?.dataset},pending:window.__wb?._geometryPendingPatch,ready:document.readyState}))));throw e}};
 async function field(label,tab='content'){
  await page.evaluate(()=>window.__wb.select('breadcrumb'));await settled();await page.click('#wb-inspector [data-tab="'+tab+'"]');await settled();
  const handle=await page.evaluateHandle(label=>{const row=[...document.querySelectorAll('#wb-inspector .wb-field')].find(e=>[...e.querySelectorAll('label')].some(l=>l.textContent.trim()===label));if(!row)throw Error('缺少字段 '+label);return row.querySelector('input:not([type=hidden]),select')},label);assert.ok(handle.asElement());return handle.asElement();
 }
 async function editHistory(label,tab,action,check){
  const input=await field(label,tab),before=await node(),historyBefore=await page.evaluate(()=>window.__wb.undoStack.length);
  await action(input);await settled();const after=await node(),historyAfter=await page.evaluate(()=>window.__wb.undoStack.length);check(after);assert.notDeepEqual(after,before);assert.equal(historyAfter,historyBefore+1,label+'一次动作一次历史');
  await page.click('#wb-undo');await settled();assert.deepEqual(await node(),before,label+'撤销');assert.equal(await page.evaluate(()=>window.__wb.undoStack.length),historyBefore);
  await page.click('#wb-redo');await settled();assert.deepEqual(await node(),after,label+'重做');assert.equal(await page.evaluate(()=>window.__wb.undoStack.length),historyAfter);console.log('HISTORY-OK '+JSON.stringify({label,historyBefore,historyAfter}));
 }
 try{
  for(const mode of ['preview','publish'])for(const width of [1440,768,375]){
   await page.setViewport({width,height:900,isMobile:width===375,hasTouch:width===375});
   for(const name of ['normal','word','chinese','max20','hidehome','locked','hide-desktop','hide-tablet','hide-mobile']){
    await load(url(name,mode),mode==='publish');const hidden=name==='hide-desktop'||(name==='hide-tablet'&&width<=768)||(name==='hide-mobile'&&width===375);
    const d=await audit(page,name+'-'+mode+'-'+width,hidden);
    if(name==='word'){assert.equal(d.items[1].text,'W'.repeat(60));assert.equal(d.items[2].text,'W'.repeat(60));assert.equal(d.items[2].tag,'SPAN');assert.equal(d.items[2].tabIndex,-1);if(width<1440)assert.ok(d.items[1].ranges.length>1&&d.items[2].ranges.length>1);await page.mouse.wheel({deltaY:300});assert.equal(await page.evaluate(()=>scrollX),0,'滚轮保持无横滚');await page.screenshot({path:path.join(out,name+'-'+mode+'-'+width+'.png'),fullPage:true});}
    if(name==='normal'){assert.equal(d.items[2].current,'page');assert.equal(d.items[2].tag,'A');assert.equal(d.items[2].href,'/target/current?from=current#section');const ld=d.jsonld.find(x=>x['@type']==='BreadcrumbList');assert.ok(ld);assert.deepEqual(ld.itemListElement.map(x=>x.name),d.items.map(x=>x.text));}
    if(name==='chinese')assert.equal(d.items[1].text,'中文层级'.repeat(15));
    if(name==='hidehome')assert.deepEqual(d.items.map(x=>x.text),['产品中心','当前页面']);
    if(name==='max20'){
     assert.equal(d.items.length,20);assert.equal(d.separators.length,19);
     for(let i=1;i<=20;i++){await page.keyboard.press('Tab');assert.equal(await page.evaluate(()=>document.activeElement.getAttribute('href')),'/target/level'+i);}
     assert.equal(await page.evaluate(()=>document.activeElement.getAttribute('aria-current')),'page');await navigate(()=>page.keyboard.press('Enter'),'/target/level20');
    }
    if(hidden){await page.keyboard.press('Tab');assert.equal(await page.evaluate(()=>document.activeElement.tagName),'BODY');}
   }
   for(const name of ['normal','word'])await interactions(name,mode,width);
  }
  await page.setViewport({width:1440,height:1000,isMobile:false,hasTouch:false});await load(base+'/editor');await settled();
  let saved;
  for(const [device,width,separator] of [['desktop',1440,'-'],['tablet',768,':'],['mobile',375,'-']]){
   await page.click('#wb-device-'+device);await settled();
   await editHistory('分隔符','style',async input=>{await input.click({clickCount:3});await page.keyboard.down('Control');await page.keyboard.press('a');await page.keyboard.up('Control');await input.type(separator);await page.keyboard.press('Tab')},n=>assert.equal(n.props.separator,separator));
   const frame=await(await page.$('#wb-canvas')).contentFrame();await frame.waitForFunction(separator=>[...document.querySelectorAll('.sky-breadcrumb-separator')].every(e=>e.textContent===separator),{},separator);
   const d=await audit(frame,'editor-'+width);if(device!=='desktop')assert.equal(d.width,width);assert.equal(d.items[1].text,'W'.repeat(60));
   saved=await page.evaluate(()=>JSON.stringify(window.__wb.doc));const response=page.waitForResponse(r=>new URL(r.url()).pathname==='/api/page/draft/save');await page.click('#wb-save-draft');assert.equal((await response).status(),200);await settled();
   await page.reload({waitUntil:'load'});await settled();assert.equal(await page.evaluate(()=>JSON.stringify(window.__wb.doc)),saved,'保存重开文档一致 '+device);await page.click('#wb-device-'+device);await settled();const reopenedFrame=await(await page.$('#wb-canvas')).contentFrame();const reopened=await audit(reopenedFrame,'reopened-editor-'+width);if(device!=='desktop')assert.equal(reopened.width,width);assert.ok(reopened.separators.every(x=>x.text===separator));console.log('SAVE-REOPEN-OK '+device);await page.screenshot({path:path.join(out,'editor-'+width+'.png'),fullPage:true});
  }
  assert.equal(await page.evaluate(async()=>{const r=await fetch('/fixture/publish',{method:'POST'});await r.arrayBuffer();return r.status}),204);
  const before=await state();assert.equal(before.version,4);assert.equal(JSON.stringify(before.saved),saved);
  for(const width of [1440,768,375]){
   await page.setViewport({width,height:900,isMobile:width===375,hasTouch:width===375});await load(base+'/published',true);const d=await audit(page,'saved-published-'+width);assert.ok(d.separators.every(x=>x.text==='-'));assert.equal(d.items[1].text,'W'.repeat(60));await page.screenshot({path:path.join(out,'saved-published-'+width+'.png'),fullPage:true});await navigate(()=>page.click('.sky-breadcrumb-item:nth-of-type(3) a'),'/target/word?from=crumb#section');
  }
  const after=await state();assert.equal(after.compilations,before.compilations,'ActiveArtifact静态GET编译增量0');console.log('STATIC-GET-OK '+JSON.stringify({before:before.compilations,after:after.compilations,delta:after.compilations-before.compilations}));
  assert.deepEqual(errors,[]);assert.deepEqual(network,[]);fs.writeFileSync(path.join(out,'evidence.json'),JSON.stringify({records,errors,network,browser:await browser.version()},null,2));console.log('SCREENSHOTS '+out);console.log('BREADCRUMB-POLISH-OK');
 }catch(e){await page.screenshot({path:path.join(out,'failure.png'),fullPage:true});console.log('FAIL-STATE '+JSON.stringify(await page.evaluate(()=>({url:location.href,notice:window.__wb?.notice,inspector:document.querySelector('#wb-inspector')?.innerHTML}))));console.log('ERRORS '+JSON.stringify({errors,network}));throw e}
 finally{await browser.close();console.log('CLEANUP browser.close')}
})().catch(e=>{console.error(e);process.exitCode=1});
