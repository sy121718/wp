// editor/catalog.js — 组件库算法内核（无 DOM 依赖）。
//
// 组件库数据（paletteSpec / alignedRepeaters / 扩展默认内容）由应用在启动前
// 通过 configureCatalog 显式注入：生成契约只由完整应用注册产生一份，工具不内置
// 任何应用的组件目录、默认内容或业务语义。
//
// 本文件保留自动化不了的通用部分：排序、默认子树实例化、内容数组 ↔ children 对齐。
// 默认子树只放通用结构型组件；应用扩展通过 extendDefaultContent 追加。

import type { ComponentNode, DraftNode, EditorDocument, EditorMeta } from './contracts.ts';
import type { AlignedRepeaterSpec, PaletteSpec } from './contracts.generated.d.ts';
import { wbText } from './i18n.js';

/** 组件目录启用后表本身非空，按未声明类型查找仍可能没有条目。 */
export interface CatalogContracts {
    items: NonNullable<PaletteSpec['items']>;
    alignedRepeaters: Partial<Record<string, AlignedRepeaterSpec>>;
}

/** 组件库条目：目录数据经 recompute 归一后的形状。 */
export interface PaletteItem {
    type: string;
    label: string;
    hint: string;
    requiredEntityTypes: string[];
    props: Record<string, unknown>;
}

/** 组件库分组。 */
export interface PaletteGroup {
    key: string;
    title: string;
    types: string[];
}

let contracts: CatalogContracts = { items: {}, alignedRepeaters: {} };

/** 深拷贝（目录数据全部为 JSON 可序列化值）。 */
function deepClone<T>(v: T): T {
    return (v === undefined ? undefined : JSON.parse(JSON.stringify(v))) as T;
}

/** paletteGroupOrder 分组顺序与标题（人工：编辑体验决策）。 */
export const paletteGroupOrder = [
    { key: 'basic', title: wbText('wbCat001', '基础组件') },
    { key: 'layout', title: wbText('wbCat002', '布局容器') },
    { key: 'typography', title: wbText('wbCat003', '排版媒体') },
    { key: 'media', title: wbText('wbCat004', '媒体') },
    { key: 'navigation', title: wbText('wbCat005', '导航交互') },
    { key: 'form', title: wbText('wbCat006', '表单转化') },
    { key: 'commerce', title: wbText('wbCat007', '电商交易') },
    { key: 'content', title: wbText('wbCat008', '内容列表') },
    { key: 'marketing', title: wbText('wbCat009', '营销挂件') }
];

/** paletteTypeOrder 组内显示顺序（人工）；未列出的按类型名字典序追加。 */
export const paletteTypeOrder = [
    'core.container', 'core.slot', 'core.heading', 'core.text', 'core.button', 'core.image',
    'core.gallery', 'core.arcgallery', 'core.compareimage', 'core.divider', 'core.shapedivider', 'core.spacer', 'core.slider',
    'core.list', 'core.infobox', 'core.social_buttons', 'core.video', 'core.nav',
    'core.languages', 'core.tabs', 'core.accordion', 'core.marquee', 'core.counter',
    'core.table', 'core.card', 'core.faq', 'core.quote',
    'core.countdown', 'core.icon', 'core.badge', 'core.breadcrumb', 'core.progress',
    'core.rating', 'core.stepper', 'core.timeline', 'core.statcard', 'core.datalist', 'core.barlist',
    'core.dockmenu', 'core.filterchips', 'core.flowmenu', 'core.hamburger', 'core.pricingtoggle', 'core.sidebarcollapse', 'core.treemenu', 'core.multicard', 'core.bottomsheet', 'core.fabmenu', 'core.form', 'core.entityExtraSlot'
];

export let paletteItems: PaletteItem[] = [];
export let paletteGroups: PaletteGroup[] = [];

/** configureCatalog 注入完整应用注册结果（生成契约的消费点，唯一来源在应用）。 */
export function configureCatalog(next: Partial<CatalogContracts> | null | undefined) {
    next = next || {};
    contracts = {
        items: next.items || {},
        alignedRepeaters: next.alignedRepeaters || {}
    };
    recompute();
}

