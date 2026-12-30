const assert = require('node:assert/strict');
const puppeteer = require(process.env.GOWP_PUPPETEER_MODULE || '/home/sky/.dsh/profiles/desktop/node_modules/puppeteer-core');
(async()=>{
 const browser=await puppeteer.launch({executablePath:process.env.GOWP_CHROME||'/usr/bin/google-chrome',headless:true,args:['--no-sandbox']});
 try {
  const page=await browser.newPage(),errors=[];
  page.on('pageerror',e=>errors.push(e.message));
  const root=id=>`[data-slider="${id}"]`;
  await page.setViewport({width:1440,height:900});await page.goto(process.argv[2]);
  await page.waitForFunction(()=>[...document.querySelectorAll('[data-slider]')].every(el=>el.dataset.sliderBound));
  const geometry=await page.evaluate(()=>Object.fromEntries(['inside','outside','bottominside','dotonly'].map(id=>{
   const el=document.querySelector(`[data-slider="${id}"]`), dots=el.querySelector('.sky-slider-dots'),r=el.getBoundingClientRect(),d=dots.getBoundingClientRect(),cs=getComputedStyle(dots);
   return [id,{height:r.height,bottom:r.bottom-d.bottom,viewportBottom:el.querySelector('[data-viewport]').getBoundingClientRect().bottom-d.bottom,position:cs.position,bg:cs.backgroundColor,radius:cs.borderRadius,padding:cs.padding,center:Math.abs((r.left+r.right-d.left-d.right)/2)}];
  })));
  assert.equal(geometry.inside.height,600,'内部圆点不增加600px首屏高度');
  assert.equal(geometry.inside.bottom,15);assert.equal(geometry.inside.center,0);
  assert.equal(geometry.inside.bg,'rgb(255, 255, 255)');assert.equal(geometry.inside.padding,'7px 10px');assert.equal(geometry.inside.radius,'999px');
  assert.equal(geometry.outside.height,618,'默认外部圆点沿用10px间隔+8px尺寸');
  assert.equal(geometry.outside.position,'static');assert.equal(geometry.bottominside.position,'absolute');assert.equal(geometry.bottominside.viewportBottom,15,'内部进度条贴内容底部，不贴外部箭头栏');assert.equal(geometry.dotonly.height,600,'内部圆点没有空外部控制栏');
  assert.ok(await page.$eval(root('bottom'),el=>el.classList.contains('sky-slider-static')&&el.tabIndex===-1&&[...el.querySelectorAll('button,a,.sky-slider-controls')].every(n=>n.getClientRects().length===0)),'无溢出整组导航退出布局和焦点');
  await page.setViewport({width:390,height:900});
  await page.waitForFunction(()=>!document.querySelector('[data-slider="bottom"]').classList.contains('sky-slider-static'));
  assert.ok(await page.$eval(root('bottom'),el=>el.tabIndex===0&&el.querySelector('[data-next]').getClientRects().length>0&&el.querySelector('[data-progress]').getClientRects().length>0),'窄屏恢复底部箭头与进度条');
  assert.ok(await page.$eval(root('inside'),el=>[...el.querySelectorAll('.sky-slider-arrow')].every(n=>getComputedStyle(n).display==='none')&&el.querySelector('.sky-slider-dots').getClientRects().length>0),'可选手机隐藏箭头保留圆点');
  assert.ok(await page.$eval(root('nestedchild'),el=>getComputedStyle(el.querySelector('[data-next]')).display!=='none'&&getComputedStyle(el.querySelector('.sky-slider-dots')).position==='static'),'手机控件与内部圆点配置不串到嵌套实例');
  assert.equal(await page.$eval(root('bottominside'),el=>el.getBoundingClientRect().height),600,'手机隐藏底部箭头栏保留内部进度条且不留外部空白');
  await page.click(root('bottom')+' [data-next]');
  await page.waitForFunction(()=>{const el=document.querySelector('[data-slider="bottom"]'),vp=el.querySelector('[data-viewport]');return Math.abs(vp.scrollLeft-vp.clientWidth)<2;});
  assert.ok(await page.$eval(root('bottom'),el=>el.querySelector('[data-progress-fill]').style.width==='66.67%'),'重复初始化未导致双步跳转');
  await page.setViewport({width:1440,height:900});
  await page.waitForFunction(()=>document.querySelector('[data-slider="bottom"]').classList.contains('sky-slider-static'));
  assert.deepEqual(errors,[]);
  console.log('PASS 1440/390/1440，600px inside/outside、白胶囊、bottom/progress、无溢出导航隐藏/恢复、手机箭头、重复挂载');
 }finally{await browser.close();}
})().catch(e=>{console.error(e.stack);process.exitCode=1;});
