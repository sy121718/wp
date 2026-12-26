/* 列表和搜索只消费JSON；作者模板、交互状态与展示格式留在前端。 */

type CatalogItem = import('./browser-contracts.generated.d.ts').PublicCatalogItemResp;
type CatalogData = import('./browser-contracts.generated.d.ts').PublicCatalogResp;
type SearchData = import('./browser-contracts.generated.d.ts').PublicSearchData;

// 一次链接动作：作者默认值与链接自带的查询串。
interface CatalogAction {
    seed: URLSearchParams;
    target: URLSearchParams;
}

// 开关类选项（价格、评分、促销）的选中态。
interface CatalogChoice {
    keys: string[];
    source: URLSearchParams;
    active: boolean;
}

// 目录根元素上挂的跨次调用状态。
interface CatalogRoot extends HTMLElement {
    _catalogBase?: string;
    _catalogPreviewQuery?: URLSearchParams;
    _catalogQuery?: URLSearchParams;
    _catalogPublished?: Map<string | null, Element>;
    _searchReady?: boolean;
}

// 价格区间滑杆：记住上次写入的值以判断是否要重设。
interface CatalogRangeInput extends HTMLInputElement {
    _catalogQueryValue?: string;
}

// 模拟预览的示例条目。
type PreviewItem = CatalogItem & {price: number; category?: string; onSale?: boolean};

