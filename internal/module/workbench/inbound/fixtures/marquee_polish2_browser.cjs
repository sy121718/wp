const assert=require('node:assert/strict');
const fs=require('node:fs');
const path=require('node:path');
const puppeteer=require(process.env.GOWP_PUPPETEER_MODULE||'/home/sky/.dsh/profiles/desktop/node_modules/puppeteer-core');
(async()=>{
 const browser=await puppeteer.launch({executablePath:process.env.GOWP_CHROME||'/usr/bin/google-chrome',headless:true,args:['--no-sandbox','--disable-gpu']});
 const page=await browser.newPage(),base=process.argv[2];
 const out=process.env.GOWP_MARQUEE_EDITOR_SCREENSHOTS||path.resolve(__dirname,'../../../../../tmp/marquee-polish2');
 fs.mkdirSync(out,{recursive:true});page.setDefaultTimeout(20000);
 const errors=[],network=[],records=[];
 let step='init';const mark=s=>{step=s;console.log('STEP '+s);};
 page.on('pageerror',e=>errors.push(e.message));
 page.on('console',m=>{if(m.type()==='error')errors.push(m.text());});
 page.on('requestfailed',r=>network.push(r.url()+': '+(r.failure()&&r.failure().errorText)));
 page.on('response',r=>{if(r.status()>=400)network.push(r.status()+' '+r.url());});
 const settled=async()=>{try{await page.waitForFunction(()=>{const d=document.querySelector('#wb-canvas')&&document.querySelector('#wb-canvas').contentDocument;return !!d&&!!d.querySelector('.sky-marquee')&&!document.querySelector('#wb-canvas').dataset.geometryValidating&&!window.__wb._geometryPendingPatch;});await page.waitForNetworkIdle({idleTime:200, timeout: 3000}).catch(()=>{});}catch(e){let diag={};try{diag=await page.evaluate(()=>{const f=document.querySelector('#wb-canvas');const d=f&&f.contentDocument;return {device:window.__wb&&window.__wb.device,frameSrc:f&&f.getAttribute('src'),docReady:d&&d.readyState,hasMarquee:!!(d&&d.querySelector('.sky-marquee')),trackCount:d?d.querySelectorAll('.sky-marquee-track').length:0,validating:f&&f.dataset.geometryValidating,pending:!!(window.__wb&&window.__wb._geometryPendingPatch),notice:window.__wb&&window.__wb.notice,undo:window.__wb&&window.__wb.undoStack&&window.__wb.undoStack.length,devices:[...document.querySelectorAll('[id^=wb-device-]')].map(e=>({id:e.id,vis:!!(e.offsetWidth||e.offsetHeight),w:e.getBoundingClientRect().width}))};});}catch(inner){diag={dumpError:String(inner)};}throw new Error('settled 超时 step='+step+' '+JSON.stringify(diag));}};
 let activeDevice='desktop',activeFrameWidth=1096;
 async function checkDevice(label){const expected={device:activeDevice,width:activeFrameWidth,shell:1440};await page.waitForFunction((device,width)=>window.__wb&&window.__wb.device===device&&document.querySelector('#wb-canvas').contentWindow.innerWidth===width,{},activeDevice,activeFrameWidth);const actual=await page.evaluate(()=>({device:window.__wb.device,width:document.querySelector('#wb-canvas').contentWindow.innerWidth,shell:innerWidth}));assert.deepEqual(actual,expected,'设备切换断言');records.push({label:label,...actual});console.log('DEVICE '+label+' '+JSON.stringify(actual));}
 async function switchDevice(label){mark('switch-'+activeDevice);await page.click('#wb-device-'+activeDevice);await settled();await checkDevice(label);}
 const state=nodeId=>page.evaluate(id=>({node:structuredClone(window.__wb.findNode(id)),undo:window.__wb.undoStack.length}),nodeId);
 async function select(nodeId,tab){await page.evaluate((id,tab)=>{window.__wb.select(id);window.__wb.tab=tab;window.__wb.syncInspector();},nodeId,tab);await settled();await checkDevice('field-'+tab);await page.waitForSelector('#wb-inspector .wb-field');}
 async function field(nodeId,label,value,tab){
  await select(nodeId,tab||'content');const before=await state(nodeId);
  const h=await page.evaluateHandle(label=>{const row=[...document.querySelectorAll('#wb-inspector .wb-field')].find(e=>[...e.querySelectorAll('label')].some(l=>l.textContent===label));return row&&(row.querySelector('.wb-size-value')||row.querySelector('input:not([type=hidden]):not([type=range]),select:not(.wb-unit-select),textarea'));},label);
  const el=h.asElement();assert.ok(el,'真实字段 '+label+'，现有字段 '+JSON.stringify(await page.$$eval('#wb-inspector .wb-field label',a=>a.map(e=>e.textContent))));
  if(await el.evaluate(e=>e.tagName)==='SELECT'){const segmented=await el.evaluate(e=>e.hidden);if(segmented){const button=await page.evaluateHandle((e,value)=>e.closest('.wb-field').querySelector('[data-wb-seg-value="'+value+'"]'),el,value);assert.ok(button.asElement(),'可见单选按钮');await button.asElement().focus();await page.keyboard.press('Enter');}else await el.select(value);}else{await el.click();await el.focus();await page.keyboard.down('Control');await page.keyboard.press('A');await page.keyboard.up('Control');await page.keyboard.sendCharacter(value);await page.keyboard.press('Tab');}
  await settled();const after=await state(nodeId);assert.notDeepEqual(after.node,before.node,label+' 修改');assert.equal(after.undo,before.undo+1,label+' 一次动作一次历史');
  await page.click('#wb-undo');await settled();assert.deepEqual((await state(nodeId)).node,before.node,label+' undo');
  await page.click('#wb-redo');await settled();assert.deepEqual((await state(nodeId)).node,after.node,label+' redo');
  records.push({field:label,before:before,after:after});console.log('HISTORY-OK '+label+' delta=1');
 }
 async function marqueeAudit(label,target){
  const s=await target.evaluate(()=>{
   const rectOf=e=>e.getBoundingClientRect().toJSON();
   const root=document.querySelector('.sky-marquee');
   const tracks=[...document.querySelectorAll('.sky-marquee-track')];
   const items=tracks.map(t=>[...t.children].filter(e=>e.classList.contains('sky-marquee-item')));
   const cs=tracks.map(t=>getComputedStyle(t));
   return {page:document.documentElement.scrollWidth,width:innerWidth,root:root?rectOf(root):null,overflow:root?getComputedStyle(root).overflow:null,trackCount:tracks.length,itemCounts:items.map(a=>a.length),items:items.map(a=>a.map(rectOf)),trackW:tracks.map(t=>t.getBoundingClientRect().width),gap:cs.map(c=>c.gap),padRight:cs.map(c=>c.paddingRight),animName:cs.map(c=>c.animationName),animDur:cs.map(c=>c.animationDuration),inert:tracks.map(t=>t.inert===true&&t.getAttribute('aria-hidden')==='true'),text:tracks.map(t=>t.textContent),itemText:items.map(a=>a.map(e=>e.textContent))};
  });
  assert.equal(s.trackCount,2,label+' 双份轨道');
  assert.deepEqual(s.itemCounts,[2,2],label+' 每条轨道一份完整内容');
  assert.deepEqual(s.inert,[false,true],label+' 第二份装饰轨道 inert');
  assert.deepEqual(s.text[0],s.text[1],label+' 两份内容一致');
  assert.equal(s.overflow,'hidden',label+' 容器裁剪滚动内容');
  assert.ok(s.page<=s.width+1,label+' 页面无横溢 page='+s.page+' width='+s.width);
  const gap=s.gap.map(parseFloat),pr=s.padRight.map(parseFloat);
  assert.ok(gap.every(g=>g>0),label+' 轨道间距非零');
  assert.ok(pr.every((p,i)=>Math.abs(p-gap[i])<=0.5),label+' 接缝 padding-right='+pr+' 必须等于内容间距 gap='+gap);
  const C=s.trackW[0];
  assert.ok(Math.abs(s.trackW[1]-C)<=0.5,label+' 两条轨道等宽');
  const intra=s.items[0][1].left-s.items[0][0].right;
  assert.ok(Math.abs(intra-gap[0])<=0.5,label+' 轨道内间距='+intra+' gap='+gap[0]);
  const seam=s.items[1][0].left-s.items[0][1].right;
  assert.ok(Math.abs(seam-gap[0])<=0.5,label+' 接缝间距='+seam+' gap='+gap[0]+'（不得双倍或缺失）');
  const pitch=s.items[1][0].left-s.items[0][0].left;
  assert.ok(Math.abs(pitch-C)<=0.5,label+' 副本间距='+pitch+' 轨道宽='+C);
  assert.ok(/^sky-marquee-/.test(s.animName[0]),label+' 动画名带实例前缀 '+s.animName[0]);
  records.push({label:label,audit:s});
  console.log('MARQUEE-AUDIT '+label+' C='+C.toFixed(2)+' gap='+gap[0]+' intra='+intra.toFixed(2)+' seam='+seam.toFixed(2)+' pitch='+pitch.toFixed(2)+' page='+s.page+'/'+s.width);
 }
 async function animationMath(label,expectedSeconds){
  const r=await page.evaluate(()=>{const tracks=[...document.querySelectorAll('.sky-marquee-track')];const track=tracks[0],C=track.getBoundingClientRect().width;const anims=tracks.flatMap(t=>t.getAnimations());anims.forEach(a=>a.pause());const T=anims[0].effect.getComputedTiming().duration;const cs=getComputedStyle(track);const tx=p=>{anims.forEach(a=>{a.currentTime=p*T;});const m=getComputedStyle(track).transform;const mm=/matrix\(([^)]+)\)/.exec(m);return mm?parseFloat(mm[1].split(',')[4]):0;};const out={C:C,T:T,name:cs.animationName,duration:cs.animationDuration,iteration:cs.animationIterationCount,tx0:tx(0),tx25:tx(0.25),tx50:tx(0.5),tx75:tx(0.75)};anims.forEach(a=>{a.currentTime=0;a.play();});return out;});
  assert.equal(r.duration,expectedSeconds+'s',label+' 动画时长跟随速度字段');
  assert.equal(r.iteration,'infinite',label+' 循环播放');
  assert.ok(Math.abs(r.tx0)<=1,label+' 起点位移='+r.tx0);
  assert.ok(Math.abs(r.tx25+0.25*r.C)<=1,label+' 相位0.25 位移='+r.tx25+' 期望='+(-0.25*r.C)+'（必须按整份内容宽度解析）');
  assert.ok(Math.abs(r.tx50+0.5*r.C)<=1,label+' 相位0.5 位移='+r.tx50+' 期望='+(-0.5*r.C));
  assert.ok(Math.abs(r.tx75+0.75*r.C)<=1,label+' 相位0.75 位移='+r.tx75+' 期望='+(-0.75*r.C));
  records.push({label:'anim-'+label,math:r});
  console.log('ANIM-MATH '+label+' C='+r.C.toFixed(2)+' T='+r.T+' tx25='+r.tx25.toFixed(2)+' expected='+(-0.25*r.C).toFixed(2)+' tx75='+r.tx75.toFixed(2)+' expected='+(-0.75*r.C).toFixed(2));
 }
 async function seamFrames(label){
  const el=await page.$('.sky-marquee');
  const info=await page.evaluate(()=>({C:document.querySelector('.sky-marquee-track').getBoundingClientRect().width}));
  const setPhase=async p=>{await page.evaluate(p=>{const T0=document.querySelector('.sky-marquee-track').getAnimations()[0].effect.getComputedTiming().duration;document.querySelectorAll('.sky-marquee-track').forEach(t=>t.getAnimations().forEach(a=>{a.pause();a.currentTime=p*T0;}));},p);await page.evaluate(()=>new Promise(r=>requestAnimationFrame(()=>requestAnimationFrame(()=>r()))));};
  await setPhase(0.1);const a=await el.screenshot({type:'png'});
  await setPhase(1.1);const b=await el.screenshot({type:'png'});
  fs.writeFileSync(path.join(out,'seam-'+label+'-p0.1.png'),a);
  fs.writeFileSync(path.join(out,'seam-'+label+'-p1.1.png'),b);
  const identical=a.equals(b);
  records.push({label:'seam-'+label,C:info.C,identical:identical,bytesA:a.length,bytesB:b.length});
  console.log('SEAM-FRAMES '+label+' C='+info.C.toFixed(2)+' identical='+identical+' bytes='+a.length+'/'+b.length);
  await setPhase(0);await page.evaluate(()=>{document.querySelectorAll('.sky-marquee-track').forEach(t=>t.getAnimations().forEach(a=>a.play()));});
  assert.ok(identical,label+' 位移一个内容周期后的两帧必须逐像素一致（接缝不跳变）');
 }
 async function pauseOnHover(label){
  const hb=await puppeteer.launch({executablePath:process.env.GOWP_CHROME||'/usr/bin/google-chrome',headless:true,defaultViewport:{width:1440,height:900},args:['--no-sandbox','--disable-gpu','--blink-settings=primaryHoverType=2,availableHoverTypes=2,primaryPointerType=4,availablePointerTypes=4']});
  const hp=await hb.newPage();hp.setDefaultTimeout(15000);
  hp.on('pageerror',e=>errors.push('hover:'+e.message));
  try{
   const resp=await hp.goto(base+'/published');assert.equal(resp.status(),200,'hover 页静态发布可读');
   assert.ok(await hp.evaluate(()=>matchMedia('(hover: hover)').matches),label+' 独立 hover 页必须命中 (hover: hover)');
   const box=await (await hp.$('.sky-marquee')).boundingBox();
   const mouseX=box.x+box.width/2,mouseY=box.y+box.height/2;
   const awayX=10,awayY=Math.min(880,box.y+box.height+60);
   const running=()=>hp.waitForFunction(()=>[...document.querySelectorAll('.sky-marquee-track')].every(t=>getComputedStyle(t).animationPlayState==='running'&&t.getAnimations().every(a=>a.playState==='running')));
   const paused=()=>hp.waitForFunction(()=>{const ts=[...document.querySelectorAll('.sky-marquee-track')];return ts.every(t=>getComputedStyle(t).animationPlayState==='paused'&&t.getAnimations().every(a=>a.playState==='paused'));});
   // 接缝（两份内容交界处的 gap）要正好落在悬停点：用负 animation-delay 定相，
   // 保持纯 CSS 控制——脚本 play() 之后 Chrome 不再让 animation-play-state 暂停该动画。
   // 定相到指针真正落点之间有帧/网络延迟，按实测误差补偿。
   let lag=35,gapPos=null,geo=null;
   for(let attempt=0;attempt<3;attempt++){
    await hp.mouse.move(awayX,awayY);await running();
    geo=await hp.evaluate(async lag=>{const t=document.querySelector('.sky-marquee-track');const root=document.querySelector('.sky-marquee');const cs=getComputedStyle(t);const gap=parseFloat(cs.gap),C=t.getBoundingClientRect().width,W=root.getBoundingClientRect().width;const a=t.getAnimations()[0],T=a.effect.getComputedTiming().duration;const v=C/T;const target=W/2+v*lag;const p=1-(target+gap/2)/C;const cur=parseFloat(cs.animationDelay)||0;const d2=a.currentTime+cur-p*T;let st=document.getElementById('wb-hover-phase');if(!st){st=document.createElement('style');st.id='wb-hover-phase';document.head.appendChild(st);}st.textContent='.sky-marquee-track{animation-delay:'+d2.toFixed(3)+'ms !important;}';await new Promise(r=>requestAnimationFrame(()=>requestAnimationFrame(()=>r())));const items=[...t.querySelectorAll('.sky-marquee-item')];const last=items[items.length-1].getBoundingClientRect();const a2=t.getAnimations()[0];return {gap:gap,C:C,W:W,v:v,p:p,seamX:last.right-root.getBoundingClientRect().left+gap/2,ps:a2?a2.playState:null};},lag);
    assert.equal(geo.ps,'running',label+' 定相后动画仍在跑');
    await hp.mouse.move(mouseX,mouseY);await paused();
    const st=await hp.evaluate(()=>{const t=document.querySelector('.sky-marquee-track');const items=[...t.querySelectorAll('.sky-marquee-item')];return {lastRight:items[items.length-1].getBoundingClientRect().right,gap:parseFloat(getComputedStyle(t).gap)};});
    gapPos=mouseX-st.lastRight;
    const err=gapPos-st.gap/2;
    records.push({label:'hover-attempt-'+attempt,gapPos:gapPos,err:err,lag:lag});
    console.log('HOVER-AIM '+label+' attempt='+attempt+' gapPos='+gapPos.toFixed(2)+' err='+err.toFixed(2)+' lag='+lag.toFixed(1)+'ms');
    if(Math.abs(err)<=4) break;
    lag=lag+err/geo.v;
   }
   assert.ok(gapPos>=-0.5&&gapPos<=geo.gap+0.5,label+' 悬停点必须落在两份内容的接缝间隙内 距上一份右边界='+gapPos.toFixed(2)+' gap='+geo.gap);
   const txAt=()=>hp.evaluate(()=>getComputedStyle(document.querySelector('.sky-marquee-track')).transform);
   const ctAt=()=>hp.evaluate(()=>document.querySelector('.sky-marquee-track').getAnimations()[0].currentTime);
   const t1=await txAt(),c1=await ctAt();
   await hp.evaluate(()=>new Promise(r=>setTimeout(r,180)));
   const t2=await txAt(),c2=await ctAt();
   assert.equal(t1,t2,label+' 悬停接缝处必须冻住当前位移');
   assert.equal(c1,c2,label+' 悬停时动画时间不得推进');
   // 定相用的是负 animation-delay，渲染相位按 (currentTime - delay) mod T，不能只用 currentTime。
   const frozen=await hp.evaluate(()=>{const t=document.querySelector('.sky-marquee-track');const a=t.getAnimations()[0];const C=t.getBoundingClientRect().width;const T=a.effect.getComputedTiming().duration;const raw=String(getComputedStyle(t).animationDelay).trim(),n=parseFloat(raw)||0,delay=/ms$/.test(raw)?n:n*1000;const m=/matrix\(([^)]+)\)/.exec(getComputedStyle(t).transform);return {ct:a.currentTime,delay:delay,T:T,C:C,tx:m?parseFloat(m[1].split(',')[4]):0};});
   const phase=(((frozen.ct-frozen.delay)%frozen.T)+frozen.T)%frozen.T;
   assert.ok(Math.abs(frozen.tx+phase/frozen.T*frozen.C)<=1.5,label+' 冻结点位移='+frozen.tx+' 与停表时刻一致 期望='+(-phase/frozen.T*frozen.C).toFixed(2)+' ct='+frozen.ct.toFixed(1)+' delay='+frozen.delay.toFixed(1));
   await hp.screenshot({path:path.join(out,'hover-seam-'+label+'.png')});
   await hp.mouse.move(awayX,awayY);
   await running();
   const t3=await txAt();await hp.evaluate(()=>new Promise(r=>setTimeout(r,220)));const t4=await txAt();
   assert.notEqual(t3,t4,label+' 移出后必须继续滚动');
   records.push({label:'hover-'+label,seamGapPos:gapPos,pausedTransform:t1,resumed:t3+'->'+t4});
   console.log('PAUSE-HOVER-OK '+label+' gapPos='+gapPos.toFixed(2)+' tx='+t1);
  } finally { await hb.close(); }
 }
 try{
  for(const spec of [['desktop',1440,1096],['tablet',768,768],['mobile',375,375]]){
  const device=spec[0],width=spec[1],frameWidth=spec[2];
  activeDevice=device;activeFrameWidth=frameWidth;
  mark(device+':set-viewport');await page.setViewport({width:1440,height:1000,isMobile:false,hasTouch:device==='mobile'});
  mark(device+':goto-editor');await page.goto(base+'/editor');
  mark(device+':reset');assert.equal(await page.evaluate(async()=>{const r=await fetch('/fixture/reset',{method:'POST'});await r.arrayBuffer();return r.status;}),204);
  mark(device+':reload');await page.reload();await settled();await switchDevice('before-edit-'+device);
  const initialFrame=await(await page.$('#wb-canvas')).contentFrame();
  await marqueeAudit('preview-before-'+device,initialFrame);
  await field('mt1','文本内容','W'.repeat(300),'content');
  assert.equal((await state('mt1')).node.props.text,'W'.repeat(300));
  await field('mq','速度(s)','6','content');
  assert.equal((await state('mq')).node.props.speed,6);
  await field('mq','滚动方向','right','style');
  assert.equal((await state('mq')).node.props.direction,'right');
  await select('mq','style');
  const beforeUndo=await state('mq');
  await page.click('#wb-undo');await settled();
  assert.equal((await state('mq')).node.props.direction,'left','方向回退为向左');
  assert.equal((await state('mq')).undo,beforeUndo.undo-1,'方向回退步进一格');
  console.log('DIRECTION-UNDO-OK '+device);
  const saved=await page.evaluate(()=>JSON.stringify(window.__wb.doc));
  const response=page.waitForResponse(r=>r.url().endsWith('/api/page/draft/save'));
  await page.click('#wb-save-draft');assert.equal((await response).status(),200);
  mark(device+':reopen');await page.reload();await settled();
  assert.equal(await page.evaluate(()=>JSON.stringify(window.__wb.doc)),saved);
  await switchDevice('reopened-'+device);
  console.log('SAVE-REOPEN-OK '+device);
  const frame=await(await page.$('#wb-canvas')).contentFrame();
  await marqueeAudit('preview-'+width,frame);
  await page.screenshot({path:path.join(out,'editor-'+width+'.png')});
  assert.equal(await page.evaluate(async()=>{const r=await fetch('/fixture/publish',{method:'POST'});await r.text();return r.status;}),204);
  await page.setViewport({width:width,height:1000,isMobile:width===375,hasTouch:width===375});
  const resp=await page.goto(base+'/published');assert.equal(resp.status(),200,'静态发布可读');assert.equal(resp.headers()['x-compile-delta'],'0','静态 GET 不重编译');
  await marqueeAudit('published-'+width,page);
  await animationMath('published-'+width,6);
  await page.screenshot({path:path.join(out,'published-'+width+'.png')});
  if(width===1440){await seamFrames('desktop');await pauseOnHover('desktop');}
  console.log('MARQUEE-EDIT-HISTORY-SAVE-PUBLISH '+width);
  }
  console.log('STATIC-GET-COMPILE-DELTA 0');
  assert.deepEqual(errors,[],'页面无脚本错误');
  assert.deepEqual(network,[],'无失败请求');
  console.log('NETWORK-ERRORS []');
  console.log('MARQUEE-EDITOR-POLISH2-OK');
 }catch(e){
  try{console.log('FAIL-DOM '+JSON.stringify(await page.evaluate(()=>({device:window.__wb&&window.__wb.device,notice:window.__wb&&window.__wb.notice,frameWidth:document.querySelector('#wb-canvas')&&document.querySelector('#wb-canvas').contentWindow.innerWidth,frameRect:document.querySelector('#wb-canvas')&&document.querySelector('#wb-canvas').getBoundingClientRect().toJSON(),inspector:document.querySelector('#wb-inspector')&&document.querySelector('#wb-inspector').innerHTML.slice(0,4000)}))));await page.screenshot({path:path.join(out,'failure.png'),fullPage:true});}catch(inner){console.log('FAIL-DUMP-ERROR '+inner);}
  throw e;
 }finally{fs.writeFileSync(path.join(out,'records.json'),JSON.stringify({records:records,errors:errors,network:network},null,2));await browser.close();}
})().catch(e=>{console.error(e);process.exitCode=1;});
