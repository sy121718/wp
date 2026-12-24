const test=require('node:test');
const assert=require('node:assert/strict');
const fs=require('node:fs'),path=require('node:path');
const vm=require('node:vm');
// 公共控件属主在 pkg/view/ui；本测试读取真实源，不复制到旧位置。
const UI_SRC = path.join(__dirname, '../../../../..', 'pkg/view/ui/assets/js/ui');
// 浏览器 DOM 构造函数在 vm 沙箱里不存在。控件用 instanceof 收窄查询结果
// （浏览器里恒存在），桩要挂到同名构造链上，沙箱也要注入这些构造函数。
class DomNode {}
class DomElement extends DomNode {}
class DomHTMLElement extends DomElement {}
function element(attrs={}) {
    return Object.setPrototypeOf({attrs:{...attrs},isConnected:true,classes:new Set(),getAttribute(k){return this.attrs[k]??null;},setAttribute(k,v){this.attrs[k]=String(v);},removeAttribute(k){delete this.attrs[k];},hasAttribute(k){return Object.hasOwn(this.attrs,k);},querySelector(){return null;},querySelectorAll(){return [];},dispatchEvent(){},get classList(){return {toggle:(k,v)=>v?this.classes.add(k):this.classes.delete(k)};}}, DomHTMLElement.prototype);
}
function setup(href='https://shop.test/catalog',fetch) {
    const listeners={},views={},prepared={},location=new URL(href),roots=[];
    const document={readyState:'loading',addEventListener(k,fn){listeners[k]=fn;},querySelectorAll(){return roots;}};
    const window={document,location,fetch,addEventListener(){},history:{pushState(_a,_b,url){const u=new URL(url,location);location.href=u.href;}}};
    const context=vm.createContext({Node:DomNode,Element:DomElement,HTMLElement:DomHTMLElement,window,URL,URLSearchParams,Map,Promise,CustomEvent:class {constructor(type,options){this.type=type;Object.assign(this,options);}}});
    if(fetch) vm.runInContext(fs.readFileSync(path.join(UI_SRC, 'site-data.js'),'utf8'),context);
    else window.WPSiteData={register(name,render,prepare){views[name]=render;prepared[name]=prepare;},registerPreview(){},refresh(root){prepared[root.attrs['data-site-view']](root);return Promise.resolve();}};
    vm.runInContext(fs.readFileSync(path.join(UI_SRC, 'site-catalog.js'),'utf8'),context);
    function click(root,query) {
        const link=typeof query==='string'?element({'data-catalog-query':query}):query;link.closest=()=>root;
        listeners.click({target:{closest:()=>link},button:0,preventDefault(){}});
    }
    return {window,roots,views,prepared,click,location};
}
function catalog(defaultQuery='',size=12) {return element({'data-site-view':'catalog','data-site-read':'/api/site/product/catalog?projectId=p&lang=en-US&filter=%7B%7D&sort=default&page=1&pageSize='+size,'data-catalog-default-query':defaultQuery});}

test('多选连续切换、默认排序恢复与清除默认筛选，数据请求只带事实参数',()=>{
    const env=setup('https://shop.test/catalog?other=keep&page=4&layout=list&columns=4');
    const root=catalog('brandIds=a&orderBy=default&pageSize=12');
    env.click(root,'brandIds=a,b&brandId=&page=');
    let u=new URL(root.attrs['data-site-read'],'https://shop.test');
    assert.deepEqual(JSON.parse(u.searchParams.get('filter')),{brandIds:'a,b'});
    assert.equal(u.searchParams.get('page'),'1');
    env.click(root,'brandIds=a,b&brandId=&page=');
    assert.equal(new URLSearchParams(env.location.search).get('brandIds'),'a');
    env.click(root,'brandIds=&brandId=&page=');
    assert.equal(new URLSearchParams(env.location.search).get('brandIds'),'');
    env.click(root,'orderBy=priceDesc&page=');
    assert.equal(new URL(root.attrs['data-site-read'],'https://shop.test').searchParams.get('sort'),'priceDesc');
    env.click(root,'orderBy=default&page=');
    u=new URL(root.attrs['data-site-read'],'https://shop.test');
    assert.equal(u.searchParams.get('sort'),'default');
    assert.deepEqual([...u.searchParams.keys()].sort(),['filter','lang','page','pageSize','projectId','sort']);
    assert.equal(new URLSearchParams(env.location.search).get('other'),'keep');
});

