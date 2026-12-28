const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const vm = require('node:vm');

// 正式购物车只接收 Jet 片段。夹具提供 DOM 读写和冒泡，业务脚本通过真实的提交、交换与支付动作进入。
class Element {
 constructor(attrs={}) {
  this.attrs=attrs;
  this.dataset={};
  this.nodes={};
  this.parents={};
  this.events={};
  this.value='';
  this.childElementCount=0;
 }
 addEventListener(name,fn){ (this.events[name]??=[]).push(fn); }
 fire(name,target,extra={}){ for(const fn of this.events[name]||[])fn({target,...extra}); }
 getAttribute(k){return this.attrs[k]??null;}
 hasAttribute(k){return k in this.attrs;}
 setAttribute(k,v){this.attrs[k]=String(v);}
 removeAttribute(k){delete this.attrs[k];}
 matches(s){return this.selector===s;}
 closest(s){return this.parents[s]||null;}
 querySelectorAll(s){const v=this.nodes[s];return Array.isArray(v)?v:v?[v]:[];}
 querySelector(s){return this.querySelectorAll(s)[0]||null;}
 getClientRects(){return [{}];}
 after(){}
 append(input){this.nodes['input[name="'+input.name+'"]']=input;}
 replaceChildren(...children){this.options=children;this.value=children[0]?.value??'';}
}
class HTMLFormElement extends Element {}
class HTMLInputElement extends Element {}
class HTMLSelectElement extends Element {}
class HTMLTextAreaElement extends Element {}

function env() {
 const document=new Element(), actions=[], views={};
 document.createElement=()=>new Element();
 const window={document,WPSiteSession:{csrfToken:'ready'},WPSiteActions:{run:(form,key)=>actions.push({form,key})},
  crypto:{randomUUID:()=> 'generated-request'},WPSiteData:{register:(name,fn)=>{views[name]=fn;}},
  setTimeout:()=>1,clearTimeout(){},
  WBUI:{register(){},registerControl(){},scan(){},writeBase:{async readJSON(response){
   if(!response.headers.get('Content-Type')?.startsWith('application/json'))throw new Error('unexpected response');
   return response.json();
  }}}
 };
 const ctx=vm.createContext({window,document,Element,HTMLElement:Element,HTMLFormElement,HTMLInputElement,HTMLSelectElement,HTMLTextAreaElement,
  URLSearchParams,AbortController,Option:class {constructor(text,value){this.text=text;this.value=value;}}});
 for(const name of ['site-gift-payment','site-commerce'])vm.runInContext(fs.readFileSync(__dirname+'/'+name+'.js','utf8'),ctx);
 const root=new Element({'data-project-id':'shop'});
 document.nodes['[data-site-cart]']=[root];
 root.nodes['[name="requestId"]']=new Element();
 root.nodes['[data-cart-state]']=Object.assign(new Element(),{dataset:{cartCanCheckout:'true'}});
 function operation(op) {
  const form=new HTMLFormElement({'data-cart-operation':op});
  form.dataset.cartOperation=op;
  form.selector='form[data-cart-operation]';
  form.parents['[data-site-cart]']=root;
  form.nodes['[data-cart-result]']=new Element();
  const button=Object.assign(new Element(),{form,disabled:true});
  (root.nodes['[data-cart-submit]']??=[]).push(button);
  return {form,button};
 }
 function receipt(form,op) {
  const element=new Element({'role':'status','data-cart-receipt':op});
  element.selector='[role="status"][data-cart-receipt]';
  Object.assign(form.nodes['[data-cart-result]'],{firstElementChild:element,childElementCount:1});
  document.fire('write:success',form);
 }
 return {window,document,actions,root,operation,receipt,refresh:views.visitorSession};
}

