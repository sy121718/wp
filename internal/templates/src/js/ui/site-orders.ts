/* 订单服务提供事实；此脚本只回填静态外壳和管理本实例的阅读/申请步骤。 */

type SiteOrderDetail = import('./browser-contracts.generated.d.ts').VisitorOrderDetailResp;
type SiteOrderList = import('./browser-contracts.generated.d.ts').VisitorOrderListResp;
type SiteOrderReturnable = import('./browser-contracts.generated.d.ts').ReturnableResp;
type SiteOrderReturnableItem = import('./browser-contracts.generated.d.ts').ReturnableItem;
type SiteOrderReturns = import('./browser-contracts.generated.d.ts').VisitorReturnListResp;
type SiteOrderSession = import('./browser-contracts.generated.d.ts').SiteSessionResp;

/** 订单外壳元素：承载本脚本在本实例上的阅读/申请状态。 */
interface SiteOrdersRoot extends HTMLElement {
    _ordersReady?: boolean;
    _ordersListRead?: Promise<unknown>;
    _ordersRead?: Promise<unknown>;
    _ordersSelected?: string;
    _ordersDetail?: SiteOrderDetail | null;
    _ordersReturnable?: SiteOrderReturnable | null;
    _ordersReturns?: SiteOrderReturns | null;
    _ordersCompleted?: boolean;
    _ordersAuthenticated?: boolean | undefined;
 _ordersSubject?: string;
    _ordersToken?: string | null;
    _ordersChecking?: object | null;
    _ordersRetryTarget?: Element | null;
}

/** 读取宿主元素：记录在途读取，供写后重读排序。 */
interface SiteOrderReadHost extends HTMLElement {
    _ordersRead?: Promise<unknown>;
}