function recompute() {
    var listed = paletteTypeOrder.filter(function (t) { return !!contracts.items[t]; });
    var rest = Object.keys(contracts.items).filter(function (t: string) { return listed.indexOf(t) < 0; });
    rest.sort();
    paletteItems = listed.concat(rest).map(function (type: string): PaletteItem {
        var meta = contracts.items[type];
        return {
            type: type,
            label: meta.displayName,
            hint: meta.hint || '',
            requiredEntityTypes: (meta.requiredEntityTypes || []).slice(),
            props: deepClone(meta.defaultProps) || {}
        };
    });
    paletteGroups = paletteGroupOrder.map(function (group): PaletteGroup {
        return {
            key: group.key,
            title: group.title,
            types: paletteItems.filter(function (item: PaletteItem) {
                return contracts.items[item.type] && contracts.items[item.type].category === group.key;
            }).map(function (item: PaletteItem) { return item.type; })
        };
    }).filter(function (group: PaletteGroup) { return group.types.length > 0; });
}

/** paletteSpecItems 返回应用注入的原始组件元数据（只读消费）。 */
export function paletteSpecItems() {
    return contracts.items;
}

/** paletteTypes 组件库全部类型。 */
export function paletteTypes() {
    return paletteItems.map(function (item: PaletteItem) { return item.type; });
}

/** defaultPropsOf 组件的默认 Props（唯一来源：应用注入的组件声明）。 */
export function defaultPropsOf(type: string): Record<string, unknown> {
    var meta = contracts.items[type];
    return (meta && meta.defaultProps) || {};
}

/** 判断某个条目在当前编辑目标里是否可插入所需的上下文事实。 */
export type PaletteContext = Pick<EditorMeta, 'target' | 'saveBase' | 'noEntity' | 'entityId' | 'entityType'>;

/** 有预览实体的模板及实例才具备当前实体上下文。 */
export function hasPaletteEntity(ctx: PaletteContext, type: string): boolean {
    const target = ctx.target?.type || ctx.saveBase;
    return (target === 'template' || target === 'instance') && !ctx.noEntity && !!ctx.entityId && type === ctx.entityType;
}

/** 默认插入的上下文限制来自组件声明；不推断列表或显式选品的业务语义。 */
export function paletteUnavailableReason(item: PaletteItem | null | undefined, context: PaletteContext | null | undefined): string {
    const required = item && (contracts.items[item.type]?.requiredEntityTypes || item.requiredEntityTypes) || [];
    if (required.every(type => hasPaletteEntity(context || {}, type))) return '';
    return wbText('wbCat010', '请在对应的详情模板中选择预览内容后再添加。');
}

/** DEFAULT_CONTENT 通用结构型组件的默认子树（不含应用扩展）。 */
export const DEFAULT_CONTENT: Record<string, { children: DraftNode[] }> = {
    'core.tabs': {
        children: [
            {
                type: 'core.container', name: wbText('wbCat011', '产品概览面板'),
                props: { tag: 'div', layout: { engine: 'flex', flex: { direction: { desktop: 'column' }, gap: { desktop: '8px' } } }, box: {} },
                children: [{ type: 'core.text', name: wbText('wbCat012', '面板文本'), props: { mode: 'plaintext', plainTag: 'p', text: wbText('wbCat013', '第一个页签面板内容，可拖入图文、卡片或表单。') } }]
            },
            {
                type: 'core.container', name: wbText('wbCat014', '核心优势面板'),
                props: { tag: 'div', layout: { engine: 'flex', flex: { direction: { desktop: 'column' }, gap: { desktop: '8px' } } }, box: {} },
                children: [{ type: 'core.text', name: wbText('wbCat012', '面板文本'), props: { mode: 'plaintext', plainTag: 'p', text: wbText('wbCat015', '第二个页签面板内容，点击上方标签即时切换预览。') } }]
            },
            {
                type: 'core.container', name: wbText('wbCat016', '技术规格面板'),
                props: { tag: 'div', layout: { engine: 'flex', flex: { direction: { desktop: 'column' }, gap: { desktop: '8px' } } }, box: {} },
                children: [{ type: 'core.text', name: wbText('wbCat012', '面板文本'), props: { mode: 'plaintext', plainTag: 'p', text: wbText('wbCat017', '第三个页签面板内容，支持自由嵌套任意组件。') } }]
            }
        ]
    },
    'core.accordion': {
        children: [{
            type: 'core.container', name: wbText('wbCat018', '折叠项内容'),
            props: { tag: 'div', layout: { engine: 'flex', flex: { direction: { desktop: 'column' }, gap: { desktop: '8px' } } } },
            children: [{ type: 'core.text', name: wbText('wbCat019', '折叠项文本'), props: { mode: 'plaintext', plainTag: 'p', text: wbText('wbCat020', '折叠项内容，点击编辑。') } }]
        }]
    },
    'core.slider': {
        children: [{
            type: 'core.container', name: 'Slide',
            props: { tag: 'div', layout: { engine: 'flex', flex: { direction: { desktop: 'column' }, gap: { desktop: '12px' } } }, box: { padding: { desktop: '24px' } } },
            children: [{ type: 'core.text', name: wbText('wbCat021', 'Slide 文本'), props: { mode: 'plaintext', plainTag: 'p', text: wbText('wbCat022', '第一屏内容，点击编辑。') } }]
        }]
    },
    'core.marquee': {
        children: [{ type: 'core.text', name: wbText('wbCat023', '跑马灯内容'), props: { mode: 'plaintext', plainTag: 'span', text: wbText('wbCat024', '跑马灯内容，点击编辑。') } }]
    }
};

