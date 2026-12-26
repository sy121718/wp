import { mailText } from '../ui/mail-canvas.js';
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
    { field: 'tags', label: mailText('mcTagCustom', '自定义标签'), category: 'custom', kind: 'tag', placeholder: mailText('mcTagEnter', '输入或选择标签，如 VIP') },
    {
        field: 'status', label: mailText('segFStatus', '订阅状态'), category: 'custom', kind: 'enum',
        options: [
            { value: 'subscribed', label: mailText('mlMktStatusSub', '已订阅') },
            { value: 'pending', label: mailText('mlMktStatusPend', '待确认') },
            { value: 'unsubscribed', label: mailText('mlMktStUnsub', '已退订') },
            { value: 'bounced', label: mailText('mcMailBounced', '已退信') },
            { value: 'complained', label: mailText('mcMailComplaint', '已投诉') }
        ]
    },
    {
        field: 'source', label: mailText('mcCustOrigin', '客户来源'), category: 'custom', kind: 'enum',
        options: [
            { value: 'form', label: mailText('mcFormSignup', '表单订阅') },
            { value: 'order', label: mailText('mcOrderSync', '下单同步') },
            { value: 'import', label: mailText('mcBulkImport', '批量导入') },
            { value: 'manual', label: mailText('mcManualEntry', '后台手工') },
            { value: 'api', label: mailText('mcApiSync', '接口同步') }
        ]
    },
    { field: 'subscribed_at', label: mailText('segFSubAt', '订阅时间'), category: 'custom', kind: 'days' },
    { field: 'last_activity_at', label: mailText('mcLastActive', '最近活跃时间'), category: 'custom', kind: 'days' },

    // 二、系统行为标签：营销邮件投递与互动
    { field: 'event.sent', label: mailText('mcMailSent', '邮件已发送'), category: 'system_mail', kind: 'event' },
    { field: 'event.delivered', label: mailText('mcMailDelivered', '邮件已送达'), category: 'system_mail', kind: 'event' },
    { field: 'event.open', label: mailText('mcMailOpened', '邮件已打开'), category: 'system_mail', kind: 'event' },
    { field: 'event.click', label: mailText('mcMailClicked', '邮件链接已点击'), category: 'system_mail', kind: 'event' },
    { field: 'event.bounce', label: mailText('mcMailReturned', '邮件退信'), category: 'system_mail', kind: 'event' },
    { field: 'event.unsubscribe', label: mailText('mcMailOptOut', '邮件退订'), category: 'system_mail', kind: 'event' },

    // 三、系统行为标签：订单与购买事实（基于联系人 attr.*）
    {
        field: 'attr.order_status', label: mailText('mcLastOrder', '最近订单状态'), category: 'system_order', kind: 'enum',
        options: [
            { value: 'pending', label: mailText('mcOrderPending', '待支付') },
            { value: 'paid', label: mailText('mcOrderPaid', '已支付') },
            { value: 'shipped', label: mailText('mcOrderShipped', '已发货') },
            { value: 'completed', label: mailText('mcOrderDone', '已完成') },
            { value: 'cancelled', label: mailText('mcOrderCancel', '已取消') },
            { value: 'refunded', label: mailText('mcOrderRefunded', '已退款') }
        ]
    },
    { field: 'attr.order_count', label: mailText('mcTotalOrders', '累计下单次数'), category: 'system_order', kind: 'number', placeholder: mailText('mcExampleTwo', '例如 2') },
    { field: 'attr.total_spent', label: mailText('mcTotalSpent', '累计消费金额'), category: 'system_order', kind: 'number', placeholder: mailText('mcExampleAmount', '例如 200') },
    { field: 'attr.country', label: mailText('mcCountryRegion', '国家/地区'), category: 'custom', kind: 'text', placeholder: mailText('mcCountryHint', '例如 CN / US') }
];

