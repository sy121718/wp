// 只裁选显示列，静态文档与原始数据仍保留全部型号。
function initTableCompare(): void {
    document.querySelectorAll<HTMLElement>('[data-table-compare]').forEach(root => {
        if (root.dataset.compareBound) return;
        const controls = root.querySelector<HTMLElement>('[data-compare-controls]');
        const selects = Array.from(root.querySelectorAll<HTMLSelectElement>('[data-compare-slot]'));
        const table = root.querySelector<HTMLTableElement>(':scope > table');
        const status = controls?.querySelector('output');
        if (!controls || !table || selects.length < 2 || !table.tHead) return;
        const rows = Array.from(table.rows, row => Array.from(row.cells));
        const count = rows[0]?.length || 0;
        if (count <= selects.length || rows.some(row => row.length !== count)) return;
        let current = selects.map((_, i) => i + 1);
        function draw(changed = -1): void {
            const next = selects.map(select => Number(select.value));
            if (next.some((value, i) => !Number.isInteger(value) || value < 1 || value >= count || next.indexOf(value) !== i)) {
                selects.forEach((select, i) => select.value = String(current[i]));
                return;
            }
            current = next;
            rows.forEach(cells => {
                const parent = cells[0].parentElement!;
                [0, ...current, ...cells.map((_, i) => i).filter(i => i !== 0 && !current.includes(i))].forEach(i => {
                    cells[i].hidden = i !== 0 && !current.includes(i);
                    parent.append(cells[i]);
                });
            });
            selects.forEach((select, i) => {
                Array.from(select.options).forEach(option => option.disabled = next.some((value, j) => j !== i && value === Number(option.value)));
            });
            if (status && changed >= 0) status.textContent = selects.map(select => select.selectedOptions[0]?.textContent || '').join(' · ');
        }
        selects.forEach((select, i) => select.addEventListener('change', () => draw(i)));
        draw();
        root.dataset.compareBound = '1';
        controls.hidden = false;
    });
}
