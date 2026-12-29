const {revealControl}=require('./canvas-frame.cjs');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const { launch } = require('./puppeteer.cjs');

(async () => {
 const browser = await launch({headless:true,args:['--no-sandbox','--disable-gpu']});
 const page = await browser.newPage();
 const base = process.argv[2];
 const errors = [], network = [];
 page.on('pageerror',e=>errors.push(e.message));
 page.on('response',r=>network.push({status:r.status(),url:r.url().replace(base,'')}));
 const out = process.env.GOWP_MEDIA_SCREENSHOTS || '/tmp/gowp-media-polish';
 fs.mkdirSync(out,{recursive:true});
 async function click(selector) {await page.waitForSelector(selector);await page.$eval(selector,e=>e.click());}
 async function select(id) {await page.evaluate(id=>window.__wb.select(id),id);await page.waitForFunction(id=>window.__wb.selectedId===id,{},id);}
 async function prop(id) {return page.evaluate(id=>structuredClone(window.__wb.findNode(id)),id);}
 async function settled() {await page.waitForNetworkIdle({idleTime:500, timeout: 3000}).catch(()=>{});await page.waitForFunction(()=>!document.querySelector('#wb-canvas')?.dataset.geometryValidating&&!window.__wb._geometryPendingPatch);}
 async function flush() {assert.equal(await page.evaluate(()=>window.__wb.saveDraft()),true,'保存前置 journal 验证');await settled();}
 async function detail(label,value) {
  await settled();
  await page.evaluate(()=>{if(!document.querySelector('.wb-gallery-detail')) (document.querySelector('[data-wb-gallery-idx="1"]')||document.querySelector('[data-wb-carousel-idx="0"]'))?.click();});
  await page.evaluate(({label,value})=>{
   const row=Array.from(document.querySelectorAll('.wb-gallery-drow')).find(e=>e.querySelector('.wb-gallery-dlabel')?.textContent===label);
   if(!row) throw Error('缺少详情字段 '+label);
   const input=row.querySelector('input,textarea,select');input.value=value;input.dispatchEvent(new Event('change',{bubbles:true}));
  },{label,value});
 }
 async function field(label,value) {
  await settled();
  await page.evaluate(({label,value})=>{
   const row=Array.from(document.querySelectorAll('#wb-inspector .wb-field')).find(e=>Array.from(e.querySelectorAll('label')).some(l=>l.textContent===label));
   if(!row) throw Error('缺少字段 '+label);
   const input=row.querySelector('input,textarea,select');input.value=value;input.dispatchEvent(new Event('change',{bubbles:true}));
  },{label,value});
 }
 async function history(before,after,action) {
  await flush();
  assert.deepEqual((await prop('gallery')).props.items,after,action+' 验证后内容');
  await click('#wb-undo');await settled();
  assert.deepEqual((await prop('gallery')).props.items,before,action+' undo');
  await click('#wb-redo');await settled();
  assert.deepEqual((await prop('gallery')).props.items,after,action+' redo');
  console.log('GALLERY-HISTORY-OK '+action);
 }
 try {
  await page.setViewport({width:1440,height:1000});
  await page.goto(base+'/editor',{waitUntil:'networkidle0'});
  await page.waitForFunction(()=>window.__wb?.doc.root.length===5);
  // 画布为独立沙箱，宿主页无法读取 contentDocument。直接在 Chromium 的子帧中断言。
  const canvas = await (await page.waitForSelector('#wb-canvas')).contentFrame();
  assert.ok(canvas, '画布子帧已挂载');
  await canvas.waitForSelector('[data-sky-id="gallery"]');
  await select('gallery');
  const initialItems=(await prop('gallery')).props.items;
  await click('.wb-gallery-addcell');
  await page.waitForSelector('#wb-media-modal:not([hidden]) .wb-media-cell');
  await click('#wb-media-grid .wb-media-cell:nth-child(2)');
  await click('#wb-media-grid .wb-media-cell:nth-child(3)');
  assert.equal(await page.$$eval('.wb-media-cell.is-picked',e=>e.length),2);
  await click('.wb-media-pickbar .wb-btn-primary');
  await page.waitForFunction(()=>window.__wb.findNode('gallery').props.items.length===3);
  await history(initialItems,(await prop('gallery')).props.items,'append');
  await click('[data-wb-gallery-idx="1"]');
  const beforeAlt=(await prop('gallery')).props.items;
  await detail('替代文字','第二张替代文字');
  await history(beforeAlt,(await prop('gallery')).props.items,'detail');
  await detail('说明文字','第二张说明');
  await flush();
  assert.equal((await prop('gallery')).props.items[1].caption,'第二张说明');
  const beforeSort=(await prop('gallery')).props.items;
  await page.evaluate(()=>{
   const cells=document.querySelectorAll('[data-wb-gallery-idx]');const dataTransfer=new DataTransfer();
   cells[1].dispatchEvent(new DragEvent('dragstart',{bubbles:true,dataTransfer}));
   cells[0].dispatchEvent(new DragEvent('drop',{bubbles:true,dataTransfer}));
  });
  assert.equal((await prop('gallery')).props.items[0].alt,'第二张替代文字');
  await history(beforeSort,(await prop('gallery')).props.items,'sort');
  const beforeDelete=(await prop('gallery')).props.items;
  await click('[data-wb-gallery-idx="2"] .wb-gallery-del');
  assert.equal((await prop('gallery')).props.items.length,2);
  await history(beforeDelete,(await prop('gallery')).props.items,'delete');
  console.log('GALLERY-CONTROLS-OK '+JSON.stringify((await prop('gallery')).props.items));
  for(const stale of ['selection','document']) {
   await select('gallery');const before=await prop('gallery');
   await page.evaluate(()=>{window.__originalPick=window.__wb.openMediaPickerMulti;window.__wb.openMediaPickerMulti=cb=>window.__latePick=cb;});
   await click('.wb-gallery-addcell');
   await page.evaluate(stale=>{
    if(stale==='selection') window.__wb.select('slider');else window.__wb.doc=structuredClone(window.__wb.doc);
    window.__latePick(['/media/late.svg']);window.__wb.openMediaPickerMulti=window.__originalPick;
   },stale);
   assert.deepEqual(await prop('gallery'),before,'迟到 '+stale+' 回调');console.log('GALLERY-LATE-OK '+stale);
  }
  await select('slider');await click('.wb-slide-list-add');
  await page.waitForFunction(()=>window.__wb.findNode('slider').children.length===2);
  const newSlide=(await prop('slider')).children[1].id;
  assert.equal(await page.evaluate(()=>window.__wb.selectedId),newSlide);
  await flush();
  assert.equal((await prop('slider')).children.length,2,'加屏验证后仍两屏');
  await page.evaluate(()=>window.__wb.showLibrary());
  await page.select('#wb-insert-placement', 'inside');
  await click('.wb-palette-item[data-type="core.heading"]');
  await page.waitForFunction(id=>window.__wb.findNode(id).children?.length===1,{},newSlide);
  const inserted=(await prop(newSlide)).children[0];assert.equal(inserted.type,'core.heading');
  await flush();
  assert.equal((await prop('slider')).children.length,2,'插入标题后仍两屏');
  await select('slider');await click('.wb-slide-list-pick');
  assert.equal(await page.evaluate(()=>window.__wb.selectedId),'slide-heading');
  await select('slider');await click('.wb-slide-list-item:nth-child(2) .wb-slide-list-pick');
  assert.equal(await page.evaluate(()=>window.__wb.selectedId),inserted.id);
  console.log('SLIDER-CONTROLS-OK');
  await select('infobox');await click('[data-wb-carousel-idx="0"]');
  for(const mode of ['none','icon','background','number']) {
   await detail('图标区',mode);await settled();
   await page.evaluate(()=>{if(!document.querySelector('.wb-gallery-detail'))document.querySelector('[data-wb-carousel-idx="0"]')?.click();});
   const labels=await page.$$eval('.wb-gallery-dlabel',e=>e.map(x=>x.textContent));
   assert.equal(labels.includes('图片地址'),mode==='icon'||mode==='background');assert.equal(labels.includes('编号文字'),mode==='number');assert.equal(labels.includes('遮罩浓度'),mode==='background');
   if(mode==='icon'||mode==='background')await detail('图片地址',base+'/media/two.svg');
   if(mode==='number')await detail('编号文字','04');
   await detail('标题','模式 '+mode);await detail('正文','正文 '+mode);
   assert.equal((await prop('infobox')).props.items[0].visualType,mode);console.log('INFOBOX-MODE-OK '+mode);
  }
  await select('image');await field('替代文字','单图保存后替代文字');
  for(const [device,name] of [['desktop','one.svg'],['tablet','two.svg'],['mobile','three.svg']]) {
   await settled();await click('[data-wb-image-src] [data-device="'+device+'"]');await settled();
   await page.$eval('[data-wb-image-src] input[type="url"]',(input,url)=>{input.value=url;input.dispatchEvent(new Event('change',{bubbles:true}));},base+'/media/'+name);
  }
  await flush();assert.equal((await prop('image')).props.alt,'单图保存后替代文字');
  await page.evaluate(()=>window.__wb.setDevice('desktop'));await select('images');await click('[data-wb-carousel-idx="0"]');
  await detail('标题','轮播保存后标题');
  await detail('手机图片',base+'/media/three.svg');
  assert.equal((await prop('images')).props.items[0].mobileUrl,base+'/media/three.svg');
  await click('[data-tab="layout"]');
  for(const device of ['desktop','tablet','mobile']){
   const carrier=await page.waitForSelector('[data-wb-path="perView.'+device+'"]');
   const input=(await carrier.evaluateHandle(el=>el.closest('.wb-column-field').querySelector('input[type=number]'))).asElement();
   await revealControl(input);await input.click();await page.keyboard.down('Control');await page.keyboard.press('a');await page.keyboard.up('Control');
   await page.keyboard.type('1');await page.keyboard.press('Tab');
   await page.waitForFunction(device=>window.__wb.findNode('images').props.perView[device]===1,{},device);
  }
  await flush();assert.deepEqual((await prop('images')).props.perView,{desktop:1,tablet:1,mobile:1});assert.equal((await prop('images')).props.items[0].title,'轮播保存后标题');console.log('IMAGE-IMAGECAROUSEL-EDIT-OK');
  const beforeSave=await page.evaluate(()=>JSON.stringify(window.__wb.doc));
  const response=page.waitForResponse(r=>r.url().endsWith('/api/page/draft/save'));
  await click('#wb-save-draft');assert.equal((await response).status(),200);await settled();
  await page.reload({waitUntil:'networkidle0'});await page.waitForFunction(()=>window.__wb?.doc.root.length===5);
  assert.equal(await page.evaluate(()=>JSON.stringify(window.__wb.doc)),beforeSave);console.log('SAVE-REOPEN-OK');
  for(const width of [1440,768,375]) {
   await page.setViewport({width,height:1000});await select('gallery');await settled();await page.screenshot({path:out+'/editor-'+width+'.png',fullPage:true});
   console.log('EDITOR-DOM '+width+' '+JSON.stringify(await page.evaluate(()=>({gallery:document.querySelectorAll('.wb-gallery-cell').length,grid:getComputedStyle(document.querySelector('.wb-gallery-grid')).gridTemplateColumns,viewport:innerWidth}))));
  }
  await page.goto(base+'/published',{waitUntil:'networkidle0'});
  assert.equal(await page.$$eval('[data-wb-geometry],#wb-inspector,.wb-slide-list,.wb-gallery-panel,[data-wb-bridge]',e=>e.length),0);
  assert.equal(await page.$$eval('.sky-c-gallery [data-lightbox]',e=>e.length),2);assert.equal(await page.$$eval('.sky-c-slider .sky-slide',e=>e.length),2);
  assert.equal(await page.$eval('.sky-c-image img',e=>e.alt),'单图保存后替代文字');assert.equal(await page.$eval('.sky-c-images',e=>e.textContent.includes('轮播保存后标题')),true);
  for(const width of [1440,768,375]) {
   await page.setViewport({width,height:1000});await page.$eval('.sky-c-image',e=>e.scrollIntoView());
   await page.waitForFunction(()=>document.querySelector('.sky-c-image img').currentSrc.endsWith(innerWidth>1024?'one.svg':innerWidth>767?'two.svg':'three.svg'));
   await page.waitForFunction(()=>document.querySelector('.sky-c-images .sky-ifc-slide img').currentSrc.endsWith(innerWidth>767?'one.svg':'three.svg'));
   await page.screenshot({path:out+'/published-'+width+'.png',fullPage:true});
   const boxes=await page.evaluate(()=>({overflow:document.documentElement.scrollWidth>innerWidth,images:Array.from(document.querySelectorAll('.sky-c-gallery img')).map(e=>({width:e.getBoundingClientRect().width,parentWidth:e.parentElement.getBoundingClientRect().width,right:e.getBoundingClientRect().right,parentRight:e.parentElement.getBoundingClientRect().right}))}));
   assert.equal(boxes.overflow,false,'发布页面横向溢出 '+width);for(const image of boxes.images)assert.ok(image.width<=image.parentWidth+1&&image.right<=image.parentRight+1,'图库图片在盒内');console.log('PUBLISH-DOM '+width+' '+JSON.stringify(boxes));
  }
  await page.click('.sky-c-image [data-sky-lightbox-open]');await page.waitForSelector('.sky-c-image [data-sky-lightbox-close]:focus');await page.keyboard.press('Escape');
  await page.$eval('.sky-c-images [data-next]',e=>e.click());
  assert.deepEqual(errors,[]);assert.deepEqual(network.filter(x=>x.status>=400),[]);console.log('NETWORK-ERRORS []');console.log('SCREENSHOTS '+out);console.log('MEDIA-POLISH-OK');
 } catch(e) {await page.screenshot({path:out+'/failure.png',fullPage:true});console.log('FAIL-DOM '+await page.evaluate(()=>document.querySelector('#wb-inspector')?.innerText));throw e;}finally{await browser.close();}
})().catch(e=>{console.error(e);process.exit(1);});
