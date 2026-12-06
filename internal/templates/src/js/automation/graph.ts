// automation/graph.js — 画布数据工具：注入读取、双层标签条件定义与人话摘要、参数解析。

/** 条件树叶子节点（与后端 mail_segment_query.go 白名单对齐）。 */
export interface ConditionLeaf {
    field: string;
    cmp: string;
    value?: unknown;
}

/** 条件树分组节点（支持递归嵌套 and / or）。 */
export interface ConditionGroup {
    op: 'and' | 'or' | 'not';
    children: ConditionTreeNode[];
}

export type ConditionTreeNode = ConditionGroup | ConditionLeaf;

/** 节点参数：已知字段给具体类型，其余键保留原值。 */
export interface AutoParams {
    minutes?: number;
    template_key?: string;
    add?: string[];
    remove?: string[];
    tree?: ConditionGroup;
    conditions?: Array<string | { field?: unknown; op?: unknown; value?: unknown }>;
    mode?: string;
    variants?: Array<{ id: string; name: string; weight: number }>;
    url?: string;
    [key: string]: unknown;
}

/** 参数解析成功。 */
export interface ParseParamOk {
    ok: true;
    params: AutoParams;
}

/** 参数解析失败（带一句人话原因）。 */
export interface ParseParamErr {
    ok: false;
    error: string;
}

/** parseParam 的返回：成功带 params，失败带 error。 */
export type ParseParamResult = ParseParamOk | ParseParamErr;

/** 双层标签条件字段定义（前端条件树构建器与卡片人话摘要共用）。 */
export interface ConditionFieldDef {
    field: string;
    label: string;
    category: 'custom' | 'system_mail' | 'system_order';
    kind: 'tag' | 'enum' | 'event' | 'number' | 'text' | 'days';
    options?: Array<{ value: string; label: string }>;
    placeholder?: string;
}

export var CONDITION_FIELDS: ConditionFieldDef[] = [
    // 一、自定义标签与客户属性
    { field: 'tags', label: '自定义标签', category: 'custom', kind: 'tag', placeholder: '输入或选择标签，如 VIP' },
    {
        field: 'status', label: '订阅状态', category: 'custom', kind: 'enum',
        options: [
            { value: 'subscribed', label: '已订阅' },
            { value: 'pending', label: '待确认' },
            { value: 'unsubscribed', label: '已退订' },
            { value: 'bounced', label: '已退信' },
            { value: 'complained', label: '已投诉' }
        ]
    },
    {
        field: 'source', label: '客户来源', category: 'custom', kind: 'enum',
        options: [
            { value: 'form', label: '表单订阅' },
            { value: 'order', label: '下单同步' },
            { value: 'import', label: '批量导入' },
            { value: 'manual', label: '后台手工' },
            { value: 'api', label: '接口同步' }
        ]
    },
    { field: 'subscribed_at', label: '订阅时间', category: 'custom', kind: 'days' },
    { field: 'last_activity_at', label: '最近活跃时间', category: 'custom', kind: 'days' },

    // 二、系统行为标签：营销邮件投递与互动
    { field: 'event.sent', label: '邮件已发送', category: 'system_mail', kind: 'event' },
    { field: 'event.delivered', label: '邮件已送达', category: 'system_mail', kind: 'event' },
    { field: 'event.open', label: '邮件已打开', category: 'system_mail', kind: 'event' },
    { field: 'event.click', label: '邮件链接已点击', category: 'system_mail', kind: 'event' },
    { field: 'event.bounce', label: '邮件退信', category: 'system_mail', kind: 'event' },
    { field: 'event.unsubscribe', label: '邮件退订', category: 'system_mail', kind: 'event' },

    // 三、系统行为标签：订单与购买事实（基于联系人 attr.*）
    {
        field: 'attr.order_status', label: '最近订单状态', category: 'system_order', kind: 'enum',
        options: [
            { value: 'pending', label: '待支付' },
            { value: 'paid', label: '已支付' },
            { value: 'shipped', label: '已发货' },
            { value: 'completed', label: '已完成' },
            { value: 'cancelled', label: '已取消' },
            { value: 'refunded', label: '已退款' }
        ]
    },
    { field: 'attr.order_count', label: '累计下单次数', category: 'system_order', kind: 'number', placeholder: '例如 2' },
    { field: 'attr.total_spent', label: '累计消费金额', category: 'system_order', kind: 'number', placeholder: '例如 200' },
    { field: 'attr.country', label: '国家/地区', category: 'custom', kind: 'text', placeholder: '例如 CN / US' }
];

