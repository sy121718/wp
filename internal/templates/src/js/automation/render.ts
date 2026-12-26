import { mailText } from '../ui/mail-canvas.js';
// automation/render.js — 画布的纯渲染函数（不绑事件、不碰业务状态、无 document 时安全返回 null）。

import { NODE_W, NODE_H } from './layout.js';
import { outletsOf, type AutoNode, type AutoState } from './state.js';
import { summarizeConditionTree } from './graph.js';

/** renderNodes 的可选参数。 */
export interface RenderNodesOptions {
    doc?: Document | null;
    selected?: string | null;
    disabledTypes?: Record<string, unknown>;
    templateNames?: Record<string, string>;
}

/** renderPorts 的可选参数。 */
export interface RenderPortsOptions {
    doc?: Document | null;
    addLabel?: string;
}

/** renderEdges 的可选参数。 */
export interface RenderEdgesOptions {
    hover?: string | null;
}

/** 出口显示标签映射（用于连线胶囊与底部 `+` 按钮）。 */
var OUTLET_LABELS: Record<string, string> = {
    next: mailText('mcNextStep', '下一步'),
    yes: mailText('mcYesBranch', '满足（是）'),
    no: mailText('mcNoBranch', '不满足（否）'),
    not_in_list: mailText('mcNotListed', '未在列表'),
    active: mailText('mcActive', '活跃'),
    non_active: mailText('mcInactive', '非活跃')
};

export function humanOutletLabel(outlet: string, node?: AutoNode | null): string {
    if (OUTLET_LABELS[outlet]) { return OUTLET_LABELS[outlet]; }
    var vs = node && node.type === 'ab_test' && node.params ? node.params.variants : null;
    if (Array.isArray(vs)) {
        for (var i = 0; i < vs.length; i++) {
            if (vs[i].id === outlet) { return (vs[i].name || vs[i].id) + ' ' + vs[i].weight + '%'; }
        }
    }
    return outlet;
}

