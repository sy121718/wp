// editor/methods/controls/workflow.ts — 检查器「逻辑」面板：节点级条件工作流。
//
// 数据形状严格对齐 pkg/builder/core/workflow.go：
//   props.advanced.workflow = { rules: [ { trigger, when?, actions, once?, disabled? } ] }
// 面板只写这一个路径，其余字段（视觉、交互）不碰。
//
// 两个刻意的取舍：
// 1) 不用 JSON 文本框。规则是「条件 → 动作」的结构，作者要在下拉里选组件、
//    在滑条上拖秒数，文本域把校验和可发现性一起丢掉。
// 2) 每次改动都先算本地错误，只有零错误才 patchCanvas。画布补丁走
//    fetchPreview，编译失败会整页重载成错误页 —— 作者正在拼一条半成品规则时
//    不该被自己的画布踹出去。错误挂在面板顶部，改完立刻消失。
import { get, set } from './base.js';
import type { ControlContext } from './base.ts';
import { paletteItems } from '../../core.js';
import type { ComponentNode } from '../../contracts.ts';
import { wbText, wbFormat } from '../../i18n.js';

/** 工作流在节点上的存放路径。 */
const WF_PATH = 'props.advanced.workflow';

// ---------------- 与后端一致的类型与上限 ----------------

export interface WfTrigger { type: string; target?: string; value?: string; block?: boolean }
export interface WfLeaf { source: string; key?: string; op: string; value?: string; value2?: string }
export interface WfGroup { match?: string; negate?: boolean; leaves?: WfLeaf[]; groups?: WfGroup[] }
export interface WfAction { type: string; target?: string; value?: string }
export interface WfRule {
    trigger: WfTrigger; when?: WfGroup; actions: WfAction[]; once?: boolean; disabled?: boolean;
}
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
    ['show', wbText('wbWid098', '显示')],
    ['hide', wbText('wbWid099', '隐藏')],
    ['toggle', wbText('wbWid100', '切换显示')],
    ['load', wbText('wbWid101', '加载（显示）')],
    ['addclass', wbText('wbWid102', '添加类名')],
    ['removeclass', wbText('wbWid103', '移除类名')],
    ['scrollto', wbText('wbWid104', '滚动到')],
    ['settext', wbText('wbWid105', '替换文字')],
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
const ACTION_NEEDS: Record<string, { target: boolean; value: 'none' | 'text' | 'classes' | 'url' }> = {
    show: { target: true, value: 'none' },
    hide: { target: true, value: 'none' },
    toggle: { target: true, value: 'none' },
    load: { target: true, value: 'none' },
    scrollto: { target: true, value: 'none' },
    addclass: { target: true, value: 'classes' },
    removeclass: { target: true, value: 'classes' },
    settext: { target: true, value: 'text' },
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
    return clone(raw);
}

/** 同页节点清单：目标下拉的选项来源（含自身 —— 动作打到自身是常见写法）。 */
function documentNodes(ctx: ControlContext): ComponentNode[] {
    var out: ComponentNode[] = [];
    if (!ctx.self || !ctx.self.doc || !Array.isArray(ctx.self.doc.root)) { return out; }
    ctx.self.walk(ctx.self.doc.root, function (n: ComponentNode) { out.push(n); });
    return out;
}

