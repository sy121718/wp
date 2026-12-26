import { mailText } from '../ui/mail-canvas.js';
// template/state.js — 邮件模板编辑器的数据模型与动态字段目录（纯函数，不碰 DOM）。

export interface TemplateNode {
    key: string;
    type: string;
    attrs: Record<string, string>;
    text: string;
    children: TemplateNode[];
}

export interface TemplateTree {
    schema: number;
    root: TemplateNode;
}

export interface BlockSpec {
    label: string;
    desc?: string;
    icon?: string;
    accepts: string[];
    attrs: string[];
    hasText?: boolean;
}

export interface NodeHit {
    node: TemplateNode;
    parent: TemplateNode | null;
    index: number;
}

interface ExportedNode {
    key: string;
    type: string;
    attrs?: Record<string, string>;
    text?: string;
    children?: ExportedNode[];
}

/** 动态字段定义（用于主题/正文/按钮链接的一键绑定，与邮件模板引擎 {{.key}} 对齐）。 */
export interface DynamicFieldDef {
    key: string;
    label: string;
    group: 'customer' | 'site' | 'order';
    isUrl?: boolean;
}

export var DYNAMIC_FIELDS: DynamicFieldDef[] = [
    { key: 'name', label: mailText('mcCustomerName', '客户姓名'), group: 'customer' },
    { key: 'email', label: mailText('mcCustomerEmail', '客户邮箱'), group: 'customer' },
    { key: 'site_name', label: mailText('mcSiteName', '站点名称'), group: 'site' },
    { key: 'site_url', label: mailText('mcHomePage', '站点首页'), group: 'site', isUrl: true },
    { key: 'unsubscribe_url', label: mailText('mcUnsubLink', '退订链接'), group: 'site', isUrl: true },
    { key: 'order_no', label: mailText('mcOrderNumber', '订单号'), group: 'order' },
    { key: 'order_total', label: mailText('mcOrderAmount', '订单金额'), group: 'order' },
    { key: 'item_summary', label: mailText('mcProductList', '商品清单'), group: 'order' },
    { key: 'checkout_url', label: mailText('mcCheckoutURL', '结算链接'), group: 'order', isUrl: true },
    { key: 'tracking_no', label: mailText('mcTrackingNo', '物流单号'), group: 'order' }
];

export var DYNAMIC_GROUP_LABELS: Record<DynamicFieldDef['group'], string> = {
    customer: mailText('mcCustomerInfo', '客户信息'),
    site: mailText('mcCompliance', '站点与合规'),
    order: mailText('mcOrderCart', '订单与购物车')
};

export function dynamicFieldLabel(key: string): string {
    for (var i = 0; i < DYNAMIC_FIELDS.length; i++) {
        if (DYNAMIC_FIELDS[i].key === key) { return DYNAMIC_FIELDS[i].label; }
    }
    return key;
}

/** BLOCK_SPEC 13 种块的界面规格（含后端已支持的 product_card 商品卡片）。 */
export var BLOCK_SPEC: Record<string, BlockSpec> = {
    body: {
        label: mailText('mcMailBody', '邮件正文'),
        accepts: ['wrapper', 'section', 'raw'],
        attrs: []
    },
    wrapper: {
        label: mailText('mcOuterWrapper', '外层容器'),
        accepts: ['section', 'raw'],
        attrs: ['background-color', 'padding']
    },
    section: {
        label: mailText('mcSection', '区块'),
        desc: mailText('mcRowWrapper', '独立一行容器'),
        icon: '▭',
        accepts: ['column', 'group', 'raw'],
        attrs: ['background-color', 'padding']
    },
    column: {
        label: mailText('mcColumn', '列'),
        accepts: ['text', 'button', 'image', 'product_card', 'divider', 'spacer', 'social', 'raw'],
        attrs: ['background-color', 'padding', 'width']
    },
    group: {
        label: mailText('mcColumns', '并排多列'),
        accepts: ['column'],
        attrs: ['background-color', 'padding']
    },
    text: {
        label: mailText('mcText', '文本'),
        desc: mailText('mcHeadingBody', '标题与段落'),
        icon: 'T',
        accepts: [],
        attrs: ['color', 'font-size', 'line-height', 'text-align', 'padding'],
        hasText: true
    },
    button: {
        label: mailText('mcButton', '按钮'),
        desc: mailText('mcActionLink', '行动引导链接'),
        icon: '▣',
        accepts: [],
        attrs: ['href', 'background-color', 'color', 'padding'],
        hasText: true
    },
    image: {
        label: mailText('mcImage', '图片'),
        desc: mailText('mcBanner', 'Banner 或配图'),
        icon: '◫',
        accepts: [],
        attrs: ['src', 'alt', 'width', 'padding']
    },
    product_card: {
        label: mailText('mcProductCard', '商品卡片'),
        desc: mailText('mcLiveProduct', '动态渲染商品'),
        icon: '◈',
        accepts: [],
        attrs: ['product_id', 'padding']
    },
    divider: {
        label: mailText('mcDivider', '分隔线'),
        desc: mailText('mcHorizontal', '水平分割线'),
        icon: '―',
        accepts: [],
        attrs: ['padding']
    },
    spacer: {
        label: mailText('mcSpacer', '留白'),
        desc: mailText('mcVerticalGap', '上下间距占位'),
        icon: '↕',
        accepts: [],
        attrs: ['height']
    },
    social: {
        label: mailText('mcSocialRow', '社交一行'),
        desc: mailText('mcSocialFooter', '页脚社媒入口'),
        icon: '◎',
        accepts: [],
        attrs: ['padding'],
        hasText: true
    },
    raw: {
        label: mailText('mcSnippet', '自定义片段'),
        desc: mailText('mcAdvanced', '高级 HTML'),
        icon: '</>',
        accepts: [],
        attrs: [],
        hasText: true
    }
};