function escapeHTML(s: unknown): string {
    return String(s == null ? '' : s)
        .replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;')
        .replace(/"/g, '&quot;');
}

/** nodeLabel 取节点类型的显示名（服务端注入的 meta.nodeTypes 优先）。 */
export function nodeLabel(state: AutoState, type: string): string {
    var list = state.nodeTypes || [];
    for (var i = 0; i < list.length; i++) {
        if (list[i].value === type && list[i].label) { return list[i].label!; }
    }
    return type;
}

/** formatDelayMinutes 把分钟数格式化成易读文本。 */
function formatDelayMinutes(mins: number): string {
    if (!mins || mins <= 0) { return mailText('mcDelayUnset', '未设置时长'); }
    if (mins % 1440 === 0) { return mailText('mcWaitDays', '等待 {count} 天', { count: mins / 1440 }); }
    if (mins % 60 === 0) { return mailText('mcWaitHours', '等待 {count} 小时', { count: mins / 60 }); }
    return mailText('mcWaitMinutes', '等待 {count} 分钟', { count: mins });
}

/** nodeSummary 给卡片的副标题（人话摘要，绝不暴露晦涩代码）。 */
export function nodeSummary(n: AutoNode, templateNames?: Record<string, string>): string {
    var p = n.params || {};
    if (n.type === 'trigger') { return mailText('mcEnterTrigger', '满足顶部触发条件时进入流程'); }
    if (n.type === 'delay') { return formatDelayMinutes(Number(p.minutes || 0)); }
    if (n.type === 'email') {
        var key = String(p.template_key || '');
        if (!key) { return mailText('mcSelectMail', '点击选择邮件模板'); }
        return mailText('mcTemplateName', '模板：{name}', { name: templateNames?.[key] || key });
    }
    if (n.type === 'tag') {
        var add = Array.isArray(p.add) ? p.add : [];
        var rem = Array.isArray(p.remove) ? p.remove : [];
        var parts: string[] = [];
        if (add.length) { parts.push('+' + add.join('、')); }
        if (rem.length) { parts.push('-' + rem.join('、')); }
        return parts.length ? parts.join(' / ') : mailText('mcSelectTags', '点击配置自定义标签');
    }
    if (n.type === 'filter') {
        return summarizeConditionTree(p.tree);
    }
    if (n.type === 'list_status_branch') { return mailText('mcRouteStatus', '按订阅状态自动分流'); }
    if (n.type === 'ab_test' && Array.isArray(p.variants)) {
        return p.variants.map(function (v) { return (v.name || v.id) + ' ' + v.weight + '%'; }).join(' / ');
    }
    if (n.type === 'webhook') { return p.url ? String(p.url) : mailText('mcEnterHook', '点击填写 HTTPS 地址'); }
    if (n.type === 'end') { return mailText('mlRunEnded', '流程结束'); }
    return '';
}

/**
 * renderNodes 把节点画成 DOM 片段（卡片不暴露内部 key，只展示类型与人话摘要）。
 */
export function renderNodes(state: AutoState, opts: RenderNodesOptions | null | undefined): DocumentFragment | null {
    var o = opts || {};
    var doc = o.doc;
    if (!doc) { return null; }
    var frag = doc.createDocumentFragment();
    var disabled = o.disabledTypes || {};

    for (var i = 0; i < state.nodes.length; i++) {
        var n = state.nodes[i];
        var el = doc.createElement('div');
        el.className = 'auto-node auto-node--' + n.type;
        el.setAttribute('data-key', n.key);
        el.setAttribute('data-type', n.type);
        el.setAttribute('tabindex', '0');
        el.setAttribute('role', 'button');
        el.setAttribute('aria-label', nodeLabel(state, n.type) + '：' + nodeSummary(n, o.templateNames));
        if (o.selected === n.key) { el.setAttribute('data-selected', '1'); }
        if (disabled[n.type]) { el.setAttribute('data-disabled', '1'); }
        el.style.left = (n.x || 0) + 'px';
        el.style.top = (n.y || 0) + 'px';
        el.style.width = NODE_W + 'px';
        el.style.minHeight = NODE_H + 'px';

        var head = doc.createElement('div');
        head.className = 'auto-node-head';
        var dot = doc.createElement('span');
        dot.className = 'auto-node-dot';
        head.appendChild(dot);

        var title = doc.createElement('span');
        title.className = 'auto-node-type';
        title.textContent = nodeLabel(state, n.type);
        head.appendChild(title);

        if (n.key === state.entry) {
            var badge = doc.createElement('span');
            badge.className = 'auto-entry-badge';
            badge.textContent = mailText('mcStart', '起点');
            head.appendChild(badge);
        }
        el.appendChild(head);

        var sum = nodeSummary(n, o.templateNames);
        if (sum) {
            var sub = doc.createElement('div');
            sub.className = 'auto-node-summary';
            sub.textContent = sum;
            sub.title = sum;
            el.appendChild(sub);
        }
        frag.appendChild(el);
    }
    return frag;
}

/** outletAnchor 计算节点底部第 idx 个出口的锚点坐标（自上而下树状布局）。 */
export function outletAnchor(node: AutoNode, idx: number, total: number): { x: number; y: number } {
    var count = Math.max(1, total);
    var ratio = count === 1 ? 0.5 : (count === 2 ? (idx === 0 ? 0.28 : 0.72) : ((idx + 1) / (count + 1)));
    return {
        x: Math.round((node.x || 0) + NODE_W * ratio),
        y: Math.round((node.y || 0) + NODE_H)
    };
}

/**
 * renderPorts 在节点底部画未连接出口的 `+ 分支` 胶囊按钮（已连接的不遮挡连线）。
 */
export function renderPorts(state: AutoState, opts: RenderPortsOptions | null | undefined): DocumentFragment | null {
    var o = opts || {};
    var doc = o.doc;
    if (!doc) { return null; }
    var frag = doc.createDocumentFragment();
    for (var i = 0; i < state.nodes.length; i++) {
        var n = state.nodes[i];
        var names = outletsOf(state, n.type);
        if (!names.length) { continue; }
        for (var j = 0; j < names.length; j++) {
            var outlet = names[j];
            // 已经连出子节点的出口不再堆叠大按钮（点连线即可插入或断开），保持树状图清爽。
            if (n.out && n.out[outlet]) { continue; }
            var pos = outletAnchor(n, j, names.length);
            var btn = doc.createElement('button');
            btn.type = 'button';
            btn.className = 'auto-port auto-port--' + outlet;
            btn.setAttribute('data-from', n.key);
            btn.setAttribute('data-outlet', outlet);
            var lbl = humanOutletLabel(outlet, n);
            var isBranch = names.length > 1;
            btn.textContent = isBranch ? ('+ ' + lbl) : '+';
            btn.title = (o.addLabel || mailText('mcAddNext', '添加下一步')) + '（' + lbl + '）';
            btn.setAttribute('aria-label', btn.title);
            if (isBranch) { btn.className += ' auto-port--pill'; }
            btn.style.left = pos.x + 'px';
            btn.style.top = (pos.y + 8) + 'px';
            frag.appendChild(btn);
        }
    }
    return frag;
}

/**
 * renderEdges 把全部边画成自上而下的 SVG 连线与分支语义标签。
 */
export function renderEdges(state: AutoState, _opts: RenderEdgesOptions | null | undefined): string {
    var byKey: Record<string, AutoNode> = {};
    var nodes = state.nodes;
    for (var i = 0; i < nodes.length; i++) { byKey[nodes[i].key] = nodes[i]; }

    var html = '<defs><marker id="autoArrow" viewBox="0 0 10 10" refX="8" refY="5"'
        + ' markerWidth="7" markerHeight="7" orient="auto-start-reverse">'
        + '<path d="M 0 0 L 10 5 L 0 10 z"></path></marker></defs>';
    for (var k = 0; k < nodes.length; k++) {
        var n = nodes[k];
        var outs = outletsOf(state, n.type);
        var names = Object.keys(n.out || {});
        for (var e = 0; e < names.length; e++) {
            var outlet = names[e];
            var to = n.out[outlet];
            var target = byKey[to];
            if (!target) { continue; }
            var idx = outs.indexOf(outlet);
            if (idx < 0) { idx = e; }
            var total = Math.max(outs.length, names.length, 1);
            var d = edgePath(n, target, idx, total);
            var cls = 'edge' + (outlet === 'yes' ? ' edge-yes' : (outlet === 'no' ? ' edge-no' : ''));
            var mid = edgeMidpoint(n, target, idx, total);
            var badge = '';
            if (total > 1) {
                var txt = humanOutletLabel(outlet, n);
                var bw = Math.max(44, txt.length * 12 + 16);
                var bcls = 'auto-edge-badge' + (outlet === 'yes' ? ' is-yes' : (outlet === 'no' ? ' is-no' : ''));
                badge = '<g class="' + bcls + '" transform="translate(' + mid.x.toFixed(1) + ',' + mid.y.toFixed(1) + ')">'
                    + '<rect x="' + (-bw / 2).toFixed(1) + '" y="-11" width="' + bw + '" height="22" rx="11"></rect>'
                    + '<text text-anchor="middle" dominant-baseline="central">' + escapeHTML(txt) + '</text>'
                    + '</g>';
            }
            html += '<g class="auto-edge" data-from="' + escapeHTML(n.key) + '" data-outlet="'
                + escapeHTML(outlet) + '">'
                + '<path class="' + cls + '" d="' + d + '" marker-end="url(#autoArrow)"></path>'
                + '<path class="edge-hit" d="' + d + '"></path>'
                + badge
                + '</g>';
        }
    }
    return html;
}

/** edgePath 父节点底部出口 → 子节点顶部中央的平滑三次贝塞尔曲线。 */
export function edgePath(from: AutoNode, to: AutoNode, outletIndex?: number, outletCount?: number): string {
    var start = outletAnchor(from, outletIndex || 0, outletCount || 1);
    var x1 = start.x;
    var y1 = start.y;
    var x2 = Math.round((to.x || 0) + NODE_W / 2);
    var y2 = Math.round(to.y || 0);
    if (y2 >= y1) {
        var dy = Math.max(36, (y2 - y1) * 0.55);
        return 'M ' + x1 + ' ' + y1 + ' C ' + x1 + ' ' + (y1 + dy) + ', '
            + x2 + ' ' + (y2 - dy) + ', ' + x2 + ' ' + y2;
    }
    // 回边（子节点在父节点上方）：绕出弧线避免穿过节点体。
    var side = x2 >= x1 ? 90 : -90;
    return 'M ' + x1 + ' ' + y1 + ' C ' + (x1 + side) + ' ' + (y1 + 60) + ', '
        + (x2 + side) + ' ' + (y2 - 60) + ', ' + x2 + ' ' + y2;
}

/** renderMiniMap 缩略图：把整张图等比缩放成一个 160×100 的 SVG 字符串。 */
export interface RenderMiniMapOptions {
    selected?: string | null;
    width?: number;
    height?: number;
}

export function renderMiniMap(state: AutoState, opts: RenderMiniMapOptions | null | undefined): string {
    var o = opts || {};
    var w = o.width || 160;
    var h = o.height || 100;
    var nodes = state.nodes || [];
    if (!nodes.length) { return ''; }

    var minX = Infinity, minY = Infinity, maxX = -Infinity, maxY = -Infinity;
    for (var i = 0; i < nodes.length; i++) {
        var n = nodes[i];
        minX = Math.min(minX, n.x || 0);
        minY = Math.min(minY, n.y || 0);
        maxX = Math.max(maxX, (n.x || 0) + NODE_W);
        maxY = Math.max(maxY, (n.y || 0) + NODE_H);
    }
    var pad = 20;
    var spanX = Math.max(1, maxX - minX + pad * 2);
    var spanY = Math.max(1, maxY - minY + pad * 2);
    var scale = Math.min(w / spanX, h / spanY);
    var offsetX = (w - spanX * scale) / 2;
    var offsetY = (h - spanY * scale) / 2;

    var box = '';
    for (var j = 0; j < nodes.length; j++) {
        var m = nodes[j];
        var rx = offsetX + ((m.x || 0) - minX + pad) * scale;
        var ry = offsetY + ((m.y || 0) - minY + pad) * scale;
        var cls = m.key === (o.selected) ? 'mini-node mini-selected' : 'mini-node';
        box += '<rect class="' + cls + '" x="' + rx.toFixed(1) + '" y="' + ry.toFixed(1)
            + '" width="' + (NODE_W * scale).toFixed(1) + '" height="' + (NODE_H * scale).toFixed(1)
            + '" rx="2"></rect>';
    }
    return '<svg class="auto-mini-svg" viewBox="0 0 ' + w + ' ' + h + '" width="' + w + '" height="' + h
        + '" aria-hidden="true">' + box + '</svg>';
}

/** edgeMidpoint 边的中点（分支标签与边操作菜单定位用）。 */
export function edgeMidpoint(from: AutoNode, to: AutoNode, outletIndex?: number, outletCount?: number): { x: number; y: number } {
    var start = outletAnchor(from, outletIndex || 0, outletCount || 1);
    var x2 = Math.round((to.x || 0) + NODE_W / 2);
    var y2 = Math.round(to.y || 0);
    return { x: (start.x + x2) / 2, y: (start.y + y2) / 2 };
}