/** extendDefaultContent 应用扩展追加结构型默认内容（同名不覆盖工具默认）。 */
export function extendDefaultContent(map: Record<string, { children: DraftNode[] }> | null | undefined) {
    Object.keys(map || {}).forEach(function (type: string) {
        if (!DEFAULT_CONTENT[type]) DEFAULT_CONTENT[type] = map![type];
    });
}

/** 空值判定。 */
function isEmptyValue(v: unknown): boolean {
    if (v === undefined || v === null || v === '') return true;
    if (Array.isArray(v)) return v.length === 0;
    if (typeof v === 'object') return Object.keys(v).length === 0;
    return false;
}

/** 键级兜底合并：目标缺失的键才用兜底值。 */
function mergeMissing(target: unknown, fallback: unknown): Record<string, unknown> {
    var out: Record<string, unknown> = (target && typeof target === 'object' && !Array.isArray(target)) ? target as Record<string, unknown> : {};
    var src = (fallback && typeof fallback === 'object') ? fallback as Record<string, unknown> : {};
    Object.keys(src).forEach(function (k: string) {
        if (isEmptyValue(out[k])) out[k] = deepClone(src[k]);
    });
    return out;
}

/** instantiate 默认子树实例化：深拷贝 + 递归分配节点 ID。 */
type IdAllocator = (base: string) => string;

function instantiate(template: DraftNode, allocId: IdAllocator): ComponentNode {
    var node: ComponentNode = {
        id: allocId(String(template.type || 'node').split('.').pop() || 'node'),
        type: template.type,
        name: template.name || template.type,
        props: deepClone(template.props) || {},
        children: [],
    };
    if (template.children && template.children.length) {
        node.children = template.children.map(function (child: DraftNode) { return instantiate(child, allocId); });
    }
    return node;
}

/** buildInsertNode 由组件库条目构造「插入即合法」的节点。 */
export function buildInsertNode(item: PaletteItem | null | undefined, allocId: IdAllocator): ComponentNode | null {
    if (!item || !item.type || typeof allocId !== 'function') return null;
    var def = DEFAULT_CONTENT[item.type] || { children: [] };
    var props = deepClone(item.props) || {};
    props = mergeMissing(props, defaultPropsOf(item.type));
    var alignKey = alignKeyOf(item.type);
    var childTemplates = (def.children && def.children.length) ? def.children : [];
    if (alignKey && childTemplates.length) {
        var current = props[alignKey];
        var targetLen = (Array.isArray(current) && current.length > 0) ? current.length : childTemplates.length;
        var list: unknown[] = Array.isArray(current) ? current.slice(0, targetLen) : [];
        var fill = (defaultPropsOf(item.type)[alignKey] as unknown[]) || [];
        while (list.length < targetLen) {
            list.push(deepClone(fill[list.length % Math.max(fill.length, 1)] || {}) as Record<string, unknown>);
        }
        props[alignKey] = list;
        var expanded: DraftNode[] = [];
        for (var ci = 0; ci < targetLen; ci++) {
            expanded.push(childTemplates[ci % childTemplates.length]);
        }
        childTemplates = expanded;
    }
    var node: ComponentNode = {
        id: allocId(String(item.type).split('.').pop() || 'node'),
        type: item.type,
        name: item.label || item.type,
        props: props,
        children: [],
    };
    if (childTemplates.length) {
        node.children = childTemplates.map(function (tpl: DraftNode) { return instantiate(tpl, allocId); });
    }
    return node;
}

