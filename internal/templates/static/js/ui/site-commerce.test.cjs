const test=require('node:test');
const assert=require('node:assert/strict');
const fs=require('node:fs');
const vm=require('node:vm');
// vm 沙箱没有浏览器全局。业务代码用 instanceof 收窄事件目标，浏览器里这些
// 构造函数恒存在；桩必须提供同名构造函数并让表单桩继承它，否则脚本一进
// 处理器就 ReferenceError —— 那是夹具失真，不是行为回归。
class Element {}
class HTMLFormElement extends Element {}
function formNode(attrs={}) { return Object.setPrototypeOf(node(attrs), HTMLFormElement.prototype); }
function node(attrs={}) {
 const values={...attrs},classes=new Set();
 return {value:'',textContent:'',hidden:false,disabled:false,classes,
 getAttribute:k=>values[k]??null,setAttribute:(k,v)=>{values[k]=String(v);},hasAttribute:k=>k in values,removeAttribute:k=>{delete values[k];},
 classList:{toggle:(k,on)=>on?classes.add(k):classes.delete(k)}};
}
function row() {
 const r=node(),parts=new Map();
 for(const s of ['[data-cart-name]','[data-cart-variant]','[data-cart-unit]','[data-cart-line]','[data-cart-stock]','.sky-cart-qty-input','[data-cart-update]'])parts.set(s,node());
 r.ids=[node(),node()];r.querySelectorAll=s=>s==='[name="variantId"]'?r.ids:[];
 r.querySelector=s=>parts.get(s)||null;r.parts=parts;return r;
}
function env() {
 const views={},previews={},events={},actions=[],refreshed=[],scans=[];
 const document={activeElement:null,addEventListener:(name,fn)=>{events[name]=fn;},querySelectorAll:()=>[],dispatchEvent:e=>scans.push(e)};
 const window={document,WPSiteSession:{csrfToken:'ready'},WPSiteActions:{run:(form,key)=>actions.push({form,key})},crypto:{randomUUID:()=> 'generated-request'},WPSiteData:{register:(name,fn)=>{views[name]=fn;},registerPreview:(name,fn)=>{previews[name]=fn;},refresh:r=>refreshed.push(r)}};
 vm.runInNewContext(fs.readFileSync(__dirname+'/site-commerce.js','utf8'),{window,Element,HTMLFormElement,CustomEvent:class {constructor(type,init){this.type=type;this.detail=init.detail;}}});
 return {window,views,previews,events,actions,document,refreshed,scans};
}
function cartRoot() {
 const rows=[],host={querySelectorAll:()=>rows.slice(),appendChild(r){rows.push(r);r.remove=()=>rows.splice(rows.indexOf(r),1);}},parts=new Map();
 for(const s of ['[data-cart-empty]','[data-cart-discount-wrap]','[data-cart-discount]','[data-cart-freeship]','[data-cart-total-wrap], [data-cart-clear], [data-cart-checkout]','[data-cart-total]','[data-site-status]'])parts.set(s,node());
 parts.set('[data-cart-items]',host);parts.set('template[data-cart-row]',{content:{firstElementChild:{cloneNode:()=>row()}}});
 const root=node({'data-label-off-shelf':'已下架','data-label-out':'缺货','data-label-low':'仅剩 %d 件','data-label-in':'充足','data-label-unknown':'结算时确认'});
 root.querySelector=s=>parts.get(s)||null;root.querySelectorAll=s=>parts.has(s)?[parts.get(s)]:[];
 return {root,rows,parts};
}
function item(extra={}){return {variantId:'v1',productId:'p1',sku:'SKU',productName:'茶 <春>',variantLabel:'红色',unitPrice:1234,lineTotal:2468,quantity:2,available:null,maxQuantity:99,missing:false,...extra};}
function snapshot(items=[], total=0, extra={}) {return {items,total,currency:'CNY',lineCount:items.length,itemCount:items.reduce((n,row)=>row.missing?n:n+row.quantity,0),empty:items.length===0,...extra};}
test('快照只展示服务端金额库存；每行两份独立表单仅在新行插入时认领',()=>{
 const e=env(),c=cartRoot();
 e.views.cart(c.root,snapshot([item()],987));
 assert.equal(c.parts.get('[data-cart-total]').textContent,'CNY 9.87');
 assert.equal(c.parts.get('[data-cart-discount-wrap]').hidden,true);
 assert.equal(c.parts.get('[data-cart-freeship]').hidden,true);
 e.views.cart(c.root,snapshot([item()],2468,{ruleDiscount:500,payableTotal:1968,freeShipping:true}));
 assert.equal(c.parts.get('[data-cart-discount-wrap]').hidden,false);
 assert.equal(c.parts.get('[data-cart-discount]').textContent,'-CNY 5.00');
 assert.equal(c.parts.get('[data-cart-freeship]').hidden,false);
 assert.equal(c.parts.get('[data-cart-total]').textContent,'CNY 19.68');
 e.views.cart(c.root,snapshot([item()],987));
 assert.equal(c.rows[0].parts.get('[data-cart-line]').textContent,'CNY 24.68');
 assert.equal(c.rows[0].parts.get('[data-cart-name]').textContent,'茶 <春>');
 assert.equal(c.rows[0].parts.get('[data-cart-stock]').textContent,'结算时确认');
 assert.deepEqual(c.rows[0].ids.map(i=>i.value),['v1','v1']);
 e.views.cart(c.root,snapshot([item({available:0,maxQuantity:0})],987));
 assert.equal(c.rows.length,1);assert.equal(c.rows[0].parts.get('[data-cart-stock]').textContent,'缺货');
 assert.equal(c.rows[0].parts.get('.sky-cart-qty-input').max,'0');assert.equal(e.scans.length,1);assert.equal(e.scans[0].detail.el,c.rows[0]);
});
test('刷新保留正在编辑的数量，下架商品还能移除，空车移除对应行',()=>{
 const e=env(),c=cartRoot();e.views.cart(c.root,snapshot([item()],2468));
 const input=c.rows[0].parts.get('.sky-cart-qty-input');input.value='7';e.document.activeElement=input;
 e.views.cart(c.root,snapshot([item({available:1})],2468));assert.equal(input.value,'7');
 e.document.activeElement=null;e.views.cart(c.root,snapshot([item({missing:true})],0));
 assert.equal(input.disabled,true);assert.equal(c.rows[0].parts.get('[data-cart-update]').hidden,true);
 e.views.cart(c.root,snapshot([],0));assert.equal(c.rows.length,0);assert.equal(c.parts.get('[data-cart-empty]').hidden,false);
});
test('令牌就绪后才能提交，重新读取不轮换正在使用的请求键',()=>{
 const e=env(),key=node(),button=node();button.form=node();button.disabled=button.hidden=true;
 const root={querySelector:s=>s==='[name="requestId"]'?key:null,querySelectorAll:()=>[button]};
 e.window.WPSiteSession=null;assert.throws(()=>e.views.cartState(root,snapshot()),/访客会话/);assert.equal(button.disabled,true);
 e.window.WPSiteSession={csrfToken:'ready'};e.views.cartState(root,snapshot());assert.equal(key.value,'generated-request');assert.equal(button.disabled,false);
 key.value='already-entered';e.views.cartState(root,snapshot());assert.equal(key.value,'already-entered');
});
test('仅本表单的新鲜 Jet 回执可完成结算，只刷新同一工程的购物车读取方',async()=>{
 const e=env(),fields=node(),qty=node(),result={childElementCount:0,hidden:true},source=node({'data-project-id':'a'}),form=formNode({'data-cart-operation':'checkout'});
 form.closest=()=>source;form.matches=s=>s==='form[data-cart-operation]';form.querySelector=s=>({'[data-cart-result]':result,'[data-component-part="checkout"]':fields,'.sky-cart-qty-input':qty})[s];
 const [cart,count,state,otherCart,otherState]=[['a','cart'],['a','cartCount'],['a','cartState'],['b','cart'],['b','cartState']].map(([project,view])=>node({'data-project-id':project,'data-site-view':view}));
 e.document.querySelectorAll=selector=>selector==='[data-site-cart][data-site-read]'?[cart,count,state,otherCart,otherState]:[];
 const success=()=>e.events['write:success']({target:form});success();assert.equal(fields.disabled,false);
 const receipt=node({'data-cart-receipt':'quantity'});receipt.matches=()=>true;result.childElementCount=1;result.firstElementChild=receipt;success();assert.equal(e.actions.length,0);
 receipt.setAttribute('data-cart-receipt','checkout');success();success();await new Promise(setImmediate);
 assert.equal(fields.disabled,true);assert.equal(fields.hidden,true);assert.equal(result.hidden,false);assert.deepEqual(e.refreshed,[cart,count,state]);assert.deepEqual(e.actions,[{form,key:'success'}]);
});
test('数量回执只确认发起表单提交时的值，不冲掉等待期间新编辑的数量',()=>{
 const e=env(),input=node({'data-cart-dirty':''}),receipt=node({'data-cart-receipt':'quantity'}),source=node({'data-project-id':'p'}),form=formNode({'data-cart-operation':'quantity'});
 receipt.matches=()=>true;const result={childElementCount:1,firstElementChild:receipt};form.matches=()=>true;form.closest=()=>source;form.querySelector=s=>s==='[data-cart-result]'?result:input;
 input.value='3';e.events.submit({target:form});input.value='4';e.events['write:success']({target:form});assert.equal(input.hasAttribute('data-cart-dirty'),true);
 e.events.submit({target:form});result.firstElementChild={...receipt};e.events['write:success']({target:form});assert.equal(input.hasAttribute('data-cart-dirty'),false);
});
test('模拟预览展示示例与错误，不生成请求键、发送读取或触发成功动作',()=>{
 const e=env(),c=cartRoot();e.window.WPSitePreview={active:true};e.window.WPSiteSession=null;e.previews.cart(c.root,'out-of-stock');
 assert.equal(c.rows[0].parts.get('[data-cart-stock]').textContent,'缺货');e.previews.cart(c.root,'empty');assert.equal(c.rows.length,0);
 const status=node(),result=node(),key=node(),root=Object.setPrototypeOf({querySelector:s=>({'[data-write-status]':status,'[data-checkout-result]':result,'[name="requestId"]':key})[s],querySelectorAll:s=>s==='[data-write-status]'?[status]:s==='[data-checkout-result]'?[result]:[]},HTMLFormElement.prototype);
 e.previews.cartState(root,'validation-error');assert.match(status.textContent,/检查必填/);e.previews.cartState(root,'success');assert.match(result.textContent,/PREVIEW-ORDER/);
 e.events['write:success']({target:root});assert.equal(key.value,'');assert.equal(e.refreshed.length,0);assert.equal(e.actions.length,0);
});
