/* ui/table_sort.ts — 表格列头渐进增强排序（遵循语义 <th> + 内部 <button> + 原地节点重排）。
 *
 * 契约：
 *   - 服务端排序列使用 <a class="wb-sort-btn" href="?sort=...">，本脚本不拦截；
 *   - 客户端原地排序列在 <th scope="col" data-sort-type="text|number"> 内放置
 *     <button type="button" data-wb-sort-btn>；
 *   - 仅当前排序列设置 aria-sort="ascending|descending"，其余列移除 aria-sort；
 *   - 原地移动现有 <tr>（优先 moveBefore 保留焦点与状态，降级 appendChild），不重建 innerHTML；
 *   - 通过单一 role="status" 节点播报一次排序结果，不在 table 上挂 aria-live。
 */
(function (global: WBUIGlobalHost) {
    'use strict';

    var WBUI = ((global.WBUI as WBUIRuntime | undefined) || (global.WBUI = {} as WBUIRuntime)) as WBUIRuntime;
    global.WBUI = WBUI;

    var collator = typeof Intl !== 'undefined' && typeof Intl.Collator === 'function'
        ? new Intl.Collator(undefined, { numeric: true, sensitivity: 'base' })
        : null;

    function moveRow(tbody: HTMLTableSectionElement, row: HTMLTableRowElement): void {
        var mover = (tbody as unknown as { moveBefore?: (node: Node, child: Node | null) => void }).moveBefore;
        if (typeof mover === 'function') {
            try {
                mover.call(tbody, row, null);
                return;
            } catch (_) {
                // 跨宿主或浏览器兼容异常时退回 appendChild。
            }
        }
        tbody.appendChild(row);
    }

    function readCellRaw(row: HTMLTableRowElement, colIndex: number): string {
        var cell = row.cells && row.cells[colIndex];
        if (!cell) { return ''; }
        var dv = cell.getAttribute('data-value');
        if (dv !== null) { return dv.trim(); }
        var timeEl = cell.querySelector('time[datetime]');
        if (timeEl) {
            var dt = timeEl.getAttribute('datetime');
            if (dt) { return dt.trim(); }
        }
        return (cell.textContent || '').trim();
    }

    function ensureStatusNode(table: HTMLTableElement): HTMLElement {
        var wrap = table.parentElement || table;
        var existing = wrap.querySelector<HTMLElement>('[data-wb-sort-status]');
        if (existing) { return existing; }
        var p = document.createElement('p');
        p.className = 'sr-only';
        p.setAttribute('role', 'status');
        p.setAttribute('data-wb-sort-status', '1');
        if (table.nextSibling && table.parentNode) {
            table.parentNode.insertBefore(p, table.nextSibling);
        } else if (table.parentNode) {
            table.parentNode.appendChild(p);
        }
        return p;
    }

    function mountTable(table: HTMLTableElement): void {
        WBUI.mount(table, 'TableSort', function (signal) {
            var statusEl = ensureStatusNode(table);

            function sortByButton(btn: HTMLButtonElement): void {
                var th = btn.closest('th');
                var thead = table.tHead;
                var tbody = table.tBodies && table.tBodies[0];
                if (!th || !thead || !tbody) { return; }

                var current = th.getAttribute('aria-sort');
                var nextDir: 'ascending' | 'descending' = current === 'ascending' ? 'descending' : 'ascending';

                var headRow = th.parentElement;
                if (headRow) {
                    WBUI.each(headRow.querySelectorAll('th[aria-sort]'), function (other) {
                        if (other !== th) { other.removeAttribute('aria-sort'); }
                    });
                }
                th.setAttribute('aria-sort', nextDir);

                var colIndex = (th as HTMLTableCellElement).cellIndex;
                var sortType = (th.getAttribute('data-sort-type') || 'text').trim().toLowerCase();
                var factor = nextDir === 'ascending' ? 1 : -1;

                var rows = Array.prototype.slice.call(tbody.rows) as HTMLTableRowElement[];
                // 空态跨列行不参与重排。
                if (rows.length <= 1) {
                    announce(btn, nextDir, rows.length);
                    return;
                }

                var decorated = rows.map(function (row, idx) {
                    var raw = readCellRaw(row, colIndex);
                    var num = sortType === 'number' ? Number(raw.replace(/,/g, '')) : NaN;
                    return { row: row, idx: idx, raw: raw, num: num };
                });

                decorated.sort(function (a, b) {
                    var cmp = 0;
                    if (sortType === 'number') {
                        var aBad = isNaN(a.num);
                        var bBad = isNaN(b.num);
                        if (aBad && bBad) { cmp = 0; }
                        else if (aBad) { return 1; }
                        else if (bBad) { return -1; }
                        else { cmp = a.num - b.num; }
                    } else if (collator) {
                        cmp = collator.compare(a.raw, b.raw);
                    } else {
                        cmp = a.raw < b.raw ? -1 : (a.raw > b.raw ? 1 : 0);
                    }
                    if (cmp !== 0) { return cmp * factor; }
                    return a.idx - b.idx;
                });

                for (var i = 0; i < decorated.length; i++) {
                    moveRow(tbody, decorated[i].row);
                }

                try { btn.focus({ preventScroll: true }); } catch (_) { btn.focus(); }
                announce(btn, nextDir, decorated.length);
                table.dispatchEvent(new CustomEvent('wb:tablesort', {
                    bubbles: true,
                    detail: {
                        column: th.getAttribute('data-col-key') || String(colIndex),
                        direction: nextDir,
                        count: decorated.length
                    }
                }));
            }

            function announce(btn: HTMLButtonElement, dir: 'ascending' | 'descending', count: number): void {
                var colName = (btn.textContent || '').trim();
                var dirWord = dir === 'ascending'
                    ? (table.getAttribute('data-sort-asc-label') || '升序')
                    : (table.getAttribute('data-sort-desc-label') || '降序');
                var tpl = table.getAttribute('data-sort-announce') || '已按 {col} {dir}排列，共 {n} 行';
                statusEl.textContent = tpl
                    .replace('{col}', function () { return colName; })
                    .replace('{dir}', function () { return dirWord; })
                    .replace('{n}', function () { return String(count); });
            }

            table.addEventListener('click', function (e: MouseEvent) {
                var target = e.target instanceof Element ? e.target : null;
                var btn = target ? target.closest<HTMLButtonElement>('button[data-wb-sort-btn]') : null;
                if (!btn || !table.contains(btn)) { return; }
                e.preventDefault();
                sortByButton(btn);
            }, { signal: signal });
        });
    }

    if (WBUI.register) {
        WBUI.register(function (root: ParentNode) {
            var seen = new Set<HTMLTableElement>();
            WBUI.eachInScope<HTMLElement>(root, '[data-wb-sort-btn]', function (btn) {
                var table = btn.closest('table');
                if (table && !seen.has(table)) {
                    seen.add(table);
                    mountTable(table);
                }
            });
        });
    }
})(window as WBUIGlobalHost);
