// 仅替代就绪所需的 GET 事实；字段启用、明细克隆、所属表单及 FormData 都由发布脚本和浏览器决定。
(() => {
    const detail = {head: {id: '42', orderNo: 'W-42', status: 'paid'}, items: [{id: '71'}, {id: '83'}]};
    const reads = {
        '/api/site/user/session': {authenticated: true,subject:'fixture-buyer'},
        '/api/site/checkout/payment-methods': [{code:'bacs',title:'银行转账',description:'',driver:'',icon_url:'',action_mode:''}],
        '/api/site/orders': {list: [detail.head], total: 1, pagination:{Page:1,Limit:10,Total:1,Pages:1,HasPagination:false,HasPrev:false,HasNext:false,PrevPage:0,NextPage:0,window:null}}, '/api/site/orders/detail': detail,
        '/api/site/orders/returnable': {canRequest: true, items: detail.items.map(i => ({orderItemId: i.id, returnable: 5}))},
        '/api/site/orders/returns': {list: []},
    };
    const requests = [], errors = [];
    window.addEventListener('error', event => errors.push(event.message));
    window.fetch = async (url, options = {}) => {
        const path = new URL(url, location.href).pathname;
        requests.push(path);
        const method=(options.method||'GET').toUpperCase();
        if (path==='/api/site/cart/ui/state'&&method==='GET') return new Response('<span data-cart-state data-cart-total="100" data-cart-currency="CNY" data-cart-empty="false" data-cart-can-checkout="true"></span>',{headers:{'Content-Type':'text/html; charset=utf-8'}});
        if (path==='/api/site/cart/ui/checkout/quote'&&method==='POST') {
            const expires=Math.floor(Date.now()/1000)+600;
            return new Response('<section data-checkout-quote-token="field-audit-quote" data-quote-total="100" data-quote-currency="CNY" data-quote-expires-unix="'+expires+'"></section>',{headers:{'Content-Type':'text/html; charset=utf-8'}});
        }
        if (method!=='GET'||!Object.hasOwn(reads,path)) throw Error('非预期读取或业务写请求：'+path);
        return Response.json({code: 200, message: "成功", data: reads[path]}, {headers: {'X-CSRF-Token': 'field-audit'}});
    };
    async function wait(fn) {
        for (let i = 0; i < 100; i++) { if (fn()) return; await new Promise(r => setTimeout(r, 10)); }
        throw Error('访客读取未就绪，不能取字段');
    }
    function entry(form) {
        const submitters = Array.from(form.elements).filter(el => el.type === 'submit' && !el.matches(':disabled')&&!el.hasAttribute('data-cart-checkout-quote'));
        if (!form.matches('form[method="post"][action^="/api/site/"][data-write][data-write-session="visitor"][data-write-target="result"][data-write-swap="innerHTML"]') ||
            form.matches('[hx-post],[data-write-include],[data-write-builder]') || form.querySelectorAll('[data-write-result]').length !== 1 ||
            submitters.length !== 1) throw Error('未找到唯一就绪的访客原生表单');
        const submitter = submitters[0];
        if (Array.from(form.elements).some(el => !el.matches(':disabled') && el.matches('[formaction],[formmethod],[formenctype],[data-write-include],[data-write-builder],[hx-post],[hx-delete],[hx-put],[hx-patch],[hx-include],[hx-vals]') && !(form.matches('[data-cart-operation=checkout]')&&el.matches('button[data-cart-checkout-quote][formaction="/api/site/cart/ui/checkout/quote"][data-write-swap=innerHTML]')))) throw Error('存在独立请求或额外参数，不能借用整张表单的证据');
        return {endpoint: 'POST ' + form.getAttribute('action'), body: new URLSearchParams(new FormData(form, submitter)).toString()};
    }
    window.addEventListener('load', async () => {
        const output = document.createElement('pre'); output.id = 'observed-write-fields'; document.body.append(output);
        try {
            const samples = {}, orders = document.querySelector('[data-site-orders]');
            if (orders) {
                const form = orders.querySelector('form[data-order-return]');
                if (new FormData(form).keys().next().done !== true) throw Error('未获准申请前已经能提交字段');
                await wait(() => orders.querySelector('[data-order-open]'));
                orders.querySelector('[data-order-open]').click();
                await wait(() => orders.querySelector('[data-orders-apply]:enabled:not([hidden])'));
                orders.querySelector('[data-orders-apply]').click();
                const rows = [...form.querySelectorAll('[data-orders-return-lines] .sky-orders-return-line')];
                if (rows.length !== 2) throw Error('可退明细未由真实模板克隆两行');
                form.elements.namedItem('reason').value = '尺码';
                samples.none = entry(form);
                rows.forEach((row, i) => {
                    row.querySelector('[data-return-select]').click();
                    row.querySelector('[name=quantity]').value = String(i + 2);
                });
                samples.both = entry(form);
                rows[0].querySelector('[data-return-select]').click();
                samples.second = entry(form);
            } else {
                for (const form of document.querySelectorAll('form[data-cart-operation="checkout"]')) {
                    await wait(() => form.querySelector('[data-cart-checkout-quote]:enabled:not([hidden])'));
                    for (const field of form.querySelectorAll('input[name]:not([type=hidden]), textarea[name]')) field.value = field.name==='email'?'fields@example.invalid':'样本-' + field.name;
                    for (const country of form.querySelectorAll('select[name]:not([name="paymentMethod"])')) country.value = country.name === 'country' ? 'US' : 'JP';
                    form.querySelector('[data-cart-checkout-quote]').click();
                    await wait(()=>form.querySelector('[name=quoteToken]').value==='field-audit-quote');
                    form.querySelector('[data-cart-payment-start]').click();
                    await wait(() => form.querySelector('select[name="paymentMethod"]:enabled')?.value === 'bacs'&&form.querySelector('[data-cart-order]:enabled:not([hidden])'));
                    samples[form.closest('[data-component-instance]').dataset.componentInstance] = entry(form);
                }
            }
            output.textContent = JSON.stringify(samples);
        } catch (err) { output.textContent = [String(err), ...errors, ...requests, ...Array.from(document.querySelectorAll('[data-site-status]'), el => el.textContent)].join('；'); }
    });
})();