test('Jet 行的服务端金额、库存与移除操作刷新时保持原样，不由客户端重建',()=>{
 const e=env(),row=new Element(),remove=e.operation('quantity');
 row.textContent='茶 <春> · CNY 9.87 · 已下架';
 e.root.nodes['[data-cart-line-id]']=[row];
 e.refresh();e.refresh();
 assert.equal(row.textContent,'茶 <春> · CNY 9.87 · 已下架');
 assert.deepEqual(e.root.querySelectorAll('[data-cart-line-id]'),[row]);
 assert.equal(remove.button.disabled,false);
});

test('会话与购买片段均到达后才能提交，重新扫描不轮换请求号',()=>{
 const e=env(),{form,button}=e.operation('add'),key=e.root.nodes['[name="requestId"]'];
 e.window.WPSiteSession=null;e.refresh();
 assert.equal(button.disabled,true);assert.equal(key.value,'');
 e.window.WPSiteSession={csrfToken:'ready'};e.refresh();
 assert.equal(button.disabled,true);assert.equal(key.value,'generated-request');
 key.value='existing';form.nodes['[data-purchase-facts]']=new Element();e.refresh();
 assert.equal(button.disabled,false);assert.equal(key.value,'existing');
});

test('数量回执只确认本表单已送出的值，Jet 换行保留新草稿，移除后不再回填',()=>{
 const e=env(),{form}=e.operation('quantity'),remove=e.operation('quantity');
 function swap(){
  const input=new HTMLInputElement(),row=new Element();
  row.dataset.cartLineId='sku';
  e.root.nodes['[data-cart-line-id]']=[row];
  row.nodes['.sky-cart-qty-input']=form.nodes['.sky-cart-qty-input']=input;
  input.parents['[data-site-cart]']=e.root;
  form.parents['[data-cart-line-id]']=input.parents['[data-cart-line-id]']=row;
  input.selector='.sky-cart-qty-input';input.form=form;
  e.refresh();
  return input;
 }
 let input=swap();
 input.value='3';e.document.fire('input',input);e.document.fire('submit',form);
 input.value='4';e.document.fire('input',input);
 e.receipt(remove.form,'quantity');e.receipt(form,'quantity');
 assert.ok(input.hasAttribute('data-cart-dirty'));
 input=swap();assert.equal(input.value,'4');
 e.document.fire('submit',form);e.receipt(form,'quantity');
 assert.ok(!input.hasAttribute('data-cart-dirty'));
 input.value='5';e.document.fire('input',input);
 e.root.nodes['[data-cart-line-id]']=[];e.refresh();
 assert.equal(swap().value,'');
});

test('仅本表单的新鲜 Jet 回执可完成结算，只刷新同一工程的购物车',()=>{
 const e=env(),{form}=e.operation('checkout'),fields=new Element(),seen=[];
 form.nodes['[data-component-part="checkout"]']=fields;
 e.document.nodes['button[data-cart-refresh]']=['shop','shop','other'].map((project,index)=>{
  const target=new Element(),button=new Element();
  target.parents['[data-site-cart]']=new Element({'data-project-id':project});
  button.dataset.readTarget='#cart-'+index;
  e.document.nodes[button.dataset.readTarget]=target;
  button.click=()=>seen.push(index);
  return button;
 });
 e.document.fire('write:success',form); e.receipt(form,'quantity');
 assert.equal(e.actions.length,0);
 e.receipt(form,'checkout');e.document.fire('write:success',form);
 assert.ok(fields.hidden&&fields.disabled);
 assert.deepEqual(e.actions,[{form,key:'success'}]);assert.deepEqual(seen,[0,1]);
});

test('模拟预览不生成请求号、不激活真实读取、不执行成功动作',()=>{
 const e=env(),reader=new Element(),sample=new Element(),{form}=e.operation('checkout');
 reader.nodes['[data-cart-preview]']=sample;sample.setAttribute('hidden','');
 e.root.nodes['[data-cart-read]']=e.document.nodes['[data-cart-read], [data-purchase-options]']=[reader];
 e.window.WPSitePreview={active:true};e.refresh();e.receipt(form,'checkout');
 assert.equal(e.root.nodes['[name="requestId"]'].value,'');assert.equal(e.actions.length,0);
 assert.equal(reader.dataset.readTrigger,undefined);assert.ok(!sample.hasAttribute('hidden'));
});

