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
    const window={document,location,fetch,requestAnimationFrame(fn){fn();},addEventListener(k,fn){listeners[k]=fn;},history:{pushState(_a,_b,url){const u=new URL(url,location);location.href=u.href;}}};
    const context=vm.createContext({AbortController,MutationObserver:class {observe(){}},getComputedStyle:node=>({display:node.display,getPropertyValue:key=>node.authored?.[key]||''}),FormData:class {constructor(form){this.form=form;}get(key){return this.form.values[key]??null;}},Node:DomNode,Element:DomElement,HTMLElement:DomHTMLElement,window,URL,URLSearchParams,Map,Promise,CustomEvent:class {constructor(type,options){this.type=type;Object.assign(this,options);}}});
    if(fetch) vm.runInContext(fs.readFileSync(path.join(UI_SRC, 'site-data.js'),'utf8'),context);
    else window.WPSiteData={register(name,render,prepare){views[name]=render;prepared[name]=prepare;},registerPreview(){},refresh(root){prepared[root.attrs['data-site-view']](root);return Promise.resolve();}};
    vm.runInContext(fs.readFileSync(path.join(UI_SRC, 'site-catalog.js'),'utf8'),context);
    function click(root,query) {
        const link=typeof query==='string'?element({'data-catalog-query':query}):query;link.closest=()=>root;
        listeners.click({target:{closest:()=>link},button:0,preventDefault(){}});
    }
    return {window,roots,views,prepared,click,location,listeners};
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
        return {...element(),children:[],appendChild(child){this.children.push(child);},replaceChildren(...children){this.children=children;},
            contains(child){return this.children.includes(child);},focus(){env.window.document.activeElement=this;}};
    }
    env.window.document.createElement=tag=>{const el=node();if(tag==='a') links.push(el);return el;};
    const root=catalog('orderBy=newest&pageSize='+(paged?4:0),4),host=node(),pager=paged?node():null;
    root.setAttribute('data-catalog-prev','上一页');
    root.setAttribute('data-catalog-next','下一页');
    if (pager) pager.setAttribute('data-catalog-current','第 %s 页');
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
    const shape=()=>pager.children.map(el=>[el.className,el.textContent,el.getAttribute('rel'),el.getAttribute('data-catalog-page')]);
    assert.deepEqual(shape(),[
        ['pagination-btn is-disabled','上一页',null,null],
        ['pagination-btn is-active','1',null,null],
        ['pagination-btn','2',null,'2'],
        ['pagination-btn','下一页','next','2'],
    ]);
    const next=pager.children.find(el=>el.getAttribute('rel')==='next');
    assert.equal(new URLSearchParams(next.getAttribute('href')).get('page'),'2');
    env.window.document.activeElement=next;
    await click(next);
    assert.deepEqual(requests.at(-1),[2,4,5,'newest']);
    assert.deepEqual(names(),['五']);
    assert.deepEqual(shape(),[
        ['pagination-btn','上一页','prev','1'],
        ['pagination-btn','1',null,'1'],
        ['pagination-btn is-active','2',null,null],
        ['pagination-btn is-disabled','下一页',null,null],
    ]);
    const active=pager.children[2];
    assert.equal(active.getAttribute('aria-current'),'page');
    assert.equal(active.getAttribute('aria-label'),'第 2 页');
    assert.equal(active.getAttribute('tabindex'),'-1');
    assert.equal(env.window.document.activeElement,active);
    await click(pager.children[1]);
    assert.deepEqual(names(),['一','二','三','四']);
    env.window.document.activeElement=null;
    await click('onSale=true&page=');
    assert.equal(pager.hidden,true);
    assert.equal(pager.children.length,0);
});

