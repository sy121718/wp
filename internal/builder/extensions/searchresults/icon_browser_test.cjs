const assert=require('node:assert/strict');
const puppeteer=require(process.env.GOWP_PUPPETEER_MODULE||'/home/sky/.dsh/profiles/desktop/node_modules/puppeteer-core');
(async()=>{
 const browser=await puppeteer.launch({executablePath:process.env.GOWP_CHROME||'/usr/bin/google-chrome',headless:true,args:['--no-sandbox']});
 try{
  const page=await browser.newPage(),errors=[],requests=[];
  page.on('pageerror',e=>errors.push(e.message));page.on('request',r=>{if(r.url().includes('/api/site/search'))requests.push(r.url());});
  for(const width of [1440,390]){
   await page.setViewport({width,height:900});await page.goto(process.argv[2]);
   await page.waitForFunction(()=>!!document.querySelector('.sky-c-modal dialog')?.dataset.searchBound);
   const boxes=await page.$eval('.sky-c-inline',el=>{const input=el.querySelector('input').getBoundingClientRect(),b=el.querySelector('button').getBoundingClientRect();return{input:{x:input.x,right:input.right,width:input.width},button:{x:b.x,right:b.right,width:b.width,height:b.height},overflow:document.documentElement.scrollWidth>innerWidth};});
   assert.equal(boxes.overflow,false);assert.equal(boxes.button.width,44);assert.equal(boxes.button.height,44);assert.ok(boxes.button.x>boxes.input.x&&boxes.button.right<=boxes.input.right,'图标位于输入框内部右侧');
   const before=requests.length;
   await page.type('.sky-c-inline input','家具');await page.click('.sky-c-inline [type=submit]');
   await page.waitForFunction(()=>new URLSearchParams(location.search).get('q')==='家具'&&!document.querySelector('.sky-c-inline[aria-busy]'),{timeout:5000}).catch(async e=>{throw new Error(e.message+' '+JSON.stringify({errors,requests,html:await page.$eval('.sky-c-inline',el=>el.outerHTML)}));});
   assert.equal(requests.length-before,1,'提交不重复请求');assert.ok(requests.at(-1).includes('q=%E5%AE%B6%E5%85%B7'));
   assert.equal(await page.$eval('.sky-c-inline .sky-search-title',el=>el.textContent),'搜索到的家具');
   const trigger=await page.$eval('.sky-c-modal [data-search-open]',el=>({text:el.textContent.trim(),svg:!!el.querySelector('svg'),w:el.getBoundingClientRect().width,h:el.getBoundingClientRect().height}));
   assert.equal(trigger.text,'查找家具');assert.equal(trigger.svg,true);assert.equal(trigger.w,44);assert.equal(trigger.h,44);
   assert.equal(await page.$eval('.sky-c-second [data-search-open]',el=>el.textContent.trim()),'搜索','默认保留文字入口');
   await page.click('.sky-c-modal [data-search-open]');
   await page.waitForFunction(()=>document.activeElement.matches('.sky-c-modal dialog:modal input'));
   assert.equal(await page.$$eval('dialog[open]',els=>els.length),1,'多实例隔离');
   // 原生焦点归还早于 close 回调，等回调完成再进行下一次键盘操作。
   await page.keyboard.press('Escape');
   await page.waitForFunction(()=>document.querySelector('.sky-c-modal dialog').dataset.state==='closed'&&!document.querySelector('dialog[open]')&&document.activeElement.matches('.sky-c-modal [data-search-open]'));
   await page.click('.sky-c-modal [data-search-open]');await page.click('.sky-c-modal [data-search-close]');
   await page.waitForFunction(()=>document.querySelector('.sky-c-modal dialog').dataset.state==='closed'&&!document.querySelector('dialog[open]')&&document.activeElement.matches('.sky-c-modal [data-search-open]'));
   await page.keyboard.press('Tab');await page.keyboard.down('Shift');await page.keyboard.press('Tab');await page.keyboard.up('Shift');
   // 按钮阴影有过渡，首帧可能仍是 none，检查过渡结束后的焦点环。
   await page.$eval('.sky-c-modal [data-search-open]',async el=>{
    await Promise.all(el.getAnimations().filter(a=>a.transitionProperty==='box-shadow').map(a=>a.finished));
   });
   assert.ok(await page.$eval('.sky-c-modal [data-search-open]',el=>el.matches(':focus-visible')&&getComputedStyle(el).boxShadow!=='none'),'键盘焦点可见');
  }
  assert.deepEqual(errors,[]);console.log('PASS 1440/390 图标输入框内部、44px触摸、单次搜索与结果、文字默认、多实例/重复初始化、Esc/关闭焦点归还与focus-visible');
 }finally{await browser.close();}
})().catch(e=>{console.error(e.stack);process.exitCode=1;});
