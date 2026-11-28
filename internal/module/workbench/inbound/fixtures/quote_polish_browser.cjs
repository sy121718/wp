const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const puppeteer = require(process.env.GOWP_PUPPETEER_MODULE || '/home/sky/.dsh/profiles/desktop/node_modules/puppeteer-core');
(async () => {
 const browser = await puppeteer.launch({executablePath:process.env.GOWP_CHROME || '/usr/bin/google-chrome',headless:true,args:['--no-sandbox','--disable-background-networking']});
 const page=await browser.newPage(),base=process.argv[2],out=process.env.GOWP_QUOTE_SCREENSHOTS || '/tmp/gowp-quote-polish';
 fs.mkdirSync(out,{recursive:true});page.setDefaultTimeout(15000);
 const errors=[],network=[],records=[];
 page.on('pageerror',e=>errors.push(e.message));page.on('console',m=>{if(m.type()==='error')errors.push(m.text());});page.on('response',r=>{if(r.status()>=400)network.push({url:r.url(),status:r.status()});});page.on('requestfailed',r=>network.push({url:r.url(),error:r.failure()?.errorText}));
 const fixture=async url=>page.evaluate(async url=>{const r=await fetch(url,{method:'POST'});await r.arrayBuffer();return r.status;},url);
 const layout=async(mode,name)=>{const r=await page.goto(base+'/fixture/layout?mode='+mode+'&case='+name);assert.equal(r.status(),200);assert.equal(r.headers()['x-compile-delta'],'0');await page.evaluate(()=>document.fonts.ready);};
 async function measure(label, scope=page, isolateBridgeInsert=false) {
  const r=await scope.evaluate(isolateBridgeInsert=>{
   const rawPageScrollWidth=document.documentElement.scrollWidth;
   const auxiliaryButtons=isolateBridgeInsert?Array.from(document.querySelectorAll('body > button.wb-bridge-insert')):[];
   if(isolateBridgeInsert&&(auxiliaryButtons.length!==1||auxiliaryButtons.some(e=>e.hasAttribute('data-sky-id')||e.querySelector('[data-sky-id]'))))throw Error('桥接插入辅助按钮必须唯一且无业务节点');
   const saved=auxiliaryButtons.map(element=>({element,style:element.getAttribute('style'),right:element.getBoundingClientRect().right,width:element.getBoundingClientRect().width}));
   let result;
   try {
    // 只在同步测量期间隔离桥接辅助按钮；业务元素及 Range 全部保留。
    for(const {element} of saved)element.style.setProperty('display','none','important');
    const rect=e=>{const r=e.getBoundingClientRect();return {left:r.left,right:r.right,top:r.top,bottom:r.bottom,width:r.width,height:r.height};};const inspect=e=>{if(!e)return null;const range=document.createRange();range.selectNodeContents(e);const s=getComputedStyle(e);return {rect:rect(e),text:e.textContent,client:e.clientWidth,scroll:e.scrollWidth,wrap:s.overflowWrap,wordBreak:s.wordBreak,overflow:s.overflow,whiteSpace:s.whiteSpace,display:s.display,font:s.fontSize,ranges:Array.from(range.getClientRects(),r=>({left:r.left,right:r.right,top:r.top,bottom:r.bottom}))};};const q=document.querySelector('blockquote');result={viewport:document.documentElement.clientWidth,page:document.documentElement.scrollWidth,innerWidth,scrollX,scrollY,overflowNodes:Array.from(document.querySelectorAll('body *')).map(e=>({tag:e.tagName,id:e.id,class:e.className,right:e.getBoundingClientRect().right,width:e.getBoundingClientRect().width,position:getComputedStyle(e).position})).filter(e=>e.right>document.documentElement.clientWidth+1),quote:inspect(q),text:inspect(q.querySelector('.sky-quote-text')),cite:inspect(q.querySelector('cite')),pre:inspect(q.querySelector('pre')),table:inspect(q.querySelector('table')),links:Array.from(q.querySelectorAll('a'),a=>{const r=a.getBoundingClientRect(),x=r.left+Math.min(10,r.width/2),y=r.top+Math.min(8,r.height/2);return {href:a.getAttribute('href'),target:a.target,rel:a.rel,rect:rect(a),hit:document.elementFromPoint(x,y)===a};})};
   }finally{
    for(const {element,style} of saved){if(style===null)element.removeAttribute('style');else element.setAttribute('style',style);}
   }
   result.rawPageScrollWidth=rawPageScrollWidth;
   result.contentPageScrollWidth=result.page;
   result.restoredPageScrollWidth=document.documentElement.scrollWidth;
   result.auxiliaryIsolation=saved.map(({element,style,right,width})=>({selector:'body > button.wb-bridge-insert',right,width,styleRestored:element.getAttribute('style')===style,connected:element.isConnected}));
   return result;
  },isolateBridgeInsert);
  assert.equal(r.restoredPageScrollWidth,r.rawPageScrollWidth,'测量后恢复原始页面scroll');
  assert.ok(r.auxiliaryIsolation.every(e=>e.styleRestored&&e.connected),'辅助按钮原样恢复');
  records.push({label,...r});return r;
 }
 async function nativeDetails(mode,width){
  await layout(mode,'rich');await page.keyboard.press('Tab');assert.equal(await page.evaluate(()=>document.activeElement.tagName),'A');assert.equal(await page.$eval('a:focus',e=>e.matches(':focus-visible')),true);
  await page.keyboard.press('Tab');assert.equal(await page.evaluate(()=>document.activeElement.tagName),'SUMMARY');const before=await page.$eval('details',e=>e.open);await page.keyboard.press('Enter');const after=await page.$eval('details',e=>e.open);assert.equal(before,false);assert.equal(after,true);records.push({label:'details-key-'+mode+'-'+width,before,after});
  await layout(mode,'rich');await page.click('summary');assert.equal(await page.$eval('details',e=>e.open),true);if(width===375){await layout(mode,'rich');await page.tap('summary');assert.equal(await page.$eval('details',e=>e.open),true);}
 }
 const settled=async()=>{await page.waitForFunction(()=>!!document.querySelector('#wb-canvas')?.contentDocument?.querySelector('[data-sky-id="quote"]')&&!document.querySelector('#wb-canvas')?.dataset.geometryValidating&&!window.__wb?._geometryPendingPatch);await page.evaluate(()=>new Promise(requestAnimationFrame));};
 const state=()=>page.evaluate(()=>({props:structuredClone(window.__wb.findNode('quote').props),history:window.__wb.undoStack.length}));
 async function select(){await page.evaluate(()=>{window.__wb.select('quote');window.__wb.tab='content';window.__wb.syncInspector();});await settled();await page.waitForSelector('#wb-inspector .wb-field');}
 async function history(before,key,value){await settled();const after=await state();assert.equal(after.props[key],value,key+' 正式字段已回填');assert.equal(after.history,before.history+1,key+' 一次操作一笔history');await page.click('#wb-undo');await settled();assert.deepEqual((await state()).props,before.props,key+' undo精确还原');await page.click('#wb-redo');await settled();assert.deepEqual((await state()).props,after.props,key+' redo精确还原');records.push({label:'history-'+key,device:await page.evaluate(()=>window.__wb.device),before:before.history,after:after.history,delta:after.history-before.history,undoExact:true,redoExact:true});console.log('QUOTE-HISTORY '+key+' '+after.history);return after;}
 async function plainField(label,value,key){await select();const before=await state();const h=await page.evaluateHandle(label=>{const field=Array.from(document.querySelectorAll('#wb-inspector .wb-field')).find(f=>Array.from(f.querySelectorAll('label')).some(l=>l.textContent===label));if(!field)throw Error('缺字段 '+label);return field.querySelector('input:not([type=hidden]),textarea');},label);const input=h.asElement();assert.ok(input,label);await input.click();await input.focus();await page.keyboard.down('Control');await page.keyboard.press('A');await page.keyboard.up('Control');await page.keyboard.sendCharacter(value);await page.keyboard.press('Tab');return history(before,key,value);}
 try {
  if(process.env.GOWP_QUOTE_EDITOR_ONLY!=='1')for(const width of [1440,768,375])for(const mode of ['preview','publish']){
   await page.setViewport({width,height:1000,hasTouch:width===375,isMobile:width===375});
   for(const name of ['normal','maxsource','word','author','chinese','rich','pre','sourceonly','hidden','locked']){
    await layout(mode,name);const r=await measure(name+'-'+mode+'-'+width);
    if(name==='pre'){assert.equal(r.pre.wrap,'normal');assert.equal(r.pre.whiteSpace,'pre');assert.equal(r.pre.text,'W'.repeat(500));assert.ok(r.pre.scroll>r.pre.client,'pre保留独立不换行语义');continue;}
    assert.ok(r.page<=width,'页面无横溢 '+name+' '+mode+' '+width+' '+r.page);
    if(name==='hidden'){assert.equal(r.quote.display,'none');assert.equal(r.quote.rect.width,0);assert.equal(r.quote.rect.height,0);assert.ok(r.links.every(l=>l.rect.width===0&&l.rect.height===0&&!l.hit),'隐藏链接零rect不命中');await page.keyboard.press('Tab');assert.notEqual(await page.evaluate(()=>document.activeElement.tagName),'A','隐藏链接不进入Tab');assert.equal(await page.evaluate(()=>document.elementFromPoint(1,1)?.closest('blockquote')===null),true);continue;}
    for(const e of [r.text,r.cite].filter(Boolean)){assert.equal(e.wrap,'anywhere');assert.notEqual(e.overflow,'hidden');assert.ok(e.ranges.every(t=>t.right<=r.quote.rect.right+1&&t.left>=r.quote.rect.left-1),'所有Range在quote内 '+name);}
    if(name==='word'){assert.equal(r.text.text,'W'.repeat(1000));assert.ok(r.text.ranges.length>1);}
    if(name==='author'){assert.equal(r.cite.text,'W'.repeat(100));assert.ok(r.cite.ranges.length>1);assert.ok(r.links[0].hit,'作者链接初始可命中');assert.equal(r.links[0].href,'/target?from=quote#source');}
    if(name==='sourceonly')assert.equal(r.links.length,0,'Source无Author维持原语义');
    if(name==='rich'){assert.equal(r.pre.wrap,'normal');assert.equal(r.pre.whiteSpace,'pre');assert.equal(r.pre.text,'原样  代码\n下一行');assert.equal(r.table.wrap,'normal');assert.equal(r.links[0].target,'_blank');assert.equal(r.links[0].rel,'noopener noreferrer');}
    if(name==='maxsource'){assert.equal(r.links[0].href.length,500);assert.ok(r.links[0].hit,'出处上限初始可命中');}
    if(['normal','word','author','rich','chinese'].includes(name))await page.screenshot({path:path.join(out,name+'-'+mode+'-'+width+'.png')});
   }
   await nativeDetails(mode,width);await layout(mode,'author');await page.keyboard.press('Tab');assert.equal(await page.evaluate(()=>document.activeElement.tagName),'A');assert.equal(await page.$eval('a:focus',e=>e.matches(':focus-visible')),true);await Promise.all([page.waitForNavigation(),page.keyboard.press('Enter')]);assert.equal(new URL(page.url()).search,'?from=quote');assert.equal(new URL(page.url()).hash,'#source');assert.equal(await page.$eval('body',e=>e.textContent),'引用出处到达');
   await layout(mode,'author');await Promise.all([page.waitForNavigation(),width===375?page.tap('cite a'):page.click('cite a')]);assert.equal(new URL(page.url()).search,'?from=quote');assert.equal(new URL(page.url()).hash,'#source');
  }
  if(process.env.GOWP_QUOTE_EDITOR_ONLY!=='1')for(const width of [1440,768,375])for(const mode of ['preview','publish']){
   await page.setViewport({width,height:1000,hasTouch:width===375,isMobile:width===375});
   for(const name of ['normal','maxsource'])for(const input of ['keyboard','pointer']){await layout(mode,name);const expected=await page.$eval('cite a',a=>a.href);if(input==='keyboard')await page.keyboard.press('Tab');await Promise.all([page.waitForNavigation(),input==='keyboard'?page.keyboard.press('Enter'):width===375?page.tap('cite a'):page.click('cite a')]);assert.equal(page.url(),expected);assert.equal(await page.$eval('body',e=>e.textContent),'引用出处到达');}
   for(const input of ['keyboard','pointer']){await layout(mode,'rich');if(input==='keyboard')await page.keyboard.press('Tab');const opened=browser.waitForTarget(t=>t.opener()===page.target()&&t.url()===base+'/target?from=rich#source');await(input==='keyboard'?page.keyboard.press('Enter'):width===375?page.tap('.sky-quote-text a'):page.click('.sky-quote-text a'));const popup=await(await opened).page();try{await popup.waitForFunction(()=>document.body?.textContent==='引用出处到达');assert.equal(popup.url(),base+'/target?from=rich#source');}finally{await popup.close();}}
   console.log('QUOTE-NATIVE-LINKS '+mode+' '+width);
  }
  console.log('QUOTE-LAYOUT-MATRIX-OK');
  if(process.env.GOWP_QUOTE_LAYOUT_ONLY==='1'){assert.deepEqual(errors,[]);assert.deepEqual(network,[]);console.log('QUOTE-POLISH-OK');return;}
  async function deviceFrame(device,expectedWidth,label){
   await page.click('#wb-device-'+device);await settled();
   await page.waitForFunction((device,width)=>window.__wb.device===device&&document.querySelector('#wb-canvas')?.contentWindow?.innerWidth===width,{},device,expectedWidth);
   const editor=await page.evaluate(()=>({device:window.__wb.device,outerWidth:innerWidth}));assert.equal(editor.device,device);assert.equal(editor.outerWidth,1440,'编辑器外壳固定1440');const frame=await(await page.$('#wb-canvas')).contentFrame();const r=await measure(label,frame,true);Object.assign(records[records.length-1],{device:editor.device,editorOuterWidth:editor.outerWidth});assert.equal(r.innerWidth,expectedWidth);assert.equal(r.viewport,expectedWidth);assert.ok(r.quote.rect.right<=expectedWidth,'quote右边界在设备内');assert.ok(r.quote.scroll<=r.quote.client,'quote内容无横溢');assert.ok(r.page<=expectedWidth,'编辑器无横溢 '+device);
   for(const e of [r.text,r.cite].filter(Boolean)){assert.equal(e.wrap,'anywhere');assert.notEqual(e.overflow,'hidden');assert.ok(e.ranges.every(t=>t.right<=r.quote.rect.right+1&&t.left>=r.quote.rect.left-1),'编辑器Range在quote内 '+device);}
   console.log('QUOTE-DEVICE '+JSON.stringify({device,expectedWidth,actualWidth:r.viewport,innerWidth:r.innerWidth,editorOuterWidth:editor.outerWidth,rawPageScrollWidth:r.rawPageScrollWidth,contentPageScrollWidth:r.contentPageScrollWidth,label}));return r;
  }
  for(const [device,width,frameWidth] of [['desktop',1440,1096],['tablet',768,768],['mobile',375,375]]){
   await page.setViewport({width:1440,height:1000,isMobile:false,hasTouch:false});await page.goto(base+'/editor');assert.equal(await fixture('/fixture/reset'),204);await page.reload();await settled();await select();await deviceFrame(device,frameWidth,'editor-before-'+device);
   await plainField('作者','保存作者'+width,'author');await plainField('出处链接','/target?from=edited'+width+'#source','source');
   await select();const before=await state();await page.focus('trix-editor');await page.keyboard.down('Control');await page.keyboard.press('End');await page.keyboard.up('Control');await page.keyboard.sendCharacter('新增引用');await page.keyboard.press('Tab');await settled();const after=await state();assert.ok(after.props.text.includes('新增引用'));assert.equal(after.history,before.history+1,'正文一次编辑一笔history');await page.click('#wb-undo');await settled();assert.deepEqual((await state()).props,before.props);await page.click('#wb-redo');await settled();assert.deepEqual((await state()).props,after.props);records.push({label:'history-text-'+device,device,before:before.history,after:after.history,delta:after.history-before.history,undoExact:true,redoExact:true});console.log('QUOTE-HISTORY text '+width);
   const expected=await page.evaluate(()=>JSON.stringify(window.__wb.doc));const savedResponse=page.waitForResponse(r=>r.url()===base+'/api/page/draft/save'&&r.request().method()==='POST');await page.click('#wb-save-draft');assert.equal((await savedResponse).status(),200);await settled();await page.reload();await settled();assert.equal(await page.evaluate(()=>JSON.stringify(window.__wb.doc)),expected,'保存重开完整文档一致');await select();const reopened=await deviceFrame(device,frameWidth,'editor-reopened-'+device);assert.equal(reopened.cite.text,'保存作者'+width);assert.ok(reopened.text.text.includes('新增引用'));assert.equal(reopened.links[0].href,'/target?from=edited'+width+'#source');records.push({label:'save-reopen-'+device,device,documentExact:true,author:reopened.cite.text,text:reopened.text.text,source:reopened.links[0].href});await page.screenshot({path:path.join(out,'editor-'+width+'.png')});
   assert.equal(await fixture('/fixture/publish'),204);await page.setViewport({width,height:1000,isMobile:width===375,hasTouch:width===375});const response=await page.goto(base+'/published');assert.equal(response.status(),200);assert.equal(response.headers()['x-compile-delta'],'0','ActiveArtifact静态GET编译增量0');assert.equal(await page.$$eval('[contenteditable],[data-wb-field],[data-wb-bridge],#wb-inspector',es=>es.length),0);const r=await measure('published-'+width);assert.ok(r.page<=width);assert.equal(r.cite.text,'保存作者'+width);assert.ok(r.text.text.includes('新增引用'));assert.equal(r.links[0].href,'/target?from=edited'+width+'#source');await page.screenshot({path:path.join(out,'published-'+width+'.png')});records.push({label:'store-active-static-get-'+width,width,status:response.status(),compileDelta:response.headers()['x-compile-delta'],editorDOMCount:0});console.log('QUOTE-SAVE-REOPEN-STORE-ACTIVE-GET '+width);
  }
  assert.deepEqual(errors,[]);assert.deepEqual(network,[]);console.log('CONSOLE-ERRORS []');console.log('NETWORK-ERRORS []');console.log('QUOTE-POLISH-OK');
 }catch(e){await page.screenshot({path:path.join(out,'failure.png'),fullPage:true});console.log('QUOTE-FAIL '+JSON.stringify({errors,network,state:await page.evaluate(()=>({inspector:document.querySelector('#wb-inspector')?.innerHTML,notice:window.__wb?.notice,active:document.activeElement?.outerHTML}))}));throw e;
 }finally{fs.writeFileSync(path.join(out,'records.json'),JSON.stringify({records,errors,network},null,2));await browser.close();console.log('QUOTE-BROWSER-CLOSED');}
})().catch(e=>{console.error(e);process.exitCode=1;});
