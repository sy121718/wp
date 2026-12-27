import type { ComponentNode } from '../../contracts.ts';
import type { PropBinding } from '../../contracts.generated.d.ts';
import { wbFormat, wbText } from '../../i18n.js';
import { defaultPropsOf } from '../../catalog.js';

// 字段路径只用于读写。这里描述展示名称，不增加接口未提供的候选字段。
const names: Record<string, string> = {
    name: wbText('wbSys043', '名称'),
    id: wbText('wbWid260', '编号'),
    title: wbText('wbSys013', '标题'),
    subtitle: wbText('wbWid247', '副标题'),
    author: wbText('wbSys080', '作者'),
    body: wbText('wbWid272', '正文'),
    image: wbText('wbSys015', '图片'),
    images: wbText('wbSys016', '图集'),
    options: wbText('wbSys089', '选项'),
    unit: wbText('wbCtl025', '单位'),
    description: wbText('wbFldDesc', '描述'),
    seoTitle: wbText('wbFldSeoTitle', '搜索标题'),
    seoDescription: wbText('wbFldSeoDesc', '搜索摘要'),
    imageAlt: wbText('wbFldImgAlt', '图片说明'),
    imageAlts: wbText('wbFldImgAlts', '图集说明'),
    slug: wbText('wbFldSlug', '网址别名'),
    sku: wbText('wbFldSKU', '商品编码'),
    url: wbText('wbCtl083', '链接'),
    defaultImage: wbText('wbFldCover', '默认主图'),
    price: wbText('wbFldPrice', '售价'),
    comparePrice: wbText('wbFldCompare', '划线价'),
    priceRange: wbText('wbFldRange', '售价区间'),
    minPrice: wbText('wbFldLow', '最低价'),
    maxPrice: wbText('wbFldHigh', '最高价'),
    rating: wbText('wbFldRating', '评分'),
    ratingCount: wbText('wbFldReviews', '评价数'),
    variants: wbText('wbFldVariants', '款式'),
    specs: wbText('wbFldSpecs', '规格'),
    attributes: wbText('wbFldAttrs', '参数'),
    related: wbText('wbFldRelated', '关联商品'),
    brandName: wbText('wbFldBrandName', '品牌名称'),
    brandLogo: wbText('wbFldBrandLogo', '品牌标志'),
    categoryName: wbText('wbFldCatName', '分类名称'),
    tags: wbText('wbFldTags', '标签'),
    extraBlockId: wbText('wbFldExtra', '附加区块编号'),
    categoryIds: wbText('wbFldCatIds', '分类编号列表'),
    brandId: wbText('wbFldBrandID', '品牌编号'),
    tagIds: wbText('wbFldTagIDs', '标签编号'),
    createdAt: wbText('wbFldCreated', '创建时间'),
    logo: wbText('wbFldLogo', '标志'),
    key: wbText('wbFldKey', '属性名'),
    values: wbText('wbFldValues', '属性值'),
    bodyMode: wbText('wbFldBodyMode', '正文类型'),
    bodyBlockId: wbText('wbFldBodyBlock', '正文区块编号'),
    excerpt: wbText('wbFldExcerpt', '摘要'),
    featuredImage: wbText('wbFldFeatImage', '封面图'),
    featuredImageAlt: wbText('wbFldFeatAlt', '封面说明'),
    focusKeyword: wbText('wbFldKeyword', '关键词'),
    category: wbText('wbFldCategory', '分类'),
    categoryId: wbText('wbFldCatID', '分类编号'),
    categorySlug: wbText('wbFldCatSlug', '分类别名'),
    categories: wbText('wbFldCats', '分类列表'),
    categorySlugs: wbText('wbFldCatSlugs', '分类别名列表'),
    authorAvatar: wbText('wbFldAvatar', '作者头像'),
    authorBio: wbText('wbFldBio', '作者简介'),
    publishedAt: wbText('wbFldPublished', '发布时间'),
    updatedAt: wbText('wbFldUpdated', '更新时间'),
    readingMinutes: wbText('wbFldRead', '阅读分钟数'),
    wordCount: wbText('wbFldWords', '字数'),
    toc: wbText('wbFldToc', '文章目录'),
    prevPost: wbText('wbFldPrev', '上一篇'),
    nextPost: wbText('wbFldNext', '下一篇'),
    sortOrder: wbText('wbFldOrder', '排序号'),
    parentId: wbText('wbFldParent', '上级编号'),
};

const sources: Record<string, string> = {
    item: wbText('wbWid051', '列表项'),
    article: wbText('wbEntArticle', '文章'),
    product: wbText('wbEntProduct', '商品'),
    article_category: wbText('wbFldPostCat', '文章分类'),
    category: wbText('wbFldProdCat', '商品分类'),
    brand: wbText('wbFldBrand', '品牌'),
    tag: wbText('wbFldTag', '标签'),
    attribute: wbText('wbFldAttr', '属性'),
};

export interface CollectionSchema {
    Source: string;
    Label?: string;
    Fields?: string[] | null;
}

