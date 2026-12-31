const assert = require('node:assert/strict');
const fs = require('node:fs');
const { launch } = require('./puppeteer.cjs');
(async () => {
 const browser = await launch({headless:true,args:['--no-sandbox','--disable-background-networking']});
 const page=await browser.newPage(),base=process.argv[2],out=process.env.GOWP_BUTTON_SCREENSHOTS || '/tmp/gowp-button-polish';
 fs.mkdirSync(out,{recursive:true});page.setDefaultTimeout(15000);
 const errors=[],network=[],evidence=[],failures=[];
 page.on('dialog',dialog=>dialog.accept());
 page.on('pageerror',e=>errors.push(e.message));page.on('console',m=>{if(m.type()==='error')errors.push(m.text())});
 page.on('response',r=>{if(r.status()>=400)network.push({url:r.url(),status:r.status()})});
 page.on('requestfailed',r=>network.push({url:r.url(),error:r.failure()?.errorText}));
 async function firstButton(id) {
   await page.keyboard.press('Tab');
   if(await page.evaluate(()=>document.activeElement.classList.contains('sky-skip-link'))) await page.keyboard.press('Tab');
   assert.equal(await page.evaluate(id=>document.activeElement.classList.contains('sky-c-'+id),id),true);
 }
 async function audit(label,editor=false){
 const host=editor?await canvas():page;
 const device=editor?await page.evaluate(()=>window.__wb.device):null;
 const result=await host.evaluate(device=>{
 const d=document,w=d.defaultView;
 const rect=e=>{const r=e.getBoundingClientRect();return {x:r.x,y:r.y,w:r.width,h:r.height,right:r.right,bottom:r.bottom}};
 return {device,innerWidth:w.innerWidth,width:d.documentElement.clientWidth,scroll:d.documentElement.scrollWidth,scrollX:w.scrollX,scrollY:w.scrollY,buttons:Array.from(d.querySelectorAll('.bt-text')).map(text=>{
 const a=text.parentElement,c=w.getComputedStyle(a),s=w.getComputedStyle(text),range=d.createRange();range.selectNodeContents(text);const r=a.getBoundingClientRect(),hit=d.elementFromPoint(Math.max(0,Math.min(w.innerWidth-1,r.x+r.width/2)),Math.max(0,Math.min(w.innerHeight-1,r.y+Math.min(r.height/2,8))));
 return {id:Array.from(a.classList).find(x=>x.startsWith('sky-c-')).slice(6),rect:rect(a),parent:rect(a.parentElement),text:rect(text),content:text.textContent,display:c.display,overflow:c.overflow,wrap:s.overflowWrap,font:c.fontSize,textFont:s.fontSize,client:a.clientWidth,scroll:a.scrollWidth,hit:!!(r.width&&r.height&&(hit===a||a.contains(hit))),ranges:Array.from(range.getClientRects(),r=>({x:r.x,right:r.right,y:r.y,bottom:r.bottom})),icon:a.querySelector('.bt-icon')?rect(a.querySelector('.bt-icon')):null};
 })};},device);
 evidence.push({label,...result});console.log('BUTTON-LAYOUT '+label+' '+JSON.stringify(result));
 const check=(ok,msg)=>{if(!ok)failures.push(label+' '+msg)};
 check(result.scroll<=result.width+1,'页面横溢');
 for(const b of result.buttons){
 if(b.id.startsWith('hidden-')||b.id==='editor-hidden'){check(b.display==='none'&&b.rect.w===0&&b.rect.h===0&&!b.hit,'隐藏节点复活 '+b.id);continue;}
 check(b.rect.w>0&&b.rect.x>=b.parent.x-1&&b.rect.right<=b.parent.right+1,'按钮超父边界 '+b.id);
 check(b.scroll<=b.client+1,'按钮横溢 '+b.id);check(b.overflow==='visible','裁切 '+b.id);check(b.font===b.textFont,'缩字 '+b.id);
 for(const r of b.ranges)check(r.x>=b.rect.x-1&&r.right<=b.rect.right+1&&r.bottom<=b.rect.bottom+1,'Range越界 '+b.id);
 if(b.content==='W'.repeat(200))check(b.ranges.length>1,'200W未换行 '+b.id);
 if(b.icon)check(b.icon.w>=23&&b.icon.h>=23,'图标被压缩 '+b.id);
 }
 if(label.startsWith('preview')||label.startsWith('publish-')){check(result.scrollX===0&&result.scrollY===0,'初始滚动非零');check(result.buttons.find(b=>b.id==='normal')?.hit,'初始未命中');}
 await page.screenshot({path:out+'/'+label+'.png'});
 }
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
 async function switchDevice(device,width){
  await page.click('#wb-device-'+device);await settled();
  console.log('EDITOR-DEVICE '+JSON.stringify(await checkSize(device,width)));
 }
 const state=()=>page.evaluate(()=>structuredClone(window.__wb.findNode('editable')));
 async function select(tab='content'){await page.evaluate(tab=>{window.__wb.select('editable');window.__wb.tab=tab;window.__wb.syncInspector();},tab);await settled();await page.waitForSelector('#wb-inspector input');}
 async function history(before,after,name,depth){assert.equal(await page.evaluate(()=>window.__wb.undoStack.length),depth+1,name+' 恰好一条历史');assert.notDeepEqual(after,before,name+' 有变化');assert.equal(await page.evaluate(()=>window.__wb.saveDraft()),true);await settled();await page.click('#wb-undo');await settled();assert.deepEqual(await state(),before,name+' undo');await page.click('#wb-redo');await settled();assert.deepEqual(await state(),after,name+' redo');console.log('HISTORY-OK '+name);}
 async function typeInput(selector,value){const input=await page.$(selector);assert.ok(input,selector);await input.click();await input.focus();await page.keyboard.down('Control');await page.keyboard.press('A');await page.keyboard.up('Control');await page.keyboard.sendCharacter(value);await page.keyboard.press('Tab');await settled();}
 async function field(label,value,tab='content'){await select(tab);const h=await page.evaluateHandle(label=>{const key=label==='文本内容'?'text':'value';const row=document.querySelector('#wb-inspector [data-prop-key="'+key+'"]') || Array.from(document.querySelectorAll('#wb-inspector .wb-field')).find(e=>Array.from(e.querySelectorAll('label')).some(l=>l.textContent===label));if(!row)throw Error('缺字段 '+label+' '+document.querySelector('#wb-inspector').innerText);for(let box=row;box;box=box.parentElement){if(box.tagName==='DETAILS'&&!box.open)box.querySelector('summary').click();}return row.querySelector('textarea,input:not([type=hidden]),select');},label);const input=h.asElement();assert.ok(input,label);if(await input.evaluate(e=>e.tagName)==='SELECT'){await input.select(value);}else{await input.click();await input.focus();await page.keyboard.down('Control');await page.keyboard.press('A');await page.keyboard.up('Control');await page.keyboard.sendCharacter(value);await page.keyboard.press('Tab');}await settled();}
 try{
 for(const mode of ['preview','publish'])for(const width of [1440,768,375]){
 await page.setViewport({width,height:1000,hasTouch:width===375});const response=await page.goto(base+'/fixture/layout?mode='+mode,{waitUntil:'networkidle0'});assert.equal(response.status(),200,await response.text());await audit(mode+'-'+width);
 const tabs=[];for(let i=0,n=await page.evaluate(()=>document.querySelectorAll('.bt-text').length+2);i<n;i++){await page.keyboard.press('Tab');tabs.push(await page.evaluate(()=>document.activeElement.className))}if(tabs.some(x=>/sky-c-hidden-/.test(x)))failures.push(mode+' '+width+' 隐藏节点进入Tab');
 await page.goto(base+'/fixture/layout?mode='+mode,{waitUntil:'networkidle0'});await firstButton('normal');assert.equal(await page.$eval('.sky-c-normal',e=>e.matches(':focus-visible')),true);await Promise.all([page.waitForNavigation({waitUntil:'load'}),page.keyboard.press('Enter')]);assert.equal(new URL(page.url()).pathname,'/landing');
 await page.goto(base+'/fixture/layout?mode='+mode,{waitUntil:'networkidle0'});await Promise.all([page.waitForNavigation({waitUntil:'load'}),width===375?page.tap('.sky-c-normal'):page.click('.sky-c-normal')]);assert.equal(new URL(page.url()).pathname,'/landing');
 }
 await page.goto(base+'/fixture/layout?mode=publish',{waitUntil:'networkidle0'});
 assert.deepEqual(await page.$eval('.sky-c-external',e=>({target:e.target,rel:e.rel})),{target:'_blank',rel:'noopener noreferrer sponsored'});
 const popupPromise=new Promise(resolve=>page.once('popup',resolve));await page.click('.sky-c-external');const popup=await popupPromise;
 try {await popup.waitForFunction(()=>document.readyState==='complete');assert.equal(await popup.evaluate(()=>opener===null),true);assert.equal(new URL(popup.url()).search,'?source=external');assert.equal(new URL(popup.url()).hash,'#target');}finally{await popup.close();}
 console.log('EXTERNAL-POPUP-OK');
 assert.deepEqual(failures,[],'布局回归');console.log('BUTTON-LAYOUT-MATRIX-OK');
 if(process.env.GOWP_BUTTON_LAYOUT_ONLY==='1'){assert.deepEqual(errors,[]);assert.deepEqual(network,[]);console.log('BUTTON-POLISH-OK');return;}
  const count=()=>page.evaluate(async()=>await(await fetch('/fixture/compile-count')).json());
  for(const [device,width,frameWidth] of [['desktop',1440,null],['tablet',768,768],['mobile',375,375]]){
   const text=width===1440?'W'.repeat(200):'W'.repeat(197)+String(width),href=width===768?'/landing':'/landing/saved';
   await page.setViewport({width:1440,height:1000,isMobile:false,hasTouch:false});await page.goto(base+'/editor',{waitUntil:'networkidle0'});await settled();await switchDevice(device,frameWidth);await select();
   if (device === 'desktop') {
    const controls = await page.evaluate(() => {
     const save = document.querySelector('#wb-save-draft.btn');
     const undo = document.querySelector('#wb-undo.btn.btn-icon');
     const panel = document.querySelector('#wb-inspector');
     const svg = document.createElementNS('http://www.w3.org/2000/svg', 'svg');
     svg.setAttribute('width', '43');
     svg.setAttribute('height', '29');
     document.body.append(svg);
     try {
      return {
       density: document.body.dataset.density,
       saveHeight: getComputedStyle(save).minHeight,
       iconWidth: getComputedStyle(undo).width,
       panelWidth: panel.offsetWidth,
       svg: [svg.clientWidth, svg.clientHeight],
       overflow: [...panel.querySelectorAll('.wb-field')].filter(el => el.clientWidth && el.scrollWidth > el.clientWidth + 1).map(el => el.className)
      };
     } finally { svg.remove(); }
    });
    assert.deepEqual(controls, {density:'compact',saveHeight:'32px',iconWidth:'28px',panelWidth:312,svg:[43,29],overflow:[]});
   }
   const beforeDepth=await page.evaluate(()=>window.__wb.undoStack.length),before=await state();await field('文本内容',text);const after=await state();assert.equal(after.props.text,text);await history(before,after,'按钮文字 '+width,beforeDepth);
   const linkDepth=await page.evaluate(()=>window.__wb.undoStack.length),linkBefore=await state();await field('跳转地址',href);const linkAfter=await state();assert.equal(linkAfter.props.value,href);await history(linkBefore,linkAfter,'按钮链接 '+width,linkDepth);
   if (device==='desktop') {
    await select('motion');
    const duration = '[data-wb-slot="transitionDuration"]', delay = '[data-wb-slot="transitionDelay"]';
    const timeInput = async (slot, value) => {
     const sel = slot+' .wb-size-value';
     await page.$eval(sel,(e,value)=>{e.value=value;e.dispatchEvent(new Event('change',{bubbles:true}))},value);
     await settled();
    };
    assert.deepEqual(await page.$$eval(duration+' option',opts=>opts.map(o=>o.value)),['ms','s']);
    await timeInput(duration,'450');
    await page.select(duration+' select','s');await settled();
    await timeInput(delay,'80ms');
    await page.select('select[data-wb-path="transitionEasing"]','linear');await settled();
    const timing = (await state()).props;
    assert.deepEqual([timing.transitionDuration,timing.transitionEasing,timing.transitionDelay],['0.45s','linear','80ms']);
   }
   const saved=await page.evaluate(()=>JSON.stringify(window.__wb.doc));const response=page.waitForResponse(r=>r.url().endsWith('/api/page/draft/save'));await page.click('#wb-save-draft');assert.equal((await response).status(),200);await page.reload({waitUntil:'networkidle0'});await settled();assert.equal(await page.evaluate(()=>JSON.stringify(window.__wb.doc)),saved);await switchDevice(device,frameWidth);console.log('SAVE-REOPEN-OK '+width);await audit('editor-'+width,true);
   assert.equal(await page.evaluate(async()=>{const r=await fetch('/publish',{method:'POST'});await r.arrayBuffer();return r.status}),204);
   await page.goto(base+'/landing',{waitUntil:'networkidle0'});await page.setViewport({width,height:1000,isMobile:false,hasTouch:width===375});const beforeCount=await count();assert.equal((await page.goto(base+'/published',{waitUntil:'networkidle0'})).status(),200);assert.deepEqual(await count(),beforeCount);console.log('STATIC-GET-COMPILE-DELTA 0 '+width);
   assert.equal(await page.evaluate(()=>document.querySelectorAll('[contenteditable],[data-wb-field],[data-wb-bridge],#wb-inspector').length),0);
   await audit('published-'+width);assert.equal(await page.$eval('.sky-c-editable .bt-text',e=>e.textContent),text);assert.equal(await page.$eval('.sky-c-editable',e=>e.getAttribute('href')),href);
   const timingCSS=()=>page.$eval('.sky-c-editable',el=>{
    const s=getComputedStyle(el);
    return [s.transitionDuration,s.transitionTimingFunction,s.transitionDelay];
   });
   assert.deepEqual(await timingCSS(),['0.45s','linear','0.08s']);
   if(device==='desktop'){
    await page.emulateMediaFeatures([{name:'prefers-reduced-motion',value:'reduce'}]);
    const reduced=await timingCSS();
    assert.ok(parseFloat(reduced[0])<0.001);assert.equal(reduced[2],'0s');
    await page.emulateMediaFeatures([]);
   }
   await firstButton('editable');assert.equal(await page.$eval('.sky-c-editable',e=>e.matches(':focus-visible')),true);
   await Promise.all([page.waitForNavigation({waitUntil:'load'}),page.keyboard.press('Enter')]);assert.equal(new URL(page.url()).pathname,href);
   await page.goto(base+'/published',{waitUntil:'networkidle0'});await Promise.all([page.waitForNavigation({waitUntil:'load'}),width===375?page.tap('.sky-c-editable'):page.click('.sky-c-editable')]);assert.equal(new URL(page.url()).pathname,href);await page.goto(base+'/published',{waitUntil:'networkidle0'});
   await page.setJavaScriptEnabled(false);await page.reload({waitUntil:'networkidle0'});await audit('no-js-'+width);assert.equal(await page.$eval('.sky-c-editable .bt-text',e=>e.textContent),text);assert.deepEqual(await count(),beforeCount,'所有静态GET均不编译');await page.setJavaScriptEnabled(true);
  }
 assert.deepEqual(failures,[]);assert.deepEqual(errors,[]);assert.deepEqual(network,[]);console.log('NETWORK-ERRORS []');console.log('BUTTON-POLISH-OK');
 }catch(e){await page.screenshot({path:out+'/failure.png'});console.log('ERRORS '+JSON.stringify({errors,network,failures}));throw e;}
 finally{fs.writeFileSync(out+'/evidence.json',JSON.stringify({evidence,errors,network,failures},null,2));await browser.close();console.log('BROWSER-CLOSED');}
})().catch(e=>{console.error(e);process.exitCode=1});