test('搜索后的跳号窗口按响应呈现，保持筛选和键盘焦点，拒绝不完整的分页数据',()=>{
    const {window,views}=setup('https://shop.test/catalog?q=shoe&brandIds=a&page=6');
    const root=catalog(), host=element(), pager=element({'data-catalog-current':'Page %s'});
    root.setAttribute('data-catalog-prev','Previous');
    root.setAttribute('data-catalog-next','Next');
    const node=()=>Object.assign(element(),{focus(){window.document.activeElement=this;}});
    window.document.createElement=node;
    pager.children=[];
    pager.contains=el=>pager.children.includes(el);
    pager.replaceChildren=(...children)=>{pager.children=children;};
    host.replaceChildren=()=>{};
    root.querySelector=s=>({'[data-catalog-results]':host,'template[data-catalog-card]':{},'[data-catalog-pager]':pager})[s];
    const current={Page:6,Gap:false,Current:true};
    const gap={Page:0,Gap:true,Current:false};
    const paging={Page:6,Pages:15,HasPagination:true,HasPrev:true,PrevPage:5,HasNext:true,NextPage:7,
        window:[{Page:1,Gap:false,Current:false},gap,current,gap,{Page:15,Gap:false,Current:false}]};
    const render=pagination=>views.catalog(root,{items:[],pagination});
    const search=node();
    window.document.activeElement=search;
    render(paging);
    assert.equal(window.document.activeElement,search);
    assert.deepEqual(pager.children.map(x=>x.textContent),['Previous','1','…','6','…','15','Next']);
    assert.equal(pager.children[2].getAttribute('aria-hidden'),'true');
    assert.equal(pager.children[3].getAttribute('aria-label'),'Page 6');
    assert.equal(pager.children[5].getAttribute('data-catalog-page'),'15');
    const url=new URLSearchParams(pager.children[5].getAttribute('href'));
    assert.deepEqual([url.get('q'),url.get('brandIds'),url.get('page')],['shoe','a','15']);
    const next=pager.children.at(-1);
    window.document.activeElement=next;
    render(paging);
    assert.notEqual(next,pager.children.at(-1));
    assert.equal(window.document.activeElement,pager.children.at(-1));
    const original=pager.children;
    for (const invalid of [{window:null},{window:[current,current]},{window:[gap]},{NextPage:0},{PrevPage:'5'}]) {
        assert.throws(()=>render({...paging,...invalid}));
        assert.equal(pager.children,original);
    }
});

