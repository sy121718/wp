import { wbText, wbFormat } from '../../../editor/i18n.js';
// 独立规格展示器的选品入口；加购按钮不使用作者选品。
import { hasPaletteEntity } from '../../../editor/catalog.js';
import type { CatalogContracts } from '../../../editor/catalog.ts';
import { meta } from '../../../editor/core.js';
import { set, commit } from '../../../editor/methods/controls/base.js';
import type { InspectorContext } from '../../../editor/actions.ts';

const catalogPath = '/api/site/product/catalog';
type CatalogEndpoint = WPBrowserEndpoints[`GET ${typeof catalogPath}`];
const optionsPath = '/api/site/product/options';
type OptionsEndpoint = WPBrowserEndpoints[`GET ${typeof optionsPath}`];
type CatalogItem = NonNullable<NonNullable<NonNullable<CatalogEndpoint['data']>['items']>[number]>;
type CatalogProduct = Pick<CatalogItem, 'id' | 'name'>;
type ProductOptions = NonNullable<OptionsEndpoint['data']>;

function record(value: unknown): value is Record<string, unknown> {
    return typeof value === 'object' && value !== null && !Array.isArray(value);
}

function validProduct(value: unknown): value is CatalogProduct {
    return record(value) && typeof value.id === 'string' && !!value.id.trim() &&
        typeof value.name === 'string' && !!value.name.trim();
}

function catalogOf(value: unknown): CatalogProduct[] {
    if (value === null) return [];
    if (!Array.isArray(value) || !value.every(validProduct)) throw new Error(wbText('wbBadProducts', '商品列表格式错误'));
    return value;
}

/** 读节点 props 上的字符串值；非字符串按空串（props 是 RawMessage 收窄后的记录）。 */
function propString(ctx: InspectorContext, key: string): string {
    const value = ctx.node.props?.[key];
    return typeof value === 'string' ? value : '';
}

/** meta 数据岛未声明 lang 键；按运行时属性读取，缺失或非字符串保持空串。 */
function metaLang(): string {
    const value: unknown = Reflect.get(meta, 'lang');
    return typeof value === 'string' ? value : '';
}

// 普通页面插入时直接进入选品。只改新建节点的默认值，不回写已有文档。
export function productPalette(items: CatalogContracts['items']): CatalogContracts['items'] {
    const type = 'core.productSelector';
    const item = items[type];
    if (!item || hasPaletteEntity(meta, 'product')) return items;
    return { ...items, [type]: { ...item, defaultProps: { ...item.defaultProps, productSource: 'specific' } } };
}

