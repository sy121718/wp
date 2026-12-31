/* ui/tree_select.ts — 树形选择器（tree）与级联选择器（cascader）渐进增强。
 *
 * 契约：
 *   - 底层保留单一原生 <select data-wb-tree-select="tree|cascader">（视觉隐藏），
 *     表单提交、reset、dirty_guard、label[for] 全部复用原生语义；
 *   - <option value="..." data-parent="..."> 构建树结构，空 value 视为占位项；
 *   - tree 模式：支持折叠/展开、搜索过滤自动展开命中路径、方向键层级导航；
 *   - cascader 模式：多列分栏逐级展开，搜索时切换为完整路径直达列表，方向键跨列移动。
 */
(function (global: WBUIGlobalHost) {
    'use strict';

    var WBUI = ((global.WBUI as WBUIRuntime | undefined) || (global.WBUI = {} as WBUIRuntime)) as WBUIRuntime;
    global.WBUI = WBUI;

    interface TreeNode {
        value: string;
        label: string;
        parentVal: string;
        disabled: boolean;
        optIndex: number;
        depth: number;
        pathLabels: string[];
        children: TreeNode[];
        parent: TreeNode | null;
    }

    var nextMenuId = 0;

    function cleanNodeLabel(opt: HTMLOptionElement): string {
        var explicit = opt.getAttribute('data-label');
        if (explicit && explicit.trim()) { return explicit.trim(); }
        var raw = (opt.textContent || opt.label || '').trim();
        return raw.replace(/^[\s\u3000├└│─—\-·]+/, '').trim() || raw;
    }

    function labelForSelect(sel: HTMLSelectElement): string {
        if (sel.getAttribute('aria-label')) { return sel.getAttribute('aria-label') || ''; }
        if (sel.labels && sel.labels.length) { return (sel.labels[0].textContent || '').trim(); }
        return '';
    }

    function buildTree(sel: HTMLSelectElement): {
        roots: TreeNode[];
        byValue: Map<string, TreeNode>;
        placeholder: string;
    } {
        var byValue = new Map<string, TreeNode>();
        var all: TreeNode[] = [];
        var placeholder = (sel.getAttribute('data-placeholder') || '').trim();

        for (var i = 0; i < sel.options.length; i++) {
            var opt = sel.options[i];
            if (opt.value === '') {
                if (!placeholder) { placeholder = (opt.textContent || '').trim(); }
                continue;
            }
            if (opt.hidden) { continue; }
            var node: TreeNode = {
                value: opt.value,
                label: cleanNodeLabel(opt),
                parentVal: (opt.getAttribute('data-parent') || '').trim(),
                disabled: opt.disabled,
                optIndex: i,
                depth: 0,
                pathLabels: [],
                children: [],
                parent: null
            };
            byValue.set(node.value, node);
            all.push(node);
        }

        var roots: TreeNode[] = [];
        for (var j = 0; j < all.length; j++) {
            var item = all[j];
            var p = item.parentVal ? byValue.get(item.parentVal) || null : null;
            // 防止自环。
            if (p && p !== item) {
                item.parent = p;
                p.children.push(item);
            } else {
                roots.push(item);
            }
        }

        function walk(list: TreeNode[], depth: number, ancestors: string[]): void {
            for (var k = 0; k < list.length; k++) {
                var n = list[k];
                if (ancestors.length >= 16) { continue; }
                n.depth = depth;
                n.pathLabels = ancestors.concat([n.label]);
                walk(n.children, depth + 1, n.pathLabels);
            }
        }
        walk(roots, 0, []);

        return { roots: roots, byValue: byValue, placeholder: placeholder };
    }

    function mountTreeSelect(sel: HTMLSelectElement, signal: AbortSignal): void {
        var modeAttr = (sel.getAttribute('data-wb-tree-select') || 'tree').trim().toLowerCase();
        var isCascader = modeAttr === 'cascader';
        var allowParent = sel.getAttribute('data-allow-parent') === '1' || sel.getAttribute('data-allow-parent') === 'true';

        var wrap = document.createElement('div');
        wrap.className = 'wbs wbts' + (isCascader ? ' wbts--cascader' : ' wbts--tree');
        if (sel.parentNode) {
            sel.parentNode.insertBefore(wrap, sel);
        }
        wrap.appendChild(sel);

        sel.classList.add('wbs-native');
        sel.setAttribute('tabindex', '-1');
        sel.setAttribute('aria-hidden', 'true');

        var trigger = document.createElement('button');
        trigger.type = 'button';
        trigger.className = 'wbs-trigger wbts-trigger';
        trigger.setAttribute('role', 'combobox');
        trigger.setAttribute('aria-haspopup', isCascader ? 'listbox' : 'tree');
        trigger.setAttribute('aria-expanded', 'false');
        var ariaLbl = labelForSelect(sel);
        if (ariaLbl) { trigger.setAttribute('aria-label', ariaLbl); }

        var valSpan = document.createElement('span');
        valSpan.className = 'wbs-value wbts-value';
        var caretSpan = document.createElement('span');
        caretSpan.className = 'wbs-caret';
        caretSpan.setAttribute('aria-hidden', 'true');
        trigger.appendChild(valSpan);
        trigger.appendChild(caretSpan);

        var panel = document.createElement('div');
        panel.className = 'wbs-menu wbts-panel';
        panel.id = 'wbts-panel-' + (++nextMenuId);
        panel.hidden = true;
        trigger.setAttribute('aria-controls', panel.id);

        var searchBox = document.createElement('div');
        searchBox.className = 'wbs-search-wrap';
        var searchPlaceholder = sel.getAttribute('data-wbs-search') || '搜索选项…';
        var searchInput = document.createElement('input');
        searchInput.type = 'search';
        searchInput.className = 'form-input wbs-search wbts-search';
        searchInput.placeholder = searchPlaceholder;
        searchInput.setAttribute('aria-label', searchPlaceholder);
        searchInput.autocomplete = 'off';
        searchBox.appendChild(searchInput);

        var bodyHost = document.createElement('div');
        bodyHost.className = 'wbts-body';

        var emptyEl = document.createElement('div');
        emptyEl.className = 'wbs-empty';
        emptyEl.hidden = true;
        emptyEl.textContent = sel.getAttribute('data-wbs-empty') || '没有匹配项';

        panel.appendChild(searchBox);
        panel.appendChild(bodyHost);
        panel.appendChild(emptyEl);

        wrap.appendChild(trigger);
        wrap.appendChild(panel);

        var tree = buildTree(sel);
        var expanded = new Set<string>();
        var activeValue = '';
        var cascadeTrail: TreeNode[] = [];
        var cascadeCol = 0;
        var query = '';
        var isOpen = false;
        var composing = false;

        function initExpandedForSelection(): void {
            var cur = tree.byValue.get(sel.value);
            if (cur) {
                var p = cur.parent;
                while (p) {
                    expanded.add(p.value);
                    p = p.parent;
                }
                // 初始化级联路径。
                var chain: TreeNode[] = [];
                var step: TreeNode | null = cur;
                while (step) {
                    chain.unshift(step);
                    step = step.parent;
                }
                cascadeTrail = chain;
                cascadeCol = Math.max(0, chain.length - 1);
                activeValue = cur.value;
            } else {
                for (var r = 0; r < tree.roots.length; r++) {
                    expanded.add(tree.roots[r].value);
                }
                cascadeTrail = tree.roots.length ? [tree.roots[0]] : [];
                cascadeCol = 0;
                activeValue = tree.roots.length ? tree.roots[0].value : '';
            }
        }

        function syncTrigger(): void {
            var cur = tree.byValue.get(sel.value);
            if (cur) {
                valSpan.textContent = cur.pathLabels.join(' / ');
                valSpan.classList.remove('is-placeholder');
            } else {
                valSpan.textContent = tree.placeholder || '';
                valSpan.classList.toggle('is-placeholder', !!tree.placeholder);
            }
            trigger.disabled = sel.disabled;
            trigger.setAttribute('aria-disabled', sel.disabled ? 'true' : 'false');
        }

        function canChoose(node: TreeNode): boolean {
            if (node.disabled) { return false; }
            if (node.children.length > 0 && !allowParent) { return false; }
            return true;
        }

        function selectNode(node: TreeNode): void {
            if (!canChoose(node)) { return; }
            var changed = sel.value !== node.value;
            sel.value = node.value;
            syncTrigger();
            closePanel();
            try { trigger.focus({ preventScroll: true }); } catch (_) { trigger.focus(); }
            if (changed) {
                sel.dispatchEvent(new Event('input', { bubbles: true }));
                sel.dispatchEvent(new Event('change', { bubbles: true }));
            }
        }

        function collectSearchMatches(q: string): TreeNode[] {
            var needle = q.toLowerCase();
            var hits: TreeNode[] = [];
            tree.byValue.forEach(function (node) {
                if (!canChoose(node)) { return; }
                var full = node.pathLabels.join(' / ').toLowerCase();
                if (full.indexOf(needle) >= 0 || node.value.toLowerCase().indexOf(needle) >= 0) {
                    hits.push(node);
                }
            });
            return hits;
        }

        function collectVisibleTreeNodes(): TreeNode[] {
            var out: TreeNode[] = [];
            function visit(list: TreeNode[]): void {
                for (var i = 0; i < list.length; i++) {
                    var n = list[i];
                    out.push(n);
                    if (n.children.length > 0 && expanded.has(n.value)) {
                        visit(n.children);
                    }
                }
            }
            visit(tree.roots);
            return out;
        }

        function renderPanel(): void {
            bodyHost.innerHTML = '';
            if (query) {
                var hits = collectSearchMatches(query);
                emptyEl.hidden = hits.length > 0;
                if (!hits.length) {
                    trigger.removeAttribute('aria-activedescendant');
                    return;
                }
                if (!hits.some(function (h) { return h.value === activeValue; })) {
                    activeValue = hits[0].value;
                }
                var hitList = document.createElement('ul');
                hitList.className = 'wbts-flat-list';
                hitList.setAttribute('role', 'listbox');
                hits.forEach(function (node, idx) {
                    var li = document.createElement('li');
                    li.className = 'wbs-option wbts-item';
                    li.id = panel.id + '-hit-' + idx;
                    li.setAttribute('role', 'option');
                    li.dataset.val = node.value;
                    var isSel = sel.value === node.value;
                    var isAct = activeValue === node.value;
                    li.classList.toggle('is-selected', isSel);
                    li.classList.toggle('is-active', isAct);
                    li.setAttribute('aria-selected', isSel ? 'true' : 'false');
                    li.textContent = node.pathLabels.join(' / ');
                    if (isAct) { trigger.setAttribute('aria-activedescendant', li.id); }
                    hitList.appendChild(li);
                });
                bodyHost.appendChild(hitList);
                return;
            }

            emptyEl.hidden = tree.roots.length > 0;
            if (!tree.roots.length) { return; }

            if (isCascader) {
                renderCascaderColumns();
            } else {
                renderTreeItems();
            }
        }

        function renderTreeItems(): void {
            var visible = collectVisibleTreeNodes();
            if (!visible.some(function (v) { return v.value === activeValue; })) {
                activeValue = visible.length ? visible[0].value : '';
            }
            var ul = document.createElement('ul');
            ul.className = 'wbts-tree-list';
            ul.setAttribute('role', 'tree');
            visible.forEach(function (node, idx) {
                var li = document.createElement('li');
                li.className = 'wbs-option wbts-tree-node';
                li.id = panel.id + '-tn-' + idx;
                li.setAttribute('role', 'treeitem');
                li.setAttribute('aria-level', String(node.depth + 1));
                li.dataset.val = node.value;
                li.style.paddingInlineStart = (10 + node.depth * 18) + 'px';

                var hasKids = node.children.length > 0;
                var isExp = expanded.has(node.value);
                if (hasKids) {
                    li.setAttribute('aria-expanded', isExp ? 'true' : 'false');
                }
                var isSel = sel.value === node.value;
                var isAct = activeValue === node.value;
                li.classList.toggle('is-selected', isSel);
                li.classList.toggle('is-active', isAct);
                li.setAttribute('aria-selected', isSel ? 'true' : 'false');
                if (node.disabled) { li.setAttribute('aria-disabled', 'true'); }

                if (hasKids) {
                    var toggleSpan = document.createElement('span');
                    toggleSpan.className = 'wbts-caret';
                    toggleSpan.dataset.treeToggle = node.value;
                    toggleSpan.setAttribute('aria-hidden', 'true');
                    toggleSpan.textContent = isExp ? '▾' : '▸';
                    li.appendChild(toggleSpan);
                } else {
                    var spacer = document.createElement('span');
                    spacer.className = 'wbts-caret wbts-caret--leaf';
                    spacer.setAttribute('aria-hidden', 'true');
                    li.appendChild(spacer);
                }

                var textSpan = document.createElement('span');
                textSpan.className = 'wbts-label';
                textSpan.textContent = node.label;
                li.appendChild(textSpan);

                if (isAct) { trigger.setAttribute('aria-activedescendant', li.id); }
                ul.appendChild(li);
            });
            bodyHost.appendChild(ul);
        }

        function getColumns(): TreeNode[][] {
            var cols: TreeNode[][] = [tree.roots];
            for (var c = 0; c < cascadeTrail.length; c++) {
                var activeNode = cascadeTrail[c];
                if (activeNode && activeNode.children.length > 0) {
                    cols.push(activeNode.children);
                } else {
                    break;
                }
            }
            return cols;
        }

        function renderCascaderColumns(): void {
            var cols = getColumns();
            if (cascadeCol >= cols.length) { cascadeCol = cols.length - 1; }
            var wrapCols = document.createElement('div');
            wrapCols.className = 'wbts-columns';

            cols.forEach(function (colNodes, colIdx) {
                var ul = document.createElement('ul');
                ul.className = 'wbts-column';
                ul.setAttribute('role', 'listbox');
                var trailNode = cascadeTrail[colIdx] || null;

                colNodes.forEach(function (node, rowIdx) {
                    var li = document.createElement('li');
                    li.className = 'wbs-option wbts-casc-item';
                    li.id = panel.id + '-c-' + colIdx + '-' + rowIdx;
                    li.setAttribute('role', 'option');
                    li.dataset.val = node.value;
                    li.dataset.col = String(colIdx);

                    var inTrail = trailNode && trailNode.value === node.value;
                    var isSel = sel.value === node.value;
                    var isFocused = colIdx === cascadeCol && activeValue === node.value;
                    li.classList.toggle('is-in-trail', Boolean(inTrail));
                    li.classList.toggle('is-selected', isSel);
                    li.classList.toggle('is-active', isFocused);
                    li.setAttribute('aria-selected', isSel ? 'true' : 'false');
                    if (node.disabled) { li.setAttribute('aria-disabled', 'true'); }

                    var lbl = document.createElement('span');
                    lbl.className = 'wbts-label';
                    lbl.textContent = node.label;
                    li.appendChild(lbl);

                    if (node.children.length > 0) {
                        var arrow = document.createElement('span');
                        arrow.className = 'wbts-next-arrow';
                        arrow.setAttribute('aria-hidden', 'true');
                        arrow.textContent = '▸';
                        li.appendChild(arrow);
                    }
                    if (isFocused) { trigger.setAttribute('aria-activedescendant', li.id); }
                    ul.appendChild(li);
                });
                wrapCols.appendChild(ul);
            });
            bodyHost.appendChild(wrapCols);
        }

        function openPanel(): void {
            if (sel.disabled || isOpen) { return; }
            tree = buildTree(sel);
            initExpandedForSelection();
            query = '';
            searchInput.value = '';
            isOpen = true;
            wrap.classList.add('is-open');
            trigger.setAttribute('aria-expanded', 'true');
            renderPanel();
            if (WBUI.popover) {
                WBUI.popover.open(trigger, panel, { matchWidth: !isCascader });
            } else {
                panel.hidden = false;
            }
            if (WBUI.layer) {
                WBUI.layer.push(panel.id, {
                    element: panel,
                    trigger: trigger,
                    onDismiss: function () { closePanel(); }
                });
            }
            try { searchInput.focus({ preventScroll: true }); } catch (_) { searchInput.focus(); }
        }

        function closePanel(): void {
            if (!isOpen) { return; }
            isOpen = false;
            query = '';
            searchInput.value = '';
            if (WBUI.layer) { WBUI.layer.pop(panel.id); }
            if (WBUI.popover) {
                WBUI.popover.close(panel);
            } else {
                panel.hidden = true;
            }
            wrap.classList.remove('is-open');
            trigger.setAttribute('aria-expanded', 'false');
            trigger.removeAttribute('aria-activedescendant');
        }

        function toggleExpand(node: TreeNode): void {
            if (!node.children.length) { return; }
            if (expanded.has(node.value)) {
                expanded.delete(node.value);
            } else {
                expanded.add(node.value);
            }
            activeValue = node.value;
            renderPanel();
        }

        function handlePanelKeydown(e: KeyboardEvent): void {
            if (composing || e.isComposing) { return; }
            if (e.key === 'Escape') {
                e.preventDefault();
                e.stopPropagation();
                closePanel();
                try { trigger.focus({ preventScroll: true }); } catch (_) { trigger.focus(); }
                return;
            }
            if (e.key === 'Tab') {
                closePanel();
                return;
            }

            if (query) {
                var hits = collectSearchMatches(query);
                if (!hits.length) { return; }
                var curIdx = hits.findIndex(function (h) { return h.value === activeValue; });
                if (e.key === 'ArrowDown') {
                    e.preventDefault();
                    activeValue = hits[(curIdx + 1) % hits.length].value;
                    renderPanel();
                } else if (e.key === 'ArrowUp') {
                    e.preventDefault();
                    activeValue = hits[(curIdx - 1 + hits.length) % hits.length].value;
                    renderPanel();
                } else if (e.key === 'Enter') {
                    e.preventDefault();
                    var picked = hits[Math.max(0, curIdx)];
                    if (picked) { selectNode(picked); }
                }
                return;
            }

            if (isCascader) {
                var cols = getColumns();
                var colList = cols[cascadeCol] || [];
                if (!colList.length) { return; }
                var rowIdx = colList.findIndex(function (n) { return n.value === activeValue; });
                if (rowIdx < 0) { rowIdx = 0; }

                if (e.key === 'ArrowDown') {
                    e.preventDefault();
                    var nextNode = colList[(rowIdx + 1) % colList.length];
                    activeValue = nextNode.value;
                    cascadeTrail = cascadeTrail.slice(0, cascadeCol).concat([nextNode]);
                    renderPanel();
                } else if (e.key === 'ArrowUp') {
                    e.preventDefault();
                    var prevNode = colList[(rowIdx - 1 + colList.length) % colList.length];
                    activeValue = prevNode.value;
                    cascadeTrail = cascadeTrail.slice(0, cascadeCol).concat([prevNode]);
                    renderPanel();
                } else if (e.key === 'ArrowRight') {
                    var curNode = colList[rowIdx];
                    if (curNode && curNode.children.length > 0) {
                        e.preventDefault();
                        cascadeTrail = cascadeTrail.slice(0, cascadeCol).concat([curNode, curNode.children[0]]);
                        cascadeCol++;
                        activeValue = curNode.children[0].value;
                        renderPanel();
                    }
                } else if (e.key === 'ArrowLeft') {
                    if (cascadeCol > 0) {
                        e.preventDefault();
                        cascadeCol--;
                        var parentActive = cascadeTrail[cascadeCol];
                        if (parentActive) { activeValue = parentActive.value; }
                        renderPanel();
                    }
                } else if (e.key === 'Enter') {
                    e.preventDefault();
                    var chosen = colList[rowIdx];
                    if (!chosen) { return; }
                    if (canChoose(chosen)) {
                        selectNode(chosen);
                    } else if (chosen.children.length > 0) {
                        cascadeTrail = cascadeTrail.slice(0, cascadeCol).concat([chosen, chosen.children[0]]);
                        cascadeCol++;
                        activeValue = chosen.children[0].value;
                        renderPanel();
                    }
                }
                return;
            }

            // Tree 模式键盘导航。
            var vis = collectVisibleTreeNodes();
            if (!vis.length) { return; }
            var vIdx = vis.findIndex(function (n) { return n.value === activeValue; });
            if (vIdx < 0) { vIdx = 0; }
            var curTreeItem = vis[vIdx];

            if (e.key === 'ArrowDown') {
                e.preventDefault();
                activeValue = vis[(vIdx + 1) % vis.length].value;
                renderPanel();
            } else if (e.key === 'ArrowUp') {
                e.preventDefault();
                activeValue = vis[(vIdx - 1 + vis.length) % vis.length].value;
                renderPanel();
            } else if (e.key === 'Home') {
                e.preventDefault();
                activeValue = vis[0].value;
                renderPanel();
            } else if (e.key === 'End') {
                e.preventDefault();
                activeValue = vis[vis.length - 1].value;
                renderPanel();
            } else if (e.key === 'ArrowRight') {
                if (curTreeItem.children.length > 0) {
                    e.preventDefault();
                    if (!expanded.has(curTreeItem.value)) {
                        expanded.add(curTreeItem.value);
                    } else {
                        activeValue = curTreeItem.children[0].value;
                    }
                    renderPanel();
                }
            } else if (e.key === 'ArrowLeft') {
                e.preventDefault();
                if (curTreeItem.children.length > 0 && expanded.has(curTreeItem.value)) {
                    expanded.delete(curTreeItem.value);
                    renderPanel();
                } else if (curTreeItem.parent) {
                    activeValue = curTreeItem.parent.value;
                    renderPanel();
                }
            } else if (e.key === 'Enter') {
                e.preventDefault();
                if (canChoose(curTreeItem)) {
                    selectNode(curTreeItem);
                } else if (curTreeItem.children.length > 0) {
                    toggleExpand(curTreeItem);
                }
            }
        }

        trigger.addEventListener('click', function (e: MouseEvent) {
            e.preventDefault();
            if (isOpen) { closePanel(); } else { openPanel(); }
        }, { signal: signal });

        trigger.addEventListener('keydown', function (e: KeyboardEvent) {
            if (!isOpen && (e.key === 'Enter' || e.key === ' ' || e.key === 'ArrowDown' || e.key === 'ArrowUp')) {
                e.preventDefault();
                openPanel();
                return;
            }
            if (isOpen) {
                handlePanelKeydown(e);
            }
        }, { signal: signal });

        searchInput.addEventListener('compositionstart', function () { composing = true; }, { signal: signal });
        searchInput.addEventListener('compositionend', function () {
            composing = false;
            query = searchInput.value.trim();
            renderPanel();
        }, { signal: signal });
        searchInput.addEventListener('input', function () {
            if (composing) { return; }
            query = searchInput.value.trim();
            renderPanel();
        }, { signal: signal });
        searchInput.addEventListener('keydown', handlePanelKeydown, { signal: signal });
        searchInput.addEventListener('click', function (e: Event) { e.stopPropagation(); }, { signal: signal });

        bodyHost.addEventListener('click', function (e: MouseEvent) {
            var target = e.target instanceof Element ? e.target : null;
            if (!target) { return; }
            var toggleEl = target.closest<HTMLElement>('[data-tree-toggle]');
            if (toggleEl) {
                e.preventDefault();
                e.stopPropagation();
                var tNode = tree.byValue.get(toggleEl.dataset.treeToggle || '');
                if (tNode) { toggleExpand(tNode); }
                return;
            }
            var itemEl = target.closest<HTMLElement>('[data-val]');
            if (!itemEl) { return; }
            e.preventDefault();
            var val = itemEl.dataset.val || '';
            var node = tree.byValue.get(val);
            if (!node || node.disabled) { return; }

            if (query) {
                selectNode(node);
                return;
            }
            if (isCascader) {
                var colIdx = Number(itemEl.dataset.col || '0');
                cascadeCol = colIdx;
                activeValue = node.value;
                cascadeTrail = cascadeTrail.slice(0, colIdx).concat([node]);
                if (node.children.length > 0 && !allowParent) {
                    renderPanel();
                } else if (node.children.length > 0 && allowParent) {
                    // allowParent 时：点击带子级的项若已在路径中二次点击则选中，首次点击先展开子列。
                    renderPanel();
                    selectNode(node);
                } else {
                    selectNode(node);
                }
                return;
            }
            if (canChoose(node)) {
                selectNode(node);
            } else if (node.children.length > 0) {
                toggleExpand(node);
            }
        }, { signal: signal });

        // 外部点击收起（兼容未启用 WBUI.layer 的测试环境）。
        document.addEventListener('mousedown', function (e: MouseEvent) {
            if (!isOpen) { return; }
            var t = e.target instanceof Node ? e.target : null;
            if (t && (wrap.contains(t) || panel.contains(t))) { return; }
            closePanel();
        }, { signal: signal });

        sel.addEventListener('focus', function () { trigger.focus(); }, { signal: signal });
        sel.addEventListener('change', function () {
            tree = buildTree(sel);
            syncTrigger();
        }, { signal: signal });

        if (sel.form) {
            sel.form.addEventListener('reset', function () {
                global.setTimeout(function () {
                    tree = buildTree(sel);
                    syncTrigger();
                }, 0);
            }, { signal: signal });
        }

        signal.addEventListener('abort', function () {
            closePanel();
        }, { once: true });

        syncTrigger();
    }

    if (WBUI.registerControl) {
        WBUI.registerControl<HTMLSelectElement>('select[data-wb-tree-select]', 'TreeSelect', mountTreeSelect);
    }
})(window as WBUIGlobalHost);
