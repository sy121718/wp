// editor/methods/tree.js — 结构树（docs/09 §3 拆分）。
// 方法以 `this` 互调，由 index.js 用 Object.assign 合并为同一个 workbench 实例。
import { showPanelMessage, controlLabel, getHost } from '../core.js';
import { wbText, wbFormat } from '../i18n.js';
import type { EditorInstance, EditorMethods } from '../instance.ts';

/** 宿主提供的大纲端点：工具只认请求/返回文本。 */
type OutlineHost = {
    fetchOutline?: (wb: EditorInstance) => Promise<string> | string;
    structureSlots?: () => Array<{ id: string; name: string; label: string }>;
    openBlockEditor?: (id: string) => void;
};

/** 结构树里带一次性绑定标记的元素。 */
type BoundRoot = Element & { dataset: DOMStringMap } & { __wbBound?: string };

/** 主题结构槽位条目。 */
interface StructureSlot {
    id: string;
    name: string;
    label: string;
}

/** 运行时：树根元素的 dataset.wbBound 是一次性绑定标记。 */
type TreeRoot = Element & { dataset: DOMStringMap };

export const treeMethods: EditorMethods<
    | 'renderTreeFragment' | 'bindTree' | 'localizeTree' | 'renderThemeStructure'
    | 'markTreeSelection' | 'renderTree' | 'renameNode' | 'toggleHidden' | 'toggleLocked'