export var CONDITION_CATEGORY_LABELS: Record<ConditionFieldDef['category'], string> = {
    custom: '自定义标签与客户属性',
    system_mail: '系统行为标签 · 营销邮件',
    system_order: '系统行为标签 · 订单与复购'
};

export function findConditionField(field: string): ConditionFieldDef | null {
    for (var i = 0; i < CONDITION_FIELDS.length; i++) {
        if (CONDITION_FIELDS[i].field === field) { return CONDITION_FIELDS[i]; }
    }
    return null;
}

/** defaultLeafForField 按字段类型返回一个合法的初始条件叶子。 */
export function defaultLeafForField(field: string): ConditionLeaf {
    var def = findConditionField(field);
    if (!def) { return { field: field || 'tags', cmp: 'eq', value: '' }; }
    if (def.kind === 'tag') { return { field: def.field, cmp: 'contains', value: '' }; }
    if (def.kind === 'enum') { return { field: def.field, cmp: 'in', value: (def.options && def.options[0] ? [def.options[0].value] : []) }; }
    if (def.kind === 'event') { return { field: def.field, cmp: 'within_days_count', value: { days: 30, min: 1 } }; }
    if (def.kind === 'number') { return { field: def.field, cmp: 'gte', value: 1 }; }
    if (def.kind === 'days') { return { field: def.field, cmp: 'within_days', value: 30 }; }
    return { field: def.field, cmp: 'eq', value: '' };
}

/** normalizeConditionTree 把任意旧/空条件规整成合法的条件树分组。 */
export function normalizeConditionTree(tree: unknown): ConditionGroup {
    if (tree && typeof tree === 'object') {
        var t = tree as Record<string, unknown>;
        if ((t.op === 'and' || t.op === 'or') && Array.isArray(t.children)) {
            return {
                op: t.op,
                children: t.children.map(function (c) {
                    if (c && typeof c === 'object' && ('op' in (c as Record<string, unknown>))) {
                        return normalizeConditionTree(c);
                    }
                    return c as ConditionLeaf;
                })
            };
        }
        if (typeof t.field === 'string' && t.field) {
            return { op: 'and', children: [t as unknown as ConditionLeaf] };
        }
    }
    return { op: 'and', children: [] };
}

var CMP_LABELS: Record<string, string> = {
    contains: '包含',
    not_contains: '不包含',
    eq: '等于',
    ne: '不等于',
    in: '属于',
    not_in: '不属于',
    gt: '大于',
    gte: '≥',
    lt: '小于',
    lte: '≤',
    within_days: '近',
    before_days: '早于',
    is_set: '已记录',
    is_not_set: '未记录'
};

/** summarizeLeaf 把单条条件翻成简短中文。 */
export function summarizeLeaf(leaf: ConditionLeaf): string {
    var def = findConditionField(leaf.field);
    var label = def ? def.label : leaf.field;
    if (def && def.kind === 'event') {
        var m = (leaf.value && typeof leaf.value === 'object') ? (leaf.value as Record<string, unknown>) : {};
        var days = Number(m.days || 0);
        var min = Number(m.min || 0);
        return '近' + days + '天' + label + '≥' + min + '次';
    }
    if (def && def.kind === 'days') {
        if (leaf.cmp === 'is_set' || leaf.cmp === 'is_not_set') {
            return label + (CMP_LABELS[leaf.cmp] || leaf.cmp);
        }
        return label + (leaf.cmp === 'before_days' ? '超过' : '近') + String(leaf.value || 0) + '天';
    }
    var optionLabel = function (raw: string): string {
        if (def && def.options) {
            for (var i = 0; i < def.options.length; i++) {
                if (def.options[i].value === raw) { return def.options[i].label; }
            }
        }
        return raw;
    };
    var valText = '';
    if (Array.isArray(leaf.value)) {
        valText = leaf.value.map(function (item) { return optionLabel(String(item)); }).join('、');
    } else {
        valText = optionLabel(String(leaf.value == null ? '' : leaf.value));
    }
    return label + ' ' + (CMP_LABELS[leaf.cmp] || leaf.cmp) + ' ' + (valText || '…');
}

/** summarizeConditionTree 把条件树翻成卡片上展示的一句人话。 */
export function summarizeConditionTree(tree: unknown): string {
    var g = normalizeConditionTree(tree);
    if (!g.children.length) { return '点击配置筛选条件'; }
    var joiner = g.op === 'or' ? ' 或 ' : ' 且 ';
    var parts = g.children.map(function (ch) {
        if ('op' in ch) {
            return '(' + summarizeConditionTree(ch) + ')';
        }
        return summarizeLeaf(ch);
    });
    var prefix = g.children.length > 1 ? (g.op === 'or' ? '任一：' : '全部：') : '';
    return prefix + parts.join(joiner);
}