// 商品选品属于应用业务扩展面板，由宿主注入检查器 extras 调用。
export function productBindingPanel(ctx: InspectorContext) {
    var root = document.createElement('div');
    root.className = 'wb-product-binding';
    ctx.panel.appendChild(root);
    const canUseCurrent = hasPaletteEntity(meta, 'product');
    var mode = propString(ctx, 'productSource') || 'current';
    var title = document.createElement('label'); title.textContent = wbText('wbProductFrom', '商品来源');
    var segment = document.createElement('div'); segment.className = 'wb-seg';
    var choices: Array<[string, string]> = [['current', wbText('wbCurrentItem', '当前商品')], ['specific', wbText('wbWid033', '指定商品')]];
    choices.forEach(function (choice) {
        var button = document.createElement('button'); button.type = 'button';
        button.disabled = choice[0] === 'current' && !canUseCurrent;
        button.className = 'wb-seg-btn'; button.textContent = choice[1];
        button.classList.toggle('is-active', mode === choice[0]);
        button.setAttribute('aria-pressed', String(mode === choice[0]));
        button.addEventListener('click', function () {
            if (button.disabled || choice[0] === mode) return;
            commit(ctx, 'props.productSource', choice[0], function () {
                set(ctx, 'props.productId', '');
            });
            ctx.self.syncInspector();
        });
        segment.appendChild(button);
    });
    var modeField = document.createElement('div'); modeField.className = 'wb-field';
    modeField.append(title, segment); root.appendChild(modeField);
    var hint = document.createElement('p'); hint.className = 'wb-hint';
    hint.textContent = mode === 'current' ? wbText('wbCurrentHint', '跟随商品详情页展示。普通页面请切换到“指定商品”。') : wbText('wbFixedHint', '请选择已发布的商品，访客可在页面上切换规格。');
    root.appendChild(hint);
    if (mode !== 'specific') return;

    var searchRow = document.createElement('div'); searchRow.className = 'wb-inline-btns';
    var search = document.createElement('input');
    search.className = 'form-input form-input--sm'; search.type = 'search'; search.placeholder = wbText('wbNameSearch', '搜索商品名称');
    search.setAttribute('aria-label', wbText('wbProductQuery', '搜索商品'));
    var searchButton = document.createElement('button'); searchButton.type = 'button';
    searchButton.className = 'wb-btn wb-btn-secondary wb-btn-sm'; searchButton.textContent = wbText('wbSearch', '搜索');
    searchRow.append(search, searchButton); root.appendChild(searchRow);
    var product = selectField(wbText('wbPublishedSet', '已发布商品'));
    var status = document.createElement('p'); status.className = 'wb-hint'; status.setAttribute('role', 'status');
    root.appendChild(status);
    var searchSeq = 0, optionSeq = 0, timer: number | undefined;
    var configured = propString(ctx, 'productId');
    var selectedName = configured ? wbText('wbItemLoading', '已选商品（正在读取）') : '';
    replaceProducts([]);

    function active() {
        return root.isConnected && ctx.self.findNode(ctx.node.id) === ctx.node;
    }
    function selectField(label: string) {
        var wrap = document.createElement('div'); wrap.className = 'wb-field';
        var caption = document.createElement('label'); caption.textContent = label;
        var control = document.createElement('select');
        control.className = 'form-select form-select--compact'; control.setAttribute('aria-label', label);
        wrap.append(caption, control); root.appendChild(wrap); return control;
    }
    function option(control: HTMLSelectElement, value: string, name: string) {
        var row = document.createElement('option'); row.value = value; row.textContent = name; control.appendChild(row);
    }
    function replaceProducts(items: CatalogProduct[]) {
        product.replaceChildren(); option(product, '', wbText('wbPickProduct', '请选择商品'));
        if (configured && !items.some(function (item) { return item.id === configured; })) option(product, configured, selectedName || wbText('wbSelectedItem', '已选商品'));
        items.forEach(function (item) { option(product, item.id, item.name); });
        product.value = configured;
    }
    // 选品读取只取协议里的 data 对象；非 200 用 message（缺省给固定句）。
    async function read(path: string, params: Record<string, string>): Promise<Record<string, unknown>> {
        const query = new URLSearchParams(params);
        var response = await fetch(path + '?' + query.toString(), { credentials: 'same-origin', redirect: 'error', headers: { Accept: 'application/json' } });
        const reader = window.WBUI.writeBase;
        if (!reader) throw new Error(wbText('wbLoadRetry', '读取失败，请重试'));
        const body = await reader.readJSON(response).catch(() => { throw new Error(wbText('wbLoadRetry', '读取失败，请重试')); });
        if (!response.ok || body.code !== 200 || !record(body.data)) throw new Error(response.ok ? wbText('wbBadProduct', '商品数据格式错误') : body.message || wbText('wbLoadRetry', '读取失败，请重试'));
        return body.data;
    }
    async function searchProducts() {
        var seq = ++searchSeq; status.textContent = wbText('wbSearching', '正在搜索商品…');
        try {
            var input = { q: search.value.trim(), lang: metaLang(), page: `${BigInt(1)}`, pageSize: `${BigInt(20)}` } satisfies CatalogEndpoint['input'];
            var data = await read(catalogPath, input);
            if (!active() || seq !== searchSeq) return;
            var items = catalogOf(data['items']); replaceProducts(items);
            status.textContent = !items.length ? wbText('wbNoProducts', '没有找到已发布商品，请换个关键词。')
                : configured ? '' : wbText('wbChooseNext', '选好商品后即可预览规格。');
        } catch (err) {
            if (active() && seq === searchSeq) status.textContent = (err as Error).message;
        }
    }
    async function loadOptions(id: string) {
        var seq = ++optionSeq;
        if (!id) { status.textContent = wbText('wbPickProduct', '请选择商品'); return; }
        status.textContent = wbText('wbVariantLoad', '正在读取商品规格…');
        try {
            var input = { productId: id, lang: metaLang() } satisfies OptionsEndpoint['input'];
            var data = await read(optionsPath, input);
            if (!active() || seq !== optionSeq || configured !== id) return;
            const variants: unknown = data.variants;
            if (!validProduct(data) || data.id !== id || (variants !== null && !Array.isArray(variants))) {
                throw new Error(wbText('wbBadVariants', '商品规格格式错误'));
            }
            const name: ProductOptions['name'] = data.name;
            selectedName = name;
            Array.from(product.options).forEach(function (item) { if (item.value === id) item.textContent = name; });
            status.textContent = variants?.length ? '' : wbText('wbNoVariants', '此商品没有可用规格，请选择其他商品。');
        } catch (err) {
            if (active() && seq === optionSeq && configured === id) status.textContent = wbFormat(wbText('wbPickKept', '{reason}，原选择已保留。'), { reason: (err as Error).message });
        }
    }
    product.addEventListener('change', function () {
        configured = product.value;
        selectedName = product.options[product.selectedIndex]?.textContent || '';
        commit(ctx, 'props.productId', configured);
        loadOptions(configured);
    });
    searchButton.addEventListener('click', searchProducts);
    search.addEventListener('keydown', function (event: KeyboardEvent) {
        if (event.key === 'Enter') { event.preventDefault(); if (timer !== undefined) clearTimeout(timer); searchProducts(); }
    });
    search.addEventListener('input', function () { if (timer !== undefined) clearTimeout(timer); timer = setTimeout(function () { if (active()) searchProducts(); }, 300); });
    searchProducts();
    if (configured) loadOptions(configured);
}
