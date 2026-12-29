/* 商品主体编辑只收集复杂业务对象；请求和 HTML 交换由原生表单基座执行。 */

type ProductUpdateReq = import('./application-json.generated.d.ts').ProductUpdateReq;
type CustomSpecItem = { name: string; value: string };
type ProductEditPayload = Pick<ProductUpdateReq, 'id' | 'projectId' | 'name' | 'subtitle' | 'status' | 'unit' | 'defaultImage' | 'brandId' | 'extraBlockId' | 'primaryCategoryId' | 'description' | 'attributeIds' | 'categoryIds' | 'tagIds' | 'seoTitle' | 'seoDescription'>
    & Partial<Pick<ProductUpdateReq, 'sku' | 'slug' | 'clearDefaultPrice' | 'defaultPrice' | 'clearWeight' | 'weight'>>
    & { images: NonNullable<ProductUpdateReq['images']>; imageAlts: NonNullable<ProductUpdateReq['imageAlts']>; customAttributes: CustomSpecItem[]; targetSitesPresent?: string; targetSiteIds?: string[] };
type CreateTagReq = import('./application-json.generated.d.ts').CreateTagReq;
type UpdateTagReq = import('./application-json.generated.d.ts').UpdateTagReq;
type CreateCategoryReq = import('./application-json.generated.d.ts').CreateCategoryReq;
type UpdateCategoryReq = import('./application-json.generated.d.ts').UpdateCategoryReq;
type BulkPricingReq = import('./application-json.generated.d.ts').BulkPricingJSONReq;

// 这些 FormData 键只来自文本控件；空值按各请求原先的清空语义处理。
function productFormText(fields: FormData, key: string): string | null {
    var value = fields.get(key);
    return typeof value === 'string' ? value : null;
}