function checkoutFixture(gift=false) {
 const e=env(),{form,button}=e.operation('checkout'),requests=[];
 const select=new HTMLSelectElement(),holder=new Element(),fields=new Element(),status=new Element();
 const start=new Element(),submitter=new Element({'data-cart-checkout-quote':''});
 holder.nodes['select[name="paymentMethod"]']=select;
 if(gift)holder.dataset.giftPay='礼品卡';
 fields.nodes['[data-payment-choice]']=holder;
 form.nodes['[data-component-part="checkout"]']=fields;
 form.nodes['[data-write-status]']=status;
 form.nodes['[name="paymentMethod"]']=select;
 form.nodes['[name="quoteToken"]']=new Element();
 form.nodes['[name="country"]']=Object.assign(new HTMLSelectElement(),{value:'CN'});
 button.setAttribute('data-cart-order','');start.form=form;
 start.parents['[data-cart-payment-start]']=start;
 e.root.nodes['[data-cart-payment-start]']=start;
 e.root.nodes['form[data-cart-operation="checkout"]']=form;
 e.window.fetch=(url,init)=>new Promise((resolve,reject)=>requests.push({url,init,resolve,reject}));
 function host(){
  const reader=new Element();
  reader.selector='[data-checkout-quote-result]';reader.parents.form=form;
  reader.cloneNode=host;
  reader.replaceWith=next=>{form.nodes['[data-checkout-quote-result]']=next;};
  return reader;
 }
 form.nodes['[data-checkout-quote-result]']=host();
 function quote(){
  e.document.fire('submit',form,{submitter});
  const reader=form.nodes['[data-checkout-quote-result]'];
  reader.nodes['[data-checkout-quote-token]']=Object.assign(new Element(),{dataset:{
   checkoutQuoteToken:'signed',quoteCurrency:'CNY',quoteTotal:'2468',quoteExpiresUnix:String(Math.ceil(Date.now()/1000)+180)
  }});
  e.document.fire('wb:content-ready',reader,{detail:{el:reader}});
 }
 form.nodes['button[data-cart-checkout-quote]']=submitter;
 form.requestSubmit=quote;
 function change(){quote();e.document.fire('click',start);}
 function blocked(){
  let prevented=false,stopped=false;
  form.fire('submit',form,{preventDefault(){prevented=true;},stopImmediatePropagation(){stopped=true;}});
  assert.ok(stopped&&prevented&&button.disabled);
 }
 e.refresh();assert.equal(requests.length,0);change();
 return {requests,status,select,change,refresh:e.refresh,blocked,button};
}
const bank={code:'bacs',title:'银行转账',description:'',driver:'',icon_url:'',action_mode:''};
function methods(data,code=200) {return {code,message:'操作成功',data};}
function reply(payload,status=200,type='application/json; charset=utf-8') {
 return {ok:status===200,status,headers:{get:()=>type},json:async()=>payload};
}
test('支付方式只接受当前请求的有效信封，切换区域后丢弃旧请求的错误',async()=>{
 const c=checkoutFixture();
 assert.equal(c.requests[0].url,'/api/site/checkout/payment-methods?project=shop&currency=CNY&amount=2468&country=CN');
 assert.equal(c.requests[0].init.cache,'no-store');
 c.blocked();
 c.change();
 assert.equal(c.requests[0].init.signal.aborted,true);
 c.requests[1].resolve(reply(methods([bank])));
 await new Promise(setImmediate);
 c.requests[0].reject(new Error('旧请求超时'));
 await new Promise(setImmediate);
 assert.equal(c.select.value,'bacs');
 assert.equal(c.select.options[0].text,'银行转账');
 assert.equal(c.select.disabled,false);
 assert.equal(c.status.hidden,true);
});
test('支付方式响应异常时清空旧选择并阻止结账，重新加载成功才恢复',async()=>{
 const c=checkoutFixture();
 for(const response of [
  reply(methods([bank]),503),reply(methods([bank]),200,'text/html'),reply(null),
  reply({data:[bank]}),reply(methods([bank],401)),reply({code:200,data:[bank]}),
  reply(methods(null)),reply(methods([bank,{...bank,code:1}])),
  reply(methods([{...bank,sdk_params:{shield_script_url:123}}]))
 ]){
  c.requests.at(-1).resolve(reply(methods([bank])));
  await new Promise(setImmediate);
  assert.equal(c.select.value,'bacs');
  assert.equal(c.status.hidden,true);
  c.change();
  assert.equal(c.select.value,'');
  c.requests.at(-1).resolve(response);
  await new Promise(setImmediate);
  c.refresh();
  assert.equal(c.select.options.length,0);
  assert.equal(c.select.disabled,true);
  assert.equal(c.status.hidden,false);
  assert.equal(c.status.textContent,'支付方式加载失败，请稍后重试。');
  c.blocked();
  c.change();
 }
 c.requests.at(-1).resolve(reply(methods([])));
 await new Promise(setImmediate);
 assert.equal(c.status.textContent,'当前暂无可用支付方式。');
 c.blocked();
});

