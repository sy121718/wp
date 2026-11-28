const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const os = require('node:os');
const puppeteer = require(process.env.GOWP_PUPPETEER_MODULE || '/home/sky/.dsh/profiles/desktop/node_modules/puppeteer-core');
(async () => {
 const out = process.env.GOWP_LANGUAGES_SCREENSHOTS || fs.mkdtempSync(path.join(os.tmpdir(), 'gowp-languages-polish-'));
 fs.mkdirSync(out, {recursive: true});
 const browser = await puppeteer.launch({executablePath: process.env.GOWP_CHROME || '/usr/bin/google-chrome', headless: true, args: ['--no-sandbox', '--disable-background-networking']});
 const base = process.argv[2], page = await browser.newPage(), errors = [], network = [], records = [];
 page.setDefaultTimeout(15000);
 page.on('pageerror', e => errors.push(e.message));
 page.on('console', m => {if (m.type() === 'error') errors.push(m.text())});
 page.on('requestfailed', r => network.push({url: r.url(), error: r.failure()?.errorText}));
 page.on('response', r => {if (r.status() >= 400) network.push({url: r.url(), status: r.status()})});
 const expectedContent = {'zh-CN': '这是正式中文页面', 'en-US': 'This is the published English page'};
 let paths;
 const fixtureState = () => page.evaluate(async () => {const r = await fetch('/fixture/state'); if (r.status !== 200) throw Error('state '+r.status); return r.json()});
 async function audit(lang, label, showCode = false) {
  const data = await page.evaluate(() => {
   const rect = e => {const r = e.getBoundingClientRect(); return {x:r.x,y:r.y,width:r.width,height:r.height,right:r.right,bottom:r.bottom}};
   const items = [...document.querySelectorAll('.sky-lang-list > li > *')].map(e => {
    const range = document.createRange(); range.selectNodeContents(e); const r = rect(e), style = getComputedStyle(e);
    return {tag:e.tagName,text:e.textContent,lang:e.lang,href:e.getAttribute('href'),current:e.getAttribute('aria-current'),tabIndex:e.tabIndex,rect:r,ranges:[...range.getClientRects()].map(x=>({left:x.left,right:x.right})),style:{font:style.font,fontSize:style.fontSize,color:style.color,padding:style.padding,outline:style.outline},hit:e.contains(document.elementFromPoint(r.x+r.width/2,r.y+r.height/2))};
   });
   return {lang:document.documentElement.lang,width:document.documentElement.clientWidth,scroll:document.documentElement.scrollWidth,content:document.querySelector('.sky-c-content')?.textContent,items,editorAttrs:document.querySelectorAll('[contenteditable],[data-wb-field],[data-wb-geometry],[data-wb-bridge],#wb-inspector').length};
  });
  assert.equal(data.lang, lang); assert.equal(data.content, expectedContent[lang]); assert.equal(data.items.length, 2); assert.equal(data.editorAttrs, 0); assert.ok(data.scroll <= data.width);
  const current = data.items.find(x => x.lang === lang), other = data.items.find(x => x.lang !== lang);
  assert.equal(current.tag, 'SPAN'); assert.equal(current.current, 'true'); assert.equal(current.href, null); assert.equal(current.tabIndex, -1);
  assert.equal(other.tag, 'A'); assert.equal(other.href, paths[other.lang]); assert.equal(other.current, null); assert.equal(other.tabIndex, 0);
  for (const item of data.items) {assert.ok(item.hit, '初始命中 '+label); assert.ok(item.rect.x >= 0 && item.rect.right <= data.width+1); assert.ok(item.ranges.every(x => x.left >= 0 && x.right <= data.width+1));}
  assert.equal(current.text, (lang === 'zh-CN' ? '简体中文' : 'English') + (showCode ? ' ('+lang+')' : ''));
  records.push({label,...data}); console.log('LANGUAGES-DOM '+JSON.stringify({label,...data}));
  await page.screenshot({path:path.join(out,label+'.png'),fullPage:true});
 }
 async function navigate(action, expectedLang) {
  const [response] = await Promise.all([page.waitForNavigation({waitUntil:'networkidle0'}), action()]);
  assert.equal(response.status(),200); assert.equal(new URL(page.url()).pathname,paths[expectedLang]);
  assert.equal(await page.$eval('html',e=>e.lang),expectedLang); assert.equal(await page.$eval('.sky-c-content',e=>e.textContent),expectedContent[expectedLang]);
 }
 async function interactions(width, showCode = false) {
  const before = await fixtureState();
  assert.equal((await page.goto(base+paths['zh-CN'], {waitUntil:'networkidle0'})).status(),200);
  await audit('zh-CN','published-zh-'+width+(showCode?'-edited':''),showCode);
  const initialURL = page.url();
  await page.click('.sky-lang-current'); assert.equal(page.url(),initialURL,'当前项鼠标不导航');
  if (width === 375) {await page.tap('.sky-lang-current'); assert.equal(page.url(),initialURL,'当前项触摸不导航');}
  await page.keyboard.press('Tab');
  assert.equal(await page.$eval('.sky-lang-link',e=>e===document.activeElement&&e.matches(':focus-visible')),true,'Tab跳过当前项');
  assert.notEqual(await page.$eval('.sky-lang-link',e=>getComputedStyle(e).outlineStyle),'none');
  await navigate(()=>page.keyboard.press('Enter'),'en-US'); await audit('en-US','published-en-'+width+(showCode?'-edited':''));
  await navigate(()=>page.click('.sky-lang-link'),'zh-CN');
  if(width===375){await navigate(()=>page.tap('.sky-lang-link'),'en-US');await navigate(()=>page.tap('.sky-lang-link'),'zh-CN');}
  const after = await fixtureState(); assert.equal(after.compilations,before.compilations,'静态语言GET的编译增量为0');
  console.log('STATIC-LANGUAGE-GET-OK '+JSON.stringify({width,mouse:true,keyboard:true,touch:width===375,compileDelta:after.compilations-before.compilations}));
 }
 const node = () => page.evaluate(()=>structuredClone(window.__wb.findNode('languages')));
 const settled = async () => {try {await page.waitForNetworkIdle({idleTime:250, timeout: 3000}).catch(()=>{});await page.waitForFunction(()=>!!document.querySelector('#wb-canvas')?.contentDocument?.querySelector('.sky-c-languages')&&!document.querySelector('#wb-canvas')?.dataset.geometryValidating&&!window.__wb?._geometryPendingPatch)} catch(e) {console.log('SETTLED-STATE '+JSON.stringify(await page.evaluate(()=>({ready:document.readyState,canvas:document.querySelector('#wb-canvas')?.contentDocument?.body?.innerHTML,dataset:document.querySelector('#wb-canvas')?.dataset,doc:window.__wb?.doc,pending:window.__wb?._geometryPendingPatch,notice:window.__wb?.notice}))));throw e}};
 async function select() {await page.evaluate(()=>window.__wb.select('languages'));await settled()}
 async function field(label, tab = 'content') {await select();await page.click('#wb-inspector [data-tab="'+tab+'"]');await settled();const h = await page.evaluateHandle(label=>{const row=[...document.querySelectorAll('#wb-inspector .wb-field')].find(e=>[...e.querySelectorAll('label')].some(l=>l.textContent.trim()===label));if(!row)throw Error('缺少字段 '+label);return row.querySelector('input:not([type=hidden]),select')},label);assert.ok(h.asElement(),label);return h.asElement()}
 async function history(before,after,label) {
  assert.notDeepEqual(after,before); await page.click('#wb-undo');await settled();assert.deepEqual(await node(),before,label+'撤销');await page.click('#wb-redo');await settled();assert.deepEqual(await node(),after,label+'重做');console.log('HISTORY-OK '+label);
 }
 try {
  assert.equal((await page.goto(base+'/zh/about',{waitUntil:'networkidle0'})).status(),200);paths=(await fixtureState()).paths;
  for(const width of [1440,768,375]){await page.setViewport({width,height:900,isMobile:width===375,hasTouch:width===375});await interactions(width)}
  await page.setViewport({width:1440,height:1000,isMobile:false,hasTouch:false});
  assert.equal((await page.goto(base+'/editor?lang=zh-CN',{waitUntil:'networkidle0'})).status(),200);await settled();
  {const before=await node(),input=await field('显示语言代码');await input.click();await settled();const after=await node();assert.equal(after.props.showCode,true);await history(before,after,'显示代码');}
  {const before=await node(),input=await field('排列方向', 'style');await input.select('vertical');await settled();const after=await node();assert.equal(after.props.orientation,'vertical');await history(before,after,'垂直排列');}
  const saved = await page.evaluate(()=>JSON.stringify(window.__wb.doc));
  const saveResponse=page.waitForResponse(r=>new URL(r.url()).pathname==='/api/page/draft/save');await page.click('#wb-save-draft');assert.equal((await saveResponse).status(),200);await settled();
  await page.reload({waitUntil:'networkidle0'});await settled();assert.equal(await page.evaluate(()=>JSON.stringify(window.__wb.doc)),saved,'保存重开文档逐字一致');console.log('SAVE-REOPEN-OK');
  for(const [device,width] of [['desktop',1440],['tablet',768],['mobile',375]]){
   await page.click('#wb-device-'+device);await settled();const frame=await(await page.$('#wb-canvas')).contentFrame();const data=await frame.evaluate(()=>({width:document.documentElement.clientWidth,scroll:document.documentElement.scrollWidth,current:document.querySelector('.sky-lang-current').textContent,links:[...document.querySelectorAll('.sky-lang-link')].map(e=>e.getAttribute('href')),direction:getComputedStyle(document.querySelector('.sky-lang-list')).flexDirection}));
   assert.ok(data.scroll<=data.width);assert.equal(data.current,'简体中文 (zh-CN)');assert.equal(data.direction,'column');assert.deepEqual(data.links,[paths['en-US']]);if(device!=='desktop')assert.equal(data.width,width);console.log('EDITOR-DEVICE '+JSON.stringify({device,...data}));await page.screenshot({path:path.join(out,'editor-'+width+'.png'),fullPage:true});
  }
  const stateBefore=await fixtureState();assert.ok(stateBefore.versions['zh-CN']>1);assert.equal(stateBefore.versions['en-US'],1,'中文编辑不改变英文草稿');
  assert.equal(await page.evaluate(async()=>{const r=await fetch('/fixture/publish',{method:'POST'});await r.arrayBuffer();return r.status}),204);
  for(const width of [1440,768,375]){await page.setViewport({width,height:900,isMobile:width===375,hasTouch:width===375});await interactions(width,true)}
  await page.setJavaScriptEnabled(false);assert.equal((await page.goto(base+paths['zh-CN'],{waitUntil:'networkidle0'})).status(),200);await navigate(()=>page.tap('.sky-lang-link'),'en-US');await page.setJavaScriptEnabled(true);
  assert.deepEqual(errors,[]);assert.deepEqual(network,[]);fs.writeFileSync(path.join(out,'evidence.json'),JSON.stringify({records,errors,network},null,2));console.log('SCREENSHOTS '+out);console.log('NETWORK-ERRORS []');console.log('LANGUAGES-POLISH-OK');
 } catch(e) {await page.screenshot({path:path.join(out,'failure.png'),fullPage:true});console.log('FAIL-STATE '+JSON.stringify(await page.evaluate(()=>({url:location.href,notice:window.__wb?.notice,inspector:document.querySelector('#wb-inspector')?.innerHTML}))));console.log('ERRORS '+JSON.stringify({errors,network}));throw e} finally {await browser.close()}
})().catch(e=>{console.error(e);process.exitCode=1});
