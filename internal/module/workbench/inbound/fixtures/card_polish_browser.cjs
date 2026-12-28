const {canvasReady, tabAfterSkip, revealControl} = require('./canvas-frame.cjs');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const { launch } = require('./puppeteer.cjs');
(async () => {
 const browser = await launch({headless:true,args:['--no-sandbox','--disable-background-networking']});
 const page=await browser.newPage(),base=process.argv[2],out=process.env.GOWP_CARD_SCREENSHOTS || '/tmp/gowp-card-polish';
 fs.mkdirSync(out,{recursive:true});page.setDefaultTimeout(15000);
 const errors=[],network=[];
 page.on('pageerror',e=>errors.push(e.message));page.on('console',m=>{if(m.type()==='error')errors.push(m.text())});
 page.on('response',r=>{if(r.status()>=400)network.push({url:r.url(),status:r.status()})});
 page.on('requestfailed',r=>network.push({url:r.url(),error:r.failure()?.errorText}));
 async function audit(label){
  const result=await page.evaluate(()=>{
   const rect=e=>{const r=e.getBoundingClientRect();return {x:r.x,y:r.y,w:r.width,h:r.height,right:r.right,bottom:r.bottom}};
   return {width:innerWidth,scroll:document.documentElement.scrollWidth,cards:Array.from(document.querySelectorAll('article[class*="sky-c-"]')).map(a=>{
    const h=a.querySelector('h2,h3,h4,h5'),text=a.querySelector('.sky-card-text'),button=a.querySelector('.sky-card-btn'),content=a.querySelector('.sky-card-content'),image=a.querySelector(':scope > img');
    const ranges=[];for(const e of [h,text,button].filter(Boolean)){const walker=document.createTreeWalker(e,NodeFilter.SHOW_TEXT);while(walker.nextNode()){if(!walker.currentNode.textContent.trim())continue;const range=document.createRange();range.selectNodeContents(walker.currentNode);ranges.push(...Array.from(range.getClientRects(),r=>({x:r.x,right:r.right,y:r.y,bottom:r.bottom})));}}
    return {id:a.className,rect:rect(a),scroll:a.scrollWidth,client:a.clientWidth,scrollLeft:a.scrollLeft,direction:getComputedStyle(a).flexDirection,padding:parseFloat(getComputedStyle(a).paddingLeft),border:parseFloat(getComputedStyle(a).borderLeftWidth),content:content&&rect(content),title:rect(h),titleStyle:{font:getComputedStyle(h).fontSize,line:getComputedStyle(h).lineHeight,margin:getComputedStyle(h).margin},text:rect(text),image:image&&rect(image),button:button&&rect(button),ranges};
   })};
  });
  console.log('CARD-LAYOUT '+label+' '+JSON.stringify(result));
  assert.equal(result.cards.length,label.startsWith('published')||label.startsWith('no-js')?1:label.startsWith('edge')?2:8,'真实编译卡片数量');
  for(const c of result.cards){assert.ok(c.content,'独立内容列');if(c.image){assert.ok(c.image.x>=c.rect.x&&c.image.right<=c.rect.right+1,'媒体在卡片内');assert.ok(c.image.bottom<=c.rect.bottom+1,'媒体不纵向裁切');}}
  assert.ok(result.scroll<=result.width,'整页不横溢 '+label);
  const mode=label.slice(0,label.lastIndexOf('-'));
  for(const c of result.cards.filter(c=>c.image)){
   const inner=c.rect.w-2*(c.padding+c.border);
   const horizontal=['query','compact','horizontal','nested','edge'].includes(mode)&&result.width>=768;
   if(horizontal){assert.equal(c.direction,'row','足宽横排入口 '+label);assert.ok(c.image.right<c.content.x,'图左文右 '+label);assert.ok(Math.abs(c.image.w-inner*0.4)<1,'媒体占内部宽40% '+label);assert.ok(Math.min(c.image.bottom,c.content.bottom)>Math.max(c.image.y,c.content.y),'图文纵向区间重叠 '+label);}
   else{assert.ok(c.content.y>=c.image.bottom,'窄宽或默认内容完整落在媒体之后 '+label);assert.ok(Math.abs(c.image.w-inner)<1,'纵排媒体完整宽 '+label);assert.ok(Math.abs(c.content.x-c.image.x)<1,'纵排图文左边界一致 '+label);}
  }
  for(const c of result.cards){
   assert.equal(c.scrollLeft,0,'初始无隐式横向滚动 '+c.id);
   assert.ok(c.scroll<=c.client+1,'卡片内容不横溢 '+label+' '+c.id);
   assert.deepEqual(c.titleStyle,{font:'18px',line:'25.2px',margin:mode==='compact'?'0px 0px 16px':'0px 0px 8px'},'h2-h5共用卡片标题视觉 '+label+' '+c.id);
   assert.ok(c.text.y>=c.title.bottom-1,'标题后为正文 '+label+' '+c.id);
   if(c.button){assert.ok(c.button.y>=c.text.bottom-1,'正文后为按钮 '+label+' '+c.id);assert.ok(c.button.x>=c.rect.x&&c.button.right<=c.rect.right+1,'按钮初始完整可见 '+label+' '+c.id);}
   for(const r of c.ranges){assert.ok(r.x>=c.rect.x-1&&r.right<=c.rect.right+1,'文字Range无裁切 '+label+' '+c.id);}
  }
  for(const cls of await page.$$eval('.sky-card-btn',all=>all.map(e=>e.closest('article').className))){
   const id=cls.split(' ')[0];
   const selector='article.'+id+' .sky-card-btn';
   await page.$eval('article.'+id,e=>e.scrollIntoView({block:'center'}));
   assert.equal(await page.$eval(selector,e=>{const r=e.getBoundingClientRect();return document.elementFromPoint(r.x+r.width/2,r.y+r.height/2)===e}),true,'初始按钮真实命中 '+label+' '+id);
  }
  await page.screenshot({path:out+'/'+label+'.png',fullPage:true});
 }
 // 旧帧仍可命中选择器，等合并刷新提交且新帧桥接就绪后再撤销、重做或离开。
 const settled=async()=>{
  await page.waitForFunction(()=>window.__wb?._canvasBridgeAlive && !window.__wb._canvasTimer);
  await canvasReady(page,'.sky-c-editable');
  await page.evaluate(()=>new Promise(requestAnimationFrame));
 };
 const state=()=>page.evaluate(()=>structuredClone(window.__wb.findNode('editable')));
 async function select(){await page.evaluate(()=>window.__wb.select('editable'));await settled();await page.waitForSelector('#wb-inspector input');}
 async function history(before,after,name){assert.notDeepEqual(after,before,name+' 有变化');assert.equal(await page.evaluate(()=>window.__wb.saveDraft()),true);await settled();await page.click('#wb-undo');await settled();assert.deepEqual(await state(),before,name+' undo');await page.click('#wb-redo');await settled();assert.deepEqual(await state(),after,name+' redo');console.log('HISTORY-OK '+name);}
 try {
  if(process.env.GOWP_CARD_EDITOR_ONLY!=='1') for(const mode of (process.env.GOWP_CARD_EDGE_ONLY==='1'?['edge']:['compact','default','query','horizontal','nested','edge']))for(const width of [1440,768,375]){
   await page.setViewport({width,height:1000,hasTouch:width===375});assert.equal((await page.goto(base+'/fixture/layout?mode='+mode,{waitUntil:'networkidle0'})).status(),200);
   await audit(mode+'-'+width);
   const expected=await page.$$eval('.sky-card-btn',all=>all.map(e=>e.textContent));
   await page.goto(base+'/fixture/layout?mode='+mode,{waitUntil:'networkidle0'});for(const text of expected){await tabAfterSkip(page);assert.equal(await page.evaluate(()=>document.activeElement.textContent),text);await page.keyboard.press('Enter');assert.equal(await page.evaluate(()=>location.hash),'#destination');}
   await page.goto(base+'/fixture/layout?mode='+mode,{waitUntil:'networkidle0'});if(width===375)await page.tap('.sky-card-btn');else await page.click('.sky-card-btn');assert.equal(await page.evaluate(()=>location.hash),'#destination');
  }
  if(process.env.GOWP_CARD_EDITOR_ONLY!=='1')console.log('CARD-LAYOUT-MATRIX-OK');
  if(process.env.GOWP_CARD_LAYOUT_ONLY==='1'||process.env.GOWP_CARD_EDGE_ONLY==='1'){assert.deepEqual(errors,[]);assert.deepEqual(network,[]);console.log('CARD-POLISH-OK');return;}
  await page.setViewport({width:1440,height:1000,hasTouch:false});await page.goto(base+'/editor',{waitUntil:'networkidle0'});await page.waitForFunction(()=>window.__wb?.doc.root.length===1);await select();
  console.log('EDITOR-READY');
  async function field(label,value){await select();const h=await page.evaluateHandle(label=>{const row=Array.from(document.querySelectorAll('#wb-inspector .wb-field')).find(e=>Array.from(e.querySelectorAll('label')).some(l=>l.textContent===label));if(!row)throw Error('缺字段 '+label);return row.querySelector('textarea,input:not([type=hidden]),select');},label);const input=h.asElement();assert.ok(input,label);await revealControl(input);if(await input.evaluate(e=>e.tagName)==='SELECT'){await input.evaluate((e,value)=>{e.value=value;e.dispatchEvent(new Event('change',{bubbles:true}));},value);}else{await input.click();await input.focus();await page.keyboard.down('Control');await page.keyboard.press('A');await page.keyboard.up('Control');await page.keyboard.sendCharacter(value);await page.keyboard.press('Tab');}await settled();}
  for(const [label,value,key] of [['标题','保存后的卡片标题','title'],['按钮文字','查看卡片详情','label'],['按钮链接','#published-destination','buttonLink'],['标题层级','h2','titleTag'],['图片加载','off','loading'],['加载优先级','high','fetchPriority']]){const before=await state();await field(label,value);const after=await state();assert.equal(after.props[key],value,label+' 写回');await history(before,after,label);}
  await select();const richBefore=await state();await page.click('trix-editor');await page.keyboard.down('Control');await page.keyboard.press('A');await page.keyboard.up('Control');await page.keyboard.sendCharacter('保存后的富文本正文');await page.waitForFunction(()=>window.__wb.findNode('editable').props.text.includes('保存后的富文本正文'));await page.keyboard.press('Tab');await settled();const richAfter=await state();assert.match(richAfter.props.text,/保存后的富文本正文/);await history(richBefore,richAfter,'富文本正文');
  await select();const mediaBefore=await state();await page.click('.wb-media-field');await page.waitForSelector('#wb-media-modal:not([hidden]) .wb-media-cell',{visible:true});await page.locator('#wb-media-modal:not([hidden]) .wb-media-cell').click();await settled();const mediaAfter=await state();assert.equal(mediaAfter.props.imageSrc,base+'/image.svg?picked=1');await history(mediaBefore,mediaAfter,'媒体选择');
  const saved=await page.evaluate(()=>JSON.stringify(window.__wb.doc));const response=page.waitForResponse(r=>r.url().endsWith('/api/page/draft/save'));await page.click('#wb-save-draft');assert.equal((await response).status(),200);await page.reload({waitUntil:'networkidle0'});await page.waitForFunction(()=>window.__wb?.doc.root.length===1);await select();assert.equal(await page.evaluate(()=>JSON.stringify(window.__wb.doc)),saved);console.log('SAVE-REOPEN-OK');
  for(const width of [1440,768,375]){await page.setViewport({width,height:1000,hasTouch:width===375});await select();await page.screenshot({path:out+'/editor-'+width+'.png',fullPage:true});const frame=await (await page.$('#wb-canvas')).contentFrame();const dom=await frame.evaluate(({width,pageWidth})=>{const d=document,a=d.querySelector('.sky-c-editable');return {width,pageWidth,canvasWidth:d.documentElement.clientWidth,canvasScroll:d.documentElement.scrollWidth,text:a.innerText,image:a.querySelector('img').getAttribute('src')}},await page.evaluate(()=>({width:innerWidth,pageWidth:document.documentElement.scrollWidth})));assert.ok(dom.canvasScroll<=dom.canvasWidth,'画布无横溢');assert.match(dom.text,/保存后的卡片标题/);console.log('EDITOR-DOM '+JSON.stringify(dom));}
  assert.equal(await page.evaluate(async()=>{const response=await fetch('/publish',{method:'POST'});await response.arrayBuffer();return response.status;}),204);
  const beforeCount=await page.evaluate(async()=>await(await fetch('/fixture/compile-count')).json());assert.equal((await page.goto(base+'/published',{waitUntil:'networkidle0'})).status(),200);const afterCount=await page.evaluate(async()=>await(await fetch('/fixture/compile-count')).json());assert.deepEqual(afterCount,beforeCount,'静态GET不即时Compile');assert.equal(await page.$$eval('[contenteditable],[data-wb-field],[data-wb-geometry],[data-wb-bridge],#wb-inspector',all=>all.length),0,'静态发布无编辑属性');
  assert.equal(await page.$eval('.sky-card-title',e=>e.tagName),'H2');assert.equal(await page.$eval('img',e=>e.getAttribute('loading')),'eager');assert.equal(await page.$eval('img',e=>e.getAttribute('fetchpriority')),'high');assert.equal(await page.$eval('img',e=>e.getAttribute('decoding')),'async');assert.equal(await page.$eval('img',e=>e.getAttribute('src')),base+'/image.svg?picked=1');assert.match(await page.$eval('.sky-card-text',e=>e.innerText),/保存后的富文本正文/);
  for(const width of [1440,768,375]){await page.setViewport({width,height:1000,hasTouch:width===375});await audit('published-'+width);await page.focus('.sky-card-btn');assert.equal(await page.$eval('.sky-card-btn',e=>e.matches(':focus-visible')),true);await page.keyboard.press('Enter');assert.equal(await page.evaluate(()=>location.hash),'#published-destination');if(width===375)await page.tap('.sky-card-btn');else await page.click('.sky-card-btn');assert.equal(await page.evaluate(()=>location.hash),'#published-destination');}
  await page.setJavaScriptEnabled(false);await page.reload({waitUntil:'networkidle0'});await audit('no-js-375');assert.match(await page.$eval('article',e=>e.innerText),/保存后的卡片标题/);console.log('STATIC-PUBLISH-OK');assert.deepEqual(errors,[]);assert.deepEqual(network,[]);console.log('NETWORK-ERRORS []');console.log('CARD-POLISH-OK');
 }catch(e){await page.screenshot({path:out+'/failure.png',fullPage:true});console.log('FAIL-DOM '+JSON.stringify(await page.evaluate(()=>({html:document.querySelector('#wb-inspector')?.innerHTML,geometry:document.querySelector('#wb-canvas')?.dataset,pending:window.__wb?._geometryPendingPatch,errors:window.__wb?.notice}))));console.log('ERRORS '+JSON.stringify({errors,network}));throw e;}finally{await browser.close();}
})().catch(e=>{console.error(e);process.exit(1)});
