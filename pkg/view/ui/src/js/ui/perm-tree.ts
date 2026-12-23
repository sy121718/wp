/* 资源授权逐项选择，层级仅用于展示与搜索。 */
(function (global: WBUIGlobalHost) {
    'use strict';

    var WBUI = (global.WBUI as WBUIRuntime | undefined) || (global.WBUI = {} as WBUIRuntime);
    global.WBUI = WBUI;
    WBUI.controls = WBUI.controls || [];

    function init(scope: ParentNode) {
        WBUI.each(WBUI.$$('[data-perm-tree]', scope), function (tree) {
            if (!WBUI.markOnce(tree, 'PermTree')) { return; }
            var form = tree.closest('form');
            if (!form) { return; }

            var rows = Array.prototype.slice.call(tree.querySelectorAll<HTMLTableRowElement>('[data-perm-row]')) as HTMLTableRowElement[];
            var boxes = Array.prototype.slice.call(tree.querySelectorAll<HTMLInputElement>('[data-perm-node]')) as HTMLInputElement[];
            if (!boxes.length) { return; }

            var rowById: Record<string, HTMLElement> = Object.create(null);
            rows.forEach(function (row) { rowById[row.getAttribute('data-perm-row') as string] = row; });

            function refreshSelection() {
                refreshCount();
                refreshGroupCounts();
            }

            var collapsed: Record<string, boolean> = Object.create(null);
            var searchEl = form.querySelector<HTMLInputElement>('[data-perm-search]');
            var countEl = form.querySelector<HTMLElement>('[data-selected-count]');

            /* 勾选计数：与权限树同源，任何改变勾选的路径都必须过这里
               （单项 change、全选 / 清空、初始渲染）。{n} 由 data-selected-template 提供，
               与列表页批量条（admin.js 的 refresh）同一约定。
               aria-live="polite" 让勾选变化被读屏播报，用户不必回头去找计数。 */
            function refreshCount() {
                if (!countEl) { return; }
                var n = 0;
                boxes.forEach(function (box) { if (box.checked && !box.disabled) { n++; } });
                var tpl = countEl.getAttribute('data-selected-template') || '已选 {n} 项';
                countEl.textContent = tpl.replace('{n}', String(n));
            }

            /* 分组（顶层模块目录）计数与组全选：分组卡片是模板加的，
               这里只补两件 JS 才能做的事 —— 数字（随勾选变化）与一次性勾完一组。
               组内计数与全局计数同口径：只数「没被 disabled 的勾选框」。 */
            var groupSections = Array.prototype.slice.call(tree.querySelectorAll<HTMLElement>('[data-perm-group]'));
            var groupTemplate = tree.getAttribute('data-perm-group-count-template') || '{sel}/{total}';

            function boxesIn(group: HTMLElement): HTMLInputElement[] {
                return Array.prototype.slice.call(group.querySelectorAll<HTMLInputElement>('[data-perm-node]'));
            }

            function refreshGroupCounts() {
                groupSections.forEach(function (group) {
                    var el = group.querySelector('[data-perm-group-count]');
                    if (!el) { return; }
                    var total = 0;
                    var sel = 0;
                    boxesIn(group).forEach(function (box) {
                        if (box.disabled) { return; }
                        total++;
                        if (box.checked) { sel++; }
                    });
                    el.textContent = groupTemplate.replace('{sel}', String(sel)).replace('{total}', String(total));
                });
            }

            /* 折叠与搜索都靠「DFS 展平后同一父级的子树连续」这一性质：折叠 = 隐藏本行之后
               连续出现、且 depth 更大的所有行。搜索优先于折叠，且会把命中行的祖先一并显示 ——
               否则搜索结果会挂在看不见的层级下面。 */
            function applyVisibility() {
                rows.forEach(function (row) { row.hidden = false; });
                var query = searchEl ? (searchEl.value || '').trim().toLowerCase() : '';
                if (query) {
                    var keep: Record<string, boolean> = Object.create(null);
                    rows.forEach(function (row) {
                        if ((row.textContent as string).toLowerCase().indexOf(query) < 0) { return; }
                        keep[row.getAttribute('data-perm-row') as string] = true;
                        var parent = row.getAttribute('data-parent');
                        while (parent && parent !== '0' && rowById[parent]) {
                            keep[parent] = true;
                            parent = rowById[parent].getAttribute('data-parent');
                        }
                    });
                    rows.forEach(function (row) { row.hidden = !keep[row.getAttribute('data-perm-row') as string]; });
                    return;
                }
                rows.forEach(function (row, i) {
                    if (!collapsed[row.getAttribute('data-perm-row') as string]) { return; }
                    var depth = Number(row.getAttribute('data-depth'));
                    for (var j = i + 1; j < rows.length; j++) {
                        if (Number(rows[j].getAttribute('data-depth')) <= depth) { break; }
                        rows[j].hidden = true;
                    }
                });
            }

            boxes.forEach(function (box) {
                box.addEventListener('change', function () {
                    refreshSelection();
                });
            });

            tree.addEventListener('click', function (e) {
                var target = e.target instanceof Element ? e.target : null;
                var btn = target && target.closest ? target.closest('[data-perm-group-all], [data-perm-group-none]') : null;
                if (!btn) { return; }
                var group = btn.closest('[data-perm-group]');
                if (!group) { return; }
                var check = btn.hasAttribute('data-perm-group-all');
                boxesIn(group as HTMLElement).forEach(function (box) {
                    if (box.disabled) { return; }
                    box.checked = check;
                });
                refreshSelection();
            });

            // elementOf 事件目标收窄：只有 Element 才有 closest。
            tree.addEventListener('click', function (e) {
                var target = e.target instanceof Element ? e.target : null;
                var btn = target && target.closest ? target.closest('[data-perm-toggle]') : null;
                if (!btn) { return; }
                var row = btn.closest('[data-perm-row]');
                if (!row) { return; }
                var id = row.getAttribute('data-perm-row') as string;
                collapsed[id] = !collapsed[id];
                row.classList.toggle('is-collapsed', !!collapsed[id]);
                btn.setAttribute('aria-expanded', collapsed[id] ? 'false' : 'true');
                applyVisibility();
            });

            function setAll(checked: boolean) {
                boxes.forEach(function (box) { if (!box.disabled) { box.checked = checked; } });
                refreshSelection();
            }

            function collapseAll(on: boolean) {
                collapsed = Object.create(null);
                rows.forEach(function (row) {
                    var btn = row.querySelector('[data-perm-toggle]');
                    if (!btn) { return; }
                    var id = row.getAttribute('data-perm-row') as string;
                    collapsed[id] = on;
                    row.classList.toggle('is-collapsed', on);
                    btn.setAttribute('aria-expanded', on ? 'false' : 'true');
                });
                applyVisibility();
            }

            ([['[data-perm-all]', function () { setAll(true); }],
             ['[data-perm-none]', function () { setAll(false); }],
             ['[data-perm-expand]', function () { collapseAll(false); }],
             ['[data-perm-collapse]', function () { collapseAll(true); }]] as Array<[string, () => void]>).forEach(function (pair) {
                WBUI.each(WBUI.$$(pair[0], form), function (el) { el.addEventListener('click', pair[1]); });
            });

            if (searchEl) { searchEl.addEventListener('input', applyVisibility); }

            /* 目录层默认折叠：116 个节点全展开时整棵树很高，而决策路径是「先看有哪几类权限，
               再展开其中一类去勾」—— 全展开反而让首屏只剩噪声。
               机制完全复用上面的 collapsed 字典 + applyVisibility()（不新造状态、不新造折叠实现），
               只把最上层（树里 depth 最小的那一层，实测是目录 = depth 1）预置为收起。
               为什么按「最小 depth」而不是写死 depth==0：层级编号由 Go 侧的 DFS 深度决定
               （实测为 1/2/3），写死一个数字会在层级口径变化时静默失效（折叠看起来「没生效」）。
               禁用 JS 时回到服务端渲染的全展开态，勾选状态仍完整（勾选态来自服务端，不依赖本脚本）。 */
            var topDepth: number | null = null;
            rows.forEach(function (row) {
                var d = Number(row.getAttribute('data-depth'));
                if (isNaN(d)) { return; }
                if (topDepth === null || d < topDepth) { topDepth = d; }
            });
            rows.forEach(function (row) {
                if (topDepth === null || Number(row.getAttribute('data-depth')) !== topDepth) { return; }
                var btn = row.querySelector('[data-perm-toggle]');
                if (!btn) { return; }
                var id = row.getAttribute('data-perm-row') as string;
                collapsed[id] = true;
                row.classList.add('is-collapsed');
                btn.setAttribute('aria-expanded', 'false');
            });
            applyVisibility();

            refreshSelection();
        });
    }

    WBUI.register(init);
})(window as WBUIGlobalHost);