/** alignedRepeatersOf 返回应用注入的结构型对齐声明（只读消费）。 */
export function alignedRepeatersOf(): CatalogContracts['alignedRepeaters'] {
    return contracts.alignedRepeaters;
}

/** alignKeyOf 结构型组件的内容数组 prop 键（非结构型返回 ''）。 */
export function alignKeyOf(type: string): string {
    var conf = contracts.alignedRepeaters[type];
    return conf ? (conf.alignKey || '') : '';
}

/** alignIsPlain 条目只存在于 props 数组、没有子节点面板（原子交互组件）。 */
export function alignIsPlain(type: string): boolean {
    var conf = contracts.alignedRepeaters[type];
    return !!(conf && conf.plain);
}

/** buildDefaultChild 结构型组件的默认子节点。 */
export function buildDefaultChild(type: string, index: number, allocId: IdAllocator): ComponentNode | null {
    var tpls = (DEFAULT_CONTENT[type] || { children: [] }).children || [];
    if (!tpls.length || typeof allocId !== 'function') return null;
    var at = Math.abs(Number(index) || 0) % tpls.length;
    return instantiate(tpls[at], allocId);
}

/** buildDefaultAlignEntry 结构型组件内容数组的默认条目。 */
export function buildDefaultAlignEntry(type: string, index: number): Record<string, unknown> | null {
    var key = alignKeyOf(type);
    if (!key) return null;
    var fill = (defaultPropsOf(type)[key] as unknown[]) || [];
    const conf = contracts.alignedRepeaters[type];
    if (!fill.length && !conf?.plain) return null;
    var at = Math.abs(Number(index) || 0);
    // 后台列表默认没有手动条目，首次添加时从空对象和重复项标题创建。
    var entry = fill.length ? deepClone(fill[at % fill.length]) : {};
    if (!entry || typeof entry !== 'object' || Array.isArray(entry)) return null;
    if (conf && conf.field) (entry as Record<string, unknown>)[conf.field] = (conf.noun || '') + (at + 1);
    return entry as Record<string, unknown>;
}
/**
 * alignMutation 结构型组件「内容数组 ↔ children」的双向同步（纯函数，无 DOM）。
 *
 * 为什么放在这里：tabs/accordion 的 Validate 要求「标签数 = 面板数」，而检查器过去只改
 * props 数组、不动 children，于是「加/删标签」必然把文档推入编译失败状态。把同步逻辑
 * 写成无 DOM 纯函数后，浏览器（methods/controls/repeater.js）与契约测试（node 求值本模块）
 * 走的是同一份实现，不会出现「测试里一份、浏览器里另一份」的漂移。
 *
 * 参数：
 *   type     'core.tabs' | 'core.accordion'（其他类型返回 null）
 *   list     当前内容数组（props.tabs / props.items）
 *   children 当前子节点数组（node.children）
 *   action   {op:'add'} | {op:'remove',index} | {op:'move',index,to}
 *   allocId  ID 分配器（仅 add 需要；与 canvas.js 的 makeIdAllocator 同语义）
 * 返回：
 *   { key, list, children } 新的数组（不修改入参）；非法操作返回 null。
 *
 * 不变式：在 list 与 children 长度一致的前提下，任何 add/remove/move 后两者仍一致。
 */
export interface AlignAction {
    op: 'add' | 'remove' | 'move' | 'insert';
    index?: number;
    to?: number;
}

export interface AlignMutation {
    key: string;
    list: unknown[];
    children: ComponentNode[];
}

