// 表格列名和卡片标题也用于不需要列设置、导出和滚动翻页的只读表格。
(function () {
    function markTitle(cells: HTMLTableCellElement[]) {
        for (var i = 0; i < cells.length; i++) {
            if (cells[i].hasAttribute('data-list-view-title')) { return; }
        }
        var candidates = cells.filter(function (cell) {
            return !cell.classList.contains('col-check') && !cell.classList.contains('col-actions');
        });
        var title = candidates.filter(function (cell) {
            return !!cell.querySelector('a.row-title-link, a, strong');
        })[0];
        if (!title) {
            title = candidates.filter(function (cell) {
                return (cell.textContent || '').trim() !== '';
            })[0];
        }
        if (title) { title.setAttribute('data-list-view-title', ''); }
    }

    // 只更新自己补过的标签，保留模板或后续交互显式写入的值（包括空串）。
    const inferredLabels = new WeakMap<HTMLTableCellElement, string>();
    function syncLabel(cell: HTMLTableCellElement, label: string) {
        const current = cell.getAttribute('data-label');
        if (current !== null && current !== inferredLabels.get(cell)) {
            inferredLabels.delete(cell);
            return;
        }
        if (label) {
            if (current !== label) cell.setAttribute('data-label', label);
            inferredLabels.set(cell, label);
        } else if (current !== null) {
            cell.removeAttribute('data-label');
            inferredLabels.delete(cell);
        }
    }

    function decorateRows(table: HTMLTableElement, only?: HTMLTableRowElement) {
        const headers: string[] = [];
        // 合并表头只占列位，后续独立列仍可准确对应。多行表头需显式标注。
        if (table.tHead?.rows.length === 1) {
            for (const head of Array.from(table.tHead.rows[0].cells)) {
                const simple = head.colSpan === 1 && head.rowSpan === 1 && !head.classList.contains('col-check');
                headers.push(simple ? (head.textContent || '').trim() : '');
                for (let i = 1; i < head.colSpan; i++) headers.push('');
            }
        }
        for (const body of Array.from(table.tBodies)) {
            if (only && only.parentElement !== body) continue;
            const grouped = !!body.querySelector(':scope > tr > [rowspan]:not([rowspan="1"])');
            for (const row of only && !grouped ? [only] : Array.from(body.rows)) {
                const cells = Array.from(row.cells);
                const regular = !grouped && !cells.some(cell => cell.hasAttribute('colspan'));
                const aligned = regular && cells.length === headers.length;
                cells.forEach((cell, index) => {
                    syncLabel(cell, aligned && !cell.classList.contains('col-check') ? headers[index] : '');
                });
                if (regular) markTitle(cells);
            }
        }
    }

    function decorateTables(scope: ParentNode) {
        // 插入单行时只处理该行，表头变化则重算本表。内表按自己的表头独立扫描。
        if (scope instanceof Element) {
            const table = scope.closest('table');
            if (table?.matches('table.data-table, table[data-list-view-table]')) {
                const row = scope.closest('tr');
                decorateRows(table, row?.parentElement?.tagName === 'TBODY' && row.closest('table') === table ? row : undefined);
            }
        }
        scope.querySelectorAll<HTMLTableElement>('table.data-table, table[data-list-view-table]').forEach(t => decorateRows(t));
    }

    window.WBUI!.register(decorateTables);
})();
