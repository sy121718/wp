const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');
// 公共控件属主在 pkg/view/ui；本测试读取真实源，不复制到旧位置。
const UI_SRC = path.join(__dirname, '../../../../..', 'pkg/view/ui/assets/js/ui');

// 浏览器 DOM 构造函数在 vm 沙箱里不存在。控件用 instanceof 收窄查询结果
// （浏览器里恒存在），桩必须挂在同名构造链上，沙箱也要注入这些构造函数。
class DomNode {}
class DomElement extends DomNode {}
class DomHTMLElement extends DomElement {}
function element(attrs) {
    return Object.setPrototypeOf({ attrs:{...attrs}, textContent:'原内容', isConnected:true, events:[],
        classes:new Set(), getAttribute(k) { return this.attrs[k] ?? null; },
        setAttribute(k,v) { this.attrs[k]=String(v); }, removeAttribute(k) { delete this.attrs[k]; },
        querySelector() { return null; }, closest() { return null; }, dispatchEvent(ev) { this.events.push(ev); },
        get classList() { return {toggle:(k,on)=>on?this.classes.add(k):this.classes.delete(k)}; }
    }, DomHTMLElement.prototype);
}
function env(fetch, preview, session, visitorWrite = false) {
    const document={readyState:'loading',addEventListener(){},querySelectorAll(){return [];},
        querySelector(selector){return visitorWrite && selector === '[data-write-session="visitor"]' ? element({}) : null;}};
    const window={document,WPSitePreview:preview,WPSiteSession:session,location:{href:'https://shop.test/shop',origin:'https://shop.test'},fetch};
    const ctx=vm.createContext({Node:DomNode,Element:DomElement,HTMLElement:DomHTMLElement,window,URL,Map,Promise,CustomEvent:class {constructor(type, options){this.type=type;Object.assign(this,options);}}});
    for (const name of ['site-data','site-product']) vm.runInContext(fs.readFileSync(path.join(UI_SRC, name+'.js'),'utf8'),ctx);
    return window.WPSiteData;
}
const labels={ 'data-label-delisted':'已下架','data-label-updated':'价格更新为 %s',
    'data-label-unknown':'以结算为准','data-label-out':'缺货','data-label-low':'仅剩 %d 件','data-label-in':'充足'};
function target(view) { return element({...labels,'data-site-view':view,'data-site-read':'/api/site/product/variants?projectId=p&variantIds=v','data-variant-id':'v','data-price':'9900','data-currency':'¥'}); }

test('同一实时数据请求同时服务价格和库存，事实不携带 HTML', async()=>{
    let calls=0;
    const api=env(async()=>{calls++;return {ok:true,json:async()=>({code:200,data:[{id:'v',known:true,enabled:true,price:12950,available:3}]})};});
    const price=target('variantPrice'),stock=target('variantStock');
    await Promise.all([api.refresh(price),api.refresh(stock)]);
    assert.equal(calls,1);
    assert.equal(price.textContent,'价格更新为 ¥129.5');
    assert.equal(stock.textContent,'仅剩 3 件');
    assert.equal(price.attrs['aria-busy'],undefined);
});

test('访客写页面首次会话失败时保留输入，重试成功后才发出依赖读取', async()=>{
    const sessionURL='/api/site/user/session', cartURL='/api/site/cart', calls=[], session={};
    let mode='unavailable';
    const api=env(async url=>{
        calls.push(url);
        const status=url===sessionURL && mode==='unavailable' ? 503 : 200;
        const headers = new Headers();
        if (url === sessionURL && mode !== 'missing') headers.set('X-CSRF-Token','test-token');
        return {ok:status===200,status,headers,json:async()=>({code:status,data:{},message:'会话暂不可用'})};
    },undefined,session,true);
    const cart=element({'data-site-view':'visitorSession','data-site-read':cartURL}), hint={textContent:''};
    cart.querySelector=selector=>selector==='[data-site-status]' ? hint : null;
    for (const failure of ['unavailable','missing']) {
        mode=failure;
        await api.refresh(cart);
        assert.equal(cart.attrs['data-site-error'],'true'); assert.equal(cart.textContent,'原内容');
        assert.equal(cart.events.at(-1).type,'site:data:error'); assert.match(hint.textContent,/会话/);
        assert.equal(session.csrfToken,undefined);
    }
    assert.deepEqual(calls,[sessionURL,sessionURL]);
    mode='ready';
    await api.refresh(cart); await api.refresh(cart);
    assert.equal(cart.attrs['data-site-error'],undefined); assert.equal(cart.events.at(-1).type,'site:data');
    assert.deepEqual(calls,[sessionURL,sessionURL,sessionURL,cartURL,cartURL]);
});