export function alignMutation(
    type: string, list: unknown, children: unknown, action: AlignAction | null | undefined, allocId: IdAllocator,
): AlignMutation | null {
    var key = alignKeyOf(type);
    if (!key) return null;
    var nextList: unknown[] = Array.isArray(list) ? list.slice() : [];
    var nextKids: ComponentNode[] = Array.isArray(children) ? children.slice() : [];
    var op = (action && action.op) || '';
    var idx = Number(action && action.index);
    if (!isFinite(idx)) idx = 0;
    // 原子组件（开关组、筛选标签……）的条目没有面板节点：只改数组，
    // 既不创建子节点，也不把数组与 children 做数量同步。
    var plain = alignIsPlain(type);
    if (op === 'add') {
        // 省略 index 即追加到末尾（检查器「+ 添加」按钮的行为）。
        var at = (action && action.index === undefined) ? nextList.length : Math.min(Math.max(idx, 0), nextList.length);
        var entry = buildDefaultAlignEntry(type, at);
        if (!entry) return null;
        if (plain) {
            nextList.splice(at, 0, entry);
            return { key: key, list: nextList, children: nextKids };
        }
        var child = buildDefaultChild(type, at, allocId);
        if (!child) return null;
        nextList.splice(at, 0, entry);
        nextKids.splice(at, 0, child);
    } else if (op === 'remove') {
        if (idx < 0 || idx >= nextList.length) return null;
        nextList.splice(idx, 1);
        // 子节点数不足（历史脏数据）时只删标签：不误删别的位置的面板。
        if (!plain && idx < nextKids.length) nextKids.splice(idx, 1);
    } else if (op === 'move') {
        var to = Number(action && action.to);
        if (!(idx >= 0 && idx < nextList.length) || !(to >= 0 && to < nextList.length) || idx === to) return null;
        var moved = nextList.splice(idx, 1)[0];
        nextList.splice(to, 0, moved);
        if (!plain && idx < nextKids.length) {
            var movedKid = nextKids.splice(idx, 1)[0];
            if (movedKid) nextKids.splice(Math.min(to, nextKids.length), 0, movedKid);
        }
    } else {
        return null;
    }
    return { key: key, list: nextList, children: nextKids };
}

/**
 * alignFromChildren 结构型组件「children → 内容数组」方向的对齐（纯函数，无 DOM）。
 *
 * 与 alignMutation 对称，构成两条互补方向：
 *   alignMutation      —— 检查器方向：改标签数组（加/删/调序）→ 跟着改 children；
 *   alignFromChildren  —— 画布方向：画布直接改 children（拖入 / 删除 / 重排）→ 跟着改数组。
 * 两条方向共用同一份默认 Props（Go 侧声明）与 buildDefaultAlignEntry，新标签/标题的文案
 * 只有一个来源（「页签N / 折叠项N」），不存在第二份默认内容。
 *
 * 为什么需要它：tabs/accordion 的校验是「标签数 = 面板数」（tabs.go:66 / accordion.go:68），
 * 而画布上的删除面板、拖拽重排、拖入新面板、复制粘贴面板都只动 node.children，
 * 过去不同步 props 数组 —— 一删面板就「标签数与面板数不一致」编译失败。
 *
 * 参数：
 *   type     结构型组件类型（'core.tabs' | 'core.accordion'，其他类型返回 null）
 *   list     变更前的 props 内容数组（props.tabs / props.items）
 *   children 变更后的 children 数组（画布已经落地的状态）
 *   action   {op:'insert', index} | {op:'remove', index} | {op:'move', index, to}
 *            index / to 均为 children 数组下标
 * 返回：
 *   { key, list } —— 新的内容数组（不修改入参）；
 *   null          —— 本次不同步，调用方保持 props 原样。
 *
 * 不需要 allocId：本方向不新建子节点（子节点由画布 / 组件库负责构造），
 * 只按序号生成标签 / 标题文案。
 *
 * 安全边界（保守策略）：只在「变更前 list 与 children 数量一致」时才同步 ——
 *   insert：变更后 children 比 list 多 1
 *   remove：变更后 children 比 list 少 1
 *   move  ：变更前后数量相等
 * 数量本就不符（历史脏数据 / 旧版本遗留）时一律返回 null 且不动 props：猜一个位置
 * 去改只会把「标签数 ≠ 面板数」换成另一种错配，正确做法是让检查器（repeater.js 的
 * alignedRepeater）继续红字提示，由用户用「+ 添加 / ✕ 删除」把数量修齐。
 */
