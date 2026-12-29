const assert = require('node:assert/strict');
const fs = require('node:fs');
const { launch } = require('./puppeteer.cjs');
(async () => {
 const browser = await launch({headless:true,args:['--no-sandbox','--disable-gpu']});
 const page = await browser.newPage();
 const base = process.argv[2], out = process.env.GOWP_ARTICLEPICKER_SCREENSHOTS || '/tmp/gowp-articlepicker-polish';
 fs.mkdirSync(out,{recursive:true});
 const errors=[], network=[], observed=new Set();
 page.on('pageerror',e=>errors.push(e.message));
 page.on('response',r=>network.push({status:r.status(),url:r.url().replace(base,'')}));
 const requests=()=>page.evaluate(()=>fetch('/fixture/requests').then(r=>r.json()));
 async function request(q,ids=false) {
  await page.waitForFunction(async({q,ids,seen})=>(await fetch('/fixture/requests').then(r=>r.json())).some(r=>!seen.includes(r.id)&&r.q===q&&(r.ids?.length>0)===ids),{}, {q,ids,seen:[...observed]});
  const r=(await requests()).find(r=>!observed.has(r.id)&&r.q===q&&(r.ids?.length>0)===ids);observed.add(r.id);return r;
 }
 async function release(r, expected=200) {const done=page.waitForResponse(x=>x.url().endsWith('/workbench/article-search')&&JSON.parse(x.request().postData()).q===r.q&&(JSON.parse(x.request().postData()).ids.length>0)===(r.ids?.length>0));assert.equal(await page.evaluate(id=>fetch('/fixture/release/'+id,{method:'POST'}).then(r=>r.status),r.id),204);assert.equal((await done).status(),expected);await page.evaluate(()=>new Promise(resolve=>requestAnimationFrame(()=>requestAnimationFrame(resolve))));}
 async function drain() {await page.evaluate(()=>fetch('/fixture/auto',{method:'POST'}));for(const r of await requests()) {observed.add(r.id);if(!r.done) await page.evaluate(id=>fetch('/fixture/release/'+id,{method:'POST'}),r.id);}await page.waitForNetworkIdle({idleTime:100, timeout: 3000}).catch(()=>{});}
 async function select() {
  await page.evaluate(()=>window.__wb.select('articles'));
  if(await page.evaluate(()=>window.__wb.tab!=='content')) await page.click('[data-tab="content"]');
  await page.waitForSelector('#inspector-panel:not([aria-busy]) details[open][data-wb-section="content"] .wb-ap input[type=search]');
  assert.equal(await page.$eval('.wb-ap input[type=search]',el=>el.closest('details[open]')?.dataset.wbSection),'content');
  await page.$eval('.wb-ap input[type=search]',el=>{
   el.scrollIntoView({block:'center'});
  });
  await page.waitForSelector('.wb-ap input[type=search]',{visible:true});
 }
 async function search(text) {await page.$eval('.wb-ap input[type=search]',(e,text)=>{e.value=text;e.dispatchEvent(new Event('input',{bubbles:true}));},text);return request(text);}
 const picked=()=>page.$$eval('.wb-ap-title',els=>els.map(e=>e.textContent));
 const value=()=>page.evaluate(()=>window.__wb.findNode('articles').props.pickedIds || '');
 async function save() {await drain();assert.equal(await page.evaluate(()=>window.__wb.saveDraft()),true);await page.waitForNetworkIdle({idleTime:100, timeout: 3000}).catch(()=>{});}
 try {
  await page.setViewport({width:1440,height:1000});await page.goto(base+'/editor',{waitUntil:'networkidle0'});await page.waitForFunction(()=>window.__wb?.doc);await select();
  const fill=await request('',true);
  assert.equal((await requests()).some(r=>!r.ids?.length),false,'未开始搜索时仅请求已选标题');
  await page.focus('.wb-ap input[type=search]');const initial=await request('');
  await release(initial);await release(fill);
  console.log('BOOTSTRAP '+JSON.stringify({requests:await requests(),picked:await picked()}));
  assert.deepEqual(await picked(),['已选旧文章标题'],'已选文章回填必须独立于默认搜索代次');
  console.log('SEARCH-OLD');const old=await search('old');console.log('SEARCH-LATEST');const latest=await search('latest');console.log('RELEASE-LATEST');await release(latest);console.log('RELEASE-OLD');await release(old);
  assert.equal(await page.$eval('.wb-ap-hits',e=>e.textContent.includes('最新搜索文章标题')),true,'乱序旧搜索不得覆盖最新候选');
  await page.$eval('.wb-ap-hit',el=>el.scrollIntoView({block:'center'}));await page.click('.wb-ap-hit');await save();assert.equal((await value()).split(',').length,2);
  await page.click('.wb-ap-row:nth-child(2) [title="上移"]');await save();assert.ok((await value()).startsWith('22222222'));
  await page.evaluate(()=>window.__wb.undo());await save();assert.ok((await value()).startsWith('11111111'));
  await page.evaluate(()=>window.__wb.redo());await save();assert.ok((await value()).startsWith('22222222'));
  await select();await drain();
  await page.click('.wb-ap-row [title="移除"]');await save();await page.waitForSelector('.wb-ap-row [title="移除"]');await page.click('.wb-ap-row [title="移除"]');await save();assert.equal(await value(),'');
  await select();await drain();const empty=await search('empty');await release(empty);assert.equal(await page.$eval('.wb-ap-status',e=>e.textContent),'没有匹配的文章');
  const failed=await search('error');await release(failed,503);assert.equal(await page.$eval('.wb-ap-status',e=>e.textContent),'搜索暂时失败');assert.equal((await page.$$('.wb-ap-hit')).length,0);
  const find=await search('latest');await release(find);await page.focus('.wb-ap-hit');await page.keyboard.press('Enter');await save();assert.equal(await value(),'22222222-2222-4222-8222-222222222222');
  for(const kind of ['detached','document','same-id']) {
   await select();await drain();const stale=await search('stale-'+kind);
   const beforeStale=await page.evaluate(kind=>{window.__oldArticleHit=document.querySelector('.wb-ap-hit');if(kind==='detached')window.__wb.select('other');if(kind==='document')window.__wb.doc=structuredClone(window.__wb.doc);if(kind==='same-id'){const i=window.__wb.doc.root.findIndex(n=>n.id==='articles');window.__wb.doc.root[i]=structuredClone(window.__wb.doc.root[i]);}return JSON.stringify(window.__wb.doc);},kind);
   await release(stale);await page.evaluate(()=>window.__oldArticleHit?.click());assert.equal(await page.evaluate(()=>JSON.stringify(window.__wb.doc)),beforeStale,kind+'迟到响应与旧按钮不可写');
  }
  await select();await drain();
  const before=await page.evaluate(()=>JSON.stringify(window.__wb.doc));
  await page.reload({waitUntil:'networkidle0'});await page.waitForFunction(()=>window.__wb?.doc);await select();await drain();assert.equal(await page.evaluate(()=>JSON.stringify(window.__wb.doc)),before);assert.deepEqual(await picked(),['最新搜索文章标题']);
  for(const width of [1440,768,375]) {
   await page.setViewport({width,height:1000,hasTouch:width===375});await select();await drain();
   if(width<1000) {await page.evaluate(()=>document.querySelector('.wb-mobile-inspector')?.click());}
   await page.$eval('.wb-ap',e=>e.scrollIntoView({block:'center'}));
   if(width===375) {
    const long=await search('long');await release(long);await page.$eval('.wb-ap-hit',e=>e.scrollIntoView({block:'center'}));
    assert.equal(await page.$eval('.wb-ap-hit-title',e=>e.textContent.length),150);
    await page.screenshot({path:out+'/long-375.png',fullPage:true});
    await page.tap('.wb-ap-hit');await save();assert.equal((await value()).split(',').length,2,'触摸加入长标题');
    const chosenLong=await search('long');await release(chosenLong);assert.equal(await page.$eval('.wb-ap-hit',e=>e.classList.contains('is-picked')),true);await page.tap('.wb-ap-hit');await save();assert.equal((await value()).split(',').length,2,'再次触摸已选项不重复加入');
    await page.waitForSelector('.wb-ap-row:nth-child(2) [title="移除"]');await page.$eval('.wb-ap-row:nth-child(2)',e=>e.scrollIntoView({block:'center'}));
    await page.mouse.wheel({deltaY:80});await page.$eval('.wb-ap-row:nth-child(2)',e=>e.scrollIntoView({block:'center'}));
    await page.tap('.wb-ap-row:nth-child(2) [title="移除"]');await save();assert.equal(await value(),'22222222-2222-4222-8222-222222222222','触摸移除保留原选项');
    await page.$eval('.wb-ap',e=>e.scrollIntoView({block:'center'}));console.log('TOUCH-LONG-ADD-REMOVE-OK');
   }
   await page.screenshot({path:out+'/editor-'+width+'.png',fullPage:true});
   console.log('EDITOR-DOM '+width+' '+JSON.stringify(await page.evaluate(()=>{const e=document.querySelector('.wb-ap');const s=getComputedStyle(e);return {picked:Array.from(e.querySelectorAll('.wb-ap-title')).map(e=>e.textContent),width:e.getBoundingClientRect().width,display:s.display,fontSize:s.fontSize,viewport:innerWidth};})));
  }
  assert.equal(await page.evaluate(()=>fetch('/fixture/publish',{method:'POST'}).then(r=>r.status)),204);
  const response=await page.goto(base+'/published',{waitUntil:'networkidle0'});assert.equal(response.status(),200);
  assert.equal(await page.$$eval('.sky-article-list-card',e=>e.length),1);assert.equal(await page.$eval('.sky-article-list-title',e=>e.textContent),'最新搜索文章标题');assert.equal(await page.$$eval('[data-wb-geometry],#wb-inspector,[data-wb-bridge]',e=>e.length),0);
  for(const width of [1440,768,375]) {await page.setViewport({width,height:1000});await page.screenshot({path:out+'/published-'+width+'.png',fullPage:true});assert.equal(await page.evaluate(()=>document.documentElement.scrollWidth>innerWidth),false);console.log('PUBLISH-DOM '+width+' '+JSON.stringify(await page.$eval('.sky-article-list-title',e=>({text:e.textContent,font:getComputedStyle(e).fontSize,link:e.querySelector('a').getAttribute('href')}))));}
  assert.deepEqual(errors,[]);assert.deepEqual(network.filter(r=>r.status>=400 && !(r.status===503 && r.url==='/workbench/article-search')),[]);console.log('NETWORK-ERRORS []');console.log('ARTICLEPICKER-POLISH-OK');
 } catch(e) {await page.screenshot({path:out+'/failure.png',fullPage:true});console.log('FAIL-DOM '+await page.evaluate(()=>document.querySelector('#wb-inspector')?.innerText));throw e;} finally {await browser.close();}
})().catch(e=>{console.error(e);process.exitCode=1;});
