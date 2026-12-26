/* 购物车只读视图消费服务端快照；写操作由写基座提交，成功必须有本表单刚交换的 Jet 回执。 */

type CartItem = import('./browser-contracts.generated.d.ts').CartItem;
type CartSnapshot = import('./browser-contracts.generated.d.ts').CartSnapshot;

/** 数量输入框的额外标记：用户本次改过、以及上次提交时的值。 */
interface CartQuantityInput extends HTMLInputElement {
    /** 本次输入尚未确认。 */
    _cartDirty?: string;
}

/** 写基座派发的表单。 */
interface CartWriteForm extends HTMLFormElement {
    /** 提交那刻的数量（回执到达后比对，避免把新输入误认成已保存）。 */
    _cartSentQuantity?: string;
}

/** 视图注册表：名字 → 渲染函数。 */
type CartViewRenderer = (root: Element, data: CartSnapshot) => void;

(function (global: WBUITemplatesHost) {
    'use strict';
    const uiWords = globalThis.document?.getElementById?.('words-site-commerce')?.dataset;
    if (global.__wpSiteCommerceReady) return;
    global.__wpSiteCommerceReady = true;
    var views: Record<string, CartViewRenderer> = {}, handled = new WeakSet<Element>(), refreshing = new Map<string, Promise<unknown>>();
    function isSnapshot(data: unknown): data is CartSnapshot {
        return !!data && typeof data === 'object' && 'items' in data && Array.isArray(data.items) &&
            'itemCount' in data && typeof data.itemCount === 'number' && 'total' in data && typeof data.total === 'number' &&
            'empty' in data && typeof data.empty === 'boolean' && 'currency' in data && typeof data.currency === 'string';
    }
    function registerView(name: string, renderer: CartViewRenderer): void {
        views[name] = renderer;
        global.WPSiteData!.register(name, function (root: Element, data: unknown) {
            if (!isSnapshot(data)) throw new Error((uiWords?.cartBadData || '无效的购物车数据'));
            renderer(root, data);
        });
    }
    function text(root: Element, selector: string, value: unknown): void {
        var node = root.querySelector(selector);
        if (node) node.textContent = value == null ? '' : String(value);
    }
    function money(cents: number | undefined, currency: string | undefined): string {
        if (!Number.isSafeInteger(cents)) return '';
        var digits = String(Math.abs(cents as number)).padStart(3, '0');
        return (currency || '') + ' ' + ((cents as number) < 0 ? '-' : '') + digits.slice(0, -2) + '.' + digits.slice(-2);
    }
    function label(root: Element, name: string): string { return root.getAttribute('data-label-' + name) || ''; }
    function visible(root: Element, selector: string, show: boolean): void {
        root.querySelectorAll<HTMLElement>(selector).forEach(function (node) { node.hidden = !show; });
    }
    function stock(root: Element, item: CartItem): string {
        if (item.missing) return label(root, 'off-shelf');
        if (item.available === null || item.available === undefined || !Number.isSafeInteger(item.available)) return label(root, 'unknown');
        if (item.available <= 0) return label(root, 'out');
        if (item.available <= 5 || item.available < item.quantity) return label(root, 'low').replace('%d', String(item.available));
        return label(root, 'in');
    }
    function simulated(): boolean { return !!global.WPSitePreview?.active; }
    function enableWrites(root: Element): void {
        if (!simulated() && !global.WPSiteSession?.csrfToken) throw new Error((uiWords?.cartWait || '访客会话尚未就绪，请刷新页面重试'));
        root.querySelectorAll<HTMLButtonElement>('[data-cart-submit]').forEach(function (button) {
            var form = button.form;
            if (form && !form.hasAttribute('aria-busy')) button.disabled = false;
        });
    }
    const paymentMethodsPath = '/api/site/checkout/payment-methods';
    type PaymentMethodsEndpoint = WPBrowserEndpoints[`GET ${typeof paymentMethodsPath}`];
    type CheckoutChannel = NonNullable<PaymentMethodsEndpoint['data']>[number];
    function isCheckoutChannel(value: unknown): value is CheckoutChannel {
        if (!value || typeof value !== 'object' || Array.isArray(value)) return false;
        const row = value as Record<string, unknown>;
        return typeof row['code'] === 'string' && row['code'].trim() !== '' && typeof row['driver'] === 'string' &&
            typeof row['title'] === 'string' && typeof row['description'] === 'string' &&
            typeof row['icon_url'] === 'string' && typeof row['action_mode'] === 'string' &&
            (row['iframe_js_url'] === undefined || typeof row['iframe_js_url'] === 'string') &&
            (row['client_token'] === undefined || typeof row['client_token'] === 'string') &&
            (row['sdk_params'] === undefined || (row['sdk_params'] !== null && typeof row['sdk_params'] === 'object' && !Array.isArray(row['sdk_params']) &&
                Object.values(row['sdk_params']).every(value => typeof value === 'string')));
    }
    interface CardSDK {
        elements(): { create(kind: string, options: { token: string }): { mount(host: HTMLElement): void } };
        confirmPay(): Promise<{ token?: string }>;
    }
    const cardScripts = new Map<string, Promise<void>>();
    const checkoutChannels = new WeakMap<Element, CheckoutChannel[]>();
    const paymentFields = new WeakMap<Element, (snapshot: CartSnapshot) => void>();
    const approvedCard = new WeakSet<HTMLFormElement>();
    function cardSDK(): CardSDK | undefined {
        return (global as unknown as { Cartadicreditopay?: CardSDK }).Cartadicreditopay;
    }
    function loadCardScript(url: string): Promise<void> {
        if (!['https://widget.cartadicreditopay.com/iframe.js', 'https://stg-gateway.wintopay.com/icashier/iframe.js', 'https://js.cartadicreditopay.com/js/shield/v3', 'https://stg-gateway.wintopay.com/js/shield/v3'].includes(url)) return Promise.reject(new Error('Invalid card SDK'));
        const existing = cardScripts.get(url);
        if (existing) return existing;
        const load = new Promise<void>((resolve, reject) => {
            const el = global.document.createElement('script');
            el.src = url;
            el.onload = () => resolve();
            el.onerror = () => {
                cardScripts.delete(url);
                el.remove();
                reject(new Error('Card SDK unavailable'));
            };
            global.document.head.append(el);
        });
        cardScripts.set(url, load);
        return load;
    }
    function setCheckoutField(form: HTMLFormElement, name: string, value: string): void {
        let input = form.querySelector<HTMLInputElement>('input[name="' + name + '"]');
        if (!input) {
            input = global.document.createElement('input');
            input.type = 'hidden';
            input.name = name;
            form.append(input);
        }
        input.value = value;
    }
    function initCheckout(root: Element, data: CartSnapshot): void {
        const form = root.querySelector<HTMLFormElement>('form[data-cart-operation="checkout"]');
        const fieldset = form?.querySelector('[data-component-part="checkout"]');
        if (!form || !fieldset) return;
        const update = paymentFields.get(form);
        if (update) { update(data); return; }
        if (data.empty || data.total === 0) return;
        const select = global.document.createElement('select');
        select.name = 'paymentMethod';
        select.required = true;
        form.querySelector('input[type="hidden"][name="paymentMethod"]')?.remove();
        const wrapper = global.document.createElement('label');
        wrapper.textContent = (uiWords?.payMethod || '支付方式');
        wrapper.append(select);
        fieldset.prepend(wrapper);
        const card = global.document.createElement('div');
        wrapper.after(card);
        const country = form.querySelector<HTMLSelectElement>('[name="country"]');
        let version = 0;
        let inflight: AbortController | null = null;
        function showCheckoutError(msg: string): void {
            const status = form!.querySelector<HTMLElement>('[data-write-status]');
            if (status) {
                status.textContent = msg;
                status.hidden = false;
            }
        }
        function clearCheckoutError(): void {
            const status = form!.querySelector<HTMLElement>('[data-write-status]');
            if (status) {
                status.textContent = '';
                status.hidden = true;
            }
        }
        async function renderCard(): Promise<void> {
            card.replaceChildren();
            const channel = checkoutChannels.get(form!)?.find((item) => item.code === select.value);
            if (!channel?.iframe_js_url || !channel.client_token) return;
            const current = version;
            const chosen = select.value;
            await loadCardScript(channel.iframe_js_url);
            if (channel.sdk_params?.shield_script_url) await loadCardScript(channel.sdk_params.shield_script_url);
            if (current !== version || select.value !== chosen || !cardSDK()) return;
            cardSDK()!.elements().create('card', { token: channel.client_token }).mount(card);
        }
        const loadFailed = (uiWords?.payLoadFailed || '支付方式加载失败，请稍后重试。');
        function resetSelection(): void {
            ++version;
            inflight?.abort();
            inflight = null;
            checkoutChannels.delete(form!);
            select.replaceChildren();
            select.disabled = true;
            card.replaceChildren();
        }
        async function refresh(current: number): Promise<void> {
            inflight = typeof AbortController === 'function' ? new AbortController() : null;
            if (!Number.isSafeInteger(data.total)) {
                showCheckoutError(loadFailed);
                return;
            }
            const query = new URLSearchParams({
                project: root.getAttribute('data-project-id') || '',
                currency: data.currency,
                amount: `${BigInt(data.total)}`,
                country: country?.value || '',
            } satisfies PaymentMethodsEndpoint['input']);
            const init: RequestInit = inflight
                ? { cache: 'no-store', credentials: 'same-origin', redirect: 'error', headers: { Accept: 'application/json' }, signal: inflight.signal }
                : { cache: 'no-store', credentials: 'same-origin', redirect: 'error', headers: { Accept: 'application/json' } };
            const response = await global.fetch(paymentMethodsPath + '?' + query, init);
            if (current !== version) return;
            const reader = global.WBUI?.writeBase;
            let payload: unknown = null;
            if (reader && typeof reader.readJSON === 'function') {
                payload = await reader.readJSON(response).catch(() => null);
                if (current !== version) return;
                if (!response.ok || !payload) {
                    showCheckoutError(loadFailed);
                    return;
                }
            } else {
                if (!response.ok || response.headers.get('Content-Type')?.split(';')[0].trim().toLowerCase() !== 'application/json') {
                    showCheckoutError(loadFailed);
                    return;
                }
                payload = await response.json().catch(() => null);
                if (current !== version) return;
            }
            if (!payload || typeof payload !== 'object' || !('code' in payload) || payload.code !== response.status ||
                !('message' in payload) || typeof payload.message !== 'string' ||
                !('data' in payload) || !Array.isArray(payload.data) || !payload.data.every(isCheckoutChannel)) {
                showCheckoutError(loadFailed);
                return;
            }
            const channels: CheckoutChannel[] = payload.data;
            if (channels.length === 0) {
                showCheckoutError((uiWords?.payNone || '当前暂无可用支付方式。'));
                return;
            }
            checkoutChannels.set(form!, channels);
            select.disabled = false;
            clearCheckoutError();
            select.replaceChildren(...channels.map((channel) => new Option(channel.title, channel.code)));
            await renderCard();
        }
        const refreshSelection = () => {
            resetSelection();
            if (data.empty || data.total === 0) return;
            const current = version;
            void refresh(current).catch((err) => {
                if (current !== version) return;
                if (err && typeof err === 'object' && 'name' in err && (err as { name?: string }).name === 'AbortError') return;
                showCheckoutError((uiWords?.payNetwork || '网络异常，无法更新支付方式，请重试。'));
            });
        };
        paymentFields.set(form, (snapshot) => {
            const changed = snapshot.currency !== data.currency || snapshot.total !== data.total || snapshot.empty !== data.empty;
            data = snapshot;
            wrapper.hidden = snapshot.empty || snapshot.total === 0;
            if (wrapper.hidden) resetSelection();
            else if (changed) refreshSelection();
        });
        country?.addEventListener('change', refreshSelection);
        select.addEventListener('change', () => {
            void renderCard().catch(() => {
                showCheckoutError((uiWords?.payWidgetFail || '支付组件加载失败，请刷新页面或切换支付方式。'));
            });
        });
        form.addEventListener('submit', (event) => {
            if (approvedCard.delete(form)) return;
            const channel = checkoutChannels.get(form)?.find((item) => item.code === select.value);
            if (!data.empty && data.total !== 0 && !channel) {
                event.preventDefault();
                event.stopImmediatePropagation();
                return;
            }
            if (!channel?.iframe_js_url) { setCheckoutField(form, 'paymentToken', ''); return; }
            event.preventDefault();
            event.stopImmediatePropagation();
            const sdk = cardSDK();
            if (!sdk) {
                showCheckoutError((uiWords?.payWidgetWait || '支付组件尚未就绪，请稍候重试。'));
                return;
            }
            void sdk.confirmPay().then((result) => {
                if (!checkoutChannels.get(form)?.includes(channel) || channel.code !== select.value) return;
                if (!result.token) {
                    showCheckoutError((uiWords?.payAuthFailed || '支付授权未完成，请核对银行卡信息后重试。'));
                    return;
                }
                setCheckoutField(form, 'paymentToken', result.token);
                const shield = (global as unknown as {cartaDiCreditoPayShield?: {getSessionId(): string}}).cartaDiCreditoPayShield;
                setCheckoutField(form, 'paymentSession', shield?.getSessionId() || '');
                approvedCard.add(form);
                form.requestSubmit();
            }).catch((err) => {
                const detail = err instanceof Error && err.message ? err.message : ((uiWords?.payCardFailed || '银行卡校验失败，请检查卡信息后重试。'));
                showCheckoutError(detail);
            });
        }, true);
        refreshSelection();
    }
    function runPaymentAction(receipt: Element): boolean {
        const type = receipt.getAttribute('data-payment-action');
        const target = receipt.getAttribute('data-payment-url');
        if (!target || (type !== 'redirect' && type !== 'form_post')) return false;
        if (type === 'redirect' && target.startsWith('/api/site/payments/mock/') && !target.startsWith('//')) {
            global.location.assign(target);
            return true;
        }
        const dest = new URL(target);
        if (dest.protocol !== 'https:' || dest.username || dest.password) return false;
        if (type === 'redirect') { global.location.assign(dest.href); return true; }
        const form = global.document.createElement('form');
        form.method = 'post';
        form.action = dest.href;
        form.hidden = true;
        receipt.querySelectorAll<HTMLElement>('[data-payment-field]').forEach((el) => {
            const input = global.document.createElement('input');
            input.type = 'hidden';
            input.name = el.getAttribute('data-payment-field') || '';
            input.value = el.getAttribute('data-payment-value') || '';
            form.append(input);
        });
        global.document.body.append(form);
        HTMLFormElement.prototype.submit.call(form);
        return true;
    }
    registerView('cartState', function (root: Element, data: CartSnapshot) {
        if (!simulated()) initCheckout(root, data);
        var key = root.querySelector<HTMLInputElement>('[name="requestId"]');
        if (key && !key.value) key.value = global.crypto.randomUUID();
        enableWrites(root);
        visible(root, '[data-cart-submit]', true);
        text(root, '[data-site-status]', '');
    });
    registerView('cartCount', function (root: Element, data: CartSnapshot) { root.textContent = String(data.itemCount); });
    registerView('cart', function (root: Element, data: CartSnapshot) {
        var host = root.querySelector('[data-cart-items]');
        // const 让判空收窄在回调里继续成立。
        const template = root.querySelector<HTMLTemplateElement>('template[data-cart-row]');
        if (!host || !template || !Array.isArray(data.items)) return;
        var old = new Map<string, Element>();
        host.querySelectorAll('[data-variant-id]').forEach(function (row) { old.set(row.getAttribute('data-variant-id') || '', row); });
        data.items.forEach(function (item) {
            if (!item) return;
            var row = old.get(item.variantId);
            if (!row) {
                row = template.content.firstElementChild!.cloneNode(true) as HTMLElement;
                row.setAttribute('data-variant-id', item.variantId);
                row.querySelectorAll<HTMLInputElement>('[name="variantId"]').forEach(function (field) { field.value = item.variantId; });
                host!.appendChild(row);
            }
            old.delete(item.variantId);
            row.classList.toggle('is-missing', !!item.missing);
            text(row, '[data-cart-name]', item.productName || (item.missing ? label(root, 'off-shelf') : ''));
            text(row, '[data-cart-variant]', item.variantLabel);
            text(row, '[data-cart-unit]', item.missing ? '—' : money(item.unitPrice, data.currency));
            text(row, '[data-cart-line]', item.missing ? '—' : money(item.lineTotal, data.currency));
            text(row, '[data-cart-stock]', stock(root, item));
            var quantity = row.querySelector('.sky-cart-qty-input') as CartQuantityInput | null;
            if (quantity) {
                if (global.document.activeElement !== quantity && !quantity.hasAttribute('data-cart-dirty')) quantity.value = String(item.quantity);
                quantity.max = String(item.maxQuantity);
                quantity.disabled = !!item.missing;
            }
            var update = row.querySelector<HTMLElement>('[data-cart-update]');
            if (update) update.hidden = !!item.missing;
        });
        old.forEach(function (row) { row.remove(); });
        visible(root, '[data-cart-empty]', !!data.empty);
        visible(root, '[data-cart-total-wrap], [data-cart-clear], [data-cart-checkout]', !data.empty);
        var discount = !data.empty && (data.ruleDiscount || 0) > 0 ? data.ruleDiscount : 0;
        visible(root, '[data-cart-discount-wrap]', discount > 0);
        text(root, '[data-cart-discount]', discount > 0 ? '-' + money(discount, data.currency) : '');
        visible(root, '[data-cart-freeship]', !data.empty && !!data.freeShipping);
        var payable = discount > 0 ? (typeof data.payableTotal === 'number' ? data.payableTotal : Math.max(0, data.total - discount)) : data.total;
        text(root, '[data-cart-total]', money(payable, data.currency));
        enableWrites(root);
        text(root, '[data-site-status]', '');
    });
    function refreshCarts(project: string): void {
        // 同一工程的前次刷新结束再读，避免共享 GET 去重把新写入误认成旧快照。
        var work = (refreshing.get(project) || Promise.resolve()).then(function () {
            var reads: unknown[] = [];
            global.document.querySelectorAll('[data-site-cart][data-site-read]').forEach(function (node) {
                if (node.getAttribute('data-project-id') === project) reads.push(global.WPSiteData!.refresh(node));
            });
            return Promise.all(reads);
        });
        refreshing.set(project, work);
        work.finally(function () { if (refreshing.get(project) === work) refreshing.delete(project); });
    }
    global.document.addEventListener('input', function (event) {
        var input = event.target;
        if (input instanceof Element && input.matches('.sky-cart-qty-input')) input.setAttribute('data-cart-dirty', '');
    });
    global.document.addEventListener('submit', function (event) {
        var form = event.target;
        if (form instanceof HTMLFormElement && form.matches('form[data-cart-update]') && !form.hasAttribute('aria-busy')) {
            var input = form.querySelector<HTMLInputElement>('.sky-cart-qty-input');
            (form as CartWriteForm)._cartSentQuantity = input ? input.value : '';
        }
    }, true);
    global.document.addEventListener('write:success', function (event) {
        var form = event.target;
        if (!(form instanceof HTMLFormElement)) return;
        if (simulated() || !form.matches('form[data-cart-operation]')) return;
        var op = form.getAttribute('data-cart-operation'), result = form.querySelector<HTMLElement>('[data-cart-result]');
        var receipt = result?.firstElementChild;
        if (!result || result.childElementCount !== 1 || !receipt || !receipt.matches('[role="status"][data-cart-receipt]') || receipt.getAttribute('data-cart-receipt') !== op || handled.has(receipt)) return;
        handled.add(receipt);
        // 等待回执期间仍可编辑数量，不把新输入误认成刚保存的值。
        var quantity = form.querySelector<HTMLInputElement>('.sky-cart-qty-input');
        if (quantity && quantity.value === (form as CartWriteForm)._cartSentQuantity) quantity.removeAttribute('data-cart-dirty');
        if (op === 'checkout') {
            result.hidden = false;
            if (receipt.hasAttribute('data-payment-error')) return;
            // 写基座会恢复本次临时禁用的按钮；整组永久关闭，保留这笔订单的 requestId。
            var fields = form.querySelector<HTMLFieldSetElement>('[data-component-part="checkout"]');
            if (fields) {
                fields.disabled = true;
                fields.hidden = true;
            }
            result.hidden = false;
            if (!runPaymentAction(receipt)) global.WPSiteActions?.run(form, 'success');
        }
        var cart = form.closest('[data-site-cart]');
        if (cart) refreshCarts(cart.getAttribute('data-project-id') || '');
    });
    // 预览基座是可选能力：只有确实提供了 registerPreview 才挂预览。
    if (typeof global.WPSiteData!.registerPreview === 'function') {
        function previewSnapshot(state: string): CartSnapshot {
            if (state === 'empty') return { items: [], lineCount: 0, total: 0, ruleDiscount: 0, freeShipping: false, payableTotal: 0, itemCount: 0, currency: 'CNY', empty: true };
            return {
                items: [{
                    variantId: 'preview-item', productId: 'preview-product', sku: '', productName: (uiWords?.demoCartBag || '预览商品 · 亚麻手提包'), variantLabel: (uiWords?.demoCartStyle || '自然色 · 标准款'),
                    unitPrice: 4900, lineTotal: 9800, quantity: 2, available: state === 'out-of-stock' ? 0 : null,
                    maxQuantity: state === 'out-of-stock' ? 0 : 99, missing: false
                }],
                lineCount: 1, total: 9800, ruleDiscount: 0, freeShipping: false, payableTotal: 9800, itemCount: 2, currency: 'CNY', empty: false
            };
        }
        var cartPreviewStates = ['default', 'loading', 'empty', 'service-error', 'validation-error', 'submitting', 'out-of-stock'];
        var checkoutPreviewStates = ['default', 'success', 'validation-error', 'service-error', 'variant-required', 'submitting'];
        global.WPSiteData!.registerPreview('cart', function (root: Element, state: string) {
            views.cart(root, previewSnapshot(state));
            var status: Record<string, string> = {
                loading: (uiWords?.cartloading || '正在加载购物车…'), 'service-error': (uiWords?.demoCartFail || '预览：购物车暂时无法读取，请重试。'),
                'validation-error': (uiWords?.demoCartQty || '预览：请填写有效数量。'), submitting: (uiWords?.cartUpdating || '正在更新购物车…')
            };
            if (status[state]) text(root, '[data-site-status]', status[state]);
            if (state === 'loading') visible(root, '[data-cart-items], [data-cart-discount-wrap], [data-cart-freeship], [data-cart-total-wrap], [data-cart-clear], [data-cart-checkout]', false);
        }, cartPreviewStates);
        global.WPSiteData!.registerPreview('cartCount', function (root: Element, state: string) { views.cartCount(root, previewSnapshot(state)); }, ['default', 'empty']);
        global.WPSiteData!.registerPreview('cartState', function (root: Element, state: string) {
            enableWrites(root);
            visible(root, '[data-cart-submit]', true);
            var message: Record<string, string> = {
                'validation-error': (uiWords?.demoCheckInput || '预览：请检查必填信息。'), 'service-error': (uiWords?.demoCheckFail || '预览：服务暂时不可用，填写内容已保留。'),
                'variant-required': (uiWords?.demoVariant || '预览：请选择商品规格。'), submitting: (uiWords?.demoSubmitting || '预览：正在提交…')
            };
            if (message[state]) { text(root, '[data-write-status]', message[state]); visible(root, '[data-write-status]', true); }
            if (state === 'success' && root.querySelector('[data-checkout-result]')) {
                text(root, '[data-checkout-result]', (uiWords?.demoPaid || '预览：示例订单 PREVIEW-ORDER 已付款，合计 CNY 98.00。'));
                visible(root, '[data-checkout-result]', true);
            }
        }, checkoutPreviewStates);
    }
})(window as WBUITemplatesHost);
