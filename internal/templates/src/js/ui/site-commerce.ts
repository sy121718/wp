(function (global: WBUITemplatesHost) {
    'use strict';
    const uiWords = globalThis.document?.getElementById?.('words-site-commerce')?.dataset;
    if (global.__wpSiteCommerceReady) return;
    global.__wpSiteCommerceReady = true;
    const handled = new WeakSet<Element>();
    type CheckoutFact = {total: string; currency: string; empty: boolean; canCheckout: boolean; quoteToken: string; paymentMethod: string; country: string; expires: number};
    const acceptedQuotes = new WeakMap<HTMLFormElement, CheckoutFact>();
    const quoteRequests = new WeakMap<HTMLElement, {method: string; country: string}>();
    const paymentReady = new WeakSet<HTMLFormElement>();
    const quoteTimers = new WeakMap<HTMLFormElement, number>();
    function text(root: Element, selector: string, value: unknown): void { const el = root.querySelector(selector); if (el) el.textContent = value == null ? '' : String(value); }
    function simulated(): boolean { return !!global.WPSitePreview?.active; }
    function stateDriver(reader: HTMLElement): HTMLElement {
        const peers = Array.from(document.querySelectorAll<HTMLElement>('[data-cart-state-reader]')).filter(peer => peer.dataset.readSrc === reader.dataset.readSrc);
        return peers.find(peer => peer.getClientRects().length !== 0 && !peer.closest('[hidden]')) || peers[0] || reader;
    }
    function stateReady(root: Element): boolean {
        const reader = root.querySelector<HTMLElement>('[data-cart-state-reader]');
        if (!reader) return true;
        const driver = stateDriver(reader);
        return driver.dataset.cartStatePending !== 'true' && !driver.querySelector('[data-read-error]') && !!reader.querySelector('[data-cart-state]');
    }
    function enableWrites(root: Element): void {
        if (!simulated() && !global.WPSiteSession?.csrfToken) throw new Error((uiWords?.cartWait || '访客会话尚未就绪，请刷新页面重试'));
        root.querySelectorAll<HTMLButtonElement>('[data-cart-submit]').forEach(function (button) {
            var form = button.form;
            if (form && !form.hasAttribute('aria-busy')) {
                const checkout = form.dataset.cartOperation === 'checkout';
                const facts = root.querySelector<HTMLElement>('[data-cart-state]');
                const purchase = form.dataset.cartOperation === 'add';
                const quote = acceptedQuotes.get(form);
                const ready = quote && (quote.total === '0' || paymentReady.has(form));
                button.disabled = (checkout && (facts?.dataset.cartCanCheckout !== 'true' || !stateReady(root) || button.hasAttribute('data-cart-order') && !ready)) || (purchase && !form.querySelector('[data-purchase-facts]'));
            }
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
    const paymentFields = new WeakMap<Element, (snapshot: CheckoutFact | null, activate?: boolean) => void>();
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
    // 通道与 iframe 令牌只由用户的“选择支付方式”动作初始化，金额来自已接受的正式报价。
    function initCheckout(root: Element, initial: CheckoutFact): void {
        const form = root.querySelector<HTMLFormElement>('form[data-cart-operation="checkout"]');
        const fieldset = form?.querySelector('[data-component-part="checkout"]');
        if (!form || !fieldset) return;
        const update = paymentFields.get(form);
        if (update) { update(initial, true); return; }
        const wrapper = fieldset.querySelector<HTMLElement>('[data-payment-choice]');
        const method = wrapper?.querySelector<HTMLSelectElement>('select[name="paymentMethod"]');
        if (!wrapper || !method) return;
        const select = method;
        const choices = wrapper;
        const reprepare = form.querySelector<HTMLElement>('[data-payment-reprepare]');
        const card = global.document.createElement('div');
        choices.after(card);
        let data = initial;
        let version = 0;
        let inflight: AbortController | null = null;
        let loaded: {total: string; currency: string; method: string; country: string} | null = null;
        let preferred = select.value;
        let loadedReady = false;
        function showCheckoutError(message: string): void {
            const status = form!.querySelector<HTMLElement>('[data-write-status]');
            if (status) { status.textContent = message; status.hidden = false; }
        }
        function clearCheckoutError(): void {
            const status = form!.querySelector<HTMLElement>('[data-write-status]');
            if (status) { status.textContent = ''; status.hidden = true; }
        }
        function matches(snapshot: CheckoutFact): boolean {
            return loadedReady && !!loaded && loaded.total === snapshot.total && loaded.currency === snapshot.currency &&
                loaded.country === snapshot.country && loaded.method === select.value && snapshot.paymentMethod === select.value;
        }
        function prepareState(snapshot: CheckoutFact | null): void {
            paymentReady.delete(form!);
            if (snapshot) {
                data = snapshot;
                if (snapshot.total === '0' || matches(snapshot)) paymentReady.add(form!);
            }
            if (reprepare) reprepare.hidden = !snapshot || snapshot.total === '0' || !loaded || matches(snapshot);
            card.hidden = !snapshot || snapshot.total === '0' || !paymentReady.has(form!);
            choices.hidden = snapshot?.total === '0';
            enableWrites(root);
        }
        async function renderCard(current: number): Promise<void> {
            card.replaceChildren();
            const channel = checkoutChannels.get(form!)?.find(item => item.code === select.value);
            if (!channel?.iframe_js_url || !channel.client_token) return;
            const chosen = select.value;
            await loadCardScript(channel.iframe_js_url);
            if (channel.sdk_params?.shield_script_url) await loadCardScript(channel.sdk_params.shield_script_url);
            if (current !== version || chosen !== select.value || !cardSDK()) return;
            cardSDK()!.elements().create('card', {token: channel.client_token}).mount(card);
        }
        async function refresh(current: number, snapshot: CheckoutFact): Promise<void> {
            inflight = new AbortController();
            const query = new URLSearchParams({
                project: root.getAttribute('data-project-id') || '', currency: snapshot.currency,
                amount: `${BigInt(snapshot.total)}`, country: snapshot.country || '',
            } satisfies PaymentMethodsEndpoint['input']);
            const channelTitle = global.extendPaymentMethods?.(choices, query);
            const response = await global.fetch(paymentMethodsPath + '?' + query, {
                cache: 'no-store', credentials: 'same-origin', redirect: 'error', signal: inflight.signal, headers: {Accept: 'application/json'},
            });
            const payload: unknown = await global.WBUI?.writeBase?.readJSON(response).catch(() => null);
            if (current !== version) return;
            if (!response.ok || !payload || typeof payload !== 'object' || !('code' in payload) || payload.code !== response.status ||
                !('message' in payload) || typeof payload.message !== 'string' || !('data' in payload) ||
                !Array.isArray(payload.data) || !payload.data.every(isCheckoutChannel)) {
                showCheckoutError(uiWords?.payLoadFailed || '支付方式加载失败，请稍后重试。');
                return;
            }
            const channels: CheckoutChannel[] = payload.data;
            if (!channels.length) {
                select.replaceChildren(); select.disabled = true; checkoutChannels.delete(form!); loaded = null;
                showCheckoutError(uiWords?.payNone || '当前暂无可用支付方式。');
                return;
            }
            checkoutChannels.set(form!, channels);
            select.replaceChildren(...channels.map(channel => {
                const title = channelTitle?.(channel) ?? channel.title;
                return new Option(title, channel.code);
            }));
            if (channels.some(channel => channel.code === preferred)) select.value = preferred;
            select.disabled = false;
            preferred = select.value;
            loaded = {total: snapshot.total, currency: snapshot.currency, country: snapshot.country || '', method: select.value};
            clearCheckoutError();
            await renderCard(current);
            if (current !== version) return;
            loadedReady = true;
            if (snapshot.paymentMethod !== select.value) {
                // 首次选择或更换渠道可能命中 PaymentMethod 优惠，保留选择并仅重新核价。
                invalidateCheckoutQuote(form!);
                const quoteButton = form!.querySelector<HTMLButtonElement>('button[data-cart-checkout-quote]');
                if (quoteButton) form!.requestSubmit(quoteButton);
            } else prepareState(snapshot);
        }
        function activate(snapshot: CheckoutFact): void {
            ++version; inflight?.abort(); inflight = null;
            preferred = select.value || preferred;
            // 重新准备支付时立即移除上一轮渠道、卡号尾码和 iframe，失败或迟到响应不能将它们恢复。
            select.replaceChildren();
            checkoutChannels.delete(form!);
            card.replaceChildren();
            loaded = null;
            loadedReady = false;
            paymentReady.delete(form!); approvedCard.delete(form!);
            setCheckoutField(form!, 'paymentToken', ''); setCheckoutField(form!, 'paymentSession', '');
            card.hidden = true; select.disabled = true; choices.hidden = false;
            const current = version;
            if (reprepare) reprepare.hidden = true;
            enableWrites(root);
            void refresh(current, snapshot).catch(error => {
                if (current !== version || error && typeof error === 'object' && 'name' in error && error.name === 'AbortError') return;
                showCheckoutError(uiWords?.payNetwork || '网络异常，无法更新支付方式，请重试。');
            });
        }
        paymentFields.set(form, (snapshot, start = false) => {
            if (start && snapshot) { activate(snapshot); return; }
            ++version; inflight?.abort(); inflight = null;
            approvedCard.delete(form);
            setCheckoutField(form, 'paymentToken', ''); setCheckoutField(form, 'paymentSession', '');
            prepareState(snapshot);
        });
        select.addEventListener('change', () => { preferred = select.value; });
        form.addEventListener('submit', event => {
            if ((event as SubmitEvent).submitter?.hasAttribute('data-cart-checkout-quote')) return;
            if (approvedCard.delete(form)) return;
            const quote = acceptedQuotes.get(form);
            const channel = checkoutChannels.get(form)?.find(item => item.code === select.value);
            if (!quote || quote.total !== '0' && (!paymentReady.has(form) || !channel || !matches(quote))) {
                event.preventDefault(); event.stopImmediatePropagation(); return;
            }
            if (!channel?.iframe_js_url) { setCheckoutField(form, 'paymentToken', ''); return; }
            event.preventDefault(); event.stopImmediatePropagation();
            const sdk = cardSDK();
            if (!sdk) { showCheckoutError(uiWords?.payWidgetWait || '支付组件尚未就绪，请稍候重试。'); return; }
            const token = quote.quoteToken;
            void sdk.confirmPay().then(result => {
                if (!paymentReady.has(form) || acceptedQuotes.get(form)?.quoteToken !== token || !checkoutChannels.get(form)?.includes(channel) || channel.code !== select.value) return;
                if (!result.token) { showCheckoutError(uiWords?.payAuthFailed || '支付授权未完成，请核对银行卡信息后重试。'); return; }
                setCheckoutField(form, 'paymentToken', result.token);
                const shield = (global as unknown as {cartaDiCreditoPayShield?: {getSessionId(): string}}).cartaDiCreditoPayShield;
                setCheckoutField(form, 'paymentSession', shield?.getSessionId() || '');
                approvedCard.add(form); form.requestSubmit();
            }).catch(error => showCheckoutError(error instanceof Error && error.message ? error.message : (uiWords?.payCardFailed || '银行卡校验失败，请检查卡信息后重试。')));
        }, true);
        activate(initial);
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
    // 每次输入变化都换掉独立报价宿主，原生请求的 isCurrent 会拒绝旧目标上的迟到结果。
    function invalidateCheckoutQuote(form: HTMLFormElement): void {
        const timer = quoteTimers.get(form); if (timer !== undefined) global.clearTimeout(timer); quoteTimers.delete(form);
        acceptedQuotes.delete(form); paymentReady.delete(form); paymentFields.get(form)?.(null);
        const token = form.querySelector<HTMLInputElement>('[name="quoteToken"]');
        if (token) token.value = '';
        const target = form.querySelector<HTMLElement>('[data-checkout-quote-result]');
        if (!target) return;
        const hadQuote = !!target.childElementCount || target.hasAttribute('aria-busy');
        const next = target.cloneNode(false) as HTMLElement;
        next.removeAttribute('aria-busy');
        target.replaceWith(next);
        if (hadQuote) form.querySelector<HTMLElement>('[data-checkout-quote-stale]')?.removeAttribute('hidden');
    }
    document.addEventListener('input', event => {
        const field = event.target;
        if (!(field instanceof HTMLInputElement || field instanceof HTMLSelectElement || field instanceof HTMLTextAreaElement)) return;
        if (field.form?.dataset.cartOperation === 'checkout') invalidateCheckoutQuote(field.form);
    });
    document.addEventListener('change', event => {
        const field = event.target;
        if (!(field instanceof HTMLInputElement || field instanceof HTMLSelectElement || field instanceof HTMLTextAreaElement)) return;
        if (field.form?.dataset.cartOperation === 'checkout') invalidateCheckoutQuote(field.form);
    });
    document.addEventListener('submit', event => {
        const form = event.target;
        if (!(form instanceof HTMLFormElement) || !(event as SubmitEvent).submitter?.hasAttribute('data-cart-checkout-quote')) return;
        invalidateCheckoutQuote(form);
        form.querySelector<HTMLElement>('[data-checkout-quote-stale]')?.setAttribute('hidden','');
        const target = form.querySelector<HTMLElement>('[data-checkout-quote-result]');
        if (target) quoteRequests.set(target, {method: form.querySelector<HTMLSelectElement>('[name="paymentMethod"]')?.value || '', country: form.querySelector<HTMLSelectElement>('[name="country"]')?.value || ''});
    }, true);
    const unsavedQuantities = new WeakMap<Element, Map<string, {value: string; focused: boolean}>>();
    function refreshCarts(project: string): void {
        document.querySelectorAll<HTMLButtonElement>('button[data-cart-refresh]').forEach(button => {
            const target = document.querySelector(button.dataset.readTarget || ':not(*)');
            const owner = target?.closest('[data-site-cart]');
            if (owner && owner.getAttribute('data-project-id') !== project) return;
            if (!(target instanceof HTMLElement) || target.getClientRects().length === 0 || target.closest('[hidden]')) return;
            if (target.matches('[data-cart-state-reader]')) {
                if (stateDriver(target) !== target) return;
                target.dataset.cartStatePending = 'true';
            }
            document.querySelectorAll<HTMLButtonElement>('form[data-cart-operation="checkout"] [data-cart-submit]').forEach(button => { button.disabled = true; });
            button.click();
        });
    }
    function scanCartUI(): void {
        if (!simulated() && global.WPSiteSession?.csrfToken) {
            let activated = false;
            document.querySelectorAll<HTMLElement>('[data-cart-read], [data-purchase-options]').forEach(host => {
                if (host.hasAttribute('data-read-trigger')) return;
                if (host.matches('[data-cart-state-reader]') && stateDriver(host) !== host) return;
                host.dataset.readTrigger = 'load';
                activated = true;
            });
            if (activated) global.WBUI?.scan(document);
        }
        document.querySelectorAll<HTMLElement>('[data-site-cart]').forEach(root => {
            const facts = root.querySelector<HTMLElement>('[data-cart-state]');
            if (simulated()) {
                root.querySelectorAll<HTMLElement>('[data-cart-read]').forEach(el => {
                    el.removeAttribute('data-read-trigger');
                    el.querySelector<HTMLElement>('[data-cart-loading]')?.setAttribute('hidden', '');
                    el.querySelector<HTMLElement>('[data-cart-preview]')?.removeAttribute('hidden');
                });
                return;
            }
            if (!global.WPSiteSession?.csrfToken) return;

            global.initSavedPicker?.(root);
            global.initRecentViews?.(root);
            const changes = unsavedQuantities.get(root);
            if (changes) {
                root.querySelectorAll<HTMLElement>('[data-cart-line-id]').forEach(row => {
                    const change = changes.get(row.dataset.cartLineId || '');
                    const input = row.querySelector<HTMLInputElement>('.sky-cart-qty-input');
                    if (!change || !input) return;
                    input.value = change.value;
                    input.setAttribute('data-cart-dirty', '');
                    row.querySelector<HTMLElement>('[data-cart-unsaved]')?.removeAttribute('hidden');
                    if (change.focused && document.activeElement === document.body) input.focus({preventScroll: true});
                });
                for (const key of changes.keys()) {
                    if (!Array.from(root.querySelectorAll<HTMLElement>('[data-cart-line-id]')).some(row => row.dataset.cartLineId === key)) changes.delete(key);
                }
            }
            const key = root.querySelector<HTMLInputElement>('[name="requestId"]');
            if (key && !key.value) key.value = global.crypto.randomUUID();
            enableWrites(root);
            const paymentButton = root.querySelector<HTMLButtonElement>('[data-cart-payment-start]');
            const checkoutForm = paymentButton?.form;
            const quote = checkoutForm ? acceptedQuotes.get(checkoutForm) : undefined;
            if (paymentButton) { paymentButton.disabled = !quote || facts?.dataset.cartCanCheckout !== 'true'; paymentButton.hidden = quote?.total === '0'; }
            root.querySelectorAll<HTMLElement>('[data-cart-submit]').forEach(el => { el.hidden = false; });
        });
    }
    document.addEventListener('wb:content-ready', event => {
        const reader = (event as CustomEvent<WBRescanDetail>).detail?.el;
        if (reader instanceof HTMLElement && reader.matches('[data-checkout-quote-result]')) {
            const form = reader.closest('form');
            const quote = reader.querySelector<HTMLElement>('[data-checkout-quote-token]');
            const token = form?.querySelector<HTMLInputElement>('[name="quoteToken"]');
            const source = quoteRequests.get(reader);
            if (form && quote && token && quote.dataset.checkoutQuoteToken && source && /^\d+$/.test(quote.dataset.quoteTotal || '') && quote.dataset.quoteCurrency) {
                const expires = Number(quote.dataset.quoteExpiresUnix);
                if (!Number.isSafeInteger(expires) || expires * 1000 <= Date.now()) { invalidateCheckoutQuote(form); return; }
                token.value = quote.dataset.checkoutQuoteToken;
                const snapshot: CheckoutFact = {total: quote.dataset.quoteTotal!, currency: quote.dataset.quoteCurrency, empty: false, canCheckout: true, quoteToken: token.value, paymentMethod: source.method, country: source.country, expires};
                acceptedQuotes.set(form, snapshot);
                quoteTimers.set(form, global.setTimeout(() => {
                    if (acceptedQuotes.get(form) !== snapshot) return;
                    invalidateCheckoutQuote(form); scanCartUI();
                }, expires * 1000 - Date.now()));
                if (snapshot.total === '0') paymentReady.add(form);
                paymentFields.get(form)?.(snapshot);
                form.querySelector<HTMLElement>('[data-checkout-quote-stale]')?.setAttribute('hidden','');
                scanCartUI();
            }
            return;
        }
        if (!(reader instanceof HTMLElement) || !reader.matches('[data-cart-state-reader]') || !reader.querySelector('[data-cart-state]')) return;
        delete reader.dataset.cartStatePending;
        document.querySelectorAll<HTMLElement>('[data-cart-state-reader]').forEach(peer => {
            if (peer === reader || peer.dataset.readSrc !== reader.dataset.readSrc) return;
            peer.replaceChildren(...Array.from(reader.childNodes, node => node.cloneNode(true)));
        });
        scanCartUI();
    });
    document.addEventListener('click', event => {
        const source = event.target;
        if (!(source instanceof Element) || simulated()) return;
        const button = source.closest<HTMLButtonElement>('[data-cart-payment-start]');
        const form = button?.form;
        const quote = form ? acceptedQuotes.get(form) : undefined;
        const root = form?.closest('[data-site-cart]');
        if (button && !button.disabled && root && quote) initCheckout(root, quote);
    });
    (global.WBUI as WBUIRuntime | undefined)?.registerControl<HTMLFormElement>('form[data-cart-operation="checkout"]', 'CheckoutQuoteLease', (form, signal) => {
        signal.addEventListener('abort', () => {
            const timer = quoteTimers.get(form); if (timer !== undefined) global.clearTimeout(timer);
            quoteTimers.delete(form); paymentFields.get(form)?.(null);
        }, {once: true});
    });
    global.WBUI?.register(scanCartUI);
    global.WPSiteData?.register('visitorSession', scanCartUI);
    document.addEventListener('input', event => {
        const input = event.target;
        if (!(input instanceof HTMLInputElement) || !input.matches('.sky-cart-qty-input')) return;
        const root = input.closest('[data-site-cart]');
        const row = input.closest<HTMLElement>('[data-cart-line-id]');
        if (!root || !row?.dataset.cartLineId) return;
        const changes = unsavedQuantities.get(root) || new Map();
        changes.set(row.dataset.cartLineId, {value: input.value, focused: document.activeElement === input});
        unsavedQuantities.set(root, changes);
        input.setAttribute('data-cart-dirty', '');
        row.querySelector<HTMLElement>('[data-cart-unsaved]')?.removeAttribute('hidden');
    });
    const sentQuantities = new WeakMap<HTMLFormElement, string>();
    document.addEventListener('submit', event => {
        if (event.target instanceof HTMLFormElement) {
            const quantity = event.target.querySelector<HTMLInputElement>('.sky-cart-qty-input');
            if (quantity) sentQuantities.set(event.target, quantity.value);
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
        const quantity = form.querySelector<HTMLInputElement>('.sky-cart-qty-input');
        if (quantity && quantity.value === sentQuantities.get(form)) {
            quantity.removeAttribute('data-cart-dirty');
            const root = form.closest('[data-site-cart]');
            const row = form.closest<HTMLElement>('[data-cart-line-id]');
            if (root && row?.dataset.cartLineId) unsavedQuantities.get(root)?.delete(row.dataset.cartLineId);
        }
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
        if (cart) {
            const project = cart.getAttribute('data-project-id') || '';
            document.querySelectorAll<HTMLFormElement>('form[data-cart-operation="checkout"]').forEach(checkout => {
                if (checkout.closest('[data-site-cart]')?.getAttribute('data-project-id') === project) invalidateCheckoutQuote(checkout);
            });
            refreshCarts(project);
        }
    });
})(window as WBUITemplatesHost);