> &
    ThisType<EditorInstance> = {
    // ---- 结构树片段（docs/09 §3）----
    // 树 HTML 由服务端渲染（fragments/outline_tree），客户端只做一次事件委托：
    // 选中/右键/双击重命名/caret 折叠/拖拽排序（含组件库拖入）。
    renderTreeFragment(rootUl) {
        var self = this;
        var sequence = this._treeRequest = (this._treeRequest || 0) + 1;
        // 大纲 HTML 由宿主端点按当前文档渲染；工具只做请求代次与折叠态保留。
        var fetchOutline = (getHost() as OutlineHost).fetchOutline;
        if (!fetchOutline) throw new Error('编辑器宿主未实现操作：fetchOutline');
        Promise.resolve(fetchOutline(this)).then(function (html) {
            if (sequence !== self._treeRequest) return;
            var collapsed = new Set(Array.from(rootUl.querySelectorAll('li.is-collapsed > .wb-node')).map(function (row) { return (row as Element).getAttribute('data-id') || ''; }));
            rootUl.innerHTML = html;
            rootUl.querySelectorAll('.wb-node').forEach(function (row) {
                var rowEl = row as Element;
                if (!collapsed.has(rowEl.getAttribute('data-id') || '')) return;
                rowEl.closest('li')!.classList.add('is-collapsed');
                var caret = rowEl.querySelector('.wb-caret');
                if (caret) caret.setAttribute('aria-expanded', 'false');
            });
            self.bindTree(rootUl);
            self.renderThemeStructure(rootUl);
        }).catch(function () {
            if (sequence !== self._treeRequest) return;
            showPanelMessage(rootUl, wbText('wbSys237', '结构树加载失败'));
        });
    },
    bindTree(rootUl) {
        if ((rootUl as TreeRoot).dataset['wbBound'] === '1') {
            // 已绑定：仅修正未命名节点的中文显示名。
            this.localizeTree(rootUl);
            return;
        }
        (rootUl as TreeRoot).dataset['wbBound'] = '1';
        var self = this;
        var draggingId = '';
        function clearDropIndicators(): void {
            rootUl.querySelectorAll('.is-drop-target, .is-drop-before, .is-drop-after, .is-drop-inside').forEach(function (el) {
                el.classList.remove('is-drop-target', 'is-drop-before', 'is-drop-after', 'is-drop-inside');
                el.removeAttribute('data-drop-placement');
                el.removeAttribute('data-drop-hint');
            });
        }
        function isSelfOrDescendant(ancestorId: string, targetRow: Element): boolean {
            if (!ancestorId) return false;
            var cur: Element | null = targetRow;
            while (cur && rootUl.contains(cur)) {
                var li: Element | null = cur.closest('li');
                var rowEl = li ? li.querySelector(':scope > .wb-node') : null;
                if (rowEl && rowEl.getAttribute('data-id') === ancestorId) return true;
                var parentLi: Element | null = li && li.parentElement ? li.parentElement.closest('li') : null;
                cur = parentLi ? parentLi.querySelector(':scope > .wb-node') : null;
            }
            return false;
        }
        rootUl.addEventListener('click', function (e) {
            var ev = e as MouseEvent;
            var targetEl = ev.target as Element;
            var caret = targetEl.closest('.wb-caret');
            if (caret) {
                if (caret.classList?.contains('is-leaf')) {
                    ev.stopPropagation();
                    return;
                }
                var li = caret.closest('li');
                if (li) {
                    var collapsed = li.classList.toggle('is-collapsed');
                    caret.setAttribute('aria-expanded', String(!collapsed));
                }
                ev.stopPropagation();
                return;
            }
            var act = targetEl.closest('.wb-node-action');
            if (act) {
                ev.stopPropagation();
                var arow = act.closest('.wb-node') as Element | null;
                var aid = arow && arow.getAttribute('data-id');
                if (!aid) return;
                var op = act.getAttribute('data-wb-op');
                if (op === 'up') { self.moveNodeOrder(aid, -1); }
                else if (op === 'down') { self.moveNodeOrder(aid, 1); }
                else if (op === 'dup') { self.handleCanvasCtx(aid, 'duplicate', ''); }
                else if (op === 'del') { self.handleCanvasCtx(aid, 'delete', ''); }
                return;
            }
            var row = targetEl.closest('.wb-node') as Element | null;
            var rowId = row && row.getAttribute('data-id');
            if (!rowId) return;
            if (ev.shiftKey && self.selectedId) {
                var rows = Array.prototype.filter.call(rootUl.querySelectorAll('.wb-node'), function (el: Element) {
                    return (el as HTMLElement).offsetParent !== null;
                }) as Element[];
                var from = rows.findIndex(function (el) { return el.getAttribute('data-id') === self.selectedId; });
                var to = rows.findIndex(function (el) { return el.getAttribute('data-id') === rowId; });
                if (from >= 0 && to >= 0 && typeof self.selectMany === 'function') {
                    var ids = rows.slice(Math.min(from, to), Math.max(from, to) + 1)
                        .map(function (el) { return el.getAttribute('data-id') || ''; })
                        .filter(Boolean);
                    self.selectMany(ids, rowId);
                    return;
                }
            }
            if ((ev.ctrlKey || ev.metaKey) && typeof self.select === 'function') {
                self.select(rowId, { additive: true });
                return;
            }
            self.select(rowId);
        });
        rootUl.addEventListener('dblclick', function (e) {
            var row = (e.target as Element).closest('.wb-node') as Element | null;
            var rowId = row && row.getAttribute('data-id');
            if (rowId) self.renameNode(rowId);
        });
        rootUl.addEventListener('contextmenu', function (e) {
            var ev = e as MouseEvent;
            var row = (ev.target as Element).closest('.wb-node') as Element | null;
            var rowId = row && row.getAttribute('data-id');
            if (!rowId) return;
            ev.preventDefault();
            ev.stopPropagation();
            var activeIds = typeof self.normalizeSelection === 'function' ? self.normalizeSelection() : [self.selectedId];
            if (activeIds.indexOf(rowId) < 0) self.select(rowId);
            var n = self.findNode(rowId);
            if (n) self.showNodeMenu(ev.clientX, ev.clientY, n);
        });
        rootUl.addEventListener('dragstart', function (e) {
            var ev = e as DragEvent;
            var row = (ev.target as Element).closest('.wb-node') as Element | null;
            var rowId = row && row.getAttribute('data-id');
            if (!row || !rowId) return;
            var dt = ev.dataTransfer;
            if (!dt) return;
            draggingId = rowId;
            row.classList.add('is-dragging');
            dt.effectAllowed = 'move';
            dt.setData('application/x-wb-node', rowId);
        });
        rootUl.addEventListener('dragend', function () {
            draggingId = '';
            rootUl.querySelectorAll('.is-dragging').forEach(function (el) { el.classList.remove('is-dragging'); });
            clearDropIndicators();
        });
        rootUl.addEventListener('dragover', function (e) {
            var ev = e as DragEvent;
            var row = (ev.target as Element).closest('.wb-node') as Element | null;
            if (!row || !ev.dataTransfer || !ev.dataTransfer.types.length) return;
            if (draggingId && isSelfOrDescendant(draggingId, row)) {
                clearDropIndicators();
                return;
            }
            ev.preventDefault();
            var bounds = row.getBoundingClientRect();
            var offset = ev.clientY - bounds.top;
            var dragRowId = row.getAttribute('data-id') || '';
            var dragNode = dragRowId ? self.findNode(dragRowId) : null;
            var isContainer = dragNode ? self.isInsideTarget(dragNode) : row.getAttribute('data-type') === 'core.container';
            var placement = isContainer && offset > bounds.height * 0.25 && offset < bounds.height * 0.75
                ? 'inside' : (offset < bounds.height / 2 ? 'before' : 'after');
            if (row.classList.contains('is-drop-' + placement) && row.getAttribute('data-drop-placement') === placement) return;
            clearDropIndicators();
            row.setAttribute('data-drop-placement', placement);
            if (placement === 'inside') row.setAttribute('data-drop-hint', wbText('wbOutDropIn', '放入内部'));
            row.classList.add('is-drop-target', 'is-drop-' + placement);
        });
        rootUl.addEventListener('dragleave', function (e) {
            var ev = e as DragEvent;
            var row = (ev.target as Element).closest('.wb-node') as Element | null;
            if (!row) return;
            if (ev.relatedTarget instanceof Node && row.contains(ev.relatedTarget)) return;
            row.classList.remove('is-drop-target', 'is-drop-before', 'is-drop-after', 'is-drop-inside');
            row.removeAttribute('data-drop-placement');
            row.removeAttribute('data-drop-hint');
        });
        rootUl.addEventListener('drop', function (e) {
            var ev = e as DragEvent;
            var row = (ev.target as Element).closest('.wb-node') as Element | null;
            if (!row || !row.getAttribute('data-id')) return;
            ev.preventDefault();
            var dropRowId = row.getAttribute('data-id') || '';
            var dropNode = dropRowId ? self.findNode(dropRowId) : null;
            var isContainer = dropNode ? self.isInsideTarget(dropNode) : row.getAttribute('data-type') === 'core.container';
            var placement = row.getAttribute('data-drop-placement') || (isContainer ? 'inside' : 'after');
            clearDropIndicators();
            rootUl.querySelectorAll('.is-dragging').forEach(function (el) { el.classList.remove('is-dragging'); });
            var dt = ev.dataTransfer;
            if (!dt) { draggingId = ''; return; }
            var type = dt.getData('application/x-wb-component');
            var nodeID = dt.getData('application/x-wb-node') || draggingId;
            draggingId = '';
            var rowId = row.getAttribute('data-id') || '';
            if (type) {
                var item = self.resolveDropItem(type, dt);
                if (item) self.insertComponent(item, rowId, placement === 'inside' ? 'inside' : (placement === 'before' ? 'before' : 'after'));
            } else if (nodeID && !isSelfOrDescendant(nodeID, row)) {
                self.moveNode(nodeID, rowId, placement === 'inside' ? 'inside' : (placement === 'before' ? 'before' : 'after'));
            }
        });
        // 键盘可达（a11y P1 收尾）：树节点 role=treeitem + tabindex=0（服务端渲染），
        // 这里用事件委托补方向键移动焦点、Enter 选中、空格折叠、←→ 展开收起、菜单键开右键菜单。
        rootUl.addEventListener('keydown', function (e) {
            var ev = e as KeyboardEvent;
            var row = (ev.target as Element).closest ? (ev.target as Element).closest('.wb-node') : null;
            // 只接管树行自身的快捷键，子按钮、输入等保留原生键盘行为。
            if (!row || ev.target !== row || !rootUl.contains(row)) return;
            // 树行是 DOM 元素，offsetParent 只存在于 HTMLElement：查询结果是 Element，
            // 判可见性时按 HTMLElement 读，行数组仍按 Element 保存以便与 row 对齐。
            var rows = Array.prototype.filter.call(rootUl.querySelectorAll('.wb-node'), function (el: Element) {
                return (el as HTMLElement).offsetParent !== null;   // 折叠分组内的节点不参与键盘游走
            }) as Element[];
            var idx = rows.indexOf(row);
            if (ev.key === 'ArrowDown' || ev.key === 'ArrowUp') {
                ev.preventDefault();
                var next = rows[idx + (ev.key === 'ArrowDown' ? 1 : -1)];
                if (next) (next as HTMLElement).focus();
                return;
            }
            if (ev.key === 'Enter') {
                ev.preventDefault();
                var enterId = row.getAttribute('data-id');
                if (enterId) self.select(enterId);
                return;
            }
            if (ev.key === ' ' || ev.key === 'Spacebar') {
                ev.preventDefault();
                var caret = row.querySelector('.wb-caret') as HTMLElement | null;
                if (caret && (caret.classList?.contains('is-branch') || !!caret.textContent)) caret.click();
                return;
            }
            if (ev.key === 'ArrowRight' || ev.key === 'ArrowLeft') {
                var li = row.closest('li');
                var caret2 = row.querySelector('.wb-caret') as HTMLElement | null;
                if (!li || !caret2 || (!caret2.classList?.contains('is-branch') && !caret2.textContent)) return;
                ev.preventDefault();
                var collapsed = li.classList.contains('is-collapsed');
                if (ev.key === 'ArrowRight' && collapsed) caret2.click();
                if (ev.key === 'ArrowLeft' && !collapsed) caret2.click();
                return;
            }
            if (ev.key === 'ContextMenu' || (ev.shiftKey && ev.key === 'F10')) {
                ev.preventDefault();
                var ctxId = row.getAttribute('data-id');
                if (!ctxId) return;
                self.select(ctxId);
                var n = self.findNode(ctxId);
                if (n) {
                    var rect = row.getBoundingClientRect();
                    self.showNodeMenu(rect.left + 12, rect.bottom, n);
                }
            }
        });
        this.localizeTree(rootUl);
    },
    // localizeTree 服务端不知道组件中文名（映射表在前端），按 data-type 覆盖未命名节点显示名。
    localizeTree(rootUl) {
        Array.prototype.forEach.call(rootUl.querySelectorAll('.wb-node'), function (row: Element) {
            var nameEl = row.querySelector('.wb-node-name');
            if (!nameEl || nameEl.getAttribute('data-named') === '1') return;
            var t = row.getAttribute('data-type') || '';
            var zh = controlLabel(t.replace('core.', ''));
            if (zh) nameEl.textContent = zh;
        });
    },

    // renderThemeStructure 结构面板底部的「主题结构」分组（页眉/页脚）。
    //
    // 页眉/页脚是主题级结构（settings.structure 的块引用），不属于页面文档节点树，
    // 因此不出现在上面的节点树里。这里单独列出，点击**在新标签页打开块编辑**
    //（对标 Elementor：编辑全局部件不离开当前页面，避免丢失未保存的编辑状态）。
    renderThemeStructure(rootUl) {
        var self = this;
        // 站点结构的块引用属于应用事实（主题设置 / 工程块）；工具只列出宿主给的槽位。
        var structureSlots = (getHost() as OutlineHost).structureSlots;
        var slots: StructureSlot[] = structureSlots ? (structureSlots() || []) : [];
        if (!slots.length) return;
        var head = document.createElement('li');
        head.className = 'wb-tree-section';
        head.textContent = wbText('wbSys238', '主题结构');
        rootUl.appendChild(head);
        var openBlockEditor = (getHost() as OutlineHost).openBlockEditor;
        slots.forEach(function (it) {
            var li = document.createElement('li');
            var row = document.createElement('div');
            row.className = 'wb-node wb-node-slot';
            row.title = wbFormat(wbText('wbSys239', '在新标签页编辑「{name}」（{label}块）'), { name: it.name, label: it.label });
            var tag = document.createElement('span');
            tag.className = 'wb-slot-tag';
            tag.textContent = it.label;
            var nm = document.createElement('span');
            nm.className = 'wb-node-name';
            nm.textContent = it.name;
            var ext = document.createElement('span');
            ext.className = 'wb-slot-ext';
            ext.textContent = '↗';
            row.appendChild(tag); row.appendChild(nm); row.appendChild(ext);
            row.addEventListener('click', function () { if (openBlockEditor) openBlockEditor(it.id); });
            li.appendChild(row);
            rootUl.appendChild(li);
        });
        void self;
    },


    markTreeSelection() {
        // 用容器持有命中元素：闭包内赋值不被流分析跟踪，直接给变量会让 `if (hitEl)`
        // 收窄成 never；属性访问保留 Element | null 的声明类型。
        var picked: { el: Element | null } = { el: null };
        var selected = (window.__wb && window.__wb.selectedId) || this.selectedId;
        var ids = typeof this.normalizeSelection === 'function' ? this.normalizeSelection() : (selected ? [selected] : []);
        var selectedSet = new Set(ids);
        document.querySelectorAll('#wb-tree .wb-node').forEach(function (el) {
            var id = (el as Element).getAttribute('data-id') || '';
            var hit = selectedSet.has(id);
            el.classList.toggle('is-selected', hit);
            el.classList.toggle('is-selected-primary', id === selected && hit);
            if (id === selected && hit) picked.el = el;
        });
        if (picked.el) {
            var hitEl = picked.el;
            var scroller = (hitEl.closest('.wb-tree-scroll') || document.getElementById('wb-tree')) as Element | null;
            if (scroller) {
                var er = hitEl.getBoundingClientRect();
                var sr = scroller.getBoundingClientRect();
                if (er.top < sr.top || er.bottom > sr.bottom) {
                    scroller.scrollTop += (er.top - sr.top) - (sr.height - er.height) / 2;
                }
            }
        }
    },

    renderTree() {
        var rootUl = document.getElementById('wb-tree');
        if (!rootUl) return;
        this.renderTreeFragment(rootUl);
    },
    renameNode(id) {
        var node = this.findNode(id);
        if (!node) return;
        var rows = document.querySelectorAll<HTMLElement>('#wb-tree .wb-node');
        var holder: { row: HTMLElement | null } = { row: null };
        rows.forEach(function (el) { if (el.getAttribute('data-id') === id) holder.row = el; });
        var row = holder.row;
        if (!row) return;
        const rowEl = row;
        var oldName = node.name || '';
        var nameEl = rowEl.querySelector<HTMLElement>('.wb-node-name');
        if (!nameEl || rowEl.querySelector('[data-wb-node-rename]')) return;
        const nameNode = nameEl;
        var input = document.createElement('input');
        input.type = 'text';
        input.className = 'form-input form-input--sm';
        input.dataset.wbNodeRename = '';
        input.maxLength = 100;
        input.value = oldName;
        input.setAttribute('aria-label', wbText('wbSys240', '节点显示名'));
        input.style.cssText = 'width:100%;min-width:0;font:inherit;padding:1px 4px;border:1px solid var(--sky-c-primary);border-radius:3px;background:var(--sky-c-surface);color:inherit;';
        nameNode.replaceWith(input);
        input.focus();
        input.select();
        var self = this;
        var done = false;
        var restore = function () { if (!done) { done = true; input.replaceWith(nameNode); } };
        var commit = function () {
            if (done) return;
            done = true;
            var next = input.value.slice(0, 100);
            if (next === oldName) { input.replaceWith(nameNode); return; }
            self.snapshot();
            node!.name = next;
            self.saveState = 'dirty';
            self.renderTree();
        };
        input.addEventListener('click', function (e) { e.stopPropagation(); });
        input.addEventListener('dblclick', function (e) { e.stopPropagation(); });
        input.addEventListener('keydown', function (e) {
            if (e.key === 'Enter') { e.preventDefault(); e.stopPropagation(); commit(); }
            else if (e.key === 'Escape') { e.preventDefault(); e.stopPropagation(); restore(); }
        });
        input.addEventListener('blur', commit);
    },

    toggleHidden(id) {
        var node = this.findNode(id); if (!node) return;
        this.snapshot();
        node.hidden = !node.hidden;
        this.renderTree(); this.refreshCanvas(); this.renderUI();
    },
    toggleLocked(id) {
        var node = this.findNode(id); if (!node) return;
        this.snapshot();
        node.locked = !node.locked;
        if (!node.locked) this.feedback?.clear('locked');
        this.renderTree(); this.renderUI();
    },

};