/** 左侧组件库展示顺序（面向业务用户的常用组件）。 */
export var PALETTE_BLOCKS = ['text', 'button', 'image', 'product_card', 'divider', 'spacer', 'section', 'social'];
export var BLOCK_ORDER = ['section', 'column', 'text', 'button', 'image', 'product_card', 'divider', 'spacer', 'group', 'social', 'raw'];

export function createTree(): TemplateTree {
    return {
        schema: 1,
        root: { key: 'root', type: 'body', attrs: {}, children: [], text: '' }
    };
}

export function normalizeTree(raw: unknown): TemplateTree {
    var src = raw as { schema?: number; root?: unknown } | null | undefined;
    if (!src || typeof src !== 'object' || !src.root) { return createTree(); }
    return { schema: src.schema || 1, root: normalizeNode(src.root) };
}

function normalizeNode(n: unknown): TemplateNode {
    var node = n as Partial<TemplateNode>;
    return {
        key: String(node.key || ''),
        type: String(node.type || 'text'),
        attrs: shallow(node.attrs),
        text: typeof node.text === 'string' ? node.text : '',
        children: Array.isArray(node.children) ? node.children.map(normalizeNode) : []
    };
}

function shallow(v: unknown): Record<string, string> {
    var dst: Record<string, string> = {};
    if (!v || typeof v !== 'object') { return dst; }
    var src = v as Record<string, unknown>;
    Object.keys(src).forEach(function (k: string) { dst[k] = String(src[k]); });
    return dst;
}

export function accepts(type: string): string[] {
    var spec = BLOCK_SPEC[type];
    return spec && spec.accepts ? spec.accepts : [];
}

export function clone(tree: TemplateTree): TemplateTree {
    return JSON.parse(JSON.stringify(tree)) as TemplateTree;
}

export function findNode(tree: TemplateTree, key: string): NodeHit | null {
    var found: NodeHit | null = null;
    (function walk(node: TemplateNode, parent: TemplateNode | null, index: number) {
        if (found) { return; }
        if (node.key === key) {
            found = { node: node, parent: parent, index: index };
            return;
        }
        for (var i = 0; i < node.children.length; i++) {
            walk(node.children[i], node, i);
            if (found) { return; }
        }
    })(tree.root, null, -1);
    return found;
}

var seq = 0;
export function nextKey(type: string): string {
    seq++;
    return type + '_' + Date.now().toString(36) + '_' + seq;
}

export function addChild(tree: TemplateTree, parentKey: string, type: string, position?: number): TemplateTree {
    var next = clone(tree);
    var hit = findNode(next, parentKey);
    if (!hit) { return tree; }
    if (accepts(hit.node.type).indexOf(type) < 0) { return tree; }
    var node: TemplateNode = { key: nextKey(type), type: type, attrs: defaultAttrs(type), text: defaultText(type), children: [] };
    if (typeof position === 'number' && position >= 0 && position <= hit.node.children.length) {
        hit.node.children.splice(position, 0, node);
    } else {
        hit.node.children.push(node);
    }
    return next;
}

