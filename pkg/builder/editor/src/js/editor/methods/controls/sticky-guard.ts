import type { ComponentNode } from '../../contracts.ts';
import type { ControlContext } from './base.ts';
import { wbText, wbFormat } from '../../i18n.js';

export interface StickyBlocker {
    node: ComponentNode;
    overflow: string;
}

const STICKY_BLOCKING_OVERFLOW = new Set(['hidden', 'auto', 'scroll']);

/**
 * 区分顶层 Section 与嵌套布局容器的默认参数：
 * 顶层保持 section + 32px 内边距方便整段拖拽；嵌套进父容器内默认改 div + 0px 内边距，
 * 避免多层排版盒子叠加多余留白。
 */
export function applyNestedContainerDefaults(node: ComponentNode, isNested: boolean): void {
    if (!isNested || !node || node.type !== 'core.container') return;
    const props = (node.props && typeof node.props === 'object' ? node.props : {}) as Record<string, unknown>;
    node.props = props;
    if (!props.tag || props.tag === 'section') {
        props.tag = 'div';
    }
    const adv = (props.advanced && typeof props.advanced === 'object' ? props.advanced : {}) as Record<string, unknown>;
    props.advanced = adv;
    adv.padding = {
        desktop: { top: '0px', right: '0px', bottom: '0px', left: '0px' },
    };
}

function readResponsivePosition(pos: unknown, device: string): string {
    if (typeof pos === 'string') return pos;
    if (pos && typeof pos === 'object') {
        const rec = pos as Record<string, unknown>;
        return String(rec[device] || rec.desktop || '');
    }
    return '';
}

/** 判断节点是否启用了滚动吸顶（交互开关或定位模式 sticky 均可触发）。 */
export function isNodeSticky(node: ComponentNode, device = 'desktop'): boolean {
    if (!node || !node.props) return false;
    const props = node.props as Record<string, unknown>;
    const adv = props.advanced as Record<string, unknown> | undefined;
    if (!adv) return false;
    const advIA = adv.interaction as Record<string, unknown> | undefined;
    if (advIA && advIA.sticky === true) return true;
    return readResponsivePosition(adv.position, device) === 'sticky';
}

/** 向上遍历祖先容器，找出设置 hidden / auto / scroll 导致吸顶失效的祖先。 */
export function findStickyBlockingAncestors(
    findParent: (id: string) => ComponentNode | null,
    nodeId: string,
): StickyBlocker[] {
    const blockers: StickyBlocker[] = [];
    const seen = new Set<string>();
    let curId = nodeId;
    for (let depth = 0; depth < 64 && curId; depth++) {
        if (seen.has(curId)) break;
        seen.add(curId);
        const parent = findParent(curId);
        if (!parent) break;
        if (parent.type === 'core.container') {
            const box = (parent.props && (parent.props as Record<string, unknown>).box) as Record<string, unknown> | undefined;
            const overflow = box && typeof box.overflow === 'string' ? box.overflow : '';
            if (STICKY_BLOCKING_OVERFLOW.has(overflow)) {
                blockers.push({ node: parent, overflow });
            }
        }
        curId = parent.id;
    }
    return blockers;
}

/** 将所有阻断吸顶的祖先容器统一切换为 overflow: clip，返回改写数量。 */
export function fixStickyBlockingAncestors(blockers: Array<{ node: ComponentNode }>): number {
    let changed = 0;
    for (let i = 0; i < blockers.length; i++) {
        const ancestor = blockers[i]?.node;
        if (!ancestor) continue;
        const props = (ancestor.props && typeof ancestor.props === 'object' ? ancestor.props : {}) as Record<string, unknown>;
        ancestor.props = props;
        const box = (props.box && typeof props.box === 'object' ? props.box : {}) as Record<string, unknown>;
        props.box = box;
        if (box.overflow !== 'clip') {
            box.overflow = 'clip';
            changed++;
        }
    }
    return changed;
}

/** 在检查器面板注入吸顶防呆提示；存在祖先溢出裁剪冲突时附带一键转为 clip 的修复按钮。 */
export function renderStickyGuard(ctx: ControlContext): void {
    if (!ctx || !ctx.panel) return;
    ctx.panel.querySelectorAll('[data-wb-sticky-warn], [data-wb-sticky-help]').forEach(function (el) {
        el.remove();
    });
    if (!isNodeSticky(ctx.node, ctx.self.device || 'desktop')) return;

    const findParent = ctx.self && typeof ctx.self.findParent === 'function'
        ? function (id: string) { return ctx.self.findParent(id); }
        : function () { return null; };
    const blockers = findStickyBlockingAncestors(findParent, ctx.node.id);

    if (blockers.length > 0) {
        const warn = document.createElement('div');
        warn.className = 'wb-field-hint';
        warn.setAttribute('role', 'alert');
        warn.setAttribute('data-wb-sticky-warn', '1');

        const names = blockers.map(function (b) {
            return '「' + (b.node.name || wbText('wbWid298', '容器')) + '」(' + b.overflow + ')';
        }).join('、');

        const text = document.createElement('span');
        text.textContent = wbFormat(wbText('wbWid299', '吸顶可能失效：上层容器 {names} 会阻断吸顶，请改用「裁剪(保留吸顶)」。'), { names: names });
        warn.appendChild(text);

        const hasLocked = blockers.some(function (b) { return !!b.node.locked; });
        const btnWrap = document.createElement('div');
        btnWrap.style.marginTop = '6px';
        const btn = document.createElement('button');
        btn.type = 'button';
        btn.className = 'wb-btn wb-btn-secondary wb-btn-sm';
        btn.setAttribute('data-wb-fix-sticky-overflow', '1');
        btn.textContent = wbText('wbWid300', '一键改为裁剪（保留吸顶）');
        btn.disabled = hasLocked;
        if (hasLocked) {
            btn.title = wbText('wbWid301', '请先解锁上层冲突容器');
        }
        btn.addEventListener('click', function () {
            if (hasLocked) return;
            ctx.self.snapshot();
            fixStickyBlockingAncestors(blockers);
            ctx.self.renderTree();
            ctx.self.refreshCanvas();
            ctx.self.syncInspector();
            ctx.self.renderUI();
        });
        btnWrap.appendChild(btn);
        warn.appendChild(btnWrap);
        ctx.panel.appendChild(warn);
        return;
    }

    const help = document.createElement('p');
    help.className = 'wb-field-hint is-help';
    help.setAttribute('data-wb-sticky-help', '1');
    help.textContent = wbText('wbWid302', '提示：吸顶偏移需大于固定页眉高度（如 96px），且父容器交叉轴对齐建议设为「顶部」。');
    ctx.panel.appendChild(help);
}
