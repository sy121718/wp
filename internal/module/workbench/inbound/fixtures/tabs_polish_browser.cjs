const assert = require('node:assert/strict');
const fs = require('node:fs');
const puppeteer = require(process.env.GOWP_PUPPETEER_MODULE || '/home/sky/.dsh/profiles/desktop/node_modules/puppeteer-core');
(async () => {
 const browser = await puppeteer.launch({executablePath:process.env.GOWP_CHROME || '/usr/bin/google-chrome',headless:true,args:['--no-sandbox','--disable-background-networking']});
 const page=await browser.newPage(),base=process.argv[2],out=process.env.GOWP_TABS_SCREENSHOTS || '/tmp/gowp-tabs-polish';
 fs.mkdirSync(out,{recursive:true});page.setDefaultTimeout(10000);
 const errors=[],network=[];
 page.on('pageerror',e=>errors.push(e.message));
 page.on('console',m=>{if(m.type()==='error')errors.push(m.text());});
 page.on('response',r=>{if(r.status()>=400)network.push({url:r.url(),status:r.status()});});
 const root=id=>'.sky-c-'+id;
 const radio=(id,index)=>root(id)+' > .sky-tabs-nav > input:nth-of-type('+(index+1)+')';
 const label=(id,index)=>radio(id,index)+' + label';
 const panel=(id,index)=>root(id)+' > .sky-tab-panel[data-index="'+index+'"]';
 const read=async(id,form=false)=>page.evaluate(({id,form})=>{
  const root=document.querySelector('.sky-c-'+id);
  if(form){const l=root.querySelector('label'),s=getComputedStyle(l);return {padding:s.padding,margin:s.margin,borderRadius:s.borderRadius,cursor:s.cursor};}
  const nav=root.querySelector(':scope > .sky-tabs-nav'),panel=root.querySelector(':scope > .sky-tab-panel'),label=nav.querySelector('label'),n=getComputedStyle(nav),p=getComputedStyle(panel),l=getComputedStyle(label);
  return {direction:n.flexDirection,justify:n.justifyContent,borderBottom:n.borderBottom,borderRight:n.borderRight,minWidth:n.minWidth,padding:p.padding,flex:p.flex,labelRadius:l.borderRadius,labelMargin:l.margin,labelPadding:l.padding,background:l.backgroundColor};
 },{id,form});
 const stable=async()=>page.evaluate(async()=>{await Promise.all(document.getAnimations().filter(a=>a.effect.getTiming().iterations!==Infinity).map(a=>a.finished.catch(()=>{})));await new Promise(requestAnimationFrame);});
 const checked=async(id,index)=>page.$eval(radio(id,index),e=>e.checked);
 async function selected(id,index){
  assert.equal(await checked(id,index),true,id+' 当前选中');
  for(let i=0;i<2;i++)assert.equal(await page.$eval(panel(id,i),e=>getComputedStyle(e).display),i===index?'block':'none',id+' 面板 '+i);
  const aria=await page.$eval(radio(id,index),e=>({panel:e.getAttribute('aria-controls'),id:e.id,name:e.name}));
  assert.equal(await page.$eval(panel(id,index),e=>e.id),aria.panel);
  assert.equal(await page.$eval(label(id,index),e=>e.htmlFor),aria.id);
  assert.equal(await page.$eval(radio(id,1-index),e=>e.name),aria.name);
 }
 async function interaction(key,width){
  const outer=key+'-outer',inner=key+'-inner';
  await page.focus(radio(inner,0));await page.keyboard.press('ArrowRight');await selected(inner,1);await selected(outer,0);
  assert.equal(await page.$eval(radio(inner,1),e=>e.matches(':focus-visible')),true);
  assert.equal(await page.$eval(label(inner,1),e=>getComputedStyle(e).outlineStyle),'solid');
  await page.keyboard.press('Tab');assert.equal(await page.$eval(panel(inner,1),e=>e===document.activeElement),true,'Tab 进入可见面板');
  await page.focus(radio(inner,1));await page.keyboard.press('ArrowLeft');await selected(inner,0);
  if(width===375)await page.tap(label(inner,1));else await page.click(label(inner,1));await selected(inner,1);
  await page.click(label(outer,1));await selected(outer,1);assert.equal(await checked(inner,1),true,'父切换保留子选中');
  await page.click(label(outer,0));await selected(outer,0);await selected(inner,1);
  await page.focus(radio(outer,0));await page.keyboard.press('ArrowDown');await selected(outer,1);await page.keyboard.press('ArrowUp');await selected(outer,0);
  await page.click(label(inner,0));await selected(inner,0);
  console.log('NATIVE-KEYBOARD-MOUSE-'+(width===375?'TOUCH-':'')+'OK '+width+' '+key);
 }
 const settled=async()=>{await page.waitForNetworkIdle({idleTime:200, timeout: 3000}).catch(()=>{});await page.waitForFunction(()=>!document.querySelector('#wb-canvas')?.dataset.geometryValidating&&!window.__wb._geometryPendingPatch);};
 const state=()=>page.evaluate(()=>structuredClone(window.__wb.findNode('vv-outer')));
 const canvas=async()=>{await page.waitForFunction(()=>document.querySelector('#wb-canvas')?.contentDocument?.querySelector('[data-sky-id="vv-outer"]'));return (await page.$('#wb-canvas')).contentFrame();};
 async function flush(){assert.equal(await page.evaluate(()=>window.__wb.saveDraft()),true);await settled();}
 async function history(before,after,name){
  assert.notDeepEqual(after,before,name+' 必须改变');await flush();assert.deepEqual(await state(),after,name+' 应用');
  await page.click('#wb-undo');await settled();assert.deepEqual(await state(),before,name+' undo');
  await page.click('#wb-redo');await settled();assert.deepEqual(await state(),after,name+' redo');console.log('HISTORY-OK '+name);
 }
 async function repeater(selector){await page.click('[data-wb-rep="core.tabs"] '+selector);await settled();}
 try {
  for(const width of [1440,768,375]) {
   await page.setViewport({width,height:1000,hasTouch:width===375});
   assert.equal((await page.goto(base+'/fixture/layout')).status(),200);
   const widths=await page.evaluate(()=>Object.fromEntries(['hh','hv','vh','vv'].map(k=>[k,Math.round(document.querySelector('.sky-c-'+k+'-inner').getBoundingClientRect().width)])));
   const expected={};
   for(const key of ['hh','hv','vh','vv'])for(const part of ['inner','form']){const id=key+'-'+part;await page.setViewport({width:widths[key],height:1000,hasTouch:width===375});assert.equal((await page.goto(base+'/fixture/layout?only='+id)).status(),200);expected[id]=await read(id,part==='form');}
   await page.setViewport({width,height:1000,hasTouch:width===375});assert.equal((await page.goto(base+'/fixture/layout')).status(),200);
   const ids=await page.$$eval('[id]',all=>all.map(e=>e.id));assert.equal(new Set(ids).size,ids.length,'嵌套实例 ID 唯一');
   for(const key of ['hh','hv','vh','vv']) {
    assert.notEqual(await page.$eval(radio(key+'-outer',0),e=>e.name),await page.$eval(radio(key+'-inner',0),e=>e.name),'父子radio组隔离');
    for(const part of ['inner','form']){const id=key+'-'+part,got=await read(id,part==='form');assert.deepEqual(got,expected[id],'当前实例样式独立 '+width+' '+id);}
    await interaction(key,width);
   }
   await stable();
   if(width===375){const readable=await page.evaluate(()=>{const r=document.querySelector('.sky-c-vv-inner'),n=r.querySelector(':scope > .sky-tabs-nav'),p=r.querySelector(':scope > .sky-tab-panel'),f=r.querySelector('input[type="text"]'),l=r.querySelector('form label');return {root:r.getBoundingClientRect().width,nav:getComputedStyle(n).flexDirection,panel:p.getBoundingClientRect().width,input:f.getBoundingClientRect().width,labelHeight:l.getBoundingClientRect().height,lines:(()=>{const range=document.createRange();range.selectNodeContents(l);return new Set([...range.getClientRects()].map(b=>Math.round(b.y))).size;})()};});console.log('NARROW-READABILITY '+JSON.stringify(readable));assert.equal(readable.nav,'row','窄组件自动横排');assert.ok(readable.input>=160,'姓名输入框至少保留十个16px字符的空间');assert.equal(readable.lines,1,'姓名标签保持单行');}
   await page.screenshot({path:out+'/matrix-'+width+'.png',fullPage:true});
   if(width===375&&process.env.GOWP_TABS_NARROW_PROBE==='1'){
    const metrics=()=>page.evaluate(()=>{const result={};for(const id of ['vv-outer','vv-inner','vv-form']){const r=document.querySelector('.sky-c-'+id);if(!r)continue;for(const [key,e] of [['root',r],['nav',r.querySelector(':scope > .sky-tabs-nav')],['panel',r.querySelector(':scope > .sky-tab-panel')],['label',r.querySelector('label')],['input',r.querySelector('input[type="text"]')]])if(e){const b=e.getBoundingClientRect(),s=getComputedStyle(e);result[id+'-'+key]={x:b.x,y:b.y,width:b.width,height:b.height,scrollWidth:e.scrollWidth,clientWidth:e.clientWidth,minWidth:s.minWidth,flex:s.flex,direction:s.flexDirection};}}return result;});
    console.log('NARROW-BASELINE '+JSON.stringify(await metrics()));
    for(const [name,css] of [['shrink-nav','.sky-tabs-vertical > .sky-tabs-nav{min-width:min(35%,140px);max-width:140px;flex-shrink:0}.sky-tabs-vertical > .sky-tab-panel{min-width:0}'],['horizontal','.sky-tabs-vertical{flex-direction:column!important}.sky-tabs-vertical > .sky-tabs-nav{flex-direction:row!important;min-width:0!important;border-right:0!important}.sky-tabs-vertical > .sky-tab-panel{padding:18px 4px!important}']]){
     const style=await page.addStyleTag({content:css});console.log('NARROW-CANDIDATE '+name+' '+JSON.stringify(await metrics()));await style.evaluate(e=>e.remove());
    }
    await page.goto(base+'/fixture/layout?only=vv-inner');await stable();console.log('NARROW-SINGLE '+JSON.stringify(await metrics()));await page.screenshot({path:out+'/single-vertical-375.png',fullPage:true});
   }
  }
  assert.deepEqual(errors,[]);assert.deepEqual(network,[]);console.log('TABS-LAYOUT-OK');
  await page.setViewport({width:1440,height:1000,hasTouch:false});await page.goto(base+'/fixture/layout?only=vv-inner');
  for(const width of [375,336,335,320,199]){
   await page.$eval('.sky-c-vv-inner',(e,width)=>e.style.width=width+'px',width);await stable();
   const m=await page.evaluate(()=>{const r=document.querySelector('.sky-c-vv-inner'),nav=r.querySelector(':scope > .sky-tabs-nav'),panel=r.querySelector(':scope > .sky-tab-panel'),input=r.querySelector('input[type=text]'),label=r.querySelector('form label'),range=document.createRange();range.selectNodeContents(label);return {viewport:innerWidth,width:r.getBoundingClientRect().width,nav:getComputedStyle(nav).flexDirection,navWidth:nav.getBoundingClientRect().width,panel:panel.getBoundingClientRect().width,input:input.getBoundingClientRect().width,lines:new Set([...range.getClientRects()].map(b=>Math.round(b.y))).size,overflow:r.scrollWidth>r.clientWidth};});
   console.log('OWN-WIDTH '+JSON.stringify(m));assert.equal(m.nav,width<336?'row':'column');assert.equal(m.lines,1);assert.ok(m.input>=160);assert.equal(m.overflow,false);
   if(width===375||width===199)await page.screenshot({path:out+'/own-width-'+width+'.png',fullPage:true});
  }
  if(process.env.GOWP_TABS_LAYOUT_ONLY==='1')return;
  await page.setViewport({width:1440,height:1000,hasTouch:false});assert.equal((await page.goto(base+'/editor',{waitUntil:'networkidle0'})).status(),200);
  await page.waitForFunction(()=>window.__wb?.doc.root.length===1);await canvas();await page.evaluate(()=>window.__wb.select('vv-outer'));await settled();
  const initial=await state();assert.equal(initial.props.tabs.length,2);assert.equal(initial.children[0].id,'vv-inner');
  let before=await state();await repeater('[data-wb-rep-op="add"]');let after=await state();
  assert.equal(after.props.tabs.length,3);assert.equal(after.children.length,3);assert.deepEqual(after.children.slice(0,2),before.children);const addedID=after.children[2].id;await history(before,after,'增加页签及对应面板');
  before=await state();await page.click('[data-wb-rep-input="2"]',{count:3});await page.keyboard.type('新增交付页');await page.keyboard.press('Tab');await settled();after=await state();assert.equal(after.props.tabs[2].label,'新增交付页');await history(before,after,'修改页签名称');
  before=await state();await repeater('[data-wb-rep-op="move"][data-wb-rep-index="2"][data-wb-rep-to="-1"]');after=await state();
  assert.equal(after.props.tabs[1].label,'新增交付页');assert.equal(after.children[1].id,addedID);assert.deepEqual(after.children.map(n=>n.id),[before.children[0].id,before.children[2].id,before.children[1].id]);await history(before,after,'页签与面板同步上移');
  before=await state();await repeater('[data-wb-rep-op="remove"][data-wb-rep-index="2"]');after=await state();
  assert.equal(after.props.tabs.length,2);assert.equal(after.children.length,2);assert.equal(after.children[0].id,'vv-inner');assert.equal(after.children[1].id,addedID);await history(before,after,'删除页签及对应面板');
  const frame=await canvas();assert.deepEqual(await frame.$$eval('.sky-c-vv-outer > .sky-tabs-nav > label',all=>all.map(e=>e.textContent)),['外部甲','新增交付页']);
  await flush();const saved=await page.evaluate(()=>JSON.stringify(window.__wb.doc));const saving=page.waitForResponse(r=>r.url().endsWith('/api/page/draft/save'));
  await page.click('#wb-save-draft');assert.equal((await saving).status(),200);await settled();await page.reload({waitUntil:'networkidle0'});await page.waitForFunction(()=>window.__wb?.doc.root.length===1);
  assert.equal(await page.evaluate(()=>JSON.stringify(window.__wb.doc)),saved);await canvas();console.log('SAVE-REOPEN-OK');
  for(const width of [1440,768,375]){await page.setViewport({width,height:1000});await page.evaluate(()=>window.__wb.select('vv-outer'));await settled();await canvas();await page.screenshot({path:out+'/editor-'+width+'.png',fullPage:true});}
  assert.equal(await page.evaluate(async()=>{const r=await fetch('/fixture/publish',{method:'POST'});return r.status;}),204);
  assert.equal((await page.goto(base+'/published',{waitUntil:'networkidle0'})).status(),200);
  assert.equal(await page.$$eval('[contenteditable],[data-wb-field],[data-wb-geometry],[data-wb-bridge],#wb-inspector',all=>all.length),0,'静态产物移除编辑属性');
  assert.deepEqual(await page.$$eval('.sky-c-vv-outer > .sky-tabs-nav > label',all=>all.map(e=>e.textContent)),['外部甲','新增交付页']);
  assert.equal(await page.$eval(panel('vv-outer',1)+' .sky-c-'+addedID,e=>!!e),true,'重排面板已发布');
  for(const width of [1440,768,375]){await page.setViewport({width,height:1000,hasTouch:width===375});await interaction('vv',width);await stable();await page.screenshot({path:out+'/published-'+width+'.png',fullPage:true});}
  assert.deepEqual(errors,[]);assert.deepEqual(network,[]);console.log('NETWORK-ERRORS []');console.log('ACTIVE-ARTIFACT-STATIC-GET-OK');console.log('SCREENSHOTS '+out);console.log('TABS-POLISH-OK');
 } catch(e){await page.screenshot({path:out+'/failure.png',fullPage:true});console.log('FAIL-DOM '+await page.evaluate(()=>document.querySelector('#wb-inspector')?.innerText||document.body.innerText));throw e;}
 finally {await browser.close();}
})().catch(e=>{console.error(e);process.exit(1);});
