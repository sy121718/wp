const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');
const UI_SRC = path.join(__dirname, '../../../../..', 'pkg/view/ui/assets/js/ui');
const APP_ONLY = new Set(['site-commerce', 'product-category-tree', 'product-tag-hits', 'product-preview']);
const script = name => fs.readFileSync(path.join(APP_ONLY.has(name) ? __dirname : UI_SRC, name + '.js'), 'utf8');
const source = name => ['product-category-tree','product-tag-hits'].includes(name)
    ? 'window.addEventListener=()=>{};'+script('request')+';'+script(name)
    : script(name);
// 浏览器 DOM 构造函数在 vm 沙箱里不存在。控件用 instanceof 收窄事件目标
// （浏览器里恒存在），桩必须挂在同名构造链上，且每个沙箱都要注入这些构造函数，
// 否则合法桩会被当成「不是元素」而整段跳过。
class DomNode {}
class DomElement extends DomNode {}
class DomHTMLElement extends DomElement {}
const asElement = obj => Object.setPrototypeOf(obj, DomHTMLElement.prototype);
const domGlobals = {Node: DomNode, Element: DomElement, HTMLElement: DomHTMLElement};
const node = (attrs = {}) => asElement({
    textContent: '', hidden: false, children: [], classes: [],
    getAttribute(name) { return attrs[name] ?? null; },
    setAttribute(name, value) { attrs[name] = String(value); },
    removeAttribute(name) { delete attrs[name]; },
    appendChild(child) { this.children.push(child); return child; },
    replaceChildren() { this.children = []; },
    classList: {add() {}},
});
function queries(entries) { return {querySelector(selector) { assert.ok(entries[selector], selector); return entries[selector]; }}; }
function tagFixture(words = {}) {
    const entries=Object.fromEntries(['name','total','page-info','result','status'].map(key=>['[data-tag-' + key + ']',node()]));
    entries['[data-tag-rows] tbody']=node();entries['[data-tag-page="prev"]']=node();entries['[data-tag-page="next"]']=node();
    const made=[];
    entries['[data-tag-row]']={content:{cloneNode(){const fields=Object.fromEntries(['name','slug','status'].map(key=>['[data-tag-product-'+key+']',node()]));const row={...queries(fields),fields};made.push(row);return row;}}};
    entries['[data-tag-empty]']={content:{cloneNode(){return {empty:true};}}};
    const panel={...queries(entries),...node({'data-page-info':'共 %s 条，第 %s-%s 条','data-count-text':'{count} 个商品','data-hit-text':'命中 {count} 个商品','data-failed':'读取失败',...words})};
    const trigger=node();const ui={},listeners={},pending=[];
    panel.isConnected=true;
    vm.runInNewContext(source('product-tag-hits'),{...domGlobals,window:{WBUI:ui},document:{querySelector:()=>panel,getElementById:()=>trigger,addEventListener(name,handler){listeners[name]=handler;}},AbortController,URLSearchParams,fetch(url,options){const work=deferred();pending.push({url,options,...work});return work.promise;}});
    return {panel,entries,made,trigger,listeners,pending,render:ui.productTagHits.render};
}
const emptyPage = {PrevPage:0,NextPage:0,Total:0,Page:1,Limit:20,Start:0,End:0,HasPrev:false,HasNext:false};
test('标签总数、页码和行来自同一 JSON 结果，展示服务端给出的分页范围',()=>{
    const s=tagFixture(),state={};
    s.render(s.panel,{tagId:'t',tagName:'测试标签',total:21,pagination:{Total:21,Page:2,Limit:20,Start:21,End:21,HasPrev:true,HasNext:false,PrevPage:1},items:[{name:'<b>商品</b>',slug:'x',status:1}]},state);
    assert.equal(s.entries['[data-tag-page-info]'].textContent,'共 21 条，第 21-21 条');
    assert.equal(s.trigger.textContent,'21 个商品');
    assert.equal(s.entries['[data-tag-page="prev"]'].disabled,false);
    assert.equal(s.entries['[data-tag-page="next"]'].disabled,true);
    assert.equal(s.made[0].fields['[data-tag-product-name]'].textContent,'<b>商品</b>');
    assert.equal(state.paging.Page,2);
});
test('标签计数和命中说明使用完整译文，允许数量在句尾并覆盖零值',()=>{
    for (const count of [0, 21]) {
        const s=tagFixture({'data-count-text':'Products: {count}','data-hit-text':'Matching products: {count}'});
        s.render(s.panel,{tagId:'t',tagName:'标签',total:count,pagination:{...emptyPage,Total:count},items:[]},{});
        assert.equal(s.trigger.textContent,'Products: '+count);
        assert.equal(s.entries['[data-tag-total]'].textContent,'Matching products: '+count);
    }
});
test('标签无命中仍有空行与0-0分页，不保留旧记录',()=>{
    const s=tagFixture();s.render(s.panel,{tagId:'t',tagName:'空',total:0,pagination:emptyPage,items:[]},{});
    assert.equal(s.entries['[data-tag-page-info]'].textContent,'共 0 条，第 0-0 条');
    assert.equal(s.entries['[data-tag-rows] tbody'].children[0].empty,true);
    assert.equal(s.entries['[data-tag-page="next"]'].disabled,true);
});
function deferred() { let resolve, reject; const promise=new Promise((a,b)=>{resolve=a;reject=b;});return {promise,resolve,reject}; }
const flush = () => new Promise(resolve => setImmediate(resolve));
const jsonResponse = (data, status=200, message='') => ({status,ok:status<400,headers:{get:k=> k.toLowerCase()==='content-type'?'application/json':null},json:async()=>({code:status,data,message})});
test('标签快速切换忽略迟到响应，错误停留在当前列表面板',async()=>{
    const s=tagFixture();
    function click(id){const trigger={getAttribute:name=>name==='data-product-tag-hits'?id:'project'};s.listeners.click({target:{closest:selector=>selector==='[data-product-tag-hits]'?trigger:null}});}
    click('old');click('new');
    assert.equal(s.pending[0].options.signal.aborted,true);
    assert.equal(s.pending[1].options.redirect,'error');
    s.pending[1].resolve(jsonResponse({tagId:'new',tagName:'新标签',total:0,pagination:emptyPage,items:[]}));await flush();
    s.pending[0].resolve(jsonResponse({tagId:'old',tagName:'旧标签',total:0,pagination:emptyPage,items:[]}));await flush();
    assert.equal(s.entries['[data-tag-name]'].textContent,'新标签');
    assert.equal(s.entries['[data-tag-result]'].hidden,false);
    assert.equal(s.entries['[data-tag-status]'].hidden,true);
    click('forbidden');s.pending[2].resolve(jsonResponse(null,403,'没有权限'));await flush();
    assert.equal(s.entries['[data-tag-status]'].textContent,'没有权限');
    assert.equal(s.entries['[data-tag-status]'].hidden,false);
    assert.equal(s.entries['[data-tag-result]'].hidden,true);
});
test('父分类候选只更新当前搜索，既有选择不被请求响应清空',async()=>{
    const listeners={},timers=[],pending=[],results=node();
    const own={value:'self'},select={value:'chosen'};
    const picker=asElement({...node({'data-category-project':'p','data-category-empty':'无匹配','data-category-failed':'读取失败'}),isConnected:true,querySelector:selector=>selector==='[data-category-parent-results]'?results:select,closest:()=>({querySelector:()=>own})});
    const input=asElement({value:'old',matches:()=>true,closest:()=>picker});
    const context={...domGlobals,document:{addEventListener(name,handler){listeners[name]=handler;},createElement:()=>node()},window:{},WeakMap,URLSearchParams,AbortController,setTimeout(fn){timers.push(fn);return timers.length;},clearTimeout(){},fetch(url,options){const work=deferred();pending.push({url,options,...work});return work.promise;}};
    vm.runInNewContext(source('product-category-tree'),context);
    listeners.input({target:input});timers[0]();input.value='new';listeners.input({target:input});timers[1]();
    assert.equal(pending[0].options.signal.aborted,true);
    pending[1].resolve(jsonResponse([{id:'self',name:'自身',depth:0},{id:'new',name:'<img onerror=bad()>',depth:1}]));await flush();
    pending[0].resolve(jsonResponse([{id:'old',name:'旧结果',depth:0}]));await flush();
    assert.equal(results.children.length,1);
    assert.equal(results.children[0].getAttribute('data-category-parent-choice'),'new');
    assert.equal(results.children[0].textContent,'　<img onerror=bad()>');
    assert.equal(select.value,'chosen');
});