(function (global: WBUITemplatesHost) {
    'use strict';
    var ui = global.WBUI as WBUIRuntime | undefined;
    if (!ui || !ui.writeBase) return;

    ui.writeBase.registerPayloadBuilder('product-edit', function (form: HTMLFormElement) {
        // 外置提交按钮不会继承主表的 inert，回填失败时必须在写入前再次拦截。
        if (form.inert) throw new Error(document.getElementById('words-form')?.dataset.uiBadForm);
        var fields = new FormData(form);
        const html = productFormText(fields, 'descriptionHtml');
        var payload: ProductEditPayload = {
            id: productFormText(fields, 'id') || '',
            projectId: productFormText(fields, 'projectId') || '',
            name: productFormText(fields, 'name'),
            subtitle: productFormText(fields, 'subtitle'),
            status: productFormText(fields, 'status'),
            unit: productFormText(fields, 'unit'),
            defaultImage: productFormText(fields, 'defaultImage'),
            brandId: productFormText(fields, 'brandId'),
            extraBlockId: productFormText(fields, 'extraBlockId'),
            primaryCategoryId: productFormText(fields, 'primaryCategoryId'),
            // 画布模式没有富文本控件，不能把缺席字段当作主动清空。
            description: html === null ? undefined : { html },
            // SEO Meta 可在编辑页直接改：留空即清空，不是「不修改」。
            seoTitle: productFormText(fields, 'seoTitle') || '',
            seoDescription: productFormText(fields, 'seoDescription') || '',
            attributeIds: fields.getAll('attributeIds').filter(function (v): v is string { return typeof v === 'string'; }),
            categoryIds: fields.getAll('categoryIds').filter(function (v): v is string { return typeof v === 'string'; }),
            tagIds: fields.getAll('tagIds').filter(function (v): v is string { return typeof v === 'string'; }),
            images: [],
            imageAlts: [],
            customAttributes: []
        };
        // 空 SKU 与路径沿用“不修改”；其余空文本和空集合明确提交清空。
        var sku = productFormText(fields, 'sku');
        if (typeof sku === 'string' && sku.trim()) payload.sku = sku;
        var slug = productFormText(fields, 'slug');
        if (typeof slug === 'string' && slug.trim()) payload.slug = slug;

        // 数值字段在表单里就是单个原生 input（同名多控件服务端也只绑首值）。
        var price = form.elements.namedItem('defaultPrice') as HTMLInputElement;
        var weight = form.elements.namedItem('weight') as HTMLInputElement;
        // 只读取原生数值，不做金额计算；留空使用明确清空字段，不编码成零。
        if (price.value === '') payload.clearDefaultPrice = true;
        else payload.defaultPrice = price.valueAsNumber;
        if (weight.value === '') payload.clearWeight = true;
        else payload.weight = weight.valueAsNumber;
        if (price.value !== '' && !Number.isFinite(payload.defaultPrice) || weight.value !== '' && !Number.isFinite(payload.weight)) {
            throw new Error(price.validationMessage || weight.validationMessage);
        }

        form.querySelectorAll<HTMLElement>('[data-media-gallery] [data-gallery-url]').forEach(function (cell) {
            payload.images.push(cell.getAttribute('data-gallery-url') || '');
            payload.imageAlts.push(cell.querySelector<HTMLInputElement>('[data-gallery-alt]')!.value);
        });
        form.querySelectorAll<HTMLElement>('[data-custom-specs-row]').forEach(function (row) {
            var nameEl = row.querySelector<HTMLInputElement>('[data-custom-spec-name]');
            var valEl = row.querySelector<HTMLInputElement>('[data-custom-spec-value]');
            var specName = nameEl ? nameEl.value.trim() : '';
            var specVal = valEl ? valEl.value.trim() : '';
            if (specName || specVal) {
                payload.customAttributes.push({ name: specName, value: specVal });
            }
        });
        // 投放站点：只有表单包含 targetSitesPresent 标记时才提交，避免误把未渲染控件当成“全部取消”。
        var targetSitesPresent = productFormText(fields, 'targetSitesPresent');
        if (targetSitesPresent === '1') {
            payload.targetSitesPresent = '1';
            payload.targetSiteIds = fields.getAll('targetSiteIds').filter(function (v): v is string { return typeof v === 'string'; });
        }
        return payload;
    });

    ui.registerControl('[data-custom-specs]', 'CustomSpecs', (box, signal) => {
        const list = box.querySelector<HTMLElement>('[data-custom-specs-list]');
        var addBtn = box.querySelector<HTMLButtonElement>('[data-custom-spec-add]');
        const tpl = box.querySelector<HTMLTemplateElement>('[data-custom-spec-tpl]');
        const state = box.querySelector<HTMLInputElement>('[data-custom-spec-state]');
        if (!list || !addBtn || !tpl || !state) return;

        const appendRow = (name: string, value: string): void => {
            var frag = tpl.content.cloneNode(true) as DocumentFragment;
            var row = frag.querySelector<HTMLElement>('[data-custom-specs-row]');
            if (!row) return;
            var nameEl = row.querySelector<HTMLInputElement>('[data-custom-spec-name]');
            var valEl = row.querySelector<HTMLInputElement>('[data-custom-spec-value]');
            if (nameEl) nameEl.value = name;
            if (valEl) valEl.value = value;
            list.appendChild(frag);
        };

        list.addEventListener('click', event => {
            if (!(event.target instanceof Element)) return;
            const row = event.target.closest('[data-custom-spec-remove]')?.closest('[data-custom-specs-row]');
            if (!row || !list.contains(row)) return;
            row.remove();
            box.dispatchEvent(new Event('input', { bubbles: true }));
        }, { signal });
        // 回显已有自定义规格参数（来自页面 JSON 数据块）
        var initial: CustomSpecItem[] = [];
        try {
            var dataEl = document.getElementById('product-display-data');
            if (dataEl && dataEl.textContent) {
                var parsed = JSON.parse(dataEl.textContent) as { customAttributes?: unknown };
                if (Array.isArray(parsed.customAttributes)) {
                    parsed.customAttributes.forEach(function (it: unknown) {
                        if (it && typeof it === 'object') {
                            var obj = it as Record<string, unknown>;
                            initial.push({
                                name: typeof obj.name === 'string' ? obj.name : '',
                                value: typeof obj.value === 'string' ? obj.value : ''
                            });
                        }
                    });
                }
            }
        } catch (error) {
            // 未能回填时不可把空清单作为用户清空操作提交。
            box.closest('form')?.setAttribute('inert', '');
            throw error;
        }
        if (!list.hasAttribute('data-specs-initialized')) {
            initial.forEach(item => appendRow(item.name, item.value));
            list.setAttribute('data-specs-initialized', '');
        }

        // 记录与初始行的差异，不让首次异步回填把商品标为未保存。
        const original = JSON.stringify(initial);
        box.addEventListener('input', () => {
            const rows = Array.from(list.querySelectorAll<HTMLElement>('[data-custom-specs-row]'), row => ({
                name: row.querySelector<HTMLInputElement>('[data-custom-spec-name]')!.value,
                value: row.querySelector<HTMLInputElement>('[data-custom-spec-value]')!.value
            }));
            const snapshot = JSON.stringify(rows);
            state.value = original === snapshot ? '' : snapshot;
        }, { signal });
        addBtn.addEventListener('click', function () {
            appendRow('', '');
            box.dispatchEvent(new Event('input', { bubbles: true }));
            var last = list.querySelector<HTMLInputElement>('[data-custom-specs-row]:last-child [data-custom-spec-name]');
            if (last) last.focus();
        }, { signal });
    });

    // 由原生单选框处理禁用状态以及 input/change 事件。
    ui.registerControl('[data-sku-picker]', 'SkuPicker', (picker, signal) => {
        picker.addEventListener('click', event => {
            if (!(event.target instanceof Element) || event.target.closest('input,button,label,a')) return;
            const row = event.target.closest('[data-sku-picker-row]');
            row?.querySelector<HTMLInputElement>('input[type="radio"]')?.click();
        }, { signal });
    });
})(window as WBUITemplatesHost);

