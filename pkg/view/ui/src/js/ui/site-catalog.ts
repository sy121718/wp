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
    _restoreCatalogPreview?: () => void;
    _catalogQuery?: URLSearchParams;
    _catalogPublished?: Map<string | null, Element>;
    _searchReady?: boolean;
    _catalogDraft?: { query: URLSearchParams; reset: boolean; controller: AbortController };
    _syncPanel?: () => void;
}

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
    function catalogKey(key: string) {
        return filterKey(key) || ['q','page','pageSize','orderBy','layout','columns'].includes(key);
    }
    // 多目录页共用地址栏的筛选与排序，视图和分页属于各自实例。
    function locationQueryOf() {
        var location = new URLSearchParams(global.location.search);
        if (urlSynced()) return location;
        var shared = new URLSearchParams();
        location.forEach(function(value, key) {
            if (filterKey(key) || ['q','orderBy'].indexOf(key) >= 0) shared.set(key, value);
        });
        return shared;
    }
    function viewChoice(q: URLSearchParams) {
        if(q.get('layout')==='list') return 'list';
        const columns=q.get('columns') || '';
        return /^(?:[1-9]|1[0-2])$/.test(columns) ? columns : '';
    }
    // 编译值由组件 CSS 按设备决定，只在查询串中保留访客明确选择的视图。
    function setView(q: URLSearchParams, choice: string) {
        q.delete('layout');
        q.delete('columns');
        if(!choice) return;
        q.set('layout',choice==='list'?'list':'grid');
        if(choice!=='list') q.set('columns',choice);
    }
    function current(root: CatalogRoot) {
        const q=defaults(root), source=root._catalogQuery || root._catalogPreviewQuery || locationQueryOf();
        setView(q,q.get('layout')==='carousel'?'':viewChoice(source));
        source.forEach(function(value,key) {
            if (key!=='layout' && key!=='columns' && catalogKey(key)) q.set(key,value);
        });
        ['category','brand','tag'].forEach(function(key){if(source.has(key+'Id') && !source.has(key+'Ids')) q.set(key+'Ids',source.get(key+'Id') as string);});
        return q;
    }
    function syncView(root: CatalogRoot, q: URLSearchParams, draft=false) {
        const seed=defaults(root);
        if(seed.get('layout')==='carousel') return;
        const choice=viewChoice(q);
        const items=root.querySelector<HTMLElement>('.sky-product-list-items');
        if(items && !draft) {
            if(choice) items.setAttribute('data-catalog-view',choice==='list'?'list':'grid');
            else items.removeAttribute('data-catalog-view');
            if(choice && choice!=='list') items.style.setProperty('--catalog-columns','repeat('+choice+',minmax(0,1fr))');
            else items.style.removeProperty('--catalog-columns');
            if(choice) items.style.setProperty('--sky-stagger-columns',choice==='list'?'1':choice);
            else items.style.removeProperty('--sky-stagger-columns');
        }
        const links=root.querySelectorAll('[data-catalog-query*="layout="]');
        if(!links.length) return;
        // 工具栏跟随组件当前断点，不在脚本中再维护一套设备分界值。
        const authored=seed.get('layout')==='list'?'list':items && globalThis.getComputedStyle?.(items).getPropertyValue('--catalog-author-columns').trim();
        const active=choice || authored || viewChoice(seed);
        links.forEach(link=>{
            const selected=!!active && active===viewChoice(action(root,link).target);
            link.classList.toggle('is-active',selected);
            if(selected) link.setAttribute('aria-current','true'); else link.removeAttribute('aria-current');
        });
    }
    function catalogURL(root: CatalogRoot, q: URLSearchParams) {
        var u=base(root), filter: Record<string, string> = {};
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
        return u;
    }
    function prepareCatalog(root: CatalogRoot) {
        const q=current(root), u=catalogURL(root,q);
        root.setAttribute('data-site-read',u.pathname+u.search);
        syncControls(root);
        syncView(root,q);
        return u.searchParams;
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
    function changeQuery(root: CatalogRoot, link: Element, q=current(root)) {
        var a=action(root,link), choice=toggleChoice(a,q), explicitPage=a.target.has('page') && a.target.get('page');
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
    function syncPrice(form: HTMLFormElement, moved?: HTMLInputElement, q?: URLSearchParams) {
        const low=form.querySelector<HTMLInputElement>('input[type="range"][name="minPrice"]');
        const high=form.querySelector<HTMLInputElement>('input[type="range"][name="maxPrice"]');
        if(!low || !high) return;
        if(q) {
            low.value=q.get('minPrice') || low.min;
            high.value=q.get('maxPrice') || high.max;
        }
        if(low.valueAsNumber>high.valueAsNumber) {
            if(moved===high) low.value=high.value;
            else high.value=low.value;
        }
        for(const input of [low,high]) {
            const output=input.nextElementSibling as HTMLOutputElement | null;
            if(output) output.value=input.value;
        }
    }
    function syncControls(root: CatalogRoot, q=current(root)) {
        const keyword=q.get('q') || '';
        root.querySelectorAll<HTMLInputElement>('[data-catalog-search-form] input[name="q"]').forEach(input=>{
            if(input.value!==keyword) input.value=keyword;
        });
        root.querySelectorAll<HTMLElement>('[data-catalog-search-clear]').forEach(link=>{link.hidden=!keyword;});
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
            if(a.target.has('layout')) return;
            a.target.forEach(function(value,key){if(key==='page') return;count++;
                if(/^(categoryIds|brandIds|tagIds|option\.)/.test(key)) {var chosen=(q.get(key)||'').split(','), values=selection(a,key);active=active && values.length>0 && values.every(function(x){return chosen.indexOf(x)>=0;});}
                else if (key==='orderBy') active=active && (q.get(key)||'default')===(value||'default');
                else active=active && (q.get(key)||'')===value;
            });
            var choice=toggleChoice(a,q);
            active=choice?choice.active:active && count>0;link.classList.toggle('is-active',active);
            if(active) link.setAttribute('aria-current','true');else link.removeAttribute('aria-current');
        });
        syncToolbar(root,q);
        const sort=root.querySelector<HTMLElement>('[data-catalog-sort-current]');
        if(sort) sort.textContent=root.querySelector('[data-catalog-sort] [aria-current]')?.textContent || '';
        root.querySelectorAll<HTMLFormElement>('[data-catalog-price-form]').forEach(form=>syncPrice(form,undefined,q));
    }
    // 筛选计数按实际可移除的条件计，价格上下限合并，单值和多值别名只计一次。
    function filterCount(q: URLSearchParams) {
        let count=Number(Boolean(q.get('minPrice') || q.get('maxPrice')));
        q.forEach((value,key)=>{
            if(!value || !filterKey(key) || ['minPrice','maxPrice'].includes(key) || key.endsWith('Mode')) return;
            if(/^(category|brand|tag)Id$/.test(key) && q.has(key+'s')) return;
            count+=value.split(',').filter(Boolean).length;
        });
        return count;
    }
    function syncToolbar(root: CatalogRoot, q: URLSearchParams) {
        const price=root.querySelector<HTMLButtonElement>('[data-catalog-price-sort]');
        if(price) {
            const order=q.get('orderBy');
            const next=order==='priceAsc'?'priceDesc':'priceAsc';
            const option=root.querySelector<HTMLAnchorElement>('[data-catalog-sort] a[data-catalog-query*="orderBy='+next+'"]');
            price.hidden=!option;
            if(option) {
                price.querySelector('span')!.textContent=order==='priceAsc'?'↑':order==='priceDesc'?'↓':'↕';
                price.setAttribute('aria-pressed',String(order==='priceAsc' || order==='priceDesc'));
                price.setAttribute('aria-label',option.textContent || '');
                price.onclick=()=>option.click();
            }
        }
        const count=filterCount(q);
        root.querySelectorAll<HTMLElement>('[data-catalog-count]').forEach(b=>{ b.textContent=count?String(count):''; });
        if(!root._syncPanel) mountPanel(root);
    }
    function mountPanel(root: CatalogRoot) {
        const footer=root.querySelector<HTMLElement>('[data-catalog-footer]');
        const toggle=root.querySelector<HTMLInputElement>('[data-panel-size]:not([data-panel-size="wide"]) input');
        if(!footer || !toggle) return;
        const panel=footer.closest<HTMLElement>('.sky-product-list-catalog')!;
        const apply=footer.querySelector<HTMLButtonElement>('[data-catalog-apply]')!;
        const label=apply.textContent;
        function close() {
            root._catalogDraft?.controller.abort();
            root._catalogDraft=undefined;
            footer!.hidden=true;
        }
        function preview(query: URLSearchParams,reset=false) {
            root._catalogDraft?.controller.abort();
            const abort=new AbortController();
            root._catalogDraft={query,reset,controller:abort};
            apply.textContent=label;
            apply.removeAttribute('title');
            apply.setAttribute('aria-busy','true');
            syncControls(root,query);
            syncView(root,query,true);
            const timer=global.setTimeout(async ()=>{
                if(!root.isConnected) return;
                try {
                    const u=catalogURL(root,query);
                    u.searchParams.set('page','1');
                    u.searchParams.set('pageSize','1');
                    if(u.origin!==global.location.origin || u.pathname!=='/api/site/product/catalog') throw new Error(uiWords?.catalogInvalid);
                    const data=global.WPSitePreview?.active ? await readPreviewCatalog(u.searchParams) :
                        await readCatalogData(u.pathname+u.search,abort.signal);
                    if(abort.signal.aborted || !root.isConnected) return;
                    const total=(data as CatalogData | null)?.total;
                    if(typeof total!=='number' || !Number.isSafeInteger(total) || total<0) throw new Error(uiWords?.catalogInvalid);
                    apply.textContent=apply.dataset.show!.replace('{n}',String(total));
                } catch {
                    if(abort.signal.aborted || !root.isConnected) return;
                    apply.title=global.document.getElementById?.('words-site-data')?.dataset.siteReadFailed || '数据读取失败';
                    root.dispatchEvent(new CustomEvent('site:data:error',{bubbles:true,detail:{message:apply.title}}));
                } finally {
                    if(!abort.signal.aborted) apply.removeAttribute('aria-busy');
                }
            },250);
            abort.signal.addEventListener('abort',()=>global.clearTimeout(timer),{once:true});
        }
        const sync=()=>{
            const opened=toggle.checked && getComputedStyle(panel).display==='grid';
            if(opened && !root._catalogDraft) {
                footer.hidden=false;
                preview(current(root));
            } else if(!opened && root._catalogDraft) {
                close();
                syncControls(root);
                syncView(root,current(root));
            }
        };
        root._syncPanel=sync;
        toggle.addEventListener('change',()=>{
            sync();
            if(root._catalogDraft && panel.getBoundingClientRect().top<0) panel.scrollIntoView({block:'start'});
        });
        panel.addEventListener('click',event=>{
            const draft=root._catalogDraft;
            if(!draft || event.button!==0 || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return;
            const target=(event.target as Element).closest('[data-catalog-query],[data-catalog-reset],[data-catalog-apply]');
            if(!target) return;
            const menu=target.closest<HTMLDetailsElement>('[data-catalog-sort]');
            if(menu) {
                menu.open=false;
                menu.querySelector('summary')?.focus({preventScroll:true});
            }
            event.preventDefault();
            event.stopPropagation();
            if(target===apply) {
                close();
                toggle.checked=false;
                toggle.focus({preventScroll:true});
                navigate(root,draft.query,draft.reset?'reset':'query');
            } else if(target.hasAttribute('data-catalog-reset')) {
                const seed=defaults(root);
                seed.set('page','1');
                setView(seed,'');
                preview(seed,true);
            } else {
                const next=new URLSearchParams(draft.query);
                const actionQuery=action(root,target).target;
                if(actionQuery.has('layout')) setView(next,viewChoice(actionQuery));
                else changeQuery(root,target,next);
                preview(next);
            }
        });
        panel.addEventListener('submit',event=>{
            if(root._catalogDraft && (event.target as Element).matches('[data-catalog-price-form]')) {
                event.preventDefault();
                event.stopPropagation();
            }
        });
        panel.addEventListener('input',event=>{
            const draft=root._catalogDraft;
            const input=(event.target as Element).closest<HTMLInputElement>('[data-catalog-price-form] input[type="range"]');
            if(!draft || !input?.form) return;
            syncPrice(input.form,input);
            const fields=new FormData(input.form);
            const next=new URLSearchParams(draft.query);
            for(const key of ['minPrice','maxPrice']) next.set(key,String(fields.get(key)));
            next.set('page','1');
            preview(next);
        });
        panel.addEventListener('keydown',event=>{
            if(event.key==='Escape' && root._catalogDraft && !(event.target as Element).closest('[data-catalog-sort][open]')) {
                toggle.checked=false;
                sync();
                toggle.focus({preventScroll:true});
            }
        });
        root.addEventListener('wb:node-dispose',close);
        sync();
    }
    function cancelDraft(root: CatalogRoot) {
        if(root._catalogDraft) {
            const toggle=root.querySelector<HTMLInputElement>('[data-panel-size]:not([data-panel-size="wide"]) input');
            if(toggle) toggle.checked=false;
            root._syncPanel?.();
        }
    }
    function navigate(root: CatalogRoot, q: URLSearchParams, mode: 'query' | 'view' | 'reset'='query') {
        cancelDraft(root);
        if(global.WPSitePreview?.active) {
            root._catalogPreviewQuery=mode==='reset'?undefined:q;
        } else if(!urlSynced()) {
            root._catalogQuery=q;
        } else {
            root._catalogQuery=undefined;
            const u=new URL(global.location.href);
            for(const key of Array.from(u.searchParams.keys())) {
                if(catalogKey(key) && (mode==='reset' || !q.has(key))) u.searchParams.delete(key);
            }
            q.forEach(function(value,key){
                if(key==='q' && !value && !defaults(root).get('q')) u.searchParams.delete(key);
                else u.searchParams.set(key,value);
            });
            if(u.href!==global.location.href) global.history.pushState(null,'',u.pathname+u.search+u.hash);
        }
        if(mode==='view') {
            // 切列不换数据，保留当前页、卡片节点、未提交的筛选和正在加载的请求。
            syncView(root,q);
            root.querySelectorAll<HTMLAnchorElement>('[data-catalog-page]').forEach(link=>{
                const next=new URLSearchParams(q);
                next.set('page',link.getAttribute('data-catalog-page')!);
                link.href='?'+next.toString();
            });
            return;
        }
        return global.WPSiteData!.refresh(root);
    }
    function publicField(item: CatalogItem, binding: string | null) {
        var key=String(binding||'').replace(/^(item|product)\./,'');
        return ['seoTitle','seoDescription','minPrice','priceRange'].includes(key) || Object.hasOwn(item,key);
    }
    // 只填充作者卡片的已声明槽位。字段来自公开投影，写入限制为纯文本或核验后的地址。
    function fillCard(root: CatalogRoot, template: HTMLTemplateElement, row: HTMLElement, item: CatalogItem,
                      published: Element | undefined, href: string, currency: string | null) {
        const hidePrices = root.hasAttribute('data-catalog-hide-prices');
        const read = (path: string) => {
            switch (path) {
            case 'url': return href;
            case 'defaultImage': return text(field(item, root.getAttribute('data-catalog-image-field') || 'images'));
            case 'price': return hidePrices ? '' : price(text(field(item, root.getAttribute('data-catalog-price-field') || 'priceRange')), currency);
            case 'comparePrice': return hidePrices ? '' : price(text(field(item, root.getAttribute('data-catalog-compare-field') || 'comparePrice')), currency);
            case 'priceRange': case 'minPrice': case 'maxPrice': return hidePrices ? '' : text(field(item, path));
            case 'name': return text(field(item, root.getAttribute('data-catalog-title-field') || 'name'));
            default: return text(field(item, path));
            }
        };
        row.dataset.catalogId = item.id;
        if (row.hasAttribute('data-quick-view-card')) {
            row.dataset.quickId=item.id;
            row.dataset.quickTitle=read('name');
            row.dataset.quickImage=safeURL(read('defaultImage'),true);
            row.dataset.quickPrice=read('price');
            row.dataset.quickCompare=read('comparePrice');
            row.dataset.quickUrl=href;
        }
        template.content.querySelectorAll<HTMLElement>('[data-card-node]').forEach(spec => {
            const id=spec.dataset.cardNode || '';
            if (!/^[A-Za-z0-9_-]+$/.test(id)) return;
            const selector='.sky-c-'+id, el=row.querySelector<HTMLElement>(selector);
            if (!el) return;
            const path=(spec.dataset.cardField||'').replace(/^(item|product)\./,''), prop=spec.dataset.cardProp;
            const raw=read(path);
            if (!raw && !publicField(item,path) && path!=='defaultImage' && !hidePrices) {
                const prior=published?.querySelector(selector);
                if (prior) {el.replaceWith(prior.cloneNode(true));return;}
            }
            if (!raw && spec.hasAttribute('data-card-hide')) {el.remove();return;}
            const value=raw?(spec.dataset.cardBefore||'')+raw+(spec.dataset.cardAfter||''):spec.dataset.cardFallback||'';
            if (prop==='src'||prop==='alt') {
                const image=el.querySelector('img');
                if (!image) return;
                if (prop==='alt') {image.alt=value;return;}
                const src=safeURL(value,true);
                if (!src) {el.remove();return;}
                image.removeAttribute('srcset');
                image.src=src;
            } else if (prop==='value'||prop==='href'||prop==='link') {
                const anchor=el.matches('a')?el:el.querySelector('a');
                if (!anchor) return;
                const url=global.WPSitePreview?.active?'':safeURL(value,false);
                if (url) anchor.setAttribute('href',url); else anchor.removeAttribute('href');
            } else if (prop==='text'||prop==='label'||prop==='title'||prop==='subtitle'||prop==='caption') {
                const target=prop==='subtitle'?el.querySelector('.sky-heading-sub'):prop==='caption'?el.querySelector('figcaption'):
                    el.querySelector('.bt-text,.sky-heading-main,.sky-heading-highlight,:scope > p')||el;
                if (target) {
                    target.textContent=value;
                    if (target.hasAttribute('aria-label')) target.setAttribute('aria-label', value);
                }
            }
        });
    }
    // 与首屏共用分页窗口和公共样式。页码、前后页目标及省略位置只取自服务响应。
    function renderPager(root: CatalogRoot, paging: CatalogData['pagination'] | undefined) {
        const pager=root.querySelector<HTMLElement>('[data-catalog-pager]');
        if (!pager) return;
        if (!paging || paging.HasPagination===false) {
            pager.replaceChildren();
            pager.hidden=true;
            return;
        }
        const invalid=()=>new Error(uiWords?.catalogInvalid || '无效的商品目录数据');
        const validPage=(page: number)=>Number.isSafeInteger(page) && page>0;
        if (paging.HasPagination!==true || typeof paging.HasPrev!=='boolean' || typeof paging.HasNext!=='boolean' ||
            (paging.HasPrev && !validPage(paging.PrevPage)) || (paging.HasNext && !validPage(paging.NextPage)) ||
            !Array.isArray(paging.window)) throw invalid();
        const nodes: HTMLElement[]=[];
        const query=current(root);
        const focused=global.document.activeElement;
        const restoreFocus=focused && pager.contains(focused);
        let currentPage: HTMLElement | undefined;
        let resume: HTMLElement | undefined;
        function button(text: string, page?: number, rel?: 'prev' | 'next') {
            const el=global.document.createElement(page===undefined?'span':'a');
            el.className='pagination-btn';
            el.textContent=text;
            if (page!==undefined) {
                if (!validPage(page)) throw invalid();
                query.set('page',String(page));
                el.setAttribute('href','?'+query.toString());
                el.setAttribute('data-catalog-page',String(page));
                if (rel) {
                    el.setAttribute('rel',rel);
                    if (focused?.getAttribute('rel')===rel) resume=el;
                }
            }
            nodes.push(el);
            return el;
        }
        function adjacent(rel: 'prev' | 'next', page?: number) {
            const el=button(root.getAttribute('data-catalog-'+rel) || '',page,rel);
            if (page===undefined) {
                el.className='pagination-btn is-disabled';
                el.setAttribute('aria-disabled','true');
            }
        }
        adjacent('prev',paging.HasPrev?paging.PrevPage:undefined);
        for (const item of paging.window) {
            if (!item || typeof item.Gap!=='boolean') throw invalid();
            if (item.Gap) {
                const gap=button('…');
                gap.className='pagination-btn is-disabled';
                gap.setAttribute('aria-hidden','true');
                continue;
            }
            if (!validPage(item.Page) || typeof item.Current!=='boolean') throw invalid();
            const label=String(item.Page);
            if (item.Current) {
                if (currentPage) throw invalid();
                currentPage=button(label);
                currentPage.className='pagination-btn is-active';
                currentPage.setAttribute('aria-current','page');
                currentPage.setAttribute('tabindex','-1');
                const format=pager.getAttribute('data-catalog-current');
                if (format) currentPage.setAttribute('aria-label',format.replace('%s',label));
            } else button(label,item.Page);
        }
        if (!currentPage) throw invalid();
        adjacent('next',paging.HasNext?paging.NextPage:undefined);
        pager.replaceChildren(...nodes);
        pager.hidden=false;
        if (restoreFocus) (resume || currentPage).focus({preventScroll:true});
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
        payload.items.forEach(function(item, index) {
            if (!item || typeof item.name!=='string' || (root.hasAttribute('data-catalog-title-field') && typeof item.id!=='string')) throw new Error(uiWords?.catalogInvalid || '无效的商品目录数据');
            var row=template!.content.firstElementChild!.cloneNode(true) as HTMLElement, currency=root.getAttribute('data-catalog-currency');
            if (row.hasAttribute('style') && row.style.getPropertyValue('--sky-item-index')) row.style.setProperty('--sky-item-index', String(index));
            if(typeof item.id==='string') row.setAttribute('data-catalog-id',item.id);
            var published=root._catalogPublished!.get(item.id);
            // 有意不扩大公开 API：仅从同 ID 已发布卡片复用公开投影之外的展示值。
            function prior(binding: string | null, selector: string) {return binding && published && !publicField(item,binding) ? published.querySelector(selector) : null;}
            var binding=root.getAttribute('data-catalog-link-field');
            var href=global.WPSitePreview?.active ? '' : prior(binding,'a[href]')?.getAttribute('href') || cardHref(root,item), title='';
            if (root.hasAttribute('data-catalog-title-field')) fillCard(root,template!,row,item,published,href,currency);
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
            const summary=row.querySelector('[data-catalog-summary]');
            if(summary){
                summary.textContent=text(item.subtitle);
                if(!summary.textContent)summary.remove();
            }
            // 品牌与规格标签只从同一商品的已发布卡片恢复，不猜测目录响应未给出的值。
            for(const [marker,selector] of [['data-catalog-brand','.sky-product-list-brand'],['data-catalog-options','.sky-card-options']]){
                const placeholder=row.querySelector('['+marker+']');
                if(!placeholder)continue;
                const part=published?.querySelector(selector);
                if(part)placeholder.replaceWith(part.cloneNode(true));
                else placeholder.remove();
            }
            const second=row.querySelector<HTMLImageElement>('[data-catalog-second]');
            if(second){
                const next=safeURL(item.images?.[1],true);
                if(next)second.src=next;
                else second.remove();
            }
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
        renderPager(root,payload.pagination);
        host.replaceChildren(list);
        if(payload.items.length===0) {var empty=global.document.createElement('p');empty.className='sky-product-list-empty';empty.textContent=root.getAttribute('data-catalog-empty')||'';host.replaceChildren(empty);}
        var status=root.querySelector('[data-site-status]');if(status) status.textContent='';
        // 真实请求前已同步控件，返回时只更新新列表布局，保留等待期间尚未提交的输入。
        syncView(root,current(root));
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
    // 非正常状态只在本地模拟，不触发目录查询。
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
    // 单值预设与多选控件使用不同的键。忽略被多选覆盖的单值、选择顺序和纯展示参数。
    function catalogCriteria(q: URLSearchParams) {
        const criteria = new URLSearchParams();
        q.forEach((value,key)=>{
            if(!value || !catalogKey(key) || key==='layout' || key==='columns' || (key==='page' && value==='1')) return;
            if(/^(category|brand|tag)Id$/.test(key) && q.has(key+'s')) return;
            criteria.set(key,/^(categoryIds|brandIds|tagIds|option\.)/.test(key)?value.split(',').sort().join(','):value);
        });
        criteria.sort();
        return criteria.toString();
    }
    async function readPreviewCatalog(query: URLSearchParams) {
        if(global.WBPreviewCatalog) return global.WBPreviewCatalog(query.toString());
        // 独立预览只查询工作台只读入口，不能按当前后台域名向访客站点请求。
        return readCatalogData('/workbench/preview/catalog?'+query.toString());
    }
    async function readCatalogData(path: string, signal?: AbortSignal) {
        const response=await global.fetch(path, {
            signal,credentials:'same-origin',redirect:'error',headers:{Accept:'application/json'}
        });
        const body: unknown=await response.json();
        if(!body || typeof body!=='object' || !response.ok || !('code' in body) || body.code!==200 || !('data' in body)) {
            throw new Error(uiWords?.catalogInvalid || '无效的商品目录数据');
        }
        return body.data;
    }
    global.WPSiteData!.registerPreview('catalog',async function(rootEl,state,isCurrent){
        const root=rootEl as CatalogRoot;
        syncToolbar(root,current(root));
        if(state!=='default') root._catalogPreviewQuery=undefined;
        else root.removeAttribute('data-site-simulated');
        const changed=root._catalogPreviewQuery && catalogCriteria(current(root))!==catalogCriteria(defaults(root));
        if(state==='default' && !changed) {
            if(root._restoreCatalogPreview) {
                root._restoreCatalogPreview();
                root._restoreCatalogPreview=undefined;
            } else if(root._catalogPreviewQuery) syncControls(root);
            syncView(root,current(root));
            return;
        }
        if(!root._restoreCatalogPreview) {
            const results=root.querySelector('[data-catalog-results]');
            if(!results) return;
            // 保留原节点和事件，恢复预设时不重建作者的卡片子树。
            const original=Array.from(results.childNodes);
            const pager=root.querySelector<HTMLElement>('[data-catalog-pager]');
            const links=pager ? Array.from(pager.childNodes) : [];
            const hidden=pager?.hidden;
            const read=root.getAttribute('data-site-read');
            root._restoreCatalogPreview=()=>{
                results.replaceChildren(...original);
                if(pager) {
                    pager.replaceChildren(...links);
                    pager.hidden=!!hidden;
                }
                if(read!==null) root.setAttribute('data-site-read',read);
                syncControls(root);
                previewStatus(root,'default','');
            };
        }
        if(previewBlocked(root,state,'[data-catalog-results]')) return;
        if(state==='empty') {
            catalog(root,{items:[]});
            previewStatus(root,state,uiWords?.demoNoProducts || '模拟预览：没有匹配的商品');
            return;
        }
        const query=prepareCatalog(root);
        previewStatus(root,state,'');
        const data=await readPreviewCatalog(query).catch(()=>{
            throw new Error(globalThis.document?.getElementById?.('words-site-data')?.dataset.siteReadFailed || '数据读取失败');
        });
        if(!isCurrent()) return;
        catalog(root,data);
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
    // 首屏商品保留真实链接与作者样式，预览时拦截链接导航，筛选仅刷新本实例。
    if(global.WPSitePreview?.active) {
        const keepPreview=(event: MouseEvent)=>{
            if((event.target as Element).closest('[data-site-catalog] a[href]')) event.preventDefault();
        };
        global.document.addEventListener('click',keepPreview,true);
        global.document.addEventListener('auxclick',keepPreview,true);
    }
    function clearKeyword(root: CatalogRoot) {
        const q=current(root);
        if(!q.get('q')) return;
        q.set('q','');
        q.set('page','1');
        navigate(root,q);
    }
    // 原生搜索框的清除按钮也会派发 search。Enter 可能先后派发 submit 与 search，
    // 仅在有已提交的关键词且输入已清空时请求一次。
    global.document.addEventListener('search',function(event){
        const input=(event.target as Element).closest<HTMLInputElement>('[data-catalog-search-form] input[name="q"]');
        if(!input || input.value!=='') return;
        const root=input.closest<CatalogRoot>('[data-site-catalog]');
        if(root) clearKeyword(root);
    },true);
    global.document.addEventListener('keydown',event=>{
        if(event.key!=='Escape') return;
        const menu=(event.target as Element).closest<HTMLDetailsElement>('[data-catalog-sort][open]');
        if(menu) {
            menu.open=false;
            menu.querySelector('summary')?.focus({preventScroll:true});
        }
    });
    global.document.addEventListener('click',function(event){
        var mouse=event as MouseEvent;
        const clicked=mouse.target as Element;
        global.document.querySelectorAll<HTMLDetailsElement>('[data-catalog-sort][open]').forEach(menu=>{
            if(!menu.open || menu.querySelector('summary')?.contains(clicked)) return;
            menu.open=false;
            if(menu.contains(clicked)) menu.querySelector('summary')?.focus({preventScroll:true});
        });
        var link=(mouse.target as Element).closest('[data-catalog-query],[data-catalog-page],[data-catalog-search-clear],[data-catalog-reset]');if(!link || mouse.button!==0 || mouse.metaKey || mouse.ctrlKey || mouse.shiftKey || mouse.altKey) return;
        var root=link.closest('[data-site-catalog]') as CatalogRoot | null;if(!root) return;
        mouse.preventDefault();
        if(link.hasAttribute('data-catalog-reset')){
            const seed=defaults(root);
            seed.set('page','1');
            setView(seed,'');
            navigate(root,seed,'reset');
            return;
        }
        if(link.hasAttribute('data-catalog-search-clear')){
            // 清除链接随关键词消失，将焦点留在当前目录的搜索框。
            root.querySelector<HTMLInputElement>('[data-catalog-search-form] input[name="q"]')?.focus({preventScroll:true});
            clearKeyword(root);
            return;
        }
        const {seed,target}=action(root,link);
        if(target.has('layout')) {
            if(seed.get('layout')==='carousel') return;
            const next=current(root);
            setView(next,viewChoice(target));
            navigate(root,next,'view');
            return;
        }
        var q=link.hasAttribute('data-catalog-page')?current(root):changeQuery(root,link);
        if(link.hasAttribute('data-catalog-page')) q.set('page',link.getAttribute('data-catalog-page') as string);
        navigate(root,q);
    });
    global.document.addEventListener('input',function(event){
        var slider=(event.target as Element).closest<HTMLInputElement>('[data-catalog-price-form] input[type="range"]');
        if(slider?.form) syncPrice(slider.form,slider);
    });
    global.document.addEventListener('submit',function(event){
        var form=event.target as HTMLFormElement;
        if(form.hasAttribute('data-site-search-form')) {event.preventDefault();var root=form.closest('[data-site-search]') as Element | null;
            if(!global.WPSitePreview?.active) {var u=new URL(global.location.href);u.searchParams.set('q',form.querySelector<HTMLInputElement>('[name="q"]')!.value);global.history.pushState(null,'',u.pathname+u.search+u.hash);}
            global.WPSiteData!.refresh(root as Element);}
        const search=form.hasAttribute('data-catalog-search-form');
        if(search || form.hasAttribute('data-catalog-price-form')) {
            const catalogRoot=form.closest<CatalogRoot>('[data-site-catalog]');
            if(!catalogRoot) return;
            event.preventDefault();
            if(!search) syncPrice(form);
            const q=current(catalogRoot), fields=new FormData(form);
            if(search && !String(fields.get('q') || '').trim()) {
                clearKeyword(catalogRoot);
                return;
            }
            // 隐藏项为原生 GET 兜底，不能用编译时的值覆盖浏览器里已选的其它条件。
            for(const key of search?['q']:['minPrice','maxPrice']) {
                const value=fields.get(key);
                if(typeof value==='string') q.set(key,value.trim());
            }
            q.set('page','1');
            navigate(catalogRoot,q);
        }
    });
    let resizing=false;
    global.addEventListener('resize',()=>{
        if(resizing || !global.requestAnimationFrame) return;
        resizing=true;
        global.requestAnimationFrame(()=>{
            resizing=false;
            global.document.querySelectorAll<CatalogRoot>('[data-site-catalog]').forEach(root=>{
                root._syncPanel?.();
                const q=current(root);
                if(!viewChoice(q) && !root._catalogDraft) syncView(root,q);
            });
        });
    });
    global.addEventListener('popstate',function(){global.document.querySelectorAll('[data-site-catalog],[data-site-search]').forEach(function(root){if(root.hasAttribute('data-site-search')) (root as CatalogRoot)._searchReady=false;else cancelDraft(root as CatalogRoot);global.WPSiteData!.refresh(root);});});
})(window as WBUIGlobalHost);