test('价格档位再次点击会取消，也能重新启用作者初选档位',()=>{
    for(const [seed,query] of [['','minPrice=0&maxPrice=100&page='],['minPrice=0&maxPrice=100','minPrice=&maxPrice=&page=']]) {
        const env=setup(),root=catalog(seed);
        for(const expectActive of [!seed,!!seed]) {
            env.click(root,query);
            const active=JSON.parse(new URL(root.getAttribute('data-site-read'),env.location).searchParams.get('filter'));
            assert.deepEqual(active,expectActive?{minPrice:'0',maxPrice:'100'}:{});
        }
    }
});

test('单选分类能从其它分类切回作者默认分类，旧单值地址仍正确取消',()=>{
    const env=setup('https://shop.test/catalog?categoryIds=b');
    const root=catalog('categoryId=a');root.attrs['data-catalog-category-single']='true';
    env.click(root,'categoryIds=&categoryId=&page=');
    assert.equal(new URLSearchParams(env.location.search).get('categoryIds'),'a');
    env.click(root,'categoryIds=&categoryId=&page=');
    assert.equal(new URLSearchParams(env.location.search).get('categoryIds'),'');
    const legacy=setup('https://shop.test/catalog?categoryId=a');
    legacy.click(catalog('categoryId=a'),'categoryIds=&categoryId=&page=');
    assert.equal(new URLSearchParams(legacy.location.search).get('categoryIds'),'');
});

for (const paged of [false,true]) test(paged?'每页四件：筛选由单页变多页后，可点击下一页读取第五件':'禁用分页：筛选放宽后仍只取前四件，不产生下一页',async()=>{
    const goods=['一','二','三','四','五'].map(name=>({name})),requests=[],links=[];
    // 对应 PublicCatalogResp.pagination，直接提供筛选前后及末页的服务端事实。
    const single={Total:2,Page:1,Limit:4,Pages:1,Start:1,End:2,HasPagination:false,HasPrev:false,HasNext:false,PrevPage:0,NextPage:0,window:null};
    const first={Total:5,Page:1,Limit:4,Pages:2,Start:1,End:4,HasPagination:true,HasPrev:false,HasNext:true,PrevPage:0,NextPage:2,
        window:[{Page:1,Current:true,Gap:false},{Page:2,Current:false,Gap:false}]};
    const last={Total:5,Page:2,Limit:4,Pages:2,Start:5,End:5,HasPagination:true,HasPrev:true,HasNext:false,PrevPage:1,NextPage:0,
        window:[{Page:1,Current:false,Gap:false},{Page:2,Current:true,Gap:false}]};
    const env=setup('https://shop.test/catalog?onSale=true'+(paged?'':'&page=2&pageSize=20'),async raw=>{
        const q=new URL(raw,'https://shop.test').searchParams,page=Number(q.get('page')),size=Number(q.get('pageSize'));
        const pagination=JSON.parse(q.get('filter')).onSale?single:page===2?last:first;
        requests.push([page,size,pagination.Total,q.get('sort')]);
        return {ok:true,json:async()=>({code:200,data:{items:goods.slice(pagination.Start-1,pagination.End),
            page:pagination.Page,pageSize:pagination.Limit,total:pagination.Total,pagination}})};
    });
    function node() {
        return {...element(),children:[],appendChild(child){this.children.push(child);},replaceChildren(...children){this.children=children;}};
    }
    env.window.document.createElement=tag=>{const el=node();if(tag==='a') links.push(el);return el;};
    const root=catalog('orderBy=newest&pageSize='+(paged?4:0),4),host=node(),pager=paged?node():null;
    const template={content:{firstElementChild:{cloneNode(){
        const row=node();row.title=element({'data-catalog-value':'item.name'});
        row.querySelectorAll=selector=>selector==='[data-catalog-value]'?[row.title]:[];
        return row;
    }}}};
    root.querySelector=selector=>({'[data-catalog-results]':host,'template[data-catalog-card]':template,'[data-catalog-pager]':pager})[selector]||null;
    const names=()=>host.children[0].children.map(row=>row.title.textContent);
    const click=link=>new Promise((resolve,reject)=>{
        root.dispatchEvent=event=>event.type==='site:data'?resolve():reject(new Error(event.detail.message));
        env.click(root,link);
    });

    await env.window.WPSiteData.refresh(root);
    assert.deepEqual(names(),['一','二']);
    if(paged) assert.equal(pager.hidden,true);
    assert.equal(links.length,0);
    await click('onSale=&page=');
    assert.deepEqual(names(),['一','二','三','四']);
    assert.deepEqual(requests,[[1,4,2,'newest'],[1,4,5,'newest']]);
    if(!paged) {assert.equal(links.length,0);return;}
    assert.equal(pager.hidden,false);
    assert.equal(pager.children[0].textContent,'1 / 2');
    const next=pager.children.find(el=>el.getAttribute('data-catalog-page')==='2');
    assert.ok(next);
    await click(next);
    assert.deepEqual(requests.at(-1),[2,4,5,'newest']);
    assert.deepEqual(names(),['五']);
    assert.equal(pager.children[0].getAttribute('data-catalog-page'),'1');
    assert.equal(pager.children[1].textContent,'2 / 2');
    assert.equal(pager.children.length,2);
});