/* 标签规则参数是结构化对象：只提供请求对象，响应仍由 Jet 输出。 */
(function (global: WBUITemplatesHost) {
    'use strict';
    var ui = global.WBUI as WBUIRuntime | undefined;
    if (!ui || !ui.writeBase) return;
    ui.writeBase.registerPayloadBuilder('product-tag', function (form: HTMLFormElement) {
        var fields = new FormData(form);
        var payload: CreateTagReq & Partial<Pick<UpdateTagReq, 'id'>> = {
            projectId: productFormText(fields, 'projectId') || '',
            name: productFormText(fields, 'name') || '',
            slug: productFormText(fields, 'slug') || '',
            kind: productFormText(fields, 'kind') || 'manual',
            ruleType: productFormText(fields, 'ruleType') || '',
            sort: Number(productFormText(fields, 'sort') || 0),
            ruleParams: {}
        };
        var id = productFormText(fields, 'id');
        if (id) payload.id = id;
        var params: Record<string, number> = {};
        ['days', 'minPrice', 'maxPrice'].forEach(function (name) {
            var value = fields.get(name);
            if (value !== null && String(value).trim() !== '') {
                var num = Number(String(value).trim());
                if (Number.isFinite(num)) params[name] = num;
            }
        });
        payload.ruleParams = payload.kind === 'rule' ? params : {};
        return payload;
    });
    ui.writeBase.registerPayloadBuilder('product-bulk-pricing', function (form: HTMLFormElement) {
        var fields = new FormData(form);
        // 作用范围是列表里勾选的商品；抽屉在列表表单之外，ids 从列表范围收集。
        var scope = document.querySelector('[data-list-bulk]');
        var ids: string[] = [];
        var checked = scope ? scope.querySelectorAll<HTMLInputElement>('input[name="ids"]:checked') : [];
        checked.forEach(function (node) { ids.push(node.value); });
        return {
            projectId: productFormText(fields, 'projectId') || '',
            ids: ids,
            note: productFormText(fields, 'note') || '',
            ruleType: productFormText(fields, 'ruleType') || '',
            multiplier: productFormText(fields, 'multiplier') || '',
            amount: productFormText(fields, 'amount') || '',
            margin: productFormText(fields, 'margin') || '',
            rounding: productFormText(fields, 'rounding') || ''
        } satisfies BulkPricingReq;
    });
})(window as WBUITemplatesHost);

