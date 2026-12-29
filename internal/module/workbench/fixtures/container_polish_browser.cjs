const assert = require('node:assert/strict');
const fs = require('node:fs');
const { launch } = require('./puppeteer.cjs');
(async () => {
  const browser = await launch({headless:true,args:['--no-sandbox','--disable-gpu']});
  const page = await browser.newPage(), base = process.argv[2];
  const out = '/tmp/gowp-container-polish'; fs.mkdirSync(out,{recursive:true});
  page.setDefaultTimeout(10000);
  const errors = [], network = [];
  page.on('pageerror',e=>errors.push(e.message));
  page.on('console',m=>{if(m.type()==='error') errors.push(m.text());});
  page.on('requestfailed',r=>errors.push(r.url()+' '+r.failure()?.errorText));
  page.on('response',r=>network.push({status:r.status(),url:r.url().replace(base,'')}));
  const settled = async()=>{await page.waitForNetworkIdle({idleTime:450, timeout: 3000}).catch(()=>{});await page.waitForFunction(()=>!document.querySelector('#wb-canvas')?.dataset.geometryValidating&&!window.__wb?._geometryPendingPatch&&!window.__wb?._canvasTimer&&!document.querySelector("#wb-canvas")?.dataset.canvasLoading);};
  const props = id=>page.evaluate(id=>structuredClone(window.__wb.findNode(id).props),id);
  async function layout(width,path) {
    await page.setViewport({width,height:1000,hasTouch:width===375});
    assert.equal((await page.goto(base+path,{waitUntil:'networkidle0'})).status(),200);
    const state=await page.evaluate(()=>{
      const read=id=>{const e=document.querySelector('.sky-c-'+id),s=getComputedStyle(e),r=e.getBoundingClientRect();return {display:s.display,direction:s.flexDirection,gap:s.gap,justify:s.justifyContent.replace(/^flow-/,'flex-'),align:s.alignItems.replace(/^flow-/,'flex-'),columns:s.gridTemplateColumns,columnGap:s.columnGap,rowGap:s.rowGap,width:r.width,minWidth:s.minWidth,attachment:s.backgroundAttachment,image:s.backgroundImage,overlay:getComputedStyle(e,'::before').backgroundColor,children:[...e.children].filter(x=>!x.classList.contains('sky-bg-layer')).map(x=>{const r=x.getBoundingClientRect();return {x:r.x,y:r.y,width:r.width};})};};
      return {page:document.documentElement.scrollWidth,width:innerWidth,flex:read('flexcase'),grid:read('gridcase'),long:read('longchild'),attach:read('attachparent'),attachchild:read('attachchild'),layers:[...document.querySelectorAll('.sky-bg-layer')].map(e=>({owner:e.parentElement.className,layer:e.className,display:getComputedStyle(e).display,animation:[...e.children].map(c=>({duration:getComputedStyle(c).animationDuration,delay:getComputedStyle(c).animationDelay}))}))};
    });
    console.log('LAYOUT '+width+' '+path+' '+JSON.stringify(state));
    assert.ok(state.page<=width,'页面横向边界');
    assert.equal(state.flex.display,'flex');assert.equal(state.flex.direction,width===1440?'row':width===768?'row-reverse':'column');
    assert.equal(state.flex.gap,width===1440?'24px':width===768?'16px':'8px');
    assert.equal(state.flex.justify,width===1440?'space-between':width===768?'center':'flex-start');
    assert.equal(state.flex.align,width===1440?'center':width===768?'flex-end':'stretch');
    assert.equal(state.grid.display,'grid');assert.equal(state.grid.columns.split(' ').length,width===1440?3:width===768?2:1);
    assert.equal(state.grid.columnGap,width===1440?'24px':width===768?'16px':'8px');assert.equal(state.grid.rowGap,width===1440?'20px':width===768?'12px':'6px');
    assert.equal(state.long.minWidth,'0px');assert.ok(state.long.width<=width);
    assert.equal(state.attach.attachment,'fixed');assert.equal(state.attachchild.attachment,'scroll');
    assert.ok(state.attach.image.includes('red.svg'));assert.equal(await page.$eval('.sky-c-attachchild > .sky-bg-layer img',e=>e.getAttribute('src').endsWith('/blue.svg')),true,'scroll默认图片走DOM背景层');
    assert.equal(state.attach.overlay,'rgba(0, 0, 0, 0.25)');assert.equal(state.attachchild.overlay,'rgba(0, 255, 0, 0.15)');
    for(const [id,count,device] of [['outer',width===768?0:1,width===375?'mobile':'desktop'],['inner',1,width===375?'mobile':'desktop'],['reverse',1,width===375?'mobile':'desktop'],['reverseinner',width===768?0:1,width===375?'mobile':'desktop']]) {
      const visible=state.layers.filter(e=>e.owner.split(' ').includes('sky-c-'+id)&&e.display!=='none');
      assert.equal(visible.length,count,id+'当前端层数');if(count)assert.ok(visible[0].layer.includes('sky-bg-layer-'+device),id+'当前端图层');
    }
    const nested=state.layers.filter(e=>e.owner.split(' ')[0]==='sky-c-slideschild'&&e.display!=='none');assert.equal(nested.length,1);assert.deepEqual(nested[0].animation,[{duration:'12s',delay:'0s'},{duration:'12s',delay:'4s'},{duration:'12s',delay:'8s'}]);
    await page.screenshot({path:out+'/layout-'+width+(path==='/published'?'-published':'')+'.png',fullPage:true});
    await page.$eval('.sky-c-attachparent',e=>e.scrollIntoView({block:'center'}));await page.screenshot({path:out+'/background-'+width+'.png'});
    for(const side of ['left','right','bottom']) {
      const trigger='.sky-c-open'+side,dialog='#sky-drawer-drawer'+side;
      const open=async()=>{if(width===375)await page.tap(trigger);else await page.click(trigger);await page.waitForFunction(s=>document.querySelector(s).open,{},dialog);};
      const closed=async()=>{await page.waitForFunction(s=>!document.querySelector(s).open,{},dialog);assert.equal(await page.$eval(trigger,e=>document.activeElement===e),true,'关闭回焦');};
      await open();const info=await page.$eval(dialog,e=>{const r=e.firstElementChild.getBoundingClientRect();return {active:e.contains(document.activeElement),width:r.width,left:r.left,right:r.right,bottom:r.bottom};});assert.equal(info.active,true);assert.ok(info.width<=width);if(side==='left')assert.equal(info.left,0);if(side==='right')assert.equal(info.right,width);
      await page.screenshot({path:out+'/drawer-'+side+'-'+width+'.png'});
      for(let n=0;n<5;n++){await page.keyboard.press('Tab');assert.equal(await page.$eval(dialog,e=>e.contains(document.activeElement)||document.activeElement===document.body),true,'Tab保留原生modal闭环');}
      await page.keyboard.press('Escape');await closed();
      await open();await page.click(dialog+' [data-modal-close]');await closed();
      await open();await page.mouse.click(side==='right'?1:width-1,1);await closed();
      console.log('DRAWER-OK '+width+' '+side);
    }
  }
  try {
    for(const width of [1440,768,375])await layout(width,'/fixture/layout');
    await page.setViewport({width:1440,height:1000});await page.goto(base+'/editor',{waitUntil:'networkidle0'});await page.waitForFunction(()=>window.__wb?.doc.root.length>0);await settled();await page.evaluate(()=>window.__wb.select('flexcase'));await settled();
    async function segment(label,title) {
      const target=await page.evaluateHandle(({label,title})=>{const row=[...document.querySelectorAll('#wb-inspector .wb-field')].find(e=>[...e.querySelectorAll('label')].some(l=>l.textContent===label));return row?.querySelector('button[title="'+title+'"]')||row?.querySelector('[role=combobox]');},{label,title});
      const element=target.asElement();assert.ok(element,'面板控件 '+label+' '+title);
      if(await element.evaluate(e=>e.getAttribute('role')==='combobox')) {
        const index=await element.evaluate((e,value)=>[...e.closest('.wbs').querySelector('select').options].findIndex(o=>o.value===value),title);assert.ok(index>=0);
        const listId=await element.evaluate(e=>e.getAttribute('aria-controls'));
        await element.click();await page.click('#'+listId+' .wbs-option[data-index="'+index+'"]');
      } else await element.click();
      await target.dispose();await settled();
    }
    async function history(label,mutate) {const before=await props('flexcase');await mutate();const after=await props('flexcase');assert.notDeepEqual(after,before,label+'真实变更');await page.click('#wb-undo');await settled();assert.deepEqual(await props('flexcase'),before,label+'一次撤销');await page.click('#wb-redo');await settled();assert.deepEqual(await props('flexcase'),after,label+'重做');console.log('HISTORY-OK '+label);}
    await page.click('[data-tab=layout]');await settled();console.log('INSPECTOR '+await page.$eval('#wb-inspector',e=>e.innerText));
    const countField='#wb-inspector .wb-column-values input';
    async function checkColumnRow(value){
      await page.waitForSelector(countField,{visible:true});
      const row=await page.$eval('#wb-inspector .wb-column-values',el=>{
        const box=node=>{const r=node.getBoundingClientRect();return {x:r.left,right:r.right,width:r.width,y:r.top+r.height/2};};
        return {label:box(el.querySelector('span')),input:box(el.querySelector('input')),select:box(el.querySelector('select')),
          right:el.getBoundingClientRect().right,value:el.querySelector('input').value};
      });
      assert.equal(row.value,value);
      assert.ok(row.input.width>=56 && row.input.width<=62,JSON.stringify(row));
      assert.ok(Math.abs(row.label.y-row.input.y)<1 && Math.abs(row.select.y-row.input.y)<1,JSON.stringify(row));
      assert.ok(row.input.x>row.label.right && row.select.x>row.input.right && row.select.width>row.input.width && Math.abs(row.select.right-row.right)<1,JSON.stringify(row));
    }
    async function enterColumns(value,key){
      await page.focus(countField);
      await page.keyboard.down('Control');await page.keyboard.press('a');await page.keyboard.up('Control');
      await page.keyboard.press('Backspace');
      if(value)await page.keyboard.type(value);
      await page.keyboard.press(key);
      await settled();
    }
    const original=await page.evaluate(()=>structuredClone(window.__wb.findNode('flexcase')));
    await checkColumnRow('');
    await enterColumns('','Tab');
    assert.deepEqual(await page.evaluate(()=>window.__wb.findNode('flexcase')),original);
    await enterColumns('3','Enter');
    await checkColumnRow('3');
    assert.equal((await props('flexcase')).layout.grid.columns.desktop,3);
    for(const value of ['','13','1.5']){
      await enterColumns(value,'Tab');
      await checkColumnRow('3');
    }
    await enterColumns('12','Tab');
    await checkColumnRow('12');
    assert.equal((await props('flexcase')).layout.grid.columns.desktop,12);
    await page.click('#wb-undo');await settled();await checkColumnRow('3');
    await page.click('#wb-undo');await settled();await checkColumnRow('');
    assert.deepEqual(await page.evaluate(()=>window.__wb.findNode('flexcase')),original);
    console.log('COLUMN-ROW-OK');
    await page.setViewport({width:1900,height:1000});
    const currentFrame = async () => (await page.$('#wb-canvas')).contentFrame();
    const canvas=await currentFrame();
    await canvas.$eval('[data-sky-id="gridcase"]',el=>el.dispatchEvent(new MouseEvent('contextmenu',{bubbles:true,cancelable:true,clientX:70,clientY:90})));
    const pattern='.wb-ctx-menu [data-wb-split="4"]';
    await canvas.waitForSelector(pattern);
    await canvas.hover(pattern);
    assert.equal(await canvas.$$eval('.wb-grid-preview span',e=>e.length),4);
    await canvas.click(pattern);
    await page.waitForFunction(()=>window.__wb.findNode('gridcase').children.length===4);
    await settled();
    const split=await props('gridcase');
    assert.deepEqual(split.layout.grid.columns,{desktop:4,tablet:2,mobile:1});
    await page.click('#wb-undo');await settled();
    assert.equal(await page.evaluate(()=>window.__wb.findNode('gridcase').children.length),3);
    await page.click('#wb-redo');await settled();
    assert.deepEqual(await props('gridcase'),split);
    const active=await currentFrame();
    const grip=await active.waitForSelector('.wb-column-handles button',{visible:true});
    const bounds=await grip.boundingBox();
    await page.mouse.move(bounds.x+bounds.width/2,bounds.y+bounds.height/2);
    await page.mouse.down();
    await page.mouse.move(bounds.x+80,bounds.y+bounds.height/2,{steps:5});
    await page.mouse.up();
    await page.waitForFunction(()=>window.__wb.findNode('gridcase').props.layout.grid.tracks?.desktop);
    await settled();
    const resized=await props('gridcase');
    assert.equal(resized.layout.grid.columns.desktop,undefined);
    assert.equal(resized.layout.grid.columns.mobile,1);
    const resizedFrame=await currentFrame();
    await resizedFrame.waitForSelector('.wb-column-handles button');
    await resizedFrame.click('.wb-column-handles button',{count:2});
    await page.waitForFunction(()=>window.__wb.findNode('gridcase').props.layout.grid.columns.desktop===4);
    await settled();
    assert.deepEqual(await props('gridcase'),split);
    await page.evaluate(()=>window.__wb.select('flexcase'));await settled();
    console.log('SPLIT-RESIZE-OK');
    async function dragSpacing(key,delta){
      const f=await currentFrame();
      await f.waitForSelector('[data-wb-spacing-open]',{visible:true});
      await f.click('[data-wb-spacing-open]');
      const input=await f.waitForSelector('[data-wb-spacing="'+key+'"]',{visible:true});
      const box=await input.boundingBox();
      const x=box.x+box.width/2,y=box.y+box.height/2;
      await page.mouse.move(x,y);
      await page.mouse.down();
      await page.mouse.move(x+delta,y,{steps:6});
      await page.mouse.up();
      await settled();
    }
    await history('间距拖动',()=>dragSpacing('gap',8));
    assert.deepEqual((await props('flexcase')).layout.flex.gap,{desktop:'32px',tablet:'16px',mobile:'8px'});
    await history('内距拖动',()=>dragSpacing('padding-left',10));
    await page.click('[data-tab=layout]');await settled();
    await history('排列方向',()=>segment('方向','纵向'));
    await history('主轴分布',()=>segment('分布','center'));
    await history('交叉对齐',()=>segment('对齐','起始'));
    await page.click('[data-tab=content]');await settled();await history('内容语义标签',()=>segment('语义标签','section'));
    for(const [device,width] of [['desktop',1440],['tablet',768],['mobile',375]]) {await page.click('#wb-device-'+device);await settled();const frame=await (await page.$('#wb-canvas')).contentFrame();await frame.waitForSelector('[data-sky-id=flexcase]');const s=await frame.$eval('[data-sky-id=flexcase]',e=>({tag:e.tagName,direction:getComputedStyle(e).flexDirection,page:e.ownerDocument.documentElement.scrollWidth,viewport:e.ownerDocument.documentElement.clientWidth}));assert.equal(s.tag,'SECTION');assert.ok(s.page<=s.viewport);console.log('EDITOR-DEVICE '+device+' '+JSON.stringify(s));await page.screenshot({path:out+'/editor-'+width+'.png',fullPage:true});}
    const final=await props('flexcase');assert.equal(await page.evaluate(()=>window.__wb.saveDraft()),true);await settled();await page.reload({waitUntil:'networkidle0'});await page.waitForFunction(()=>window.__wb?.findNode('flexcase'));assert.deepEqual(await props('flexcase'),final,'保存重开');assert.deepEqual(await props('gridcase'),split,'分栏重开');
    assert.equal(await page.evaluate(async()=>{const r=await fetch('/fixture/publish',{method:'POST'});await r.arrayBuffer();return r.status;}),204);
    for(const width of [1440,768,375]){await page.setViewport({width,height:1000,hasTouch:width===375});assert.equal((await page.goto(base+'/published',{waitUntil:'networkidle0'})).status(),200);assert.equal(await page.$eval('.sky-c-gridcase',e=>getComputedStyle(e).gridTemplateColumns.split(' ').length),width===1440?4:width===768?2:1);const s=await page.$eval('.sky-c-flexcase',e=>({direction:getComputedStyle(e).flexDirection,justify:getComputedStyle(e).justifyContent,align:getComputedStyle(e).alignItems.replace(/^flow-/,'flex-')}));assert.equal(s.direction,width===1440?'column':width===768?'row-reverse':'column');if(width===1440){assert.equal(s.justify,'center');assert.equal(s.align,'flex-start');}assert.equal(await page.$eval('.sky-c-label',e=>e.textContent),'父图子轮播，平板父无背景子轮播，手机父轮播子图');await page.screenshot({path:out+'/published-'+width+'.png',fullPage:true});}
    assert.deepEqual(errors,[],'控制台与网络失败');assert.deepEqual(network.filter(r=>r.status>=400),[],'HTTP错误');console.log('NETWORK '+JSON.stringify(network));console.log('CONTAINER-POLISH-OK');
  } catch(e) {await page.screenshot({path:out+'/failure.png',fullPage:true});console.error('ERRORS '+JSON.stringify(errors));console.error('NETWORK '+JSON.stringify(network.slice(-20)));throw e;} finally {await browser.close();}
})().catch(e=>{console.error(e);process.exitCode=1;});