test('初始化结束后不为已移除的读区或已切入预览的页面启动网络读取', async()=>{
    for(const previewed of [true,false]) {
        let release; const calls=[], preview={active:false};
        const api=env(url=>{calls.push(url);return new Promise(resolve=>{release=resolve;});},preview,undefined,true);
        const el=element({'data-site-view':'visitorSession','data-site-read':'/api/site/orders'});
        const pending=api.refresh(el); await Promise.resolve();
        if(previewed) preview.active=true; else el.isConnected=false;
        release({ok:true,headers:new Headers({'X-CSRF-Token':'test-token'}),json:async()=>({code:200,data:{}})});
        await pending; assert.deepEqual(calls,['/api/site/user/session']); assert.deepEqual(el.events,[]);
    }
});

test('价格一致、未知、下架和库存零值的展示各自正确', async()=>{
    let value;
    const api=env(async()=>({ok:true,json:async()=>({code:200,data:[value]})}));
    for (const [fact,priceText,stockText] of [
        [{known:true,enabled:true,price:9900,available:9},'','充足'],
        [{known:true,enabled:false,price:9900,available:9},'已下架','缺货'],
        [{known:true,enabled:true,price:12900,available:0},'价格更新为 ¥129','缺货'],
        [{known:false,enabled:false,price:null,available:null},'','以结算为准'],
        [{known:true,enabled:true,price:9900,available:null},'','以结算为准']
    ]) {
        value={id:'v',...fact};
        const price=target('variantPrice'),stock=target('variantStock');
        await api.refresh(price); await api.refresh(stock);
        assert.equal(price.textContent,priceText); assert.equal(stock.textContent,stockText);
    }
});

test('已退役的 code=0 响应信封被拒绝，保留原内容', async()=>{
    const api=env(async()=>({ok:true,status:200,json:async()=>({code:0,data:[],message:'旧信封'})}));
    const price=target('variantPrice');
    await api.refresh(price);
    assert.equal(price.textContent,'原内容');
    assert.equal(price.attrs['data-site-error'],'true');
    assert.equal(price.events.at(-1).detail.message,'旧信封');
});

test('拒绝外站或非公开数据地址；失败保留内容，迟到响应不能覆盖新数据', async()=>{
    let calls=0, release;
    const api=env(()=>{ calls++; return new Promise(resolve=>{release=resolve;}); });
    const price=target('variantPrice'); price.attrs['data-site-read']='https://evil.test/api/site/product/variants';
    await api.refresh(price);
    assert.equal(calls,0); assert.equal(price.textContent,'原内容');
    assert.equal(price.attrs['data-site-error'],'true');
    price.attrs['data-site-read']='/api/site/product/variants?a=1';
    const first=api.refresh(price); await Promise.resolve(); await Promise.resolve();
    const finishFirst=release;
    price.attrs['data-site-read']='/api/site/product/variants?a=2';
    const second=api.refresh(price); await Promise.resolve(); await Promise.resolve();
    release({ok:true,json:async()=>({code:200,data:[{id:'v',known:true,enabled:true,price:14900}]})}); await second;
    finishFirst({ok:true,json:async()=>({code:200,data:[{id:'v',known:true,enabled:true,price:12900}]})}); await first;
    assert.equal(price.textContent,'价格更新为 ¥149');
});

test('数据读取的迟到响应不回退写请求已经轮换的访客令牌', async()=>{
    let release;
    const session={csrfToken:'visitor-token'};
    const api=env(()=>new Promise(resolve=>{release=resolve;}),undefined,session);
    const root=target('variantPrice');
    const work=api.refresh(root); await Promise.resolve(); await Promise.resolve();
    session.csrfToken='rotated';
    release({ok:true,headers:new Headers({'X-CSRF-Token':'visitor-token'}),json:async()=>({code:200,data:[]})});
    await work;
    assert.equal(session.csrfToken,'rotated');
    assert.equal(root.textContent,'');
});