/**
 * smartInsertBlock 智能添加组件：用户点组件库里的「文本 / 按钮 / 商品卡片」等，
 * 自动定位最近的 column 容器（若整棵树为空则自动建 section > column），返回新树与新块 key。
 */
export function smartInsertBlock(tree: TemplateTree, selectedKey: string | null, type: string): { tree: TemplateTree; key: string } {
    var next = clone(tree);
    if (type === 'section') {
        var sec: TemplateNode = {
            key: nextKey('section'), type: 'section', attrs: defaultAttrs('section'), text: '',
            children: [{ key: nextKey('column'), type: 'column', attrs: defaultAttrs('column'), text: '', children: [] }]
        };
        next.root.children.push(sec);
        return { tree: next, key: sec.key };
    }

    var newNode: TemplateNode = {
        key: nextKey(type), type: type, attrs: defaultAttrs(type), text: defaultText(type), children: []
    };

    // 1. 若当前选中块直接接受该类型，插入末尾
    var hit = selectedKey ? findNode(next, selectedKey) : null;
    if (hit && accepts(hit.node.type).indexOf(type) >= 0) {
        hit.node.children.push(newNode);
        return { tree: next, key: newNode.key };
    }
    // 2. 若当前选中块的父容器接受该类型（如选中了某段文字），紧接在它后面插入
    if (hit && hit.parent && accepts(hit.parent.type).indexOf(type) >= 0) {
        hit.parent.children.splice(hit.index + 1, 0, newNode);
        return { tree: next, key: newNode.key };
    }
    // 3. 找树里最后一个 column
    var lastCol: TemplateNode | null = null;
    walk(next.root, function (n) {
        if (n.type === 'column') { lastCol = n; }
    });
    if (lastCol && accepts('column').indexOf(type) >= 0) {
        (lastCol as TemplateNode).children.push(newNode);
        return { tree: next, key: newNode.key };
    }
    // 4. 还没有任何 column：自动建一个 section > column 放进去
    var autoCol: TemplateNode = {
        key: nextKey('column'), type: 'column', attrs: defaultAttrs('column'), text: '', children: [newNode]
    };
    var autoSec: TemplateNode = {
        key: nextKey('section'), type: 'section', attrs: defaultAttrs('section'), text: '', children: [autoCol]
    };
    next.root.children.push(autoSec);
    return { tree: next, key: newNode.key };
}

function defaultAttrs(type: string): Record<string, string> {
    if (type === 'text') { return { 'font-size': '15px', 'line-height': '1.7', color: '#1f2937', padding: '6px 0' }; }
    if (type === 'section') { return { padding: '16px', 'background-color': '#ffffff' }; }
    if (type === 'column') { return { padding: '8px' }; }
    if (type === 'button') { return { href: '{{.site_url}}', padding: '12px 0' }; }
    if (type === 'image') { return { src: '', alt: '', width: '100%' }; }
    if (type === 'product_card') { return { product_id: '' }; }
    if (type === 'spacer') { return { height: '24' }; }
    return {};
}

function defaultText(type: string): string {
    if (type === 'text') { return mailText('mcSampleBody', '您好 {{.name}}，在这里输入邮件正文内容。'); }
    if (type === 'button') { return mailText('mcSampleAction', '立即查看'); }
    if (type === 'social') { return mailText('mcSampleSocial', '关注我们'); }
    return '';
}

export function removeNode(tree: TemplateTree, key: string): TemplateTree {
    var next = clone(tree);
    var hit = findNode(next, key);
    if (!hit || !hit.parent) { return tree; }
    hit.parent.children.splice(hit.index, 1);
    return next;
}

/** duplicateNode 复制一个块（递归换新 key）并紧插在原块下方。 */
export function duplicateNode(tree: TemplateTree, key: string): { tree: TemplateTree; key: string } {
    var next = clone(tree);
    var hit = findNode(next, key);
    if (!hit || !hit.parent) { return { tree: tree, key: '' }; }
    function rekey(n: TemplateNode): TemplateNode {
        return {
            key: nextKey(n.type),
            type: n.type,
            attrs: Object.assign({}, n.attrs),
            text: n.text,
            children: n.children.map(rekey)
        };
    }
    var copy = rekey(hit.node);
    hit.parent.children.splice(hit.index + 1, 0, copy);
    return { tree: next, key: copy.key };
}

