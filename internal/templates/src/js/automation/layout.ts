// automation/layout.js — 自上而下（Top-Down）树状自动布局（纯函数，不碰 DOM）。
//
// ## 为什么改为自上而下树状布局
//
// 营销自动化是「入口 → 动作 / 条件分支（满足/不满足）→ 嵌套分支 → 结束」的决策树。
// 旧版左右水平 BFS 布局在多层条件分支下极易纵向挤压重叠，也不符合 Klaviyo / HubSpot
// 等主流营销自动化画布的阅读习惯。自上而下子树宽度递归布局能保证：
//   1. 每个条件分支的「满足（是）」与「不满足（否）」自然向左右展开，绝不重叠；
//   2. 父节点居中落在子树上方，支持任意深度的「流程套流程」嵌套；
//   3. 已有坐标（用户手动微调过）默认保留；显式点「自动整理」时传 `{}` 全部重排。

import type { AutoNode } from './state.ts';

/** 坐标点。 */
export interface AutoPos {
    x: number;
    y: number;
}

/** 节点尺寸与树状布局间距（render.js 与 index.js 共用这组常数）。 */
export var NODE_W = 240;
export var NODE_H = 88;
export var COL_W = 280;
export var ROW_H = 156;
export var START_X = 80;
export var START_Y = 48;

/** layout 读的节点最小形状（不要求完整 AutoNode，单测可直接传简写）。 */
export type LayoutNode = Pick<AutoNode, 'key' | 'out'> & { type?: string };

/**
 * layout 给一组节点算 (x, y) 坐标（自上而下树状布局）。
 */
export function layout(
    nodes: LayoutNode[] | null | undefined,
    entry: string | null | undefined,
    existing: Record<string, AutoPos | null | undefined> | null | undefined
): Record<string, AutoPos> {
    var list = nodes || [];
    var keep = existing || {};
    var byKey: Record<string, LayoutNode> = {};
    for (var i = 0; i < list.length; i++) { byKey[list[i].key] = list[i]; }

    // 1. 找入口根，建立无环生成树（保证每个节点只归属一个父节点，环边自动忽略）。
    var rootKey = (entry && byKey[entry]) ? entry : (list[0] ? list[0].key : '');
    var visited: Record<string, boolean> = {};
    var children: Record<string, string[]> = {};
    var roots: string[] = [];

    function buildTree(startKey: string): void {
        if (!startKey || !byKey[startKey] || visited[startKey]) { return; }
        roots.push(startKey);
        var queue: string[] = [startKey];
        visited[startKey] = true;
        while (queue.length) {
            var cur = queue.shift()!;
            children[cur] = [];
            var out = (byKey[cur] && byKey[cur].out) || {};
            var outs = orderedOutletKeys(out);
            for (var k = 0; k < outs.length; k++) {
                var to = out[outs[k]];
                if (!to || !byKey[to] || visited[to]) { continue; }
                visited[to] = true;
                children[cur].push(to);
                queue.push(to);
            }
        }
    }

    if (rootKey) { buildTree(rootKey); }
    for (var u = 0; u < list.length; u++) {
        if (!visited[list[u].key]) { buildTree(list[u].key); }
    }

    // 2. 自底向上算每棵子树占用的水平槽宽（叶子 = 1，分支 = 子树宽度之和）。
    var span: Record<string, number> = {};
    function measure(key: string): number {
        var ch = children[key] || [];
        if (!ch.length) {
            span[key] = 1;
            return 1;
        }
        var total = 0;
        for (var c = 0; c < ch.length; c++) { total += measure(ch[c]); }
        span[key] = Math.max(1, total);
        return span[key];
    }
    for (var r = 0; r < roots.length; r++) { measure(roots[r]); }

    // 3. 自顶向下分配坐标：父节点居中在子树水平区间上方，每层向下 ROW_H。
    var outPos: Record<string, AutoPos> = {};
    function place(key: string, leftSlot: number, depth: number): void {
        var w = span[key] || 1;
        var centerSlot = leftSlot + (w - 1) / 2;
        var prev = keep[key];
        if (prev && typeof prev.x === 'number' && typeof prev.y === 'number') {
            outPos[key] = { x: prev.x, y: prev.y };
        } else {
            outPos[key] = {
                x: Math.round(START_X + centerSlot * COL_W),
                y: Math.round(START_Y + depth * ROW_H)
            };
        }
        var ch = children[key] || [];
        var cursor = leftSlot;
        for (var c = 0; c < ch.length; c++) {
            place(ch[c], cursor, depth + 1);
            cursor += span[ch[c]] || 1;
        }
    }

    var nextRootSlot = 0;
    for (var j = 0; j < roots.length; j++) {
        place(roots[j], nextRootSlot, 0);
        nextRootSlot += (span[roots[j]] || 1);
    }

    return outPos;
}

/** orderedOutletKeys 保证 yes 在左、no 在右，其余出口按原有顺序排列。 */
function orderedOutletKeys(out: Record<string, string>): string[] {
    var keys = Object.keys(out);
    if (keys.indexOf('yes') >= 0 && keys.indexOf('no') >= 0) {
        return ['yes', 'no'].concat(keys.filter(function (k) { return k !== 'yes' && k !== 'no'; }));
    }
    return keys;
}

/** childSlotPosition 计算从父节点某个出口新加子节点时的建议坐标（居中/分叉下移）。 */
export function childSlotPosition(parent: AutoPos, outletIndex: number, outletCount: number): AutoPos {
    var count = Math.max(1, outletCount);
    var offsetSlots = count === 1 ? 0 : (outletIndex - (count - 1) / 2);
    return {
        x: Math.max(24, Math.round(parent.x + offsetSlots * COL_W)),
        y: Math.round(parent.y + ROW_H)
    };
}

/**
 * canvasBounds 返回容纳全部节点的最小画布宽高（含右边与底边留白）。
 */
export function canvasBounds(nodes: Array<{ x?: number; y?: number }> | null | undefined, minW?: number, minH?: number): { width: number; height: number } {
    var maxX = minW || 960;
    var maxY = minH || 600;
    var list = nodes || [];
    for (var i = 0; i < list.length; i++) {
        var n = list[i];
        maxX = Math.max(maxX, (n.x || 0) + NODE_W + 180);
        maxY = Math.max(maxY, (n.y || 0) + NODE_H + 180);
    }
    return { width: maxX, height: maxY };
}