// 与 MergePropsDefaults 一致：缺键才显示商品卡默认映射，显式清空仍然有效。
export function productFieldValue(path: string, raw: unknown): string {
    const value = raw === undefined ? defaultPropsOf('core.productList')[path.replace(/^props\./, '')] : raw;
    return String(value ?? '').trim();
}

export function productFieldName(value: string): string {
    const field = value.replace(/^(?:item|product)\./, '');
    if (field === 'name') return wbText('wbFldProdName', '商品名称');
    if (field === 'images') return wbText('wbFldProdImage', '商品主图');
    if (field === 'url') return wbText('wbFldProdLink', '商品链接');
    if (field === 'tags') return wbText('wbFldProdTags', '商品标签');
    return Object.hasOwn(names, field) ? names[field] : value;
}

function display(value: string, label?: string): string {
    const [type, field] = value.includes('.') ? value.split('.', 2) : ['', value];
    const name = Object.hasOwn(names, field) ? names[field] : field;
    if (!type) return name;
    const source = Object.hasOwn(sources, type) ? sources[type] : label || type;
    return wbFormat(wbText('wbFldSource', '{source} · {field}'), {source, field: name});
}

export function sourceChoices(list: CollectionSchema[], current: string, product: boolean, collection?: string): [string, string][] {
    const choices = new Map<string, string>();
    choices.set('', collection ? wbText('wbIns003', '（不显示）') : wbText('wbIns005', '（不使用）'));
    // 商品列表的两个前缀都指向本行商品。保留文档里的写法，其它组件仍区分当前列表项和页面实体。
    const prefix = current.startsWith('product.') ? 'product.' : 'item.';
    for (const c of list) {
        if (collection && c.Source !== collection) continue;
        const type = c.Source.replace(/^content:/, '');
        if (product && type !== 'product') continue;
        const fields = new Set(c.Fields || []);
        if (collection) fields.add('slug');
        for (const field of fields) {
            const key = field.replace(/^item\./, '');
            if (collection || product) {
                const path = collection ? key : prefix + key;
                choices.set(path, product ? productFieldName(path) : display(path));
            } else {
                choices.set('item.' + key, display('item.' + key));
                choices.set(type + '.' + key, display(type + '.' + key, c.Label));
            }
        }
    }
    if (current && !choices.has(current)) {
        // 目录暂不可用时保留实际选中项。自定义路径原样回显，不能冒充另一个已知字段。
        const [type, key] = current.split('.');
        const known = collection ? Object.hasOwn(names, current)
            : /^\w+\.\w+$/.test(current) && Object.hasOwn(names, key) && Object.hasOwn(sources, type);
        choices.set(current, product ? productFieldName(current) : known ? display(current) : current);
    }
    return [...choices];
}

// 只在新目录确有对应字段时迁移。优先保留原值；找不到同义项时不能选目录首项。
const equivalents = [
    ['title', 'name'],
    ['featuredImage', 'defaultImage', 'images', 'image'],
    ['featuredImageAlt', 'imageAlt'],
    ['excerpt', 'subtitle', 'description'],
];

export function collectionFields(schema: CollectionSchema): Set<string> {
    return new Set([...(schema.Fields || []), 'slug', 'id', 'revision']);
}

export function cardCollectionPatch(node: ComponentNode, schema: CollectionSchema) {
    const fields = collectionFields(schema);
    const match = (from: string) => fields.has(from) ? from
        : equivalents.find(group => group.includes(from))?.find(key => fields.has(key)) || '';
    const props: Record<string, string> = {};
    if (node.type === 'core.cardstack') {
        for (const key of ['cardImageField', 'cardTitleField', 'cardTextField', 'cardMetaField', 'cardLinkField']) {
            const value = node.props?.[key];
            if (typeof value === 'string' && value && !fields.has(value)) props[key] = match(value);
        }
        if (node.props?.cardTitleField === undefined && !node.children?.length && match('title')) {
            props.cardTitleField = match('title');
        }
    }
    // 绑定仍属于原组件。保留前后缀、兜底值、固定实体和嵌套集合自己的作用域。
    const edits: Array<{binding: PropBinding; field: string}> = [];
    const from = String(node.props?.source || node.props?.collectionSource || '').replace(/^content:/, '');
    function visit(parent: ComponentNode): boolean {
        for (const child of parent.children || []) {
            for (const binding of Object.values(child.bindings || {})) {
                if (binding.entityId) continue;
                const prefix = binding.field.split('.')[0];
                if (prefix !== 'item' && (node.type !== 'core.collectionLoop' || !from || prefix !== from)) continue;
                const before = binding.field.slice(prefix.length + 1);
                const after = match(before);
                if (!after) return false;
                const field = 'item.' + after;
                if (field !== binding.field) edits.push({binding, field});
            }
            if (['core.productList', 'core.articleList', 'core.collectionLoop'].includes(child.type) ||
                (child.type === 'core.cardstack' && child.props?.collectionSource)) continue;
            if (!visit(child)) return false;
        }
        return true;
    }
    return visit(node) ? {props, edits} : null;
}