/** 节点显示名：组件中文名 · id（id 是作者唯一能对上画布的东西）。 */
function nodeLabel(node: ComponentNode): string {
    for (var i = 0; i < paletteItems.length; i++) {
        if (paletteItems[i].type === node.type) { return paletteItems[i].label + ' · ' + node.id; }
    }
    return node.type + ' · ' + node.id;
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

function validateRule(r: WfRule, label: string, nodes: ComponentNode[]): string[] {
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
    (r.actions || []).forEach(function (a, ai) {
        var at = wbFormat(wbText('wbWid133', '{label} · 动作 {num}'), { label: label, num: ai + 1 });
        var need = ACTION_NEEDS[a.type];
        if (!need) { errs.push(wbFormat(wbText('wbWid134', '{at}：动作类型「{type}」不认识'), { at: at, type: a.type })); return; }
        if (need.target) {
            if (!a.target) { errs.push(wbFormat(wbText('wbWid135', '{at}：请选择目标组件'), { at: at })); }
            else if (!ids[a.target]) { errs.push(wbFormat(wbText('wbWid136', '{at}：目标组件已不在页面上'), { at: at })); }
        }
        if (need.value === 'none' && a.value) { errs.push(wbFormat(wbText('wbWid137', '{at}：这个动作不需要填值'), { at: at })); }
        if (need.value === 'text' && !(a.value || '').trim()) { errs.push(wbFormat(wbText('wbWid138', '{at}：请填写要替换的文字'), { at: at })); }
        if (need.value === 'classes' && !(a.value || '').trim()) { errs.push(wbFormat(wbText('wbWid139', '{at}：请填写类名'), { at: at })); }
        if (need.value === 'url') {
            var v = (a.value || '').trim();
            if (!v) { errs.push(wbFormat(wbText('wbWid140', '{at}：请填写跳转地址'), { at: at })); }
            else if (/^(javascript|data|vbscript|file|blob):/i.test(v) || v.slice(0, 2) === '//') { errs.push(wbFormat(wbText('wbWid141', '{at}：只允许 / 开头的站内路径或 http(s) 链接'), { at: at })); }
            else if (v.charAt(0) !== '/' && !/^https?:\/\//i.test(v)) { errs.push(wbFormat(wbText('wbWid141', '{at}：只允许 / 开头的站内路径或 http(s) 链接'), { at: at })); }
        }
    });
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

function validateWorkflow(w: Workflow, nodes: ComponentNode[]): string[] {
    var errs: string[] = [];
    if (w.rules.length > MAX_RULES) { errs.push(wbFormat(wbText('wbWid156', '规则最多 {max} 条'), { max: MAX_RULES })); }
    w.rules.forEach(function (r, i) {
        if (r.disabled) { return; }
        errs = errs.concat(validateRule(r, wbFormat(wbText('wbWid157', '规则 {num}'), { num: i + 1 }), nodes));
    });
    return errs;
}

// ---------------- 面板 ----------------

/**
 * workflowPanel 渲染「逻辑」面板：规则卡片列表 + 空态。
 * 所有改动走 save()，本地校验零错误才补丁画布。
 */
export function workflowPanel(ctx: ControlContext): void {
    var nodes = documentNodes(ctx);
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

    // save：结构性改动（增删、换类型）重建检查器；纯值改动只就地刷新错误条。
    function save(next: Workflow, structural: boolean): void {
        if (ctx.node.locked) { return; }
        var errs = validateWorkflow(next, nodes);
        ctx.self.snapshot();
        set(ctx, WF_PATH, next.rules.length ? next : null);
        ctx.self.renderTree();
        ctx.self.renderUI();
        if (!errs.length) { ctx.self.patchCanvas(ctx.node.id); }
        if (structural) {
            if (ctx.self.syncInspector) { ctx.self.syncInspector(); }
        } else {
            paintErrors(errs);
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
        input.type = 'text';
        input.value = value == null ? '' : String(value);
        if (placeholder) { input.placeholder = placeholder; }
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
        range.className = 'wb-range';
        range.min = String(min); range.max = String(max); range.step = '1';
        range.value = String(value);
        var num = document.createElement('input');
        num.type = 'number';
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

        box.appendChild(selectRow(wbText('wbWid160', '什么时候'), rule.trigger.type || 'click', TRIGGERS, function (v) {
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
            var selfChoice: Array<[string, string]> = [['', wbText('wbWid161', '（触发元素自身）')]];
            var choices = selfChoice.concat(nodeChoices(nodes, rule.trigger.target || ''));
            box.appendChild(selectRow(wbText('wbWid162', '点击哪个目标'), rule.trigger.target || '', choices, function (v) {
                update(function (w) {
                    if (v) { w.rules[idx].trigger.target = v; } else { delete w.rules[idx].trigger.target; }
                }, true);
            }));
            box.appendChild(checkRow(wbText('wbWid163', '拦截链接跳转（不跟着 href 走）'), !!rule.trigger.block, function (v) {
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
                if (v === 'viewport') { delete l.key; }
                if (v === 'device') { delete l.key; l.value = 'mobile'; delete l.value2; }
                if (v === 'time') { delete l.key; l.op = 'between'; l.value = '09:00-18:00'; delete l.value2; }
                if (v === 'url' || v === 'field') { if (!l.key) { l.key = 'utm_source'; } }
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
                head.appendChild(textRow(wbText('wbWid178', '参数名'), leaf.key || '', leaf.source === 'field' ? wbText('wbWid179', 'name 属性') : 'utm_source', function (v) {
                    mutateLeaf(path, function (l) { l.key = v; }, false);
                }));
            }
            head.appendChild(selectRow(wbText('wbWid180', '比较'), leaf.op || 'eq', opPairs, function (v) {
                mutateLeaf(path, function (l) {
                    l.op = v;
                    if (v === 'exists') { delete l.value; delete l.value2; }
                    else if (v === 'between') { if (!l.value) { l.value = '0'; } l.value2 = l.value2 || '100'; }
                    else { delete l.value2; }
                }, true);
            }));
            if (leaf.op !== 'exists') {
                if (leaf.source === 'device') {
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
        head.appendChild(del);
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
            pruneEmptyGroups(w.rules[path[0]]);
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
        bar.appendChild(checkRow(wbText('wbWid193', '取反（全部不满足时才算成立）'), !!group.negate, function (v) {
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
        var box = document.createElement('div');
        box.className = 'wb-wf-sec';
        var det = document.createElement('details');
        det.className = 'wb-wf-details';
        det.open = true;
        var summary = document.createElement('summary');
        summary.className = 'wb-wf-sec-title';
        summary.textContent = rule.when ? wbText('wbWid198', '条件（满足才执行）') : wbText('wbWid199', '条件（未设置 = 一定执行）');
        det.appendChild(summary);
        if (!rule.when) {
            det.appendChild(hintLine(wbText('wbWid200', '不设条件时，触发一到就执行。')));
            det.appendChild(addBtn(wbText('wbWid201', '＋ 添加第一条条件（设置条件）'), function () {
                update(function (w) {
                    var r = w.rules[idx];
                    if (!r.when) { r.when = { match: 'all', leaves: [] }; }
                    if (!r.when.leaves) { r.when.leaves = []; }
                    r.when.leaves.push({ source: 'url', key: 'utm_source', op: 'exists' });
                }, true);
            }));
        } else {
            var wrap = document.createElement('div');
            wrap.appendChild(groupBlock(rule, idx, rule.when, [], 1));
            det.appendChild(wrap);
        }
        box.appendChild(det);
        return box;
    }

    function actionRow(rule: WfRule, ruleIdx: number, action: WfAction, ai: number): HTMLElement {
        var row = document.createElement('div');
        row.className = 'wb-wf-act';
        var need = ACTION_NEEDS[action.type] || ACTION_NEEDS.show;

        row.appendChild(selectRow(wbText('wbWid202', '动作'), action.type || 'show', ACTIONS, function (v) {
            update(function (w) {
                var a = w.rules[ruleIdx].actions[ai];
                var next: WfAction = { type: v };
                var n = ACTION_NEEDS[v];
                if (n.target) { next.target = a.target || ctx.node.id; }
                if (n.value === 'url') { next.value = (a.value && /^[\/]|^https?:/i.test(a.value)) ? a.value : '/'; }
                else if (n.value === 'text') { next.value = ''; }
                else if (n.value === 'classes') { next.value = 'is-open'; }
                w.rules[ruleIdx].actions[ai] = next;
            }, true);
        }));

        var targetChoices = nodeChoices(nodes, action.target || '');
        if (need.target) {
            row.appendChild(selectRow(wbText('wbWid203', '目标'), action.target || '', targetChoices, function (v) {
                update(function (w) { w.rules[ruleIdx].actions[ai].target = v; }, false);
            }));
        }
        if (need.value !== 'none') {
            var label = need.value === 'url' ? wbText('wbWid204', '跳转地址') : need.value === 'text' ? wbText('wbWid205', '替换成') : wbText('wbWid206', '类名');
            var placeholder = need.value === 'url' ? wbText('wbWid303', '/new-path 或 https://…') : need.value === 'text' ? wbText('wbWid207', '要显示的文字') : wbText('wbWid208', '类名，空格分隔多个');
            row.appendChild(textRow(label, action.value || '', placeholder, function (v) {
                update(function (w) {
                    if (v) { w.rules[ruleIdx].actions[ai].value = v; } else { delete w.rules[ruleIdx].actions[ai].value; }
                }, false);
            }));
        }

        var del = iconBtn('×', wbText('wbWid209', '删除这个动作'), function () {
            update(function (w) { w.rules[ruleIdx].actions.splice(ai, 1); }, true);
        });
        row.appendChild(del);
        return row;
    }

    function actionsSection(rule: WfRule, idx: number): HTMLElement {
        var box = document.createElement('div');
        box.className = 'wb-wf-sec';
        var title = document.createElement('div');
        title.className = 'wb-wf-sec-title';
        title.textContent = wbText('wbWid210', '动作（按顺序执行）');
        box.appendChild(title);
        (rule.actions || []).forEach(function (action, ai) {
            box.appendChild(actionRow(rule, idx, action, ai));
        });
        var add = addBtn(wbText('wbWid211', '＋ 添加动作'), function () {
            update(function (w) {
                if (!w.rules[idx].actions) { w.rules[idx].actions = []; }
                w.rules[idx].actions.push({ type: 'show', target: ctx.node.id });
            }, true);
        });
        if ((rule.actions || []).length >= MAX_ACTIONS) {
            add.disabled = true;
            add.title = wbFormat(wbText('wbWid212', '一条规则最多 {max} 个动作'), { max: MAX_ACTIONS });
        }
        box.appendChild(add);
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
        enable.className = 'wb-wf-switch';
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
            }, true);
        });
        up.disabled = idx === 0;
        tools.appendChild(up);
        var down = iconBtn('↓', wbText('wbWid216', '下移'), function () {
            update(function (w) {
                if (idx >= total - 1) { return; }
                var moved = w.rules.splice(idx, 1)[0];
                w.rules.splice(idx + 1, 0, moved);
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
            update(function (w) { w.rules.splice(idx, 1); }, true);
        });
        tools.appendChild(del);
        head.appendChild(tools);
        card.appendChild(head);

        card.appendChild(triggerSection(rule, idx));
        card.appendChild(conditionsSection(rule, idx));
        card.appendChild(actionsSection(rule, idx));

        var foot = document.createElement('div');
        foot.className = 'wb-wf-rule-foot';
        foot.appendChild(checkRow(wbText('wbWid220', '只执行一次'), !!rule.once, function (v) {
            update(function (w) {
                if (v) { w.rules[idx].once = true; } else { delete w.rules[idx].once; }
            }, false);
        }));
        card.appendChild(foot);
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
    root.appendChild(head);
    root.appendChild(errBox);

    if (!wf.rules.length) {
        var empty = document.createElement('button');
        empty.type = 'button';
        empty.className = 'wb-gallery-empty wb-wf-empty';
        empty.textContent = wbText('wbWid225', '还没有逻辑规则。添加一条，让这个组件在满足条件时才做事。');
        empty.addEventListener('click', function () {
            update(function (w) {
                w.rules.push({ trigger: { type: 'click' }, actions: [{ type: 'show', target: ctx.node.id }] });
            }, true);
        });
        root.appendChild(empty);
    } else {
        var list = document.createElement('div');
        list.className = 'wb-wf-list';
        wf.rules.forEach(function (rule, i) { list.appendChild(ruleCard(rule, i, wf.rules.length)); });
        root.appendChild(list);
        root.appendChild(hintLine(wbText('wbWid226', '规则按顺序匹配；「条件」不设置时，触发一到就执行。停用的规则不会出现在页面上。')));
    }

    paintErrors(validateWorkflow(wf, nodes));
}