/* 分类父级可为空：标准表单无法区分「留空」与「未提交」，用显式对象提交。 */
(function (global: WBUITemplatesHost) {
    'use strict';
    var ui = global.WBUI as WBUIRuntime | undefined;
    if (!ui || !ui.writeBase) return;
    ui.writeBase.registerPayloadBuilder('product-category', function (form: HTMLFormElement) {
        var fields = new FormData(form);
        var payload: Omit<CreateCategoryReq, 'seoTitle' | 'seoDescription'> & Partial<Pick<UpdateCategoryReq, 'id'>> = {
            siteId: productFormText(fields, 'siteId') || '',
            projectId: productFormText(fields, 'projectId') || '',
            name: productFormText(fields, 'name') || '',
            slug: productFormText(fields, 'slug') || '',
            parentId: productFormText(fields, 'parentId') || '',
            sort: Number(productFormText(fields, 'sort') || 0),
            image: productFormText(fields, 'image') || '',
            description: productFormText(fields, 'description') || ''
        };
        // 新建抽屉没有 id；空 id 不属于 create DTO 的字段表。
        var id = productFormText(fields, 'id');
        if (id) payload.id = id;
        return payload;
    });
})(window as WBUITemplatesHost);

// 档位增行仅复制原生表单控件，不计算业务价格。
document.addEventListener('click', function(event) {
    const target = event.target;
    if (!(target instanceof Element)) return;
    const remove = target.closest<HTMLButtonElement>('[data-purchase-tier-remove]');
    if (remove) {
        const row = remove.closest('[data-purchase-tier]');
        const form = remove.form;
        if (row?.parentElement?.querySelectorAll('[data-purchase-tier]').length === 1) row.querySelectorAll<HTMLInputElement>('input').forEach(input => { input.value = ''; });
        else row?.remove();
        form?.dispatchEvent(new Event('input', { bubbles: true }));
        return;
    }
    const button = target.closest<HTMLButtonElement>('[data-purchase-tier-add]');
    const box = button?.form?.querySelector('[data-purchase-tiers]');
    const source = box?.querySelector('[data-purchase-tier]');
    if (!box || !source) return;
    const row = source.cloneNode(true) as HTMLElement;
    const suffix = crypto.randomUUID();
    const ids = new Map<string, string>();
    row.querySelectorAll<HTMLElement>('[id]').forEach(element => {
        const next = element.id + '-' + suffix;
        ids.set(element.id, next);
        element.id = next;
    });
    row.querySelectorAll<HTMLElement>('[for], [aria-describedby], [aria-labelledby]').forEach(element => {
        for (const attr of ['for', 'aria-describedby', 'aria-labelledby']) {
            const value = element.getAttribute(attr);
            if (value) element.setAttribute(attr, value.split(/\s+/).map(id => ids.get(id) || id).join(' '));
        }
    });
    row.querySelectorAll<HTMLInputElement>('input').forEach(field => { field.value = ''; field.removeAttribute('aria-invalid'); });
    row.querySelectorAll<HTMLElement>('.form-error').forEach(error => { error.textContent = ''; error.hidden = true; });
    box.appendChild(row);
    box.dispatchEvent(new Event('input', { bubbles: true }));
});
