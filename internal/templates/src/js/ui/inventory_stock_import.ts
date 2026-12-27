/* 库存 Excel 导入提交表单 → 结构化请求对象（rows 数组）+ 未匹配行循环定位高亮。

   逐行遍历表格 DOM，而不是用 getAll('stockId') 这类独立游标去配对：
   匹配行不输出 skuCode/createNew，未匹配行不输出 stockId，三个独立游标会错行
   （第 1 行未匹配 + 第 2 行已匹配时，第 2 行的 stockId 会错配到第 1 行；
   取消任意 createNew 也会让后续行整体错位）。行边界只认 <tr>。 */
(function (global: WBUITemplatesHost) {
    'use strict';
    type Row = import('./application-json.generated.d.ts').StockImportCommitRow;
    type Req = import('./application-json.generated.d.ts').StockImportCommitReq;
    var ui = global.WBUI as WBUIRuntime | undefined;
    if (ui && ui.writeBase && typeof ui.writeBase.registerPayloadBuilder === 'function') {
        ui.writeBase.registerPayloadBuilder('inventory-stock-import', function (form: HTMLFormElement) {
            var rows: Row[] = [];
            form.querySelectorAll<HTMLElement>('[data-import-row]').forEach(function (tr) {
                var pick = function (name: string): string {
                    var el = tr.querySelector<HTMLInputElement>('[name="' + name + '"]');
                    return el ? String(el.value || '').trim() : '';
                };
                var target = parseInt(pick('targetQuantity'), 10);
                var stockId = pick('stockId');
                var createEl = tr.querySelector<HTMLInputElement>('[name="createNew"]');
                rows.push({
                    stockId: stockId,
                    skuCode: stockId ? '' : pick('skuCode'),
                    name: stockId ? '' : pick('name'),
                    targetQuantity: Number.isFinite(target) ? target : 0,
                    createNew: stockId ? false : !!(createEl && createEl.checked)
                });
            });
            var fields = new FormData(form);
            return {
                projectId: String(fields.get('projectId') || ''),
                warehouseId: String(fields.get('warehouseId') || ''),
                remark: String(fields.get('remark') || ''),
                rows: rows
            } satisfies Pick<Req, 'projectId' | 'warehouseId' | 'remark' | 'rows'>;
        });
    }

    if (ui && typeof ui.registerControl === 'function') {
        ui.registerControl<HTMLElement>('[data-import-summary]', 'ImportUnmatchedJump', (summary, signal) => {
            const form = summary.closest('form');
            const jumpBtn = summary.querySelector<HTMLButtonElement>('[data-import-unmatched-next]');
            const posEl = summary.querySelector<HTMLElement>('[data-import-unmatched-pos]');
            const countEl = summary.querySelector<HTMLElement>('[data-import-unmatched-count]');
            if (!form || !jumpBtn) return;

            let currentRow: HTMLElement | null = null;

            const unmatchedRows = (): HTMLElement[] =>
                Array.from(form.querySelectorAll<HTMLElement>('tr[data-import-row][data-import-unmatched]'));

            const syncIndicator = () => {
                const rows = unmatchedRows();
                if (countEl) countEl.textContent = String(rows.length);
                jumpBtn.disabled = rows.length === 0;
                if (!posEl) return;
                if (!rows.length || !currentRow) {
                    posEl.textContent = '';
                    return;
                }
                const idx = rows.indexOf(currentRow);
                if (idx < 0) {
                    currentRow = null;
                    posEl.textContent = '';
                    return;
                }
                posEl.textContent = ' (' + (idx + 1) + '/' + rows.length + ')';
            };

            const highlightRow = (row: HTMLElement | null, scroll: boolean) => {
                form.querySelectorAll<HTMLElement>('tr[data-import-row].is-selected').forEach(tr => {
                    tr.classList.remove('is-selected');
                    tr.removeAttribute('aria-current');
                });
                currentRow = row;
                if (row) {
                    row.classList.add('is-selected');
                    row.setAttribute('aria-current', 'true');
                    if (scroll && typeof row.scrollIntoView === 'function') {
                        row.scrollIntoView({ behavior: 'smooth', block: 'center' });
                    }
                }
                syncIndicator();
            };

            jumpBtn.addEventListener('click', () => {
                const rows = unmatchedRows();
                if (!rows.length) {
                    highlightRow(null, false);
                    return;
                }
                const curIdx = currentRow ? rows.indexOf(currentRow) : -1;
                const nextIdx = (curIdx + 1) % rows.length;
                highlightRow(rows[nextIdx], true);
            }, { signal });

            // 取消「显式新建」或修改行状态时保持定位索引有效，并将当前交互的未匹配行同步为定位点。
            form.addEventListener('change', ev => {
                const target = ev.target;
                if (!(target instanceof Element)) return;
                const tr = target.closest<HTMLElement>('tr[data-import-row][data-import-unmatched]');
                if (tr) {
                    highlightRow(tr, false);
                } else {
                    syncIndicator();
                }
            }, { signal });

            syncIndicator();
        });
    }
})(window as WBUITemplatesHost);