// 两次只读查询间发生删除时，列表可能暂时为空，不能显示“21-0”。
test('标签分页展示区间按实际行数，非零总数的空页也是0-0', () => {
    const s=tagFixture();
    s.render(s.panel,{tagId:'t',tagName:'标签',total:21,pagination:{...emptyPage,Total:21,Page:2,HasPrev:true,PrevPage:1},items:[]},{});
    assert.match(s.entries['[data-tag-page-info]'].textContent,/0-0/);
});

test('分类和品牌编辑表单的默认提交仍是保存，SEO为显式次要操作',()=>{
    for (const name of ['drawers/product_category_form','product_brand_edit']) {
        const raw=fs.readFileSync(__dirname+'/../../../admin/product/'+name+'.html','utf8');
        const form=raw.match(/<form\b[^>]*method="post"[\s\S]*?<\/form>/)?.[0];
        assert.ok(form, name);
        if (name === 'product_brand_edit') {
            assert.match(form, /<form x-write\b[^>]*action="\/api\/product\/brand\/update"[^>]*:saveLabel=/);
        } else {
            assert.match(form, /<form\b[^>]*\sdata-write\s[^>]*>[\s\S]*?data-write-result/);
            assert.match(form, /<div x-form-actions\b[^>]*form="category-form"/);
        }
        assert.doesNotMatch(form,/data-write-handler|seo-score|hx-post=/);
        assert.doesNotMatch(raw,/data-write-handler="product\.seo"/);
    }
});
test('标签读取的网络和JSON解析错误只显示模板失败文案',async()=>{
    for (const parseFailure of [false,true]) {
        const s=tagFixture(),trigger={getAttribute:name=>name==='data-product-tag-hits'?'tag':'project'};
        s.listeners.click({target:{closest:selector=>selector==='[data-product-tag-hits]'?trigger:null}});
        if (parseFailure) s.pending[0].resolve({ok:true,headers:{get:()=> 'application/json'},json:async()=>{throw new SyntaxError('secret transport detail');}});
        else s.pending[0].reject(new TypeError('Failed to fetch secret endpoint'));
        await flush();
        assert.equal(s.entries['[data-tag-status]'].textContent,'读取失败');
        assert.equal(s.entries['[data-tag-status]'].hidden,false);
    }
});
test('父分类读取只透出JSON业务提示，网络及解析错误统一失败文案',async()=>{
    const listeners={},timers=[],pending=[],results=node(),select={value:'chosen'};
    const picker=asElement({...node({'data-category-project':'p','data-category-empty':'无匹配','data-category-failed':'读取失败'}),isConnected:true,querySelector:selector=>selector==='[data-category-parent-results]'?results:select,closest:()=>({querySelector:()=>null})});
    const input=asElement({value:'x',matches:()=>true,closest:()=>picker});
    vm.runInNewContext(source('product-category-tree'),{...domGlobals,document:{addEventListener:(name,handler)=>listeners[name]=handler,createElement:()=>node()},window:{},WeakMap,URLSearchParams,AbortController,setTimeout(fn){timers.push(fn);return timers.length;},clearTimeout(){},fetch(){const work=deferred();pending.push(work);return work.promise;}});
    for (const [index,expected] of ['读取失败','读取失败','没有权限'].entries()) {
        listeners.input({target:input});timers[index]();
        if(index===0) pending[index].reject(new TypeError('Failed to fetch secret endpoint'));
        else if(index===1) pending[index].resolve({ok:true,headers:{get:()=> 'application/json'},json:async()=>{throw new SyntaxError('unexpected secret JSON');}});
        else pending[index].resolve(jsonResponse(null,403,expected));
        await flush();assert.equal(results.textContent,expected);assert.equal(select.value,'chosen');
    }
});
test('opaque srcdoc加载真实预览基座和购物车模拟控件，不执行真实数据请求',async()=>{
    let fetches=0;
    const session=Object.assign(node({'data-site-view':'visitorSession','data-site-read':'/api/site/user/session'}),{isConnected:true});
    const loading=node(), preview=node({hidden:''});
    const reader=Object.assign(node({'data-read-trigger':'load','data-read-src':'/api/site/cart/ui'}),queries({'[data-cart-loading]':loading,'[data-cart-preview]':preview}));
    const cart={querySelector:()=>null,querySelectorAll:selector=>selector==='[data-cart-read]'?[reader]:[]};
    const document={readyState:'loading',baseURI:'https://shop.test/',querySelector:selector=>selector.includes('-mode')?{content:'readonly'}:{content:'default'},querySelectorAll:selector=>selector==='[data-site-cart]'?[cart]:[],addEventListener(){}};
    const window={document,location:{href:'about:srcdoc',origin:'null'},WBUI:{registerControl(){},register(init){init();}},fetch:async()=>{fetches++;throw new Error('禁止真实读取');}};
    const context=vm.createContext({...domGlobals,window,document,URL,Map,Promise,Number,String});
    for(const name of ['site-preview','site-data','site-commerce']) vm.runInContext(source(name),context);
    await window.WPSiteData.refresh(session);
    assert.equal(window.WPSitePreview.active,true);
    assert.equal(session.getAttribute('data-site-simulated'),'true');
    assert.equal(session.getAttribute('data-site-error'),null);
    assert.equal(reader.getAttribute('data-read-trigger'),null);
    assert.equal(loading.getAttribute('hidden'),'');
    assert.equal(preview.getAttribute('hidden'),null);
    assert.equal(fetches,0);
});

