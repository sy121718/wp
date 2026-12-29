const { revealControl } = require('./canvas-frame.cjs');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const { launch } = require('./puppeteer.cjs');
(async () => {
 const browser=await launch({headless:true,args:['--no-sandbox','--disable-gpu']});
 const page=await browser.newPage(), base=process.argv[2];
 const out=process.env.GOWP_TABLE_SCREENSHOTS||'/tmp/gowp-table-polish';fs.mkdirSync(out,{recursive:true});
 const errors=[],network=[];page.on('pageerror',e=>errors.push(e.message));page.on('response',r=>network.push({status:r.status(),url:r.url().replace(base,'')}));
 const props=()=>page.evaluate(()=>structuredClone(window.__wb.findNode('table').props));
 const settled=async()=>{await page.waitForNetworkIdle({idleTime:250, timeout: 3000}).catch(()=>{});await page.waitForFunction(()=>!document.querySelector('#wb-canvas')?.dataset.geometryValidating&&!window.__wb._geometryPendingPatch);};
 const flush=async()=>{assert.equal(await page.evaluate(()=>window.__wb.saveDraft()),true);await settled();};
 const canvas=async()=>{await page.waitForSelector('#wb-canvas');for(let i=0;i<100;i++){const el=await page.$('#wb-canvas');const f=el&&await el.contentFrame();if(f){try{if(await f.$('[data-sky-id="table"]'))return f;}catch(_){}}await new Promise(r=>setTimeout(r,100));}throw Error('画布 iframe 未就绪');};
 const button=async text=>{const h=await page.evaluateHandle(text=>Array.from(document.querySelectorAll('#wb-inspector button')).find(e=>e.textContent===text),text);assert.ok(h.asElement(),'按钮 '+text);await h.asElement().click();await settled();};
 async function field(label,value){await settled();const h=await page.evaluateHandle(label=>{const row=Array.from(document.querySelectorAll('#wb-inspector .wb-field')).find(e=>Array.from(e.querySelectorAll('label')).some(l=>l.textContent===label));if(!row)throw Error('缺少字段 '+label);return row.querySelector('.wb-size-value') || row.querySelector('input:not([type=range]):not([type=hidden]):not([type=color]),textarea,select');},label);const input=h.asElement();assert.ok(input,'字段 '+label);await revealControl(input);const tag=await input.evaluate(e=>e.tagName);if(tag==='SELECT')await input.select(value);else{await input.click({count:3});await page.keyboard.down('Control');await page.keyboard.press('A');await page.keyboard.up('Control');await page.keyboard.type(value);await page.keyboard.press('Tab');}await settled();}
 async function history(before,after,label){await flush();assert.deepEqual(await props(),after,label+' 应用');await page.click('#wb-undo');await settled();assert.deepEqual(await props(),before,label+' undo');await page.click('#wb-redo');await settled();assert.deepEqual(await props(),after,label+' redo');console.log('HISTORY-OK '+label);}
 async function editCell(path,value,save=true){const frame=await canvas();const selector='[data-wb-field="'+path+'"]';await frame.click(selector,{count:2});await frame.waitForSelector(selector+'[contenteditable]');await page.keyboard.type(value);await page.keyboard.press(save?'Enter':'Escape');await settled();}
 async function readable(width,short){
  const state=await page.evaluate(()=>{const root=document.querySelector('[role="region"]');return {page:document.documentElement.scrollWidth,width:innerWidth,scroll:root.scrollWidth,client:root.clientWidth,cells:[...root.querySelectorAll('th,td')].map(e=>{const range=document.createRange();range.selectNodeContents(e);const rects=[...range.getClientRects()].filter(r=>r.width>0);const box=e.getBoundingClientRect();return {text:e.textContent,col:e.cellIndex,lines:new Set(rects.map(r=>Math.round(r.top))).size,width:box.width,font:getComputedStyle(e).fontSize,clipped:rects.some(r=>r.left<box.left-1||r.right>box.right+1),scrollClipped:e.scrollWidth>e.clientWidth+1};})};});
  console.log('READABILITY '+width+' '+(short?'short':'long')+' '+JSON.stringify(state));assert.ok(state.page<=width,'可读性页面不得横溢');
  for(const cell of state.cells){assert.equal(cell.font,'16px','保留原字号');assert.equal(cell.clipped,false,'文字不得超出单元格 '+cell.text);assert.equal(cell.scrollClipped,false,'单元格不得裁切 '+cell.text);if(short||cell.col<5)assert.equal(cell.lines,cell.text?1:0,'中文短语/日期必须一行 '+cell.text);}
  if(short)assert.equal(state.scroll,state.client,'短表不产生多余横滚');else {assert.equal(state.cells.filter(c=>c.text.startsWith('LONG_'))[0].text,'LONG_'+'a'.repeat(180),'原长串完整保留');assert.ok(state.cells.filter(c=>c.text.startsWith('LONG_'))[0].lines>1,'长串应在列内换行');if(width===375)assert.ok(state.scroll>state.client,'375长表内部必须滚动');}
 }
 try {
  for(const width of [1440,768,375])for(const short of [false,true]){await page.setViewport({width,height:1000});assert.equal((await page.goto(base+'/fixture/layout'+(short?'?short=1':''),{waitUntil:'networkidle0'})).status(),200);await readable(width,short);await page.screenshot({path:out+'/layout-'+(short?'short':'long')+'-'+width+'.png'});}
  if(process.env.GOWP_TABLE_LAYOUT_ONLY==='1'){console.log('TABLE-LAYOUT-OK');console.log('TABLE-POLISH-OK');return;}
  await page.setViewport({width:1440,height:1000});assert.equal((await page.goto(base+'/editor',{waitUntil:'networkidle0'})).status(),200);await page.waitForFunction(()=>window.__wb?.doc.root.length===1);await canvas();
  await page.evaluate(()=>window.__wb.select('table'));await settled();
  for(const selected of ['', 'table']){await page.evaluate(id=>window.__wb.select(id),selected);await settled();const cf=await canvas();await cf.click('[data-wb-field=caption]',{count:2});await cf.waitForSelector('[data-wb-field=caption][contenteditable]');assert.equal(await cf.$eval('caption',e=>e.isContentEditable),true);await cf.click('caption');assert.equal(await cf.$eval('caption',e=>e.isContentEditable),true,'编辑态内部点击保留编辑');await page.keyboard.press('Escape');await settled();console.log('DBLCLICK-CONTROL-OK '+(selected||'unselected'));}
  for(const [path,value,key] of [['caption','发布交付清单','caption'],['header:0','功能项目','headers'],['cell:0:0','画布直接修改','rows']]){const before=await props();await editCell(path,value);const after=await props();assert.notDeepEqual(after[key],before[key],path+' 写回');await history(before,after,path);}
  // 几何解算逐轴限制移动。满宽时只有纵向可用，缩窄后应能对角拖动。
  async function tableBox(){
   return (await canvas()).$eval('[data-sky-id="table"]', el=>{
    const r=el.getBoundingClientRect(),root=document.documentElement;
    return {left:r.left+scrollX,top:r.top+scrollY,right:r.right+scrollX,width:root.clientWidth,scrollWidth:root.scrollWidth};
   });
  }
  async function dragHandle(){
   const frame=await canvas();
   const handle=await frame.waitForSelector('[data-wb-geometry-move-badge]',{visible:true});
   assert.ok(handle,'外置移动手柄');
   const box=await handle.boundingBox(),x=box.x+box.width/2,y=box.y+box.height/2;
   await page.mouse.move(x,y);await page.mouse.down();await page.mouse.move(x+12,y+12,{steps:4});await page.mouse.up();await settled();
  }
  const fullWidth=await props(), fullBox=await tableBox();
  assert.equal(fullBox.right-fullBox.left,fullBox.width);
  await dragHandle();
  const vertical=await props(), verticalBox=await tableBox();
  assert.equal(vertical.advanced.width.desktop,'100%');
  assert.equal(vertical.advanced.offsetX.desktop,'0px');
  assert.equal(vertical.advanced.offsetY.desktop,'10px');
  assert.deepEqual(verticalBox,{...fullBox,top:fullBox.top+10,scrollWidth:fullBox.width},'满宽仅纵向移动且不产生水平滚动');
  await page.click('#wb-undo');await settled();
  assert.deepEqual(await props(),fullWidth,'一步撤销满宽表格的移动');
  assert.deepEqual(await tableBox(),fullBox);
  await page.evaluate(()=>window.__wb.applyBridgeGeometryCommit({kind:'commit-edit',id:'table',changes:{'props.advanced.width':{desktop:'90%'}}}));
  await settled();
  const moveBefore=await props(), narrowBox=await tableBox();
  assert.equal(moveBefore.advanced.width.desktop,'90%');
  await dragHandle();
  const moveAfter=await props();assert.notDeepEqual(moveAfter,moveBefore,'外置手柄仍可移动');
  const movedBox=await tableBox();
  assert.ok(movedBox.left>narrowBox.left && movedBox.top>narrowBox.top && movedBox.right<=movedBox.width,JSON.stringify({narrowBox,movedBox}));
  await history(moveBefore,moveAfter,'外置移动');
  await page.click('#wb-undo');await settled();assert.deepEqual(await props(),moveBefore);
  await page.click('#wb-undo');await settled();assert.deepEqual(await props(),fullWidth);
  console.log('MOVE-HANDLE-OK');
  const beforeCancel=await props();await editCell('cell:0:0','取消内容',false);assert.deepEqual(await props(),beforeCancel,'Escape 取消');
  const beforeEmpty=await props();await editCell('cell:1:5','空格输入');assert.equal((await props()).rows[1][5],'空格输入');const f=await canvas();await f.click('[data-wb-field="cell:1:5"]',{count:2});await page.keyboard.press('Backspace');await page.keyboard.press('Enter');await settled();assert.equal((await props()).rows[1][5],'','允许清空单元格');console.log('CANVAS-EDIT-OK');
  for(const [name,delta] of [['+ 添加行','row'],['+ 添加列','col'],['删除第4行','delrow'],['删除第7列','delcol']]){const before=await props();await button(name);const after=await props();if(delta==='row')assert.equal(after.rows.length,before.rows.length+1);if(delta==='col')assert.equal(after.headers.length,before.headers.length+1);if(delta==='delrow')assert.equal(after.rows.length,before.rows.length-1);if(delta==='delcol')assert.equal(after.headers.length,before.headers.length-1);await history(before,after,name);}
  const beforeClear=await props();for(let n=beforeClear.rows.length;n>0;n--)await button('删除第1行');assert.equal((await props()).rows.length,0);assert.equal(await (await canvas()).$$eval('tbody tr',e=>e.length),0,'空表格');await button('+ 添加行');assert.equal((await props()).rows[0].length,(await props()).headers.length);await page.click('#wb-undo');await settled();for(let n=0;n<beforeClear.rows.length;n++){await page.click('#wb-undo');await settled();}assert.deepEqual(await props(),beforeClear,'空表格操作可完整撤销');
  for(const mode of ['top','left','both','none']){await field('表头位置',mode);const state=await (await canvas()).evaluate(()=>({columns:document.querySelectorAll('thead th').length,rows:document.querySelectorAll('tbody th[scope="row"]').length}));assert.equal(state.columns,(mode==='top'||mode==='both')?6:0);assert.equal(state.rows,(mode==='left'||mode==='both')?3:0);console.log('HEADER-OK '+mode+' '+JSON.stringify(state));}
  await field('表头位置','both');
  await page.evaluate(()=>window.__wb.tab='style');await page.evaluate(()=>window.__wb.syncInspector());await settled();
  await field('内线范围','horizontal');await field('单元格线宽','3px');await field('单元格线色','#334155');await field('单元格线型','dashed');
  await field('线宽','4px');await field('渐变边框','linear-gradient(90deg,#f43f5e,#3b82f6)');
  assert.equal((await props()).borderWidth,'3px');assert.equal((await props()).advanced.border.width,'4px');assert.match((await props()).advanced.border.gradient,/linear-gradient/);console.log('STYLE-PROPS-OK');
  await flush();const beforeSave=await page.evaluate(()=>JSON.stringify(window.__wb.doc));const saving=page.waitForResponse(r=>r.url().endsWith('/api/page/draft/save'));await page.click('#wb-save-draft');assert.equal((await saving).status(),200);await settled();await page.reload({waitUntil:'networkidle0'});await page.waitForFunction(()=>window.__wb?.doc.root.length===1);assert.equal(await page.evaluate(()=>JSON.stringify(window.__wb.doc)),beforeSave);console.log('SAVE-REOPEN-OK');
  for(const width of [1440,768,375]){await page.setViewport({width,height:1000});await page.evaluate(()=>window.__wb.select('table'));await settled();await page.screenshot({path:out+'/editor-'+width+'.png',fullPage:true});const shell=await page.evaluate(()=>({width:innerWidth,pageWidth:document.documentElement.scrollWidth,canvasWidth:document.querySelector('#wb-canvas').getBoundingClientRect().width,inspector:!!document.querySelector('.wb-table-editor')}));console.log('EDITOR-SHELL '+width+' '+JSON.stringify(shell));const frame=await canvas();assert.equal(await frame.$eval('[data-sky-id="table"]',e=>e.ownerDocument.documentElement.scrollWidth<=e.ownerDocument.documentElement.clientWidth),true,'画布页面不得横溢');}
  assert.equal(await page.evaluate(async()=>{const r=await fetch('/fixture/publish',{method:'POST'});return r.status;}),204);assert.equal((await page.goto(base+'/published',{waitUntil:'networkidle0'})).status(),200);
  assert.equal(await page.$$eval('[contenteditable],[data-wb-field],[data-wb-geometry],[data-wb-bridge],#wb-inspector',e=>e.length),0,'发布不含编辑属性');assert.equal(await page.$eval('caption',e=>e.textContent),'发布交付清单');assert.equal(await page.$eval('tbody td',e=>e.textContent),'周一');
  for(const width of [1440,768,375]){
   await page.setViewport({width,height:1000});await page.$eval('[role="region"]',async e=>{e.scrollTo({left:0,behavior:'instant'});await new Promise(requestAnimationFrame);await new Promise(requestAnimationFrame);});await readable(width,false);await page.screenshot({path:out+'/published-'+width+'.png',fullPage:true});
   const state=await page.evaluate(()=>{const root=document.querySelector('[role="region"]'),table=root.querySelector('table'),cell=root.querySelector('td'),s=getComputedStyle(root),c=getComputedStyle(cell);return {viewport:innerWidth,pageWidth:document.documentElement.scrollWidth,width:root.clientWidth,scrollWidth:root.scrollWidth,overflow:s.overflowX,name:root.getAttribute('aria-label'),border:c.borderBottomWidth,borderStyle:c.borderBottomStyle,gradient:getComputedStyle(root,'::after').backgroundImage};});console.log('PUBLISH-DOM '+width+' '+JSON.stringify(state));assert.ok(state.pageWidth<=width,'发布页面自身不得横溢 '+width);if(width===375)assert.ok(state.scrollWidth>state.width,'375表格内部可滚动');assert.equal(state.overflow,'auto');assert.equal(state.border,'3px');assert.equal(state.borderStyle,'dashed');assert.match(state.gradient,/linear-gradient/);
   if(state.scrollWidth>state.width){await page.focus('[role="region"]');await page.keyboard.press('ArrowRight');await page.waitForFunction(()=>document.querySelector('[role="region"]').scrollLeft>0);assert.equal(await page.$eval('[role="region"]',e=>e.matches(':focus-visible')),true);assert.equal(await page.$eval('[role="region"]',e=>getComputedStyle(e).outlineStyle),'solid');
   await page.$eval('[role="region"]',e=>e.scrollLeft=0);await page.mouse.move(120,160);await page.mouse.wheel({deltaX:200});await page.waitForFunction(()=>document.querySelector('[role="region"]').scrollLeft>0);console.log('KEYBOARD-WHEEL-OK '+width);}
  }
  await page.setViewport({width:375,height:1000,isMobile:true,hasTouch:true});await page.$eval('[role="region"]',e=>e.scrollLeft=0);const cdp=await page.createCDPSession();await cdp.send('Input.dispatchTouchEvent',{type:'touchStart',touchPoints:[{x:310,y:160}]});await cdp.send('Input.dispatchTouchEvent',{type:'touchMove',touchPoints:[{x:100,y:160}]});await cdp.send('Input.dispatchTouchEvent',{type:'touchEnd',touchPoints:[]});await page.waitForFunction(()=>document.querySelector('[role="region"]').scrollLeft>0);console.log('TOUCH-OK');
  for(const display of ['flex','grid']){const state=await page.evaluate(display=>{const root=document.querySelector('[role="region"]');const parent=document.createElement('div');parent.style.display=display;parent.style.width='100%';if(display==='grid')parent.style.gridTemplateColumns='1fr';root.before(parent);parent.append(root);const result={page:document.documentElement.scrollWidth,width:innerWidth,root:root.clientWidth,parent:parent.clientWidth};parent.replaceWith(root);return result;},display);assert.ok(state.page<=state.width);assert.ok(state.root<=state.parent);console.log('NESTED-'+display+' '+JSON.stringify(state));}
  assert.deepEqual(errors,[]);assert.deepEqual(network.filter(x=>x.status>=400),[]);console.log('NETWORK-ERRORS []');console.log('SCREENSHOTS '+out);console.log('TABLE-POLISH-OK');
 }catch(e){await page.screenshot({path:out+'/failure.png',fullPage:true});console.log('FAIL-DOM '+await page.evaluate(()=>document.querySelector('#wb-inspector')?.innerText));throw e;}finally{await browser.close();}
})().catch(e=>{console.error(e);process.exit(1);});