test('目录刷新依作者的链接字段和前缀，绝不退到接口的默认网址',()=>{
    const {window,views}=setup(), root=catalog(), host=element(), anchor=element();
    const row=Object.assign(element(),{querySelectorAll:key=>key==='[data-catalog-link]'?[anchor]:[]});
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
        const host={...element(),children:[],get childNodes(){return this.children;},replaceChildren(...nodes){this.children=nodes;}},status={textContent:''},input={value:''};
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

test('自定义商品卡换页后按模板填标题、价格、图片与详情地址，拒绝危险地址并尊重目录隐藏价格',()=>{
    const {window,views}=setup(),root=catalog(),host=element();
    root.setAttribute('data-catalog-title-field','product.name');
    root.setAttribute('data-catalog-link-field','product.url');
    root.setAttribute('data-catalog-currency','￥');
    const slots=[['title','text','product.name'],['price','text','product.price'],['cover','src','product.defaultImage'],['detail','value','product.url']];
    const specs=slots.map(([cardNode,cardProp,cardField])=>Object.assign(element({'data-card-hide':''}),{dataset:{cardNode,cardProp,cardField}}));
    const tpl={content:{querySelectorAll:()=>specs,firstElementChild:{cloneNode(){
        const row=Object.assign(element(),{dataset:{},nodes:{}});
        for(const [id] of slots) {
            const node=element();
            node.remove=()=>node.removed=true;
            node.matches=tag=>id==='detail'&&tag==='a';
            node.querySelector=tag=>tag==='img'?node:null;
            row.nodes[id]=node;
        }
        row.querySelector=selector=>row.nodes[selector.slice('.sky-c-'.length)];
        return row;
    }}}};
    root.querySelector=s=>({'[data-catalog-results]':host,'template[data-catalog-card]':tpl})[s];
    host.replaceChildren=el=>host.list=el;
    window.document.createElement=()=>({appendChild(node){this.row=node;}});
    const item={id:'p2',name:'<b>纯文本</b>',price:1290,images:['https://img.test/2.jpg'],url:'/p2'};
    views.catalog(root,{items:[item]});
    const row=host.list.row.nodes;
    assert.equal(row.title.textContent,item.name);
    assert.equal(row.price.textContent,'￥ 12.90');
    assert.equal(row.cover.src,item.images[0]);
    assert.equal(row.detail.getAttribute('href'),'https://shop.test/p2');
    root.setAttribute('data-catalog-hide-prices','');
    views.catalog(root,{items:[{...item,price:0,images:['javascript:alert(1)'],url:'javascript:alert(1)'}]});
    const hidden=host.list.row.nodes;
    assert.equal(hidden.price.removed,true);
    assert.equal(hidden.cover.removed,true);
    assert.equal(hidden.detail.getAttribute('href'),null);
});

test('正常预览保留编译首屏和分页，试筛选和模拟状态退出后恢复原节点',async()=>{
    const requests=[];
    const env=setup('https://shop.test/workbench/preview?editor=1',async url=>{
        requests.push(url);
        return {ok:true,json:async()=>({code:200,data:{items:[{id:'p2',name:'背包'},{id:'p1',name:'水壶'}]}})};
    });
    const list=(...childNodes)=>Object.assign(element(),{childNodes,
        appendChild(node){this.childNodes.push(node);},replaceChildren(...nodes){this.childNodes=nodes;}});
    env.window.document.createElement=()=>list();
    const template={content:{firstElementChild:{cloneNode:()=>element()}}};
    const root=catalog('categoryId=a&orderBy=default'), originalURL=root.getAttribute('data-site-read');
    const cards=Array.from({length:8},(_,i)=>element({'data-catalog-id':String(8-i)}));
    const compiled=list(...cards),results=list(compiled),next=element(),pager=list(next),status={textContent:''};
    pager.hidden=false;
    root.querySelector=selector=>({'[data-catalog-results]':results,'template[data-catalog-card]':template,
        '[data-site-status]':status,'[data-catalog-pager]':pager})[selector]||null;
    env.roots.push(root);
    const refresh=async state=>{
        env.window.WPSitePreview={active:true,state};
        await env.window.WPSiteData.refresh(root);
        assert.equal(root.hasAttribute('data-site-error'),state==='service-error',status.textContent);
    };
    const real=()=>{
        assert.equal(results.childNodes[0],compiled);
        assert.deepEqual(compiled.childNodes,cards);
        assert.equal(pager.childNodes[0],next);
        assert.equal(pager.hidden,false);
        assert.equal(status.textContent,'');
        assert.equal(root.getAttribute('data-site-read'),originalURL);
    };
    await refresh('default');real();
    env.click(root,'orderBy=priceDesc&page=');
    await new Promise(resolve=>setImmediate(resolve));
    assert.equal(results.childNodes[0].childNodes.length,2);
    assert.deepEqual(results.childNodes[0].childNodes.map(row=>row.getAttribute('data-catalog-id')),['p2','p1']);
    assert.equal(status.textContent,'');
    assert.equal(requests.length,1);
    const query=new URL(requests[0],env.location);
    assert.equal(query.pathname,'/workbench/preview/catalog');
    assert.equal(query.searchParams.get('sort'),'priceDesc');
    assert.equal(query.searchParams.get('projectId'),'p');
    requests.length=0;
    env.click(root,'orderBy=default&page=');
    await new Promise(resolve=>setImmediate(resolve));
    real();
    // 慢请求跨越下一次切换与恢复首屏，均不能覆盖当前结果。
    const pending=[];
    env.window.WBPreviewCatalog=query=>new Promise(resolve=>pending.push({resolve,query}));
    const toggle=element({'data-catalog-query':'categoryId=&categoryIds=&page=','data-catalog-category':'a'});
    const extra=element({'data-catalog-query':'categoryId=&categoryIds=a,b&page=','data-catalog-category':'b'});
    const tick=()=>new Promise(resolve=>setImmediate(resolve));
    env.click(root,toggle);await tick();
    env.click(root,extra);await tick();
    assert.equal(pending.length,2);
    assert.deepEqual(JSON.parse(new URLSearchParams(pending[0].query).get('filter')),{});
    assert.deepEqual(JSON.parse(new URLSearchParams(pending[1].query).get('filter')),{categoryIds:'b'});
    pending[1].resolve({items:[{id:'b1',name:'登山鞋'}]});await tick();
    pending[0].resolve({items:[{id:'other',name:'旧查询'}]});await tick();
    assert.equal(results.childNodes[0].childNodes[0].getAttribute('data-catalog-id'),'b1');
    env.click(root,extra);await tick();
    env.click(root,toggle);await tick();
    assert.equal(pending.length,3);
    real();
    pending[2].resolve({items:[]});await tick();real();
    assert.equal(root.hasAttribute('data-site-simulated'),false);
    env.window.WBPreviewCatalog=async()=>{throw Error('内部查询错误');};
    env.click(root,toggle);await tick();
    assert.equal(status.textContent,'数据读取失败');
    assert.equal(root.hasAttribute('data-site-error'),true);
    assert.equal(results.childNodes[0],compiled);
    env.click(root,toggle);await tick();real();
    assert.equal(root.hasAttribute('data-site-error'),false);
    for(const state of ['loading','empty','service-error']){
        await refresh(state);
        assert.notEqual(results.childNodes[0],compiled);
        assert.ok(pager.hidden);
        await refresh('default');real();
    }
    const empty=element();
    results.replaceChildren(empty);
    await refresh('default');
    assert.equal(results.childNodes[0],empty);
    assert.deepEqual(requests,[]);
});

test('目录搜索、翻页、报价、回退和两种清空入口均保留当前筛选，不回写隐藏项',()=>{
    const env=setup('https://shop.test/catalog?tracking=x&page=6&brandIds=active&option.color=red#top');
    const root=catalog('brandIds=default&orderBy=priceAsc');
    env.roots.push(root);
    const input=element(),clear=element({'data-catalog-search-clear':''});
    let searchFocused=false;
    input.focus=options=>{searchFocused=options.preventScroll;};
    input.closest=selector=>selector==='[data-site-catalog]'?root:input;
    root.querySelector=selector=>selector==='[data-catalog-pager]'?{}:selector==='[data-catalog-search-form] input[name="q"]'?input:null;
    root.querySelectorAll=selector=>selector==='[data-catalog-search-clear]'?[clear]:selector.includes('data-catalog-search-form')?[input]:[];
    let reads=0;
    const refresh=env.window.WPSiteData.refresh;
    env.window.WPSiteData.refresh=root=>{reads++;return refresh(root);};
    function submit(name,values){
        const form=element({['data-catalog-'+name+'-form']:''});
        form.closest=()=>root;
        form.values=values;
        let prevented=false;
        env.listeners.submit({target:form,preventDefault(){prevented=true;}});
        assert.ok(prevented);
    }
    const params=()=>new URL(root.attrs['data-site-read'],env.location).searchParams;
    const criteria=()=>JSON.parse(params().get('filter'));
    input.value='  50% & 白色  ';
    submit('search',{q:input.value,brandIds:'default',minPrice:'200'});
    env.listeners.search({target:input});
    assert.equal(reads,1);
    assert.equal(input.value,'50% & 白色');
    assert.equal(clear.hidden,false);
    assert.equal(params().get('page'),'1');
    assert.deepEqual(criteria(),{brandIds:'active','option.color':'red'});
    assert.equal(params().get('q'),input.value);
    assert.equal(params().get('sort'),'priceAsc');
    env.click(root,element({'data-catalog-page':'2'}));
    const second=env.location.href;
    assert.equal(params().get('page'),'2');
    assert.equal(params().get('q'),input.value);
    submit('price',{minPrice:'12',maxPrice:'99',brandIds:'default',q:'隐藏项'});
    assert.equal(params().get('page'),'1');
    assert.deepEqual(criteria(),{brandIds:'active','option.color':'red',minPrice:'12',maxPrice:'99'});
    assert.equal(params().get('q'),'50% & 白色');
    env.click(root,clear);
    assert.equal(searchFocused,true);
    assert.equal(input.value,'');
    assert.equal(clear.hidden,true);
    assert.equal(env.location.searchParams.has('q'),false);
    assert.equal(criteria().minPrice,'12');
    env.location.href=second;
    env.listeners.popstate();
    assert.equal(params().get('page'),'2');
    assert.equal(input.value,'50% & 白色');
    assert.equal(clear.hidden,false);
    const before=reads;
    input.value='';
    env.listeners.search({target:input});
    submit('search',{q:''});
    assert.equal(reads,before+1);
    assert.equal(clear.hidden,true);
    assert.equal(params().has('q'),false);
    assert.equal(params().get('page'),'1');
    env.click(root,element({'data-catalog-reset':''}));
    assert.deepEqual(criteria(),{brandIds:'default'});
    assert.equal(env.location.searchParams.get('tracking'),'x');
    assert.equal(env.location.hash,'#top');
});

test('价格滑块双向联动，回退重置未提交区间，提交前校正交叉值',()=>{
    const env=setup('https://shop.test/catalog?minPrice=12&maxPrice=90');
    const root=catalog(),form=element({'data-catalog-price-form':''});
    env.roots.push(root);
    root.querySelectorAll=selector=>selector==='[data-catalog-price-form]'?[form]:[];
    function slider(name){
        return {name,form,min:'0',max:'100',value:'',get valueAsNumber(){return Number(this.value);},nextElementSibling:{},closest(){return this;}};
    }
    const low=slider('minPrice'),high=slider('maxPrice');
    form.closest=()=>root;
    form.querySelector=selector=>selector.includes('minPrice')?low:high;
    form.values={get minPrice(){return low.value;},get maxPrice(){return high.value;}};
    function check(from,to){
        assert.deepEqual([low.value,high.value],[from,to]);
        assert.deepEqual([low.nextElementSibling.value,high.nextElementSibling.value],[from,to]);
    }
    env.listeners.popstate();
    check('12','90');
    low.value='94';
    env.listeners.input({target:low});
    check('94','94');
    high.value='16';
    env.listeners.input({target:high});
    check('16','16');
    env.listeners.popstate();
    check('12','90');
    low.value='95';
    env.listeners.submit({target:form,preventDefault(){}});
    check('95','95');
    assert.deepEqual(JSON.parse(new URL(root.attrs['data-site-read'],env.location).searchParams.get('filter')),{minPrice:'95',maxPrice:'95'});
});

function columnFixture(env,seed='layout=pagedGrid&columns=12') {
    const root=catalog(seed);
    env.roots.push(root);
    const paging=element({'data-catalog-page':'4'});
    const list=element({'data-catalog-query':'layout=list'});
    const grid=Array.from({length:12},(_,i)=>element({'data-catalog-query':'layout=grid&columns='+(i+1)}));
    const toolbar=[list,...grid];
    function items(columns) {
        const values=new Map();
        return Object.assign(element(),{
            authored:{'--catalog-author-columns':columns},
            style:{setProperty:(name,value)=>values.set(name,value),removeProperty:name=>values.delete(name)},
            columns:()=>values.get('--catalog-columns')
        });
    }
    let rows=items('12');
    root.querySelector=selector=>selector==='.sky-product-list-items'?rows:selector==='[data-catalog-pager]'?{}:null;
    root.querySelectorAll=selector=>selector==='[data-catalog-page]'?[paging]:selector.startsWith('[data-catalog-query')?toolbar:[];
    function check(view,active){
        assert.equal(rows.getAttribute('data-catalog-view'),view?view==='list'?'list':'grid':null);
        assert.equal(rows.columns(),view && view!=='list'?'repeat('+view+',minmax(0,1fr))':undefined);
        assert.equal(rows.style.display,undefined);
        assert.equal(rows.style.flexDirection,undefined);
        assert.deepEqual(toolbar.filter(button=>button.classes.has('is-active')),active?[active]:[]);
        for(const button of toolbar) assert.equal(button.getAttribute('aria-current'),button===active?'true':null);
    }
    function search(q) {
        const form=element({'data-catalog-search-form':''});
        form.closest=()=>root;
        form.values={q,layout:'grid',columns:'12'};
        env.listeners.submit({target:form,preventDefault(){}});
    }
    return {root,grid,list,paging,check,search,replace(columns){rows=items(columns);},resize(columns){rows.authored['--catalog-author-columns']=columns;env.listeners.resize();}};
}

test('作者的三端列数只由组件样式控制，搜索、换页、重建和回退不强制写入桌面列数',()=>{
    const env=setup('https://shop.test/catalog?tracking=x#top');
    const {root,grid,list,paging,check,search,resize,replace}=columnFixture(env);
    env.prepared.catalog(root);
    check(null,grid[11]);
    resize('3');
    check(null,grid[2]);
    search('白色');
    check(null,grid[2]);
    env.click(root,paging);
    check(null,grid[2]);
    for(const key of ['layout','columns']) assert.equal(env.location.searchParams.has(key),false);
    assert.equal(env.location.searchParams.get('page'),'4');
    const original=env.location.href;
    let requests=0;
    const refresh=env.window.WPSiteData.refresh;
    env.window.WPSiteData.refresh=r=>{requests++;return refresh(r);};
    for(let n=1;n<=12;n++) {
        env.click(root,grid[n-1]);
        check(String(n),grid[n-1]);
        assert.equal(env.location.searchParams.get('columns'),String(n));
        assert.equal(env.location.searchParams.get('page'),'4');
        assert.equal(new URL(paging.href,original).searchParams.get('columns'),String(n));
    }
    assert.equal(requests,0);
    resize('1');
    check('12',grid[11]);
    replace('1');
    env.prepared.catalog(root);
    check('12',grid[11]);
    search('蓝色');
    env.click(root,paging);
    check('12',grid[11]);
    const custom=env.location.href;
    env.click(root,list);
    check('list',list);
    assert.equal(env.location.searchParams.has('columns'),false);
    assert.equal(env.location.searchParams.get('layout'),'list');
    const listView=env.location.href;
    env.click(root,element({'data-catalog-reset':''}));
    check(null,grid[0]);
    assert.equal(env.location.searchParams.get('tracking'),'x');
    assert.equal(env.location.hash,'#top');
    for(const key of ['layout','columns']) assert.equal(env.location.searchParams.has(key),false);
    for(const [url,view,active] of [[listView,'list',list],[custom,'12',grid[11]],[original,null,grid[0]]]){
        env.location.href=url;
        env.listeners.popstate();
        check(view,active);
    }
});

test('同页目录的换列互不干扰，自动、列表、轮播和非法查询保持各自默认值',()=>{
    const env=setup('https://shop.test/catalog?layout=grid&columns=9');
    const auto=columnFixture(env,'layout=grid&columns=auto');
    const list=columnFixture(env,'layout=list&columns=2');
    auto.replace('auto');
    env.listeners.popstate();
    auto.check(null,null);
    list.check(null,list.list);
    const initial=env.location.href;
    env.click(auto.root,auto.grid[6]);
    env.click(list.root,list.grid[3]);
    auto.search('红色');
    list.search('蓝色');
    auto.check('7',auto.grid[6]);
    list.check('4',list.grid[3]);
    env.click(auto.root,element({'data-catalog-reset':''}));
    auto.check(null,null);
    list.check('4',list.grid[3]);
    assert.equal(env.location.href,initial);
    for(const value of ['0','13','-2','2.5','2);color:red','auto']){
        const single=setup('https://shop.test/catalog?columns='+encodeURIComponent(value));
        const fixture=columnFixture(single);
        single.prepared.catalog(fixture.root);
        fixture.check(null,fixture.grid[11]);
    }
    const single=setup('https://shop.test/catalog?layout=list&columns=4');
    const carousel=columnFixture(single,'layout=carousel&columns=4');
    single.prepared.catalog(carousel.root);
    single.click(carousel.root,carousel.grid[5]);
    carousel.check(null,null);
});

test('预览仅切列或恢复默认时保留编译卡片和地址，不换成模拟数据',async()=>{
    const requests=[];
    const env=setup('https://shop.test/preview?editor=1',url=>{requests.push(url);throw Error('不应读取线上数据');});
    const {root,check,grid,list}=columnFixture(env);
    const initial=env.location.href;
    const select=root.querySelector;
    const rows=select('.sky-product-list-items');
    const results={childNodes:[rows]};
    root.querySelector=selector=>selector==='[data-catalog-results]'?results:select(selector);
    env.window.WPSitePreview={active:true,state:'default'};
    await env.window.WPSiteData.refresh(root);
    env.click(root,grid[4]);
    check('5',grid[4]);
    await env.window.WPSiteData.refresh(root);
    check('5',grid[4]);
    env.click(root,list);
    check('list',list);
    env.click(root,element({'data-catalog-reset':''}));
    await new Promise(resolve=>setImmediate(resolve));
    check(null,grid[11]);
    assert.equal(root.hasAttribute('data-site-error'),false);
    assert.equal(results.childNodes[0],rows);
    assert.equal(env.location.href,initial);
    assert.deepEqual(requests,[]);
});

test('无查询串的静态商品首屏按手机断点高亮，缩放到平板和桌面不发请求、不换卡片',async()=>{
    const reads=[];
    const env=setup('https://shop.test/shop',url=>{reads.push(url);throw Error('不能重复读取静态卡片');});
    const {root,grid,check,resize,replace}=columnFixture(env,'layout=pagedGrid&columns=5');
    replace('2');
    const select=root.querySelector,rows=select('.sky-product-list-items'),card=element({'data-catalog-id':'one'});
    root.querySelector=selector=>selector==='.sky-product-list-items [data-catalog-id]'?card:select(selector);
    grid[4].classes.add('is-active');
    grid[4].setAttribute('aria-current','true');
    env.listeners.DOMContentLoaded();
    check(null,grid[1]);
    resize('3');
    check(null,grid[2]);
    resize('5');
    check(null,grid[4]);
    await new Promise(resolve=>setImmediate(resolve));
    assert.deepEqual(reads,[]);
    assert.equal(root.hasAttribute('aria-busy'),false);
    assert.equal(root.hasAttribute('data-site-error'),false);
    assert.equal(root.querySelector('.sky-product-list-items'),rows);
    assert.equal(env.location.search,'');
});

test('手机目录草稿预览只用有效总数，迟到与失败不污染结果，确认只刷新一次',async()=>{
    const env=setup(), root=catalog(), panel=element(), footer=element(), toggle=element(), apply=element(), badge=element();
    const events={},pending=[],filters=['brandIds=b','tagIds=t'].map(q=>element({'data-catalog-query':q+'&page='}));
    let change,timer,runs=0;
    env.window.setTimeout=fn=>{timer=fn;return 1;};
    env.window.clearTimeout=()=>{timer=null;};
    env.window.fetch=(url,options)=>new Promise(resolve=>pending.push({url,options,resolve}));
    const refresh=env.window.WPSiteData.refresh;
    env.window.WPSiteData.refresh=el=>{runs++;return refresh(el);};
    panel.display='grid';
    panel.addEventListener=(name,fn)=>{events[name]=fn;};
    panel.getBoundingClientRect=()=>({top:0});
    toggle.addEventListener=(_,fn)=>{change=fn;};
    toggle.focus=()=>{};
    footer.closest=()=>panel;
    footer.querySelector=()=>apply;
    apply.textContent='应用';
    apply.dataset={show:'查看 {n} 个结果'};
    root.addEventListener=()=>{};
    root.querySelector=s=>s==='[data-catalog-footer]'?footer:s.startsWith('[data-panel-size]')?toggle:null;
    root.querySelectorAll=s=>s==='[data-catalog-count]'?[badge]:s==='[data-catalog-query]'?filters:[];
    env.prepared.catalog(root);
    const click=target=>{
        target.closest=s=>s==='[data-catalog-sort]'?null:target;
        events.click({button:0,target,preventDefault(){},stopPropagation(){}});
    };
    const respond=(n,total)=>pending[n].resolve({ok:true,json:async()=>({code:200,data:{total}})});
    toggle.checked=true;change();
    click(filters[0]);
    const old=timer();
    click(filters[1]);
    const latest=timer();
    assert.equal(pending[0].options.signal.aborted,true);
    assert.equal(new URL(pending[1].url,env.location).searchParams.get('pageSize'),'1');
    respond(1,7); await latest;
    respond(0,99); await old;
    assert.equal(apply.textContent,'查看 7 个结果');
    assert.equal(badge.textContent,'2');
    assert.equal(runs,0);
    assert.equal(env.location.search,'');
    toggle.checked=false; change();
    assert.equal(badge.textContent,'');
    toggle.checked=true; change();
    click(filters[0]);
    const invalid=timer(); respond(2,null); await invalid;
    assert.equal(apply.textContent,'应用');
    assert.equal(runs,0);
    click(apply);
    assert.equal(runs,1);
    assert.equal(env.location.searchParams.get('brandIds'),'b');
    assert.equal(env.location.searchParams.has('tagIds'),false);
    assert.equal(footer.hidden,true);
});
