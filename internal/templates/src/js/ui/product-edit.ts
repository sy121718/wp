/* 商品主体编辑只收集复杂业务对象；请求和 HTML 交换由 HTMX 执行。 */

/** 表单字段值：本文件的控件都是文本控件，保留 FormData 原始形状交给服务端。 */
type FormFact = FormDataEntryValue | null;

/** 商品主体编辑的请求对象（服务端按商品写 DTO 绑定）。 */
interface ProductEditPayload {
    id: FormFact;
    projectId: FormFact;
    name: FormFact;
    subtitle: FormFact;
    status: FormFact;
    unit: FormFact;
    defaultImage: FormFact;
    brandId: FormFact;
    primaryCategoryId: FormFact;
    description: { html: FormFact };
    attributeIds: FormDataEntryValue[];
    categoryIds: FormDataEntryValue[];
    tagIds: FormDataEntryValue[];
    images: FormFact[];
    imageAlts: FormFact[];
    sku?: FormFact;
    slug?: FormFact;
    clearDefaultPrice?: boolean;
    defaultPrice?: number;
    clearWeight?: boolean;
    weight?: number;
}

/** 标签规则的请求对象。 */
interface ProductTagPayload {
    projectId: FormFact;
    name: FormFact;
    slug: FormFact;
    kind: FormFact;
    ruleType: FormFact;
    sort: number;
    id?: FormFact;
    ruleParams?: Record<string, string>;
}

/** 分类的请求对象（父级可为空，故显式提交）。 */
interface ProductCategoryPayload {
    projectId: FormFact;
    name: FormFact;
    slug: FormFact;
    parentId: FormFact;
    sort: number;
    image: FormFact;
    description: FormFact;
    id?: FormFact;
}

(function (global: WBUITemplatesHost) {
    'use strict';
    var ui = global.WBUI as WBUIRuntime | undefined;
    if (!ui || !ui.writeBase) return;

    ui.writeBase.registerPayloadBuilder('product-edit', function (form: HTMLFormElement) {
        var fields = new FormData(form);
        var payload: ProductEditPayload = {
            id: fields.get('id'),
            projectId: fields.get('projectId'),
            name: fields.get('name'),
            subtitle: fields.get('subtitle'),
            status: fields.get('status'),
            unit: fields.get('unit'),
            defaultImage: fields.get('defaultImage'),
            brandId: fields.get('brandId'),
            primaryCategoryId: fields.get('primaryCategoryId'),
            description: { html: fields.get('descriptionHtml') || '' },
            attributeIds: fields.getAll('attributeIds'),
            categoryIds: fields.getAll('categoryIds'),
            tagIds: fields.getAll('tagIds'),
            images: [],
            imageAlts: []
        };
        // 空 SKU 与路径沿用“不修改”；其余空文本和空集合明确提交清空。
        var sku = fields.get('sku');
        if (typeof sku === 'string' && sku.trim()) payload.sku = sku;
        var slug = fields.get('slug');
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
            payload.images.push(cell.getAttribute('data-gallery-url'));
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
        var payload: ProductTagPayload = {
            projectId: fields.get('projectId') || '',
            name: fields.get('name') || '',
            slug: fields.get('slug') || '',
            kind: fields.get('kind') || 'manual',
            ruleType: fields.get('ruleType') || '',
            sort: Number(fields.get('sort') || 0)
        };
        if (fields.get('id')) payload.id = fields.get('id');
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
            projectId: fields.get('projectId') || '',
            ids: ids,
            note: fields.get('note') || '',
            ruleType: fields.get('ruleType') || '',
            multiplier: fields.get('multiplier') || '',
            amount: fields.get('amount') || '',
            margin: fields.get('margin') || '',
            rounding: fields.get('rounding') || ''
        };
    });
})(window as WBUITemplatesHost);

/* 分类父级可为空：标准表单无法区分「留空」与「未提交」，用显式对象提交。 */
(function (global: WBUITemplatesHost) {
    'use strict';
    var ui = global.WBUI as WBUIRuntime | undefined;
    if (!ui || !ui.writeBase) return;
    ui.writeBase.registerPayloadBuilder('product-category', function (form: HTMLFormElement) {
        var fields = new FormData(form);
        var payload: ProductCategoryPayload = {
            projectId: fields.get('projectId') || '',
            name: fields.get('name') || '',
            slug: fields.get('slug') || '',
            parentId: fields.get('parentId') || '',
            sort: Number(fields.get('sort') || 0),
            image: fields.get('image') || '',
            description: fields.get('description') || ''
        };
        // 新建抽屉没有 id；空 id 不属于 create DTO 的字段表。
        if (fields.get('id')) payload.id = fields.get('id');
        return payload;
    });
})(window as WBUITemplatesHost);