export var CONDITION_CATEGORY_LABELS: Record<ConditionFieldDef['category'], string> = {
    custom: mailText('mcCustomGroup', '自定义标签与客户属性'),
    system_mail: mailText('mcEmailGroup', '系统行为标签 · 营销邮件'),
    system_order: mailText('mcOrderGroup', '系统行为标签 · 订单与复购')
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
    contains: mailText('segCmpHas', '包含'),
    not_contains: mailText('segCmpNoHas', '不包含'),
    eq: mailText('segCmpEq', '等于'),
    ne: mailText('segCmpNe', '不等于'),
    in: mailText('segCmpIn', '属于'),
    not_in: mailText('segCmpNotIn', '不属于'),
    gt: mailText('mcGreaterThan', '大于'),
    gte: '≥',
    lt: mailText('mcLessThan', '小于'),
    lte: '≤',
    within_days: mailText('mcLastDays', '近'),
    before_days: mailText('mcEarlierThan', '早于'),
    is_set: mailText('mcHasRecord', '已记录'),
    is_not_set: mailText('mcNoRecord', '未记录')
};

/** summarizeLeaf 把单条条件翻成本地化摘要。 */
export function summarizeLeaf(leaf: ConditionLeaf): string {
    var def = findConditionField(leaf.field);
    var label = def ? def.label : leaf.field;
    if (def && def.kind === 'event') {
        var m = (leaf.value && typeof leaf.value === 'object') ? (leaf.value as Record<string, unknown>) : {};
        var days = Number(m.days || 0);
        var min = Number(m.min || 0);
        return mailText('mcEventCount', '近{days}天{label}≥{count}次', { days, label, count: min });
    }
    if (def && def.kind === 'days') {
        if (leaf.cmp === 'is_set' || leaf.cmp === 'is_not_set') {
            return label + ' ' + (CMP_LABELS[leaf.cmp] || leaf.cmp);
        }
        const days = String(leaf.value || 0);
        return leaf.cmp === 'before_days'
            ? mailText('mcOlder', '{label}超过{days}天', { label, days })
            : mailText('mcRecent', '{label}近{days}天', { label, days });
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
    if (!g.children.length) { return mailText('mcSetRules', '点击配置筛选条件'); }
    var joiner = g.op === 'or' ? mailText('mcJoinOr', '或') : mailText('mcJoinAnd', '且');
    var parts = g.children.map(function (ch) {
        if ('op' in ch) {
            return '(' + summarizeConditionTree(ch) + ')';
        }
        return summarizeLeaf(ch);
    });
    if (parts.length === 1) return parts[0];
    const rules = parts.join(' ' + joiner + ' ');
    return g.op === 'or' ? mailText('mcAnyRules', '任一：{rules}', { rules }) : mailText('mcAllRules', '全部：{rules}', { rules });
}

const LIST_SEPARATOR_RE = /[，、]/g;


export var PARAM_HINT_FALLBACK: Record<string, string> = {
    trigger: mailText('mcTriggerHelp', '流程入口由顶部「触发方式」决定，无需额外参数。'),
    delay: mailText('mcDelayHelp', '设置等待时长，到达时间后自动进入下一步。'),
    email: mailText('mcSendHelp', '选择要发送的营销邮件模板。'),
    tag: mailText('mcTagHelp', '给联系人添加或移除自定义标签（区别于系统自动记录的行为标签）。'),
    filter: mailText('mcFilterHelp', '按自定义标签或系统行为标签（邮件送达/点击、订单状态/次数）分流，支持嵌套条件组。'),
    list_status_branch: mailText('mcStatusHelp', '自动按联系人订阅状态分流到三条分支，无需参数。'),
    ab_test: mailText('mcSplitHelp', '按权重随机分流联系人到不同实验分支，权重总和需为 100%。'),
    webhook: mailText('mcHookHelp', '向外部服务发送 HTTPS POST 回调（内网地址会被拦截）。'),
    end: mailText('mcEndHelp', '该分支到此结束。')
};

export function splitList(raw: string | null | undefined): string[] {
    return (raw || '').replace(LIST_SEPARATOR_RE, ',').split(',')
        .map(function (s) { return s.trim(); })
        .filter(function (s) { return s !== ''; });
}
