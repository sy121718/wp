/* 规格只按构建的维度键和值键选 SKU；价格、库存只展示服务端事实。 */
(function (global: WBUIGlobalHost) {
    'use strict';
    const uiWords = globalThis.document?.getElementById?.('words-site-product')?.dataset;

    // 变体事实：服务端交的 known/enabled/price/available 只用于展示。
    type VariantFact = import('./browser-contracts.generated.d.ts').PublicVariantResp;

    var pickers = '[data-variant-picker]', hosts = pickers + ', [data-add-to-cart][data-site-cart]';
    function all(root: Element, selector: string): HTMLElement[] { return Array.from(root.querySelectorAll<HTMLElement>(selector)); }
    function rows(root: Element): HTMLElement[] { return all(root, '[data-variant-row]'); }
    function groups(root: Element): HTMLElement[] { return all(root, '[data-variant-group]'); }
    function key(node: Element, name: string): string | null { return node.getAttribute('data-variant-' + name); }
    function kind(host: Element): string { return key(host, 'picker') || 'buy'; }
    function field(host: Element): HTMLSelectElement | HTMLInputElement | null {
        return host.querySelector<HTMLSelectElement | HTMLInputElement>('[name="variantId"]');
    }
    function boundary(host: Element): Element | null {
        return host.closest('.sky-marquee-track, .sky-cardstack-card, body');
    }

    /** 读取 variantId 控件里当前的可选值。 */
    function fieldValues(node: HTMLSelectElement | HTMLInputElement): string[] {
        if (node instanceof HTMLSelectElement) {
            return Array.from(node.options, function (opt) { return opt.value; }).filter(Boolean);
        }
        return [node.value];
    }

    function ids(host: Element): string {
        var input = kind(host) === 'buy' ? field(host) : null;
        var values = input ? fieldValues(input) : rows(host).map(function (row) { return key(row, 'row') || ''; });
        return JSON.stringify(values.sort());
    }

    // 同布局片区、同工程且 SKU 集相同才联动。相同类型出现两次时不能猜买家指的是哪一套。
    function peers(source: Element): HTMLElement[] {
        var box = boundary(source), variants = ids(source), project = source.getAttribute('data-project-id');
        if (!box) { return [source as HTMLElement]; }
        var matches = all(box, hosts).filter(function (host) {
            return boundary(host) === box && host.getAttribute('data-project-id') === project && ids(host) === variants;
        });
        // 最近共同布局可以跨两列；内层已自成一组的选择器和表单不借给外层，也不越过重复卡片。
        function region(host: Element): Element {
            var targets = matches.filter(function (el) { return (kind(el) === 'buy') !== (kind(host) === 'buy'); });
            if (!targets.length) { targets = matches.filter(function (el) { return kind(el) !== kind(host); }); }
            for (var parent = host.parentElement; parent; parent = parent.parentElement) {
                var scope: Element = parent;
                if (targets.some(function (el) { return scope.contains(el); })) { return scope; }
                if (scope === box) { break; }
            }
            return host;
        }
        var area = region(source);
        matches = matches.filter(function (host) { return region(host) === area; });
        var kinds = matches.map(kind);
        return new Set(kinds).size === kinds.length ? matches : [source as HTMLElement];
    }

    function choices(row: Element): Map<string, string | null> {
        return new Map(Array.from(row.querySelectorAll('[data-variant-dimension]')).map(function (el): [string, string | null] {
            return [key(el, 'dimension') || '', key(el, 'value')];
        }));
    }

    function selected(root: Element): Map<string, string> {
        var result = new Map<string, string>();
        groups(root).forEach(function (group) {
            var radio = group.querySelector<HTMLInputElement>('input:checked');
            if (radio) { result.set(key(group, 'group') || '', radio.value); }
        });
        return result;
    }

    function show(root: Element, selection: Map<string, string>): string {
        groups(root).forEach(function (group) {
            all(group, 'input').forEach(function (node) {
                var input = node as HTMLInputElement;
                input.checked = input.value === selection.get(key(group, 'group') || '');
            });
        });
        var matched = rows(root).filter(function (row) {
            var mapping = choices(row);
            row.hidden = !Array.from(selection).every(function (pair) { return mapping.get(pair[0]) === pair[1]; });
            return !row.hidden;
        });
        var complete = selection.size === groups(root).length;
        var blocked = matched.length === 1 && matched[0].hasAttribute('data-variant-blocked');
        var usable = complete && matched.length === 1 && !blocked;
        var notice = root.querySelector<HTMLElement>('[data-variant-unavailable]');
        if (notice) {
            notice.hidden = !selection.size || (matched.length !== 0 && (!complete || usable));
            notice.textContent = notice.hidden ? '' : (notice.getAttribute(blocked ? 'data-no-stock' : 'data-no-match') || '');
        }
        return usable ? (key(matched[0], 'row') || '') : '';
    }

    function sync(source: Element, selection: Map<string, string>) {
        var group = peers(source), sku: string | null = null;
        group.filter(function (host) { return kind(host) !== 'buy'; }).forEach(function (host) {
            var candidate = show(host, selection);
            sku = sku === null || sku === candidate ? candidate : '';
        });
        if (sku !== null) {
            var value = sku;
            group.filter(function (host) { return kind(host) === 'buy'; }).forEach(function (host) {
                var input = field(host);
                if (input) { input.value = value; }
            });
            // 通知同页画廊与摘要组件同步切换当前规格主图、SKU 与价格展示
            var detail: Record<string, string> = { variantId: value, productId: source.getAttribute('data-product-id') || '', image: '', imageAlt: '', sku: '', price: '', priceRaw: '', comparePrice: '', comparePriceRaw: '' };
            if (value !== '') {
                for (var i = 0; i < group.length; i++) {
                    if (kind(group[i]) === 'buy') { continue; }
                    var matched = rows(group[i]).filter(function (r) { return r.getAttribute('data-variant-row') === value; })[0];
                    if (matched) {
                        detail.image = matched.getAttribute('data-variant-image') || '';
                        detail.imageAlt = matched.getAttribute('data-variant-image-alt') || (matched.querySelector('.sky-selector-variant-labels')?.textContent || '').trim();
                        detail.sku = matched.getAttribute('data-variant-sku') || '';
                        detail.price = matched.getAttribute('data-variant-price') || '';
                        detail.priceRaw = matched.getAttribute('data-variant-price-raw') || '';
                        detail.comparePrice = matched.getAttribute('data-variant-compare') || '';
                        detail.comparePriceRaw = matched.getAttribute('data-variant-compare-raw') || '';
                        break;
                    }
                }
            }
            source.dispatchEvent(new CustomEvent('sky:variant-change', { bubbles: true, detail: detail }));
        }
    }

    global.document.addEventListener('change', function (event) {
        var control = event.target instanceof HTMLElement ? event.target : null;
        if (!control) { return; }
        var host = control.closest<HTMLElement>(hosts);
        if (!host) { return; }
        if (control.matches('input[type=radio]') && control.closest('[data-variant-group]')) {
            sync(host, selected(host));
        } else if (kind(host) === 'buy' && control === field(host)) {
            var picker = peers(host).find(function (el) { return kind(el) !== 'buy'; });
            if (!picker) { return; }
            var value = fieldValues(control as HTMLSelectElement | HTMLInputElement)[0] || '';
            var row = rows(picker).find(function (el) { return key(el, 'row') === value; });
            sync(host, row ? choices(row) : new Map());
        }
    });

    function availability(el: Element, item: VariantFact | null | undefined) {
        var row = el.closest<HTMLElement>('[data-variant-row]');
        if (!row || !item) { return; }
        var available = item.available;
        var blocked = !!item.known && (!item.enabled || (typeof available === 'number' && Number.isSafeInteger(available) && available <= 0));
        if (row.hasAttribute('data-variant-blocked') === blocked) { return; }
        row.toggleAttribute('data-variant-blocked', blocked);
        var root = row.closest(pickers);
        if (!root) { return; }
        var selection = selected(root);
        if (!row.hidden && selection.size) { sync(root, selection); }
    }

    /** 把外部 JSON 收窄成变体事实列表。 */
    function factsOf(data: unknown): VariantFact[] {
        if (!Array.isArray(data)) { return []; }
        return data.filter(function (item: unknown): item is VariantFact {
            return !!item && typeof item === 'object' && 'id' in item && typeof item.id === 'string';
        });
    }

    function fact(el: Element, data: unknown): VariantFact | null {
        var id = el.getAttribute('data-variant-id');
        return factsOf(data).find(function (item) { return item.id === id; }) || null;
    }
    function label(el: Element, name: string): string { return el.getAttribute('data-label-' + name) || ''; }
    function money(cents: number): string {
        if (!Number.isSafeInteger(cents)) { return ''; }
        var value = String(Math.abs(cents)), whole = value.length > 2 ? value.slice(0, -2) : '0';
        var decimal = value.padStart(3, '0').slice(-2).replace(/0+$/, '');
        return (cents < 0 ? '-' : '') + whole + (decimal ? '.' + decimal : '');
    }
    function price(el: HTMLElement, data: unknown) {
        var item = fact(el, data), message = '';
        if (item && item.known) {
            if (!item.enabled) {
                message = label(el, 'delisted');
            } else if (typeof item.price === 'number' && item.price !== null &&
                Number.isSafeInteger(item.price) && item.price !== Number(el.getAttribute('data-price'))) {
                message = label(el, 'updated').replace('%s', (el.getAttribute('data-currency') || '') + money(item.price));
            }
        }
        el.textContent = message;
        el.classList.toggle('is-changed', !!message);
        availability(el, item);
    }
    function stock(el: HTMLElement, data: unknown) {
        var item = fact(el, data), message = label(el, 'unknown'), out = false;
        if (item && item.known && !item.enabled) {
            message = label(el, 'out');
            out = true;
        } else if (item && item.known && typeof item.available === 'number' && Number.isSafeInteger(item.available)) {
            var available = item.available;
            out = available <= 0;
            if (out) { message = label(el, 'out'); }
            else if (available <= 5) { message = label(el, 'low').replace('%d', String(available)); }
            else { message = label(el, 'in'); }
        }
        el.textContent = message;
        el.classList.toggle('is-out', out);
        availability(el, item);
    }
    // 没有工程的静态选择器可用原生控件，不凭空开启访客读取。
    var data = global.WPSiteData;
    if (!data) { return; }
    // 注册回调的 root 类型是 Element，展示函数只对 HTMLElement 生效。
    data.register('variantPrice', function (root, value) {
        if (root instanceof HTMLElement) { price(root, value); }
    });
    data.register('variantStock', function (root, value) {
        if (root instanceof HTMLElement) { stock(root, value); }
    });
    function preview(render: (el: HTMLElement, data: unknown) => void, el: Element, state: string) {
        if (!(el instanceof HTMLElement)) { return; }
        if (state === 'loading' || state === 'service-error') {
            el.textContent = state === 'loading' ? (uiWords?.demoOptions || '预览：正在读取规格…') : (uiWords?.demoOptionsFail || '预览：规格信息暂时不可用。');
            return;
        }
        const sample: VariantFact = { id: el.getAttribute('data-variant-id') || '', known: true, enabled: true, price: 12950, available: state === 'out-of-stock' ? 0 : 3 };
        render(el, [sample]);
    }
    var states = ['default', 'loading', 'service-error', 'out-of-stock'];
    data.registerPreview('variantPrice', function (el, state) { preview(price, el, state); }, states);
    data.registerPreview('variantStock', function (el, state) { preview(stock, el, state); }, states);
})(window as WBUIGlobalHost);
