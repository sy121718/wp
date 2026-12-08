/* 商品主体编辑只收集复杂业务对象；请求和 HTML 交换由 HTMX 执行。 */

type ProductUpdateReq = import('./application-json.generated.d.ts').ProductUpdateReq;
type ProductEditPayload = Pick<ProductUpdateReq, 'id' | 'projectId' | 'name' | 'subtitle' | 'status' | 'unit' | 'defaultImage' | 'brandId' | 'extraBlockId' | 'primaryCategoryId' | 'description' | 'attributeIds' | 'categoryIds' | 'tagIds' | 'seoTitle' | 'seoDescription'>
    & Partial<Pick<ProductUpdateReq, 'sku' | 'slug' | 'clearDefaultPrice' | 'defaultPrice' | 'clearWeight' | 'weight'>>
    & { images: NonNullable<ProductUpdateReq['images']>; imageAlts: NonNullable<ProductUpdateReq['imageAlts']> };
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
        var fields = new FormData(form);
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
            description: { html: productFormText(fields, 'descriptionHtml') || '' },
            // SEO Meta 可在编辑页直接改：留空即清空，不是「不修改」。
            seoTitle: productFormText(fields, 'seoTitle') || '',
            seoDescription: productFormText(fields, 'seoDescription') || '',
            attributeIds: fields.getAll('attributeIds').filter(function (v): v is string { return typeof v === 'string'; }),
            categoryIds: fields.getAll('categoryIds').filter(function (v): v is string { return typeof v === 'string'; }),
            tagIds: fields.getAll('tagIds').filter(function (v): v is string { return typeof v === 'string'; }),
            images: [],
            imageAlts: []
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
        return payload;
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
        var params: Record<string, string> = {};
        ['days', 'minPrice', 'maxPrice'].forEach(function (name) {
            var value = fields.get(name);
            if (value !== null && String(value).trim() !== '') params[name] = String(value).trim();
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
