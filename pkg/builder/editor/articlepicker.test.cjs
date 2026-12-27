const {test}=require('node:test');
const assert=require('node:assert/strict');
const fs=require('node:fs');
const {stripTypeScriptTypes}=require('node:module');
const puppeteer=require(process.env.GOWP_PUPPETEER_MODULE || '/home/sky/.dsh/profiles/desktop/node_modules/puppeteer-core');
// 同时装入编辑器实际的词典读取与命名参数格式化逻辑。
const source=['i18n','methods/controls/listpicker'].map(file =>
 stripTypeScriptTypes(fs.readFileSync(__dirname+'/src/js/editor/'+file+'.ts','utf8')
  .replace(/^import .*;$/gm,'').replace(/^export function /gm,'function '))
).join('\n');
test('文章选择器回填、输入代次、错误和失效面板互不串写',async()=>{
 const browser=await puppeteer.launch({executablePath:process.env.GOWP_CHROME || '/usr/bin/google-chrome',headless:true,args:['--no-sandbox']});
 try {
  const page=await browser.newPage();await page.setContent('<main></main>');
  await page.evaluate(source+`
   window.__mount=function(value,kind="articlepicker"){
    document.querySelector('main').textContent='';
    const pending=[], timers=[], commits=[];
    const node={id:'articles',props:{pickedIds:value}}, doc={root:[node]}, panel=document.querySelector('main');
    const self={doc,selectedId:node.id,findNode:id=>self.doc.root.find(n=>n.id===id)};
    window.get=(ctx)=>ctx.node.props.pickedIds;
    window.commit=(ctx,path,value)=>{commits.push(value);ctx.node.props.pickedIds=value;};
    const search=query=>new Promise((resolve,reject)=>pending.push({query,resolve,reject}));
    window.getHost=()=>({searchArticles:search,searchProducts:search});
    window.setTimeout=cb=>{timers.push(cb);return timers.length;};window.clearTimeout=id=>{timers[id-1]=null;};
    window.__test={pending,timers,commits,node,self,panel};listPickerControl({node,self,panel},kind,'props.pickedIds');
   };
  `);
  const mount=async()=>{await page.evaluate(()=>window.__mount('picked-id'));assert.equal(await page.evaluate(()=>window.__test.pending.length),1);await page.focus('.wb-ap input[type=search]');};
  const resolve=(idx,rows)=>page.evaluate(({idx,rows})=>{window.__test.pending[idx].resolve(rows);}, {idx,rows});
  const titles=()=>page.$$eval('.wb-ap-title',e=>e.map(e=>e.textContent));
  const input=(value)=>page.$eval('.wb-ap input[type=search]',(e,value)=>{e.value=value;e.dispatchEvent(new Event('input'));},value);
  await mount();await resolve(1,[{id:'default-id',title:'默认候选'}]);await resolve(0,[{id:'picked-id',title:'回填标题'}]);assert.deepEqual(await titles(),['回填标题']);
  await input('old');await page.evaluate(()=>window.__test.timers.shift()());
  await input('latest');await resolve(2,[{id:'old-id',title:'旧结果'}]);assert.equal(await page.$eval('.wb-ap-hits',e=>e.textContent.includes('旧结果')),false,'防抖期间已作废旧请求');
  await page.evaluate(()=>window.__test.timers.shift()());await resolve(3,[{id:'new-id',title:'新结果'}]);assert.equal(await page.$eval('.wb-ap-hit-title',e=>e.textContent),'新结果');
  await input('error');await page.evaluate(()=>window.__test.timers.shift()());await page.evaluate(()=>window.__test.pending[4].reject(new Error('搜索暂时失败')));assert.equal(await page.$eval('.wb-ap-status',e=>e.textContent),'搜索暂时失败');assert.equal(await page.$$('.wb-ap-hit').then(e=>e.length),0);assert.deepEqual(await titles(),['回填标题']);
  for(const kind of ['detached','document','same-id']) {
   await mount();await resolve(1,[{id:'candidate',title:'候选'}]);
   await page.evaluate(kind=>{const t=window.__test;t.old=t.panel.querySelector('.wb-ap-hit');if(kind==='detached')t.panel.textContent='';if(kind==='document')t.self.doc={root:[structuredClone(t.node)]};if(kind==='same-id')t.self.doc.root=[structuredClone(t.node)];},kind);
   await resolve(0,[{id:'picked-id',title:'过期回填'}]);await page.evaluate(()=>window.__test.old.click());assert.deepEqual(await page.evaluate(()=>window.__test.commits),[],kind+' 不得写文档');
  }
  await page.evaluate(()=>window.__mount(Array.from({length:49},(_,i)=>'p'+i).join(','),'productpicker'));
  await page.focus('.wb-ap input[type=search]');await resolve(0,[{id:'p0',name:'商品回填',sku:'X-00',slug:'no-show'}]);
  await resolve(1,[{id:'p49',name:'最后一件',sku:''},{id:'p50',name:'超过上限',sku:'XX-50'}]);
  assert.equal((await titles())[0],'商品回填');
  assert.deepEqual(await page.$$eval('.wb-ap-slug',els=>els.map(el=>el.textContent)),['X-00']);
  assert.deepEqual(await page.$$eval('.wb-ap-hit-slug',els=>els.map(el=>el.textContent)),['XX-50']);
  await page.click('.wb-ap-hit');
  assert.equal((await titles()).length,50);
  assert.equal(await page.$eval('.wb-ap-hit:last-child',el=>el.disabled),true);
  assert.equal(await page.evaluate(()=>window.__test.commits.length),1);
 } finally {await browser.close();}
});