test('数据读取可更新原会话令牌，读取失败也消费服务端轮换', async()=>{
    const session={csrfToken:'visitor-token'};
    const api=env(async()=>({ok:false,status:403,headers:new Headers({'X-CSRF-Token':'rotated'}),json:async()=>({code:403,message:'请求未完成'})}),undefined,session);
    const root=target('variantPrice');
    await api.refresh(root);
    assert.equal(session.csrfToken,'rotated');
    assert.equal(root.textContent,'原内容');
    assert.equal(root.events.at(-1).detail.status,403);
});

test('非成功状态和业务错误不清空原内容，恢复后移除错误态', async()=>{
    let ok=false;
    const api=env(async()=>({ok,json:async()=>ok?{code:200,data:[]}:{code:500,message:'暂不可用'}}));
    const price=target('variantPrice'); await api.refresh(price);
    assert.equal(price.textContent,'原内容'); assert.equal(price.attrs['data-site-error'],'true');
    assert.equal(price.events.at(-1).detail.message,'暂不可用');
    ok=true; await api.refresh(price);
    assert.equal(price.textContent,''); assert.equal(price.attrs['data-site-error'],undefined);
});

test('模拟预览零真实读取，跳过prepare并只消费组件声明的状态',async()=>{
    let fetches=0,preparations=0,realRenders=0;
    const api=env(async()=>{fetches++;throw new Error('预览不得读取真实session');},{active:true,state:'forbidden'},undefined,true);
    const states=[];
    api.register('privateAccount',()=>realRenders++,()=>preparations++);
    api.registerPreview('privateAccount',(root,state)=>{states.push(state);root.textContent='模拟 '+state;},['default','forbidden']);
    const root=element({'data-site-view':'privateAccount','data-site-read':'/api/site/user/account'});
    await api.refresh(root);
    assert.equal(fetches,0);assert.equal(preparations,0);assert.equal(realRenders,0);
    assert.deepEqual(states,['forbidden']);assert.equal(root.textContent,'模拟 forbidden');assert.equal(root.attrs['data-site-simulated'],'true');
    assert.equal(root.attrs['aria-busy'],undefined);assert.equal(root.events.length,0);
});
test('组件未声明当前模拟状态则回default，未接模拟renderer仍不得读真实数据',async()=>{
    let fetches=0;
    const api=env(async()=>{fetches++;},{active:true,state:'out-of-stock'});
    api.register('privateAccount',()=>{throw new Error('不能用真实renderer');});
    const root=element({'data-site-view':'privateAccount','data-site-read':'/api/site/user/account'});
    await api.refresh(root);assert.equal(root.textContent,'原内容');
    api.registerPreview('privateAccount',(node,state)=>node.textContent=state,['default','unauthenticated']);
    await api.refresh(root);assert.equal(root.textContent,'default');assert.equal(fetches,0);
});


test('读取失败事件携带真实HTTP状态，非JSON错误不泄漏解析原文', async()=>{
    let response;
    const api=env(async()=>response);
    const root=target('variantPrice');
    for(const status of [401,403,404,500]) {
        response={ok:false,status,json:async()=>({code:status,message:'请求未完成'})};
        await api.refresh(root);
        assert.equal(root.events.at(-1).detail.status,status);
        assert.equal(root.events.at(-1).detail.message,'请求未完成');
        assert.equal(root.textContent,'原内容');
    }
    response={ok:false,status:502,json:async()=>{throw new SyntaxError('内部网关响应原文');}};
    await api.refresh(root);
    assert.equal(root.events.at(-1).detail.status,502);
    assert.equal(root.events.at(-1).detail.message,'数据读取失败');
});

test('作者模拟状态目录只汇总当前画布里已注册且闭口的状态，零请求',()=>{
 let fetches=0;
 const api=env(async()=>{fetches++;},{active:true,state:'default',states:['default','loading','empty','success']});
 api.registerPreview('account',()=>{},['default','success','made-up']);
 api.registerPreview('cart',()=>{},['default','loading','empty']);
 api.registerPreview('absent',()=>{},['success']);
 const account=element({'data-site-read':'/api/site/user/account','data-site-view':'account'}),cart=element({'data-site-read':'/api/site/cart/state','data-site-view':'cart'});
 const root={querySelectorAll:()=>[account,cart]};
 assert.deepEqual(Array.from(api.supportedPreviewStates(root)),['default','loading','empty','success']);assert.equal(fetches,0);
 const real=env(async()=>{fetches++;},{active:false,states:['default']});assert.equal(real.supportedPreviewStates(root).length,0);assert.equal(fetches,0);
});
