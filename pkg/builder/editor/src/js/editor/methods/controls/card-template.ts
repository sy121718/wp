import type { ComponentNode } from '../../contracts.ts';
import type { EditorInstance } from '../../instance.ts';
import { wbText } from '../../i18n.js';
import type { ControlContext } from './base.ts';

function cardList(node: ComponentNode): boolean {
    return node.type === 'core.articleList' || node.type === 'core.productList';
}

function parentList(self: EditorInstance, node: ComponentNode): ComponentNode | null {
    let parent = self.findParent(node.id);
    while (parent) {
        if (cardList(parent)) return parent;
        if (parent.type === 'core.collectionLoop') break;
        parent = self.findParent(parent.id);
    }
    return null;
}

// 动态商品列表换页时使用访客目录的公开投影。普通循环、手工条目和指定实体不受此限制。
function publicCatalog(node: ComponentNode | null): boolean {
    return node?.type === 'core.productList' && listFromCollection(node);
}

export function listFromCollection(node: ComponentNode): boolean {
    if (!cardList(node)) return false;
    const p = node.props || {};
    return p.dataMode === 'collection' || (!p.dataMode && !!p.collectionSource);
}

export function inPublicCatalog(self: EditorInstance, node: ComponentNode): boolean {
    return publicCatalog(parentList(self, node));
}

export function cardLocked(self: EditorInstance, node: ComponentNode): boolean {
    for (let current: ComponentNode | null = node; current; current = self.findParent(current.id)) {
        if (current.locked) return true;
    }
    return false;
}

// 同一棵真实子树供所有条目复用。数据、分页与筛选留在列表，组件只声明当前项绑定。
function createTemplate(self: EditorInstance, list: ComponentNode): ComponentNode {
    const product = list.type === 'core.productList';
    const p = list.props || {};
    const title = product ? 'product.name' : 'article.title';
    const image = product ? 'product.defaultImage' : 'article.featuredImage';
    const children: ComponentNode[] = [];
    if (product || p.showImage !== 'off') {
        children.push({
            type: 'core.image', id: self.newId('cover'),
            props: product ? {
                objectFit: p.objectFit === 'cover' ? 'cover' : 'contain',
                advanced: {aspectRatio: {desktop: p.imageRatio || (p.cardSkin === 'compact' ? '1/1' : '4/3')}}
            } : {},
            bindings: {src: {field: image, hideWhenEmpty: true}, alt: {field: title}}
        });
    }
    const meta = product ? (p.showBrand && !publicCatalog(list) ? ['product.brandName'] : [])
        : (p.showMeta === 'on' ? ['article.category', 'article.author', 'article.publishedAt'] : []);
    for (const field of meta) {
        children.push({
            type: 'core.text', id: self.newId('meta_' + field.split('.')[1]),
            props: {mode: 'plaintext', advanced:{fontSize:{desktop:'0.875rem'}}},
            bindings: {text: {field, hideWhenEmpty: true}}
        });
    }
    children.push({
        type: 'core.heading', id: self.newId('title'), props: {tag: p.titleTag || 'h3', ...(product && p.titleLines ? {lineClamp:p.titleLines} : {})},
        bindings: {text: {field: title, hideWhenEmpty: true}}
    });
    if (product || p.showExcerpt !== 'off') {
        children.push({
            type: 'core.text', id: self.newId('summary'), props: {mode: 'plaintext', ...(!product && p.excerptLines ? {lineClamp:p.excerptLines} : {}),
                ...(product && p.priceColor ? {advanced: {color: {desktop:p.priceColor}}} : {})},
            bindings: {text: {field: product ? 'product.price' : 'article.excerpt', hideWhenEmpty: true}}
        });
    }
    children.push({
        type: 'core.button', id: self.newId('detail'),
        props: {text: product ? wbText('wbCardDetails', '查看详情') : p.label || wbText('wbCardRead', '阅读全文'), action: 'internal', value: '/'},
        bindings: {value: {field: product ? 'product.url' : 'item.url', hideWhenEmpty: true}}
    });
    return {
        type: 'core.container', id: self.newId('card'), name: wbText('wbCardBody', '卡片模板'),
        props: {tag: 'div', layout: {engine: 'flex', flex: {direction: {desktop: 'column'}, gap: {desktop: '10px'}}}},
        children
    };
}

export function editCardTemplate(self: EditorInstance, id: string): void {
    const target = self.findNode(id);
    if (!target) return;
    const list = cardList(target) ? target : parentList(self, target);
    if (!list || cardLocked(self, list)) return;
    if (!list.children?.length) {
        self.snapshot();
        list.children = [createTemplate(self, list)];
        self.saveState = 'dirty';
        self.renderTree();
        self.refreshCanvas();
    }
    self.select(list.children[0].id, {scroll: false});
    self.setNotice(wbText('wbCardShared', '修改此模板会同步到列表中的全部卡片'));
}

// 切到自定义卡片后，列表只保留仍由外层控制的字段。移除整行，避免搜索或条件刷新再次唤出失效选项。
export const productCardFields = new Set(['imageField','imageAltField','titleField','priceField','comparePriceField','tagsField','linkField']);
const presetKeys: Record<string, Set<string>> = {
    'core.articleList': new Set(['titleTag','showImage','imageSize','showExcerpt','excerptLines','showMeta','showReadTime','showDateBadge','label']),
    'core.productList': new Set(['titleTag','titleLines','showDiscountBadge','hoverSecondImage','showBrand','imageRatio','objectFit','priceColor',...productCardFields])
};

export function removePresetControls(ctx: ControlContext): void {
    const keys = presetKeys[ctx.node.type];
    if (!ctx.node.children?.length || !keys) return;
    for (const row of ctx.panel.querySelectorAll<HTMLElement>('[data-wb-section] > :not(summary)')) {
        const key = row.dataset.wbSlot || row.querySelector<HTMLElement>('[data-wb-slot]')?.dataset.wbSlot ||
            row.querySelector<HTMLElement>('[data-wb-path]')?.dataset.wbPath;
        if (key && keys.has(key)) row.remove();
    }
}

export function renderCardTools(ctx: ControlContext): void {
    const {node, self, panel} = ctx;
    const atList = cardList(node);
    const list = atList ? node : parentList(self, node);
    if (!list) return;
    const tools = document.createElement('div');
    tools.className = 'wb-card-tools';
    const add = (label: string, action: () => void, disabled = false) => {
        const btn = document.createElement('button');
        btn.type = 'button';
        btn.className = 'wb-btn wb-btn-sm wb-btn-secondary';
        btn.textContent = label;
        btn.disabled = disabled;
        btn.addEventListener('click', action);
        tools.append(btn);
    };
    if (atList) {
        const source = panel.querySelector('[data-wb-path="dataMode"]')?.closest('.wb-field');
        if (source && self.tab === 'content' && !listFromCollection(node)) {
            const note = document.createElement('small');
            note.className = 'wb-hint';
            note.textContent = wbText('wbFeedKeep', '在下方添加条目。切回后台时，手动内容会保留。');
            source.append(note);
        }
        add(wbText('wbCardEdit', '编辑卡片'), () => editCardTemplate(self, list.id), cardLocked(self, list));
    } else {
        add(wbText('wbCardBack', '返回列表'), () => self.select(list.id, {scroll: false}));
    }
    if (list.children?.length) {
        const note = document.createElement('small');
        note.textContent = wbText('wbCardShared', '修改此模板会同步到列表中的全部卡片');
        tools.append(note);
    }
    panel.prepend(tools);
}