test('目录刷新依作者的链接字段和前缀，绝不退到接口的默认网址',()=>{
    const {window,views}=setup(), root=catalog(), host=element(), anchor=element();
    const row={querySelectorAll:key=>key==='[data-catalog-link]'?[anchor]:[]};
    const tpl={content:{firstElementChild:{cloneNode:()=>row}}};
    host.replaceChildren=()=>{};root.querySelector=s=>({'[data-catalog-results]':host,'template[data-catalog-card]':tpl})[s];
    window.document.createElement=()=>({appendChild(){}});
    root.setAttribute('data-catalog-link-prefix','/en/chosen/');
    const data={items:[{id:'p1',name:'显示名',slug:'tea',url:'/official/tea'}],page:1,pageSize:1,total:1};
    for(const [binding,expected] of [['item.slug','/en/chosen/tea'],['product.url','/official/tea'],['',''],['item.notPublished','']]) {
        root.setAttribute('data-catalog-link-field',binding);views.catalog(root,data);
        assert.equal(anchor.getAttribute('href')||'',expected);
    }
});

test('目录与搜索预览清楚标记空/加载/错误，重读不触发实际请求',async()=>{
    const requests=[],env=setup('https://shop.test/preview',url=>{requests.push(url);throw Error('预览不该读网');});
    env.window.document.createElement=()=>({...element(),childElementCount:0,appendChild(){this.childElementCount++;}});
    const states=['default','loading','empty','service-error'];
    for(const view of ['catalog','search']) {
        const root=view==='catalog'?catalog():element({'data-site-view':'search','data-site-read':'/api/site/search?projectId=p'});
        const host={...element(),children:[],replaceChildren(...nodes){this.children=nodes;}},status={textContent:''},input={value:''};
        root.querySelector=s=>s==='[data-site-status]'?status:s==='[name="q"]'?input:s==='[data-catalog-results]'||s==='[data-search-results]'?host:s.startsWith('template[')?{}:null;
        env.roots.splice(0,env.roots.length,root);
        for(const state of ['service-error','loading','empty']) {
            env.window.WPSitePreview={active:true,state,states};
            assert.deepEqual(Array.from(env.window.WPSiteData.supportedPreviewStates()),states);
            await env.window.WPSiteData.refresh(root);
            assert.equal(root.getAttribute('data-site-simulated'),'true');assert.equal(root.hasAttribute('data-site-error'),state==='service-error');
            assert.equal(host.children.length,state==='empty'?1:0);
            assert.match(status.textContent,state==='service-error'?/读取失败/:state==='loading'?/正在读取/:/模拟预览/);
        }
    }
    assert.deepEqual(requests,[]);
});

test('搜索失败保留输入及已有结果，新请求完成后迟到响应不覆盖',async()=>{
    const pending=[];
    const env=setup('https://shop.test/search?q=old',()=>new Promise(resolve=>pending.push(resolve)));
    const root=element({'data-site-view':'search','data-site-read':'/api/site/search?projectId=p'}),input={value:''},status={textContent:''},host={textContent:'已有结果'};
    root.querySelector=(selector)=>selector==='[name="q"]'?input:selector==='[data-site-status]'?status:selector==='[data-search-results]'?host:null;
    root._searchReady=true;input.value='用户未提交内容';
    const first=env.window.WPSiteData.refresh(root);await Promise.resolve();await Promise.resolve();
    input.value='最新关键词';const second=env.window.WPSiteData.refresh(root);await Promise.resolve();await Promise.resolve();
    pending[1]({ok:false,json:async()=>({code:503,message:'服务暂不可用'})});await second;
    assert.equal(input.value,'最新关键词');assert.equal(host.textContent,'已有结果');assert.equal(status.textContent,'服务暂不可用');
    pending[0]({ok:true,json:async()=>({code:200,data:{articles:[],products:[]}})});await first;
    assert.equal(input.value,'最新关键词');assert.equal(host.textContent,'已有结果');assert.equal(status.textContent,'服务暂不可用');
});
