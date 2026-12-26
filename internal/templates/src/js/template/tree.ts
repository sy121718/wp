import { mailText } from '../ui/mail-canvas.js';
// template/tree.js — 左侧「结构」大纲（剥离原始 HTML 标签，只展示本地化摘要）。

import { BLOCK_SPEC, accepts, walk, type TemplateNode, type TemplateTree } from './state.js';

export interface TreeRenderOptions {
    document?: Document;
    selected?: string | null;
    onSelect?(key: string): void;
    onAdd?(key: string): void;
    onMove?(key: string, direction: number): void;
    onDelete?(key: string): void;
}

function stripTags(html: string): string {
    return html.replace(/<[^>]+>/g, ' ').replace(/\s+/g, ' ').trim();
}

export function renderTree(tree: TemplateTree, opts?: TreeRenderOptions): DocumentFragment {
    var o = opts || {};
    var doc = o.document || document;
    var frag = doc.createDocumentFragment();
    walk(tree.root, function (node: TemplateNode, depth: number) {
        if (depth === 0) { return; } // 跳过 body 根
        var row = doc.createElement('div');
        row.className = 'tpl-tree-row';
        row.setAttribute('role', 'treeitem');
        row.setAttribute('data-key', node.key);
        row.style.paddingLeft = (6 + (depth - 1) * 14) + 'px';
        if (o.selected === node.key) { row.setAttribute('data-selected', '1'); }

        var spec = BLOCK_SPEC[node.type] || { label: node.type, accepts: [], attrs: [] };
        var labelBtn = doc.createElement('button');
        labelBtn.type = 'button';
        labelBtn.className = 'tpl-tree-label';
        var typeSpan = doc.createElement('span');
        typeSpan.className = 'tpl-tree-type';
        typeSpan.textContent = spec.label;
        labelBtn.appendChild(typeSpan);

        var plain = node.text ? stripTags(node.text) : (node.type === 'product_card' && node.attrs.product_id ? (mailText('mcItemNumber', '商品 #{id}', { id: node.attrs.product_id })) : '');
        if (plain) {
            var snip = doc.createElement('span');
            snip.className = 'tpl-tree-snippet';
            snip.textContent = plain.length > 18 ? plain.slice(0, 18) + '…' : plain;
            labelBtn.appendChild(snip);
        }
        labelBtn.addEventListener('click', function () { if (o.onSelect) { o.onSelect(node.key); } });
        row.appendChild(labelBtn);

        if (accepts(node.type).length && o.onAdd) {
            var addB = mkBtn(doc, '+', mailText('mcChildAdd', '在此块内添加子组件'), function () { o.onAdd!(node.key); });
            row.appendChild(addB);
        }
        if (o.onMove) {
            row.appendChild(mkBtn(doc, '↑', mailText('mcMoveUp', '上移'), function () { o.onMove!(node.key, -1); }));
            row.appendChild(mkBtn(doc, '↓', mailText('mcMoveDown', '下移'), function () { o.onMove!(node.key, 1); }));
        }
        if (o.onDelete) {
            row.appendChild(mkBtn(doc, '×', mailText('mlActionDelete', '删除'), function () { o.onDelete!(node.key); }));
        }
        frag.appendChild(row);
    });
    return frag;
}

function mkBtn(doc: Document, text: string, title: string, fn: () => void): HTMLButtonElement {
    var b = doc.createElement('button');
    b.type = 'button';
    b.className = 'tpl-tree-btn';
    b.textContent = text;
    b.title = title;
    b.addEventListener('click', function (ev) {
        ev.stopPropagation();
        fn();
    });
    return b;
}