/** WEBHOOK_SCHEME_RE 回调地址必须是 https。 */
const WEBHOOK_SCHEME_RE = /^https:\/\//i;

/** parseConditionLine 把「字段=值」一行解析成条件树叶子；缺 '=' 时按 status eq 处理。 */
export function parseConditionLine(line: string): Record<string, unknown> {
    var eq = line.indexOf('=');
    if (eq < 0) { return { field: 'status', cmp: 'eq', value: line }; }
    var field = line.slice(0, eq).trim();
    var value = line.slice(eq + 1).trim();
    if (field === 'tags') { return { field: 'tags', cmp: 'contains', value: value }; }
    return { field: field, cmp: 'eq', value: value };
}

/** flattenTreeLeaves 把条件树摊平成叶子列表（只用于回显，不参与求值）。 */
export function flattenTreeLeaves(tree: unknown): Array<Record<string, unknown>> {
    var out: Array<Record<string, unknown>> = [];
    function walk(n: any) {
        if (!n || typeof n !== 'object') { return; }
        if (Array.isArray(n.children)) {
            n.children.forEach(walk);
            return;
        }
        if (n.field) { out.push(n); }
    }
    walk(tree);
    return out;
}

/** splitList 逗号 / 中文逗号 / 顿号分隔 → 去空白去空项。 */
const LIST_SEPARATOR_RE = /[，、]/g;

/** readJSON 从页面的 script[type=application/json] 里读数据（服务端注入，避免内联脚本）。 */
export function readJSON<T>(id: string, fallback: T): T {
    var el = document.getElementById(id);
    if (!el) { return fallback; }
    try {
        return JSON.parse(el.textContent || '') as T;
    } catch (e) {
        return fallback;
    }
}

export var PARAM_HINT_FALLBACK: Record<string, string> = {
    trigger: '流程入口由顶部「触发方式」决定，无需额外参数。',
    delay: '设置等待时长，到达时间后自动进入下一步。',
    email: '选择要发送的营销邮件模板。',
    tag: '给联系人添加或移除自定义标签（区别于系统自动记录的行为标签）。',
    filter: '按自定义标签或系统行为标签（邮件送达/点击、订单状态/次数）分流，支持嵌套条件组。',
    list_status_branch: '自动按联系人订阅状态分流到三条分支，无需参数。',
    ab_test: '按权重随机分流联系人到不同实验分支，权重总和需为 100%。',
    webhook: '向外部服务发送 HTTPS POST 回调（内网地址会被拦截）。',
    end: '该分支到此结束。'
};

/** parseParam 把一行文本解析成该类型的 params 对象（兼容保留）。 */
export function parseParam(type: string, raw: string | null | undefined): ParseParamResult {
    var v = (raw || '').trim();
    if (type === 'delay') {
        var n = parseInt(v, 10);
        if (!isFinite(n) || n <= 0) { return { ok: false, error: '等待分钟数要填正整数' }; }
        return { ok: true, params: { minutes: n } };
    }
    if (type === 'email') {
        if (!v) { return { ok: false, error: '发信节点要选邮件模板' }; }
        return { ok: true, params: { template_key: v } };
    }
    if (type === 'tag') {
        var tags = splitList(v);
        if (!tags.length) { return { ok: false, error: '标签节点要填要加的标签' }; }
        return { ok: true, params: { add: tags } };
    }
    if (type === 'branch' || type === 'filter') {
        var lines = splitList(v);
        if (!lines.length) { return { ok: false, error: '条件分支至少填一个条件' }; }
        var children = lines.map(function (line) { return parseConditionLine(line); });
        return { ok: true, params: { tree: { op: 'and', children: children as unknown as ConditionTreeNode[] } } };
    }
    if (type === 'webhook') {
        if (!WEBHOOK_SCHEME_RE.test(v)) { return { ok: false, error: '回调地址必须以 https:// 开头' }; }
        return { ok: true, params: { url: v } };
    }
    return { ok: true, params: {} };
}

/** splitList 逗号 / 中文逗号 / 顿号分隔 → 去空白去空项。 */
export function splitList(raw: string | null | undefined): string[] {
    return (raw || '').replace(LIST_SEPARATOR_RE, ',').split(',')
        .map(function (s) { return s.trim(); })
        .filter(function (s) { return s !== ''; });
}
