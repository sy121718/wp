const assert = require('node:assert/strict');
const fs = require('node:fs');
const puppeteer = require(process.env.GOWP_PUPPETEER_MODULE || '/home/sky/.dsh/profiles/desktop/node_modules/puppeteer-core');
(async () => {
 const browser = await puppeteer.launch({executablePath:process.env.GOWP_CHROME || '/usr/bin/google-chrome',headless:true,args:['--no-sandbox','--disable-gpu']});
 const out=process.env.GOWP_HEADING_SCREENSHOTS || '/tmp/gowp-heading-polish';fs.mkdirSync(out,{recursive:true});
 const page=await browser.newPage(),base=process.argv[2],errors=[],failures=[],records=[];
 page.on('pageerror',e=>errors.push(e.message));page.on('console',m=>{if(m.type()==='error')errors.push(m.text());});page.on('requestfailed',r=>errors.push(r.url()+': '+r.failure()?.errorText));page.on('response',r=>{if(r.status()>=400)errors.push(r.status()+' '+r.url());});
 try {
  const manifest=await (await fetch(base+'/manifest')).json();manifest.sort((a,b)=>(a.name+a.mode).localeCompare(b.name+b.mode));
  for(const width of [1440,768,375])for(const sample of manifest){
   await page.setViewport({width,height:900,isMobile:width===375,hasTouch:width===375});const key=sample.name+'-'+sample.mode;
   const response=await page.goto(base+'/'+key);assert.equal(response.status(),200);
   await page.evaluate(()=>Promise.all(document.getAnimations().map(a=>a.finished.catch(()=>{}))));
   const s=await page.evaluate(()=>{
    const rect=r=>({left:r.left,top:r.top,right:r.right,bottom:r.bottom,width:r.width,height:r.height});
    const metrics=e=>{const range=document.createRange();range.selectNodeContents(e);const c=getComputedStyle(e);return {text:e.textContent,rect:rect(e.getBoundingClientRect()),range:[...range.getClientRects()].filter(r=>r.width>0).map(rect),scroll:e.scrollWidth,client:e.clientWidth,height:e.clientHeight,scrollHeight:e.scrollHeight,style:{wrap:c.overflowWrap,overflow:c.overflow,grid:c.gridArea,font:c.fontSize,weight:c.fontWeight,color:c.color,gap:c.rowGap,whiteSpace:c.whiteSpace,clamp:c.webkitLineClamp}};};
    return {page:document.documentElement.scrollWidth,viewport:innerWidth,roots:[...document.querySelectorAll('.sky-c-heading0,.sky-c-heading1')].map(e=>({root:metrics(e),main:metrics(e.querySelector('.sky-heading-main')||e),sub:e.querySelector('.sky-heading-sub')?metrics(e.querySelector('.sky-heading-sub')):null})),open:!!document.querySelector('dialog[open],details[open]')};
   });records.push({width,key,...s});
   const check=(ok,reason)=>{if(!ok)failures.push({width,key,reason});};
   check(s.page<=width+1,'页面横溢 '+s.page);
   for(let i=0;i<s.roots.length;i++){
    const node=s.roots[i],props=sample.props[i];check(node.main.text===props.text,'主文本完整');if(node.sub)check(node.sub.text===props.subtitle,'副文本完整');
    check(node.root.rect.right<=width+1,'组件边界');
    if(sample.name!=='clamp')for(const part of [node.main,node.sub].filter(Boolean)){
     check(part.range.every(r=>r.left>=node.root.rect.left-1&&r.right<=node.root.rect.right+1),'文字Range越界');check(part.style.overflow!=='hidden','不得隐藏长词');
    }
    if(node.sub){const a=node.main.rect,b=node.sub.rect;check(Math.min(a.right,b.right)-Math.max(a.left,b.left)<=0.5||Math.min(a.bottom,b.bottom)-Math.max(a.top,b.top)<=0.5,'主副标题重叠');}
   }
   if(sample.name==='scoped'){
    const [a,b]=s.roots;check(a.sub.style.color!==b.sub.style.color,'副标题颜色串扰');check(a.sub.style.font!==b.sub.style.font,'副标题字号串扰');check(a.sub.style.weight!==b.sub.style.weight,'副标题字重串扰');check(a.root.style.gap!==b.root.style.gap,'副标题间距串扰');check(b.sub.style.color==='rgb(255, 0, 0)'&&b.sub.style.font==='32px'&&b.sub.style.weight==='700'&&b.root.style.gap==='40px','显式副标题配置有效');
   }
   if(sample.name==='clamp'){const a=s.roots[0].root;check(a.style.clamp==='2'&&a.style.overflow==='hidden','显式裁切保持');if(width===375)check(a.scrollHeight>a.height,'两行真实裁切');}
   if(sample.name==='normal'){
    check(await page.$eval('#heading-anchor',e=>e.tagName)==='H1','语义与锚点');
    const before={url:page.url(),open:s.open};const hit=await page.$eval('#heading-anchor',e=>{const r=e.getBoundingClientRect();return document.elementFromPoint(r.left+10,r.top+10)?.closest('#heading-anchor')?.id;});check(hit==='heading-anchor','初始鼠标命中');
    if(width===375)await page.tap('#heading-anchor');else await page.click('#heading-anchor');await page.keyboard.press('Tab');await page.keyboard.press('Enter');
    const after=await page.evaluate(()=>({url:location.href,open:!!document.querySelector('dialog[open],details[open]')}));check(before.url===after.url&&before.open===after.open,'静态标题原生输入不导航');records.push({width,key,input:{before,after,hit,touch:width===375}});
   }
   if(sample.mode==='publish'&&['normal','word','subword','clamp','scoped','highlight','words','grid-top-left-short','grid-middle-left-long','grid-bottom-right-long'].includes(sample.name))await page.screenshot({path:out+'/'+key+'-'+width+'.png'});
  }
  assert.deepEqual(errors,[],'console/network');console.log('NETWORK-ERRORS []');console.log('CASES '+records.filter(r=>r.roots).length);console.log('FAILURES '+JSON.stringify(failures));assert.deepEqual(failures,[]);console.log('HEADING-POLISH-OK');
 } finally {fs.writeFileSync(out+'/records.json',JSON.stringify(records,null,2));fs.writeFileSync(out+'/failures.json',JSON.stringify(failures,null,2));await browser.close();}
})().catch(e=>{console.error(e);process.exitCode=1;});