/** insertBlockNear 在 targetKey 的上方（before）或下方（after）精准插入一个新块（拖拽/右键菜单用）。 */
export function insertBlockNear(
    tree: TemplateTree,
    targetKey: string,
    position: 'before' | 'after',
    type: string
): { tree: TemplateTree; key: string } {
    var next = clone(tree);
    var hit = findNode(next, targetKey);
    if (!hit || !hit.parent) { return smartInsertBlock(tree, targetKey, type); }
    if (accepts(hit.parent.type).indexOf(type) < 0) {
        return smartInsertBlock(tree, targetKey, type);
    }
    var newNode: TemplateNode = {
        key: nextKey(type), type: type, attrs: defaultAttrs(type), text: defaultText(type), children: []
    };
    var idx = position === 'before' ? hit.index : hit.index + 1;
    hit.parent.children.splice(idx, 0, newNode);
    return { tree: next, key: newNode.key };
}

/** relocateNode 把已有块 sourceKey 拖拽移动到 targetKey 的上方或下方。 */
export function relocateNode(
    tree: TemplateTree,
    sourceKey: string,
    targetKey: string,
    position: 'before' | 'after'
): TemplateTree {
    if (!sourceKey || !targetKey || sourceKey === targetKey) { return tree; }
    var next = clone(tree);
    var src = findNode(next, sourceKey);
    var dst = findNode(next, targetKey);
    if (!src || !src.parent || !dst || !dst.parent) { return tree; }
    // 禁止把父容器拖进自己的子树
    var isDescendant = false;
    walk(src.node, function (n) { if (n.key === targetKey) { isDescendant = true; } });
    if (isDescendant) { return tree; }
    if (accepts(dst.parent.type).indexOf(src.node.type) < 0) { return tree; }

    var removed = src.parent.children.splice(src.index, 1)[0];
    var dstAfter = findNode(next, targetKey);
    if (!dstAfter || !dstAfter.parent) { return tree; }
    var insertIdx = position === 'before' ? dstAfter.index : dstAfter.index + 1;
    dstAfter.parent.children.splice(insertIdx, 0, removed);
    return next;
}

export function moveNode(tree: TemplateTree, key: string, direction: number): TemplateTree {
    var next = clone(tree);
    var hit = findNode(next, key);
    if (!hit || !hit.parent) { return tree; }
    var target = hit.index + direction;
    if (target < 0 || target >= hit.parent.children.length) { return tree; }
    var list = hit.parent.children;
    var tmp = list[target];
    list[target] = list[hit.index];
    list[hit.index] = tmp;
    return next;
}

export function setAttr(tree: TemplateTree, key: string, attr: string, value: unknown): TemplateTree {
    var next = clone(tree);
    var hit = findNode(next, key);
    if (!hit) { return tree; }
    if (String(value || '').trim() === '') {
        delete hit.node.attrs[attr];
    } else {
        hit.node.attrs[attr] = String(value);
    }
    return next;
}

export function setText(tree: TemplateTree, key: string, text: unknown): TemplateTree {
    var next = clone(tree);
    var hit = findNode(next, key);
    if (!hit) { return tree; }
    hit.node.text = String(text || '');
    return next;
}

export function toJSON(tree: TemplateTree): { schema: number; root: ExportedNode } {
    return { schema: 1, root: exportNode(tree.root) };
}

function exportNode(n: TemplateNode): ExportedNode {
    var out: ExportedNode = { key: n.key, type: n.type };
    if (n.attrs && Object.keys(n.attrs).length) { out.attrs = n.attrs; }
    if (n.text) { out.text = n.text; }
    if (n.children && n.children.length) { out.children = n.children.map(exportNode); }
    return out;
}

export function walk(node: TemplateNode, fn: (node: TemplateNode, depth: number) => void, depth?: number): void {
    fn(node, depth || 0);
    for (var i = 0; i < node.children.length; i++) {
        walk(node.children[i], fn, (depth || 0) + 1);
    }
}

/** extractVariables 自动扫描主题与模板树中出现的 {{.xxx}} 动态字段，返回去重列表。 */
export function extractVariables(subject: string, tree: TemplateTree): string[] {
    var found: Record<string, boolean> = {};
    var re = /\{\{\s*\.([a-zA-Z0-9_]+)\s*\}\}/g;
    function scan(s: string): void {
        if (!s) { return; }
        re.lastIndex = 0;
        var m: RegExpExecArray | null;
        while ((m = re.exec(s)) !== null) {
            if (m[1]) { found[m[1]] = true; }
        }
    }
    scan(subject);
    walk(tree.root, function (n) {
        scan(n.text);
        Object.keys(n.attrs || {}).forEach(function (k) { scan(n.attrs[k]); });
    });
    return Object.keys(found);
}
