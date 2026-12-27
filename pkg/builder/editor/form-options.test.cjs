const {test}=require('node:test');
const assert=require('node:assert/strict');
const fs=require('node:fs');
const {stripTypeScriptTypes}=require('node:module');
const puppeteer=require(process.env.GOWP_PUPPETEER_MODULE||'puppeteer');
// 同时装入编辑器实际的词典读取与命名参数格式化逻辑。
const source=['i18n','methods/controls/structured'].map(file =>
 stripTypeScriptTypes(fs.readFileSync(__dirname+'/src/js/editor/'+file+'.ts','utf8')
  .replace(/^import .*;$/gm,'').replace(/^export function /gm,'function '))
).join('\n');
test('表单对象选项、引用、历史及失效面板',async()=>{
 const browser=await puppeteer.launch({executablePath:process.env.GOWP_CHROME||puppeteer.executablePath(),headless:true,args:['--no-sandbox']});
 try{
  const page=await browser.newPage();const errors=[];page.on('pageerror',e=>errors.push(e.message));await page.setContent('<main></main>');
  await page.evaluate(source+`
   window.clone=structuredClone;
   window.heading=(ctx,text)=>{};
   window.get=(ctx,path)=>path.split('.').reduce((v,k)=>v?.[k],ctx.self.findNode(ctx.node.id));
   window.field=()=>{};window.checkbox=()=>{};
   window.commit=(ctx,path,value)=>{const s=ctx.self;s.undoStack.push(JSON.stringify(s.doc));s.redoStack=[];s.doc=structuredClone(s.doc);s.findNode(ctx.node.id).props=value;};
   window.__mount=()=>{const panel=document.querySelector('main');panel.textContent='';const node={id:'form',props:{fields:[{type:'select',name:'city',label:'城市',value:'sh',options:[{value:'bj',label:'北京'},{value:'sh',label:'上海'}]},{type:'text',name:'extra',label:'补充',showIfField:'city',showIfValue:'sh'},{type:'radio',name:'size',label:'尺寸',value:'s',options:[{value:'s',label:'小'},{value:'l',label:'大'}]}]}};const s={doc:{root:[node]},selectedId:'form',undoStack:[],redoStack:[],findNode(id){return this.doc.root.find(n=>n.id===id)},feedback:{fail(scope,reason){this[scope]=reason},clear(scope){delete this[scope]}},syncInspector(){panel.textContent='';formPanel({panel,node:this.findNode('form'),self:this})}};s.syncInspector();window.__test=s;};
  `);
  const mount=()=>page.evaluate(()=>window.__mount());
  const fields=()=>page.evaluate(()=>structuredClone(window.__test.findNode('form').props.fields));
  const edit=async(label,value)=>{await page.$eval('[aria-label="'+label+'"]',(e,v)=>{e.value=v;e.dispatchEvent(new Event('change'));},value)};
  const click=async(label)=>{const h=await page.evaluateHandle(label=>[...document.querySelectorAll('button')].find(e=>e.textContent===label||e.getAttribute('aria-label')===label),label);assert.ok(h.asElement(),label);await h.asElement().evaluate(e=>e.click());};
  await mount();assert.equal(await page.$$eval('[aria-label="第1字段第1选项提交值"]',els=>els.length),1,'正式对象应有独立提交值控件');
  const original=await fields();await edit('第1字段第2选项标签','上海新区');let next=await fields();assert.equal(next[0].options[1].value,'sh');assert.equal(next[0].value,'sh');assert.equal(next[1].showIfValue,'sh');assert.deepEqual(next[2],original[2]);
  await edit('第1字段第2选项提交值','sha');next=await fields();assert.equal(next[0].options[1].value,'sha');assert.equal(next[0].value,'sha');assert.equal(next[1].showIfValue,'sha');
  let before=JSON.stringify(next),history=await page.evaluate(()=>window.__test.undoStack.length);await edit('第1字段第2选项提交值','bj');assert.equal(JSON.stringify(await fields()),before);assert.equal(await page.evaluate(()=>window.__test.undoStack.length),history);assert.match(await page.evaluate(()=>window.__test.feedback.field),/重复/);assert.match(await page.$eval('main [role=alert]',e=>e.textContent),/重复/);
  await click('删除第1字段第2选项');assert.equal(JSON.stringify(await fields()),before);assert.equal(await page.evaluate(()=>window.__test.undoStack.length),history);assert.match(await page.evaluate(()=>window.__test.feedback.field),/引用/);assert.match(await page.$eval('main [role=alert]',e=>e.textContent),/引用/);
  await edit('第1字段默认值','bj');await click('删除第1字段第2选项');assert.equal((await fields())[0].options.length,2,'条件引用仍阻止删除');
  await page.evaluate(()=>{window.__test.findNode('form').props.fields[1].showIfValue='bj';window.__test.syncInspector()});await click('删除第1字段第2选项');assert.equal((await fields())[0].options.length,1);await click('删除第1字段第1选项');assert.equal((await fields())[0].options.length,1);
  await click('+ 添加第1字段选项');next=await fields();assert.equal(typeof next[0].options[1],'object');assert.ok(next[0].options[1].value);await click('上移第1字段第2选项');assert.equal((await fields())[0].options[0].value,next[0].options[1].value);
  for(const kind of ['detached','document','same-id','selection','locked']){await mount();await page.evaluate(kind=>{const s=window.__test;s.old=document.querySelector('[aria-label="第1字段第1选项标签"]');if(kind==='detached')s.old.closest('.wb-form-field').remove();if(kind==='document')s.doc=structuredClone(s.doc);if(kind==='same-id')s.doc.root=[structuredClone(s.doc.root[0])];if(kind==='selection')s.selectedId='other';if(kind==='locked')s.doc.root[0].locked=true;},kind);const prior=await fields();await page.evaluate(()=>{const e=window.__test.old;e.value='迟到';e.dispatchEvent(new Event('change'))});assert.deepEqual(await fields(),prior,kind);assert.equal(await page.evaluate(()=>window.__test.undoStack.length),0,kind+' 无历史')}
  await mount();await edit('第1字段第2选项标签','连续标签');await edit('第1字段第2选项提交值','new');await click('上移第1字段第2选项');assert.equal((await fields())[0].options[0].label,'连续标签');assert.equal((await fields())[0].value,'new');assert.equal(await page.evaluate(()=>window.__test.undoStack.length),3);
  await page.evaluate(()=>{const s=window.__test;s.redoStack.push(JSON.stringify(s.doc));s.doc=JSON.parse(s.undoStack.pop());s.syncInspector()});assert.equal((await fields())[0].options[0].value,'bj');await edit('第1字段第1选项标签','撤销后继续');assert.equal((await fields())[0].options[0].label,'撤销后继续');assert.equal((await fields())[0].options[1].value,'new');assert.deepEqual(errors,[]);
 }finally{await browser.close();}
});