(function (global: WBUITemplatesHost) {
    'use strict';
    const uiWords = global.document.getElementById?.('words-site-orders')?.dataset;
    var siteData = global.WPSiteData;
    if (global.WPSiteOrdersReady || !siteData) return;
    global.WPSiteOrdersReady = true;
    var document = global.document;
    function owner(node: Element | null): SiteOrdersRoot | null { return node?.closest?.('[data-site-orders]') || null; }
    function part(root: Element, name: string): HTMLElement | null { return root.querySelector<HTMLElement>('[data-orders-panel="' + name + '"]'); }
    function label(root: Element, key: string): string { return root.getAttribute('data-label-' + key.toLowerCase()) || ''; }
    function text(root: Element, selector: string, value: unknown): void { var el = root.querySelector(selector); if (el) el.textContent = value == null ? '' : String(value); }
    function money(value: unknown, currency?: string | null): string { var cents = Number(value); return (currency || '') + ' ' + (Number.isFinite(cents) ? (cents / 100).toFixed(2) : '—'); }
    function time(value: number | null): string { if (value == null) return ''; var date = new Date(value); return Number.isFinite(date.getTime()) ? date.toLocaleString() : ''; }
    function status(root: Element, value: string | null | undefined, isReturn?: boolean): string { var key = isReturn && (value === 'completed' || value === 'cancelled') ? 'return' + value : value; return label(root, key || '') || value || ''; }
    function formOf(root: Element): HTMLFormElement | null { return root.querySelector<HTMLFormElement>('form[data-order-return]'); }
    function canApply(root: SiteOrdersRoot): boolean | undefined { return !!root._ordersReady && !!root._ordersDetail && !!root._ordersReturnable?.canRequest; }
    function enableFields(root: Element): void {
        // 订单读取已确认本人归属、服务允许申请且访客令牌就绪后才放行；预览始终只读。
        var form = formOf(root);
        var fields = form && form.querySelector<HTMLFieldSetElement>('[data-orders-fields]');
        if (!fields) return;
        fields.disabled = root.getAttribute('data-orders-active') !== 'return' ||
            !canApply(root as SiteOrdersRoot) || !global.WPSiteSession?.csrfToken || !global.WBUI?.writeBase || !!global.WPSitePreview?.active;
    }
    function show(root: SiteOrdersRoot, name: string, focus: boolean): void {
        if (!root._ordersReady) name = '';
        else if (name !== 'list' && !root._ordersSelected) name = 'list';
        else if (name === 'return' && !canApply(root) || name === 'result' && !root._ordersCompleted) name = 'detail';
        var panel = name && part(root, name);
        root.setAttribute('data-orders-active', name);
        root.querySelectorAll<HTMLElement>('[data-orders-panel]').forEach(function (section) { section.hidden = section !== panel; });
        enableFields(root);
        if (focus && panel) panel.focus();
    }
    function clearStatus(root: Element): void { text(root, '[data-site-status]', ''); var retry = root.querySelector<HTMLElement>('[data-orders-retry]'); if (retry) retry.hidden = true; }
    function refresh(root: SiteOrdersRoot): Promise<unknown> {
        // 尚未获准读取订单时，重试或作者的列表动作只重新确认访客会话。
        if (root.hasAttribute('data-site-orders') && !root.hasAttribute('data-site-read')) root = root.querySelector('[data-orders-session]') as SiteOrdersRoot;
        var work = siteData!.refresh(root) as Promise<unknown>;
        if (root.hasAttribute('data-site-orders')) root._ordersListRead = work;
        else if (root.hasAttribute('data-order-read')) root._ordersRead = work;
        return work as Promise<unknown>;
    }
    function read(root: SiteOrdersRoot, name: string, orderID: string | undefined, afterWrite?: boolean): void {
        var host = root.querySelector<SiteOrderReadHost>('[data-order-read="' + name + '"]'); if (!host) return;
        // 读取基座会合并同 URL 的请求；成功后必须等事务之前的 GET 退出，再取一次新事实。
        if (afterWrite && host.hasAttribute('aria-busy')) {
            Promise.resolve(host._ordersRead).then(function () { if (root._ordersSelected === orderID) read(root, name, orderID); });
            return;
        }
        var url = new URL(root.getAttribute('data-orders-' + name + '-url') || '', document.baseURI || global.location.href);
        url.searchParams.set('orderId', orderID || '');
        host.setAttribute('data-site-read', url.pathname + url.search); refresh(host as SiteOrdersRoot);
    }
    function renderList(root: SiteOrdersRoot, data: Pick<SiteOrderList, 'list' | 'total'>, paging?: SiteOrderList['pagination']): void {
        var list = root.querySelector('[data-orders-list]'), template = root.querySelector<HTMLTemplateElement>('template[data-orders-row]');
        if (!list || !template || !template.content.firstElementChild) return;
        if ((!root._ordersAuthenticated && !global.WPSitePreview?.active) || root._ordersChecking || !Array.isArray(data?.list)) return;
        root._ordersReady = true;
        list.replaceChildren();
        var items = data && data.list || [];
        items.forEach(function (item) {
            if (!item) return;
            var row = template!.content.firstElementChild!.cloneNode(true) as HTMLElement;
            text(row, '[data-order-number]', item.orderNo); text(row, '[data-order-time]', time(item.createTime));
            text(row, '[data-order-status]', status(root, item.status)); text(row, '[data-order-total]', money(item.total, item.currency));
            var openBtn = row.querySelector('[data-order-open]');
            if (openBtn) openBtn.setAttribute('data-order-id', item.id);
            list!.appendChild(row);
        });
        const empty=root.querySelector<HTMLElement>('[data-orders-empty]');
        if (empty) empty.hidden=items.length!==0;
        const nav=root.querySelector<HTMLElement>('[data-orders-pager]');
        if (nav) nav.hidden=paging?.HasPagination!==true;
        text(root,'[data-orders-current]',paging?.Page);
        function setPage(selector: string, target: number | undefined) {
            const btn=root.querySelector<HTMLButtonElement>(selector);
            if (!btn) return;
            btn.disabled=target===undefined;
            if (target!==undefined) btn.setAttribute('data-orders-page',String(target));
            else btn.removeAttribute('data-orders-page');
        }
        setPage('[data-orders-prev]',paging?.HasPrev ? paging.PrevPage : undefined);
        setPage('[data-orders-next]',paging?.HasNext ? paging.NextPage : undefined);
        text(root, '[data-orders-count]', data && data.total || 0);
        var wasGuest = !root.querySelector<HTMLElement>('[data-orders-guest]')!.hidden;
        root.querySelector<HTMLElement>('[data-orders-guest]')!.hidden = true; clearStatus(root);
        if (wasGuest || !root.getAttribute('data-orders-active')) show(root, 'list', false);
    }
    function renderDetail(host: Element, data: SiteOrderDetail | null | undefined): void {
        const root = owner(host); if (!root || !data || !data.head) return;
        if (!root._ordersReady || data.head.id !== root._ordersSelected) return;
        root._ordersDetail = data; var head = data.head;
        global.orderTools?.(root, head.id);
        if(root._ordersReturnable)root.querySelector<HTMLButtonElement>('[data-orders-apply]')!.disabled=!root._ordersReturnable.canRequest;
        text(host, '[data-detail-number]', head.orderNo); text(host, '[data-detail-time]', time(head.createTime)); text(host, '[data-detail-status]', status(root, head.status));
        var fields = {subtotal:'subtotal',discount:'discountTotal',shipping:'shippingTotal',tax:'taxTotal',total:'total'} as const;
        Object.entries(fields).forEach(function ([name, field]) { text(host, '[data-detail-' + name + ']', money(head[field], head.currency)); });
        text(host, '[data-detail-address]', [head.shipName,head.shipPhone,[head.shipCountry,head.shipProvince,head.shipCity,head.shipDistrict,head.shipAddress,head.shipZip].filter(Boolean).join(' ')].filter(Boolean).join('\n'));
        text(host, '[data-detail-payment]', head.paymentMethodTitle || head.paymentMethod || '—'); text(host, '[data-detail-remark]', head.remark || '—');
        var list = host.querySelector('[data-detail-items]')!, template = host.querySelector<HTMLTemplateElement>('template[data-order-item-row]')!; list.replaceChildren();
        (data.items || []).forEach(function (item) { if (!item) return; var row = template.content.firstElementChild!.cloneNode(true) as HTMLElement; text(row,'[data-item-name]',item.productName); text(row,'[data-item-variant]',item.variantLabel || item.sku); text(row,'[data-item-quantity]','× ' + item.quantity); text(row,'[data-item-total]',money(item.lineTotal,head.currency)); list.appendChild(row); });
        var history = host.querySelector('[data-detail-history]')!, logTemplate = host.querySelector<HTMLTemplateElement>('template[data-order-log-row]')!; history.replaceChildren();
        (data.logs || []).forEach(function (log) { if (!log) return; var row = logTemplate.content.firstElementChild!.cloneNode(true) as HTMLElement; text(row,'[data-log-status]',status(root,log.toStatus)); text(row,'[data-log-time]',time(log.createTime)); history.appendChild(row); });
        text(host,'[data-site-status]','');
        if(root._ordersReturns)renderReturns(root.querySelector('[data-order-read="returns"]')!,root._ordersReturns);
    }
    function renderReturnable(host: Element, data: SiteOrderReturnable | null | undefined): void {
        const root = owner(host); if (!root?._ordersReady || !root._ordersSelected) return;
        root._ordersReturnable = data;
        enableFields(root);
        host.querySelector<HTMLElement>('[data-orders-apply]')!.hidden = !(data && data.canRequest);
        host.querySelector<HTMLButtonElement>('[data-orders-apply]')!.disabled = !root._ordersDetail;
        host.querySelector<HTMLElement>('[data-orders-no-returnable]')!.hidden = !!(data && data.canRequest);
        text(host,'[data-site-status]','');
    }
    function renderReturns(host: Element, data: SiteOrderReturns | null | undefined): void {
        const root = owner(host); if (!root?._ordersReady || !root._ordersSelected) return;
        root._ordersReturns = data;
        var list = host.querySelector('[data-orders-returns]')!, template = host.querySelector<HTMLTemplateElement>('template[data-order-return-row]')!; list.replaceChildren();
        var currency = root._ordersDetail?.head?.currency;
        (data && data.list || []).forEach(function (item) { if (!item) return; var row = template.content.firstElementChild!.cloneNode(true) as HTMLElement; text(row,'[data-return-number]',item.returnNo); text(row,'[data-return-reason]',item.reason); text(row,'[data-return-status]',status(root,item.status,true)); text(row,'[data-return-amount]',money(item.refundAmount,currency)); list.appendChild(row); });
        text(host,'[data-site-status]','');
    }
    function resetOrder(root: SiteOrdersRoot): void {
        global.orderTools?.(root, '');
        root._ordersSelected = ''; root._ordersDetail = root._ordersReturnable = root._ordersReturns = null;
        root._ordersCompleted = false;
        root.querySelectorAll('[data-order-read]').forEach(function (host) { host.removeAttribute('data-site-read'); });
        root.querySelectorAll<HTMLElement>('[data-detail-number], [data-detail-time], [data-detail-status], [data-detail-items], [data-detail-history], .sky-orders-totals dd, .sky-orders-meta p, [data-orders-returns], [data-orders-return-lines], [data-write-status]').forEach(function (node) { node.replaceChildren(); });
        var form = formOf(root)!; form.reset();
        form.querySelector<HTMLInputElement>('[name="orderId"]')!.value = form.querySelector<HTMLInputElement>('[name="requestId"]')!.value = '';
        // 换订单或退出时断开旧交换目标，已在途的回执不能进入新表单。
        var receipt = form.querySelector('[data-orders-receipt]')!; receipt.replaceWith(receipt.cloneNode(false));
        root.querySelector<HTMLElement>('[data-orders-apply]')!.hidden = root.querySelector<HTMLElement>('[data-orders-no-returnable]')!.hidden = true;
        enableFields(root);
    }
    function forgetPrivate(root: SiteOrdersRoot): void {
        root._ordersReady = false; root._ordersRetryTarget = null;
        resetOrder(root);
        root.querySelector('[data-orders-list]')!.replaceChildren(); text(root, '[data-orders-count]', '');
        show(root, '', false);
    }
    function openOrder(root: SiteOrdersRoot, id: string | null): void {
        if (!root._ordersReady || !id) return;
        if (root._ordersSelected !== String(id)) resetOrder(root);
        root._ordersSelected = String(id);
        show(root,'detail',true); ['detail','returnable','returns'].forEach(function (name) { read(root,name,id); });
    }
    function prepareReturn(root: SiteOrdersRoot): boolean {
        var data = root._ordersDetail, available = root._ordersReturnable; if (!canApply(root) || !data?.head) return false;
        var form = formOf(root)!, orderID = data.head.id;
        if (form.querySelector<HTMLInputElement>('[name="orderId"]')!.value === orderID && !root._ordersCompleted) { show(root,'return',true); return true; }
        form.querySelector<HTMLInputElement>('[name="orderId"]')!.value = orderID;
        form.querySelector<HTMLInputElement>('[name="requestId"]')!.value = global.WPSitePreview?.active ? '' : global.crypto.randomUUID();
        root._ordersCompleted = false;
        form.querySelector<HTMLInputElement>('[name="reason"]')!.value = '';
        var error = form.querySelector<HTMLElement>('[data-write-status]'); if (error) { error.textContent = ''; error.hidden = true; }
        var list = form.querySelector('[data-orders-return-lines]')!, template = form.querySelector<HTMLTemplateElement>('template[data-order-return-item]')!; list.replaceChildren();
        var byID = new Map<string, SiteOrderReturnableItem>(); (available && available.items || []).forEach(function(item){if (item) byID.set(item.orderItemId,item);});
        (data.items || []).forEach(function (item) {
            if (!item) return;
            var fact = byID.get(item.id); if (!fact || fact.returnable <= 0) return;
            var row = template.content.firstElementChild!.cloneNode(true) as HTMLElement;
            text(row,'[data-return-item-name]',item.productName); text(row,'[data-return-item-variant]',item.variantLabel || item.sku); text(row,'[data-return-item-max]',fact.returnable);
            row.querySelector<HTMLInputElement>('[name="orderItemId"]')!.value = item.id; row.querySelector<HTMLInputElement>('[name="quantity"]')!.max = String(fact.returnable); list.appendChild(row);
        });
        show(root,'return',true); return true;
    }
    function confirmSession(root: SiteOrdersRoot, data: SiteOrderSession | null | undefined): void {
        var token = global.WPSiteSession?.csrfToken;
        var subject = typeof data?.subject === 'string' ? data.subject : '';
 var authenticated = !!token && data?.authenticated === true && !!subject;
        if (root._ordersAuthenticated === authenticated && root._ordersToken === token && root._ordersSubject === subject) return;
        root._ordersAuthenticated = authenticated; root._ordersToken = token; root._ordersSubject = subject;
        // 与账号表单共用同一次 /session 读取；切换身份时先断开旧事实，等在途 GET 退出再读新列表。
        var check = root._ordersChecking = {};
        var old = root._ordersListRead;
        forgetPrivate(root); root.removeAttribute('data-site-read');
        root.querySelector<HTMLElement>('[data-orders-guest]')!.hidden = authenticated;
        if (!authenticated) clearStatus(root);
        Promise.resolve(old).then(function () {
            if (root._ordersChecking !== check) return;
            root._ordersChecking = null;
            if (authenticated) {
                root.setAttribute('data-site-read', root.getAttribute('data-orders-list-url') || '');
                refresh(root);
            }
        });
    }
    siteData!.register('ordersSession', function (host, data) {
        if (!data || typeof data !== 'object' || !('authenticated' in data) || typeof data.authenticated !== 'boolean' || !('subject' in data) || typeof data.subject !== 'string') return;
        confirmSession(owner(host)!, {authenticated: data.authenticated,subject:data.subject});
    });
    siteData!.register('ordersList', function (root, data) {
        const list=data as SiteOrderList | null;
        const pg=list?.pagination;
        const validPage=(page: number)=>Number.isSafeInteger(page) && page>0;
        if (!list || !Array.isArray(list.list) || !Number.isSafeInteger(list.total) || !pg ||
            typeof pg.HasPagination!=='boolean' || typeof pg.HasPrev!=='boolean' || typeof pg.HasNext!=='boolean' ||
            !validPage(pg.Page) || (pg.HasPrev && !validPage(pg.PrevPage)) || (pg.HasNext && !validPage(pg.NextPage))) {
            throw new Error(label(root,'unavailable'));
        }
        renderList(root as SiteOrdersRoot,list,pg);
    });
    siteData!.register('orderDetail', function (root, data) {
        if (data && typeof data === 'object' && 'head' in data) renderDetail(root, data as SiteOrderDetail);
    });
    siteData!.register('orderReturnable', function (root, data) {
        renderReturnable(root, data && typeof data === 'object' && 'canRequest' in data ? data as SiteOrderReturnable : null);
    });
    siteData!.register('orderReturns', function (root, data) {
        renderReturns(root, data && typeof data === 'object' && 'list' in data ? data as SiteOrderReturns : null);
    });
    document.addEventListener('write:success', function (event) {
        const form = event.target as Element, root = owner(form);
        if (!root?._ordersReady || form !== formOf(root) || !form.querySelector('[data-order-return-receipt]')) return;
        root._ordersCompleted = true;
        if (root.getAttribute('data-orders-active') === 'return') show(root, 'result', true);
        // 成功交换才重新读取可退项与申请记录，不从回执或本地数量推算。
        document.querySelectorAll<SiteOrdersRoot>('[data-site-orders]').forEach(function (other) {
            if (other._ordersSelected !== root._ordersSelected) return;
            other._ordersReturnable = null; other.querySelector<HTMLButtonElement>('[data-orders-apply]')!.disabled = true; enableFields(other);
            read(other, 'returnable', other._ordersSelected, true); read(other, 'returns', other._ordersSelected, true);
        });
    });
    document.addEventListener('click',function(event){
        var trigger = (event.target as Element).closest('[data-order-open], [data-orders-show], [data-orders-apply], [data-orders-prev], [data-orders-next], [data-orders-retry]'); if (!trigger) return;
        const root = owner(trigger); if (!root) return;
        if (trigger.hasAttribute('data-order-open')) { openOrder(root,trigger.getAttribute('data-order-id')); return; }
        if (trigger.hasAttribute('data-orders-show')) { show(root,trigger.getAttribute('data-orders-show') || '',true); return; }
        if (trigger.hasAttribute('data-orders-apply')) { prepareReturn(root); return; }
        if (trigger.hasAttribute('data-orders-retry')) { refresh(root._ordersRetryTarget as SiteOrdersRoot || root); return; }
        const page=trigger.getAttribute('data-orders-page');
        if (!page || trigger.hasAttribute('disabled')) return;
        const url=new URL(root.getAttribute('data-site-read') || '',document.baseURI || global.location.href);
        url.searchParams.set('page',page);
        root.setAttribute('data-site-read',url.pathname+url.search);
        refresh(root);
    });
    document.addEventListener('change',function(event){
        var target = event.target as HTMLInputElement, root = owner(target); if (!root) return;
        if (target.hasAttribute('data-orders-filter')) { var url = new URL(root.getAttribute('data-site-read') || '',document.baseURI || global.location.href); url.searchParams.set('status',target.value); url.searchParams.delete('page'); root.setAttribute('data-site-read',url.pathname + url.search); refresh(root); }
        if (target.hasAttribute('data-return-select')) target.closest('.sky-orders-return-line')!.querySelectorAll<HTMLInputElement>('[name="orderItemId"], [name="quantity"]').forEach(function(input){input.disabled = !target.checked;});
    });
    document.addEventListener('site:data:error',function(event){
        var e = event as CustomEvent<{ status?: number }>;
        var root = owner(event.target as Element); if (!root) return;
        var session = root.querySelector('[data-orders-session]'), code = e.detail?.status;
        if (event.target !== session && (root._ordersChecking || (event.target !== root && !root._ordersSelected))) return;
        if (event.target === session || code === 401) {
            root._ordersAuthenticated = undefined; root._ordersChecking = null;
            root.removeAttribute('data-site-read'); forgetPrivate(root);
            root.querySelector<HTMLElement>('[data-orders-guest]')!.hidden = code !== 401;
            text(root, '[data-site-status]', code === 401 ? '' : label(root, 'Unavailable'));
            root._ordersRetryTarget = session;
        } else if (code === 404 || code === 403) {
            if (event.target === root) forgetPrivate(root);
            else { resetOrder(root); show(root, 'list', false); }
            text(root, '[data-site-status]', label(root, code === 404 ? 'NotFound' : 'Forbidden'));
            root._ordersRetryTarget = root;
        } else root._ordersRetryTarget = event.target as Element;
        root.querySelector<HTMLElement>('[data-orders-retry]')!.hidden = false;
    });
    document.addEventListener('site:action',function(event){
        var e = event as CustomEvent<{ instanceId?: string; part: string }>;
        var root = owner(event.target as Element), detail = e.detail;
        if (!root || detail?.instanceId !== root.getAttribute('data-component-instance')) return;
        if (detail.part === 'return' && prepareReturn(root)) return;
        show(root, detail.part, true); if (detail.part === 'list') refresh(root);
    });
    document.addEventListener('site:data',function(event){
        var e = event as CustomEvent<{ data?: SiteOrderSession }>;
        if (!(event.target as Element).hasAttribute('data-user-form') || typeof e.detail?.data?.authenticated !== 'boolean' || (event.target as Element).getAttribute('data-site-read') !== '/api/site/user/session') return;
        document.querySelectorAll<SiteOrdersRoot>('[data-site-orders]').forEach(function (root) { confirmSession(root, e.detail.data); });
    });
    // 预览基座是可选能力：只有确实提供了 registerPreview 才挂预览。
    if (typeof siteData!.registerPreview === 'function') {
        var head: NonNullable<SiteOrderDetail['head']> = {id:'1001',orderNo:'PREVIEW-20261029',status:'paid',currency:'CNY',subtotal:5800,total:5800,discountTotal:0,shippingTotal:0,taxTotal:0,
            createTime:1793232000000,shipName:(uiWords?.demoRecipient || '示例收件人'),shipAddress:(uiWords?.demoAddress || '预览地址'),shipPhone:'',shipProvince:'',shipCity:'',shipDistrict:'',shipZip:'',shipCountry:'',paymentMethod:'',paymentMethodTitle:'',paidAt:null,completedAt:null,remark:'',cancelReason:''};
        var sample: SiteOrderDetail = {head,items:[{id:'101',productName:(uiWords?.demoProduct || '示例商品'),variantLabel:(uiWords?.demoOption || '默认规格'),sku:'',unitPrice:2900,quantity:2,lineTotal:5800}],logs:[{fromStatus:'',toStatus:'paid',createTime:1793232000000}]};
        var returnable: SiteOrderReturnable = {canRequest:true,items:[{orderItemId:'101',returnable:2,quantity:2}],returnableTotal:2};
        function previewList(rawRoot: Element,state: string){
            var root = rawRoot as SiteOrdersRoot;
            root.setAttribute('data-site-read', root.getAttribute('data-orders-list-url') || '');
            if(state==='unauthenticated'){root.querySelector<HTMLElement>('[data-orders-guest]')!.hidden=false;root.querySelectorAll<HTMLElement>('[data-orders-panel]').forEach(function(panel){panel.hidden=true;});clearStatus(root);return;}
            if(state==='service-error'||state==='forbidden'||state==='not-found'||state==='loading'){text(root,'[data-site-status]',label(root,state==='loading'?'Loading':state==='forbidden'?'Forbidden':state==='not-found'?'NotFound':'Unavailable'));return;}
            renderList(root,{list:state==='empty'?[]:[head],total:state==='empty'?0:1});
            if(state==='validation-error'||state==='submitting'||state==='success'){
                root._ordersSelected='1001';renderDetail(root.querySelector('[data-order-read="detail"]')!,sample);renderReturnable(root.querySelector('[data-order-read="returnable"]')!,returnable);prepareReturn(root);
                if (state === 'success') { root._ordersCompleted = true; text(root, '[data-orders-receipt]', label(root, 'ReturnSuccess') + ' · PREVIEW-RMA-001'); show(root, 'result', false); }
                else{var form=formOf(root)!;text(form,'[data-write-status]',label(root,state==='submitting'?'Loading':'ReturnPlaceholder'));form.querySelector<HTMLElement>('[data-write-status]')!.hidden=false;}
            }
        }
        var previewStates = ['default','unauthenticated','service-error','forbidden','not-found','loading','empty','validation-error','submitting','success'];
        siteData!.registerPreview('ordersSession',function(host,state){previewList(owner(host)!,state);},previewStates);
        siteData!.registerPreview('ordersList',previewList,previewStates);
        siteData!.registerPreview('orderDetail',function(host){renderDetail(host,sample);},['default']);
        siteData!.registerPreview('orderReturnable',function(host){renderReturnable(host,returnable);},['default']);
        siteData!.registerPreview('orderReturns',function(host){renderReturns(host,{list:[],total:0});},['default']);
    }
})(window as WBUITemplatesHost);
