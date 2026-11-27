const assert = require('node:assert/strict');
const puppeteer = require(process.env.GOWP_PUPPETEER_MODULE || '/home/sky/.dsh/profiles/desktop/node_modules/puppeteer-core');
const delay = ms => new Promise(resolve => setTimeout(resolve, ms));
(async () => {
  const browser = await puppeteer.launch({executablePath:process.env.GOWP_CHROME || '/usr/bin/google-chrome', headless:true,args:['--no-sandbox','--disable-gpu']});
  try {
    const page = await browser.newPage();
    await page.setRequestInterception(true);
    page.on('request',r=>r.url().includes('example.test/matrix-image.svg')?r.respond({status:200,contentType:'image/svg+xml',body:'<svg xmlns="http://www.w3.org/2000/svg" width="120" height="80"><rect width="120" height="80" fill="teal"/></svg>'}):r.continue());
    const errors = [];
    page.on('pageerror', e => errors.push(e.message));
    const root = id => '[data-slider="' + id + '"]';
    const state = id => page.$eval(root(id), el => {
      const vp = el.querySelector('[data-viewport]');
      const slides = [...el.querySelectorAll('.sky-slide')].filter(s=>s.closest('[data-slider]')===el);
      return {left:vp.scrollLeft,max:vp.scrollWidth-vp.clientWidth,width:slides[0].getBoundingClientRect().width,
        active:[...el.querySelectorAll('.sky-slider-dot')].filter(d=>d.closest('[data-slider]')===el).findIndex(d=>d.classList.contains('is-active')),
        activeCount:[...el.querySelectorAll('.sky-slider-dot')].filter(d=>d.closest('[data-slider]')===el&&!d.hidden&&d.classList.contains('is-active')).length,
        perView:Math.round(vp.clientWidth/slides[0].getBoundingClientRect().width),total:slides.length, dots:[...el.querySelectorAll('.sky-slider-dot')].filter(d=>d.closest('[data-slider]')===el&&!d.hidden).length};
    });
    async function at(id,index,label) {
      await page.waitForFunction((selector,index) => {
        const el=document.querySelector(selector),vp=el.querySelector('[data-viewport]'),slides=[...el.querySelectorAll('.sky-slide')].filter(s=>s.closest('[data-slider]')===el);
        const x=Math.min(vp.scrollWidth-vp.clientWidth,slides[0].getBoundingClientRect().width*index);
        return Math.abs(vp.scrollLeft-x)<2;
      },{timeout:4000},root(id),index).catch(async e=>{throw new Error(label+' '+JSON.stringify(await state(id))+' click='+await page.evaluate(()=>window.lastClick)+' '+e.message);});
      await delay(150);
      const s=await state(id);
      assert.equal(s.active,index,label+' 圆点 '+JSON.stringify(s));
      assert.equal(s.activeCount,1,label+' 唯一可见 active');
      assert.equal(s.dots,s.total-s.perView+1,label+' 有效圆点数量');
      return s;
    }
    async function key(id,key) {await page.focus(root(id));await page.keyboard.press(key);}
    if (process.env.GOWP_SLIDER_PHASE !== 'focus') {
    if (process.env.GOWP_SLIDER_PHASE !== 'fixed') {
    await page.setViewport({width:768,height:1000});
    await page.goto(process.argv[2],{waitUntil:'load'});
    for(let i=0;i<4;i++){
      await page.click(root('outer')+' > [data-next]');
      const expected=i%2===0?1:0;
      await at('outer',expected,'nested outer loop '+i);
    }
    await key('outer','Home');await at('outer',0,'outer Home');
    await key('inner','End');await at('inner',1,'inner End');
    assert.equal((await state('outer')).left,0,'inner key 不切 outer');
    await page.click(root('outer')+' > .sky-slider-dots .sky-slider-dot:nth-child(2)');await at('outer',1,'outer dot');
    assert.equal((await state('inner')).active,1,'outer dot 不切 inner');
    console.log('nested slider controls/dots/keyboard isolation PASS');
    for(const width of [1440,768,375]) {
      await page.setViewport({width,height:1000});
      await page.goto(process.argv[2],{waitUntil:'load'});
      await page.evaluate(()=>document.addEventListener('click',e=>window.lastClick=e.target.outerHTML,true));
      assert.equal(await page.evaluate(()=>innerWidth),width,'CDP 精确视口');
      {
        const overflow=await page.evaluate(()=>({width:innerWidth,scroll:document.documentElement.scrollWidth,roots:[...document.querySelectorAll('[data-slider]')].filter(el=>el.parentElement.closest('[data-slider]')===null).map(el=>({id:el.dataset.slider,left:el.getBoundingClientRect().left,right:el.getBoundingClientRect().right,viewportLeft:el.querySelector('[data-viewport]').getBoundingClientRect().left,viewport:el.querySelector('[data-viewport]').getBoundingClientRect().right}))}));
        assert.ok(overflow.scroll<=overflow.width,'页面水平溢出 '+JSON.stringify(overflow));
        for(const box of overflow.roots) assert.ok(box.viewport<=box.right+1&&box.viewportLeft>=box.left-1,'viewport 越过root '+JSON.stringify(box));
      }
      for(const n of [1,2,3]) {
        const id='p'+n,last=6-n;
        assert.equal((await state(id)).perView,n,'真实 CSS perView '+width+'/'+n);
        assert.equal((await state(id)).dots,last+1,'有效起点圆点数量 '+width+'/'+n);
        await key(id,'End');await at(id,last,'End '+width+'/'+n);
        await page.click(root(id)+' [data-next]');await at(id,0,'next wrap');
        await page.click(root(id)+' [data-prev]');await at(id,last,'prev wrap');
        await key(id,'Home');await at(id,0,'Home');
        await key(id,'ArrowRight');await at(id,1,'ArrowRight');
        await key(id,'ArrowLeft');await at(id,0,'ArrowLeft');
        await page.click(root(id)+' .sky-slider-dot:nth-child(2)');await at(id,1,'dot');
        await key(id,'Home');await at(id,0,'wheel start');
        const box=await page.$eval(root(id)+' [data-viewport]',el=>{const r=el.getBoundingClientRect();return {x:r.x+r.width/2,y:r.y+r.height/2};});
        await page.mouse.move(box.x,box.y);
        await page.mouse.wheel({deltaX:(await state(id)).width,deltaY:0});
        await at(id,1,'真实滚轮');
        console.log('slider',width,'perView',n,'next/prev/dot/Home/End/Arrow/wheel PASS');
      }
      for(const mode of ['none','icon','background','number']) {
        const id='ifc'+mode,s=await state(id),last=s.total-s.perView;
        const visual=await page.$eval(root(id),el=>({icon:!!el.querySelector('.sky-ifc-icon'),background:!!el.querySelector('.sky-ifc-card.is-bg'),number:!!el.querySelector('.sky-ifc-number')}));
        assert.deepEqual(visual,{icon:mode==='icon',background:mode==='background',number:mode==='number'},'真实视觉模式 '+mode);
        const gap=await page.$eval(root(id),el=>parseFloat(getComputedStyle(el.querySelector('.sky-slide')).paddingLeft)*2);
        assert.equal(gap,24,'infoboxcarousel gap '+mode);
        assert.equal(s.dots,last+1,'ifc 有效起点圆点数量 '+mode);
        await key(id,'End');await at(id,last,'ifc End '+mode);
        await page.click(root(id)+' [data-next]');await at(id,0,'ifc next '+mode);
        await page.click(root(id)+' [data-prev]');await at(id,last,'ifc prev '+mode);
        console.log('infoboxcarousel',width,mode,'gap',gap,'PASS');
      }
    }
    }
    await page.setViewport({width:375,height:1000});
    await page.goto(process.argv[2],{waitUntil:'load'});
      await page.evaluate(()=>document.addEventListener('click',e=>window.lastClick=e.target.outerHTML,true));
    await key('responsive','End');await at('responsive',5,'mobile End');
    await page.setViewport({width:1440,height:1000});
    await delay(500);
    await at('responsive',3,'resize End');
    await page.setViewport({width:768,height:1000});await delay(400);await at('responsive',4,'resize tablet End');
    await page.setViewport({width:375,height:1000});await delay(400);await at('responsive',5,'resize mobile End');
    console.log('responsive 375→1440→768→375 末页索引和圆点 PASS');
    await page.$eval(root('responsive'),el=>el.scrollIntoView());
    await page.screenshot({path:'/tmp/slider-compiled-mobile.png'});
    await page.setViewport({width:1100,height:1000});
    await page.$eval(root('responsive'),el=>el.style.width='600px');
    await key('responsive','Home');await at('responsive',0,'fixed desktop Home');
    await page.setViewport({width:1000,height:1000});await delay(400);
    await at('responsive',0,'fixed container breakpoint Home');
    await key('responsive','End');await at('responsive',4,'fixed container breakpoint End');
    console.log('fixed600 1100→1000 跨断点同步 PASS');
    }
    await page.setViewport({width:768,height:1000});
    await page.goto(process.argv[2],{waitUntil:'load'});
    const auto='auto';
    async function paused(label) {const a=await state(auto);await delay(700);const b=await state(auto);assert.ok(Math.abs(a.left-b.left)<2,label+' '+JSON.stringify({a,b}));}
    async function running(label) {const before=await state(auto);await page.waitForFunction((selector,left)=>Math.abs(document.querySelector(selector).querySelector('[data-viewport]').scrollLeft-left)>10,{timeout:2500},root(auto),before.left).catch(async e=>{throw new Error(label+' '+JSON.stringify(await page.$eval(root(auto),el=>({hover:el.matches(':hover'),focus:el.contains(document.activeElement),active:document.activeElement.outerHTML,autoplay:el.dataset.autoplay,left:el.querySelector('[data-viewport]').scrollLeft})))+' '+e.message);});console.log(label,'PASS');}
    await page.$eval(root(auto),el=>el.scrollIntoView());
    await page.hover(root(auto));await page.focus(root(auto));await delay(600);
    await paused('hover→focus 同时暂停');
    await page.mouse.move(-10,-10);await paused('仅离开 hover 仍 focus');
    await page.focus('#outside');await running('离开 focus 恢复');
    await page.focus(root(auto));await page.hover(root(auto));await delay(600);
    await paused('focus→hover 同时暂停');
    await page.$eval('#outside',el=>el.focus({preventScroll:true}));await paused('仅离开 focus 仍 hover');
    await page.mouse.move(-10,-10);await running('离开 hover 恢复');
    await page.emulateMediaFeatures([{name:'prefers-reduced-motion',value:'reduce'}]);await delay(600);await paused('reduced-motion 禁止自动运动');
    assert.deepEqual(errors,[],'浏览器控制台');
    console.log('focus/hover 双顺序组合及 reduced-motion PASS');
  } finally {await browser.close();}
})().catch(e=>{console.error(e.stack);process.exitCode=1;});