export function alignFromChildren(
    type: string, list: unknown, children: unknown, action: AlignAction | null | undefined,
): { key: string; list: unknown[] } | null {
    var key = alignKeyOf(type);
    if (!key) return null;
    // 原子组件的条目与子节点无关：画布不该能为它制造/删除面板。
    if (alignIsPlain(type)) return null;
    var cur = Array.isArray(list) ? list : [];
    var kids = Array.isArray(children) ? children : [];
    var op = (action && action.op) || '';
    var idx = Number(action && action.index);
    if (!isFinite(idx)) return null;
    if (op === 'insert') {
        // 变更前数量一致 → 现在 children 恰好多一个，新子节点的下标即 index。
        if (cur.length !== kids.length - 1) return null;
        if (idx < 0 || idx >= kids.length) return null; // 越界下标不猜，宁可不改
        var at = idx;
        var entry = buildDefaultAlignEntry(type, at);
        if (!entry) return null;
        var added = cur.slice();
        added.splice(Math.min(at, added.length), 0, entry);
        return { key: key, list: added };
    }
    if (op === 'remove') {
        // 变更前数量一致 → 现在 children 恰好少一个，被删子节点原来就在 index。
        if (cur.length !== kids.length + 1) return null;
        if (idx < 0 || idx >= cur.length) return null;
        var removed = cur.slice();
        removed.splice(idx, 1);
        return { key: key, list: removed };
    }
    if (op === 'move') {
        if (cur.length !== kids.length) return null;
        var to = Number(action && action.to);
        if (!(idx >= 0 && idx < cur.length) || !(to >= 0 && to < cur.length) || idx === to) return null;
        var moved = cur.slice();
        var item = moved.splice(idx, 1)[0];
        moved.splice(to, 0, item);
        return { key: key, list: moved };
    }
    return null;
}

/** 孤儿节点：结构型组件的 children 与 props 内容数组数量不一致，保存后多余内容会丢失。 */
export interface OrphanRepairResult {
    doc: EditorDocument;
    repaired: string[];
    skipped: string[];
}

/**
 * repairOrphanNodes 一键修复孤儿节点（纯函数，无 DOM）：
 *   · children 多于内容数组 → 按序号补齐默认条目（保留已有子节点内容）；
 *   · 内容数组多于 children → 用默认子节点模板补齐 children（保留已有条目文字）；
 * 只处理非 plain 的结构型组件；无法生成默认条目的节点记入 skipped 并保持原样。
 */
export function repairOrphanNodes(
    doc: EditorDocument,
    allocId: (base: string) => string,
): OrphanRepairResult {
    var next = deepClone(doc);
    var repaired: string[] = [];
    var skipped: string[] = [];
    var visit = function (node: ComponentNode): void {
        var key = alignKeyOf(node.type);
        if (key && !alignIsPlain(node.type)) {
            var props = node.props || (node.props = {});
            var raw = props[key];
            if (Array.isArray(raw)) {
                var list = raw.slice();
                var kids = node.children || (node.children = []);
                if (list.length !== kids.length) {
                    var ok = true;
                    if (list.length < kids.length) {
                        for (var i = list.length; i < kids.length; i++) {
                            var entry = buildDefaultAlignEntry(node.type, i);
                            if (!entry) { ok = false; break; }
                            list.push(entry);
                        }
                    } else {
                        for (var j = kids.length; j < list.length; j++) {
                            var child = buildDefaultChild(node.type, j, allocId);
                            if (!child) { ok = false; break; }
                            kids.push(child);
                        }
                    }
                    if (ok) {
                        props[key] = list;
                        repaired.push(node.id);
                    } else {
                        skipped.push(node.id);
                    }
                }
            }
        }
        (node.children || []).forEach(visit);
    };
    (next.root || []).forEach(visit);
    return { doc: next, repaired: repaired, skipped: skipped };
}