test('标签列表拒绝操作回执、HTTP 码冲突、非法分页及错误条目',async()=>{
    const data={tagId:'tag',tagName:'标签',total:0,pagination:emptyPage,items:[]};
    for(const res of [
        {...jsonResponse(data),headers:{get:k=>k==='X-UI-Action'?'1':'application/json'}},
        {...jsonResponse(data),status:201},
        jsonResponse({...data,pagination:{...emptyPage,Limit:'20'}}),
        jsonResponse({...data,total:Number.MAX_SAFE_INTEGER+1}),
        jsonResponse({...data,tagId:'other'}),
        jsonResponse({...data,items:[{name:42}]})
    ]) {
        const s=tagFixture(),trigger={getAttribute:name=>name==='data-product-tag-hits'?'tag':'project'};
        s.listeners.click({target:{closest:selector=>selector==='[data-product-tag-hits]'?trigger:null}});
        s.pending[0].resolve(res);await flush();
        assert.equal(s.entries['[data-tag-status]'].textContent,'读取失败');
        assert.equal(s.entries['[data-tag-result]'].hidden,true);
    }
});

test('标签空列表接受 nil 切片，查询字符串保留原始 ID 和分页参数',async()=>{
    const id='9007199254740993';
    const s=tagFixture(),trigger={getAttribute:name=>name==='data-product-tag-hits'?id:'project'};
    s.listeners.click({target:{closest:selector=>selector==='[data-product-tag-hits]'?trigger:null}});
    const request=new URL(s.pending[0].url,'https://example.org');
    assert.equal(request.pathname,'/api/product/tag/products');
    assert.deepEqual(Object.fromEntries(request.searchParams),{id,projectId:'project',page:'1',size:'20'});
    s.pending[0].resolve(jsonResponse({tagId:id,tagName:'标签',total:0,pagination:emptyPage,items:null}));
    await flush();
    assert.equal(s.entries['[data-tag-result]'].hidden,false);
    assert.equal(s.entries['[data-tag-status]'].hidden,true);
});