(function (global: WBUIGlobalHost) {
    'use strict';
    const uiWords = globalThis.document?.getElementById?.('words-site-catalog')?.dataset;
    var filters = ['categoryId','categoryIds','categoryMode','brandId','brandIds','brandMode','tagId','tagIds','tagMode','onSale','minPrice','maxPrice','minRating'];
    function filterKey(key: string) { return filters.indexOf(key) >= 0 || /^option\.[A-Za-z0-9_-]{1,64}$/.test(key); }
    function safeURL(value: unknown, media?: boolean) {
        if (typeof value !== 'string' || !value.trim()) return '';
        try { var u = new URL(value, global.location.href); return /^https?:$/.test(u.protocol) && (!media || /^https?:\/\//i.test(value)) ? u.href : ''; } catch (_) { return ''; }
    }
    function yuan(cents: unknown) {
        // 非数字与 NaN 原本就被 isSafeInteger 挡下，提前收窄只为类型。
        if (typeof cents !== 'number' || !Number.isSafeInteger(cents)) return '';
        var digits = String(Math.abs(cents)).padStart(3, '0');
        return ((cents < 0 ? '-' : '') + digits.slice(0,-2) + '.' + digits.slice(-2)).replace(/0+$/, '').replace(/\.$/, '');
    }
    // 只读公开目录的字段；没有投影的值不以另一个业务字段冒充。
    function field(item: CatalogItem, path: string | null) {
        var key = String(path || '').replace(/^(item|product)\./, '');
        switch (key) {
        case 'seoTitle': return item.name;
        case 'seoDescription': return item.subtitle;
        case 'price': case 'minPrice': return yuan(item.price);
        case 'maxPrice': case 'comparePrice': return yuan(item[key]);
        case 'priceRange': {
            var min=yuan(item.price), max=yuan(item.maxPrice);
            return min && max && min!==max ? min+' ~ '+max : min;
        }
        case 'images': return Array.isArray(item.images)?item.images.find(Boolean):'';
        case 'id': case 'name': case 'subtitle': case 'slug': case 'url': case 'unit': case 'imageAlt': case 'tags': return item[key];
        default: return '';
        }
    }
    function text(value: unknown) { return Array.isArray(value) ? JSON.stringify(value) : typeof value==='string' ? value.trim() : ''; }
    function price(raw: string | null | undefined, currency: string | null) {
        if(!raw) return '';
        var match=/^(-?\d+)(?:\.(\d{1,2}))?$/.exec(raw);
        return match ? (currency?currency+' ':'')+match[1]+'.'+(match[2]||'').padEnd(2,'0') : (currency||'')+raw;
    }
    function cardHref(root: Element, item: CatalogItem) {
        var value=text(field(item,root.getAttribute('data-catalog-link-field'))), prefix=root.getAttribute('data-catalog-link-prefix')||'';
        if(!value || /^(?:\/\/|\\)/.test(value)) return '';
        // 与首屏一样，绝对地址不套前缀；相对 slug 使用构建时已按语言解析的作者前缀。
        if(!/^(?:[/#]|[a-z][\w+.-]*:)/i.test(value)) value=prefix?prefix.replace(/\/$/,'')+'/'+value:value;
        if(!/^[a-z\d./:?=&%~#+_@-]{1,500}$/i.test(value) || (/^[a-z][\w+.-]*:/i.test(value) && !/^(?:https?:\/\/|mailto:|tel:)/.test(value))) return '';
        return value;
    }
    function base(root: CatalogRoot) {
        // 属性缺失时 getAttribute 给 null，原样交给 URL 构造（会转成 "null"），断言只为通过类型检查。
        var read = root._catalogBase || (root._catalogBase = root.getAttribute('data-site-read') as string);
        return new URL(read,global.location.href);
    }
    function defaults(root: Element) {
        var q=new URLSearchParams(root.getAttribute('data-catalog-default-query') || '');
        ['category','brand','tag'].forEach(function(key){if(!q.has(key+'Ids') && q.has(key+'Id')) q.set(key+'Ids',q.get(key+'Id') as string);});
        return q;
    }
    // 同一页有多张动态目录时，一组地址栏参数无法表达各自的分页与筛选；只更新本实例。
    function urlSynced(): boolean {
        return global.document.querySelectorAll('[data-site-catalog][data-site-read]').length <= 1;
    }
    // 多目录页仍接受地址栏的筛选与排序（用户意图一致），但页码和每页条数各实例自理。
    function locationQueryOf(root: CatalogRoot) {
        var location = new URLSearchParams(global.location.search);
        if (urlSynced()) return location;
        var shared = new URLSearchParams();
        location.forEach(function(value, key) {
            if (filterKey(key) || ['q','orderBy','layout','columns'].indexOf(key) >= 0) shared.set(key, value);
        });
        return shared;
    }
    function current(root: CatalogRoot) {
        var q=defaults(root), locationQuery=root._catalogQuery || root._catalogPreviewQuery || locationQueryOf(root);
        locationQuery.forEach(function(value,key) {
            if (filterKey(key) || ['q','page','pageSize','orderBy','layout','columns'].indexOf(key)>=0) q.set(key,value);
        });
        ['category','brand','tag'].forEach(function(key){if(locationQuery.has(key+'Id') && !locationQuery.has(key+'Ids')) q.set(key+'Ids',locationQuery.get(key+'Id') as string);});
        return q;
    }
    function prepareCatalog(root: CatalogRoot) {
        var u=base(root), q=current(root), filter: Record<string, string> = {};
        try { filter=(JSON.parse(u.searchParams.get('filter') || '{}') || {}) as Record<string, string>; } catch (_) {}
        q.forEach(function(value,key) { if(filterKey(key)) { if(value) filter[key]=value; else delete filter[key]; } });
        u.searchParams.set('filter',JSON.stringify(filter));
        if(q.has('orderBy')) u.searchParams.set('sort',q.get('orderBy')||'default');
        if(q.has('q')) u.searchParams.set('q',q.get('q') as string);
        // 只有模板声明了分页才接受地址栏的页码与条数，否则保留组件的取数上限。
        if(root.querySelector('[data-catalog-pager]')) {
            if(q.has('page')) u.searchParams.set('page',q.get('page') as string);
            if(Number(q.get('pageSize'))>0) u.searchParams.set('pageSize',q.get('pageSize') as string);
        }
        root.setAttribute('data-site-read',u.pathname+u.search);
        syncControls(root);
        var items=root.querySelector<HTMLElement>('.sky-product-list-items');
        if(items) {
            items.style.display=q.get('layout')==='list'?'flex':'grid';
            items.style.flexDirection=q.get('layout')==='list'?'column':'';
            var columns=q.get('columns') || '';
            if(/^[234]$/.test(columns)) items.style.setProperty('--catalog-columns','repeat('+columns+',minmax(0,1fr))'); else items.style.removeProperty('--catalog-columns');
        }
    }
    function action(root: Element, link: Element): CatalogAction {
        var seed=defaults(root);
        var target=new URLSearchParams((link.getAttribute('data-catalog-query')||'').replace(/^\?/,''));
        return {seed:seed,target:target};
    }
    function selection(action: CatalogAction, key: string) {
        var a=(action.seed.get(key)||'').split(',').filter(Boolean), b=(action.target.get(key)||'').split(',').filter(Boolean);
        return a.filter(function(x){return b.indexOf(x)<0;}).concat(b.filter(function(x){return a.indexOf(x)<0;}));
    }
    function toggleChoice(a: CatalogAction, q: URLSearchParams): CatalogChoice | null {
        var keys=a.target.has('minPrice')?['minPrice','maxPrice']:a.target.has('minRating')?['minRating']:a.target.has('onSale')?['onSale']:[];
        if(!keys.length) return null;
        // 首屏已选中时其静态链接表示取消；仍从作者默认值恢复这个选项本身。
        var source=keys.some(k=>a.target.get(k))?a.target:a.seed;
        return {keys:keys,source:source,active:keys.every(k=>(q.get(k)||'')===(source.get(k)||''))};
    }
    function changeQuery(root: CatalogRoot, link: Element) {
        var q=current(root), a=action(root,link), choice=toggleChoice(a,q), explicitPage=a.target.has('page') && a.target.get('page');
        a.target.forEach(function(value,key) {
            if(choice?.keys.includes(key)) {q.set(key,choice.active?'':choice.source.get(key)||'');return;}
            if(/^(categoryIds|brandIds|tagIds|option\.)/.test(key)) {
                var tree=link.getAttribute('data-catalog-category');
                var toggles=tree ? tree.split(',') : selection(a,key), selected=(q.get(key)||'').split(',').filter(Boolean);
                var remove=tree ? selected.includes(toggles[0]) : toggles.length>0 && toggles.every(function(x){return selected.indexOf(x)>=0;});
                if(key==='categoryIds' && root.getAttribute('data-catalog-category-single')==='true') selected=remove?[]:toggles;
                else if(!toggles.length) selected=value.split(',').filter(Boolean);
                else toggles.forEach(function(x){ var at=selected.indexOf(x); if(remove && at>=0) selected.splice(at,1); else if(!remove && at<0) selected.push(x); });
                q.set(key,selected.join(','));
            } else q.set(key,value);
        });
        if(!explicitPage) q.set('page','1');
        return q;
    }
    function syncControls(root: CatalogRoot) {
        var q=current(root);
        root.querySelectorAll('[data-catalog-query]').forEach(function(link){
            var tree=link.getAttribute('data-catalog-category');
            if(tree) {
                var node=link.closest('li') as Element, selected=(q.get('categoryIds')||'').split(','), single=root.getAttribute('data-catalog-category-single')==='true';
                // 首屏的状态只汇总已渲染层级；点击父项仍能切换深度限制外的后代。
                var ids=Array.from(node.querySelectorAll('[data-catalog-category]'),child=>(child.getAttribute('data-catalog-category') as string).split(',')[0]);
                var all=single?selected.includes(ids[0]):ids.every(id=>selected.includes(id));
                var partial=!single && !all && ids.some(id=>selected.includes(id));
                var state=all?'all':partial?'partial':'none';
                var first=node.firstElementChild;
                if(node.getAttribute('data-state')!==state && first?.tagName==='DETAILS') (first as HTMLDetailsElement).open=state!=='none';
                node.setAttribute('data-state',state);link.classList.toggle('is-active',all);link.classList.toggle('is-partial',partial);
                if(all) link.setAttribute('aria-current','true');else link.removeAttribute('aria-current');
                link.setAttribute('aria-checked',all?'true':partial?'mixed':'false');
                var box=link.querySelector<HTMLInputElement>('input');if(box){box.checked=all;box.indeterminate=partial;}
                return;
            }
            var a=action(root,link), active=true, count=0;
            a.target.forEach(function(value,key){if(key==='page') return;count++;
                if(/^(categoryIds|brandIds|tagIds|option\.)/.test(key)) {var chosen=(q.get(key)||'').split(','), values=selection(a,key);active=active && values.length>0 && values.every(function(x){return chosen.indexOf(x)>=0;});}
                else active=active && (q.get(key)||'')===value;
            });
            var choice=toggleChoice(a,q);
            active=choice?choice.active:active && count>0;link.classList.toggle('is-active',active);
            if(active) link.setAttribute('aria-current','true');else link.removeAttribute('aria-current');
        });
        root.querySelectorAll<CatalogRangeInput>('[data-catalog-price-form] input[type="range"]').forEach(function(input){
            var value=q.get(input.name) || (input.name==='minPrice'?input.min:input.max);
            if(input._catalogQueryValue!==value) {input.value=value;input._catalogQueryValue=value;}
            (input.nextElementSibling as HTMLInputElement).value=input.value;
        });
    }
    function navigate(root: CatalogRoot, q: URLSearchParams, push: boolean) {
        if(global.WPSitePreview?.active) {root._catalogPreviewQuery=q;return global.WPSiteData!.refresh(root);}
        // 多目录页把查询留在各自实例上，单目录页仍用地址栏表达可分享的分页状态。
        if(urlSynced()) {root._catalogQuery=undefined;} else {root._catalogQuery=q;}
        var u=new URL(global.location.href);
        q.forEach(function(value,key){u.searchParams.set(key,value);});
        if(push && urlSynced()) global.history.pushState(null,'',u.pathname+u.search+u.hash);
        return global.WPSiteData!.refresh(root);
    }
    function publicField(item: CatalogItem, binding: string | null) {
        var key=String(binding||'').replace(/^(item|product)\./,'');
        return ['seoTitle','seoDescription','minPrice','priceRange'].includes(key) || Object.hasOwn(item,key);
    }
    function catalog(rootEl: Element, data: unknown) {
        var root=rootEl as CatalogRoot;
        var host=root.querySelector('[data-catalog-results]'), template=root.querySelector<HTMLTemplateElement>('template[data-catalog-card]');
        if(!host || !template) return;
        var payload=data as CatalogData | null | undefined;
        if(!payload || !Array.isArray(payload.items)) throw new Error((uiWords?.catalogInvalid || '无效的商品目录数据'));
        var list=global.document.createElement('ul'); list.className='sky-product-list-items';
        if(!root._catalogPublished) {
            root._catalogPublished=new Map();
            host.querySelectorAll('[data-catalog-id]').forEach(node=>root._catalogPublished!.set(node.getAttribute('data-catalog-id'),node));
        }
        payload.items.forEach(function(item) {
            var row=template!.content.firstElementChild!.cloneNode(true) as HTMLElement, currency=root.getAttribute('data-catalog-currency');
            var published=root._catalogPublished!.get(item.id);
            // 有意不扩大公开 API：仅从同 ID 已发布卡片复用公开投影之外的展示值。
            function prior(binding: string | null, selector: string) {return binding && published && !publicField(item,binding) ? published.querySelector(selector) : null;}
            var binding=root.getAttribute('data-catalog-link-field');
            var href=global.WPSitePreview?.active ? '' : prior(binding,'a[href]')?.getAttribute('href') || cardHref(root,item), title='';
            row.querySelectorAll('[data-catalog-value]').forEach(function(node){
                var binding=node.getAttribute('data-catalog-value');title=prior(binding,'.sky-product-list-title')?.textContent||text(field(item,binding));
                node.textContent=title;if(!title) node.parentElement?.remove();
            });
            row.querySelectorAll('[data-catalog-link]').forEach(function(node){if(href) node.setAttribute('href',href); else node.removeAttribute('href');});
            row.querySelectorAll<HTMLImageElement>('[data-catalog-image]').forEach(function(node){
                var binding=node.getAttribute('data-catalog-image'), alt=node.getAttribute('data-catalog-alt'), value=field(item,binding);
                var image=safeURL(prior(binding,'img')?.getAttribute('src') || (Array.isArray(value)?value.find(Boolean):value),true);
                if(!image) {node.parentElement!.remove();return;}
                node.src=image;node.alt=prior(alt,'img')?.getAttribute('alt') || text(field(item,alt)) || title;
            });
            row.querySelectorAll('[data-catalog-price]').forEach(function(node){
                var binding=node.getAttribute('data-catalog-price');
                node.textContent=prior(binding,'.'+node.className)?.textContent || price(text(field(item,binding)),currency);
                if(!node.textContent) (node.className==='sky-product-list-price' ? node.parentElement! : node).remove();
            });
            row.querySelectorAll('[data-catalog-tags]').forEach(function(node){
                var binding=node.getAttribute('data-catalog-tags'),saved=prior(binding,'.sky-product-list-tags'),rawTags=field(item,binding);
                var tags: string[]=saved ? Array.from(saved.children,t=>t.textContent as string) : Array.isArray(rawTags)?rawTags.map(v=>String(v)):rawTags?[String(rawTags)]:[];
                tags.forEach(function(value){var tag=global.document.createElement('li');tag.className='sky-product-list-tag';tag.textContent=String(value);node.appendChild(tag);});
                if(!tags.length) node.remove();
            });
            // 新品标：服务端按工程设置写好 isNew=1，这里只按事实切换显隐。
            row.querySelectorAll<HTMLElement>('[data-catalog-new]').forEach(function(node){
                if((item as CatalogItem).isNew===true) node.hidden=false; else node.remove();
            });
            list.appendChild(row);
        });
        host.replaceChildren(list);
        if(payload.items.length===0) {var empty=global.document.createElement('p');empty.className='sky-product-list-empty';empty.textContent=root.getAttribute('data-catalog-empty')||'';host.replaceChildren(empty);}
        var pager=root.querySelector<HTMLElement>('[data-catalog-pager]');
        if(pager) {
            var paging = payload.pagination;
            pager.replaceChildren();
            pager.hidden = !paging?.HasPagination;
            function pageLink(page: number,label: string | null) {var a=global.document.createElement('a'),q=current(root);q.set('page',String(page));a.className='sky-product-list-page';a.href='?'+q.toString();a.setAttribute('data-catalog-page',String(page));a.textContent=label;pager!.appendChild(a);}
            if(paging?.HasPrev) pageLink(paging.PrevPage,root.getAttribute('data-catalog-prev'));
            if (paging?.HasPagination) {
                var count=global.document.createElement('span');count.className='sky-product-list-page-current';count.setAttribute('aria-current','page');count.textContent=String(paging.Page)+' / '+String(paging.Pages);pager.appendChild(count);
            }
            if(paging?.HasNext) pageLink(paging.NextPage,root.getAttribute('data-catalog-next'));
        }
        var status=root.querySelector('[data-site-status]');if(status) status.textContent='';
        prepareCatalog(root);
    }
    function prepareSearch(root: CatalogRoot) {
        var u=base(root), input=root.querySelector<HTMLInputElement>('[name="q"]');
        if(!root._searchReady) {if(input) input.value=new URLSearchParams(global.location.search).get('q')||'';root._searchReady=true;}
        u.searchParams.set('q',input?input.value:'');root.setAttribute('data-site-read',u.pathname+u.search);
    }
    function search(root: Element, data: unknown) {
        var host=root.querySelector('[data-search-results]'), template=root.querySelector<HTMLTemplateElement>('template[data-search-hit]');
        if(!host || !template) return;
        var payload=data as SearchData | null | undefined;
        if(!payload || !Array.isArray(payload.articles) || !Array.isArray(payload.products)) throw new Error((uiWords?.searchInvalid || '无效的搜索数据'));
        var list=global.document.createElement('ul');list.className='sky-search-list';
        [...payload.articles, ...payload.products].forEach(function(hit){
            var href=safeURL(hit.url,false);if(!href) return;
            var row=template!.content.firstElementChild!.cloneNode(true) as HTMLElement,title=row.querySelector<HTMLAnchorElement>('.sky-search-title')!,excerpt=row.querySelector<HTMLElement>('.sky-search-excerpt')!;
            if(!global.WPSitePreview?.active) title.href=href;title.textContent='title' in hit ? hit.title : hit.name;
            var raw=('excerpt' in hit ? hit.excerpt : hit.subtitle).trim(), chars=Array.from(raw);excerpt.textContent=chars.slice(0,120).join('')+(chars.length>120?'…':'');excerpt.hidden=!raw;
            list.appendChild(row);
        });
        host.replaceChildren(list);
        var input=root.querySelector<HTMLInputElement>('[name="q"]'),query=input?input.value.trim():'',status=root.querySelector('[data-site-status]');
        if(status) status.textContent=list.childElementCount?'':(query?(root.getAttribute('data-search-no-results')||'').replace('%s',query):root.getAttribute('data-search-empty')||'');
    }
    global.WPSiteData!.register('catalog',catalog,function(input){prepareCatalog(input as CatalogRoot);});
    global.WPSiteData!.register('search',search,function(input){prepareSearch(input as CatalogRoot);});
    // 模拟态只走同一控件的渲染器，不查询目录、不生成真实商品或搜索导航。
    var readStates=['default','loading','empty','service-error'];
    function previewStatus(root: CatalogRoot,state: string,message: string) {
        var status=root.querySelector('[data-site-status]');
        if(status) status.textContent=message;
        if(state==='service-error') root.setAttribute('data-site-error','true');else root.removeAttribute('data-site-error');
    }
    function previewBlocked(root: CatalogRoot,state: string,selector: string) {
        if(state!=='loading' && state!=='service-error') return false;
        root.querySelector(selector)!.replaceChildren();
        var pager=root.querySelector<HTMLElement>('[data-catalog-pager]');if(pager) pager.hidden=true;
        previewStatus(root,state,state==='loading'?(uiWords?.demoReading || '模拟预览：正在读取…'):(uiWords?.demoReadError || '模拟预览：读取失败'));return true;
    }
    global.WPSiteData!.registerPreview('catalog',function(rootEl,state){
        var root=rootEl as CatalogRoot;
        prepareCatalog(root);if(previewBlocked(root,state,'[data-catalog-results]')) return;
        var q=current(root), min=Number(q.get('minPrice')||0), max=q.get('maxPrice');
        var leaves=Array.from(root.querySelectorAll('[data-catalog-category]'),node=>node.getAttribute('data-catalog-category') as string).filter(ids=>!ids.includes(','));
        var items: PreviewItem[]=[{id:'preview-book',name:(uiWords?.demoBook || '模拟商品：笔记本'),subtitle:(uiWords?.demoStationery || '模拟文具'),slug:'preview-book',url:'#',images:[],imageAlt:'',unit:'',comparePrice:null,price:1900,maxPrice:1900,tags:[(uiWords?.demoSample || '模拟样品')],category:leaves[0],onSale:true,isNew:false},
            {id:'preview-lamp',name:(uiWords?.demoLamp || '模拟商品：台灯'),subtitle:(uiWords?.demoLighting || '模拟照明'),slug:'preview-lamp',url:'#',images:[],imageAlt:'',unit:'',comparePrice:null,price:12900,maxPrice:12900,tags:[(uiWords?.demoSample || '模拟样品')],category:leaves[1],isNew:false}];
        items=state==='empty'?[]:items.filter(item=>{
            if(item.price/100<min || (max && item.price/100>Number(max)) || (q.get('onSale')==='true' && !item.onSale)) return false;
            if(q.get('q') && !item.name.includes(q.get('q') as string)) return false;
            if(q.get('categoryIds') && !(q.get('categoryIds') as string).split(',').includes(item.category as string)) return false;
            // 示例未声明的品牌、标签、评分或属性不能冒充匹配成功。
            return !Array.from(q).some(([key,value])=>value && /^(?:brandIds?|tagIds?|minRating$|option\.)/.test(key));
        });
        if(['priceDesc','newest'].includes(q.get('orderBy') as string)) items.reverse();
        // 预览只展示本地样本，实际分页来自站点目录接口。
        catalog(root,{items:items,total:items.length});
        previewStatus(root,state,items.length?(uiWords?.demoProducts || '模拟预览：示例商品'):(uiWords?.demoNoProducts || '模拟预览：没有匹配的商品'));
    },readStates);
    global.WPSiteData!.registerPreview('search',function(rootEl,state){
        var root=rootEl as CatalogRoot;
        prepareSearch(root);if(previewBlocked(root,state,'[data-search-results]')) return;
        var query=root.querySelector<HTMLInputElement>('[name="q"]')!.value.trim();
        var sample: NonNullable<SearchData['articles']>=[{id:'preview-book',title:(uiWords?.demoFindBook || '模拟搜索：笔记本'),excerpt:(uiWords?.demoBookInfo || '模拟文具示例'),url:'#'},{id:'preview-lamp',title:(uiWords?.demoFindLamp || '模拟搜索：台灯'),excerpt:(uiWords?.demoLampInfo || '模拟照明示例'),url:'#'}];
        var hits=state==='empty'||!query ? [] : sample.filter(hit=>(hit.title+hit.excerpt).includes(query));
        search(root,{articles:hits,products:[]});
        var status=root.querySelector('[data-site-status]')!;previewStatus(root,state,(uiWords?.demoSearchMsg || '模拟预览：{result}').replace('{result}', () => String(status.textContent || (uiWords?.demoResults || '示例搜索结果'))));
    },readStates);
    global.document.addEventListener('click',function(event){
        var mouse=event as MouseEvent;
        var link=(mouse.target as Element).closest('[data-catalog-query],[data-catalog-page]');if(!link || mouse.button!==0 || mouse.metaKey || mouse.ctrlKey || mouse.shiftKey || mouse.altKey) return;
        var root=link.closest('[data-site-catalog]') as CatalogRoot | null;if(!root) return;
        mouse.preventDefault();var q=link.hasAttribute('data-catalog-page')?current(root):changeQuery(root,link);
        if(link.hasAttribute('data-catalog-page')) q.set('page',link.getAttribute('data-catalog-page') as string);
        navigate(root,q,true);
    });
    global.document.addEventListener('input',function(event){
        var slider=(event.target as Element).closest<HTMLInputElement>('[data-catalog-price-form] input[type="range"]');
        if(slider) (slider.nextElementSibling as HTMLInputElement).value=slider.value;
    });
    global.document.addEventListener('submit',function(event){
        var form=event.target as HTMLFormElement;
        if(form.hasAttribute('data-site-search-form')) {event.preventDefault();var root=form.closest('[data-site-search]') as Element | null;
            if(!global.WPSitePreview?.active) {var u=new URL(global.location.href);u.searchParams.set('q',form.querySelector<HTMLInputElement>('[name="q"]')!.value);global.history.pushState(null,'',u.pathname+u.search+u.hash);}
            global.WPSiteData!.refresh(root as Element);}
        if(form.hasAttribute('data-catalog-price-form')) {event.preventDefault();var catalogRoot=form.closest('[data-site-catalog]') as CatalogRoot,q=current(catalogRoot);new FormData(form).forEach(function(value,key){if(filterKey(key)) q.set(key,String(value));});q.set('page','1');navigate(catalogRoot,q,true);}
    });
    global.addEventListener('popstate',function(){global.document.querySelectorAll('[data-site-catalog],[data-site-search]').forEach(function(root){if(root.hasAttribute('data-site-search')) (root as CatalogRoot)._searchReady=false;global.WPSiteData!.refresh(root);});});
})(window as WBUIGlobalHost);
