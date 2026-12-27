// 弹窗与入口始终用普通节点 ID 关联，创建、复制、撤销都沿用画布文档。
import { wbText } from '../../i18n.js';
import type { ComponentNode } from '../../contracts.ts';
import type { ControlContext } from './base.ts';
import type { Workflow, WfRule } from './workflow.ts';

export function createDialog(ctx: ControlContext): ComponentNode {
    const allocate = ctx.self.makeIdAllocator();
    const id = allocate('dialog');
    const titles = new Set<string>();
    ctx.self.walk(ctx.self.doc.root, node => {
        if (node.type === 'core.dialog') titles.add(String(node.props?.title || ''));
    });
    const base = wbText('wbFlowTitle', '请确认');
    let title = base;
    for (let n = 2; titles.has(title); n++) title = base + ' · ' + n;
    const close: WfRule = { trigger: { type: 'click', block: true }, actions: [{ type: 'closeDialog', target: id }] };
    const button = (text: string, variant: 'solid' | 'outline'): ComponentNode => ({
        id: allocate('button'), type: 'core.button',
        props: { text, variant, action: 'internal', value: '/', advanced: { workflow: { rules: [structuredClone(close)] } } },
    });
    return {
        id, type: 'core.dialog',
        props: { title, hideTrigger: true, overlay: true, role: 'dialog', closeText: wbText('wbFlowDismiss', '关闭') },
        children: [
            { id: allocate('text'), type: 'core.text', props: { mode: 'plaintext', text: wbText('wbFlowPrompt', '确定要继续吗？') } },
            { id: allocate('buttons'), type: 'core.container', props: { tag: 'div', layout: {engine:'flex', flex: { direction: { desktop:'row' }, justify: { desktop:'flex-end' }, gap: { desktop:'10px' } } } },
                children: [button(wbText('uiActCancel', '取消'), 'outline'), button(wbText('wbFlowConfirm', '确认'), 'solid')] },
        ],
    };
}

// 只遍历实体树，不跟随工作流边。弹窗之间即使互相引用也不会递归打开面板。
export function dialogIndex(ctx: ControlContext, nodes: ComponentNode[]) {
    const parents = new Map<string, ComponentNode>();
    const eligible = new Set<string>();
    const unavailable = new Set<string>();
    const repeated = new Set(['core.articleList','core.collectionLoop','core.productList']);
    ctx.self.walk(ctx.self.doc.root, (node, parent) => {
        if (parent) parents.set(node.id, parent);
        if (node.hidden || parent && (unavailable.has(parent.id) || repeated.has(parent.type))) unavailable.add(node.id);
        if (node.type === 'core.dialog' && !unavailable.has(node.id)) eligible.add(node.id);
    });
    const ancestors = (id: string): ComponentNode[] => {
        const result: ComponentNode[] = [];
        for (let cur = parents.get(id); cur; cur = parents.get(cur.id)) {
            if (cur.type === 'core.dialog') result.push(cur);
        }
        return result;
    };
    const containing = ancestors(ctx.node.id);
    const targets = (rule: WfRule, type: string) => {
        const clicked = rule.trigger.target || ctx.node.id;
        const excluded = type === 'openDialog' && rule.trigger.type === 'click'
            ? new Set([clicked, ...ancestors(clicked).map(n => n.id)]) : new Set<string>();
        return nodes.filter(n => eligible.has(n.id) && !excluded.has(n.id));
    };
    const enclosing = ctx.node.type === 'core.dialog' ? ctx.node : containing[0];
    const sources = enclosing ? nodes.filter(n => {
        const advanced = n.props?.advanced as {workflow?: Workflow} | undefined;
        return advanced?.workflow?.rules?.some(rule => [...(rule.actions || []), ...(rule.otherwise || [])]
            .some(a => a.type === 'openDialog' && a.target === enclosing.id));
    }) : [];
    return { targets, enclosing, sources };
}

export type DialogIndex = ReturnType<typeof dialogIndex>;
