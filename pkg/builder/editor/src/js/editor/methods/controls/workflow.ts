// 检查器触发器。未完成的条件与动作只显示本地错误，校验通过再更新预览。
import { createDialog, dialogIndex } from './workflow-dialog.js';
import type { DialogIndex } from './workflow-dialog.ts';
import { get, set } from './base.js';
import type { ControlContext } from './base.ts';
import { paletteItems } from '../../core.js';
import { paletteSpecItems } from '../../catalog.js';
import type { ComponentNode } from '../../contracts.ts';
import type { Trigger as WfTrigger, CondLeaf as WfLeaf, CondGroup as WfGroup, Action as WfAction, WorkflowRule } from '../../contracts.generated.d.ts';
import { wbText, wbFormat } from '../../i18n.js';

/** 工作流在节点上的存放路径。 */
const WF_PATH = 'props.advanced.workflow';

// ---------------- 与后端一致的类型与上限 ----------------

export type { WfTrigger, WfLeaf, WfGroup, WfAction };
export type WfRule = WorkflowRule & { actions: WfAction[] };
export interface Workflow { rules: WfRule[] }

const MAX_RULES = 50;
const MAX_ACTIONS = 10;
const MAX_LEAVES = 20;
const MAX_GROUPS = 5;
const MAX_DEPTH = 3;
const MAX_DELAY = 3600;

const TRIGGERS: Array<[string, string]> = [
    ['click', wbText('wbWid092', '点击时')],
    ['inview', wbText('wbWid093', '滚入视口时')],
    ['load', wbText('wbWid094', '页面加载后')],
    ['delay', wbText('wbWid095', '停留 N 秒后')],
    ['submit', wbText('wbWid096', '表单提交成功后')],
    ['resize', wbText('wbWid097', '视口尺寸变化时')],
];

const ACTIONS: Array<[string, string]> = [
    ['openDialog', wbText('wbFlowOpen', '打开弹窗')],
    ['closeDialog', wbText('wbFlowClose', '关闭弹窗')],
    ['show', wbText('wbWid098', '显示')],
    ['hide', wbText('wbWid099', '隐藏')],
    ['toggle', wbText('wbWid100', '切换显示')],
    ['load', wbText('wbWid101', '加载（显示）')],
    ['addclass', wbText('wbWid102', '添加类名')],
    ['removeclass', wbText('wbWid103', '移除类名')],
    ['scrollto', wbText('wbWid104', '滚动到')],
    ['settext', wbText('wbWid105', '替换文字')],
    ['switchIndex', wbText('wbFlowSwitch', '切换组件项')],
    ['copy', wbText('wbFlowCopy', '复制文本')],
    ['toast', wbText('wbFlowToast', '弹出轻提示')],
    ['goto', wbText('wbWid106', '跳转链接')],
];

const SOURCES: Array<[string, string]> = [
    ['url', wbText('wbWid107', '网址参数')],
    ['field', wbText('wbWid108', '表单字段')],
    ['viewport', wbText('wbWid109', '视口宽度')],
    ['device', wbText('wbWid110', '设备类型')],
    ['time', wbText('wbWid111', '时间')],
];

const OPS: Array<[string, string]> = [
    ['eq', wbText('wbWid112', '等于')],
    ['ne', wbText('wbWid113', '不等于')],
    ['contains', wbText('wbWid114', '包含')],
    ['exists', wbText('wbWid115', '存在')],
    ['in', wbText('wbWid116', '属于其中之一')],
    ['gt', wbText('wbWid117', '大于')],
    ['lt', wbText('wbWid118', '小于')],
    ['gte', wbText('wbWid119', '不小于')],
    ['lte', wbText('wbWid120', '不大于')],
    ['between', wbText('wbWid121', '介于')],
];

const DEVICES: Array<[string, string]> = [['desktop', wbText('wbWid122', '桌面')], ['tablet', wbText('wbWid123', '平板')], ['mobile', wbText('wbWid124', '手机')]];

/** 每种条件来源允许的运算符（与 workflowSourceOps 同表）。 */
const SOURCE_OPS: Record<string, string[]> = {
    url: ['eq', 'ne', 'contains', 'exists', 'in'],
    field: ['eq', 'ne', 'contains', 'exists', 'in', 'gt', 'lt', 'gte', 'lte'],
    viewport: ['eq', 'ne', 'gt', 'lt', 'gte', 'lte', 'between'],
    device: ['eq', 'ne', 'in'],
    time: ['between', 'in', 'eq', 'ne'],
};

/** 动作的目标/取值怎么填（决定面板上显示哪几个框）。 */
const ACTION_NEEDS: Record<string, { target: boolean; value: 'none' | 'text' | 'classes' | 'url' | 'index' }> = {
    openDialog: { target: true, value: 'none' },
    closeDialog: { target: true, value: 'none' },
    show: { target: true, value: 'none' },
    hide: { target: true, value: 'none' },
    toggle: { target: true, value: 'none' },
    load: { target: true, value: 'none' },
    scrollto: { target: true, value: 'none' },
    addclass: { target: true, value: 'classes' },
    removeclass: { target: true, value: 'classes' },
    settext: { target: true, value: 'text' },
    switchIndex: { target: true, value: 'index' },
    copy: { target: false, value: 'text' },
    toast: { target: false, value: 'text' },
    goto: { target: false, value: 'url' },
};

// ---------------- 小工具 ----------------

function clone<T>(value: T): T { return JSON.parse(JSON.stringify(value)) as T; }

function pairLabel(pairs: Array<[string, string]>, value: string): string {
    for (var i = 0; i < pairs.length; i++) { if (pairs[i][0] === value) { return pairs[i][1]; } }
    return value;
}

/** 读当前节点的工作流；没有就造一个空壳（不写入文档，直到作者真的添加规则）。 */
function readWorkflow(ctx: ControlContext): Workflow {
    var raw = get(ctx, WF_PATH) as Workflow | undefined;
    if (!raw || !Array.isArray(raw.rules)) { return { rules: [] }; }
    const workflow = clone(raw);
    for (const rule of workflow.rules) if (!Array.isArray(rule.actions)) rule.actions = [];
    return workflow;
}

/** 同页节点清单：目标下拉的选项来源（含自身 —— 动作打到自身是常见写法）。 */
function documentNodes(ctx: ControlContext): ComponentNode[] {
    var out: ComponentNode[] = [];
    if (!ctx.self || !ctx.self.doc || !Array.isArray(ctx.self.doc.root)) { return out; }
    ctx.self.walk(ctx.self.doc.root, function (n: ComponentNode) { out.push(n); });
    return out;
}

function nodeTitle(node: ComponentNode): string {
    const component = paletteItems.find(p => p.type === node.type)?.label;
    const customName = node.name !== node.type && node.name !== component && node.name !== node.id ? node.name : '';
    const text = customName || node.props?.text || node.props?.title || node.props?.label || node.props?.submitLabel;
    if (typeof text === 'string' && text.trim()) {
        const value = text.trim().replace(/<[^>]*>/g,'').replace(/\s+/g,' ');
        if (value) return value.length > 26 ? value.slice(0, 25) + '…' : value;
    }
    return component || node.id;
}

function nodeLabel(node: ComponentNode): string {
    const name = nodeTitle(node);
    return name === node.id ? name : name + ' · ' + node.id;
}

type Branch = 'actions' | 'otherwise';
function isDialogAction(type: string): boolean {
    return type === 'openDialog' || type === 'closeDialog';
}

// 目录由 Go 契约生成，文字载体还取决于当前节点的模式和实际内容。
function acceptsTarget(node: ComponentNode, action: string): boolean {
    const spec = paletteSpecItems()[node.type];
    if (action === 'switchIndex') return !!spec?.workflowSwitch;
    if (action !== 'settext') return true;
    if (node.children?.length) return false;
    switch (spec?.workflowText) {
        case 'heading': return true;
        case 'plaintext': return node.props?.mode === 'plaintext';
        case 'button': return typeof node.props?.text === 'string' && node.props.text.length > 0;
        default: return false;
    }
}