test('选卡只附加到启用储值的结算实例', () => {
 const window={};
 vm.runInNewContext(fs.readFileSync(__dirname+'/site-gift-payment.js','utf8'),{window});
 const enabled=new URLSearchParams();
 const title=window.extendPaymentMethods({dataset:{giftPay:'礼品卡'}},enabled);
 assert.equal(enabled.get('giftCard'),'true');
 assert.equal(title({driver:'giftcard',title:'储值',code:'abcdefgh'}),'礼品卡 · 储值 · cdefgh');
 assert.equal(title({driver:'manual',title:'汇款',code:'bacs'}),'汇款');
 const other=new URLSearchParams();
 assert.equal(window.extendPaymentMethods({dataset:{}},other),undefined);
 assert.equal(other.toString(),'');
});

test('选择储值渠道须在报价完成后点击发起，渠道确认后才能提交',async()=>{
 const c=checkoutFixture(true);
 assert.match(c.requests[0].url,/giftCard=true/);
 c.blocked();
 c.requests[0].resolve(reply(methods([{...bank,driver:'giftcard',title:'储值',code:'value123456'}])));
 await new Promise(setImmediate);
 assert.equal(c.select.options[0].text,'礼品卡 · 储值 · 123456');
 assert.equal(c.button.disabled,false);
});

test('更新与移除各自触发刷新，移除回执不能确认更新表单的数量',()=>{
 const e=env(),update=e.operation('quantity'),remove=e.operation('quantity');
 const input=new HTMLInputElement({'data-cart-dirty':''}),refresh=new Element();
 input.value='2';
 update.form.nodes['.sky-cart-qty-input']=input;
 refresh.dataset.readTarget='#cart';
 e.document.nodes['#cart']=e.root;
 e.document.nodes['button[data-cart-refresh]']=[refresh];
 let reads=0;
 refresh.click=()=>reads++;
 e.refresh();
 for(const {form,button} of [remove,update]){
  assert.equal(button.disabled,false);
  e.document.fire('submit',form);
  e.receipt(form,'quantity');
  e.document.fire('write:success',form);
  assert.equal(input.hasAttribute('data-cart-dirty'),form===remove.form);
  assert.equal(reads,form===remove.form?1:2);
 }
});

test('重试支付方式遇到网络错误时不可沿用上次已确认的渠道',async()=>{
 const c=checkoutFixture();
 c.requests[0].resolve(reply(methods([bank])));
 await new Promise(setImmediate);
 assert.equal(c.select.value,'bacs');
 assert.equal(c.button.disabled,false);
 c.change();
 c.requests[1].reject(new Error('请求超时'));
 await new Promise(setImmediate);
 c.refresh();
 assert.equal(c.select.options.length,0);
 assert.equal(c.select.disabled,true);
 assert.equal(c.status.hidden,false);
 c.blocked();
});