function actionTargets(nodes: ComponentNode[], dialogs: DialogIndex, rule: WfRule, type: string): ComponentNode[] {
    if (isDialogAction(type)) return dialogs.targets(rule,type);
    return nodes.filter(node => acceptsTarget(node,type));
}

function nodeChoices(nodes: ComponentNode[], keep: string): Array<[string, string]> {
    var out: Array<[string, string]> = [];
    var seen: Record<string, boolean> = {};
    nodes.forEach(function (n) {
        seen[n.id] = true;
        out.push([n.id, nodeLabel(n)]);
    });
    // 目标已被删掉：仍把 id 列出来，作者才看得见「这里有根断线」。
    if (keep && !seen[keep]) { out.push([keep, wbFormat(wbText('wbWid125', '（已删除）{id}'), { id: keep })]); }
    return out;
}

// ---------------- 本地校验（镜像后端，只报人能看懂的话） ----------------

function validateRule(r: WfRule, label: string, nodes: ComponentNode[], dialogs: DialogIndex): string[] {
    var errs: string[] = [];
    var ids: Record<string, boolean> = {};
    nodes.forEach(function (n) { ids[n.id] = true; });
    var trig = r.trigger || { type: '' };
    if (!trig.type) { errs.push(wbFormat(wbText('wbWid126', '{label}：请选择触发方式'), { label: label })); }
    else if (TRIGGERS.every(function (t) { return t[0] !== trig.type; })) { errs.push(wbFormat(wbText('wbWid127', '{label}：触发方式「{type}」不认识'), { label: label, type: trig.type })); }
    if (trig.type === 'click') {
        if (trig.target && !ids[trig.target]) { errs.push(wbFormat(wbText('wbWid128', '{label}：点击目标已不在页面上'), { label: label })); }
    } else if (trig.type === 'inview') {
        var ratio = Number(trig.value);
        if (trig.value == null || trig.value === '' || !isFinite(ratio) || ratio < 0 || ratio > 100) {
            errs.push(wbFormat(wbText('wbWid129', '{label}：可见比例要在 0-100 之间'), { label: label }));
        }
    } else if (trig.type === 'delay') {
        var secs = Number(trig.value);
        if (trig.value == null || trig.value === '' || !isFinite(secs) || secs < 0 || secs > MAX_DELAY) {
            errs.push(wbFormat(wbText('wbWid130', '{label}：停留秒数要在 0-{max} 之间'), { label: label, max: MAX_DELAY }));
        }
    }
    if (!Array.isArray(r.actions) || r.actions.length === 0) { errs.push(wbFormat(wbText('wbWid131', '{label}：至少要有一个动作'), { label: label })); }
    else if (r.actions.length > MAX_ACTIONS) { errs.push(wbFormat(wbText('wbWid132', '{label}：动作最多 {max} 个'), { label: label, max: MAX_ACTIONS })); }
    if (r.otherwise?.length && !r.when) errs.push(wbText('wbFlowNeedIf', '请先添加条件，再设置否则动作。'));
    if ((r.otherwise?.length || 0) > MAX_ACTIONS) errs.push(wbFormat(wbText('wbWid132', '{label}：动作最多 {max} 个'), { label, max: MAX_ACTIONS }));
    for (const branch of ['actions','otherwise'] as const) {
        const prefix = branch === 'otherwise' ? label + ' · ' + wbText('wbFlowElse', '否则') : label;
        (r[branch] || []).forEach(function (a, ai) {
            var at = wbFormat(wbText('wbWid133', '{label} · 动作 {num}'), { label: prefix, num: ai + 1 });
            var need = ACTION_NEEDS[a.type];
            if (!need) { errs.push(wbFormat(wbText('wbWid134', '{at}：动作类型「{type}」不认识'), { at: at, type: a.type })); return; }
            if (need.target) {
                if (a.target && !ids[a.target]) {
                    errs.push(wbFormat(wbText('wbWid136', '{at}：目标组件已不在页面上'), {at}));
                } else if (!a.target || !actionTargets(nodes,dialogs,r,a.type).some(n => n.id === a.target)) {
                    const message = a.type === 'settext' ? wbText('wbFlowNeedText','{at}：请选择标题、纯文本或有文字的按钮') :
                        a.type === 'switchIndex' ? wbText('wbFlowNeedIndex','{at}：请选择可切换项目的组件') :
                        isDialogAction(a.type) ? wbText('wbFlowBadTarget','{at}：请选择可用弹窗') :
                        wbText('wbWid135', '{at}：请选择目标组件');
                    errs.push(wbFormat(message,{at}));
                }
            }
            if (need.value === 'none' && a.value) { errs.push(wbFormat(wbText('wbWid137', '{at}：这个动作不需要填值'), { at: at })); }
            if (need.value === 'text' && !(a.value || '').trim()) {
                errs.push(wbFormat(
                    a.type === 'copy' ? wbText('wbFlowNeedCopy', '{at}：请填写要复制的文本') :
                    a.type === 'toast' ? wbText('wbFlowNeedToast', '{at}：请填写提示文案') :
                    wbText('wbWid138', '{at}：请填写要替换的文字'),
                    { at: at }
                ));
            }
            if (need.value === 'index' && !/^(?:\d{1,3}|next|prev)$/.test((a.value || '').trim())) { errs.push(wbFormat(wbText('wbFlowBadIndex', '{at}：请填写 0~999 的数字或 next / prev'), { at: at })); }
            if (need.value === 'classes' && !(a.value || '').trim()) { errs.push(wbFormat(wbText('wbWid139', '{at}：请填写类名'), { at: at })); }
            if (need.value === 'url') {
                var v = (a.value || '').trim();
                if (!v) { errs.push(wbFormat(wbText('wbWid140', '{at}：请填写跳转地址'), { at: at })); }
                else if (/^(javascript|data|vbscript|file|blob):/i.test(v) || v.slice(0, 2) === '//') { errs.push(wbFormat(wbText('wbWid141', '{at}：只允许 / 开头的站内路径或 http(s) 链接'), { at: at })); }
                else if (v.charAt(0) !== '/' && !/^https?:\/\//i.test(v)) { errs.push(wbFormat(wbText('wbWid141', '{at}：只允许 / 开头的站内路径或 http(s) 链接'), { at: at })); }
            }
        });
    }
    if (r.when) { errs = errs.concat(validateGroup(r.when, wbFormat(wbText('wbWid142', '{label} · 条件'), { label: label }), 1, nodes)); }
    return errs;
}

function validateGroup(g: WfGroup, label: string, depth: number, nodes: ComponentNode[]): string[] {
    var errs: string[] = [];
    if (depth > MAX_DEPTH) { errs.push(wbFormat(wbText('wbWid143', '{label}：条件嵌套最多 {max} 层'), { label: label, max: MAX_DEPTH })); return errs; }
    var leaves = g.leaves || [];
    var groups = g.groups || [];
    if (leaves.length > MAX_LEAVES) { errs.push(wbFormat(wbText('wbWid144', '{label}：条件最多 {max} 条'), { label: label, max: MAX_LEAVES })); }
    if (groups.length > MAX_GROUPS) { errs.push(wbFormat(wbText('wbWid145', '{label}：子条件组最多 {max} 个'), { label: label, max: MAX_GROUPS })); }
    leaves.forEach(function (leaf, i) { errs = errs.concat(validateLeaf(leaf, wbFormat(wbText('wbWid146', '{label} · 第 {num} 条'), { label: label, num: i + 1 }), nodes)); });
    groups.forEach(function (child, i) { errs = errs.concat(validateGroup(child, wbFormat(wbText('wbWid147', '{label} · 组 {num}'), { label: label, num: i + 1 }), depth + 1, nodes)); });
    return errs;
}

function validateLeaf(leaf: WfLeaf, label: string, nodes: ComponentNode[]): string[] {
    var errs: string[] = [];
    var allowed = SOURCE_OPS[leaf.source];
    if (!allowed) { return [wbFormat(wbText('wbWid148', '{label}：条件来源「{source}」不认识'), { label: label, source: leaf.source })]; }
    if (allowed.indexOf(leaf.op) < 0) { errs.push(wbFormat(wbText('wbWid149', '{label}：{source}不支持「{op}」'), { label: label, source: pairLabel(SOURCES, leaf.source), op: pairLabel(OPS, leaf.op) })); }
    if (leaf.source === 'url' || leaf.source === 'field') {
        if (!(leaf.key || '').trim()) { errs.push(wbFormat(wbText('wbWid150', '{label}：请填写参数名'), { label: label })); }
    }
    if (leaf.source === 'time') {
        if (leaf.key === 'weekday') {
            if (!(leaf.value || '').trim()) { errs.push(wbFormat(wbText('wbWid151', '{label}：请填写星期（1-7，逗号分隔）'), { label: label })); }
        } else if (!/^\d{2}:\d{2}\s*-\s*\d{2}:\d{2}$/.test((leaf.value || '').trim())) {
            errs.push(wbFormat(wbText('wbWid152', '{label}：时段要写成 09:00-18:00'), { label: label }));
        }
        return errs;
    }
    if (leaf.op !== 'exists' && !(leaf.value || '').trim()) { errs.push(wbFormat(wbText('wbWid153', '{label}：请填写比较值'), { label: label })); }
    if (leaf.op === 'exists' && (leaf.value || '').trim()) { errs.push(wbFormat(wbText('wbWid154', '{label}：「存在」不需要填值'), { label: label })); }
    if (leaf.op === 'between' && !(leaf.value2 || '').trim()) { errs.push(wbFormat(wbText('wbWid155', '{label}：「介于」需要第二个值'), { label: label })); }
    return errs;
}

function validateWorkflow(w: Workflow, nodes: ComponentNode[], dialogs: DialogIndex): string[] {
    var errs: string[] = [];
    if (w.rules.length > MAX_RULES) { errs.push(wbFormat(wbText('wbWid156', '规则最多 {max} 条'), { max: MAX_RULES })); }
    w.rules.forEach(function (r, i) {
        if (r.disabled) { return; }
        errs = errs.concat(validateRule(r, wbFormat(wbText('wbWid157', '规则 {num}'), { num: i + 1 }), nodes, dialogs));
    });
    return errs;
}

// 展开状态只随当前节点保留，不进入文档或撤销历史。
const expanded = new WeakMap<ComponentNode, number>();

function describe(rule: WfRule, owner: string, nodes: Map<string, ComponentNode>): string {
    const name = (id = '') => {
        const node = nodes.get(id);
        return node ? nodeTitle(node) : id || wbText('wbFlowChoose', '选择目标');
    };
    const trigger = rule.trigger;
    let event = pairLabel(TRIGGERS, trigger.type);
    if (trigger.type === 'click') event = wbFormat(wbText('wbFlowClickOn', '点击「{name}」'), { name: name(trigger.target || owner) });
    if (trigger.type === 'delay') event = wbFormat(wbText('wbFlowWait', '停留 {time} 秒后'), { time: trigger.value || '0' });
    if (trigger.type === 'inview') event = wbFormat(wbText('wbFlowInView', '「{name}」露出 {ratio}% 时'), { name: name(owner), ratio: trigger.value || '0' });
    function condition(group: WfGroup): string {
        const parts = (group.leaves || []).map(l => {
            let source = pairLabel(SOURCES, l.source);
            if (l.source === 'time') source = l.key === 'weekday' ? wbText('wbWid174', '星期几') : wbText('wbWid176', '时段');
            else if (l.key) source += ' ' + l.key;
            const value = l.source === 'device'
                ? (l.value || '').split(',').map(v => pairLabel(DEVICES, v.trim())).join(', ')
                : [l.value,l.value2].filter(Boolean).join(' – ');
            if (l.source === 'device' && l.op === 'eq') return wbFormat(wbText('wbFlowDevice','使用{value}'), {value});
            return wbFormat(wbText('wbFlowCompare','{source}{op}{value}'), {source, op:pairLabel(OPS,l.op), value}).trim();
        });
        parts.push(...(group.groups || []).map(child => '(' + condition(child) + ')'));
        const result = parts.join(' ' + (group.match === 'any' ? wbText('wbFlowOr','或') : wbText('wbFlowAnd','且')) + ' ');
        return group.negate ? wbFormat(wbText('wbFlowNot', '不满足（{text}）'), {text:result}) : result;
    }
    function actions(list: WfAction[]) {
        return list.map(a => {
            const target = name(a.target);
            const value = a.value || '';
            if (a.type === 'settext') return wbFormat(wbText('wbFlowReplace','将「{target}」改为「{value}」'), {target,value});
            if (a.type === 'switchIndex') {
                const idxLabel = value === 'next' ? wbText('wbFlowNextItem', '下一项') : value === 'prev' ? wbText('wbFlowPrevItem', '上一项') : wbFormat(wbText('wbFlowNthItem', '第 {num} 项'), { num: (parseInt(value, 10) || 0) + 1 });
                return wbFormat(wbText('wbFlowSwLine', '将「{target}」切到{item}'), { target, item: idxLabel });
            }
            if (a.type === 'addclass') return wbFormat(wbText('wbFlowAddClass','给「{target}」添加类名 {value}'), {target,value});
            if (a.type === 'removeclass') return wbFormat(wbText('wbFlowDropClass','从「{target}」移除类名 {value}'), {target,value});
            if (a.type === 'goto') return wbFormat(wbText('wbFlowGo','跳转到 {value}'), {value});
            return wbFormat(wbText('wbFlowTarget','{action}「{target}」'), {action:pairLabel(ACTIONS,a.type),target});
        }).join(' → ');
    }
    const lines = [event];
    if (rule.when) lines.push(wbFormat(wbText('wbFlowIfLine','如果 {text}'), {text:condition(rule.when)}));
    const main = actions(rule.actions) || wbText('wbFlowPickAct','请选择动作');
    lines.push(rule.when ? wbFormat(wbText('wbFlowDoLine','则 {text}'), {text:main}) : main);
    if (rule.otherwise?.length) lines.push(wbFormat(wbText('wbFlowElseLine','否则 {text}'), {text:actions(rule.otherwise)}));
    return lines.join('\n');
}

// ---------------- 面板 ----------------

/**
 * workflowPanel 渲染「逻辑」面板：规则卡片列表 + 空态。
 * 所有改动走 save()，本地校验零错误才补丁画布。
 */
export function workflowPanel(ctx: ControlContext): void {
    const nodes = documentNodes(ctx);
    const dialogs = dialogIndex(ctx, nodes);
    const byId = new Map(nodes.map(n => [n.id, n]));
    const openRule = expanded.get(ctx.node) ?? 0;
    let previewOnly = false;
    var root = document.createElement('div');
    root.className = 'wb-wf';
    ctx.panel.appendChild(root);

    var errBox = document.createElement('div');
    errBox.className = 'wb-wf-errors';
    errBox.hidden = true;

    function current(): Workflow { return readWorkflow(ctx); }

    function paintErrors(errs: string[]): void {
        errBox.textContent = '';
        if (!errs.length) { errBox.hidden = true; return; }
        errBox.hidden = false;
        errs.slice(0, 6).forEach(function (msg) {
            var line = document.createElement('div');
            line.className = 'wb-wf-error';
            line.textContent = msg;
            errBox.appendChild(line);
        });
        if (errs.length > 6) {
            var more = document.createElement('div');
            more.className = 'wb-wf-error';
            more.textContent = wbFormat(wbText('wbWid158', '还有 {count} 处问题…'), { count: errs.length - 6 });
            errBox.appendChild(more);
        }
    }

    function updateSummary(w: Workflow) {
        root.querySelectorAll<HTMLElement>('.wb-wf-summary').forEach((summary, i) => {
            if (w.rules[i]) summary.textContent = describe(w.rules[i], ctx.node.id, byId);
        });
    }

    // 文字输入时只预览摘要，完成输入时统一提交。创建弹窗和引用弹窗作为一步历史。

    function save(next: Workflow, structural: boolean, dialog?: ComponentNode): void {
        if (ctx.node.locked || ctx.self.selectedId !== ctx.node.id || ctx.self.findNode(ctx.node.id) !== ctx.node || !root.isConnected) return;
        if (previewOnly) { updateSummary(next); return; }
        if (!dialog && JSON.stringify(next) === JSON.stringify(current())) return;
        ctx.self.snapshot();
        if (dialog) ctx.self.doc.root.push(dialog);
        const list = dialog ? documentNodes(ctx) : nodes;
        const errs = validateWorkflow(next, list, dialog ? dialogIndex(ctx, list) : dialogs);
        set(ctx, WF_PATH, next.rules.length ? next : null);
        ctx.self.renderTree();
        ctx.self.renderUI();
        if (!errs.length) {
            if (dialog) ctx.self.flushCanvas();
            else ctx.self.patchCanvas(ctx.node.id);
        }
        if (structural) {
            if (ctx.self.syncInspector) { ctx.self.syncInspector(); }
        } else {
            paintErrors(errs);
            updateSummary(next);
        }
    }

    function update(fn: (w: Workflow) => void, structural: boolean): void {
        var w = current();
        fn(w);
        save(w, structural);
    }

    // ---------- 控件工厂（只在本面板用） ----------

    function selectRow(label: string, value: string, pairs: Array<[string, string]>,
        onChange: (v: string) => void, extra?: HTMLElement[]): HTMLElement {
        var wrap = document.createElement('div');
        wrap.className = 'wb-field wb-wf-field';
        var cap = document.createElement('label');
        cap.textContent = label;
        wrap.appendChild(cap);
        var sel = document.createElement('select');
        sel.className = 'form-select form-select--compact';
        sel.setAttribute('aria-label', label);
        pairs.forEach(function (pair) {
            var opt = document.createElement('option');
            opt.value = pair[0];
            opt.textContent = pair[1];
            if (pair[0] === value) { opt.selected = true; }
            sel.appendChild(opt);
        });
        sel.addEventListener('change', function () { onChange(sel.value); });
        wrap.appendChild(sel);
        (extra || []).forEach(function (el) { wrap.appendChild(el); });
        return wrap;
    }

    function textRow(label: string, value: string, placeholder: string,
        onChange: (v: string) => void, structural?: boolean): HTMLElement {
        var wrap = document.createElement('div');
        wrap.className = 'wb-field wb-wf-field';
        var cap = document.createElement('label');
        cap.textContent = label;
        wrap.appendChild(cap);
        var input = document.createElement('input');
        input.className = 'form-input form-input--sm';
        input.type = 'text';
        input.setAttribute('aria-label',label);
        input.value = value == null ? '' : String(value);
        if (placeholder) { input.placeholder = placeholder; }
        input.addEventListener('input', () => {
            previewOnly = true;
            try { onChange(input.value.trim()); } finally { previewOnly = false; }
        });
        input.addEventListener('change', function () { onChange(input.value.trim()); });
        wrap.appendChild(input);
        return wrap;
    }

    function checkRow(label: string, checked: boolean, onChange: (v: boolean) => void): HTMLElement {
        var wrap = document.createElement('label');
        wrap.className = 'wb-check-field wb-wf-check';
        var input = document.createElement('input');
        input.type = 'checkbox';
        input.checked = !!checked;
        input.addEventListener('change', function () { onChange(input.checked); });
        wrap.appendChild(input);
        wrap.appendChild(document.createTextNode(label));
        return wrap;
    }

    function rangeRow(label: string, value: number, min: number, max: number, unit: string,
        onChange: (v: number) => void): HTMLElement {
        var wrap = document.createElement('div');
        wrap.className = 'wb-field wb-wf-field';
        var cap = document.createElement('label');
        cap.textContent = label;
        wrap.appendChild(cap);
        var row = document.createElement('div');
        row.className = 'wb-wf-range';
        var range = document.createElement('input');
        range.type = 'range';
        range.setAttribute('aria-label',label);
        range.className = 'wb-range';
        range.min = String(min); range.max = String(max); range.step = '1';
        range.value = String(value);
        var num = document.createElement('input');
        num.className = 'form-input form-input--sm';
        num.type = 'number';
        num.setAttribute('aria-label',label);
        num.min = String(min); num.max = String(max); num.step = '1';
        num.value = String(value);
        var timer: ReturnType<typeof setTimeout> | null = null;
        function flush(delay: number): void {
            if (timer) { clearTimeout(timer); timer = null; }
            timer = setTimeout(function () {
                timer = null;
                var v = Number(num.value === '' ? range.value : num.value);
                if (!isFinite(v)) { return; }
                v = Math.min(max, Math.max(min, Math.round(v)));
                onChange(v);
            }, delay);
        }
        range.addEventListener('input', function () { num.value = range.value; flush(160); });
        range.addEventListener('change', function () { num.value = range.value; flush(0); });
        num.addEventListener('change', function () {
            if (num.value !== '') { range.value = num.value; }
            flush(0);
        });
        row.appendChild(range);
        row.appendChild(num);
        wrap.appendChild(row);
        if (unit) {
            var suf = document.createElement('div');
            suf.className = 'wb-field-hint is-help';
            suf.textContent = unit;
            wrap.appendChild(suf);
        }
        return wrap;
    }

    function iconBtn(text: string, title: string, onClick: () => void): HTMLButtonElement {
        var b = document.createElement('button');
        b.type = 'button';
        b.className = 'wb-btn wb-btn-sm wb-btn-secondary wb-wf-iconbtn';
        b.textContent = text;
        b.title = title;
        b.setAttribute('aria-label', title);
        b.addEventListener('click', onClick);
        return b;
    }

    function addBtn(text: string, onClick: () => void): HTMLButtonElement {
        var b = document.createElement('button');
        b.type = 'button';
        b.className = 'wb-btn wb-btn-sm wb-btn-secondary wb-wf-add';
        b.textContent = text;
        b.addEventListener('click', onClick);
        return b;
    }

    // ---------- 规则卡片各段 ----------

    function triggerSection(rule: WfRule, idx: number): HTMLElement {
        var box = document.createElement('div');
        box.className = 'wb-wf-sec';
        var title = document.createElement('div');
        title.className = 'wb-wf-sec-title';
        title.textContent = wbText('wbWid159', '触发');
        box.appendChild(title);

        box.appendChild(selectRow(wbText('wbFlowEvent', '事件'), rule.trigger.type || 'click', TRIGGERS, function (v) {
            update(function (w) {
                var r = w.rules[idx];
                var next: WfTrigger = { type: v };
                // 换触发方式时清掉别的触发器专属字段：click 的 target/block 留在
                // delay 上会让后端判「delay 不该带 block」，作者看不出为什么红。
                if (v === 'click') {
                    if (r.trigger.target) { next.target = r.trigger.target; }
                    next.block = r.trigger.block ? true : undefined;
                } else if (v === 'inview') {
                    next.value = r.trigger.type === 'inview' ? r.trigger.value : '50';
                } else if (v === 'delay') {
                    next.value = r.trigger.type === 'delay' ? r.trigger.value : '3';
                }
                if (next.block === undefined) { delete next.block; }
                r.trigger = next;
            }, true);
        }));

        if (rule.trigger.type === 'click') {
            var selfChoice: Array<[string, string]> = [['', wbText('wbFlowSelf', '当前组件')]];
            var choices = selfChoice.concat(nodeChoices(nodes.filter(n => n.id !== ctx.node.id), rule.trigger.target || ''));
            box.appendChild(selectRow(wbText('wbFlowClick', '点击谁'), rule.trigger.target || '', choices, function (v) {
                update(function (w) {
                    if (v) { w.rules[idx].trigger.target = v; } else { delete w.rules[idx].trigger.target; }
                }, true);
            }));
            box.appendChild(checkRow(wbText('wbFlowBlock', '阻止默认跳转'), !!rule.trigger.block, function (v) {
                update(function (w) {
                    if (v) { w.rules[idx].trigger.block = true; } else { delete w.rules[idx].trigger.block; }
                }, false);
            }));
        } else if (rule.trigger.type === 'inview') {
            box.appendChild(rangeRow(wbText('wbWid164', '可见比例'), Number(rule.trigger.value || '50') || 0, 0, 100,
                wbText('wbWid165', '元素露出多少（%）算「进入视口」。'), function (v) {
                    update(function (w) { w.rules[idx].trigger.value = String(v); }, false);
                }));
        } else if (rule.trigger.type === 'delay') {
            box.appendChild(rangeRow(wbText('wbWid166', '停留秒数'), Number(rule.trigger.value || '3') || 0, 0, MAX_DELAY,
                wbFormat(wbText('wbWid167', '页面打开后等这么多秒再执行（最多 {max} 秒）。'), { max: MAX_DELAY }), function (v) {
                    update(function (w) { w.rules[idx].trigger.value = String(v); }, false);
                }));
        } else if (rule.trigger.type === 'load') {
            box.appendChild(hintLine(wbText('wbWid168', '页面一加载就执行，适合改初始状态。')));
        } else if (rule.trigger.type === 'submit') {
            box.appendChild(hintLine(wbText('wbWid169', '按提交时的条件判断。异步表单在请求成功后执行，普通表单在提交时执行。')));
        } else if (rule.trigger.type === 'resize') {
            box.appendChild(hintLine(wbText('wbWid170', '视口跨过 768 / 1024 像素时执行，可用于按设备改布局。')));
        }
        return box;
    }

    function hintLine(text: string): HTMLElement {
        var el = document.createElement('div');
        el.className = 'wb-field-hint is-help';
        el.textContent = text;
        return el;
    }

    function leafRow(leaf: WfLeaf, path: number[], depth: number): HTMLElement {
        var row = document.createElement('div');
        row.className = 'wb-wf-cond';

        var opsFor = SOURCE_OPS[leaf.source] || ['eq'];
        var opPairs: Array<[string, string]> = OPS.filter(function (o) { return opsFor.indexOf(o[0]) >= 0; });

        // 时间来源单独一套输入：时段（between）或星期几（in/eq/ne）。
        var isTime = leaf.source === 'time';
        var timeMode = isTime && leaf.key === 'weekday' ? 'weekday' : 'range';

        var head = document.createElement('div');
        head.className = 'wb-wf-cond-head';

        head.appendChild(selectRow(wbText('wbWid171', '来源'), leaf.source || 'url', SOURCES, function (v) {
            mutateLeaf(path, function (l) {
                l.source = v;
                var allowed = SOURCE_OPS[v] || ['eq'];
                if (allowed.indexOf(l.op) < 0) { l.op = allowed[0]; }
                if (v === 'viewport') { delete l.key; l.op = 'gte'; l.value = '768'; delete l.value2; }
                if (v === 'device') { delete l.key; l.op = 'eq'; l.value = 'mobile'; delete l.value2; }
                if (v === 'time') { delete l.key; l.op = 'between'; l.value = '09:00-18:00'; delete l.value2; }
                if (v === 'url' || v === 'field') { l.key = v === 'url' ? 'utm_source' : 'name'; l.op = 'exists'; }
                if (l.op === 'exists') { delete l.value; delete l.value2; }
            }, true);
        }));

        if (isTime) {
            head.appendChild(selectRow(wbText('wbWid172', '判断'), timeMode === 'weekday' ? 'weekday' : 'range',
                [['range', wbText('wbWid173', '一天中的时段')], ['weekday', wbText('wbWid174', '星期几')]], function (v) {
                    mutateLeaf(path, function (l) {
                        if (v === 'weekday') { l.key = 'weekday'; l.op = 'in'; l.value = '1,2,3,4,5'; delete l.value2; }
                        else { delete l.key; l.op = 'between'; l.value = '09:00-18:00'; delete l.value2; }
                    }, true);
                }));
            if (timeMode === 'weekday') {
                head.appendChild(textRow(wbText('wbWid174', '星期几'), leaf.value || '', wbText('wbWid175', '1-7，逗号分隔（1=周一）'), function (v) {
                    mutateLeaf(path, function (l) { l.value = v; }, false);
                }));
            } else {
                head.appendChild(textRow(wbText('wbWid176', '时段'), leaf.value || '', wbText('wbWid177', '09:00-18:00（可跨零点，如 22:00-02:00）'), function (v) {
                    mutateLeaf(path, function (l) { l.value = v; }, false);
                }));
            }
        } else {
            if (leaf.source === 'url' || leaf.source === 'field') {
                const keyRow = textRow(wbText('wbWid178', '参数名'), leaf.key || '', leaf.source === 'field' ? wbText('wbWid179', 'name 属性') : 'utm_source', function (v) {
                    mutateLeaf(path, function (l) { l.key = v; }, false);
                });
                if (leaf.source === 'field') {
                    const formFields: Array<{ name: string; label: string }> = [];
                    const seenNames = new Set<string>();
                    const collectFields = (node: ComponentNode | undefined) => {
                        if (!node || node.type !== 'core.form') return;
                        const list = (node.props?.fields || []) as Array<{ name?: string; label?: string; type?: string }>;
                        for (const f of list) {
                            const n = String(f.name || '').trim();
                            if (!n || f.type === 'heading' || seenNames.has(n)) continue;
                            seenNames.add(n);
                            formFields.push({ name: n, label: String(f.label || n).trim() });
                        }
                    };
                    collectFields(ctx.node);
                    nodes.forEach(collectFields);
                    const keyInput = keyRow.querySelector<HTMLInputElement>('input');
                    if (keyInput && formFields.length) {
                        const listId = 'wb-wf-fields-' + ctx.node.id + '-' + path.join('-');
                        const dl = document.createElement('datalist');
                        dl.id = listId;
                        formFields.forEach(f => {
                            const opt = document.createElement('option');
                            opt.value = f.name;
                            if (f.label !== f.name) opt.label = f.label;
                            dl.appendChild(opt);
                        });
                        keyInput.setAttribute('list', listId);
                        keyRow.appendChild(dl);
                    }
                }
                head.appendChild(keyRow);
            }
            head.appendChild(selectRow(wbText('wbWid180', '比较'), leaf.op || 'eq', opPairs, function (v) {
                mutateLeaf(path, function (l) {
                    l.op = v;
                    if (l.source === 'device' && v !== 'in') l.value = l.value?.split(',')[0] || 'mobile';
                    if (v === 'exists') { delete l.value; delete l.value2; }
                    else if (v === 'between') { if (!l.value) { l.value = '0'; } l.value2 = l.value2 || '100'; }
                    else { delete l.value2; }
                }, true);
            }));
            if (leaf.op !== 'exists') {
                if (leaf.source === 'device' && leaf.op === 'in') {
                    const group = document.createElement('div');
                    group.className = 'wb-wf-devices';
                    const values = (leaf.value || '').split(',').map(v => v.trim());
                    for (const [value,label] of DEVICES) {
                        group.append(checkRow(label, values.includes(value), checked => {
                            mutateLeaf(path, current => {
                                const next = new Set((current.value || '').split(',').map(v => v.trim()).filter(Boolean));
                                if (checked) next.add(value);
                                else next.delete(value);
                                current.value = Array.from(next).join(',');
                            },false);
                        }));
                    }
                    head.append(group);
                } else if (leaf.source === 'device') {
                    head.appendChild(selectRow(wbText('wbWid181', '值'), leaf.value || 'mobile', DEVICES, function (v) {
                        mutateLeaf(path, function (l) { l.value = v; }, false);
                    }));
                } else if (leaf.source === 'viewport') {
                    head.appendChild(textRow(leaf.op === 'between' ? wbText('wbWid183', '从') : wbText('wbWid184', '宽度'), leaf.value || '', wbText('wbWid182', '像素，如 768'), function (v) {
                        mutateLeaf(path, function (l) { l.value = v; }, false);
                    }));
                    if (leaf.op === 'between') {
                        head.appendChild(textRow(wbText('wbWid186', '到'), leaf.value2 || '', wbText('wbWid185', '像素，如 1024'), function (v) {
                            mutateLeaf(path, function (l) { l.value2 = v; }, false);
                        }));
                    }
                } else {
                    head.appendChild(textRow(leaf.op === 'between' ? wbText('wbWid183', '从') : wbText('wbWid181', '值'), leaf.value || '',
                        leaf.source === 'field' ? wbText('wbWid187', '字段值，如 1') : wbText('wbWid188', '值，可用逗号分隔多个'), function (v) {
                            mutateLeaf(path, function (l) { l.value = v; }, false);
                        }));
                    if (leaf.op === 'between') {
                        head.appendChild(textRow(wbText('wbWid186', '到'), leaf.value2 || '', wbText('wbWid181', '值'), function (v) {
                            mutateLeaf(path, function (l) { l.value2 = v; }, false);
                        }));
                    }
                }
            }
        }

        var del = iconBtn('×', wbText('wbWid189', '删除这条条件'), function () { removeLeaf(path); });
        del.classList.add('wb-wf-cond-del');
        row.appendChild(del);
        row.appendChild(head);
        if (depth > 1) { row.classList.add('is-nested'); }
        return row;
    }

    /** mutateLeaf 按索引路径改叶子（path 是 groups/leaves 的下标序列）。 */
    function mutateLeaf(path: number[], fn: (leaf: WfLeaf) => void, structural: boolean): void {
        update(function (w) {
            var owner = groupAt(w.rules[path[0]].when as WfGroup, path);
            if (!owner) { return; }
            var leaf = owner.leaves ? owner.leaves[path[path.length - 1]] : undefined;
            if (!leaf) { return; }
            fn(leaf);
        }, structural);
    }

    /** groupAt 顺路径取条件组：path = [ruleIdx, ...groups indices, leafIdx]。 */
    function groupAt(root: WfGroup, path: number[]): WfGroup | null {
        var cur = root;
        for (var i = 1; i < path.length - 1; i++) {
            var next = (cur.groups || [])[path[i]];
            if (!next) { return null; }
            cur = next;
        }
        return cur;
    }

    function removeLeaf(path: number[]): void {
        update(function (w) {
            var owner = groupAt(w.rules[path[0]].when as WfGroup, path);
            if (!owner || !owner.leaves) { return; }
            owner.leaves.splice(path[path.length - 1], 1);
            const rule = w.rules[path[0]];
            pruneEmptyGroups(rule);
            if (!rule.when && rule.otherwise?.length) {
                // 保留两侧已配置的动作，必须先显式移除否则分支。
                paintErrors([wbText('wbFlowKeepElse', '请先移除否则动作，再删除最后一个条件。')]);
                w.rules[path[0]] = current().rules[path[0]];
            }
        }, true);
    }

    /** pruneEmptyGroups 清掉空条件组；整棵条件树空了就把 when 删掉（= 恒真）。 */
    function pruneEmptyGroups(rule: WfRule): void {
        function clean(g: WfGroup): boolean {
            if (g.groups) {
                g.groups = g.groups.filter(function (child) { return clean(child); });
                if (!g.groups.length) { delete g.groups; }
            }
            return ((g.leaves || []).length > 0) || ((g.groups || []).length > 0);
        }
        if (rule.when && !clean(rule.when)) { delete rule.when; }
    }

    function groupBlock(rule: WfRule, ruleIdx: number, group: WfGroup, path: number[], depth: number): HTMLElement {
        var box = document.createElement('div');
        box.className = 'wb-wf-group';
        if (depth > 1) { box.classList.add('is-nested'); }

        var bar = document.createElement('div');
        bar.className = 'wb-wf-group-bar';
        bar.appendChild(selectRow(wbText('wbWid190', '满足'), (group.match || 'all') === 'any' ? 'any' : 'all',
            [['all', wbText('wbWid191', '全部条件')], ['any', wbText('wbWid192', '任一条件')]], function (v) {
                update(function (w) {
                    var owner = groupAt(w.rules[ruleIdx].when as WfGroup, [ruleIdx].concat(path, [-1]));
                    if (owner) { owner.match = v; }
                }, false);
            }));
        bar.appendChild(checkRow(wbText('wbFlowInvert', '取反'), !!group.negate, function (v) {
            update(function (w) {
                var owner = groupAt(w.rules[ruleIdx].when as WfGroup, [ruleIdx].concat(path, [-1]));
                if (owner) { if (v) { owner.negate = true; } else { delete owner.negate; } }
            }, false);
        }));
        box.appendChild(bar);

        (group.leaves || []).forEach(function (leaf, li) {
            box.appendChild(leafRow(leaf, [ruleIdx as number].concat(path, [li]), depth));
        });

        (group.groups || []).forEach(function (child, gi) {
            box.appendChild(groupBlock(rule, ruleIdx, child, path.concat([gi]), depth + 1));
        });

        var tools = document.createElement('div');
        tools.className = 'wb-inline-btns';
        var leafCap = (group.leaves || []).length >= MAX_LEAVES;
        var addLeaf = addBtn(wbText('wbWid194', '＋ 添加条件'), function () {
            update(function (w) {
                var owner = groupAt(w.rules[ruleIdx].when as WfGroup, [ruleIdx].concat(path, [-1]));
                if (!owner) { return; }
                if (!owner.leaves) { owner.leaves = []; }
                owner.leaves.push({ source: 'url', key: 'utm_source', op: 'exists' });
            }, true);
        });
        addLeaf.disabled = leafCap;
        tools.appendChild(addLeaf);

        var canGroup = depth < MAX_DEPTH && (group.groups || []).length < MAX_GROUPS;
        var addGroup = addBtn(wbText('wbWid195', '＋ 添加条件组'), function () {
            update(function (w) {
                var owner = groupAt(w.rules[ruleIdx].when as WfGroup, [ruleIdx].concat(path, [-1]));
                if (!owner) { return; }
                if (!owner.groups) { owner.groups = []; }
                owner.groups.push({ match: 'all', leaves: [{ source: 'url', key: 'utm_source', op: 'exists' }] });
            }, true);
        });
        addGroup.disabled = !canGroup;
        if (!canGroup) { addGroup.title = depth >= MAX_DEPTH ? wbFormat(wbText('wbWid196', '条件嵌套最多 {max} 层'), { max: MAX_DEPTH }) : wbFormat(wbText('wbWid197', '一层里最多 {max} 个条件组'), { max: MAX_GROUPS }); }
        tools.appendChild(addGroup);
        box.appendChild(tools);
        return box;
    }

    function conditionsSection(rule: WfRule, idx: number): HTMLElement {
        if (!rule.when) return addBtn(wbText('wbFlowAddIf', '＋ 加条件'), () => {
            update(w => {
                w.rules[idx].when = { match:'all', leaves:[{ source:'device', op:'eq', value:'mobile' }] };
            }, true);
        });
        const box = document.createElement('details');
        box.className = 'wb-wf-sec wb-wf-details';
        box.open = true;
        const title = document.createElement('summary');
        title.className = 'wb-wf-sec-title';
        title.textContent = wbText('wbFlowIf','如果');
        box.append(title, groupBlock(rule, idx, rule.when, [], 1));
        return box;
    }

    function navigate(node: ComponentNode, tab: 'content' | 'logic', text: string): HTMLButtonElement {
        const jump = addBtn(text, () => {
            ctx.self.tab = tab;
            ctx.self.select(node.id);
        });
        jump.classList.add('wb-wf-jump');
        jump.dataset.node = node.id;
        jump.title = nodeLabel(node);
        return jump;
    }

    function dialogContents(dialog: ComponentNode): HTMLElement {
        const box = document.createElement('div');
        box.className = 'wb-wf-links';
        box.append(navigate(dialog, 'content', wbText('wbFlowEdit', '编辑弹窗')));
        // 仅展示实际子节点。继续编辑按钮时切换当前选择，不把子规则递归展开。
        const children: ComponentNode[] = [];
        ctx.self.walk(dialog.children || [], node => {
            if (node.type !== 'core.container') children.push(node);
        });
        if (!children.length && dialog.props?.content) box.append(hintLine(String(dialog.props.content)));
        const more = document.createElement('details');
        const summary = document.createElement('summary');
        summary.textContent = wbText('wbFlowMore', '更多内容');
        more.append(summary);
        children.forEach((node, i) => {
            const isButton = node.type === 'core.button';
            const text = wbFormat(isButton ? wbText('wbFlowNext','{name} · 触发器 →') : wbText('wbFlowBody','编辑 · {name}'), {name:nodeTitle(node)});
            (i < 4 ? box : more).append(navigate(node,isButton ? 'logic' : 'content',text));
        });
        if (children.length > 4) box.append(more);
        return box;
    }

    function attachDialog(idx?: number, branch: Branch = 'actions', ai = 0) {
        if (ctx.node.locked) return;
        const next = current();
        const dialog = createDialog(ctx);
        const action = {type:'openDialog', target:dialog.id};
        if (idx === undefined) {
            if (next.rules.length >= MAX_RULES) return;
            expanded.set(ctx.node, next.rules.length);
            next.rules.push({trigger:{type:'click',block:true},actions:[action]});
        } else {
            const rule = next.rules[idx];
            if (!rule[branch]?.[ai]) return;
            rule[branch][ai] = action;
            if (rule.trigger.type === 'click') rule.trigger.block = true;
        }
        save(next,true,dialog);
    }

    function actionRow(rule: WfRule, idx: number, branch: Branch, action: WfAction, ai: number): HTMLElement {
        const row = document.createElement('div');
        row.className = 'wb-wf-act';
        const need = ACTION_NEEDS[action.type] || ACTION_NEEDS.show;
        const mutate = (edit: (list: WfAction[], rule: WfRule) => void, structural = true) => {
            update(w => {
                const rule = w.rules[idx];
                const list = rule[branch];
                if (!list) return;
                edit(list, rule);
                if (branch === 'otherwise' && !list.length) delete rule.otherwise;
            }, structural);
        };
        const tools = document.createElement('div');
        tools.className = 'wb-wf-action-tools';
        const number = document.createElement('span');
        number.textContent = wbFormat(wbText('wbFlowStep','第 {num} 步'), {num:ai+1});
        tools.append(number);
        if ((rule[branch]?.length || 0) > 1) {
            for (const direction of [-1, 1]) {
                const move = iconBtn(direction < 0 ? '↑' : '↓', direction < 0 ? wbText('wbWid215','上移') : wbText('wbWid216','下移'), () => {
                    mutate(list => list.splice(ai + direction, 0, list.splice(ai,1)[0]));
                });
                move.disabled = ai + direction < 0 || ai + direction >= rule[branch]!.length;
                tools.append(move);
            }
        }
        tools.append(iconBtn('×', wbText('wbWid209','删除这个动作'), () => mutate(list => list.splice(ai,1))));
        row.append(tools);
        row.append(selectRow(wbText('wbWid202', '动作'), action.type, ACTIONS, type => {
            mutate((list, rule) => {
                const old = list[ai];
                const next: WfAction = {type};
                if (old.id) next.id = old.id;
                if (ACTION_NEEDS[type].target) {
                    const choices = actionTargets(nodes,dialogs,rule,type);
                    // 关闭动作把默认的「自身」解析为所在弹窗。其它显式选择只沿用相容的目标。
                    const target = choices.find(n => n.id === old.target) ||
                        (type === 'closeDialog' && (!old.target || old.target === ctx.node.id) ? dialogs.enclosing :
                            !old.target ? choices.find(n => n.id === ctx.node.id) : undefined);
                    if (target && choices.includes(target)) next.target = target.id;
                }
                if (isDialogAction(type) && rule.trigger.type === 'click') rule.trigger.block = true;
                if (type === 'goto') next.value = old.value && /^(\/|https?:)/i.test(old.value) ? old.value : '/';
                if (type === 'settext') next.value = old.value || wbText('wbFlowDefTxt', '已更新');
                if (type === 'copy') next.value = old.value || '';
                if (type === 'toast') next.value = old.value || wbText('wbFlowDefToast', '已复制');
                if (type === 'switchIndex') next.value = old.value && /^(?:\d{1,3}|next|prev)$/.test(old.value) ? old.value : 'next';
                if (ACTION_NEEDS[type].value === 'classes') next.value = 'is-open';
                list[ai] = next;
            });
        }));
        if (need.target) {
            const dialog = isDialogAction(action.type);
            const candidates = actionTargets(nodes,dialogs,rule,action.type);
            const target = candidates.find(n => n.id === action.target)?.id || '';
            const choices = nodeChoices(candidates, '');
            if (!target) choices.unshift(['',wbText('wbFlowChoose','选择目标')]);
            row.append(selectRow(wbText('wbWid203', '目标'), target, choices, value => {
                mutate(list => { list[ai].target = value; },dialog);
            }));
            if (action.type === 'openDialog') {
                const target = byId.get(action.target || '');
                if (target?.type === 'core.dialog') row.append(dialogContents(target));
                else row.append(addBtn(wbText('wbFlowCreate','＋ 新建弹窗'), () => attachDialog(idx,branch,ai)));
            }
        }
        if (need.value !== 'none') {
            const label = need.value === 'url' ? wbText('wbWid204', '跳转地址') :
                action.type === 'copy' ? wbText('wbFlowCopyLbl', '复制内容') :
                action.type === 'toast' ? wbText('wbFlowToastLbl', '提示文案') :
                need.value === 'text' ? wbText('wbWid205', '替换成') :
                need.value === 'index' ? wbText('wbFlowIdxLbl', '切换目标项') : wbText('wbWid206', '类名');
            const placeholder = need.value === 'url' ? wbText('wbWid303', '/new-path 或 https://…') :
                action.type === 'copy' ? wbText('wbFlowCopyPh', '如 #FF5C8A 或邮箱地址') :
                action.type === 'toast' ? wbText('wbFlowToastPh', '如 已复制到剪贴板') :
                need.value === 'text' ? wbText('wbWid207', '要显示的文字') :
                need.value === 'index' ? wbText('wbFlowIndexPh', 'next / prev 或 0 起索引') : wbText('wbWid208', '类名，空格分隔多个');
            if (need.value === 'index') {
                const idxPairs: Array<[string, string]> = [
                    ['next', wbText('wbFlowNextItem', '下一项')],
                    ['prev', wbText('wbFlowPrevItem', '上一项')],
                    ['0', wbFormat(wbText('wbFlowNthItem', '第 {num} 项'), { num: 1 })],
                    ['1', wbFormat(wbText('wbFlowNthItem', '第 {num} 项'), { num: 2 })],
                    ['2', wbFormat(wbText('wbFlowNthItem', '第 {num} 项'), { num: 3 })],
                    ['3', wbFormat(wbText('wbFlowNthItem', '第 {num} 项'), { num: 4 })],
                ];
                const curVal = action.value || 'next';
                if (!idxPairs.some(([v]) => v === curVal)) {
                    idxPairs.push([curVal, wbFormat(wbText('wbFlowNthItem', '第 {num} 项'), { num: (parseInt(curVal, 10) || 0) + 1 })]);
                }
                row.append(selectRow(label, curVal, idxPairs, value => {
                    mutate(list => { list[ai].value = value; }, false);
                }));
            } else {
                row.append(textRow(label, action.value || '', placeholder, value => {
                    mutate(list => {
                        if (value) list[ai].value = value;
                        else delete list[ai].value;
                    }, false);
                }));
            }
        }
        return row;
    }

    function actionsSection(rule: WfRule, idx: number, branch: Branch): HTMLElement {
        const box = document.createElement('div');
        box.className = 'wb-wf-sec';
        box.dataset.branch = branch;
        const otherwise = branch === 'otherwise';
        const list = rule[branch] || [];
        if (list.length || !otherwise) {
            const title = document.createElement('div');
            title.className = 'wb-wf-sec-title';
            title.textContent = otherwise ? wbText('wbFlowElse','否则') : rule.when ? wbText('wbFlowThen','成立时') : wbText('wbFlowDo','执行');
            box.append(title);
        }
        list.forEach((a, i) => box.append(actionRow(rule, idx, branch, a, i)));
        const add = addBtn(otherwise && !list.length ? wbText('wbFlowAddElse','＋ 加否则') : wbText('wbWid211','＋ 添加动作'), () => {
            update(w => {
                const r = w.rules[idx];
                if (otherwise && !r.when) return;
                (r[branch] ??= []).push({ type:'show',target:ctx.node.id });
            }, true);
        });
        add.disabled = list.length >= MAX_ACTIONS;
        if (add.disabled) add.title = wbFormat(wbText('wbFlowLimit','每个分支最多 {max} 个动作'), {max:MAX_ACTIONS});
        box.append(add);
        return box;
    }

    function ruleCard(rule: WfRule, idx: number, total: number): HTMLElement {
        var card = document.createElement('div');
        card.className = 'wb-wf-rule' + (rule.disabled ? ' is-disabled' : '');

        var head = document.createElement('div');
        head.className = 'wb-wf-rule-head';
        var titleEl = document.createElement('span');
        titleEl.className = 'wb-wf-rule-title';
        titleEl.textContent = wbFormat(wbText('wbWid157', '规则 {num}'), { num: idx + 1 });
        head.appendChild(titleEl);

        var tools = document.createElement('div');
        tools.className = 'wb-wf-rule-tools';

        var enable = document.createElement('label');
        enable.className = 'wb-wf-switch checkbox';
        var enableInput = document.createElement('input');
        enableInput.type = 'checkbox';
        enableInput.checked = !rule.disabled;
        enableInput.addEventListener('change', function () {
            update(function (w) {
                if (enableInput.checked) { delete w.rules[idx].disabled; } else { w.rules[idx].disabled = true; }
            }, true);
        });
        enable.appendChild(enableInput);
        var enableText = document.createElement('span');
        enableText.textContent = rule.disabled ? wbText('wbWid213', '已停用') : wbText('wbWid214', '启用');
        enable.appendChild(enableText);
        tools.appendChild(enable);

        var up = iconBtn('↑', wbText('wbWid215', '上移'), function () {
            update(function (w) {
                if (idx === 0) { return; }
                var moved = w.rules.splice(idx, 1)[0];
                w.rules.splice(idx - 1, 0, moved);
                expanded.set(ctx.node,idx-1);
            }, true);
        });
        up.disabled = idx === 0;
        tools.appendChild(up);
        var down = iconBtn('↓', wbText('wbWid216', '下移'), function () {
            update(function (w) {
                if (idx >= total - 1) { return; }
                var moved = w.rules.splice(idx, 1)[0];
                w.rules.splice(idx + 1, 0, moved);
                expanded.set(ctx.node,idx+1);
            }, true);
        });
        down.disabled = idx >= total - 1;
        tools.appendChild(down);

        // 删除二次确认：第一次点变红「确认删除」，3 秒内再点才真的删。
        var del = iconBtn(wbText('wbWid217', '删除'), wbText('wbWid218', '删除这条规则'), function () {
            if (del.dataset.armed !== '1') {
                del.dataset.armed = '1';
                del.classList.add('is-armed');
                del.textContent = wbText('wbWid219', '确认删除');
                setTimeout(function () {
                    if (!del.dataset.armed) { return; }
                    del.dataset.armed = '';
                    del.classList.remove('is-armed');
                    del.textContent = wbText('wbWid217', '删除');
                }, 3000);
                return;
            }
            expanded.set(ctx.node,Math.max(0,idx-1));
            update(function (w) { w.rules.splice(idx, 1); }, true);
        });
        tools.appendChild(del);
        head.appendChild(tools);
        card.appendChild(head);

        const body = document.createElement('details');
        body.className = 'wb-wf-body';
        body.open = Math.min(openRule,total-1) === idx;
        const summary = document.createElement('summary');
        summary.className = 'wb-wf-summary';
        summary.textContent = describe(rule,ctx.node.id,byId);
        body.addEventListener('toggle', () => {
            if (!body.isConnected) return;
            if (body.open) expanded.set(ctx.node,idx);
            else if (expanded.get(ctx.node) === idx) expanded.set(ctx.node,-1);
        });
        body.append(summary,triggerSection(rule,idx),conditionsSection(rule,idx),actionsSection(rule,idx,'actions'));
        if (rule.when || rule.otherwise?.length) body.append(actionsSection(rule,idx,'otherwise'));
        card.append(body);

        var foot = document.createElement('div');
        foot.className = 'wb-wf-rule-foot';
        foot.appendChild(checkRow(wbText('wbWid220', '只执行一次'), !!rule.once, function (v) {
            update(function (w) {
                if (v) { w.rules[idx].once = true; } else { delete w.rules[idx].once; }
            }, false);
        }));
        body.append(foot);
        return card;
    }

    // ---------- 组装 ----------

    var wf = current();

    var head = document.createElement('div');
    head.className = 'wb-wf-head';
    var count = document.createElement('span');
    count.className = 'wb-wf-count';
    count.textContent = wf.rules.length ? wbFormat(wbText('wbWid221', '{count} 条规则'), { count: wf.rules.length }) : wbText('wbWid222', '还没有规则');
    head.appendChild(count);
    var addRule = addBtn(wbText('wbWid223', '＋ 添加规则'), function () {
        update(function (w) {
            expanded.set(ctx.node,w.rules.length);
            w.rules.push({
                trigger: { type: 'click' },
                actions: [{ type: 'show', target: ctx.node.id }],
            });
        }, true);
    });
    if (wf.rules.length >= MAX_RULES) {
        addRule.disabled = true;
        addRule.title = wbFormat(wbText('wbWid224', '最多 {max} 条规则'), { max: MAX_RULES });
    }
    head.appendChild(addRule);
    root.append(head,errBox);
    if (dialogs.sources.length) {
        const upstream = document.createElement('div');
        upstream.className = 'wb-wf-links';
        for (const node of dialogs.sources) upstream.append(navigate(node,'logic',wbFormat(wbText('wbFlowOrigin','← 来自 {name}'),{name:nodeTitle(node)})));
        root.append(upstream);
    }
    if (ctx.node.type === 'core.button') {
        const quick = addBtn(wbText('wbFlowQuick','＋ 点击打开新弹窗'), () => attachDialog());
        quick.classList.add('wb-wf-quick');
        quick.disabled = wf.rules.length >= MAX_RULES;
        root.append(quick);
    }
    if (!wf.rules.length) {
        root.append(hintLine(wbText('wbFlowStart','先选触发事件，再添加动作。需要分支时可加条件。')));
    } else {
        const list = document.createElement('div');
        list.className = 'wb-wf-list';
        wf.rules.forEach((rule, i) => list.append(ruleCard(rule, i, wf.rules.length)));
        root.append(list);
    }

    paintErrors(validateWorkflow(wf, nodes, dialogs));
}
